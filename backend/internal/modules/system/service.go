package system

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"datagov/backend/internal/platform/idutil"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound      = errors.New("system object not found")
	ErrInvalidStatus = errors.New("invalid system status")
)

type Service struct {
	db *pgxpool.Pool
}

type Actor struct {
	ID        string
	Name      string
	IPAddress string
}

type OperationLogQuery struct {
	Keyword string
	Risk    string
	Result  string
}

type OperationOverview struct {
	TotalEvents     int `json:"totalEvents"`
	RiskyEvents     int `json:"riskyEvents"`
	FailedEvents    int `json:"failedEvents"`
	ExportedJobs    int `json:"exportedJobs"`
	ActiveOperators int `json:"activeOperators"`
	RetentionDays   int `json:"retentionDays"`
}

type OperationEvent struct {
	ID         string `json:"id"`
	Operator   string `json:"operator"`
	Account    string `json:"account"`
	Module     string `json:"module"`
	Action     string `json:"action"`
	ObjectName string `json:"objectName"`
	ObjectType string `json:"objectType"`
	Result     string `json:"result"`
	Risk       string `json:"risk"`
	Status     string `json:"status"`
	IP         string `json:"ip"`
	OccurredAt string `json:"occurredAt"`
	Detail     string `json:"detail"`
}

type OperationObject struct {
	ID             string `json:"id"`
	ObjectName     string `json:"objectName"`
	ObjectType     string `json:"objectType"`
	Owner          string `json:"owner"`
	EventCount     int    `json:"eventCount"`
	LastAction     string `json:"lastAction"`
	LastOperator   string `json:"lastOperator"`
	LastOccurredAt string `json:"lastOccurredAt"`
	RiskLevel      string `json:"riskLevel"`
}

type OperationDiff struct {
	ID       string `json:"id"`
	EventID  string `json:"eventId"`
	Field    string `json:"field"`
	Before   string `json:"before"`
	After    string `json:"after"`
	Impact   string `json:"impact"`
	Reviewer string `json:"reviewer"`
	Status   string `json:"status"`
}

type OperationExport struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Scope     string `json:"scope"`
	Status    string `json:"status"`
	Format    string `json:"format"`
	CreatedBy string `json:"createdBy"`
	CreatedAt string `json:"createdAt"`
	Rows      int    `json:"rows"`
}

type OperationExportRequest struct {
	Name      string `json:"name"`
	Scope     string `json:"scope"`
	Format    string `json:"format"`
	CreatedBy string `json:"createdBy"`
}

type ConfigOverview struct {
	TotalConfigs    int    `json:"totalConfigs"`
	EnabledSwitches int    `json:"enabledSwitches"`
	Integrations    int    `json:"integrations"`
	Environments    int    `json:"environments"`
	PendingChanges  int    `json:"pendingChanges"`
	LastBackupAt    string `json:"lastBackupAt"`
}

type ConfigParam struct {
	ID          string `json:"id"`
	Key         string `json:"key"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Value       string `json:"value"`
	Unit        string `json:"unit"`
	Status      string `json:"status"`
	Owner       string `json:"owner"`
	UpdatedAt   string `json:"updatedAt"`
	Description string `json:"description"`
}

type ConfigIntegration struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Type          string `json:"type"`
	Endpoint      string `json:"endpoint"`
	Status        string `json:"status"`
	Health        int    `json:"health"`
	Owner         string `json:"owner"`
	LastCheckedAt string `json:"lastCheckedAt"`
	Description   string `json:"description"`
}

type RuntimeSwitch struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Key    string `json:"key"`
	Status string `json:"status"`
	Scope  string `json:"scope"`
	Risk   string `json:"risk"`
	Owner  string `json:"owner"`
	Effect string `json:"effect"`
}

type EnvironmentPolicy struct {
	ID               string `json:"id"`
	Environment      string `json:"environment"`
	DeployWindow     string `json:"deployWindow"`
	ApprovalRequired bool   `json:"approvalRequired"`
	DataMasking      string `json:"dataMasking"`
	BackupPolicy     string `json:"backupPolicy"`
	Status           string `json:"status"`
}

type ConfigChange struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Target      string `json:"target"`
	Type        string `json:"type"`
	Status      string `json:"status"`
	Applicant   string `json:"applicant"`
	SubmittedAt string `json:"submittedAt"`
	Impact      string `json:"impact"`
}

type ConfigQuery struct {
	Keyword string
	Status  string
}

type NotificationOverview struct {
	TotalTemplates   int `json:"totalTemplates"`
	EnabledTemplates int `json:"enabledTemplates"`
	Subscriptions    int `json:"subscriptions"`
	Channels         int `json:"channels"`
	SentToday        int `json:"sentToday"`
	FailedToday      int `json:"failedToday"`
}

type NotificationTemplate struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Code      string   `json:"code"`
	Scene     string   `json:"scene"`
	Channel   string   `json:"channel"`
	Status    string   `json:"status"`
	Priority  string   `json:"priority"`
	Owner     string   `json:"owner"`
	Variables []string `json:"variables"`
	UpdatedAt string   `json:"updatedAt"`
	Content   string   `json:"content"`
}

type NotificationSubscription struct {
	ID         string   `json:"id"`
	TemplateID string   `json:"templateId"`
	Subscriber string   `json:"subscriber"`
	Scope      string   `json:"scope"`
	Channels   []string `json:"channels"`
	QuietTime  string   `json:"quietTime"`
	Status     string   `json:"status"`
	HitCount   int      `json:"hitCount"`
}

type NotificationChannel struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Type         string  `json:"type"`
	Status       string  `json:"status"`
	DeliveryRate float64 `json:"deliveryRate"`
	Latency      string  `json:"latency"`
	Owner        string  `json:"owner"`
}

type NotificationMessage struct {
	ID         string `json:"id"`
	TemplateID string `json:"templateId"`
	Title      string `json:"title"`
	Receiver   string `json:"receiver"`
	Channel    string `json:"channel"`
	Status     string `json:"status"`
	Priority   string `json:"priority"`
	SentAt     string `json:"sentAt"`
	Summary    string `json:"summary"`
}

type CreateNotificationTemplateRequest struct {
	Name      string   `json:"name"`
	Code      string   `json:"code"`
	Scene     string   `json:"scene"`
	Channel   string   `json:"channel"`
	Status    string   `json:"status"`
	Priority  string   `json:"priority"`
	Owner     string   `json:"owner"`
	Variables []string `json:"variables"`
	Content   string   `json:"content"`
}

type UpdateNotificationTemplateRequest struct {
	Name      string   `json:"name"`
	Code      string   `json:"code"`
	Scene     string   `json:"scene"`
	Channel   string   `json:"channel"`
	Priority  string   `json:"priority"`
	Owner     string   `json:"owner"`
	Variables []string `json:"variables"`
	Content   string   `json:"content"`
}

type NotificationQuery struct {
	Keyword    string
	Status     string
	TemplateID string
}

func NewService(db *pgxpool.Pool) *Service {
	return &Service{db: db}
}

func (service *Service) OperationOverview(ctx context.Context) (OperationOverview, error) {
	events, err := service.ListOperationEvents(ctx, OperationLogQuery{})
	if err != nil {
		return OperationOverview{}, err
	}
	exports, err := service.OperationExports(ctx)
	if err != nil {
		return OperationOverview{}, err
	}
	operatorSet := map[string]bool{}
	overview := OperationOverview{TotalEvents: len(events), ExportedJobs: len(exports), RetentionDays: 180}
	for _, event := range events {
		if event.Risk == "high" || event.Risk == "medium" {
			overview.RiskyEvents++
		}
		if event.Result == "failed" || event.Result == "blocked" {
			overview.FailedEvents++
		}
		if strings.TrimSpace(event.Account) != "" {
			operatorSet[event.Account] = true
		}
	}
	overview.ActiveOperators = len(operatorSet)
	return overview, nil
}

func (service *Service) ListOperationEvents(ctx context.Context, query OperationLogQuery) ([]OperationEvent, error) {
	keyword := strings.ToLower(strings.TrimSpace(query.Keyword))
	risk := normalizeAllFilter(query.Risk)
	result := normalizeAllFilter(query.Result)
	rows, err := service.db.Query(ctx, `
		WITH events AS (
			SELECT
				id,
				actor_id,
				actor_name,
				action,
				resource_type,
				resource_id,
				details,
				ip_address,
				created_at,
				CASE
					WHEN action = 'permission.denied' THEN 'blocked'
					WHEN COALESCE(details->>'status', '') IN ('failed', 'error') THEN 'failed'
					ELSE 'success'
				END AS result,
				COALESCE(NULLIF(details->>'risk', ''), CASE
					WHEN action = 'permission.denied' THEN 'high'
					WHEN COALESCE(details->>'status', '') IN ('failed', 'error') THEN 'medium'
					ELSE 'normal'
				END) AS risk
			FROM audit_events
			UNION ALL
			SELECT
				id,
				COALESCE(user_id, ''),
				username,
				'auth.login.' || status,
				'auth',
				COALESCE(user_id, username),
				jsonb_build_object(
					'module', '认证登录',
					'objectName', username,
					'detail', message,
					'status', status
				),
				ip_address,
				created_at,
				CASE WHEN status = 'success' THEN 'success' ELSE 'failed' END,
				CASE WHEN status = 'success' THEN 'normal' ELSE 'medium' END
			FROM login_events
		)
		SELECT
			e.id,
			COALESCE(NULLIF(e.actor_name, ''), e.actor_id, '系统'),
			COALESCE(NULLIF(e.actor_name, ''), e.actor_id, 'system'),
			COALESCE(NULLIF(e.details->>'module', ''), ''),
			e.action,
			COALESCE(NULLIF(e.details->>'objectName', ''), NULLIF(e.resource_id, ''), e.resource_type),
			e.resource_type,
			e.result,
			COALESCE(NULLIF(m.risk, ''), e.risk),
			COALESCE(NULLIF(m.status, ''), CASE
				WHEN e.result = 'success' AND COALESCE(NULLIF(m.risk, ''), e.risk) = 'normal' THEN 'closed'
				WHEN COALESCE(NULLIF(m.risk, ''), e.risk) = 'high' THEN 'open'
				ELSE 'reviewing'
			END),
			e.ip_address,
			to_char(e.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS'),
			COALESCE(NULLIF(e.details->>'detail', ''), e.details::text)
		FROM events e
		LEFT JOIN system_operation_log_marks m ON m.event_id = e.id
		WHERE ($1 = '' OR lower(COALESCE(e.actor_name, '') || ' ' || e.action || ' ' || e.resource_type || ' ' || e.resource_id || ' ' || e.details::text) LIKE '%' || $1 || '%')
			AND ($2 = '' OR COALESCE(NULLIF(m.risk, ''), e.risk) = $2)
			AND ($3 = '' OR e.result = $3)
		ORDER BY e.created_at DESC
		LIMIT 500
	`, keyword, risk, result)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]OperationEvent, 0)
	for rows.Next() {
		var item OperationEvent
		if err := rows.Scan(&item.ID, &item.Operator, &item.Account, &item.Module, &item.Action, &item.ObjectName,
			&item.ObjectType, &item.Result, &item.Risk, &item.Status, &item.IP, &item.OccurredAt, &item.Detail); err != nil {
			return nil, err
		}
		item.Module = firstNonEmpty(item.Module, moduleLabel(item.ObjectType, item.Action))
		item.Action = actionLabel(item.Action)
		item.ObjectType = objectTypeLabel(item.ObjectType)
		item.Result = normalizeEventResult(item.Result)
		item.Risk = normalizeRisk(item.Risk)
		item.Status = normalizeOperationStatus(item.Status)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) OperationObjects(ctx context.Context) ([]OperationObject, error) {
	events, err := service.ListOperationEvents(ctx, OperationLogQuery{})
	if err != nil {
		return nil, err
	}
	objects := map[string]*OperationObject{}
	for _, event := range events {
		key := event.ObjectType + ":" + event.ObjectName
		item, ok := objects[key]
		if !ok {
			item = &OperationObject{
				ID:             "opobj-" + slugID(key),
				ObjectName:     event.ObjectName,
				ObjectType:     event.ObjectType,
				Owner:          event.Operator,
				LastAction:     event.Action,
				LastOperator:   event.Operator,
				LastOccurredAt: event.OccurredAt,
				RiskLevel:      event.Risk,
			}
			objects[key] = item
		}
		item.EventCount++
		if riskRank(event.Risk) > riskRank(item.RiskLevel) {
			item.RiskLevel = event.Risk
		}
	}
	items := make([]OperationObject, 0, len(objects))
	for _, item := range objects {
		items = append(items, *item)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].EventCount == items[j].EventCount {
			return items[i].LastOccurredAt > items[j].LastOccurredAt
		}
		return items[i].EventCount > items[j].EventCount
	})
	return items, nil
}

func (service *Service) OperationDiffs(ctx context.Context, eventID string) ([]OperationDiff, error) {
	rows, err := service.db.Query(ctx, `
		SELECT id, event_id, field_name, before_value, after_value, impact, reviewer, status
		FROM system_operation_log_diffs
		WHERE ($1 = '' OR event_id = $1)
		ORDER BY created_at DESC
	`, strings.TrimSpace(eventID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]OperationDiff, 0)
	for rows.Next() {
		var item OperationDiff
		if err := rows.Scan(&item.ID, &item.EventID, &item.Field, &item.Before, &item.After, &item.Impact, &item.Reviewer, &item.Status); err != nil {
			return nil, err
		}
		if item.Status != "approved" {
			item.Status = "pending"
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) OperationExports(ctx context.Context) ([]OperationExport, error) {
	rows, err := service.db.Query(ctx, `
		SELECT id, name, scope, status, format, created_by, to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI'), rows
		FROM system_operation_log_exports
		ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]OperationExport, 0)
	for rows.Next() {
		var item OperationExport
		if err := rows.Scan(&item.ID, &item.Name, &item.Scope, &item.Status, &item.Format, &item.CreatedBy, &item.CreatedAt, &item.Rows); err != nil {
			return nil, err
		}
		item.Status = normalizeExportStatus(item.Status)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) CreateOperationExport(ctx context.Context, request OperationExportRequest, actor Actor) (OperationExport, error) {
	events, err := service.ListOperationEvents(ctx, OperationLogQuery{})
	if err != nil {
		return OperationExport{}, err
	}
	params, err := json.Marshal(map[string]string{
		"scope":  request.Scope,
		"format": request.Format,
	})
	if err != nil {
		return OperationExport{}, err
	}
	id := idutil.New("opexport")
	createdBy := firstNonEmpty(actor.Name, request.CreatedBy, "系统管理员")
	_, err = service.db.Exec(ctx, `
		INSERT INTO system_operation_log_exports (id, name, scope, status, format, created_by, request_params, rows)
		VALUES ($1, $2, $3, 'running', $4, $5, $6::jsonb, $7)
	`, id, firstNonEmpty(request.Name, "操作日志导出"), firstNonEmpty(request.Scope, "当前筛选条件"),
		firstNonEmpty(strings.ToUpper(request.Format), "CSV"), createdBy, string(params), len(events))
	if err != nil {
		return OperationExport{}, err
	}
	_ = service.RecordAudit(ctx, actor, "system.operation_log.export.created", "operation_log_export", id, map[string]any{
		"module":     "操作日志",
		"objectName": firstNonEmpty(request.Name, "操作日志导出"),
		"detail":     "创建操作日志导出任务，仅记录请求参数，不生成真实文件。",
		"risk":       "normal",
		"status":     "success",
	})
	return service.findOperationExport(ctx, id)
}

func (service *Service) UpdateOperationEventStatus(ctx context.Context, id string, status string, actor Actor) (OperationEvent, error) {
	status = normalizeOperationStatus(status)
	if status == "" {
		return OperationEvent{}, ErrInvalidStatus
	}
	current, err := service.findOperationEvent(ctx, id)
	if err != nil {
		return OperationEvent{}, err
	}
	_, err = service.db.Exec(ctx, `
		INSERT INTO system_operation_log_marks (event_id, status, risk, reviewer, note, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (event_id) DO UPDATE SET
			status = EXCLUDED.status,
			risk = COALESCE(NULLIF(system_operation_log_marks.risk, ''), EXCLUDED.risk),
			reviewer = EXCLUDED.reviewer,
			note = EXCLUDED.note,
			updated_by = EXCLUDED.updated_by,
			updated_at = now()
	`, id, status, current.Risk, firstNonEmpty(actor.Name, actor.ID), "操作日志事件状态更新", actor.ID)
	if err != nil {
		return OperationEvent{}, err
	}
	_ = service.RecordAudit(ctx, actor, "system.operation_log.status.updated", "operation_log_event", id, map[string]any{
		"module":     "操作日志",
		"objectName": current.ObjectName,
		"detail":     "操作日志事件状态更新为 " + status,
		"risk":       current.Risk,
		"status":     "success",
	})
	return service.findOperationEvent(ctx, id)
}

func (service *Service) ConfigOverview(ctx context.Context) (ConfigOverview, error) {
	var overview ConfigOverview
	err := service.db.QueryRow(ctx, `
		SELECT
			(SELECT count(*)::int FROM system_config_params),
			(SELECT count(*)::int FROM system_runtime_switches WHERE status = 'enabled'),
			(SELECT count(*)::int FROM system_config_integrations),
			(SELECT count(*)::int FROM system_environment_policies),
			(SELECT count(*)::int FROM system_config_changes WHERE status IN ('pending', 'reviewing')),
			COALESCE((SELECT to_char(max(updated_at) AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI') FROM system_environment_policies), '')
	`).Scan(&overview.TotalConfigs, &overview.EnabledSwitches, &overview.Integrations, &overview.Environments, &overview.PendingChanges, &overview.LastBackupAt)
	if err != nil {
		return ConfigOverview{}, err
	}
	overview.LastBackupAt = firstNonEmpty(overview.LastBackupAt, time.Now().UTC().Format("2006-01-02 15:04"))
	return overview, nil
}

func (service *Service) ConfigParams(ctx context.Context, query ConfigQuery) ([]ConfigParam, error) {
	keyword := strings.ToLower(strings.TrimSpace(query.Keyword))
	status := normalizeAllFilter(query.Status)
	rows, err := service.db.Query(ctx, `
		SELECT id, key, name, category, value_masked, unit, status, owner,
		       to_char(updated_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI'), description
		FROM system_config_params
		WHERE ($1 = '' OR status = $1)
			AND ($2 = '' OR lower(key || ' ' || name || ' ' || category || ' ' || owner || ' ' || description) LIKE '%' || $2 || '%')
		ORDER BY category, key
	`, status, keyword)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]ConfigParam, 0)
	for rows.Next() {
		var item ConfigParam
		if err := rows.Scan(&item.ID, &item.Key, &item.Name, &item.Category, &item.Value, &item.Unit, &item.Status, &item.Owner, &item.UpdatedAt, &item.Description); err != nil {
			return nil, err
		}
		item.Status = normalizeConfigParamStatus(item.Status)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) UpdateConfigParamStatus(ctx context.Context, id string, status string, actor Actor) (ConfigParam, error) {
	status = normalizeConfigParamStatus(status)
	if status == "" {
		return ConfigParam{}, ErrInvalidStatus
	}
	tag, err := service.db.Exec(ctx, `UPDATE system_config_params SET status = $2, updated_at = now() WHERE id = $1`, id, status)
	if err != nil {
		return ConfigParam{}, err
	}
	if tag.RowsAffected() == 0 {
		return ConfigParam{}, ErrNotFound
	}
	item, err := service.findConfigParam(ctx, id)
	if err != nil {
		return ConfigParam{}, err
	}
	_ = service.createConfigChange(ctx, "配置参数状态变更", item.Key, "config-param", "reviewing", firstNonEmpty(actor.Name, actor.ID), "参数状态变更为 "+status)
	_ = service.RecordAudit(ctx, actor, "system.config.param.status.updated", "system_config_param", id, map[string]any{
		"module":     "系统配置",
		"objectName": item.Name,
		"detail":     "配置参数状态更新为 " + status,
		"risk":       "medium",
		"status":     "success",
	})
	return item, nil
}

func (service *Service) ConfigIntegrations(ctx context.Context) ([]ConfigIntegration, error) {
	rows, err := service.db.Query(ctx, `
		SELECT id, name, type, endpoint_masked, status, health, owner,
		       to_char(last_checked_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI'), description
		FROM system_config_integrations
		ORDER BY status DESC, name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]ConfigIntegration, 0)
	for rows.Next() {
		var item ConfigIntegration
		if err := rows.Scan(&item.ID, &item.Name, &item.Type, &item.Endpoint, &item.Status, &item.Health, &item.Owner, &item.LastCheckedAt, &item.Description); err != nil {
			return nil, err
		}
		item.Status = normalizeIntegrationStatus(item.Status)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) RuntimeSwitches(ctx context.Context) ([]RuntimeSwitch, error) {
	rows, err := service.db.Query(ctx, `
		SELECT id, name, key, status, scope, risk, owner, effect
		FROM system_runtime_switches
		ORDER BY risk DESC, key
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]RuntimeSwitch, 0)
	for rows.Next() {
		var item RuntimeSwitch
		if err := rows.Scan(&item.ID, &item.Name, &item.Key, &item.Status, &item.Scope, &item.Risk, &item.Owner, &item.Effect); err != nil {
			return nil, err
		}
		item.Status = normalizeSwitchStatus(item.Status)
		item.Risk = normalizeConfigRisk(item.Risk)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) UpdateRuntimeSwitchStatus(ctx context.Context, id string, status string, actor Actor) (RuntimeSwitch, error) {
	status = normalizeSwitchStatus(status)
	if status == "" {
		return RuntimeSwitch{}, ErrInvalidStatus
	}
	tag, err := service.db.Exec(ctx, `UPDATE system_runtime_switches SET status = $2, updated_at = now() WHERE id = $1`, id, status)
	if err != nil {
		return RuntimeSwitch{}, err
	}
	if tag.RowsAffected() == 0 {
		return RuntimeSwitch{}, ErrNotFound
	}
	item, err := service.findRuntimeSwitch(ctx, id)
	if err != nil {
		return RuntimeSwitch{}, err
	}
	_ = service.createConfigChange(ctx, "运行开关状态变更", item.Key, "runtime-switch", "reviewing", firstNonEmpty(actor.Name, actor.ID), "运行开关状态变更为 "+status+"；仅记录意图，不承诺即时热生效。")
	_ = service.RecordAudit(ctx, actor, "system.runtime_switch.status.updated", "system_runtime_switch", id, map[string]any{
		"module":     "系统配置",
		"objectName": item.Name,
		"detail":     "运行开关状态更新为 " + status,
		"risk":       item.Risk,
		"status":     "success",
	})
	return item, nil
}

func (service *Service) EnvironmentPolicies(ctx context.Context) ([]EnvironmentPolicy, error) {
	rows, err := service.db.Query(ctx, `
		SELECT id, environment, deploy_window, approval_required, data_masking, backup_policy, status
		FROM system_environment_policies
		ORDER BY CASE status WHEN 'locked' THEN 0 ELSE 1 END, environment
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]EnvironmentPolicy, 0)
	for rows.Next() {
		var item EnvironmentPolicy
		if err := rows.Scan(&item.ID, &item.Environment, &item.DeployWindow, &item.ApprovalRequired, &item.DataMasking, &item.BackupPolicy, &item.Status); err != nil {
			return nil, err
		}
		item.Status = normalizeEnvironmentStatus(item.Status)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) ConfigChanges(ctx context.Context) ([]ConfigChange, error) {
	rows, err := service.db.Query(ctx, `
		SELECT id, title, target, type, status, applicant, to_char(submitted_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS'), impact
		FROM system_config_changes
		ORDER BY submitted_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]ConfigChange, 0)
	for rows.Next() {
		var item ConfigChange
		if err := rows.Scan(&item.ID, &item.Title, &item.Target, &item.Type, &item.Status, &item.Applicant, &item.SubmittedAt, &item.Impact); err != nil {
			return nil, err
		}
		item.Status = normalizeChangeStatus(item.Status)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) UpdateConfigChangeStatus(ctx context.Context, id string, status string, actor Actor) (ConfigChange, error) {
	status = normalizeChangeStatus(status)
	if status == "" {
		return ConfigChange{}, ErrInvalidStatus
	}
	tag, err := service.db.Exec(ctx, `UPDATE system_config_changes SET status = $2, updated_at = now() WHERE id = $1`, id, status)
	if err != nil {
		return ConfigChange{}, err
	}
	if tag.RowsAffected() == 0 {
		return ConfigChange{}, ErrNotFound
	}
	item, err := service.findConfigChange(ctx, id)
	if err != nil {
		return ConfigChange{}, err
	}
	_ = service.RecordAudit(ctx, actor, "system.config.change.status.updated", "system_config_change", id, map[string]any{
		"module":     "系统配置",
		"objectName": item.Title,
		"detail":     "配置变更记录状态更新为 " + status,
		"risk":       "medium",
		"status":     "success",
	})
	return item, nil
}

func (service *Service) NotificationOverview(ctx context.Context) (NotificationOverview, error) {
	var overview NotificationOverview
	err := service.db.QueryRow(ctx, `
		SELECT
			(SELECT count(*)::int FROM notification_templates),
			(SELECT count(*)::int FROM notification_templates WHERE status = 'enabled'),
			(SELECT count(*)::int FROM notification_subscriptions),
			(SELECT count(*)::int FROM notification_channels),
			(SELECT count(*)::int FROM notification_messages WHERE status = 'sent' AND sent_at >= date_trunc('day', now())),
			(SELECT count(*)::int FROM notification_messages WHERE status = 'failed' AND sent_at >= date_trunc('day', now()))
	`).Scan(&overview.TotalTemplates, &overview.EnabledTemplates, &overview.Subscriptions, &overview.Channels, &overview.SentToday, &overview.FailedToday)
	return overview, err
}

func (service *Service) NotificationTemplates(ctx context.Context, query NotificationQuery) ([]NotificationTemplate, error) {
	keyword := strings.ToLower(strings.TrimSpace(query.Keyword))
	status := normalizeAllFilter(query.Status)
	rows, err := service.db.Query(ctx, `
		SELECT id, name, code, scene, channel, status, priority, owner, variables,
		       to_char(updated_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI'), content
		FROM notification_templates
		WHERE ($1 = '' OR status = $1)
			AND ($2 = '' OR lower(name || ' ' || code || ' ' || scene || ' ' || owner || ' ' || channel) LIKE '%' || $2 || '%')
		ORDER BY CASE priority WHEN 'high' THEN 0 WHEN 'medium' THEN 1 ELSE 2 END, code
	`, status, keyword)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]NotificationTemplate, 0)
	for rows.Next() {
		var item NotificationTemplate
		var rawVariables []byte
		if err := rows.Scan(&item.ID, &item.Name, &item.Code, &item.Scene, &item.Channel, &item.Status,
			&item.Priority, &item.Owner, &rawVariables, &item.UpdatedAt, &item.Content); err != nil {
			return nil, err
		}
		item.Status = normalizeTemplateStatus(item.Status)
		item.Priority = normalizePriority(item.Priority)
		item.Variables = parseStringSlice(rawVariables)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) UpdateNotificationTemplateStatus(ctx context.Context, id string, status string, actor Actor) (NotificationTemplate, error) {
	status = normalizeTemplateStatus(status)
	if status == "" {
		return NotificationTemplate{}, ErrInvalidStatus
	}
	tag, err := service.db.Exec(ctx, `UPDATE notification_templates SET status = $2, updated_at = now() WHERE id = $1`, id, status)
	if err != nil {
		return NotificationTemplate{}, err
	}
	if tag.RowsAffected() == 0 {
		return NotificationTemplate{}, ErrNotFound
	}
	item, err := service.findNotificationTemplate(ctx, id)
	if err != nil {
		return NotificationTemplate{}, err
	}
	_ = service.RecordAudit(ctx, actor, "system.notification.template.status.updated", "notification_template", id, map[string]any{
		"module":     "消息通知",
		"objectName": item.Name,
		"detail":     "通知模板状态更新为 " + status + "；不触发外部发送。",
		"risk":       "normal",
		"status":     "success",
	})
	return item, nil
}

func (service *Service) CreateNotificationTemplate(ctx context.Context, request CreateNotificationTemplateRequest, actor Actor) (NotificationTemplate, error) {
	id := idutil.New("nt")
	rawVariables, _ := json.Marshal(request.Variables)
	status := normalizeTemplateStatus(request.Status)
	if status == "" {
		status = "enabled"
	}
	priority := normalizePriority(request.Priority)
	owner := firstNonEmpty(actor.Name, request.Owner, "系统管理员")
	_, err := service.db.Exec(ctx, `
		INSERT INTO notification_templates (id, name, code, scene, channel, status, priority, owner, variables, content)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10)
	`, id, request.Name, request.Code, request.Scene, request.Channel, status, priority, owner, string(rawVariables), request.Content)
	if err != nil {
		return NotificationTemplate{}, err
	}
	_ = service.RecordAudit(ctx, actor, "system.notification.template.created", "notification_template", id, map[string]any{
		"module":     "消息通知",
		"objectName": request.Name,
		"detail":     "创建通知模板",
		"risk":       "normal",
		"status":     "success",
	})
	return service.findNotificationTemplate(ctx, id)
}

func (service *Service) UpdateNotificationTemplate(ctx context.Context, id string, request UpdateNotificationTemplateRequest, actor Actor) (NotificationTemplate, error) {
	current, err := service.findNotificationTemplate(ctx, id)
	if err != nil {
		return NotificationTemplate{}, err
	}
	rawVariables, _ := json.Marshal(request.Variables)
	priority := normalizePriority(request.Priority)
	owner := firstNonEmpty(actor.Name, request.Owner, current.Owner)
	tag, err := service.db.Exec(ctx, `
		UPDATE notification_templates
		SET name = $2, code = $3, scene = $4, channel = $5, priority = $6, owner = $7, variables = $8::jsonb, content = $9, updated_at = now()
		WHERE id = $1
	`, id, request.Name, request.Code, request.Scene, request.Channel, priority, owner, string(rawVariables), request.Content)
	if err != nil {
		return NotificationTemplate{}, err
	}
	if tag.RowsAffected() == 0 {
		return NotificationTemplate{}, ErrNotFound
	}
	_ = service.RecordAudit(ctx, actor, "system.notification.template.updated", "notification_template", id, map[string]any{
		"module":     "消息通知",
		"objectName": request.Name,
		"detail":     "更新通知模板",
		"risk":       "normal",
		"status":     "success",
	})
	return service.findNotificationTemplate(ctx, id)
}

func (service *Service) DeleteNotificationTemplate(ctx context.Context, id string, actor Actor) error {
	item, err := service.findNotificationTemplate(ctx, id)
	if err != nil {
		return err
	}
	tag, err := service.db.Exec(ctx, `DELETE FROM notification_templates WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	_ = service.RecordAudit(ctx, actor, "system.notification.template.deleted", "notification_template", id, map[string]any{
		"module":     "消息通知",
		"objectName": item.Name,
		"detail":     "删除通知模板",
		"risk":       "normal",
		"status":     "success",
	})
	return nil
}

func (service *Service) NotificationSubscriptions(ctx context.Context, templateID string) ([]NotificationSubscription, error) {
	rows, err := service.db.Query(ctx, `
		SELECT id, template_id, subscriber, scope, channels, quiet_time, status, hit_count
		FROM notification_subscriptions
		WHERE ($1 = '' OR template_id = $1)
		ORDER BY status, subscriber
	`, strings.TrimSpace(templateID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]NotificationSubscription, 0)
	for rows.Next() {
		var item NotificationSubscription
		var rawChannels []byte
		if err := rows.Scan(&item.ID, &item.TemplateID, &item.Subscriber, &item.Scope, &rawChannels, &item.QuietTime, &item.Status, &item.HitCount); err != nil {
			return nil, err
		}
		item.Channels = parseStringSlice(rawChannels)
		item.Status = normalizeSubscriptionStatus(item.Status)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) NotificationChannels(ctx context.Context) ([]NotificationChannel, error) {
	rows, err := service.db.Query(ctx, `
		SELECT id, name, type, status, delivery_rate::float8, latency, owner
		FROM notification_channels
		ORDER BY CASE status WHEN 'healthy' THEN 0 ELSE 1 END, name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]NotificationChannel, 0)
	for rows.Next() {
		var item NotificationChannel
		if err := rows.Scan(&item.ID, &item.Name, &item.Type, &item.Status, &item.DeliveryRate, &item.Latency, &item.Owner); err != nil {
			return nil, err
		}
		item.Status = normalizeChannelStatus(item.Status)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) NotificationMessages(ctx context.Context, templateID string) ([]NotificationMessage, error) {
	rows, err := service.db.Query(ctx, `
		SELECT id, template_id, title, receiver, channel, status, priority,
		       to_char(sent_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI'), summary
		FROM notification_messages
		WHERE ($1 = '' OR template_id = $1)
		ORDER BY sent_at DESC
	`, strings.TrimSpace(templateID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]NotificationMessage, 0)
	for rows.Next() {
		var item NotificationMessage
		if err := rows.Scan(&item.ID, &item.TemplateID, &item.Title, &item.Receiver, &item.Channel, &item.Status, &item.Priority, &item.SentAt, &item.Summary); err != nil {
			return nil, err
		}
		item.Status = normalizeMessageStatus(item.Status)
		item.Priority = normalizePriority(item.Priority)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) UpdateNotificationMessageStatus(ctx context.Context, id string, status string, actor Actor) (NotificationMessage, error) {
	status = normalizeMessageStatus(status)
	if status == "" {
		return NotificationMessage{}, ErrInvalidStatus
	}
	tag, err := service.db.Exec(ctx, `UPDATE notification_messages SET status = $2, updated_at = now() WHERE id = $1`, id, status)
	if err != nil {
		return NotificationMessage{}, err
	}
	if tag.RowsAffected() == 0 {
		return NotificationMessage{}, ErrNotFound
	}
	item, err := service.findNotificationMessage(ctx, id)
	if err != nil {
		return NotificationMessage{}, err
	}
	_ = service.RecordAudit(ctx, actor, "system.notification.message.status.updated", "notification_message", id, map[string]any{
		"module":     "消息通知",
		"objectName": item.Title,
		"detail":     "通知消息状态更新为 " + status + "；不调用外部发送器。",
		"risk":       "normal",
		"status":     "success",
	})
	return item, nil
}

func (service *Service) RecordAudit(ctx context.Context, actor Actor, action string, resourceType string, resourceID string, details map[string]any) error {
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	_, err = service.db.Exec(ctx, `
		INSERT INTO audit_events (id, actor_id, actor_name, action, resource_type, resource_id, details, ip_address)
		VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8)
	`, idutil.New("audit"), actor.ID, firstNonEmpty(actor.Name, actor.ID, "system"), action, resourceType, resourceID, string(raw), actor.IPAddress)
	return err
}

func (service *Service) findOperationEvent(ctx context.Context, id string) (OperationEvent, error) {
	events, err := service.ListOperationEvents(ctx, OperationLogQuery{})
	if err != nil {
		return OperationEvent{}, err
	}
	for _, event := range events {
		if event.ID == id {
			return event, nil
		}
	}
	return OperationEvent{}, ErrNotFound
}

func (service *Service) findOperationExport(ctx context.Context, id string) (OperationExport, error) {
	rows, err := service.OperationExports(ctx)
	if err != nil {
		return OperationExport{}, err
	}
	for _, item := range rows {
		if item.ID == id {
			return item, nil
		}
	}
	return OperationExport{}, ErrNotFound
}

func (service *Service) findConfigParam(ctx context.Context, id string) (ConfigParam, error) {
	items, err := service.ConfigParams(ctx, ConfigQuery{})
	if err != nil {
		return ConfigParam{}, err
	}
	for _, item := range items {
		if item.ID == id {
			return item, nil
		}
	}
	return ConfigParam{}, ErrNotFound
}

func (service *Service) findRuntimeSwitch(ctx context.Context, id string) (RuntimeSwitch, error) {
	items, err := service.RuntimeSwitches(ctx)
	if err != nil {
		return RuntimeSwitch{}, err
	}
	for _, item := range items {
		if item.ID == id {
			return item, nil
		}
	}
	return RuntimeSwitch{}, ErrNotFound
}

func (service *Service) findConfigChange(ctx context.Context, id string) (ConfigChange, error) {
	items, err := service.ConfigChanges(ctx)
	if err != nil {
		return ConfigChange{}, err
	}
	for _, item := range items {
		if item.ID == id {
			return item, nil
		}
	}
	return ConfigChange{}, ErrNotFound
}

func (service *Service) findNotificationTemplate(ctx context.Context, id string) (NotificationTemplate, error) {
	items, err := service.NotificationTemplates(ctx, NotificationQuery{})
	if err != nil {
		return NotificationTemplate{}, err
	}
	for _, item := range items {
		if item.ID == id {
			return item, nil
		}
	}
	return NotificationTemplate{}, ErrNotFound
}

func (service *Service) findNotificationMessage(ctx context.Context, id string) (NotificationMessage, error) {
	items, err := service.NotificationMessages(ctx, "")
	if err != nil {
		return NotificationMessage{}, err
	}
	for _, item := range items {
		if item.ID == id {
			return item, nil
		}
	}
	return NotificationMessage{}, ErrNotFound
}

func (service *Service) createConfigChange(ctx context.Context, title string, target string, changeType string, status string, applicant string, impact string) error {
	_, err := service.db.Exec(ctx, `
		INSERT INTO system_config_changes (id, title, target, type, status, applicant, impact)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, idutil.New("cfgchg"), title, target, changeType, status, applicant, impact)
	return err
}

func normalizeAllFilter(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" || value == "all" {
		return ""
	}
	return value
}

func normalizeEventResult(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "failed":
		return "failed"
	case "blocked":
		return "blocked"
	default:
		return "success"
	}
}

func normalizeRisk(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "high":
		return "high"
	case "medium":
		return "medium"
	default:
		return "normal"
	}
}

func normalizeOperationStatus(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "open":
		return "open"
	case "reviewing":
		return "reviewing"
	case "closed":
		return "closed"
	default:
		return ""
	}
}

func normalizeExportStatus(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "finished":
		return "finished"
	case "failed":
		return "failed"
	default:
		return "running"
	}
}

func normalizeConfigParamStatus(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "active":
		return "active"
	case "inactive":
		return "inactive"
	default:
		return ""
	}
}

func normalizeIntegrationStatus(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), "degraded") {
		return "degraded"
	}
	return "connected"
}

func normalizeSwitchStatus(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "enabled":
		return "enabled"
	case "disabled":
		return "disabled"
	default:
		return ""
	}
}

func normalizeConfigRisk(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "high":
		return "high"
	case "low":
		return "low"
	default:
		return "medium"
	}
}

func normalizeEnvironmentStatus(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), "locked") {
		return "locked"
	}
	return "active"
}

func normalizeChangeStatus(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "pending":
		return "pending"
	case "reviewing":
		return "reviewing"
	case "approved":
		return "approved"
	case "rejected":
		return "rejected"
	default:
		return ""
	}
}

func normalizeTemplateStatus(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "enabled":
		return "enabled"
	case "disabled":
		return "disabled"
	default:
		return ""
	}
}

func normalizePriority(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "high":
		return "high"
	case "low":
		return "low"
	default:
		return "medium"
	}
}

func normalizeSubscriptionStatus(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), "paused") {
		return "paused"
	}
	return "active"
}

func normalizeChannelStatus(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), "degraded") {
		return "degraded"
	}
	return "healthy"
}

func normalizeMessageStatus(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "sent":
		return "sent"
	case "failed":
		return "failed"
	case "archived":
		return "archived"
	default:
		return ""
	}
}

func riskRank(value string) int {
	switch value {
	case "high":
		return 3
	case "medium":
		return 2
	default:
		return 1
	}
}

func moduleLabel(resourceType string, action string) string {
	resourceType = strings.ToLower(strings.TrimSpace(resourceType))
	action = strings.ToLower(strings.TrimSpace(action))
	switch {
	case strings.Contains(resourceType, "auth") || strings.Contains(action, "auth.login"):
		return "认证登录"
	case strings.Contains(resourceType, "ai") || strings.Contains(action, "ai."):
		return "AI 助手"
	case strings.Contains(resourceType, "asset") || strings.Contains(action, "asset"):
		return "数据资产"
	case strings.Contains(resourceType, "metadata") || strings.Contains(action, "metadata"):
		return "元数据管理"
	case strings.Contains(resourceType, "approval") || strings.Contains(action, "approval"):
		return "审批中心"
	case strings.Contains(resourceType, "operation_log"):
		return "操作日志"
	case strings.Contains(resourceType, "notification"):
		return "消息通知"
	case strings.Contains(resourceType, "config") || strings.Contains(resourceType, "runtime"):
		return "系统配置"
	case strings.Contains(resourceType, "role") || strings.Contains(resourceType, "user") || strings.Contains(resourceType, "org"):
		return "系统管理"
	default:
		return "平台操作"
	}
}

func objectTypeLabel(value string) string {
	labels := map[string]string{
		"auth":                  "认证会话",
		"api":                   "API",
		"data_source":           "数据源",
		"system_config":         "系统配置",
		"system_config_param":   "配置参数",
		"system_config_change":  "配置变更",
		"system_runtime_switch": "运行开关",
		"notification_template": "通知模板",
		"notification_message":  "通知消息",
		"operation_log_event":   "操作日志事件",
		"operation_log_export":  "审计导出",
	}
	if label, ok := labels[strings.ToLower(strings.TrimSpace(value))]; ok {
		return label
	}
	return firstNonEmpty(value, "平台对象")
}

func actionLabel(value string) string {
	labels := map[string]string{
		"permission.denied":                           "权限拒绝",
		"auth.login.success":                          "登录成功",
		"auth.login.failed":                           "登录失败",
		"metadata.data_source.test":                   "测试数据源连接",
		"system.config.initialized":                   "系统配置初始化",
		"system.operation_log.export.created":         "创建审计导出",
		"system.operation_log.status.updated":         "更新日志状态",
		"system.config.param.status.updated":          "更新配置参数状态",
		"system.runtime_switch.status.updated":        "更新运行开关状态",
		"system.config.change.status.updated":         "更新配置变更状态",
		"system.notification.template.created":         "创建通知模板",
		"system.notification.template.updated":         "更新通知模板",
		"system.notification.template.deleted":         "删除通知模板",
		"system.notification.template.status.updated": "更新通知模板状态",
		"system.notification.message.status.updated":  "更新通知消息状态",
	}
	if label, ok := labels[strings.ToLower(strings.TrimSpace(value))]; ok {
		return label
	}
	return firstNonEmpty(value, "平台操作")
}

func parseStringSlice(raw []byte) []string {
	values := []string{}
	if len(raw) == 0 {
		return values
	}
	_ = json.Unmarshal(raw, &values)
	return values
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func slugID(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	replacer := strings.NewReplacer(" ", "-", "_", "-", ".", "-", ":", "-", "/", "-", "\\", "-")
	value = replacer.Replace(value)
	value = strings.Trim(value, "-")
	if value == "" {
		return "unknown"
	}
	return value
}

var _ = pgx.ErrNoRows
