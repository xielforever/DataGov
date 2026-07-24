package server

import (
	"net/http"
	"time"

	"datagov/backend/internal/platform/httpx"
	"datagov/backend/internal/platform/idutil"
)

// ── Task Development — row types ─────────────────────────────────

type taskOrchestrationRow struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	TaskCount   int        `json:"taskCount"`
	Cron        string     `json:"cron"`
	AvgDuration string     `json:"avgDuration"`
	LastRun     *time.Time `json:"lastRun"`
	LastStatus  string     `json:"lastStatus"`
	Owner       string     `json:"owner"`
	Department  string     `json:"department"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

type taskScheduleRow struct {
	ID            string     `json:"id"`
	OrchID        *string    `json:"orchestrationId"`
	Name          string     `json:"name"`
	TaskCode      string     `json:"taskCode"`
	TaskType      string     `json:"taskType"`
	Status        string     `json:"status"`
	LastRunStatus string     `json:"lastRunStatus"`
	Priority      string     `json:"priority"`
	Owner         string     `json:"owner"`
	Domain        string     `json:"domain"`
	Cron          string     `json:"cron"`
	Cycle         string     `json:"cycle"`
	NextRunAt     *time.Time `json:"nextRunTime"`
	LastRunAt     *time.Time `json:"lastRunAt"`
	AvgDuration   string     `json:"avgDuration"`
	ResourceGroup string     `json:"resourceGroup"`
	Description   string     `json:"description"`
	ScheduleType  string     `json:"scheduleType"`
	Enabled       bool       `json:"enabled"`
	TaskCount     int        `json:"taskCount"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

type taskDagRunRow struct {
	ID              string     `json:"id"`
	OrchestrationID string     `json:"orchestrationId"`
	Status          string     `json:"status"`
	StartedAt       *time.Time `json:"startTime"`
	FinishedAt      *time.Time `json:"endTime"`
	DurationMs      int64      `json:"duration"`
	TriggeredBy     string     `json:"triggeredBy"`
	RunType         string     `json:"runType"`
	ErrorMessage    string     `json:"errorMessage"`
	RetryCount      int        `json:"retryCount"`
	MaxRetries      int        `json:"maxRetries"`
	TasksTotal      int        `json:"tasksTotal"`
	TasksSuccess    int        `json:"tasksSuccess"`
	TasksFailed     int        `json:"tasksFailed"`
	CreatedAt       time.Time  `json:"createdAt"`
}

type taskInstanceRow struct {
	ID              string     `json:"id"`
	ScheduleID      *string    `json:"scheduleId"`
	OrchestrationID *string    `json:"orchestrationId"`
	DagRunID        *string    `json:"dagRunId"`
	Name            string     `json:"name"`
	TaskName        string     `json:"taskName"`
	InstanceID      string     `json:"instanceId"`
	BizDate         string     `json:"bizDate"`
	Status          string     `json:"status"`
	Type            string     `json:"type"`
	Priority        string     `json:"priority"`
	Owner           string     `json:"owner"`
	ResourceGroup   string     `json:"resourceGroup"`
	StartedAt       *time.Time `json:"startTime"`
	FinishedAt      *time.Time `json:"endTime"`
	DurationMs      int64      `json:"duration"`
	RetryCount      int        `json:"retryCount"`
	MaxRetries      int        `json:"maxRetries"`
	ErrorMessage    string     `json:"errorMessage"`
	Output          string     `json:"output"`
	TaskOrder       int        `json:"taskOrder"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

type taskOpsAlertRow struct {
	ID            string     `json:"id"`
	InstanceID    *string    `json:"instanceId"`
	Type          string     `json:"type"`
	Name          string     `json:"name"`
	Severity      string     `json:"severity"`
	Condition     string     `json:"condition"`
	Channels      string     `json:"channels"`
	Subscribers   int        `json:"subscribers"`
	Message       string     `json:"message"`
	Status        string     `json:"status"`
	Acknowledged  bool       `json:"acknowledged"`
	LastTriggered *time.Time `json:"lastTriggered"`
	CreatedAt     time.Time  `json:"createdAt"`
}

type taskResourceQueueRow struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Status         string    `json:"status"`
	Running        int       `json:"running"`
	Waiting        int       `json:"waiting"`
	Capacity       int       `json:"capacity"`
	AvailableSlots int       `json:"availableSlots"`
	MaxSlots       int       `json:"maxSlots"`
	QueueType      string    `json:"queueType"`
	CurrentLoad    int       `json:"currentLoad"`
	Description    string    `json:"description"`
	Owner          string    `json:"owner"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type taskScheduleTaskRow struct {
	ID         string    `json:"id"`
	ScheduleID string    `json:"scheduleId"`
	TaskName   string    `json:"taskName"`
	TaskType   string    `json:"taskType"`
	TaskConfig any       `json:"taskConfig"`
	TaskOrder  int       `json:"taskOrder"`
	DependsOn  string    `json:"dependsOn"`
	CreatedAt  time.Time `json:"createdAt"`
}

type taskLogRow struct {
	ID         string    `json:"id"`
	InstanceID string    `json:"instanceId"`
	Level      string    `json:"level"`
	Message    string    `json:"message"`
	LoggedAt   time.Time `json:"loggedAt"`
	Source     string    `json:"source"`
}

type taskNotificationRow struct {
	ID         string    `json:"id"`
	TaskID     string    `json:"taskId"`
	Channel    string    `json:"channel"`
	Recipients string    `json:"recipients"`
	Template   string    `json:"template"`
	Enabled    bool      `json:"enabled"`
	CreatedAt  time.Time `json:"createdAt"`
}

// pgxRows is an interface for *pgxpool.Rows / pgx.Rows so we can conditionally assign.
type pgxRows interface {
	Next() bool
	Scan(dest ...any) error
	Close()
}

// ── Task Development — orchestration handlers ────────────────────

func (server *Server) handleListOrchestrations(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, name, description, status, task_count, cron, avg_duration, last_run, last_status, owner, department, created_at, updated_at FROM task_orchestrations ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list orchestrations failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询编排列表失败")
		return
	}
	defer rows.Close()

	items := make([]taskOrchestrationRow, 0)
	for rows.Next() {
		var row taskOrchestrationRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Description, &row.Status, &row.TaskCount, &row.Cron, &row.AvgDuration, &row.LastRun, &row.LastStatus, &row.Owner, &row.Department, &row.CreatedAt, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan orchestration failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析编排数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateOrchestration(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Cron        string `json:"cron"`
		Owner       string `json:"owner"`
		Department  string `json:"department"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "编排请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "编排名称不能为空")
		return
	}

	id := idutil.New("orch")
	now := time.Now().UTC()
	row := taskOrchestrationRow{
		ID: id, Name: req.Name, Description: req.Description, Status: "active",
		Cron: req.Cron, Owner: req.Owner, Department: req.Department,
		CreatedAt: now, UpdatedAt: now,
	}
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO task_orchestrations (id, name, description, status, task_count, cron, avg_duration, last_status, owner, department, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		row.ID, row.Name, row.Description, row.Status, 0, row.Cron, "", "", row.Owner, row.Department, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		server.deps.Logger.Error("create orchestration failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "创建编排失败")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleGetOrchestration(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var row taskOrchestrationRow
	err := server.deps.DB.QueryRow(r.Context(),
		`SELECT id, name, description, status, task_count, cron, avg_duration, last_run, last_status, owner, department, created_at, updated_at FROM task_orchestrations WHERE id = $1`, id).
		Scan(&row.ID, &row.Name, &row.Description, &row.Status, &row.TaskCount, &row.Cron, &row.AvgDuration, &row.LastRun, &row.LastStatus, &row.Owner, &row.Department, &row.CreatedAt, &row.UpdatedAt)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "编排不存在")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleUpdateOrchestration(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Cron        string `json:"cron"`
		Status      string `json:"status"`
		Owner       string `json:"owner"`
		Department  string `json:"department"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "编排请求格式错误")
		return
	}

	now := time.Now().UTC()
	tag, err := server.deps.DB.Exec(r.Context(),
		`UPDATE task_orchestrations SET name=$1, description=$2, cron=$3, status=$4, owner=$5, department=$6, updated_at=$7 WHERE id=$8`,
		req.Name, req.Description, req.Cron, req.Status, req.Owner, req.Department, now, id)
	if err != nil {
		server.deps.Logger.Error("update orchestration failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新编排失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "编排不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id})
}

func (server *Server) handleDeleteOrchestration(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tag, err := server.deps.DB.Exec(r.Context(), `DELETE FROM task_orchestrations WHERE id = $1`, id)
	if err != nil {
		server.deps.Logger.Error("delete orchestration failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "删除编排失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "编排不存在")
		return
	}
	httpx.Success(w, nil)
}

// ── Task Development — DAG run handlers ──────────────────────────

func (server *Server) handleListDagRuns(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, orchestration_id, status, started_at, finished_at, duration_ms, triggered_by, run_type, error_message, retry_count, max_retries, tasks_total, tasks_success, tasks_failed, created_at FROM task_dag_runs ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list dag runs failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询DAG运行列表失败")
		return
	}
	defer rows.Close()

	items := make([]taskDagRunRow, 0)
	for rows.Next() {
		var row taskDagRunRow
		if err := rows.Scan(&row.ID, &row.OrchestrationID, &row.Status, &row.StartedAt, &row.FinishedAt, &row.DurationMs, &row.TriggeredBy, &row.RunType, &row.ErrorMessage, &row.RetryCount, &row.MaxRetries, &row.TasksTotal, &row.TasksSuccess, &row.TasksFailed, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan dag run failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析DAG运行数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleTriggerDagRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OrchestrationID string `json:"orchestration_id"`
		RunType         string `json:"run_type"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "DAG运行请求格式错误")
		return
	}
	if req.OrchestrationID == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "编排ID不能为空")
		return
	}
	if req.RunType == "" {
		req.RunType = "manual"
	}

	id := idutil.New("dagrun")
	now := time.Now().UTC()
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO task_dag_runs (id, orchestration_id, status, duration_ms, triggered_by, run_type, error_message, retry_count, max_retries, tasks_total, tasks_success, tasks_failed, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		id, req.OrchestrationID, "running", int64(0), "", req.RunType, "", 0, 3, 0, 0, 0, now)
	if err != nil {
		server.deps.Logger.Error("trigger dag run failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "触发DAG运行失败")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": "running"})
}

func (server *Server) handleGetDagRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var row taskDagRunRow
	err := server.deps.DB.QueryRow(r.Context(),
		`SELECT id, orchestration_id, status, started_at, finished_at, duration_ms, triggered_by, run_type, error_message, retry_count, max_retries, tasks_total, tasks_success, tasks_failed, created_at FROM task_dag_runs WHERE id = $1`, id).
		Scan(&row.ID, &row.OrchestrationID, &row.Status, &row.StartedAt, &row.FinishedAt, &row.DurationMs, &row.TriggeredBy, &row.RunType, &row.ErrorMessage, &row.RetryCount, &row.MaxRetries, &row.TasksTotal, &row.TasksSuccess, &row.TasksFailed, &row.CreatedAt)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "DAG运行不存在")
		return
	}
	httpx.Success(w, row)
}

// ── Task Development — schedule handlers ─────────────────────────

func (server *Server) handleListSchedules(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, orchestration_id, name, task_code, task_type, status, last_run_status, priority, owner, domain, cron, cycle, next_run_at, last_run_at, avg_duration, resource_group, description, schedule_type, enabled, task_count, created_at, updated_at FROM task_schedules ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list schedules failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询调度列表失败")
		return
	}
	defer rows.Close()

	items := make([]taskScheduleRow, 0)
	for rows.Next() {
		var row taskScheduleRow
		if err := rows.Scan(&row.ID, &row.OrchID, &row.Name, &row.TaskCode, &row.TaskType, &row.Status, &row.LastRunStatus, &row.Priority, &row.Owner, &row.Domain, &row.Cron, &row.Cycle, &row.NextRunAt, &row.LastRunAt, &row.AvgDuration, &row.ResourceGroup, &row.Description, &row.ScheduleType, &row.Enabled, &row.TaskCount, &row.CreatedAt, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan schedule failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析调度数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateSchedule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name          string `json:"name"`
		TaskType      string `json:"task_type"`
		Priority      string `json:"priority"`
		Owner         string `json:"owner"`
		Domain        string `json:"domain"`
		Cron          string `json:"cron"`
		Cycle         string `json:"cycle"`
		ResourceGroup string `json:"resource_group"`
		Description   string `json:"description"`
		ScheduleType  string `json:"schedule_type"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "调度请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "调度名称不能为空")
		return
	}

	id := idutil.New("sched")
	now := time.Now().UTC()
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO task_schedules (id, name, task_code, task_type, status, last_run_status, priority, owner, domain, cron, cycle, avg_duration, resource_group, description, schedule_type, enabled, task_count, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`,
		id, req.Name, "", req.TaskType, "enabled", "", req.Priority, req.Owner, req.Domain, req.Cron, req.Cycle, "", req.ResourceGroup, req.Description, req.ScheduleType, true, 0, now, now)
	if err != nil {
		server.deps.Logger.Error("create schedule failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "创建调度失败")
		return
	}
	httpx.Success(w, map[string]string{"id": id})
}

func (server *Server) handleUpdateSchedule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Name          string `json:"name"`
		TaskType      string `json:"task_type"`
		Priority      string `json:"priority"`
		Owner         string `json:"owner"`
		Domain        string `json:"domain"`
		Cron          string `json:"cron"`
		Cycle         string `json:"cycle"`
		ResourceGroup string `json:"resource_group"`
		Description   string `json:"description"`
		ScheduleType  string `json:"schedule_type"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "调度请求格式错误")
		return
	}

	now := time.Now().UTC()
	tag, err := server.deps.DB.Exec(r.Context(),
		`UPDATE task_schedules SET name=$1, task_type=$2, priority=$3, owner=$4, domain=$5, cron=$6, cycle=$7, resource_group=$8, description=$9, schedule_type=$10, updated_at=$11 WHERE id=$12`,
		req.Name, req.TaskType, req.Priority, req.Owner, req.Domain, req.Cron, req.Cycle, req.ResourceGroup, req.Description, req.ScheduleType, now, id)
	if err != nil {
		server.deps.Logger.Error("update schedule failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新调度失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "调度不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id})
}

func (server *Server) handleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tag, err := server.deps.DB.Exec(r.Context(), `DELETE FROM task_schedules WHERE id = $1`, id)
	if err != nil {
		server.deps.Logger.Error("delete schedule failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "删除调度失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "调度不存在")
		return
	}
	httpx.Success(w, nil)
}

func (server *Server) handleToggleSchedule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var enabled bool
	err := server.deps.DB.QueryRow(r.Context(), `SELECT enabled FROM task_schedules WHERE id = $1`, id).Scan(&enabled)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "调度不存在")
		return
	}

	newEnabled := !enabled
	_, err = server.deps.DB.Exec(r.Context(), `UPDATE task_schedules SET enabled=$1, updated_at=$2 WHERE id=$3`, newEnabled, time.Now().UTC(), id)
	if err != nil {
		server.deps.Logger.Error("toggle schedule failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "切换调度状态失败")
		return
	}
	httpx.Success(w, map[string]any{"id": id, "enabled": newEnabled})
}

// ── Task Development — schedule task handlers ────────────────────

func (server *Server) handleListScheduleTasks(w http.ResponseWriter, r *http.Request) {
	scheduleID := r.PathValue("id")
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, schedule_id, task_name, task_type, task_config, task_order, depends_on, created_at FROM task_schedule_tasks WHERE schedule_id = $1 ORDER BY task_order`, scheduleID)
	if err != nil {
		server.deps.Logger.Error("list schedule tasks failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询调度任务列表失败")
		return
	}
	defer rows.Close()

	items := make([]taskScheduleTaskRow, 0)
	for rows.Next() {
		var row taskScheduleTaskRow
		if err := rows.Scan(&row.ID, &row.ScheduleID, &row.TaskName, &row.TaskType, &row.TaskConfig, &row.TaskOrder, &row.DependsOn, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan schedule task failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析调度任务数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleAddScheduleTask(w http.ResponseWriter, r *http.Request) {
	scheduleID := r.PathValue("id")
	var req struct {
		TaskName   string `json:"task_name"`
		TaskType   string `json:"task_type"`
		TaskConfig any    `json:"task_config"`
		TaskOrder  int    `json:"task_order"`
		DependsOn  string `json:"depends_on"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "调度任务请求格式错误")
		return
	}
	if req.TaskName == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "任务名称不能为空")
		return
	}

	id := idutil.New("schedtask")
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO task_schedule_tasks (id, schedule_id, task_name, task_type, task_config, task_order, depends_on, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		id, scheduleID, req.TaskName, req.TaskType, req.TaskConfig, req.TaskOrder, req.DependsOn, time.Now().UTC())
	if err != nil {
		server.deps.Logger.Error("add schedule task failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "添加调度任务失败")
		return
	}
	httpx.Success(w, map[string]string{"id": id})
}

func (server *Server) handleRemoveScheduleTask(w http.ResponseWriter, r *http.Request) {
	scheduleID := r.PathValue("id")
	taskID := r.PathValue("taskId")
	tag, err := server.deps.DB.Exec(r.Context(), `DELETE FROM task_schedule_tasks WHERE id = $1 AND schedule_id = $2`, taskID, scheduleID)
	if err != nil {
		server.deps.Logger.Error("remove schedule task failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "删除调度任务失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "调度任务不存在")
		return
	}
	httpx.Success(w, nil)
}

// ── Task Development — ops handlers ──────────────────────────────

func (server *Server) handleListOpsInstances(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, schedule_id, orchestration_id, dag_run_id, name, task_name, instance_id, biz_date, status, type, priority, owner, resource_group, started_at, finished_at, duration_ms, retry_count, max_retries, error_message, output, task_order, created_at, updated_at FROM task_instances ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list task instances failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询任务实例列表失败")
		return
	}
	defer rows.Close()

	items := make([]taskInstanceRow, 0)
	for rows.Next() {
		var row taskInstanceRow
		if err := rows.Scan(&row.ID, &row.ScheduleID, &row.OrchestrationID, &row.DagRunID, &row.Name, &row.TaskName, &row.InstanceID, &row.BizDate, &row.Status, &row.Type, &row.Priority, &row.Owner, &row.ResourceGroup, &row.StartedAt, &row.FinishedAt, &row.DurationMs, &row.RetryCount, &row.MaxRetries, &row.ErrorMessage, &row.Output, &row.TaskOrder, &row.CreatedAt, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan task instance failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析任务实例数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleRerunInstance(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE task_instances SET status=$1, started_at=NULL, finished_at=NULL, duration_ms=0, retry_count=0, error_message='', output='', updated_at=$2 WHERE id=$3`, "waiting", time.Now().UTC(), id)
	if err != nil {
		server.deps.Logger.Error("rerun instance failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "重跑任务实例失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "任务实例不存在")
		return
	}

	var row taskInstanceRow
	err = server.deps.DB.QueryRow(r.Context(),
		`SELECT id, schedule_id, orchestration_id, dag_run_id, name, task_name, instance_id, biz_date, status, type, priority, owner, resource_group, started_at, finished_at, duration_ms, retry_count, max_retries, error_message, output, task_order, created_at, updated_at FROM task_instances WHERE id = $1`, id).
		Scan(&row.ID, &row.ScheduleID, &row.OrchestrationID, &row.DagRunID, &row.Name, &row.TaskName, &row.InstanceID, &row.BizDate, &row.Status, &row.Type, &row.Priority, &row.Owner, &row.ResourceGroup, &row.StartedAt, &row.FinishedAt, &row.DurationMs, &row.RetryCount, &row.MaxRetries, &row.ErrorMessage, &row.Output, &row.TaskOrder, &row.CreatedAt, &row.UpdatedAt)
	if err != nil {
		server.deps.Logger.Error("rerun instance: query updated row failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询任务实例失败")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleStopInstance(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE task_instances SET status=$1, finished_at=$2, updated_at=$2 WHERE id=$3`, "stopped", time.Now().UTC(), id)
	if err != nil {
		server.deps.Logger.Error("stop instance failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "停止任务实例失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "任务实例不存在")
		return
	}

	var row taskInstanceRow
	err = server.deps.DB.QueryRow(r.Context(),
		`SELECT id, schedule_id, orchestration_id, dag_run_id, name, task_name, instance_id, biz_date, status, type, priority, owner, resource_group, started_at, finished_at, duration_ms, retry_count, max_retries, error_message, output, task_order, created_at, updated_at FROM task_instances WHERE id = $1`, id).
		Scan(&row.ID, &row.ScheduleID, &row.OrchestrationID, &row.DagRunID, &row.Name, &row.TaskName, &row.InstanceID, &row.BizDate, &row.Status, &row.Type, &row.Priority, &row.Owner, &row.ResourceGroup, &row.StartedAt, &row.FinishedAt, &row.DurationMs, &row.RetryCount, &row.MaxRetries, &row.ErrorMessage, &row.Output, &row.TaskOrder, &row.CreatedAt, &row.UpdatedAt)
	if err != nil {
		server.deps.Logger.Error("stop instance: query updated row failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询任务实例失败")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleListOpsAlerts(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, instance_id, type, name, severity, condition, channels, subscribers, message, status, acknowledged, last_triggered, created_at FROM task_ops_alerts ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list ops alerts failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询告警列表失败")
		return
	}
	defer rows.Close()

	items := make([]taskOpsAlertRow, 0)
	for rows.Next() {
		var row taskOpsAlertRow
		if err := rows.Scan(&row.ID, &row.InstanceID, &row.Type, &row.Name, &row.Severity, &row.Condition, &row.Channels, &row.Subscribers, &row.Message, &row.Status, &row.Acknowledged, &row.LastTriggered, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan ops alert failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析告警数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleListOpsQueues(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, name, status, running, waiting, capacity, available_slots, max_slots, queue_type, current_load, description, owner, created_at, updated_at FROM task_resource_queues ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list resource queues failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询资源队列列表失败")
		return
	}
	defer rows.Close()

	items := make([]taskResourceQueueRow, 0)
	for rows.Next() {
		var row taskResourceQueueRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Status, &row.Running, &row.Waiting, &row.Capacity, &row.AvailableSlots, &row.MaxSlots, &row.QueueType, &row.CurrentLoad, &row.Description, &row.Owner, &row.CreatedAt, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan resource queue failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析资源队列数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

// ── Task Development — logs & notifications handlers ─────────────

func (server *Server) handleListTaskLogs(w http.ResponseWriter, r *http.Request) {
	instanceID := r.URL.Query().Get("instance_id")
	var rows pgxRows
	var err error
	if instanceID != "" {
		rows, err = server.deps.DB.Query(r.Context(), `SELECT id, instance_id, level, message, logged_at, source FROM task_logs WHERE instance_id = $1 ORDER BY logged_at DESC`, instanceID)
	} else {
		rows, err = server.deps.DB.Query(r.Context(), `SELECT id, instance_id, level, message, logged_at, source FROM task_logs ORDER BY logged_at DESC LIMIT 500`)
	}
	if err != nil {
		server.deps.Logger.Error("list task logs failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询任务日志失败")
		return
	}
	defer rows.Close()

	items := make([]taskLogRow, 0)
	for rows.Next() {
		var row taskLogRow
		if err := rows.Scan(&row.ID, &row.InstanceID, &row.Level, &row.Message, &row.LoggedAt, &row.Source); err != nil {
			server.deps.Logger.Error("scan task log failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析任务日志数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleListTaskNotifications(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, task_id, channel, recipients, template, enabled, created_at FROM task_notifications ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list task notifications failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询任务通知列表失败")
		return
	}
	defer rows.Close()

	items := make([]taskNotificationRow, 0)
	for rows.Next() {
		var row taskNotificationRow
		if err := rows.Scan(&row.ID, &row.TaskID, &row.Channel, &row.Recipients, &row.Template, &row.Enabled, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan task notification failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析任务通知数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

// ── Task Development — orchestration actions ─────────────────────

func (server *Server) handleRunOrchestration(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	// Stub: mark as running; real impl would enqueue to scheduler
	_, err := server.deps.DB.Exec(r.Context(), `UPDATE task_orchestrations SET status='running', updated_at=$1 WHERE id=$2`, time.Now().UTC(), id)
	if err != nil {
		server.deps.Logger.Error("run orchestration failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "运行编排失败")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": "running"})
}

func (server *Server) handleStopOrchestration(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	_, err := server.deps.DB.Exec(r.Context(), `UPDATE task_orchestrations SET status='stopped', updated_at=$1 WHERE id=$2`, time.Now().UTC(), id)
	if err != nil {
		server.deps.Logger.Error("stop orchestration failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "停止编排失败")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": "stopped"})
}

func (server *Server) handleUpdateOrchestrationStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	now := time.Now().UTC()
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE task_orchestrations SET status=$1, updated_at=$2 WHERE id=$3`, req.Status, now, id)
	if err != nil {
		server.deps.Logger.Error("update orchestration status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新编排状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "编排不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

func (server *Server) handleListDagNodes(w http.ResponseWriter, r *http.Request) {
	// Stub: no dag_nodes table yet; return empty list
	httpx.Success(w, []any{})
}

func (server *Server) handleListDagRunHistory(w http.ResponseWriter, r *http.Request) {
	orchID := r.PathValue("id")
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, orchestration_id, status, started_at, finished_at, duration_ms, triggered_by, run_type, error_message, retry_count, max_retries, tasks_total, tasks_success, tasks_failed, created_at FROM task_dag_runs WHERE orchestration_id = $1 ORDER BY created_at DESC`, orchID)
	if err != nil {
		server.deps.Logger.Error("list dag run history failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询DAG运行历史失败")
		return
	}
	defer rows.Close()
	items := make([]taskDagRunRow, 0)
	for rows.Next() {
		var row taskDagRunRow
		if err := rows.Scan(&row.ID, &row.OrchestrationID, &row.Status, &row.StartedAt, &row.FinishedAt, &row.DurationMs, &row.TriggeredBy, &row.RunType, &row.ErrorMessage, &row.RetryCount, &row.MaxRetries, &row.TasksTotal, &row.TasksSuccess, &row.TasksFailed, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan dag run failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析DAG运行数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

// ── Task Development — schedule overview & actions ─────────────────

func (server *Server) handleScheduleOverview(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, map[string]any{
		"totalSchedules":   0,
		"runningToday":     0,
		"waitingInstances": 0,
		"failedInstances":  0,
		"onTimeRate":       0,
		"backfillTasks":    0,
	})
}

func (server *Server) handleUpdateScheduleStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	now := time.Now().UTC()
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE task_schedules SET status=$1, updated_at=$2 WHERE id=$3`, req.Status, now, id)
	if err != nil {
		server.deps.Logger.Error("update schedule status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新调度状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "调度不存在")
		return
	}
	var s struct {
		ID            string     `json:"id"`
		Name          string     `json:"name"`
		TaskCode      string     `json:"taskCode"`
		TaskType      string     `json:"taskType"`
		Status        string     `json:"status"`
		LastRunStatus string     `json:"lastRunStatus"`
		Priority      string     `json:"priority"`
		Owner         string     `json:"owner"`
		Domain        string     `json:"domain"`
		Cron          string     `json:"cron"`
		Cycle         string     `json:"cycle"`
		NextRunAt     *time.Time `json:"nextRunTime"`
		LastRunAt     *time.Time `json:"lastRunAt"`
		AvgDuration   string     `json:"avgDuration"`
		ResourceGroup string     `json:"resourceGroup"`
		Description   string     `json:"description"`
		CreatedAt     time.Time  `json:"createdAt"`
		UpdatedAt     time.Time  `json:"updatedAt"`
	}
	err = server.deps.DB.QueryRow(r.Context(), `SELECT id, name, task_code, task_type, status, last_run_status, priority, owner, domain, cron, cycle, next_run_at, last_run_at, avg_duration, resource_group, description, created_at, updated_at FROM task_schedules WHERE id=$1`, id).Scan(
		&s.ID, &s.Name, &s.TaskCode, &s.TaskType, &s.Status,
		&s.LastRunStatus, &s.Priority, &s.Owner, &s.Domain, &s.Cron, &s.Cycle,
		&s.NextRunAt, &s.LastRunAt, &s.AvgDuration, &s.ResourceGroup, &s.Description,
		&s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		server.deps.Logger.Error("query schedule after update failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询调度失败")
		return
	}
	httpx.Success(w, s)
}

func (server *Server) handleRunSchedule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	now := time.Now().UTC()
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE task_schedules SET last_run_at=$1, status='running', updated_at=$1 WHERE id=$2`, now, id)
	if err != nil {
		server.deps.Logger.Error("run schedule failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "运行调度失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "调度不存在")
		return
	}
	var s taskScheduleRow
	err = server.deps.DB.QueryRow(r.Context(), `SELECT id, orchestration_id, name, task_code, task_type, status, last_run_status, priority, owner, domain, cron, cycle, next_run_at, last_run_at, avg_duration, resource_group, description, schedule_type, enabled, task_count, created_at, updated_at FROM task_schedules WHERE id=$1`, id).Scan(
		&s.ID, &s.OrchID, &s.Name, &s.TaskCode, &s.TaskType, &s.Status,
		&s.LastRunStatus, &s.Priority, &s.Owner, &s.Domain, &s.Cron, &s.Cycle,
		&s.NextRunAt, &s.LastRunAt, &s.AvgDuration, &s.ResourceGroup, &s.Description,
		&s.ScheduleType, &s.Enabled, &s.TaskCount, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		server.deps.Logger.Error("query schedule after run failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询调度失败")
		return
	}
	httpx.Success(w, s)
}

func (server *Server) handleListScheduleDependencies(w http.ResponseWriter, r *http.Request) {
	// Stub: no schedule_dependencies table yet
	httpx.Success(w, []any{})
}

func (server *Server) handleListScheduleCalendars(w http.ResponseWriter, r *http.Request) {
	// Stub: no schedule_calendars table yet
	httpx.Success(w, []any{})
}

func (server *Server) handleListScheduleBackfills(w http.ResponseWriter, r *http.Request) {
	// Stub: no backfills table yet
	httpx.Success(w, []any{})
}

func (server *Server) handleCreateScheduleBackfill(w http.ResponseWriter, r *http.Request) {
	// Stub: accept payload and return generated ID
	id := idutil.New("bfill")
	httpx.Success(w, map[string]string{"id": id, "status": "waiting"})
}

// ── Task Development — ops overview & recovery plans ──────────────

func (server *Server) handleOpsOverview(w http.ResponseWriter, r *http.Request) {
	var todayInstances, runningInstances, failedInstances, delayedInstances int
	todayStart := time.Now().UTC().Truncate(24 * time.Hour)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM task_instances WHERE created_at >= $1`, todayStart).Scan(&todayInstances)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM task_instances WHERE status = 'running'`).Scan(&runningInstances)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM task_instances WHERE status = 'failed'`).Scan(&failedInstances)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM task_instances WHERE status = 'delayed'`).Scan(&delayedInstances)
	httpx.Success(w, map[string]any{
		"todayInstances":     todayInstances,
		"runningInstances":   runningInstances,
		"failedInstances":    failedInstances,
		"delayedInstances":   delayedInstances,
		"avgRecoveryMinutes": 0,
		"queuePressure":      0,
	})
}

func (server *Server) handleListRecoveryPlans(w http.ResponseWriter, r *http.Request) {
	// Stub: no recovery_plans table yet
	httpx.Success(w, []any{})
}

func (server *Server) handleUpdateRecoveryPlanStatus(w http.ResponseWriter, r *http.Request) {
	// Stub: accept status update
	httpx.Success(w, map[string]string{"id": r.PathValue("id"), "status": "updated"})
}

func (server *Server) handleUpdateAlertStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE task_ops_alerts SET status=$1 WHERE id=$2`, req.Status, id)
	if err != nil {
		server.deps.Logger.Error("update alert status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新告警状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "告警不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

// ── Home module (stub) ───────────────────────────────────────────

func (server *Server) handleGovernanceOverview(w http.ResponseWriter, r *http.Request) {
	lifecycleStages := []map[string]any{
		{"phase": "01", "title": "数据产生", "module": "数据源", "flow": "业务系统产生原始数据", "gate": "来源登记", "view": "metadata/data-source", "iconKey": "database", "tone": "cyan", "domain": "规划准入"},
		{"phase": "02", "title": "数据采集", "module": "数据源", "flow": "通过采集任务入湖", "gate": "采集审核", "view": "development/data-sync", "iconKey": "upload", "tone": "sky", "domain": "规划准入"},
		{"phase": "03", "title": "数据入湖", "module": "数据源", "flow": "原始数据写入湖存储", "gate": "入湖校验", "view": "metadata/metadata-collect", "iconKey": "hardDrive", "tone": "teal", "domain": "治理资产"},
		{"phase": "04", "title": "资产注册", "module": "资产目录", "flow": "元数据采集和资产注册", "gate": "资产审核", "view": "asset/register", "iconKey": "fileCheck", "tone": "cyan", "domain": "治理资产"},
		{"phase": "05", "title": "标准映射", "module": "数据标准", "flow": "挂载标准和落标映射", "gate": "标准映射", "view": "standard/map", "iconKey": "gitBranch", "tone": "amber", "domain": "治理资产"},
		{"phase": "06", "title": "质量监控", "module": "质量规则", "flow": "配置质量规则并执行核查", "gate": "质量门禁", "view": "quality/rules", "iconKey": "shield", "tone": "rose", "domain": "治理资产"},
		{"phase": "07", "title": "安全分级", "module": "安全分级", "flow": "识别敏感字段并定级", "gate": "安全分级", "view": "security/level", "iconKey": "lock", "tone": "violet", "domain": "治理资产"},
		{"phase": "08", "title": "数据开发", "module": "脚本开发", "flow": "SQL/Python/Shell脚本开发和任务编排", "gate": "开发审核", "view": "development/script-dev", "iconKey": "code", "tone": "sky", "domain": "加工供给"},
		{"phase": "09", "title": "数据服务", "module": "数据服务", "flow": "封装API对外提供数据", "gate": "服务审批", "view": "service/api", "iconKey": "api", "tone": "teal", "domain": "加工供给"},
		{"phase": "10", "title": "数据消费", "module": "数据服务", "flow": "数据产品和报表消费", "gate": "消费授权", "view": "service/sharing", "iconKey": "eye", "tone": "cyan", "domain": "运营闭环"},
		{"phase": "11", "title": "运营监控", "module": "质量监控", "flow": "运营指标监控和告警", "gate": "运营巡检", "view": "quality/monitor", "iconKey": "activity", "tone": "lime", "domain": "运营闭环"},
		{"phase": "12", "title": "归档退役", "module": "资产目录", "flow": "生命周期结束资产归档", "gate": "归档审批", "view": "asset/overview", "iconKey": "archive", "tone": "amber", "domain": "运营闭环"},
	}
	controls := []map[string]any{
		{"name": "标准落标率", "desc": "已映射标准字段占比", "state": "正常", "view": "standard/eval"},
		{"name": "质量通过率", "desc": "质量规则整体通过率", "state": "关注", "view": "quality/report"},
		{"name": "安全分级覆盖率", "desc": "敏感字段分级覆盖率", "state": "正常", "view": "security/level"},
		{"name": "API 可用性", "desc": "数据服务接口可用率", "state": "正常", "view": "service/api"},
		{"name": "资产登记率", "desc": "已注册资产占比", "state": "阻断", "view": "asset/register"},
	}
	signals := []map[string]any{
		{"label": "未注册资产", "value": "47", "desc": "源系统新增表未注册"},
		{"label": "未映射标准", "value": "23", "desc": "已注册字段未挂标准"},
		{"label": "未分级字段", "value": "12", "desc": "敏感字段未定级"},
	}
	workItems := []map[string]any{
		{"title": "交易域-订单表字段 phone 未分级", "desc": "phone_inquiry 被标记为敏感字段，待定级", "owner": "张三丰", "severity": "P1", "view": "security/level"},
		{"title": "客户域-客户信息表未注册", "desc": "CRM 系统新增表未注册到资产目录", "owner": "李四", "severity": "P2", "view": "asset/register"},
		{"title": "支付域-对账延迟超过阈值", "desc": "当日对账任务延迟 23 分钟", "owner": "王五", "severity": "P3", "view": "quality/monitor"},
	}
	httpx.Success(w, map[string]any{
		"lifecycleStages": lifecycleStages,
		"controls":        controls,
		"signals":         signals,
		"workItems":       workItems,
	})
}
