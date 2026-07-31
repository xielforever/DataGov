package server

// FE_NO_BE 补齐批次 3：质量指标（含 MetricManage 页面契约增强）、API 服务、
// 数据共享、运维监控。数据表由 000024_service_ops.sql 建立；
// 查询逻辑抽为包级函数（expansionDB 接口）以便 pgxmock 单测注入。
// 000020 的 data_service_apis / data_service_shares stub 为 API 授权关系模型，
// 与页面契约不符，保持不动；页面契约由 service_apis / service_share_assets 承载。

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"datagov/backend/internal/platform/httpx"
	"datagov/backend/internal/platform/idutil"
)

// ── 质量指标（MetricManage.tsx 契约）───────────────────────────────

type qualityMetricRow struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	BizName     string   `json:"bizName"`
	Code        string   `json:"code"`
	Type        string   `json:"type"`
	Category    string   `json:"category"`
	Status      string   `json:"status"`
	Unit        string   `json:"unit"`
	Formula     string   `json:"formula"`
	Dimensions  []string `json:"dimensions"`
	UsedBy      int      `json:"usedBy"`
	Certified   bool     `json:"certified"`
	Definition  string   `json:"definition"`
	UpdateFreq  string   `json:"updateFreq"`
	SourceTbl   string   `json:"sourceTable"`
	Version     string   `json:"version"`
	Owner       string   `json:"owner"`
	Department  string   `json:"department"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	CreatedAt   string   `json:"createdAt"`
	UpdatedAt   string   `json:"updatedAt"`
}

const qualityMetricColumns = `id, name, biz_name, code, type, category, status, unit, formula, dimensions, used_by, certified, definition, update_freq, source_table, version, owner, department, description, tags, to_char(created_at, 'YYYY-MM-DD'), to_char(updated_at, 'YYYY-MM-DD')`

type qualityMetricFilter struct {
	Keyword  string
	Type     string
	Category string
	Status   string
}

func queryQualityMetrics(ctx context.Context, db expansionDB, filter qualityMetricFilter) ([]qualityMetricRow, error) {
	sql := `SELECT ` + qualityMetricColumns + ` FROM quality_metrics`
	conditions := make([]string, 0, 4)
	args := make([]any, 0, 4)
	if filter.Keyword != "" {
		args = append(args, "%"+filter.Keyword+"%")
		placeholder := fmt.Sprintf("$%d", len(args))
		conditions = append(conditions, "(name ILIKE "+placeholder+" OR biz_name ILIKE "+placeholder+" OR code ILIKE "+placeholder+")")
	}
	if filter.Type != "" {
		args = append(args, filter.Type)
		conditions = append(conditions, fmt.Sprintf("type = $%d", len(args)))
	}
	if filter.Category != "" {
		args = append(args, filter.Category)
		conditions = append(conditions, fmt.Sprintf("category = $%d", len(args)))
	}
	if filter.Status != "" {
		args = append(args, filter.Status)
		conditions = append(conditions, fmt.Sprintf("status = $%d", len(args)))
	}
	if len(conditions) > 0 {
		sql += " WHERE " + strings.Join(conditions, " AND ")
	}
	sql += " ORDER BY used_by DESC, created_at DESC"

	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]qualityMetricRow, 0)
	for rows.Next() {
		var m qualityMetricRow
		if err := rows.Scan(&m.ID, &m.Name, &m.BizName, &m.Code, &m.Type, &m.Category, &m.Status, &m.Unit,
			&m.Formula, &m.Dimensions, &m.UsedBy, &m.Certified, &m.Definition, &m.UpdateFreq, &m.SourceTbl,
			&m.Version, &m.Owner, &m.Department, &m.Description, &m.Tags, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, m)
	}
	return items, rows.Err()
}

func (server *Server) handleListQualityMetrics(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	items, err := queryQualityMetrics(r.Context(), server.deps.DB, qualityMetricFilter{
		Keyword:  query.Get("keyword"),
		Type:     query.Get("type"),
		Category: query.Get("category"),
		Status:   query.Get("status"),
	})
	if err != nil {
		server.deps.Logger.Error("list quality metrics failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询指标列表失败")
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateQualityMetric(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Code        string `json:"code"`
		Category    string `json:"category"`
		Unit        string `json:"unit"`
		Formula     string `json:"formula"`
		Description string `json:"description"`
		Owner       string `json:"owner"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "指标请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "指标名称不能为空")
		return
	}

	now := time.Now()
	row := qualityMetricRow{
		ID: idutil.New("qm_"), Name: req.Name, BizName: req.Name, Code: req.Code,
		Type: "atomic", Category: req.Category, Status: "draft", Unit: req.Unit,
		Formula: req.Formula, Dimensions: []string{}, Certified: false,
		Definition: req.Description, UpdateFreq: "每日", Version: "v1.0",
		Owner: req.Owner, Description: req.Description, Tags: []string{},
		CreatedAt: now.Format("2006-01-02"), UpdatedAt: now.Format("2006-01-02"),
	}
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO quality_metrics (id, name, biz_name, code, type, category, status, unit, formula, dimensions, used_by, certified, definition, update_freq, source_table, version, owner, department, description, tags, created_at, updated_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22)`,
		row.ID, row.Name, row.BizName, row.Code, row.Type, row.Category, row.Status, row.Unit,
		row.Formula, row.Dimensions, row.UsedBy, row.Certified, row.Definition, row.UpdateFreq,
		row.SourceTbl, row.Version, row.Owner, row.Department, row.Description, row.Tags, now, now)
	if err != nil {
		server.deps.Logger.Error("create quality metric failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "创建指标失败")
		return
	}
	httpx.Success(w, row)
}

type qualityMetricOverview struct {
	TotalMetrics     int                  `json:"totalMetrics"`
	AtomicCount      int                  `json:"atomicCount"`
	DerivedCount     int                  `json:"derivedCount"`
	CompositeCount   int                  `json:"compositeCount"`
	CertifiedRate    float64              `json:"certifiedRate"`
	CoverageByDomain []qualityMetricCover `json:"coverageByDomain"`
}

type qualityMetricCover struct {
	Domain string `json:"domain"`
	Count  int    `json:"count"`
}

func queryQualityMetricOverview(ctx context.Context, db expansionDB) (qualityMetricOverview, error) {
	var overview qualityMetricOverview
	var certified int
	err := db.QueryRow(ctx,
		`SELECT COUNT(*), COUNT(*) FILTER (WHERE type = 'atomic'), COUNT(*) FILTER (WHERE type = 'derived'),
		        COUNT(*) FILTER (WHERE type = 'composite'), COUNT(*) FILTER (WHERE certified) FROM quality_metrics`).
		Scan(&overview.TotalMetrics, &overview.AtomicCount, &overview.DerivedCount, &overview.CompositeCount, &certified)
	if err != nil {
		return overview, err
	}
	if overview.TotalMetrics > 0 {
		overview.CertifiedRate = math.Round(float64(certified)/float64(overview.TotalMetrics)*1000) / 10
	}
	rows, err := db.Query(ctx,
		`SELECT category, COUNT(*) FROM quality_metrics GROUP BY category ORDER BY COUNT(*) DESC, category`)
	if err != nil {
		return overview, err
	}
	defer rows.Close()
	overview.CoverageByDomain = make([]qualityMetricCover, 0)
	for rows.Next() {
		var cover qualityMetricCover
		if err := rows.Scan(&cover.Domain, &cover.Count); err != nil {
			return overview, err
		}
		overview.CoverageByDomain = append(overview.CoverageByDomain, cover)
	}
	return overview, rows.Err()
}

func (server *Server) handleQualityMetricOverview(w http.ResponseWriter, r *http.Request) {
	overview, err := queryQualityMetricOverview(r.Context(), server.deps.DB)
	if err != nil {
		server.deps.Logger.Error("query quality metric overview failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询指标概览失败")
		return
	}
	httpx.Success(w, overview)
}

var qualityMetricStatuses = map[string]bool{"published": true, "draft": true, "deprecated": true, "reviewing": true}

func (server *Server) handleUpdateQualityMetricStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求体格式错误")
		return
	}
	if !qualityMetricStatuses[req.Status] {
		httpx.Error(w, http.StatusBadRequest, 400, "非法的指标状态")
		return
	}
	tag, err := server.deps.DB.Exec(r.Context(),
		`UPDATE quality_metrics SET status = $2, updated_at = $3 WHERE id = $1`, id, req.Status, time.Now())
	if err != nil {
		server.deps.Logger.Error("update quality metric status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新指标状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "指标不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

func (server *Server) handleQualityMetricCategories(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(),
		`SELECT category, COUNT(*) FROM quality_metrics GROUP BY category ORDER BY COUNT(*) DESC, category`)
	if err != nil {
		server.deps.Logger.Error("query quality metric categories failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询指标业务域失败")
		return
	}
	defer rows.Close()
	type categoryItem struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	items := make([]categoryItem, 0)
	for rows.Next() {
		var item categoryItem
		if err := rows.Scan(&item.Name, &item.Count); err != nil {
			server.deps.Logger.Error("scan metric category failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析指标业务域失败")
			return
		}
		items = append(items, item)
	}
	httpx.Success(w, items)
}

// ── API 服务（DataServiceApi.tsx 契约）──────────────────────────────

type serviceApiRow struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	Method      string `json:"method"`
	Status      string `json:"status"`
	QPS         int    `json:"qps"`
	AvgLatency  string `json:"avgLatency"`
	P99Latency  string `json:"p99Latency"`
	ErrorRate   string `json:"errorRate"`
	CallerCount int    `json:"callerCount"`
	Version     string `json:"version"`
	Description string `json:"description"`
	TotalCalls  string `json:"totalCalls"`
	AuthType    string `json:"authType"`
	SLA         string `json:"sla"`
	Category    string `json:"category"`
	Owner       string `json:"owner"`
	Department  string `json:"department"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

const serviceApiColumns = `id, name, path, method, status, qps, avg_latency, p99_latency, error_rate, caller_count, version, description, total_calls, auth_type, sla, category, owner, department, created_at, updated_at`

func scanServiceApi(row pgx.Row, api *serviceApiRow) error {
	return row.Scan(&api.ID, &api.Name, &api.Path, &api.Method, &api.Status, &api.QPS, &api.AvgLatency,
		&api.P99Latency, &api.ErrorRate, &api.CallerCount, &api.Version, &api.Description, &api.TotalCalls,
		&api.AuthType, &api.SLA, &api.Category, &api.Owner, &api.Department, &api.CreatedAt, &api.UpdatedAt)
}

func (server *Server) handleListServiceApis(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	sql := `SELECT ` + serviceApiColumns + ` FROM service_apis`
	conditions := make([]string, 0, 3)
	args := make([]any, 0, 3)
	if keyword := query.Get("keyword"); keyword != "" {
		args = append(args, "%"+keyword+"%")
		placeholder := fmt.Sprintf("$%d", len(args))
		conditions = append(conditions, "(name ILIKE "+placeholder+" OR path ILIKE "+placeholder+")")
	}
	if status := query.Get("status"); status != "" {
		args = append(args, status)
		conditions = append(conditions, fmt.Sprintf("status = $%d", len(args)))
	}
	if category := query.Get("category"); category != "" {
		args = append(args, category)
		conditions = append(conditions, fmt.Sprintf("category = $%d", len(args)))
	}
	if len(conditions) > 0 {
		sql += " WHERE " + strings.Join(conditions, " AND ")
	}
	sql += " ORDER BY qps DESC, name"

	rows, err := server.deps.DB.Query(r.Context(), sql, args...)
	if err != nil {
		server.deps.Logger.Error("list service apis failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询 API 列表失败")
		return
	}
	defer rows.Close()
	items := make([]serviceApiRow, 0)
	for rows.Next() {
		var api serviceApiRow
		if err := scanServiceApi(rows, &api); err != nil {
			server.deps.Logger.Error("scan service api failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析 API 数据失败")
			return
		}
		items = append(items, api)
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateServiceApi(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Path        string `json:"path"`
		Method      string `json:"method"`
		DataSource  string `json:"dataSource"`
		Description string `json:"description"`
		RateLimit   int    `json:"rateLimit"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求体格式错误")
		return
	}
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Path) == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "API 名称与路径不能为空")
		return
	}
	method := strings.ToUpper(req.Method)
	if method == "" {
		method = "GET"
	}
	now := time.Now().Format("2006-01-02 15:04")
	row := serviceApiRow{
		ID: idutil.New("sapi_"), Name: req.Name, Path: req.Path, Method: method,
		Status: "offline", AvgLatency: "-", P99Latency: "-", ErrorRate: "0.00%",
		Version: "v1.0", Description: req.Description, TotalCalls: "0",
		AuthType: "Token", SLA: "99.9%", Category: "数据服务", Owner: "管理员",
		Department: "数据平台部", CreatedAt: now, UpdatedAt: now,
	}
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO service_apis (id, name, path, method, status, qps, avg_latency, p99_latency, error_rate, caller_count, version, description, total_calls, auth_type, sla, category, owner, department, data_source, rate_limit, created_at, updated_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22)`,
		row.ID, row.Name, row.Path, row.Method, row.Status, row.QPS, row.AvgLatency, row.P99Latency,
		row.ErrorRate, row.CallerCount, row.Version, row.Description, row.TotalCalls, row.AuthType,
		row.SLA, row.Category, row.Owner, row.Department, req.DataSource, req.RateLimit, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		server.deps.Logger.Error("create service api failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "创建 API 失败")
		return
	}
	httpx.Success(w, row)
}

var serviceApiStatuses = map[string]bool{"online": true, "offline": true, "maintaining": true}

func (server *Server) handleUpdateServiceApiStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求体格式错误")
		return
	}
	if !serviceApiStatuses[req.Status] {
		httpx.Error(w, http.StatusBadRequest, 400, "非法的 API 状态")
		return
	}
	tag, err := server.deps.DB.Exec(r.Context(),
		`UPDATE service_apis SET status = $2, updated_at = $3 WHERE id = $1`,
		id, req.Status, time.Now().Format("2006-01-02 15:04"))
	if err != nil {
		server.deps.Logger.Error("update service api status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新 API 状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "API 不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

type serviceApiOverview struct {
	TotalApis       int     `json:"totalApis"`
	OnlineApis      int     `json:"onlineApis"`
	TotalQps        int     `json:"totalQps"`
	TotalCallsToday string  `json:"totalCallsToday"`
	AvgLatencyMs    int     `json:"avgLatencyMs"`
	P99LatencyMs    int     `json:"p99LatencyMs"`
	SLACompliance   float64 `json:"slaCompliance"`
	AvgErrorRate    float64 `json:"avgErrorRate"`
}

// numericPrefix 解析 "45ms" / "99.95%" / "0.02%" 之类展示文本的数值前缀。
func numericPrefix(value string) float64 {
	end := 0
	for end < len(value) && (value[end] >= '0' && value[end] <= '9' || value[end] == '.') {
		end++
	}
	if end == 0 {
		return 0
	}
	var parsed float64
	if _, err := fmt.Sscanf(value[:end], "%f", &parsed); err != nil {
		return 0
	}
	return parsed
}

// formatCallCount 把调用量格式化为中文习惯展示（万 / 亿）。
func formatCallCount(count int64) string {
	switch {
	case count >= 100_000_000:
		return fmt.Sprintf("%.1f 亿", float64(count)/1e8)
	case count >= 10_000:
		return fmt.Sprintf("%.0f 万", float64(count)/1e4)
	default:
		return fmt.Sprintf("%d", count)
	}
}

func queryServiceApiOverview(ctx context.Context, db expansionDB) (serviceApiOverview, error) {
	rows, err := db.Query(ctx, `SELECT status, qps, avg_latency, p99_latency, error_rate, sla FROM service_apis`)
	if err != nil {
		return serviceApiOverview{}, err
	}
	defer rows.Close()

	var overview serviceApiOverview
	var slaSum, errSum, avgLatSum, p99Sum float64
	for rows.Next() {
		var status, avgLatency, p99Latency, errorRate, sla string
		var qps int
		if err := rows.Scan(&status, &qps, &avgLatency, &p99Latency, &errorRate, &sla); err != nil {
			return serviceApiOverview{}, err
		}
		overview.TotalApis++
		slaSum += numericPrefix(sla)
		if status == "online" {
			overview.OnlineApis++
			overview.TotalQps += qps
			avgLatSum += numericPrefix(avgLatency)
			p99Sum += numericPrefix(p99Latency)
			errSum += numericPrefix(errorRate)
		}
	}
	if err := rows.Err(); err != nil {
		return serviceApiOverview{}, err
	}
	if overview.TotalApis > 0 {
		overview.SLACompliance = math.Round(slaSum/float64(overview.TotalApis)*100) / 100
	}
	if overview.OnlineApis > 0 {
		overview.AvgLatencyMs = int(math.Round(avgLatSum / float64(overview.OnlineApis)))
		overview.P99LatencyMs = int(math.Round(p99Sum / float64(overview.OnlineApis)))
		overview.AvgErrorRate = math.Round(errSum/float64(overview.OnlineApis)*100) / 100
	}
	// 今日调用量按当前总 QPS 折算展示
	overview.TotalCallsToday = formatCallCount(int64(overview.TotalQps) * 86_400)
	return overview, nil
}

func (server *Server) handleServiceApiOverview(w http.ResponseWriter, r *http.Request) {
	overview, err := queryServiceApiOverview(r.Context(), server.deps.DB)
	if err != nil {
		server.deps.Logger.Error("query service api overview failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询 API 概览失败")
		return
	}
	httpx.Success(w, overview)
}

// ── 数据共享（DataSharing.tsx 契约）─────────────────────────────────

type serviceShareAssetRow struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	BizName      string   `json:"bizName"`
	Type         string   `json:"type"`
	Level        string   `json:"level"`
	Status       string   `json:"status"`
	Category     string   `json:"category"`
	Downloads    int      `json:"downloads"`
	Visits       int      `json:"visits"`
	Rating       float64  `json:"rating"`
	Description  string   `json:"description"`
	Schema       *int     `json:"schema"`
	Size         string   `json:"size"`
	UpdateFreq   string   `json:"updateFreq"`
	Provider     string   `json:"provider"`
	ProviderDept string   `json:"providerDept"`
	Tags         []string `json:"tags"`
	UpdatedAt    string   `json:"updatedAt"`
}

func (server *Server) handleListServiceShares(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	sql := `SELECT id, name, biz_name, type, level, status, category, downloads, visits, rating::float8, description, schema_count, size, update_freq, provider, provider_dept, tags, updated_at FROM service_share_assets`
	conditions := make([]string, 0, 4)
	args := make([]any, 0, 4)
	if keyword := query.Get("keyword"); keyword != "" {
		args = append(args, "%"+keyword+"%")
		placeholder := fmt.Sprintf("$%d", len(args))
		conditions = append(conditions, "(name ILIKE "+placeholder+" OR biz_name ILIKE "+placeholder+")")
	}
	for _, field := range []string{"level", "type", "category"} {
		if value := query.Get(field); value != "" {
			args = append(args, value)
			conditions = append(conditions, fmt.Sprintf("%s = $%d", field, len(args)))
		}
	}
	if len(conditions) > 0 {
		sql += " WHERE " + strings.Join(conditions, " AND ")
	}
	sql += " ORDER BY visits DESC"

	rows, err := server.deps.DB.Query(r.Context(), sql, args...)
	if err != nil {
		server.deps.Logger.Error("list service shares failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询共享资产失败")
		return
	}
	defer rows.Close()
	items := make([]serviceShareAssetRow, 0)
	for rows.Next() {
		var asset serviceShareAssetRow
		if err := rows.Scan(&asset.ID, &asset.Name, &asset.BizName, &asset.Type, &asset.Level, &asset.Status,
			&asset.Category, &asset.Downloads, &asset.Visits, &asset.Rating, &asset.Description, &asset.Schema,
			&asset.Size, &asset.UpdateFreq, &asset.Provider, &asset.ProviderDept, &asset.Tags, &asset.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan service share failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析共享资产失败")
			return
		}
		items = append(items, asset)
	}
	httpx.Success(w, items)
}

func applyServiceShareAsset(ctx context.Context, db expansionDB, id string) (int, error) {
	var status string
	if err := db.QueryRow(ctx, `SELECT status FROM service_share_assets WHERE id = $1`, id).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return http.StatusNotFound, errors.New("共享资产不存在")
		}
		return http.StatusInternalServerError, err
	}
	if status != "approved" {
		return http.StatusBadRequest, errors.New("仅已上架资产可申请使用")
	}
	_, err := db.Exec(ctx,
		`UPDATE service_share_assets SET status = 'applied', updated_at = $2 WHERE id = $1`,
		id, time.Now().Format("2006-01-02 15:04"))
	if err != nil {
		return http.StatusInternalServerError, err
	}
	return http.StatusOK, nil
}

func (server *Server) handleApplyServiceShare(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	status, err := applyServiceShareAsset(r.Context(), server.deps.DB, id)
	if err != nil {
		if status == http.StatusInternalServerError {
			server.deps.Logger.Error("apply service share failed", "error", err)
			httpx.Error(w, status, 500, "申请共享资产失败")
			return
		}
		httpx.Error(w, status, status, err.Error())
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": "applied"})
}

type serviceSharingOverview struct {
	TotalAssets      int     `json:"totalAssets"`
	ApprovedAssets   int     `json:"approvedAssets"`
	AppliedThisMonth int     `json:"appliedThisMonth"`
	PendingAssets    int     `json:"pendingAssets"`
	WeeklyVisits     int     `json:"weeklyVisits"`
	TotalDownloads   int     `json:"totalDownloads"`
	AvgRating        float64 `json:"avgRating"`
	TopCategory      string  `json:"topCategory"`
}

func queryServiceSharingOverview(ctx context.Context, db expansionDB) (serviceSharingOverview, error) {
	var overview serviceSharingOverview
	err := db.QueryRow(ctx,
		`SELECT COUNT(*), COUNT(*) FILTER (WHERE status = 'approved'), COUNT(*) FILTER (WHERE status = 'applied'),
		        COUNT(*) FILTER (WHERE status = 'pending'), COALESCE(SUM(visits), 0), COALESCE(SUM(downloads), 0),
		        COALESCE(ROUND(AVG(rating), 1), 0)::float8
		 FROM service_share_assets`).
		Scan(&overview.TotalAssets, &overview.ApprovedAssets, &overview.AppliedThisMonth,
			&overview.PendingAssets, &overview.WeeklyVisits, &overview.TotalDownloads, &overview.AvgRating)
	if err != nil {
		return overview, err
	}
	if err := db.QueryRow(ctx,
		`SELECT category FROM service_share_assets GROUP BY category ORDER BY SUM(visits) DESC, category LIMIT 1`).
		Scan(&overview.TopCategory); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return overview, err
	}
	return overview, nil
}

func (server *Server) handleServiceSharingOverview(w http.ResponseWriter, r *http.Request) {
	overview, err := queryServiceSharingOverview(r.Context(), server.deps.DB)
	if err != nil {
		server.deps.Logger.Error("query sharing overview failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询共享概览失败")
		return
	}
	httpx.Success(w, overview)
}

// ── 运维监控（ops services / alerts）────────────────────────────────

type opsServiceRow struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	Uptime    string `json:"uptime"`
	CPU       string `json:"cpu"`
	Memory    string `json:"memory"`
	QPS       int    `json:"qps"`
	Latency   string `json:"latency"`
	Instances int    `json:"instances"`
	UpdatedAt string `json:"updatedAt"`
}

func (server *Server) handleListOpsServices(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(),
		`SELECT id, name, type, status, uptime, cpu, memory, qps, latency, instances, updated_at FROM ops_services ORDER BY id`)
	if err != nil {
		server.deps.Logger.Error("list ops services failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询服务状态失败")
		return
	}
	defer rows.Close()
	items := make([]opsServiceRow, 0)
	for rows.Next() {
		var row opsServiceRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Type, &row.Status, &row.Uptime, &row.CPU, &row.Memory,
			&row.QPS, &row.Latency, &row.Instances, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan ops service failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析服务状态失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

type opsAlertRow struct {
	ID         string `json:"id"`
	Level      string `json:"level"`
	Title      string `json:"title"`
	Message    string `json:"message"`
	Service    string `json:"service"`
	Resolved   bool   `json:"resolved"`
	CreatedAt  string `json:"createdAt"`
	ResolvedAt string `json:"resolvedAt,omitempty"`
}

func (server *Server) handleListOpsMonitorAlerts(w http.ResponseWriter, r *http.Request) {
	sql := `SELECT id, level, title, message, service, resolved, created_at, resolved_at FROM ops_alerts`
	args := make([]any, 0, 1)
	if resolved := r.URL.Query().Get("resolved"); resolved == "true" || resolved == "false" {
		args = append(args, resolved == "true")
		sql += " WHERE resolved = $1"
	}
	sql += " ORDER BY created_at DESC"

	rows, err := server.deps.DB.Query(r.Context(), sql, args...)
	if err != nil {
		server.deps.Logger.Error("list ops alerts failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询告警列表失败")
		return
	}
	defer rows.Close()
	items := make([]opsAlertRow, 0)
	for rows.Next() {
		var row opsAlertRow
		if err := rows.Scan(&row.ID, &row.Level, &row.Title, &row.Message, &row.Service, &row.Resolved,
			&row.CreatedAt, &row.ResolvedAt); err != nil {
			server.deps.Logger.Error("scan ops alert failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析告警数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

// resolveOpsAlert 幂等：已处理的告警保留原 resolved_at，重复调用仍返回成功。
func resolveOpsAlert(ctx context.Context, db expansionDB, id string) (bool, error) {
	tag, err := db.Exec(ctx,
		`UPDATE ops_alerts SET resolved = true, resolved_at = CASE WHEN resolved THEN resolved_at ELSE $2 END WHERE id = $1`,
		id, time.Now().Format("2006-01-02 15:04"))
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (server *Server) handleResolveOpsAlert(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	found, err := resolveOpsAlert(r.Context(), server.deps.DB, id)
	if err != nil {
		server.deps.Logger.Error("resolve ops alert failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "处理告警失败")
		return
	}
	if !found {
		httpx.Error(w, http.StatusNotFound, 404, "告警不存在")
		return
	}
	httpx.Success(w, map[string]any{"id": id, "resolved": true})
}
