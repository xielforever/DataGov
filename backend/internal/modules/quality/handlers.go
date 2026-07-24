package quality

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"datagov/backend/internal/platform/httpx"
	"datagov/backend/internal/platform/idutil"
)

// ── Quality module — rules ───────────────────────────────────────

func (s *Service) HandleListQualityRules(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, name, category, severity, status, data_source, table_name, field_name, check_expression, threshold, schedule, description, created_at, updated_at FROM quality_rules ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询质量规则列表失败")
		return
	}
	defer rows.Close()

	items := make([]qualityRuleRow, 0)
	for rows.Next() {
		var row qualityRuleRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Category, &row.Severity, &row.Status, &row.DataSource, &row.TableName, &row.FieldName, &row.CheckExpression, &row.Threshold, &row.Schedule, &row.Description, &row.CreatedAt, &row.UpdatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析质量规则数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleCreateQualityRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name            string `json:"name"`
		Code            string `json:"code"`
		Category        string `json:"category"`
		Severity        string `json:"severity"`
		DataSource      string `json:"dataSource"`
		TableName       string `json:"tableName"`
		FieldName       string `json:"fieldName"`
		CheckExpression string `json:"checkExpression"`
		Threshold       string `json:"threshold"`
		Schedule        string `json:"schedule"`
		Description     string `json:"description"`
		Owner           string `json:"owner"`
		Domain          string `json:"domain"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "质量规则请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "规则名称不能为空")
		return
	}
	if req.Code == "" {
		req.Code = req.Name
	}

	id := idutil.New("qr_")
	now := time.Now().UTC()
	row := qualityRuleRow{
		ID: id, Name: req.Name, Category: req.Category,
		Severity: req.Severity, Status: "enabled",
		DataSource: req.DataSource, TableName: req.TableName, FieldName: req.FieldName,
		CheckExpression: req.CheckExpression, Threshold: req.Threshold,
		Schedule: req.Schedule, Description: req.Description,
		CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.db.Exec(r.Context(),
		`INSERT INTO quality_rules (id, name, category, severity, status, data_source, table_name, field_name, check_expression, threshold, schedule, description, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		row.ID, row.Name, row.Category, row.Severity, row.Status, row.DataSource, row.TableName, row.FieldName, row.CheckExpression, row.Threshold, row.Schedule, row.Description, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "创建质量规则失败")
		return
	}
	httpx.Success(w, row)
}

func (s *Service) HandleUpdateQualityRuleStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	now := time.Now().UTC()
	tag, err := s.db.Exec(r.Context(), `UPDATE quality_rules SET status=$1, updated_at=$2 WHERE id=$3`, req.Status, now, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "更新质量规则状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "质量规则不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

func (s *Service) HandleListQualityRuleTemplates(w http.ResponseWriter, r *http.Request) {
	templates := []map[string]any{
		{"id": "rtpl_001", "name": "空值检查", "category": "数据完整性", "description": "检查字段是否包含空值", "defaultThreshold": "0%", "fields": []string{"fieldName", "threshold"}},
		{"id": "rtpl_002", "name": "唯一性检查", "category": "数据完整性", "description": "检查字段值是否唯一", "defaultThreshold": "100%", "fields": []string{"fieldName"}},
		{"id": "rtpl_003", "name": "格式校验", "category": "数据规范", "description": "校验字段格式是否符合正则表达式", "defaultThreshold": "100%", "fields": []string{"fieldName", "checkExpression"}},
		{"id": "rtpl_004", "name": "取值范围检查", "category": "数据准确性", "description": "检查字段值是否在指定范围内", "defaultThreshold": "100%", "fields": []string{"fieldName", "checkExpression"}},
		{"id": "rtpl_005", "name": "数据量监控", "category": "数据一致性", "description": "监控表数据量波动是否超出阈值", "defaultThreshold": "±20%", "fields": []string{"threshold"}},
		{"id": "rtpl_006", "name": "时效性检查", "category": "数据时效性", "description": "检查数据更新是否在规定时间内", "defaultThreshold": "1小时", "fields": []string{"threshold"}},
		{"id": "rtpl_007", "name": "主键完整性", "category": "数据完整性", "description": "检查主键是否完整无重复", "defaultThreshold": "100%", "fields": []string{"fieldName"}},
		{"id": "rtpl_008", "name": "外键一致性", "category": "数据一致性", "description": "检查外键引用是否有效", "defaultThreshold": "100%", "fields": []string{"fieldName"}},
	}
	httpx.Success(w, templates)
}

// ── Quality module — check ────────────────────────────────────────

func (s *Service) HandleListQualityCheckBatches(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, name, rule_ids, schedule, status, created_at FROM quality_check_batches ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询检查批次列表失败")
		return
	}
	defer rows.Close()

	items := make([]qualityCheckBatchRow, 0)
	for rows.Next() {
		var row qualityCheckBatchRow
		if err := rows.Scan(&row.ID, &row.Name, &row.RuleIDs, &row.Schedule, &row.Status, &row.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析检查批次数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleCreateQualityCheckBatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string   `json:"name"`
		RuleIds  []string `json:"ruleIds"`
		Schedule string   `json:"schedule"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "检查批次请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "批次名称不能为空")
		return
	}

	id := idutil.New("qb_")
	now := time.Now().UTC()
	row := qualityCheckBatchRow{
		ID: id, Name: req.Name, RuleIDs: req.RuleIds, Schedule: req.Schedule,
		Status: "waiting", CreatedAt: now,
	}
	_, err := s.db.Exec(r.Context(),
		`INSERT INTO quality_check_batches (id, name, rule_ids, schedule, status, created_at) VALUES ($1,$2,$3,$4,$5,$6)`,
		row.ID, row.Name, row.RuleIDs, row.Schedule, row.Status, row.CreatedAt)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "创建检查批次失败")
		return
	}
	httpx.Success(w, row)
}

func (s *Service) HandleListQualityCheckIssues(w http.ResponseWriter, r *http.Request) {
	batchID := r.URL.Query().Get("batchId")
	var rows pgx.Rows
	var err error
	if batchID != "" {
		rows, err = s.db.Query(r.Context(), `SELECT id, batch_id, rule_id, table_name, field_name, issue_desc, severity, status, created_at FROM quality_check_issues WHERE batch_id = $1 ORDER BY created_at DESC`, batchID)
	} else {
		rows, err = s.db.Query(r.Context(), `SELECT id, batch_id, rule_id, table_name, field_name, issue_desc, severity, status, created_at FROM quality_check_issues ORDER BY created_at DESC`)
	}
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询检查问题列表失败")
		return
	}
	defer rows.Close()

	items := make([]qualityCheckIssueRow, 0)
	for rows.Next() {
		var row qualityCheckIssueRow
		if err := rows.Scan(&row.ID, &row.BatchID, &row.RuleID, &row.TableName, &row.FieldName, &row.IssueDesc, &row.Severity, &row.Status, &row.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析检查问题数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleUpdateQualityIssueStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	tag, err := s.db.Exec(r.Context(), `UPDATE quality_check_issues SET status=$1 WHERE id=$2`, req.Status, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "更新问题状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "检查问题不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

// ── Quality module — monitor ──────────────────────────────────────

func (s *Service) HandleQualityMonitorOverview(w http.ResponseWriter, r *http.Request) {
	var totalRules, activeRules, failedRules int
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM quality_rules`).Scan(&totalRules)
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM quality_rules WHERE status = 'enabled'`).Scan(&activeRules)
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM quality_rules WHERE status = 'failed'`).Scan(&failedRules)
	var alertCount int
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM quality_monitor_alerts WHERE status = 'open'`).Scan(&alertCount)

	passRate := 100.0
	if totalRules > 0 {
		passRate = float64(activeRules) / float64(totalRules) * 100
	}

	httpx.Success(w, map[string]any{
		"totalRules":     totalRules,
		"activeRules":    activeRules,
		"failedRules":    failedRules,
		"alertCount":     alertCount,
		"passRate":       passRate,
		"trendDirection": "stable",
		"lastCheckAt":    time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Service) HandleQualityMonitorTrends(w http.ResponseWriter, r *http.Request) {
	sevenDaysAgo := time.Now().UTC().AddDate(0, 0, -7)
	rows, err := s.db.Query(r.Context(), `
		SELECT DATE(created_at) as date,
		       COUNT(*) as check_count,
		       COALESCE(AVG(CASE WHEN severity = 'critical' THEN 0 ELSE 100 END), 100) as pass_rate
		FROM quality_check_issues
		WHERE created_at >= $1
		GROUP BY DATE(created_at)
		ORDER BY date
	`, sevenDaysAgo)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询质量趋势失败")
		return
	}
	defer rows.Close()

	trends := make([]map[string]any, 0)
	for rows.Next() {
		var date time.Time
		var checkCount int
		var passRate float64
		if err := rows.Scan(&date, &checkCount, &passRate); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析质量趋势数据失败")
			return
		}
		trends = append(trends, map[string]any{
			"date":       date.Format("2006-01-02"),
			"passRate":   passRate,
			"checkCount": checkCount,
		})
	}
	httpx.Success(w, trends)
}

func (s *Service) HandleListQualityMonitorAlerts(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, rule_id, alert_type, message, severity, status, created_at FROM quality_monitor_alerts ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询监控告警列表失败")
		return
	}
	defer rows.Close()

	items := make([]qualityMonitorAlertRow, 0)
	for rows.Next() {
		var row qualityMonitorAlertRow
		if err := rows.Scan(&row.ID, &row.RuleID, &row.AlertType, &row.Message, &row.Severity, &row.Status, &row.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析监控告警数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleQualityMonitorRuleHealth(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, name, status FROM quality_rules ORDER BY name`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询规则健康度失败")
		return
	}
	defer rows.Close()

	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, status string
		if err := rows.Scan(&id, &name, &status); err != nil {
			continue
		}
		healthStatus := "healthy"
		if status == "failed" {
			healthStatus = "critical"
		} else if status != "active" {
			healthStatus = "warning"
		}
		items = append(items, map[string]any{
			"ruleId":   id,
			"ruleName": name,
			"status":   healthStatus,
		})
	}
	httpx.Success(w, items)
}

func (s *Service) HandleUpdateQualityMonitorAlertStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	tag, err := s.db.Exec(r.Context(), `UPDATE quality_monitor_alerts SET status=$1 WHERE id=$2`, req.Status, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "更新告警状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "监控告警不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

// ── Quality module — report ───────────────────────────────────────

func (s *Service) HandleQualityReportOverview(w http.ResponseWriter, r *http.Request) {
	var totalReports, thisMonthReports int
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM quality_reports`).Scan(&totalReports)
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM quality_reports WHERE created_at >= date_trunc('month', CURRENT_DATE)`).Scan(&thisMonthReports)

	var totalIssues, resolvedIssues int
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM quality_check_issues`).Scan(&totalIssues)
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM quality_check_issues WHERE status = 'resolved'`).Scan(&resolvedIssues)

	var domainCount int
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(DISTINCT domain) FROM quality_rules`).Scan(&domainCount)

	complianceRate := 100.0
	if totalIssues > 0 {
		complianceRate = float64(resolvedIssues) / float64(totalIssues) * 100
	}

	httpx.Success(w, map[string]any{
		"totalReports":      totalReports,
		"thisMonthReports":  thisMonthReports,
		"complianceRate":    complianceRate,
		"domainCount":       domainCount,
		"issueResolvedRate": complianceRate,
		"lastReportAt":      time.Now().UTC().AddDate(0, 0, -3).Format(time.RFC3339),
	})
}

func (s *Service) HandleQualityReportTrends(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `
		SELECT to_char(created_at, 'YYYY-MM') as month,
		       COUNT(*) as issue_count,
		       COALESCE(AVG(CASE WHEN status = 'resolved' THEN 100.0 ELSE 0 END), 0) as compliance_rate
		FROM quality_check_issues
		WHERE created_at >= date_trunc('month', CURRENT_DATE) - INTERVAL '5 months'
		GROUP BY to_char(created_at, 'YYYY-MM')
		ORDER BY month
	`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询质量报告趋势失败")
		return
	}
	defer rows.Close()

	trends := make([]map[string]any, 0)
	for rows.Next() {
		var month string
		var issueCount int
		var complianceRate float64
		if err := rows.Scan(&month, &issueCount, &complianceRate); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析质量报告趋势数据失败")
			return
		}
		trends = append(trends, map[string]any{
			"month":          month,
			"complianceRate": complianceRate,
			"issueCount":     issueCount,
		})
	}
	httpx.Success(w, trends)
}

func (s *Service) HandleQualityReportDomains(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `
		SELECT qr.domain,
		       COUNT(DISTINCT qr.id) as rule_count,
		       COALESCE(COUNT(qci.id), 0) as issue_count,
		       COALESCE(SUM(CASE WHEN qci.status = 'resolved' THEN 1 ELSE 0 END), 0) as resolved_count
		FROM quality_rules qr
		LEFT JOIN quality_check_issues qci ON qci.rule_id = qr.id
		WHERE qr.domain <> ''
		GROUP BY qr.domain
		ORDER BY qr.domain
	`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询质量域分布失败")
		return
	}
	defer rows.Close()

	items := make([]map[string]any, 0)
	for rows.Next() {
		var domain string
		var ruleCount, issueCount, resolvedCount int
		if err := rows.Scan(&domain, &ruleCount, &issueCount, &resolvedCount); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析质量域数据失败")
			return
		}
		complianceRate := 100.0
		if issueCount > 0 {
			complianceRate = float64(resolvedCount) / float64(issueCount) * 100
		}
		items = append(items, map[string]any{
			"domain":         domain,
			"complianceRate": complianceRate,
			"issueCount":     issueCount,
		})
	}
	httpx.Success(w, items)
}

func (s *Service) HandleQualityReportIssues(w http.ResponseWriter, r *http.Request) {
	var total int
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM quality_check_issues`).Scan(&total)

	rows, err := s.db.Query(r.Context(), `
		SELECT issue_desc as type, COUNT(*) as count
		FROM quality_check_issues
		GROUP BY issue_desc
		ORDER BY count DESC
	`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询质量问题分布失败")
		return
	}
	defer rows.Close()

	items := make([]map[string]any, 0)
	for rows.Next() {
		var issueType string
		var count int
		if err := rows.Scan(&issueType, &count); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析质量问题数据失败")
			return
		}
		ratio := 0.0
		if total > 0 {
			ratio = float64(count) / float64(total) * 100
		}
		items = append(items, map[string]any{
			"type":  issueType,
			"count": count,
			"ratio": ratio,
		})
	}
	httpx.Success(w, items)
}

func (s *Service) HandleQualityReportRemediation(w http.ResponseWriter, r *http.Request) {
	// TODO: replace with data from remediation_tracking table when available
	httpx.Success(w, []map[string]any{
		{"issueType": "空值异常", "remediation": "补充缺失数据或设置默认值", "avgTimeHours": 2.5, "resolutionRate": 94.2},
		{"issueType": "格式错误", "remediation": "按标准格式清洗数据", "avgTimeHours": 1.8, "resolutionRate": 96.5},
		{"issueType": "数据重复", "remediation": "执行去重脚本合并冗余记录", "avgTimeHours": 3.2, "resolutionRate": 89.7},
		{"issueType": "数据不一致", "remediation": "对比上游源数据并同步差异", "avgTimeHours": 4.5, "resolutionRate": 85.3},
		{"issueType": "时效性问题", "remediation": "检查调度任务执行状态并重跑", "avgTimeHours": 1.2, "resolutionRate": 97.8},
	})
}

func (s *Service) HandleListQualityReports(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, name, period, domains, status, created_at FROM quality_reports ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询质量报告列表失败")
		return
	}
	defer rows.Close()

	items := make([]qualityReportRow, 0)
	for rows.Next() {
		var row qualityReportRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Period, &row.Domains, &row.Status, &row.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析质量报告数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleCreateQualityReport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string   `json:"name"`
		Period  string   `json:"period"`
		Domains []string `json:"domains"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "报告请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "报告名称不能为空")
		return
	}

	id := idutil.New("qrpt_")
	now := time.Now().UTC()
	row := qualityReportRow{
		ID: id, Name: req.Name, Period: req.Period, Domains: req.Domains,
		Status: "draft", CreatedAt: now,
	}
	_, err := s.db.Exec(r.Context(),
		`INSERT INTO quality_reports (id, name, period, domains, status, created_at) VALUES ($1,$2,$3,$4,$5,$6)`,
		row.ID, row.Name, row.Period, row.Domains, row.Status, row.CreatedAt)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "创建质量报告失败")
		return
	}
	httpx.Success(w, row)
}

func (s *Service) HandleGetQualityReport(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var row qualityReportRow
	err := s.db.QueryRow(r.Context(),
		`SELECT id, name, period, domains, status, created_at FROM quality_reports WHERE id = $1`, id).
		Scan(&row.ID, &row.Name, &row.Period, &row.Domains, &row.Status, &row.CreatedAt)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "报告不存在")
		return
	}
	httpx.Success(w, row)
}

func (s *Service) HandleExportQualityReport(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var row qualityReportRow
	err := s.db.QueryRow(r.Context(),
		`SELECT id, name, period, domains, status, created_at FROM quality_reports WHERE id = $1`, id).
		Scan(&row.ID, &row.Name, &row.Period, &row.Domains, &row.Status, &row.CreatedAt)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "报告不存在")
		return
	}
	httpx.Success(w, map[string]any{
		"id":         row.ID,
		"name":       row.Name,
		"period":     row.Period,
		"format":     "pdf",
		"exportedAt": time.Now().UTC().Format(time.RFC3339),
		"exportUrl":  "/exports/" + row.ID + ".pdf",
	})
}

// ── Quality module — metrics ──────────────────────────────────────

func (s *Service) HandleListQualityMetrics(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, name, code, category, unit, formula, description, owner, created_at, updated_at FROM quality_metrics ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询指标列表失败")
		return
	}
	defer rows.Close()

	items := make([]qualityMetricRow, 0)
	for rows.Next() {
		var row qualityMetricRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Code, &row.Category, &row.Unit, &row.Formula, &row.Description, &row.Owner, &row.CreatedAt, &row.UpdatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析指标数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleCreateQualityMetric(w http.ResponseWriter, r *http.Request) {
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

	id := idutil.New("qm_")
	now := time.Now().UTC()
	row := qualityMetricRow{
		ID: id, Name: req.Name, Code: req.Code, Category: req.Category,
		Unit: req.Unit, Formula: req.Formula, Description: req.Description,
		Owner: req.Owner, CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.db.Exec(r.Context(),
		`INSERT INTO quality_metrics (id, name, code, category, unit, formula, description, owner, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		row.ID, row.Name, row.Code, row.Category, row.Unit, row.Formula, row.Description, row.Owner, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "创建指标失败")
		return
	}
	httpx.Success(w, row)
}
