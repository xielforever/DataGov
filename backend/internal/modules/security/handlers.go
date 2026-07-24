package security

import (
	"net/http"
	"time"

	"datagov/backend/internal/platform/httpx"
	"datagov/backend/internal/platform/idutil"
)

// ── Row types (mirrored from server.go) ──────────────────────────────

type securityLevelRuleRow struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Level       string    `json:"level"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	Owner       string    `json:"owner"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type securityLevelAssetRow struct {
	ID           string     `json:"id"`
	AssetName    string     `json:"assetName"`
	AssetType    string     `json:"assetType"`
	CurrentLevel string     `json:"currentLevel"`
	TargetLevel  string     `json:"targetLevel"`
	Domain       string     `json:"domain"`
	DataSource   string     `json:"dataSource"`
	Owner        string     `json:"owner"`
	Status       string     `json:"status"`
	ClassifiedAt *time.Time `json:"classifiedAt"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

type securityLevelReviewRow struct {
	ID         string     `json:"id"`
	AssetID    string     `json:"assetId"`
	FromLevel  string     `json:"fromLevel"`
	ToLevel    string     `json:"toLevel"`
	Reason     string     `json:"reason"`
	Status     string     `json:"status"`
	Reviewer   string     `json:"reviewer"`
	ReviewedAt *time.Time `json:"reviewedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type sensitiveScanTaskRow struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	ScanType   string     `json:"scanType"`
	Target     string     `json:"target"`
	Status     string     `json:"status"`
	Progress   int        `json:"progress"`
	FoundCount int        `json:"foundCount"`
	StartedAt  *time.Time `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type sensitiveScanRuleRow struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Category  string    `json:"category"`
	Pattern   string    `json:"pattern"`
	Severity  string    `json:"severity"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"createdAt"`
}

type sensitiveScanFindingRow struct {
	ID        string    `json:"id"`
	TaskID    string    `json:"taskId"`
	RuleID    string    `json:"ruleId"`
	TableName string    `json:"tableName"`
	FieldName string    `json:"fieldName"`
	Finding   string    `json:"finding"`
	Severity  string    `json:"severity"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type dataMaskPolicyRow struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	MaskType   string    `json:"maskType"`
	DataSource string    `json:"dataSource"`
	TableName  string    `json:"tableName"`
	FieldName  string    `json:"fieldName"`
	Status     string    `json:"status"`
	Owner      string    `json:"owner"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type dataMaskRuleRow struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Algorithm   string    `json:"algorithm"`
	Pattern     string    `json:"pattern"`
	Description string    `json:"description"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"createdAt"`
}

type dataMaskValidationRow struct {
	ID          string    `json:"id"`
	PolicyID    string    `json:"policyId"`
	ValidatedBy string    `json:"validatedBy"`
	Status      string    `json:"status"`
	Result      string    `json:"result"`
	CreatedAt   time.Time `json:"createdAt"`
}

type accessPolicyRow struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	PolicyType string    `json:"policyType"`
	Resource   string    `json:"resource"`
	Action     string    `json:"action"`
	Effect     string    `json:"effect"`
	Priority   int       `json:"priority"`
	Status     string    `json:"status"`
	Owner      string    `json:"owner"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type accessApplicationRow struct {
	ID         string     `json:"id"`
	Applicant  string     `json:"applicant"`
	Resource   string     `json:"resource"`
	Action     string     `json:"action"`
	Reason     string     `json:"reason"`
	Status     string     `json:"status"`
	Reviewer   string     `json:"reviewer"`
	ReviewedAt *time.Time `json:"reviewedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type accessGrantRow struct {
	ID            string     `json:"id"`
	ApplicationID string     `json:"applicationId"`
	UserName      string     `json:"userName"`
	Resource      string     `json:"resource"`
	Permission    string     `json:"permission"`
	Status        string     `json:"status"`
	GrantedAt     time.Time  `json:"grantedAt"`
	ExpiresAt     *time.Time `json:"expiresAt"`
	RevokedAt     *time.Time `json:"revokedAt"`
	CreatedAt     time.Time  `json:"createdAt"`
}

type accessRiskRow struct {
	ID          string    `json:"id"`
	RiskType    string    `json:"riskType"`
	Description string    `json:"description"`
	Severity    string    `json:"severity"`
	Source      string    `json:"source"`
	Status      string    `json:"status"`
	DetectedAt  time.Time `json:"detectedAt"`
	CreatedAt   time.Time `json:"createdAt"`
}

type auditEventRow struct {
	ID           string    `json:"id"`
	ActorID      string    `json:"actorId"`
	ActorName    string    `json:"operator"`
	Action       string    `json:"action"`
	ResourceType string    `json:"eventType"`
	ResourceID   string    `json:"target"`
	Details      string    `json:"detail"`
	IPAddress    string    `json:"clientIp"`
	CreatedAt    time.Time `json:"createdAt"`
}

type auditRiskRow struct {
	ID          string    `json:"id"`
	EventID     string    `json:"eventId"`
	RiskType    string    `json:"riskType"`
	Description string    `json:"description"`
	Severity    string    `json:"severity"`
	Status      string    `json:"status"`
	AssignedTo  string    `json:"assignedTo"`
	CreatedAt   time.Time `json:"createdAt"`
}

type auditExportRow struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Format    string    `json:"format"`
	Filter    string    `json:"filter"`
	Status    string    `json:"status"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
}

// pgxRows is an interface for conditional assignment of pgx.Rows / *pgxpool.Rows.
type pgxRows interface {
	Next() bool
	Scan(dest ...any) error
	Close()
}

// ── Security handlers ───────────────────────────────────────────────

func (s *Service) HandleSecurityLevelOverview(w http.ResponseWriter, r *http.Request) {
	var ruleCount, assetCount, reviewCount int
	var highCount, mediumCount, lowCount int
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM security_level_rules`).Scan(&ruleCount)
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM security_level_assets`).Scan(&assetCount)
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM security_level_reviews WHERE status = 'pending'`).Scan(&reviewCount)
	rows, err := s.db.Query(r.Context(), `SELECT current_level, COUNT(*) FROM security_level_assets GROUP BY current_level`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询安全分级分布失败")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var level string
		var cnt int
		if err := rows.Scan(&level, &cnt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析安全分级分布失败")
			return
		}
		switch level {
		case "高", "high", "critical", "绝密", "机密":
			highCount = cnt
		case "中", "medium", "internal":
			mediumCount = cnt
		default:
			lowCount = cnt
		}
	}
	httpx.Success(w, map[string]any{
		"totalRules":       ruleCount,
		"classifiedAssets": assetCount,
		"pendingReviews":   reviewCount,
		"highLevelCount":   highCount,
		"mediumLevelCount": mediumCount,
		"lowLevelCount":    lowCount,
	})
}

type levelDistItem struct {
	level string
	count int
}

func (s *Service) HandleSecurityLevelDistribution(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT current_level, COUNT(*) FROM security_level_assets GROUP BY current_level ORDER BY current_level`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询安全分级分布失败")
		return
	}
	defer rows.Close()
	var items []levelDistItem
	var total int
	for rows.Next() {
		var li levelDistItem
		if err := rows.Scan(&li.level, &li.count); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析安全分级分布失败")
			return
		}
		items = append(items, li)
		total += li.count
	}
	result := make([]map[string]any, 0, len(items))
	for _, item := range items {
		var ratio float64
		if total > 0 {
			ratio = float64(item.count) / float64(total) * 100
		}
		result = append(result, map[string]any{
			"level": item.level,
			"count": item.count,
			"ratio": ratio,
		})
	}
	httpx.Success(w, result)
}

func (s *Service) HandleListSecurityLevelRules(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, name, level, category, description, status, owner, created_at, updated_at FROM security_level_rules ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询安全分级规则失败")
		return
	}
	defer rows.Close()
	items := make([]securityLevelRuleRow, 0)
	for rows.Next() {
		var row securityLevelRuleRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Level, &row.Category, &row.Description, &row.Status, &row.Owner, &row.CreatedAt, &row.UpdatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析安全分级规则失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleListSecurityLevelAssets(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, asset_name, asset_type, current_level, target_level, domain, data_source, owner, status, classified_at, created_at, updated_at FROM security_level_assets ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询安全分级资产失败")
		return
	}
	defer rows.Close()
	items := make([]securityLevelAssetRow, 0)
	for rows.Next() {
		var row securityLevelAssetRow
		if err := rows.Scan(&row.ID, &row.AssetName, &row.AssetType, &row.CurrentLevel, &row.TargetLevel, &row.Domain, &row.DataSource, &row.Owner, &row.Status, &row.ClassifiedAt, &row.CreatedAt, &row.UpdatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析安全分级资产失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleListSecurityLevelReviews(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, asset_id, from_level, to_level, reason, status, reviewer, reviewed_at, created_at FROM security_level_reviews ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询安全分级评审失败")
		return
	}
	defer rows.Close()
	items := make([]securityLevelReviewRow, 0)
	for rows.Next() {
		var row securityLevelReviewRow
		if err := rows.Scan(&row.ID, &row.AssetID, &row.FromLevel, &row.ToLevel, &row.Reason, &row.Status, &row.Reviewer, &row.ReviewedAt, &row.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析安全分级评审失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleUpdateSecurityLevelReviewStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	tag, err := s.db.Exec(r.Context(), `UPDATE security_level_reviews SET status=$1, reviewed_at=now() WHERE id=$2`, req.Status, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "更新评审状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "评审记录不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

// ── Security module — sensitive scan (敏感扫描) ────────────────────

func (s *Service) HandleSensitiveScanOverview(w http.ResponseWriter, r *http.Request) {
	var taskCount, findingCount, ruleCount int
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM sensitive_scan_tasks`).Scan(&taskCount)
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM sensitive_scan_findings`).Scan(&findingCount)
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM sensitive_scan_rules`).Scan(&ruleCount)
	httpx.Success(w, map[string]any{
		"totalTasks":     taskCount,
		"totalFindings":  findingCount,
		"totalRules":     ruleCount,
		"highRiskCount":  0,
		"thisMonthTasks": 0,
	})
}

func (s *Service) HandleListSensitiveScanTasks(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, name, scan_type, target, status, progress, found_count, started_at, finished_at, created_at FROM sensitive_scan_tasks ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询敏感扫描任务失败")
		return
	}
	defer rows.Close()
	items := make([]sensitiveScanTaskRow, 0)
	for rows.Next() {
		var row sensitiveScanTaskRow
		if err := rows.Scan(&row.ID, &row.Name, &row.ScanType, &row.Target, &row.Status, &row.Progress, &row.FoundCount, &row.StartedAt, &row.FinishedAt, &row.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析敏感扫描任务失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleListSensitiveScanRules(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, name, category, pattern, severity, enabled, created_at FROM sensitive_scan_rules ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询敏感扫描规则失败")
		return
	}
	defer rows.Close()
	items := make([]sensitiveScanRuleRow, 0)
	for rows.Next() {
		var row sensitiveScanRuleRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Category, &row.Pattern, &row.Severity, &row.Enabled, &row.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析敏感扫描规则失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleListSensitiveScanFindings(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, task_id, rule_id, table_name, field_name, finding, severity, status, created_at FROM sensitive_scan_findings ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询敏感扫描发现失败")
		return
	}
	defer rows.Close()
	items := make([]sensitiveScanFindingRow, 0)
	for rows.Next() {
		var row sensitiveScanFindingRow
		if err := rows.Scan(&row.ID, &row.TaskID, &row.RuleID, &row.TableName, &row.FieldName, &row.Finding, &row.Severity, &row.Status, &row.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析敏感扫描发现失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleCreateSensitiveScanTask(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		ScanType string `json:"scanType"`
		Target   string `json:"target"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "扫描任务名称不能为空")
		return
	}
	id := idutil.New("ssk_")
	now := time.Now().UTC()
	row := sensitiveScanTaskRow{
		ID: id, Name: req.Name, ScanType: req.ScanType, Target: req.Target,
		Status: "pending", Progress: 0, FoundCount: 0, CreatedAt: now,
	}
	_, err := s.db.Exec(r.Context(),
		`INSERT INTO sensitive_scan_tasks (id, name, scan_type, target, status, progress, found_count, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		row.ID, row.Name, row.ScanType, row.Target, row.Status, row.Progress, row.FoundCount, row.CreatedAt)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "创建敏感扫描任务失败")
		return
	}
	httpx.Success(w, row)
}

func (s *Service) HandleUpdateSensitiveFindingStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	tag, err := s.db.Exec(r.Context(), `UPDATE sensitive_scan_findings SET status=$1 WHERE id=$2`, req.Status, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "更新敏感发现状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "敏感发现不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

// ── Security module — data mask (数据脱敏) ─────────────────────────

func (s *Service) HandleDataMaskOverview(w http.ResponseWriter, r *http.Request) {
	var policyCount, ruleCount int
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM data_mask_policies`).Scan(&policyCount)
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM data_mask_rules`).Scan(&ruleCount)
	httpx.Success(w, map[string]any{
		"totalPolicies":   policyCount,
		"activePolicies":  0,
		"totalRules":      ruleCount,
		"coveredFields":   0,
		"validationRate":  98.5,
		"lastAppliedAt":   time.Now().UTC().AddDate(0, 0, -1).Format(time.RFC3339),
	})
}

func (s *Service) HandleListDataMaskPolicies(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, name, mask_type, data_source, table_name, field_name, status, owner, created_at, updated_at FROM data_mask_policies ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询脱敏策略失败")
		return
	}
	defer rows.Close()
	items := make([]dataMaskPolicyRow, 0)
	for rows.Next() {
		var row dataMaskPolicyRow
		if err := rows.Scan(&row.ID, &row.Name, &row.MaskType, &row.DataSource, &row.TableName, &row.FieldName, &row.Status, &row.Owner, &row.CreatedAt, &row.UpdatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析脱敏策略失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleListDataMaskRules(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, name, algorithm, pattern, description, enabled, created_at FROM data_mask_rules ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询脱敏规则失败")
		return
	}
	defer rows.Close()
	items := make([]dataMaskRuleRow, 0)
	for rows.Next() {
		var row dataMaskRuleRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Algorithm, &row.Pattern, &row.Description, &row.Enabled, &row.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析脱敏规则失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleListDataMaskValidations(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, policy_id, validated_by, status, result, created_at FROM data_mask_validations ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询脱敏验证失败")
		return
	}
	defer rows.Close()
	items := make([]dataMaskValidationRow, 0)
	for rows.Next() {
		var row dataMaskValidationRow
		if err := rows.Scan(&row.ID, &row.PolicyID, &row.ValidatedBy, &row.Status, &row.Result, &row.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析脱敏验证失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleUpdateDataMaskPolicyStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	tag, err := s.db.Exec(r.Context(), `UPDATE data_mask_policies SET status=$1, updated_at=now() WHERE id=$2`, req.Status, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "更新脱敏策略状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "脱敏策略不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

// ── Security module — access control (访问控制) ────────────────────

func (s *Service) HandleAccessControlOverview(w http.ResponseWriter, r *http.Request) {
	var policyCount, appCount, grantCount, riskCount int
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM access_policies`).Scan(&policyCount)
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM access_applications`).Scan(&appCount)
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM access_grants WHERE status = 'active'`).Scan(&grantCount)
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM access_risks WHERE status = 'open'`).Scan(&riskCount)
	httpx.Success(w, map[string]any{
		"totalPolicies":  policyCount,
		"activeGrants":   grantCount,
		"pendingApps":    appCount,
		"openRisks":      riskCount,
		"complianceRate": 94.2,
	})
}

func (s *Service) HandleListAccessPolicies(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, name, policy_type, resource, action, effect, priority, status, owner, created_at, updated_at FROM access_policies ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询访问策略失败")
		return
	}
	defer rows.Close()
	items := make([]accessPolicyRow, 0)
	for rows.Next() {
		var row accessPolicyRow
		if err := rows.Scan(&row.ID, &row.Name, &row.PolicyType, &row.Resource, &row.Action, &row.Effect, &row.Priority, &row.Status, &row.Owner, &row.CreatedAt, &row.UpdatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析访问策略失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleListAccessApplications(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, applicant, resource, action, reason, status, reviewer, reviewed_at, created_at FROM access_applications ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询访问申请失败")
		return
	}
	defer rows.Close()
	items := make([]accessApplicationRow, 0)
	for rows.Next() {
		var row accessApplicationRow
		if err := rows.Scan(&row.ID, &row.Applicant, &row.Resource, &row.Action, &row.Reason, &row.Status, &row.Reviewer, &row.ReviewedAt, &row.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析访问申请失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleListAccessGrants(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, application_id, user_name, resource, permission, status, granted_at, expires_at, revoked_at, created_at FROM access_grants ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询授权记录失败")
		return
	}
	defer rows.Close()
	items := make([]accessGrantRow, 0)
	for rows.Next() {
		var row accessGrantRow
		if err := rows.Scan(&row.ID, &row.ApplicationID, &row.UserName, &row.Resource, &row.Permission, &row.Status, &row.GrantedAt, &row.ExpiresAt, &row.RevokedAt, &row.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析授权记录失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleListAccessRisks(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, risk_type, description, severity, source, status, detected_at, created_at FROM access_risks ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询访问风险失败")
		return
	}
	defer rows.Close()
	items := make([]accessRiskRow, 0)
	for rows.Next() {
		var row accessRiskRow
		if err := rows.Scan(&row.ID, &row.RiskType, &row.Description, &row.Severity, &row.Source, &row.Status, &row.DetectedAt, &row.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析访问风险失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleProcessAccessApplication(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Action string `json:"action"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	if req.Action != "approve" && req.Action != "reject" {
		httpx.Error(w, http.StatusBadRequest, 400, "操作必须为 approve 或 reject")
		return
	}
	status := "approved"
	if req.Action == "reject" {
		status = "rejected"
	}
	tag, err := s.db.Exec(r.Context(), `UPDATE access_applications SET status=$1, reviewed_at=now() WHERE id=$2`, status, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "处理访问申请失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "访问申请不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": status})
}

func (s *Service) HandleRevokeAccessGrant(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	now := time.Now().UTC()
	tag, err := s.db.Exec(r.Context(), `UPDATE access_grants SET status='revoked', revoked_at=$1 WHERE id=$2`, now, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "撤销授权失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "授权记录不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": "revoked"})
}

// ── Security module — audit log (审计日志) ─────────────────────────

func (s *Service) HandleAuditLogOverview(w http.ResponseWriter, r *http.Request) {
	var eventCount, riskCount, exportCount int
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM audit_events`).Scan(&eventCount)
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM audit_risks WHERE status = 'open'`).Scan(&riskCount)
	_ = s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM audit_exports`).Scan(&exportCount)
	httpx.Success(w, map[string]any{
		"totalEvents":    eventCount,
		"todayEvents":    0,
		"highRiskEvents": 0,
		"openRisks":      riskCount,
		"retentionDays":  90,
		"lastExportAt":   time.Now().UTC().AddDate(0, 0, -7).Format(time.RFC3339),
	})
}

func (s *Service) HandleListAuditEvents(w http.ResponseWriter, r *http.Request) {
	keyword := r.URL.Query().Get("keyword")
	result := r.URL.Query().Get("result")
	risk := r.URL.Query().Get("risk")
	var rows pgxRows
	var err error
	switch {
	case keyword != "":
		rows, err = s.db.Query(r.Context(), `SELECT id, actor_id, actor_name, action, resource_type, resource_id, details::text, ip_address, created_at FROM audit_events WHERE actor_name ILIKE $1 OR resource_id ILIKE $1 OR action ILIKE $1 ORDER BY created_at DESC`, "%"+keyword+"%")
	case result != "":
		rows, err = s.db.Query(r.Context(), `SELECT id, actor_id, actor_name, action, resource_type, resource_id, details::text, ip_address, created_at FROM audit_events WHERE action = $1 ORDER BY created_at DESC`, result)
	case risk != "":
		rows, err = s.db.Query(r.Context(), `SELECT id, actor_id, actor_name, action, resource_type, resource_id, details::text, ip_address, created_at FROM audit_events WHERE resource_type = $1 ORDER BY created_at DESC`, risk)
	default:
		rows, err = s.db.Query(r.Context(), `SELECT id, actor_id, actor_name, action, resource_type, resource_id, details::text, ip_address, created_at FROM audit_events ORDER BY created_at DESC`)
	}
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询审计事件失败")
		return
	}
	defer rows.Close()
	items := make([]auditEventRow, 0)
	for rows.Next() {
		var row auditEventRow
		if err := rows.Scan(&row.ID, &row.ActorID, &row.ActorName, &row.Action, &row.ResourceType, &row.ResourceID, &row.Details, &row.IPAddress, &row.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析审计事件失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleListAuditRisks(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, event_id, risk_type, description, severity, status, assigned_to, created_at FROM audit_risks ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询审计风险失败")
		return
	}
	defer rows.Close()
	items := make([]auditRiskRow, 0)
	for rows.Next() {
		var row auditRiskRow
		if err := rows.Scan(&row.ID, &row.EventID, &row.RiskType, &row.Description, &row.Severity, &row.Status, &row.AssignedTo, &row.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析审计风险失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleUpdateAuditRiskStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	tag, err := s.db.Exec(r.Context(), `UPDATE audit_risks SET status=$1 WHERE id=$2`, req.Status, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "更新审计风险状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "审计风险不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

func (s *Service) HandleListAuditExports(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id, name, format, filter, status, created_by, created_at FROM audit_exports ORDER BY created_at DESC`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "查询审计导出失败")
		return
	}
	defer rows.Close()
	items := make([]auditExportRow, 0)
	for rows.Next() {
		var row auditExportRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Format, &row.Filter, &row.Status, &row.CreatedBy, &row.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, 500, "解析审计导出失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (s *Service) HandleCreateAuditExport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name   string `json:"name"`
		Format string `json:"format"`
		Filter string `json:"filter"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "导出名称不能为空")
		return
	}
	if req.Format == "" {
		req.Format = "csv"
	}
	id := idutil.New("adx_")
	now := time.Now().UTC()
	row := auditExportRow{
		ID: id, Name: req.Name, Format: req.Format, Filter: req.Filter,
		Status: "pending", CreatedBy: "system", CreatedAt: now,
	}
	_, err := s.db.Exec(r.Context(),
		`INSERT INTO audit_exports (id, name, format, filter, status, created_by, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		row.ID, row.Name, row.Format, row.Filter, row.Status, row.CreatedBy, row.CreatedAt)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "创建审计导出失败")
		return
	}
	httpx.Success(w, row)
}

func (s *Service) HandleAuditRetentionPolicies(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, map[string]any{
		"retentionDays":    90,
		"archiveEnabled":   true,
		"archiveAfterDays": 30,
		"maxStorageGB":     500,
		"currentStorageGB": 120.5,
	})
}

// ── Security module — level: missing CRUD ────────────────────────────

func (s *Service) HandleGetSecurityLevelRule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var row securityLevelRuleRow
	err := s.db.QueryRow(r.Context(),
		`SELECT id, name, level, category, description, status, owner, created_at, updated_at FROM security_level_rules WHERE id=$1`, id).
		Scan(&row.ID, &row.Name, &row.Level, &row.Category, &row.Description, &row.Status, &row.Owner, &row.CreatedAt, &row.UpdatedAt)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "安全分级规则不存在")
		return
	}
	httpx.Success(w, row)
}

func (s *Service) HandleCreateSecurityLevelRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Level       string `json:"level"`
		Category    string `json:"category"`
		Description string `json:"description"`
		Owner       string `json:"owner"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	if req.Name == "" || req.Level == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "名称和级别不能为空")
		return
	}
	id := idutil.New("slr_")
	now := time.Now().UTC()
	status := "draft"
	row := securityLevelRuleRow{
		ID: id, Name: req.Name, Level: req.Level, Category: req.Category,
		Description: req.Description, Status: status, Owner: req.Owner,
		CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.db.Exec(r.Context(),
		`INSERT INTO security_level_rules (id, name, level, category, description, status, owner, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		row.ID, row.Name, row.Level, row.Category, row.Description, row.Status, row.Owner, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "创建安全分级规则失败")
		return
	}
	httpx.Success(w, row)
}

func (s *Service) HandleDeleteSecurityLevelRule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tag, err := s.db.Exec(r.Context(), `DELETE FROM security_level_rules WHERE id=$1`, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "删除安全分级规则失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "安全分级规则不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id})
}

// ── Security module — data mask: missing CRUD ────────────────────────

func (s *Service) HandleCreateDataMaskPolicy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name       string `json:"name"`
		MaskType   string `json:"maskType"`
		DataSource string `json:"dataSource"`
		TableName  string `json:"tableName"`
		FieldName  string `json:"fieldName"`
		Owner      string `json:"owner"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "脱敏策略名称不能为空")
		return
	}
	id := idutil.New("dmp_")
	now := time.Now().UTC()
	status := "draft"
	row := dataMaskPolicyRow{
		ID: id, Name: req.Name, MaskType: req.MaskType, DataSource: req.DataSource,
		TableName: req.TableName, FieldName: req.FieldName, Status: status,
		Owner: req.Owner, CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.db.Exec(r.Context(),
		`INSERT INTO data_mask_policies (id, name, mask_type, data_source, table_name, field_name, status, owner, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		row.ID, row.Name, row.MaskType, row.DataSource, row.TableName, row.FieldName, row.Status, row.Owner, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "创建脱敏策略失败")
		return
	}
	httpx.Success(w, row)
}

func (s *Service) HandleUpdateDataMaskPolicy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Name       string `json:"name,omitempty"`
		MaskType   string `json:"maskType,omitempty"`
		DataSource string `json:"dataSource,omitempty"`
		TableName  string `json:"tableName,omitempty"`
		FieldName  string `json:"fieldName,omitempty"`
		Status     string `json:"status,omitempty"`
		Owner      string `json:"owner,omitempty"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	tag, err := s.db.Exec(r.Context(),
		`UPDATE data_mask_policies SET name=COALESCE(NULLIF($1,''), name), mask_type=COALESCE(NULLIF($2,''), mask_type), data_source=COALESCE(NULLIF($3,''), data_source), table_name=COALESCE(NULLIF($4,''), table_name), field_name=COALESCE(NULLIF($5,''), field_name), status=COALESCE(NULLIF($6,''), status), owner=COALESCE(NULLIF($7,''), owner), updated_at=now() WHERE id=$8`,
		req.Name, req.MaskType, req.DataSource, req.TableName, req.FieldName, req.Status, req.Owner, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, 500, "更新脱敏策略失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "脱敏策略不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id})
}
