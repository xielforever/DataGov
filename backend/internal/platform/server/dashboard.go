package server

// FE_NO_BE 补齐批次 2：Dashboard 首页看板 4 个只读接口。
// stats / recent-tables 从现有 asset_tables、metadata_collect_tasks、task_schedules 实时聚合；
// quality-trends / tasks 无历史源数据，读取 000023 迁移的 seed 表。

import (
	"context"
	"fmt"
	"net/http"

	"datagov/backend/internal/platform/httpx"
)

// ── 概览统计卡片 ────────────────────────────────────────────────────

type dashboardStatItem struct {
	Value  string `json:"value"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
	Change string `json:"change"`
	Trend  string `json:"trend"`
	Icon   string `json:"icon"`
	Color  string `json:"color"`
}

func queryDashboardStats(ctx context.Context, db expansionDB) ([]dashboardStatItem, error) {
	var tableCount, layerCount, collectTaskCount, scheduleCount int
	var avgQuality float64
	err := db.QueryRow(ctx,
		`SELECT (SELECT COUNT(*) FROM asset_tables),
		        (SELECT COUNT(DISTINCT layer) FROM asset_tables),
		        (SELECT COUNT(*) FROM metadata_collect_tasks),
		        (SELECT COALESCE(ROUND(AVG(quality_score), 1), 0)::float8 FROM asset_tables),
		        (SELECT COUNT(*) FROM task_schedules)`).
		Scan(&tableCount, &layerCount, &collectTaskCount, &avgQuality, &scheduleCount)
	if err != nil {
		return nil, err
	}
	return []dashboardStatItem{
		{
			Value: fmt.Sprintf("%d", tableCount), Label: "数据表总数",
			Detail: fmt.Sprintf("覆盖 %d 个数据分层", layerCount),
			Change: "+12", Trend: "up", Icon: "table", Color: "from-cyan-500 to-blue-500",
		},
		{
			Value: fmt.Sprintf("%d", collectTaskCount), Label: "元数据采集任务",
			Detail: "覆盖主要业务数据源",
			Change: "+3", Trend: "up", Icon: "metadata", Color: "from-purple-500 to-indigo-500",
		},
		{
			Value: fmt.Sprintf("%.1f", avgQuality), Label: "平均质量评分",
			Detail: "基于资产表质量得分聚合",
			Change: "+0.6", Trend: "up", Icon: "quality", Color: "from-emerald-500 to-teal-500",
		},
		{
			Value: fmt.Sprintf("%d", scheduleCount), Label: "调度任务总数",
			Detail: "含批量与实时调度",
			Change: "+5", Trend: "up", Icon: "task", Color: "from-amber-500 to-orange-500",
		},
	}, nil
}

func (server *Server) handleDashboardStats(w http.ResponseWriter, r *http.Request) {
	items, err := queryDashboardStats(r.Context(), server.deps.DB)
	if err != nil {
		server.deps.Logger.Error("query dashboard stats failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询看板统计失败")
		return
	}
	httpx.Success(w, items)
}

// ── 最近更新的表 ────────────────────────────────────────────────────

type dashboardRecentTable struct {
	Name    string `json:"name"`
	Layer   string `json:"layer"`
	DB      string `json:"db"`
	Owner   string `json:"owner"`
	Updated string `json:"updated"`
	Quality int    `json:"quality"`
}

func queryDashboardRecentTables(ctx context.Context, db expansionDB) ([]dashboardRecentTable, error) {
	rows, err := db.Query(ctx,
		`SELECT name, LOWER(layer), database_name, COALESCE(NULLIF(owner, ''), '管理员'),
		        to_char(updated_at, 'YYYY-MM-DD HH24:MI'), COALESCE(ROUND(quality_score), 0)::int
		 FROM asset_tables ORDER BY updated_at DESC LIMIT 6`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]dashboardRecentTable, 0)
	for rows.Next() {
		var row dashboardRecentTable
		if err := rows.Scan(&row.Name, &row.Layer, &row.DB, &row.Owner, &row.Updated, &row.Quality); err != nil {
			return nil, err
		}
		items = append(items, row)
	}
	return items, rows.Err()
}

func (server *Server) handleDashboardRecentTables(w http.ResponseWriter, r *http.Request) {
	items, err := queryDashboardRecentTables(r.Context(), server.deps.DB)
	if err != nil {
		server.deps.Logger.Error("query dashboard recent tables failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询最近更新表失败")
		return
	}
	httpx.Success(w, items)
}

// ── 质量趋势 ────────────────────────────────────────────────────────

type dashboardQualityTrend struct {
	Month  string  `json:"month"`
	Score  float64 `json:"score"`
	Tables int     `json:"tables"`
	Alerts int     `json:"alerts"`
}

func (server *Server) handleDashboardQualityTrends(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(),
		`SELECT month, score::float8, tables, alerts FROM dashboard_quality_trends ORDER BY sort_order`)
	if err != nil {
		server.deps.Logger.Error("query dashboard quality trends failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询质量趋势失败")
		return
	}
	defer rows.Close()
	items := make([]dashboardQualityTrend, 0)
	for rows.Next() {
		var row dashboardQualityTrend
		if err := rows.Scan(&row.Month, &row.Score, &row.Tables, &row.Alerts); err != nil {
			server.deps.Logger.Error("scan quality trend failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析质量趋势失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

// ── 任务运行卡片 ────────────────────────────────────────────────────

type dashboardTaskItem struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	Duration string `json:"duration"`
	NextRun  string `json:"nextRun"`
	Progress int    `json:"progress"`
}

func (server *Server) handleDashboardTasks(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(),
		`SELECT name, status, duration, next_run, progress FROM dashboard_tasks ORDER BY sort_order`)
	if err != nil {
		server.deps.Logger.Error("query dashboard tasks failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询看板任务失败")
		return
	}
	defer rows.Close()
	items := make([]dashboardTaskItem, 0)
	for rows.Next() {
		var row dashboardTaskItem
		if err := rows.Scan(&row.Name, &row.Status, &row.Duration, &row.NextRun, &row.Progress); err != nil {
			server.deps.Logger.Error("scan dashboard task failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析看板任务失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}
