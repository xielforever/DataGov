package server

// FE_NO_BE 补齐批次 2：数据建模 / 数据同步 / 实时计算（Flink）+ DAG 无 id 回退变体。
// 数据表由 000023_development_dashboard.sql 建立；跟随批次 1 模式，
// 查询逻辑抽为包级函数（expansionDB 接口）以便 pgxmock 单测注入。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"datagov/backend/internal/platform/httpx"
	"datagov/backend/internal/platform/idutil"
)

// ── 数据建模 ────────────────────────────────────────────────────────

type devModelRow struct {
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	CnName        string          `json:"cnName"`
	Layer         string          `json:"layer"`
	Domain        string          `json:"domain"`
	Status        string          `json:"status"`
	Owner         string          `json:"owner"`
	UpdateTime    string          `json:"updateTime"`
	DataSourceID  string          `json:"dataSourceId"`
	PartitionType string          `json:"partitionType"`
	Lifecycle     int             `json:"lifecycle"`
	Description   string          `json:"description"`
	SyncStatus    string          `json:"syncStatus"`
	Fields        json.RawMessage `json:"fields"`
}

const devModelColumns = `id, name, cn_name, layer, domain, status, owner, update_time, data_source_id, partition_type, lifecycle, description, sync_status, fields`

func scanDevModel(row pgx.Row, m *devModelRow) error {
	return row.Scan(&m.ID, &m.Name, &m.CnName, &m.Layer, &m.Domain, &m.Status, &m.Owner, &m.UpdateTime,
		&m.DataSourceID, &m.PartitionType, &m.Lifecycle, &m.Description, &m.SyncStatus, &m.Fields)
}

func queryDevModels(ctx context.Context, db expansionDB) ([]devModelRow, error) {
	rows, err := db.Query(ctx, `SELECT `+devModelColumns+` FROM dev_models ORDER BY update_time DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]devModelRow, 0)
	for rows.Next() {
		var m devModelRow
		if err := scanDevModel(rows, &m); err != nil {
			return nil, err
		}
		items = append(items, m)
	}
	return items, rows.Err()
}

func (server *Server) handleListDevModels(w http.ResponseWriter, r *http.Request) {
	items, err := queryDevModels(r.Context(), server.deps.DB)
	if err != nil {
		server.deps.Logger.Error("query dev models failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询模型列表失败")
		return
	}
	httpx.Success(w, items)
}

type createDevModelRequest struct {
	Name         string `json:"name"`
	Domain       string `json:"domain"`
	Type         string `json:"type"`
	Layer        string `json:"layer"`
	DataSourceID string `json:"dataSourceId"`
	Description  string `json:"description"`
}

func createDevModel(ctx context.Context, db expansionDB, req createDevModelRequest) (devModelRow, error) {
	layer := req.Layer
	if layer == "" {
		layer = "DWD"
	}
	row := devModelRow{
		ID:            idutil.New("devm_"),
		Name:          req.Name,
		CnName:        req.Name,
		Layer:         layer,
		Domain:        req.Domain,
		Status:        "draft",
		Owner:         "管理员",
		UpdateTime:    time.Now().Format("2006-01-02 15:04"),
		DataSourceID:  req.DataSourceID,
		PartitionType: "按天分区",
		Lifecycle:     365,
		Description:   req.Description,
		SyncStatus:    "unsynced",
		Fields:        json.RawMessage(`[]`),
	}
	_, err := db.Exec(ctx,
		`INSERT INTO dev_models (id, name, cn_name, layer, domain, status, owner, update_time, data_source_id, partition_type, lifecycle, description, sync_status, fields)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		row.ID, row.Name, row.CnName, row.Layer, row.Domain, row.Status, row.Owner, row.UpdateTime,
		row.DataSourceID, row.PartitionType, row.Lifecycle, row.Description, row.SyncStatus, row.Fields)
	return row, err
}

func (server *Server) handleCreateDevModel(w http.ResponseWriter, r *http.Request) {
	var req createDevModelRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求体格式错误")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "模型名称不能为空")
		return
	}
	row, err := createDevModel(r.Context(), server.deps.DB, req)
	if err != nil {
		server.deps.Logger.Error("create dev model failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "创建模型失败")
		return
	}
	httpx.Success(w, row)
}

// updateDevModelRequest 宽松接收整个 Model 对象（页面保存时会带 id/status/fields 等全部字段），
// 因此不能用 httpx.DecodeJSON（DisallowUnknownFields），指针字段区分「未传」与「传空」。
type updateDevModelRequest struct {
	Name          *string         `json:"name"`
	CnName        *string         `json:"cnName"`
	Layer         *string         `json:"layer"`
	Domain        *string         `json:"domain"`
	Status        *string         `json:"status"`
	Owner         *string         `json:"owner"`
	DataSourceID  *string         `json:"dataSourceId"`
	PartitionType *string         `json:"partitionType"`
	Lifecycle     *int            `json:"lifecycle"`
	Description   *string         `json:"description"`
	SyncStatus    *string         `json:"syncStatus"`
	Fields        json.RawMessage `json:"fields"`
}

func updateDevModel(ctx context.Context, db expansionDB, id string, req updateDevModelRequest) (devModelRow, error) {
	var m devModelRow
	if err := scanDevModel(db.QueryRow(ctx, `SELECT `+devModelColumns+` FROM dev_models WHERE id = $1`, id), &m); err != nil {
		return m, err
	}
	if req.Name != nil {
		m.Name = *req.Name
	}
	if req.CnName != nil {
		m.CnName = *req.CnName
	}
	if req.Layer != nil {
		m.Layer = *req.Layer
	}
	if req.Domain != nil {
		m.Domain = *req.Domain
	}
	if req.Status != nil {
		m.Status = *req.Status
	}
	if req.Owner != nil {
		m.Owner = *req.Owner
	}
	if req.DataSourceID != nil {
		m.DataSourceID = *req.DataSourceID
	}
	if req.PartitionType != nil {
		m.PartitionType = *req.PartitionType
	}
	if req.Lifecycle != nil {
		m.Lifecycle = *req.Lifecycle
	}
	if req.Description != nil {
		m.Description = *req.Description
	}
	if req.SyncStatus != nil {
		m.SyncStatus = *req.SyncStatus
	}
	if len(req.Fields) > 0 {
		m.Fields = req.Fields
	}
	m.UpdateTime = time.Now().Format("2006-01-02 15:04")
	_, err := db.Exec(ctx,
		`UPDATE dev_models SET name = $2, cn_name = $3, layer = $4, domain = $5, status = $6, owner = $7, update_time = $8, data_source_id = $9, partition_type = $10, lifecycle = $11, description = $12, sync_status = $13, fields = $14 WHERE id = $1`,
		m.ID, m.Name, m.CnName, m.Layer, m.Domain, m.Status, m.Owner, m.UpdateTime,
		m.DataSourceID, m.PartitionType, m.Lifecycle, m.Description, m.SyncStatus, m.Fields)
	return m, err
}

func (server *Server) handleUpdateDevModel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req updateDevModelRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求体格式错误")
		return
	}
	row, err := updateDevModel(r.Context(), server.deps.DB, id, req)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, 404, "模型不存在")
		return
	}
	if err != nil {
		server.deps.Logger.Error("update dev model failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新模型失败")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleDeleteDevModel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tag, err := server.deps.DB.Exec(r.Context(), `DELETE FROM dev_models WHERE id = $1`, id)
	if err != nil {
		server.deps.Logger.Error("delete dev model failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "删除模型失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "模型不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id})
}

var devModelStatuses = map[string]bool{"draft": true, "published": true, "offline": true}

func (server *Server) handleUpdateDevModelStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求体格式错误")
		return
	}
	if !devModelStatuses[req.Status] {
		httpx.Error(w, http.StatusBadRequest, 400, "非法的模型状态")
		return
	}
	tag, err := server.deps.DB.Exec(r.Context(),
		`UPDATE dev_models SET status = $2, update_time = $3 WHERE id = $1`,
		id, req.Status, time.Now().Format("2006-01-02 15:04"))
	if err != nil {
		server.deps.Logger.Error("update dev model status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新模型状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "模型不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

func applyDevModelSync(ctx context.Context, db expansionDB, id, reason string) error {
	var owner string
	if err := db.QueryRow(ctx, `SELECT owner FROM dev_models WHERE id = $1`, id).Scan(&owner); err != nil {
		return err
	}
	if _, err := db.Exec(ctx,
		`UPDATE dev_models SET sync_status = 'sync_approving', update_time = $2 WHERE id = $1`,
		id, time.Now().Format("2006-01-02 15:04")); err != nil {
		return err
	}
	_, err := db.Exec(ctx,
		`INSERT INTO dev_model_sync_logs (id, model_id, status, sync_time, operator, details) VALUES ($1, $2, $3, $4, $5, $6)`,
		idutil.New("dmsl_"), id, "success", time.Now().Format("2006-01-02 15:04:05"), owner, "同步申请已提交："+reason)
	return err
}

func (server *Server) handleApplyDevModelSync(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Reason string `json:"reason"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求体格式错误")
		return
	}
	err := applyDevModelSync(r.Context(), server.deps.DB, id, req.Reason)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, 404, "模型不存在")
		return
	}
	if err != nil {
		server.deps.Logger.Error("apply dev model sync failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "提交同步申请失败")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "syncStatus": "sync_approving"})
}

type devModelSyncLogRow struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	SyncTime string `json:"syncTime"`
	Operator string `json:"operator"`
	Details  string `json:"details"`
}

func (server *Server) handleListDevModelSyncLogs(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rows, err := server.deps.DB.Query(r.Context(),
		`SELECT id, status, sync_time, operator, details FROM dev_model_sync_logs WHERE model_id = $1 ORDER BY sync_time DESC`, id)
	if err != nil {
		server.deps.Logger.Error("query dev model sync logs failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询同步记录失败")
		return
	}
	defer rows.Close()
	items := make([]devModelSyncLogRow, 0)
	for rows.Next() {
		var row devModelSyncLogRow
		if err := rows.Scan(&row.ID, &row.Status, &row.SyncTime, &row.Operator, &row.Details); err != nil {
			server.deps.Logger.Error("scan dev model sync log failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析同步记录失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

// ── 数据同步 ────────────────────────────────────────────────────────

type devSyncTaskRow struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	SourceType   string          `json:"sourceType"`
	SourceName   string          `json:"sourceName"`
	SourceHost   string          `json:"sourceHost"`
	TargetType   string          `json:"targetType"`
	TargetName   string          `json:"targetName"`
	TargetHost   string          `json:"targetHost"`
	SyncType     string          `json:"syncType"`
	Mode         string          `json:"mode"`
	Status       string          `json:"status"`
	Progress     *int            `json:"progress,omitempty"`
	Tables       int             `json:"tables"`
	Records      string          `json:"records"`
	Delay        string          `json:"delay,omitempty"`
	QPS          string          `json:"qps,omitempty"`
	LastSync     string          `json:"lastSync"`
	NextSync     string          `json:"nextSync,omitempty"`
	Owner        string          `json:"owner"`
	Department   string          `json:"department"`
	CreatedAt    string          `json:"createdAt"`
	Config       json.RawMessage `json:"config"`
	FieldMapping json.RawMessage `json:"fieldMapping"`
	ErrorMsg     string          `json:"errorMsg,omitempty"`
}

type devSyncOverview struct {
	TotalTasks        int     `json:"totalTasks"`
	RunningTasks      int     `json:"runningTasks"`
	RealtimeTasks     int     `json:"realtimeTasks"`
	FailedTasks       int     `json:"failedTasks"`
	TotalRecords      string  `json:"totalRecords"`
	AvgDelay          string  `json:"avgDelay"`
	WeeklySuccessRate float64 `json:"weeklySuccessRate"`
	TopSource         string  `json:"topSource"`
}

func queryDevSyncOverview(ctx context.Context, db expansionDB) (devSyncOverview, error) {
	var overview devSyncOverview
	err := db.QueryRow(ctx,
		`SELECT COUNT(*), COUNT(*) FILTER (WHERE status = 'running'), COUNT(*) FILTER (WHERE sync_type = 'realtime'), COUNT(*) FILTER (WHERE status = 'failed') FROM dev_sync_tasks`).
		Scan(&overview.TotalTasks, &overview.RunningTasks, &overview.RealtimeTasks, &overview.FailedTasks)
	if err != nil {
		return overview, err
	}
	if overview.TotalTasks > 0 {
		overview.WeeklySuccessRate = math.Round((1-float64(overview.FailedTasks)/float64(overview.TotalTasks))*1000) / 10
	}
	// 众数数据源
	if err := db.QueryRow(ctx,
		`SELECT source_type FROM dev_sync_tasks GROUP BY source_type ORDER BY COUNT(*) DESC, source_type LIMIT 1`).
		Scan(&overview.TopSource); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return overview, err
	}
	// 累计记录与延迟为展示型文本，取规模最大的运行中任务作为代表值
	overview.TotalRecords, overview.AvgDelay = "0", "—"
	var records, delay string
	err = db.QueryRow(ctx,
		`SELECT records, COALESCE(NULLIF(delay, ''), '—') FROM dev_sync_tasks WHERE status = 'running' ORDER BY tables DESC LIMIT 1`).
		Scan(&records, &delay)
	if err == nil {
		overview.TotalRecords, overview.AvgDelay = records, delay
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return overview, err
	}
	return overview, nil
}

func (server *Server) handleDevSyncOverview(w http.ResponseWriter, r *http.Request) {
	overview, err := queryDevSyncOverview(r.Context(), server.deps.DB)
	if err != nil {
		server.deps.Logger.Error("query sync overview failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询同步概览失败")
		return
	}
	httpx.Success(w, overview)
}

const devSyncTaskColumns = `id, name, description, source_type, source_name, source_host, target_type, target_name, target_host, sync_type, mode, status, progress, tables, records, delay, qps, last_sync, next_sync, owner, department, created_at, config, field_mapping, error_msg`

func queryDevSyncTasks(ctx context.Context, db expansionDB, keyword, status, syncType string) ([]devSyncTaskRow, error) {
	query := `SELECT ` + devSyncTaskColumns + ` FROM dev_sync_tasks WHERE 1=1`
	args := []any{}
	if keyword != "" {
		args = append(args, "%"+keyword+"%")
		query += fmt.Sprintf(` AND (name ILIKE $%d OR source_name ILIKE $%d OR target_name ILIKE $%d)`, len(args), len(args), len(args))
	}
	if status != "" {
		args = append(args, status)
		query += fmt.Sprintf(` AND status = $%d`, len(args))
	}
	if syncType != "" {
		args = append(args, syncType)
		query += fmt.Sprintf(` AND sync_type = $%d`, len(args))
	}
	query += ` ORDER BY created_at DESC`
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]devSyncTaskRow, 0)
	for rows.Next() {
		var t devSyncTaskRow
		if err := rows.Scan(&t.ID, &t.Name, &t.Description, &t.SourceType, &t.SourceName, &t.SourceHost,
			&t.TargetType, &t.TargetName, &t.TargetHost, &t.SyncType, &t.Mode, &t.Status, &t.Progress,
			&t.Tables, &t.Records, &t.Delay, &t.QPS, &t.LastSync, &t.NextSync, &t.Owner, &t.Department,
			&t.CreatedAt, &t.Config, &t.FieldMapping, &t.ErrorMsg); err != nil {
			return nil, err
		}
		items = append(items, t)
	}
	return items, rows.Err()
}

func (server *Server) handleListDevSyncTasks(w http.ResponseWriter, r *http.Request) {
	items, err := queryDevSyncTasks(r.Context(), server.deps.DB,
		r.URL.Query().Get("keyword"), r.URL.Query().Get("status"), r.URL.Query().Get("syncType"))
	if err != nil {
		server.deps.Logger.Error("query sync tasks failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询同步任务失败")
		return
	}
	httpx.Success(w, items)
}

var devSyncTaskStatuses = map[string]bool{"running": true, "stopped": true, "failed": true, "waiting": true}

func (server *Server) handleUpdateDevSyncTaskStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求体格式错误")
		return
	}
	if !devSyncTaskStatuses[req.Status] {
		httpx.Error(w, http.StatusBadRequest, 400, "非法的同步任务状态")
		return
	}
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE dev_sync_tasks SET status = $2 WHERE id = $1`, id, req.Status)
	if err != nil {
		server.deps.Logger.Error("update sync task status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新同步任务状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "同步任务不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

type devSyncLogRow struct {
	ID      string `json:"id"`
	TaskID  string `json:"taskId"`
	Time    string `json:"time"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

func (server *Server) handleListDevSyncLogs(w http.ResponseWriter, r *http.Request) {
	taskID := r.URL.Query().Get("taskId")
	query := `SELECT id, task_id, log_time, level, message FROM dev_sync_logs`
	args := []any{}
	if taskID != "" {
		query += ` WHERE task_id = $1`
		args = append(args, taskID)
	}
	query += ` ORDER BY log_time DESC`
	rows, err := server.deps.DB.Query(r.Context(), query, args...)
	if err != nil {
		server.deps.Logger.Error("query sync logs failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询同步日志失败")
		return
	}
	defer rows.Close()
	items := make([]devSyncLogRow, 0)
	for rows.Next() {
		var row devSyncLogRow
		if err := rows.Scan(&row.ID, &row.TaskID, &row.Time, &row.Level, &row.Message); err != nil {
			server.deps.Logger.Error("scan sync log failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析同步日志失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

// ── 实时计算（Flink） ───────────────────────────────────────────────

type devFlinkTaskRow struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	Status          string   `json:"status"`
	Parallelism     int      `json:"parallelism"`
	CPU             string   `json:"cpu"`
	Memory          string   `json:"memory"`
	RecordsIn       string   `json:"recordsIn"`
	RecordsOut      string   `json:"recordsOut"`
	Delay           string   `json:"delay"`
	Backpressure    string   `json:"backpressure"`
	Checkpoint      string   `json:"checkpoint"`
	CheckpointCount int      `json:"checkpointCount"`
	FailoverCount   int      `json:"failoverCount"`
	StartTime       string   `json:"startTime"`
	Uptime          string   `json:"uptime"`
	Owner           string   `json:"owner"`
	Department      string   `json:"department"`
	Jar             string   `json:"jar"`
	EntryClass      string   `json:"entryClass"`
	KafkaTopics     []string `json:"kafkaTopics"`
	SinkTargets     []string `json:"sinkTargets"`
	ErrorMsg        string   `json:"errorMsg,omitempty"`
}

type devFlinkOverview struct {
	TotalJobs               int     `json:"totalJobs"`
	RunningJobs             int     `json:"runningJobs"`
	TotalParallelism        int     `json:"totalParallelism"`
	TotalCPU                string  `json:"totalCpu"`
	TotalMemory             string  `json:"totalMemory"`
	AvgDelay                string  `json:"avgDelay"`
	WeeklyCheckpointSuccess float64 `json:"weeklyCheckpointSuccess"`
	TotalRecordsIn          string  `json:"totalRecordsIn"`
}

// leadingInt 解析 "8 Core" / "16 GB" 一类展示文本的前缀整数，解析失败返回 0。
func leadingInt(s string) int {
	fields := strings.Fields(strings.TrimSpace(s))
	if len(fields) == 0 {
		return 0
	}
	n, err := strconv.Atoi(fields[0])
	if err != nil {
		return 0
	}
	return n
}

func queryDevFlinkOverview(ctx context.Context, db expansionDB) (devFlinkOverview, error) {
	overview := devFlinkOverview{AvgDelay: "—", TotalRecordsIn: "—"}
	rows, err := db.Query(ctx,
		`SELECT status, parallelism, cpu, memory, delay, records_in, checkpoint_count, failover_count FROM dev_flink_tasks ORDER BY parallelism DESC`)
	if err != nil {
		return overview, err
	}
	defer rows.Close()
	var cpuTotal, memTotal, checkpointTotal, failoverTotal int
	for rows.Next() {
		var status, cpu, memory, delay, recordsIn string
		var parallelism, checkpointCount, failoverCount int
		if err := rows.Scan(&status, &parallelism, &cpu, &memory, &delay, &recordsIn, &checkpointCount, &failoverCount); err != nil {
			return overview, err
		}
		overview.TotalJobs++
		overview.TotalParallelism += parallelism
		cpuTotal += leadingInt(cpu)
		memTotal += leadingInt(memory)
		checkpointTotal += checkpointCount
		failoverTotal += failoverCount
		if status == "running" {
			overview.RunningJobs++
			// 延迟与摄入量为展示型文本，取并行度最高的运行中作业作为代表值
			if overview.AvgDelay == "—" && delay != "" {
				overview.AvgDelay = delay
			}
			if overview.TotalRecordsIn == "—" && recordsIn != "" {
				overview.TotalRecordsIn = recordsIn
			}
		}
	}
	if err := rows.Err(); err != nil {
		return overview, err
	}
	overview.TotalCPU = fmt.Sprintf("%d Core", cpuTotal)
	overview.TotalMemory = fmt.Sprintf("%d GB", memTotal)
	if checkpointTotal+failoverTotal > 0 {
		overview.WeeklyCheckpointSuccess = math.Round(float64(checkpointTotal)/float64(checkpointTotal+failoverTotal)*1000) / 10
	}
	return overview, nil
}

func (server *Server) handleDevFlinkOverview(w http.ResponseWriter, r *http.Request) {
	overview, err := queryDevFlinkOverview(r.Context(), server.deps.DB)
	if err != nil {
		server.deps.Logger.Error("query flink overview failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询实时计算概览失败")
		return
	}
	httpx.Success(w, overview)
}

func queryDevFlinkTasks(ctx context.Context, db expansionDB, keyword, status string) ([]devFlinkTaskRow, error) {
	query := `SELECT id, name, description, status, parallelism, cpu, memory, records_in, records_out, delay, backpressure, checkpoint, checkpoint_count, failover_count, start_time, uptime, owner, department, jar, entry_class, kafka_topics, sink_targets, error_msg FROM dev_flink_tasks WHERE 1=1`
	args := []any{}
	if keyword != "" {
		args = append(args, "%"+keyword+"%")
		query += fmt.Sprintf(` AND (name ILIKE $%d OR description ILIKE $%d)`, len(args), len(args))
	}
	if status != "" {
		args = append(args, status)
		query += fmt.Sprintf(` AND status = $%d`, len(args))
	}
	query += ` ORDER BY start_time DESC`
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]devFlinkTaskRow, 0)
	for rows.Next() {
		var t devFlinkTaskRow
		if err := rows.Scan(&t.ID, &t.Name, &t.Description, &t.Status, &t.Parallelism, &t.CPU, &t.Memory,
			&t.RecordsIn, &t.RecordsOut, &t.Delay, &t.Backpressure, &t.Checkpoint, &t.CheckpointCount,
			&t.FailoverCount, &t.StartTime, &t.Uptime, &t.Owner, &t.Department, &t.Jar, &t.EntryClass,
			&t.KafkaTopics, &t.SinkTargets, &t.ErrorMsg); err != nil {
			return nil, err
		}
		if t.KafkaTopics == nil {
			t.KafkaTopics = []string{}
		}
		if t.SinkTargets == nil {
			t.SinkTargets = []string{}
		}
		items = append(items, t)
	}
	return items, rows.Err()
}

func (server *Server) handleListDevFlinkTasks(w http.ResponseWriter, r *http.Request) {
	items, err := queryDevFlinkTasks(r.Context(), server.deps.DB,
		r.URL.Query().Get("keyword"), r.URL.Query().Get("status"))
	if err != nil {
		server.deps.Logger.Error("query flink tasks failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询实时计算任务失败")
		return
	}
	httpx.Success(w, items)
}

var devFlinkTaskStatuses = map[string]bool{"running": true, "stopped": true, "failed": true, "deploying": true}

func (server *Server) handleUpdateDevFlinkTaskStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求体格式错误")
		return
	}
	if !devFlinkTaskStatuses[req.Status] {
		httpx.Error(w, http.StatusBadRequest, 400, "非法的实时计算任务状态")
		return
	}
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE dev_flink_tasks SET status = $2 WHERE id = $1`, id, req.Status)
	if err != nil {
		server.deps.Logger.Error("update flink task status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新实时计算任务状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "实时计算任务不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

// ── 任务编排 DAG 无 id 回退变体（前端 orchestrationId 为空时调用） ─

func (server *Server) handleListDagNodesAggregate(w http.ResponseWriter, r *http.Request) {
	// 与 handleListDagNodes 一致：尚无 dag_nodes 表，返回空列表
	httpx.Success(w, []any{})
}

func (server *Server) handleListDagRunHistoryAll(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(),
		`SELECT id, orchestration_id, status, started_at, finished_at, duration_ms, triggered_by, run_type, error_message, retry_count, max_retries, tasks_total, tasks_success, tasks_failed, created_at FROM task_dag_runs ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("query dag run history failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询DAG运行历史失败")
		return
	}
	defer rows.Close()
	items := make([]taskDagRunRow, 0)
	for rows.Next() {
		var row taskDagRunRow
		if err := rows.Scan(&row.ID, &row.OrchestrationID, &row.Status, &row.StartedAt, &row.FinishedAt,
			&row.DurationMs, &row.TriggeredBy, &row.RunType, &row.ErrorMessage, &row.RetryCount,
			&row.MaxRetries, &row.TasksTotal, &row.TasksSuccess, &row.TasksFailed, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan dag run failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析DAG运行数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}
