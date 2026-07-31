package development

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"datagov/backend/internal/platform/drift"
	"datagov/backend/internal/platform/idutil"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const queryJobPollTimeout = 35 * time.Second

// DriftConnectionResolver 解析脚本执行所需的 Drift 连接（由 metadata 适配实现）。
type DriftConnectionResolver interface {
	ResolveForExecution(ctx context.Context, dataSourceID string) (drift.Instance, int64, string, error)
}

type Service struct {
	db          *pgxpool.Pool
	logger      *slog.Logger
	driftClient *drift.Client
	resolver    DriftConnectionResolver
}

var ErrScriptNotFound = errors.New("script not found")

type Script struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Type             string            `json:"type"`
	ScriptType       string            `json:"scriptType,omitempty"`
	EditorLanguage   string            `json:"editorLanguage,omitempty"`
	Dialect          string            `json:"dialect,omitempty"`
	ParentID         *string           `json:"parentId"`
	Content          string            `json:"content,omitempty"`
	Status           string            `json:"status,omitempty"`
	Version          int               `json:"version,omitempty"`
	DataSourceID     string            `json:"dataSourceId,omitempty"`
	DataSourceConfig map[string]string `json:"dataSourceConfig,omitempty"`
	UpdateTime       string            `json:"updateTime,omitempty"`
}

type ScriptRequest struct {
	Name             string            `json:"name"`
	Type             string            `json:"type"`
	ScriptType       string            `json:"scriptType"`
	EditorLanguage   string            `json:"editorLanguage"`
	Dialect          string            `json:"dialect"`
	ParentID         *string           `json:"parentId"`
	Content          string            `json:"content"`
	Status           string            `json:"status"`
	Version          int               `json:"version"`
	DataSourceID     string            `json:"dataSourceId"`
	DataSourceConfig map[string]string `json:"dataSourceConfig"`
	Comment          string            `json:"comment"`
}

type ScriptVersion struct {
	ID         string `json:"id"`
	ScriptID   string `json:"scriptId"`
	Version    int    `json:"version"`
	Content    string `json:"content"`
	CreateTime string `json:"createTime"`
	Creator    string `json:"creator"`
	Comment    string `json:"comment"`
}

type RunResult struct {
	RunID  string           `json:"runId"`
	Status string           `json:"status"`
	Logs   []string         `json:"logs"`
	Data   []map[string]any `json:"data"`
}

type PublishResult struct {
	Success    bool   `json:"success"`
	ApprovalID string `json:"approvalId"`
	Message    string `json:"message"`
}

func NewService(db *pgxpool.Pool, logger *slog.Logger, driftClient *drift.Client, resolver DriftConnectionResolver) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{db: db, logger: logger, driftClient: driftClient, resolver: resolver}
}

func (service *Service) Bootstrap(ctx context.Context) error {
	folderID := "folder-sample-development"
	if _, err := service.db.Exec(ctx, `
		INSERT INTO scripts (id, name, type, status, version, created_by, updated_at)
		VALUES ($1, '样例脚本', 'folder', 'draft', 1, 'system', now())
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			type = EXCLUDED.type,
			updated_at = now()
	`, folderID); err != nil {
		return err
	}

	content := strings.Join([]string{
		"-- PostgreSQL 样例查询：订单明细",
		"SELECT",
		"  order_id,",
		"  user_id,",
		"  product_id,",
		"  amount,",
		"  order_time",
		"FROM dwd.dwd_order_detail",
		"ORDER BY order_time DESC",
		"LIMIT 20;",
	}, "\n")

	scriptID := "script-sample-order-detail"
	// 样例数据源仅在配置 DATAGOV_SAMPLE_DATABASE_URL 时由 metadata.Bootstrap 创建；
	// 干净库（DB-only 环境）不存在该行，硬绑 data_source_id 会踩 FK 导致启动失败，
	// 故先探存在性，缺失时置 NULL（列本身可空，ON DELETE SET NULL 语义一致）。
	var sampleDataSourceID *string
	var exists bool
	if err := service.db.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM data_sources WHERE id = 'ds-sample-postgresql' AND deleted_at IS NULL)`,
	).Scan(&exists); err != nil {
		return err
	}
	if exists {
		id := "ds-sample-postgresql"
		sampleDataSourceID = &id
	}
	if _, err := service.db.Exec(ctx, `
		INSERT INTO scripts (
			id, name, type, script_type, editor_language, dialect, parent_id,
			data_source_id, content, status, version, created_by, updated_at
		)
		VALUES ($1, 'sample_order_detail_query', 'sql', 'postgresql-sql', 'sql', 'postgresql', $2,
		        $4, $3, 'draft', 1, 'system', now())
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			type = EXCLUDED.type,
			script_type = EXCLUDED.script_type,
			editor_language = EXCLUDED.editor_language,
			dialect = EXCLUDED.dialect,
			parent_id = EXCLUDED.parent_id,
			data_source_id = EXCLUDED.data_source_id,
			content = EXCLUDED.content,
			updated_at = now()
	`, scriptID, folderID, content, sampleDataSourceID); err != nil {
		return err
	}

	_, err := service.db.Exec(ctx, `
		INSERT INTO script_versions (id, script_id, version, content, creator, comment)
		VALUES ('ver-sample-order-detail-1', $1, 1, $2, 'system', '初始化样例脚本')
		ON CONFLICT (script_id, version) DO NOTHING
	`, scriptID, content)
	return err
}

func (service *Service) ListScripts(ctx context.Context) ([]Script, error) {
	rows, err := service.db.Query(ctx, `
		SELECT id, name, type, script_type, editor_language, dialect, parent_id,
		       data_source_id, content, status, version, updated_at
		FROM scripts
		WHERE deleted_at IS NULL
		ORDER BY type = 'folder' DESC, parent_id NULLS FIRST, updated_at DESC, name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]Script, 0)
	for rows.Next() {
		item, err := scanScript(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) CreateScript(ctx context.Context, request ScriptRequest) (Script, error) {
	if strings.TrimSpace(request.Name) == "" {
		return Script{}, errors.New("script name is required")
	}
	if strings.TrimSpace(request.Type) == "" {
		request.Type = "sql"
	}

	scriptID := idutil.New("script")
	if request.Type == "folder" {
		scriptID = idutil.New("folder")
	}
	status := request.Status
	if status == "" {
		status = "draft"
	}

	dataSourceID := nullableString(request.DataSourceID)
	if _, err := service.db.Exec(ctx, `
		INSERT INTO scripts (
			id, name, type, script_type, editor_language, dialect, parent_id,
			data_source_id, content, status, version, created_by, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 1, 'admin', now())
	`, scriptID, request.Name, request.Type, request.ScriptType, request.EditorLanguage, request.Dialect, request.ParentID, dataSourceID, request.Content, status); err != nil {
		return Script{}, err
	}

	if request.Type != "folder" {
		if err := service.createVersion(ctx, scriptID, 1, request.Content, "admin", "Initial version"); err != nil {
			return Script{}, err
		}
	}

	return service.GetScript(ctx, scriptID)
}

func (service *Service) UpdateScript(ctx context.Context, id string, request ScriptRequest) (Script, error) {
	current, err := service.GetScript(ctx, id)
	if err != nil {
		return Script{}, err
	}

	name := firstNonEmpty(request.Name, current.Name)
	scriptType := firstNonEmpty(request.ScriptType, current.ScriptType)
	editorLanguage := firstNonEmpty(request.EditorLanguage, current.EditorLanguage)
	dialect := firstNonEmpty(request.Dialect, current.Dialect)
	status := firstNonEmpty(request.Status, current.Status)
	content := request.Content
	if content == "" {
		content = current.Content
	}
	dataSourceID := nullableString(request.DataSourceID)
	if request.DataSourceID == "" && current.DataSourceID != "" {
		dataSourceID = &current.DataSourceID
	}

	version := current.Version
	contentChanged := current.Type != "folder" && content != current.Content
	if contentChanged {
		version = current.Version + 1
	}

	commandTag, err := service.db.Exec(ctx, `
		UPDATE scripts
		SET name = $2,
		    script_type = $3,
		    editor_language = $4,
		    dialect = $5,
		    parent_id = $6,
		    data_source_id = $7,
		    content = $8,
		    status = $9,
		    version = $10,
		    updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL
	`, id, name, scriptType, editorLanguage, dialect, request.ParentID, dataSourceID, content, status, version)
	if err != nil {
		return Script{}, err
	}
	if commandTag.RowsAffected() == 0 {
		return Script{}, ErrScriptNotFound
	}

	if contentChanged {
		comment := firstNonEmpty(request.Comment, "保存脚本")
		if err := service.createVersion(ctx, id, version, content, "admin", comment); err != nil {
			return Script{}, err
		}
	}

	return service.GetScript(ctx, id)
}

func (service *Service) GetScript(ctx context.Context, id string) (Script, error) {
	row := service.db.QueryRow(ctx, `
		SELECT id, name, type, script_type, editor_language, dialect, parent_id,
		       data_source_id, content, status, version, updated_at
		FROM scripts
		WHERE id = $1 AND deleted_at IS NULL
	`, id)
	item, err := scanScript(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Script{}, ErrScriptNotFound
	}
	return item, err
}

func (service *Service) RunScript(ctx context.Context, id string) (RunResult, error) {
	script, err := service.GetScript(ctx, id)
	if err != nil {
		return RunResult{}, err
	}
	if script.Type == "folder" {
		return RunResult{}, errors.New("folder cannot run")
	}
	if strings.TrimSpace(script.Content) == "" {
		return RunResult{}, errors.New("script content is empty")
	}
	if !isSQLScript(script) {
		return RunResult{}, errors.New("当前仅支持 SQL 类脚本通过 Drift 执行")
	}
	if strings.TrimSpace(script.DataSourceID) == "" {
		return RunResult{}, errors.New("请先为脚本选择数据源")
	}
	if service.driftClient == nil || service.resolver == nil {
		return RunResult{}, errors.New("Drift 执行面未配置")
	}

	runID := idutil.New("run")
	startedAt := time.Now()
	logs := []string{"任务已启动", "脚本：" + script.Name}

	inst, connectionID, dialect, err := service.resolver.ResolveForExecution(ctx, script.DataSourceID)
	if err != nil {
		return service.recordFailedRun(ctx, id, runID, []string{
			"任务已启动",
			"解析 Drift 连接失败：" + err.Error(),
		}, err.Error())
	}
	logs = append(logs, fmt.Sprintf("Drift 实例：%s，connection_id=%d", inst.ID, connectionID))

	job, results, err := service.driftClient.RunQueryJob(ctx, inst, drift.CreateQueryJobRequest{
		ConnectionID: connectionID,
		SQL:          script.Content,
		Dialect:      mapScriptDialect(script, dialect),
		Limit:        100,
		ExternalRef:  "datagov:run:" + runID,
	}, queryJobPollTimeout)
	if err != nil {
		logs = append(logs, "执行失败："+err.Error())
		return service.recordFailedRun(ctx, id, runID, logs, err.Error())
	}

	logs = append(logs,
		fmt.Sprintf("Query Job %s 状态：%s", job.ID, job.Status),
		fmt.Sprintf("返回 %d 行", len(results.Items)),
	)
	if results.Truncated {
		logs = append(logs, "结果已截断（受 Drift 行数/字节限制）")
	}
	logs = append(logs, "执行完成。")

	logsJSON, _ := json.Marshal(logs)
	dataJSON, _ := json.Marshal(results.Items)
	finishedAt := time.Now()
	if _, err := service.db.Exec(ctx, `
		INSERT INTO script_runs (
			id, script_id, status, logs, result_preview, drift_query_job_id, drift_instance_id,
			started_at, finished_at
		)
		VALUES ($1, $2, 'succeeded', $3, $4, $5, $6, $7, $8)
	`, runID, id, logsJSON, dataJSON, job.ID, inst.ID, startedAt, finishedAt); err != nil {
		return RunResult{}, err
	}

	return RunResult{RunID: runID, Status: "succeeded", Logs: logs, Data: results.Items}, nil
}

func (service *Service) recordFailedRun(ctx context.Context, scriptID, runID string, logs []string, errMsg string) (RunResult, error) {
	logsJSON, _ := json.Marshal(logs)
	if _, err := service.db.Exec(ctx, `
		INSERT INTO script_runs (id, script_id, status, logs, result_preview, error_message, started_at, finished_at)
		VALUES ($1, $2, 'failed', $3, '[]', $4, now(), now())
	`, runID, scriptID, logsJSON, errMsg); err != nil {
		return RunResult{}, err
	}
	return RunResult{RunID: runID, Status: "failed", Logs: logs, Data: nil}, errors.New(errMsg)
}

func isSQLScript(script Script) bool {
	if script.Type == "sql" {
		return true
	}
	st := strings.ToLower(script.ScriptType)
	return strings.Contains(st, "sql")
}

func mapScriptDialect(script Script, fallback string) string {
	d := strings.ToLower(strings.TrimSpace(script.Dialect))
	if d != "" {
		if strings.Contains(d, "mysql") {
			return "mysql"
		}
		return "postgresql"
	}
	st := strings.ToLower(script.ScriptType)
	if strings.Contains(st, "mysql") {
		return "mysql"
	}
	return fallback
}

func (service *Service) PublishScript(ctx context.Context, id string) (PublishResult, error) {
	commandTag, err := service.db.Exec(ctx, `
		UPDATE scripts
		SET status = 'approving', updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL AND type <> 'folder'
	`, id)
	if err != nil {
		return PublishResult{}, err
	}
	if commandTag.RowsAffected() == 0 {
		return PublishResult{}, ErrScriptNotFound
	}

	return PublishResult{
		Success:    true,
		ApprovalID: idutil.New("approval"),
		Message:    "Submitted to approval flow",
	}, nil
}

func (service *Service) ListVersions(ctx context.Context, scriptID string) ([]ScriptVersion, error) {
	rows, err := service.db.Query(ctx, `
		SELECT id, script_id, version, content, created_at, creator, comment
		FROM script_versions
		WHERE script_id = $1
		ORDER BY version DESC
	`, scriptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]ScriptVersion, 0)
	for rows.Next() {
		var item ScriptVersion
		var createdAt time.Time
		if err := rows.Scan(&item.ID, &item.ScriptID, &item.Version, &item.Content, &createdAt, &item.Creator, &item.Comment); err != nil {
			return nil, err
		}
		item.CreateTime = createdAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) createVersion(ctx context.Context, scriptID string, version int, content string, creator string, comment string) error {
	_, err := service.db.Exec(ctx, `
		INSERT INTO script_versions (id, script_id, version, content, creator, comment)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (script_id, version) DO NOTHING
	`, idutil.New("ver"), scriptID, version, content, creator, comment)
	return err
}

type scriptScanner interface {
	Scan(dest ...any) error
}

func scanScript(row scriptScanner) (Script, error) {
	var item Script
	var parentID *string
	var dataSourceID *string
	var updatedAt time.Time
	err := row.Scan(
		&item.ID,
		&item.Name,
		&item.Type,
		&item.ScriptType,
		&item.EditorLanguage,
		&item.Dialect,
		&parentID,
		&dataSourceID,
		&item.Content,
		&item.Status,
		&item.Version,
		&updatedAt,
	)
	if err != nil {
		return Script{}, err
	}
	item.ParentID = parentID
	if dataSourceID != nil {
		item.DataSourceID = *dataSourceID
	}
	item.DataSourceConfig = map[string]string{}
	item.UpdateTime = updatedAt.UTC().Format("2006-01-02 15:04:05")
	return item, nil
}

func nullableString(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
