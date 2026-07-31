package server

// FE_NO_BE 补齐批次 1：元数据查询 / 维护工作台 / 元数据模型 / 元数据采集。
// 数据表由 000022_metadata_expansion.sql 建立；handler 跟随 quality 内联风格，
// 查询逻辑抽为包级函数（expansionDB 接口）以便 pgxmock 单测注入。

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"datagov/backend/internal/modules/metadata"
	"datagov/backend/internal/platform/httpx"
	"datagov/backend/internal/platform/idutil"
)

// expansionDB 是 *pgxpool.Pool 的最小子集，pgxmock.PgxPoolIface 同样满足。
type expansionDB interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// ── 元数据查询（热词 + 保存查询） ───────────────────────────────────

type metadataHotKeyword struct {
	ID      string `json:"id"`
	Keyword string `json:"keyword"`
	Heat    int    `json:"heat"`
}

type metadataSavedQuery struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Keyword     string `json:"keyword"`
	Description string `json:"description"`
	Count       int    `json:"count"`
}

func queryMetadataQueryData(ctx context.Context, db expansionDB) (map[string]any, error) {
	rows, err := db.Query(ctx, `SELECT id, keyword, heat FROM metadata_hot_keywords ORDER BY sort_order`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hotKeywords := make([]metadataHotKeyword, 0)
	for rows.Next() {
		var row metadataHotKeyword
		if err := rows.Scan(&row.ID, &row.Keyword, &row.Heat); err != nil {
			return nil, err
		}
		hotKeywords = append(hotKeywords, row)
	}
	rows.Close()

	rows, err = db.Query(ctx, `SELECT id, name, keyword, description, hit_count FROM metadata_saved_queries ORDER BY hit_count DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	savedQueries := make([]metadataSavedQuery, 0)
	for rows.Next() {
		var row metadataSavedQuery
		if err := rows.Scan(&row.ID, &row.Name, &row.Keyword, &row.Description, &row.Count); err != nil {
			return nil, err
		}
		savedQueries = append(savedQueries, row)
	}
	return map[string]any{"hotKeywords": hotKeywords, "savedQueries": savedQueries}, nil
}

func (server *Server) handleMetadataQueryData(w http.ResponseWriter, r *http.Request) {
	data, err := queryMetadataQueryData(r.Context(), server.deps.DB)
	if err != nil {
		server.deps.Logger.Error("query metadata query data failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询元数据检索数据失败")
		return
	}
	httpx.Success(w, data)
}

// ── 元数据维护工作台 ────────────────────────────────────────────────

type maintainStatItem struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Value  int    `json:"value"`
	Unit   string `json:"unit"`
	Change string `json:"change"`
	Color  string `json:"color"`
	Icon   string `json:"icon"`
}

type maintainAssetRow struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	CnName       string          `json:"cnName"`
	Layer        string          `json:"layer"`
	Domain       string          `json:"domain"`
	Owner        string          `json:"owner"`
	Department   string          `json:"department"`
	Status       string          `json:"status"`
	Completeness int             `json:"completeness"`
	UpdateTime   string          `json:"updateTime"`
	IssueCount   int             `json:"issueCount"`
	Database     string          `json:"database"`
	Description  string          `json:"description"`
	Tags         []string        `json:"tags"`
	Issues       []string        `json:"issues"`
	Fields       json.RawMessage `json:"fields"`
	Timeline     json.RawMessage `json:"timeline"`
}

type maintainWorkOrderRow struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	AssetName string `json:"assetName"`
	Assignee  string `json:"assignee"`
	Priority  string `json:"priority"`
	Status    string `json:"status"`
	DueDate   string `json:"dueDate"`
	Source    string `json:"source"`
	Progress  int    `json:"progress"`
}

type maintainSnapshotRow struct {
	ID            string `json:"id"`
	AssetName     string `json:"assetName"`
	Version       string `json:"version"`
	ChangedFields int    `json:"changedFields"`
	ChangedBy     string `json:"changedBy"`
	CreatedAt     string `json:"createdAt"`
	Summary       string `json:"summary"`
	Type          string `json:"type"`
}

func queryMetadataMaintainData(ctx context.Context, db expansionDB) (map[string]any, error) {
	rows, err := db.Query(ctx, `SELECT id, name, cn_name, layer, domain, owner, department, status, completeness, update_time, issue_count, database_name, description, tags, issues, fields, timeline FROM metadata_maintain_assets ORDER BY update_time DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	assets := make([]maintainAssetRow, 0)
	for rows.Next() {
		var row maintainAssetRow
		if err := rows.Scan(&row.ID, &row.Name, &row.CnName, &row.Layer, &row.Domain, &row.Owner, &row.Department, &row.Status, &row.Completeness, &row.UpdateTime, &row.IssueCount, &row.Database, &row.Description, &row.Tags, &row.Issues, &row.Fields, &row.Timeline); err != nil {
			return nil, err
		}
		assets = append(assets, row)
	}
	rows.Close()

	rows, err = db.Query(ctx, `SELECT id, title, asset_name, assignee, priority, status, due_date, source, progress FROM metadata_work_orders ORDER BY priority`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	workOrders := make([]maintainWorkOrderRow, 0)
	for rows.Next() {
		var row maintainWorkOrderRow
		if err := rows.Scan(&row.ID, &row.Title, &row.AssetName, &row.Assignee, &row.Priority, &row.Status, &row.DueDate, &row.Source, &row.Progress); err != nil {
			return nil, err
		}
		workOrders = append(workOrders, row)
	}
	rows.Close()

	rows, err = db.Query(ctx, `SELECT id, asset_name, version, changed_fields, changed_by, created_at, summary, snapshot_type FROM metadata_snapshots ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	snapshots := make([]maintainSnapshotRow, 0)
	for rows.Next() {
		var row maintainSnapshotRow
		if err := rows.Scan(&row.ID, &row.AssetName, &row.Version, &row.ChangedFields, &row.ChangedBy, &row.CreatedAt, &row.Summary, &row.Type); err != nil {
			return nil, err
		}
		snapshots = append(snapshots, row)
	}

	// stats 由表数据聚合计算；label/unit/change/color/icon 为展示元数据。
	pendingAssets, openOrders, avgCompleteness := 0, 0, 0
	for _, asset := range assets {
		if asset.Status != "completed" {
			pendingAssets++
		}
		avgCompleteness += asset.Completeness
	}
	if len(assets) > 0 {
		avgCompleteness /= len(assets)
	}
	for _, order := range workOrders {
		if order.Status != "done" {
			openOrders++
		}
	}
	stats := []maintainStatItem{
		{ID: "stat-pending", Label: "待维护资产", Value: pendingAssets, Unit: "个", Change: "+2 今日", Color: "from-cyan-400 to-blue-500", Icon: "🧩"},
		{ID: "stat-orders", Label: "进行中工单", Value: openOrders, Unit: "单", Change: "-1 今日", Color: "from-amber-400 to-orange-500", Icon: "📮"},
		{ID: "stat-completeness", Label: "平均完整度", Value: avgCompleteness, Unit: "%", Change: "+3% 本周", Color: "from-emerald-400 to-teal-500", Icon: "✅"},
		{ID: "stat-snapshots", Label: "版本快照", Value: len(snapshots), Unit: "份", Change: "+4 本周", Color: "from-violet-400 to-purple-500", Icon: "🕘"},
	}
	return map[string]any{"stats": stats, "assets": assets, "workOrders": workOrders, "snapshots": snapshots}, nil
}

func (server *Server) handleMetadataMaintainData(w http.ResponseWriter, r *http.Request) {
	data, err := queryMetadataMaintainData(r.Context(), server.deps.DB)
	if err != nil {
		server.deps.Logger.Error("query metadata maintain data failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询元数据维护数据失败")
		return
	}
	httpx.Success(w, data)
}

// ── 元数据模型 ──────────────────────────────────────────────────────

type metadataModelRow struct {
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	Version       string          `json:"version"`
	Type          string          `json:"type"`
	Domain        string          `json:"domain"`
	Description   string          `json:"description"`
	Entities      json.RawMessage `json:"entities"`
	Relationships json.RawMessage `json:"relationships"`
}

func queryMetadataModels(ctx context.Context, db expansionDB) ([]metadataModelRow, error) {
	rows, err := db.Query(ctx, `SELECT id, name, version, model_type, domain, description, entities, relationships FROM metadata_models ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]metadataModelRow, 0)
	for rows.Next() {
		var row metadataModelRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Version, &row.Type, &row.Domain, &row.Description, &row.Entities, &row.Relationships); err != nil {
			return nil, err
		}
		items = append(items, row)
	}
	return items, nil
}

func (server *Server) handleListMetadataModels(w http.ResponseWriter, r *http.Request) {
	items, err := queryMetadataModels(r.Context(), server.deps.DB)
	if err != nil {
		server.deps.Logger.Error("list metadata models failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询元数据模型失败")
		return
	}
	httpx.Success(w, items)
}

type updateMetadataModelRequest struct {
	Name          *string          `json:"name"`
	Domain        *string          `json:"domain"`
	Description   *string          `json:"description"`
	Entities      *json.RawMessage `json:"entities"`
	Relationships *json.RawMessage `json:"relationships"`
}

func updateMetadataModel(ctx context.Context, db expansionDB, id string, req updateMetadataModelRequest) (*metadataModelRow, error) {
	var row metadataModelRow
	err := db.QueryRow(ctx, `SELECT id, name, version, model_type, domain, description, entities, relationships FROM metadata_models WHERE id = $1`, id).
		Scan(&row.ID, &row.Name, &row.Version, &row.Type, &row.Domain, &row.Description, &row.Entities, &row.Relationships)
	if err != nil {
		return nil, err
	}
	if req.Name != nil {
		row.Name = *req.Name
	}
	if req.Domain != nil {
		row.Domain = *req.Domain
	}
	if req.Description != nil {
		row.Description = *req.Description
	}
	if req.Entities != nil {
		row.Entities = *req.Entities
	}
	if req.Relationships != nil {
		row.Relationships = *req.Relationships
	}
	_, err = db.Exec(ctx,
		`UPDATE metadata_models SET name = $2, domain = $3, description = $4, entities = $5, relationships = $6, updated_at = now() WHERE id = $1`,
		id, row.Name, row.Domain, row.Description, row.Entities, row.Relationships)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (server *Server) handleUpdateMetadataModel(w http.ResponseWriter, r *http.Request) {
	var req updateMetadataModelRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "模型更新请求格式错误")
		return
	}
	row, err := updateMetadataModel(r.Context(), server.deps.DB, r.PathValue("id"), req)
	if err != nil {
		if err == pgx.ErrNoRows {
			httpx.Error(w, http.StatusNotFound, 404, "元数据模型不存在")
			return
		}
		server.deps.Logger.Error("update metadata model failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新元数据模型失败")
		return
	}
	httpx.Success(w, row)
}

// ── 元数据采集 ──────────────────────────────────────────────────────

type collectTaskRow struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	DataSource    string   `json:"dataSource"`
	DataSourceID  string   `json:"dataSourceId"`
	DsType        string   `json:"dsType"`
	Scope         string   `json:"scope"`
	ScopeDetail   string   `json:"scopeDetail"`
	CollectType   string   `json:"collectType"`
	Schedule      string   `json:"schedule"`
	ScheduleType  string   `json:"scheduleType"`
	ScheduleValue string   `json:"scheduleValue"`
	Status        string   `json:"status"`
	LastRun       string   `json:"lastRun"`
	NextRun       string   `json:"nextRun"`
	Duration      string   `json:"duration"`
	TableCount    int      `json:"tableCount"`
	FieldCount    int      `json:"fieldCount"`
	Progress      *int     `json:"progress,omitempty"`
	Owner         string   `json:"owner"`
	CreatedAt     string   `json:"createdAt"`
	Tags          []string `json:"tags"`
}

const collectTaskColumns = `id, name, data_source, COALESCE(data_source_id, ''), ds_type, scope, scope_detail, collect_type, schedule, schedule_type, schedule_value, status, last_run, next_run, duration, table_count, field_count, progress, owner, created_at, tags`

func scanCollectTask(row interface{ Scan(dest ...any) error }) (collectTaskRow, error) {
	var item collectTaskRow
	err := row.Scan(&item.ID, &item.Name, &item.DataSource, &item.DataSourceID, &item.DsType, &item.Scope, &item.ScopeDetail, &item.CollectType, &item.Schedule, &item.ScheduleType, &item.ScheduleValue, &item.Status, &item.LastRun, &item.NextRun, &item.Duration, &item.TableCount, &item.FieldCount, &item.Progress, &item.Owner, &item.CreatedAt, &item.Tags)
	return item, err
}

func queryCollectTasks(ctx context.Context, db expansionDB, keyword, status string) ([]collectTaskRow, error) {
	sql := `SELECT ` + collectTaskColumns + ` FROM metadata_collect_tasks WHERE 1=1`
	args := []any{}
	if keyword != "" {
		args = append(args, "%"+keyword+"%")
		sql += ` AND (name ILIKE $1 OR data_source ILIKE $1)`
	}
	if status != "" {
		args = append(args, status)
		if len(args) == 1 {
			sql += ` AND status = $1`
		} else {
			sql += ` AND status = $2`
		}
	}
	sql += ` ORDER BY created_at DESC`
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]collectTaskRow, 0)
	for rows.Next() {
		row, err := scanCollectTask(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, row)
	}
	return items, nil
}

func (server *Server) handleListCollectTasks(w http.ResponseWriter, r *http.Request) {
	items, err := queryCollectTasks(r.Context(), server.deps.DB, r.URL.Query().Get("keyword"), r.URL.Query().Get("status"))
	if err != nil {
		server.deps.Logger.Error("list collect tasks failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询采集任务失败")
		return
	}
	httpx.Success(w, items)
}

type createCollectTaskRequest struct {
	Name          string   `json:"name"`
	DataSource    string   `json:"dataSource"`
	DataSourceID  string   `json:"dataSourceId"`
	DsType        string   `json:"dsType"`
	Scope         string   `json:"scope"`
	ScopeDetail   string   `json:"scopeDetail"`
	CollectType   string   `json:"collectType"`
	Schedule      string   `json:"schedule"`
	ScheduleType  string   `json:"scheduleType"`
	ScheduleValue string   `json:"scheduleValue"`
	Owner         string   `json:"owner"`
	Tags          []string `json:"tags"`
}

var (
	errCollectDataSourceMissing = errors.New("collect data source missing")
	errCollectScheduleInvalid   = errors.New("collect schedule invalid")
)

var collectScheduleTypes = map[string]bool{"manual": true, "interval": true, "daily": true}

// resolveCollectDataSource 校验数据源存在，并返回登记的展示名与类型（回填 data_source/ds_type 展示列）。
func resolveCollectDataSource(ctx context.Context, db expansionDB, id string) (name, dsType string, err error) {
	err = db.QueryRow(ctx, `SELECT name, type FROM data_sources WHERE id = $1`, id).Scan(&name, &dsType)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", errCollectDataSourceMissing
	}
	return name, dsType, err
}

// collectScheduleFields 计算结构化调度的落库字段：next_run_at（manual 为 NULL）与 next_run 展示文本。
func collectScheduleFields(scheduleType, scheduleValue string) (nextRunAt any, nextRun string, err error) {
	if !collectScheduleTypes[scheduleType] {
		return nil, "", errCollectScheduleInvalid
	}
	if scheduleType == "manual" {
		return nil, "手动触发", nil
	}
	next, ok := metadata.ComputeNextCollectRun(scheduleType, scheduleValue, time.Now())
	if !ok {
		return nil, "", errCollectScheduleInvalid
	}
	return next.UTC(), next.Format("2006-01-02 15:04"), nil
}

func createCollectTask(ctx context.Context, db expansionDB, req createCollectTaskRequest) (*collectTaskRow, error) {
	row := collectTaskRow{
		ID: idutil.New("mct_"), Name: req.Name, DataSource: req.DataSource, DataSourceID: req.DataSourceID,
		DsType: req.DsType, Scope: req.Scope, ScopeDetail: req.ScopeDetail, CollectType: req.CollectType,
		Schedule: req.Schedule, ScheduleType: req.ScheduleType, ScheduleValue: req.ScheduleValue,
		Status: "waiting", LastRun: "—", Duration: "—",
		Owner: req.Owner, CreatedAt: time.Now().Format("2006-01-02"), Tags: req.Tags,
	}
	if row.ScheduleType == "" {
		row.ScheduleType = "manual"
	}
	// 绑定真实数据源：校验存在性，并以数据源登记信息覆盖展示列。
	if row.DataSourceID != "" {
		dsName, dsType, err := resolveCollectDataSource(ctx, db, row.DataSourceID)
		if err != nil {
			return nil, err
		}
		row.DataSource = dsName
		row.DsType = dsType
	}
	nextRunAt, nextRun, err := collectScheduleFields(row.ScheduleType, row.ScheduleValue)
	if err != nil {
		return nil, err
	}
	row.NextRun = nextRun
	if row.DsType == "" {
		row.DsType = "MySQL"
	}
	if row.Scope == "" {
		row.Scope = "全库"
	}
	if row.CollectType == "" {
		row.CollectType = "full"
	}
	if row.Tags == nil {
		row.Tags = []string{}
	}
	var dataSourceID any
	if row.DataSourceID != "" {
		dataSourceID = row.DataSourceID
	}
	_, err = db.Exec(ctx,
		`INSERT INTO metadata_collect_tasks (id, name, data_source, ds_type, scope, scope_detail, collect_type, schedule, status, last_run, next_run, duration, table_count, field_count, owner, created_at, tags, data_source_id, schedule_type, schedule_value, next_run_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)`,
		row.ID, row.Name, row.DataSource, row.DsType, row.Scope, row.ScopeDetail, row.CollectType,
		row.Schedule, row.Status, row.LastRun, row.NextRun, row.Duration, row.TableCount, row.FieldCount,
		row.Owner, row.CreatedAt, row.Tags, dataSourceID, row.ScheduleType, row.ScheduleValue, nextRunAt)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (server *Server) handleCreateCollectTask(w http.ResponseWriter, r *http.Request) {
	var req createCollectTaskRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "采集任务请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "采集任务名称不能为空")
		return
	}
	row, err := createCollectTask(r.Context(), server.deps.DB, req)
	if err != nil {
		switch {
		case errors.Is(err, errCollectDataSourceMissing):
			httpx.Error(w, http.StatusBadRequest, 400, "数据源不存在，请重新选择")
		case errors.Is(err, errCollectScheduleInvalid):
			httpx.Error(w, http.StatusBadRequest, 400, "调度配置无效：interval 需为正整数分钟，daily 需为 HH:MM")
		default:
			server.deps.Logger.Error("create collect task failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "创建采集任务失败")
		}
		return
	}
	httpx.Success(w, row)
}

var collectTaskStatuses = map[string]bool{
	"running": true, "success": true, "failed": true, "waiting": true, "paused": true,
}

func updateCollectTaskStatus(ctx context.Context, db expansionDB, id, status string) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE metadata_collect_tasks SET status = $2 WHERE id = $1`, id, status)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (server *Server) handleUpdateCollectTaskStatus(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "状态请求格式错误")
		return
	}
	if !collectTaskStatuses[req.Status] {
		httpx.Error(w, http.StatusBadRequest, 400, "非法的采集任务状态")
		return
	}
	ok, err := updateCollectTaskStatus(r.Context(), server.deps.DB, r.PathValue("id"), req.Status)
	if err != nil {
		server.deps.Logger.Error("update collect task status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新采集任务状态失败")
		return
	}
	if !ok {
		httpx.Error(w, http.StatusNotFound, 404, "采集任务不存在")
		return
	}
	httpx.Success(w, map[string]any{"id": r.PathValue("id"), "status": req.Status})
}

// handleRunCollectTask 触发一次采集：同步返回运行记录 ID，实际执行在后台由 Drift 完成。
func (server *Server) handleRunCollectTask(w http.ResponseWriter, r *http.Request) {
	start, err := server.metadata.StartCollectTask(r.Context(), r.PathValue("id"), "manual")
	if err != nil {
		switch {
		case errors.Is(err, metadata.ErrCollectTaskNotFound):
			httpx.Error(w, http.StatusNotFound, 404, "采集任务不存在")
		case errors.Is(err, metadata.ErrCollectTaskRunning):
			httpx.Error(w, http.StatusConflict, 409, "采集任务正在运行中，请稍候再试")
		default:
			server.deps.Logger.Error("run collect task failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "触发采集任务失败")
		}
		return
	}
	httpx.Success(w, start)
}

type updateCollectTaskRequest struct {
	Name          *string   `json:"name"`
	DataSourceID  *string   `json:"dataSourceId"`
	Scope         *string   `json:"scope"`
	ScopeDetail   *string   `json:"scopeDetail"`
	CollectType   *string   `json:"collectType"`
	Schedule      *string   `json:"schedule"`
	ScheduleType  *string   `json:"scheduleType"`
	ScheduleValue *string   `json:"scheduleValue"`
	Owner         *string   `json:"owner"`
	Tags          *[]string `json:"tags"`
}

func updateCollectTask(ctx context.Context, db expansionDB, id string, req updateCollectTaskRequest) (*collectTaskRow, error) {
	row, err := scanCollectTask(db.QueryRow(ctx, `SELECT `+collectTaskColumns+` FROM metadata_collect_tasks WHERE id = $1`, id))
	if err != nil {
		return nil, err
	}
	if req.Name != nil {
		row.Name = *req.Name
	}
	if req.DataSourceID != nil {
		row.DataSourceID = *req.DataSourceID
		if row.DataSourceID != "" {
			dsName, dsType, err := resolveCollectDataSource(ctx, db, row.DataSourceID)
			if err != nil {
				return nil, err
			}
			row.DataSource = dsName
			row.DsType = dsType
		}
	}
	if req.Scope != nil {
		row.Scope = *req.Scope
	}
	if req.ScopeDetail != nil {
		row.ScopeDetail = *req.ScopeDetail
	}
	if req.CollectType != nil {
		row.CollectType = *req.CollectType
	}
	if req.Schedule != nil {
		row.Schedule = *req.Schedule
	}
	if req.ScheduleType != nil {
		row.ScheduleType = *req.ScheduleType
	}
	if req.ScheduleValue != nil {
		row.ScheduleValue = *req.ScheduleValue
	}
	if req.Owner != nil {
		row.Owner = *req.Owner
	}
	if req.Tags != nil {
		row.Tags = *req.Tags
	}
	// 调度配置变更后重算 next_run_at（manual 摘除调度）。
	nextRunAt, nextRun, err := collectScheduleFields(row.ScheduleType, row.ScheduleValue)
	if err != nil {
		return nil, err
	}
	row.NextRun = nextRun
	var dataSourceID any
	if row.DataSourceID != "" {
		dataSourceID = row.DataSourceID
	}
	_, err = db.Exec(ctx, `
		UPDATE metadata_collect_tasks
		SET name = $2, data_source = $3, data_source_id = $4, ds_type = $5, scope = $6, scope_detail = $7,
		    collect_type = $8, schedule = $9, schedule_type = $10, schedule_value = $11,
		    next_run = $12, next_run_at = $13, owner = $14, tags = $15
		WHERE id = $1`,
		id, row.Name, row.DataSource, dataSourceID, row.DsType, row.Scope, row.ScopeDetail,
		row.CollectType, row.Schedule, row.ScheduleType, row.ScheduleValue,
		row.NextRun, nextRunAt, row.Owner, row.Tags)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (server *Server) handleUpdateCollectTask(w http.ResponseWriter, r *http.Request) {
	var req updateCollectTaskRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "采集任务更新请求格式错误")
		return
	}
	row, err := updateCollectTask(r.Context(), server.deps.DB, r.PathValue("id"), req)
	if err != nil {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			httpx.Error(w, http.StatusNotFound, 404, "采集任务不存在")
		case errors.Is(err, errCollectDataSourceMissing):
			httpx.Error(w, http.StatusBadRequest, 400, "数据源不存在，请重新选择")
		case errors.Is(err, errCollectScheduleInvalid):
			httpx.Error(w, http.StatusBadRequest, 400, "调度配置无效：interval 需为正整数分钟，daily 需为 HH:MM")
		default:
			server.deps.Logger.Error("update collect task failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "更新采集任务失败")
		}
		return
	}
	httpx.Success(w, row)
}

type collectRecordRow struct {
	ID            string `json:"id"`
	TaskID        string `json:"taskId"`
	TaskName      string `json:"taskName"`
	DataSource    string `json:"dataSource"`
	DsType        string `json:"dsType"`
	StartTime     string `json:"startTime"`
	EndTime       string `json:"endTime"`
	Duration      string `json:"duration"`
	Status        string `json:"status"`
	TableCount    int    `json:"tableCount"`
	FieldCount    int    `json:"fieldCount"`
	NewTables     int    `json:"newTables"`
	UpdatedTables int    `json:"updatedTables"`
	ErrorMsg      string `json:"errorMsg,omitempty"`
	TriggerType   string `json:"triggerType"`
}

func queryCollectRecords(ctx context.Context, db expansionDB, taskID string) ([]collectRecordRow, error) {
	sql := `SELECT id, task_id, task_name, data_source, ds_type, start_time, end_time, duration, status, table_count, field_count, new_tables, updated_tables, error_msg, trigger_type FROM metadata_collect_records`
	args := []any{}
	if taskID != "" {
		sql += ` WHERE task_id = $1`
		args = append(args, taskID)
	}
	sql += ` ORDER BY start_time DESC`
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]collectRecordRow, 0)
	for rows.Next() {
		var row collectRecordRow
		if err := rows.Scan(&row.ID, &row.TaskID, &row.TaskName, &row.DataSource, &row.DsType, &row.StartTime, &row.EndTime, &row.Duration, &row.Status, &row.TableCount, &row.FieldCount, &row.NewTables, &row.UpdatedTables, &row.ErrorMsg, &row.TriggerType); err != nil {
			return nil, err
		}
		items = append(items, row)
	}
	return items, nil
}

func (server *Server) handleListCollectRecords(w http.ResponseWriter, r *http.Request) {
	items, err := queryCollectRecords(r.Context(), server.deps.DB, r.URL.Query().Get("taskId"))
	if err != nil {
		server.deps.Logger.Error("list collect records failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询采集记录失败")
		return
	}
	httpx.Success(w, items)
}

type collectRuleRow struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Pattern     string `json:"pattern"`
	Scope       string `json:"scope"`
	Enabled     bool   `json:"enabled"`
	Description string `json:"description"`
	TaskID      string `json:"taskId"`
}

func queryCollectRules(ctx context.Context, db expansionDB) ([]collectRuleRow, error) {
	rows, err := db.Query(ctx, `SELECT id, name, rule_type, pattern, scope, enabled, description, task_id FROM metadata_collect_rules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]collectRuleRow, 0)
	for rows.Next() {
		var row collectRuleRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Type, &row.Pattern, &row.Scope, &row.Enabled, &row.Description, &row.TaskID); err != nil {
			return nil, err
		}
		items = append(items, row)
	}
	return items, nil
}

func (server *Server) handleListCollectRules(w http.ResponseWriter, r *http.Request) {
	items, err := queryCollectRules(r.Context(), server.deps.DB)
	if err != nil {
		server.deps.Logger.Error("list collect rules failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询采集规则失败")
		return
	}
	httpx.Success(w, items)
}

var (
	collectRuleTypes  = map[string]bool{"include": true, "exclude": true}
	collectRuleScopes = map[string]bool{"table": true, "field": true, "database": true}
)

type collectRuleRequest struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Pattern     string `json:"pattern"`
	Scope       string `json:"scope"`
	Enabled     *bool  `json:"enabled"`
	Description string `json:"description"`
	TaskID      string `json:"taskId"`
}

func (req collectRuleRequest) validate() string {
	if req.Name == "" {
		return "规则名称不能为空"
	}
	if req.Pattern == "" {
		return "规则匹配模式不能为空"
	}
	if !collectRuleTypes[req.Type] {
		return "规则类型仅支持 include/exclude"
	}
	if !collectRuleScopes[req.Scope] {
		return "规则作用域仅支持 table/field/database"
	}
	return ""
}

func createCollectRule(ctx context.Context, db expansionDB, req collectRuleRequest) (*collectRuleRow, error) {
	row := collectRuleRow{
		ID: idutil.New("mcl_"), Name: req.Name, Type: req.Type, Pattern: req.Pattern,
		Scope: req.Scope, Enabled: true, Description: req.Description, TaskID: req.TaskID,
	}
	if req.Enabled != nil {
		row.Enabled = *req.Enabled
	}
	_, err := db.Exec(ctx,
		`INSERT INTO metadata_collect_rules (id, name, rule_type, pattern, scope, enabled, description, task_id) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		row.ID, row.Name, row.Type, row.Pattern, row.Scope, row.Enabled, row.Description, row.TaskID)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (server *Server) handleCreateCollectRule(w http.ResponseWriter, r *http.Request) {
	var req collectRuleRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "采集规则请求格式错误")
		return
	}
	if msg := req.validate(); msg != "" {
		httpx.Error(w, http.StatusBadRequest, 400, msg)
		return
	}
	row, err := createCollectRule(r.Context(), server.deps.DB, req)
	if err != nil {
		server.deps.Logger.Error("create collect rule failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "创建采集规则失败")
		return
	}
	httpx.Success(w, row)
}

func updateCollectRule(ctx context.Context, db expansionDB, id string, req collectRuleRequest) (*collectRuleRow, error) {
	row := collectRuleRow{ID: id, Name: req.Name, Type: req.Type, Pattern: req.Pattern, Scope: req.Scope, Enabled: true, Description: req.Description, TaskID: req.TaskID}
	if req.Enabled != nil {
		row.Enabled = *req.Enabled
	}
	tag, err := db.Exec(ctx,
		`UPDATE metadata_collect_rules SET name = $2, rule_type = $3, pattern = $4, scope = $5, enabled = $6, description = $7, task_id = $8 WHERE id = $1`,
		id, row.Name, row.Type, row.Pattern, row.Scope, row.Enabled, row.Description, row.TaskID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, pgx.ErrNoRows
	}
	return &row, nil
}

func (server *Server) handleUpdateCollectRule(w http.ResponseWriter, r *http.Request) {
	var req collectRuleRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "采集规则请求格式错误")
		return
	}
	if msg := req.validate(); msg != "" {
		httpx.Error(w, http.StatusBadRequest, 400, msg)
		return
	}
	row, err := updateCollectRule(r.Context(), server.deps.DB, r.PathValue("id"), req)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.Error(w, http.StatusNotFound, 404, "采集规则不存在")
			return
		}
		server.deps.Logger.Error("update collect rule failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新采集规则失败")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleDeleteCollectRule(w http.ResponseWriter, r *http.Request) {
	tag, err := server.deps.DB.Exec(r.Context(), `DELETE FROM metadata_collect_rules WHERE id = $1`, r.PathValue("id"))
	if err != nil {
		server.deps.Logger.Error("delete collect rule failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "删除采集规则失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "采集规则不存在")
		return
	}
	httpx.Success(w, map[string]any{"id": r.PathValue("id"), "deleted": true})
}

func (server *Server) handleToggleCollectRule(w http.ResponseWriter, r *http.Request) {
	var enabled bool
	err := server.deps.DB.QueryRow(r.Context(),
		`UPDATE metadata_collect_rules SET enabled = NOT enabled WHERE id = $1 RETURNING enabled`,
		r.PathValue("id")).Scan(&enabled)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.Error(w, http.StatusNotFound, 404, "采集规则不存在")
			return
		}
		server.deps.Logger.Error("toggle collect rule failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "切换采集规则状态失败")
		return
	}
	httpx.Success(w, map[string]any{"id": r.PathValue("id"), "enabled": enabled})
}
