package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"datagov/backend/internal/modules/iam"
	systemmod "datagov/backend/internal/modules/system"
	"datagov/backend/internal/platform/drift"
	"datagov/backend/internal/platform/httpx"
)

// DriftIntegrationStatus 是 DataGov 控制面对 Drift 数据面集成状态的聚合视图。
// 联邦多实例：Instances 为每个 Drift 实例的探活结果；OverallStatus 为聚合判定。
// 探活失败不返回错误，而是 Reachable:false + Message，使前端仍可渲染降级态。
type DriftIntegrationStatus struct {
	Configured      bool           `json:"configured"`      // driftClient 是否已配置
	Reachable       bool           `json:"reachable"`       // 至少一个实例可达
	OverallStatus   string         `json:"overallStatus"`   // all_up / some_down / all_down / no_instances / not_configured
	Instances       []InstanceInfo `json:"instances"`       // 每个 Drift 实例的探活结果
	RegisteredCount int            `json:"registeredCount"` // 所有实例 governed 连接数之和（联邦：独立存储，逐实例求和）
	CheckedAt       string         `json:"checkedAt"`       // 最近一次检查时间（UTC RFC3339）
	Message         string         `json:"message"`         // 不可达/未配置时的说明
}

// InstanceInfo 是单个 Drift 实例的状态（drift-status 实例级视图）。
type InstanceInfo struct {
	InstanceID string            `json:"instanceId"`
	Endpoint   string            `json:"endpoint"`
	Tags       map[string]string `json:"tags"`
	Reachable  bool              `json:"reachable"`
	Status     string            `json:"status"` // ok/UP/...；不可达时为 "unreachable"
	Version    string            `json:"version"`
	Error      string            `json:"error"` // 不可达时的错误说明
}

// handleDriftStatus 聚合 Drift 数据面集成状态（联邦：逐实例探活 + 各实例连接数求和）。
// 从 drift_instances 表读实例 → 并发 HealthAll → 聚合为 OverallStatus。
// 不向调用方返回 500：探活失败也以正常载荷返回，便于前端展示降级态。
func (server *Server) handleDriftStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}

	status := DriftIntegrationStatus{
		CheckedAt: time.Now().UTC().Format(time.RFC3339),
		// 默认空数组而非 nil：no_instances / not_configured / 探活失败等分支提前 return 时，
		// Instances 序列化为 [] 而非 null，避免前端 .forEach/.filter/.length 空指针白屏。
		Instances: []InstanceInfo{},
	}

	if server.deps.DriftClient == nil {
		// 理论不再进入：main.go 始终构造 driftClient（DataGov 始终连 Drift）。保留 nil 防御。
		status.OverallStatus = "not_configured"
		status.Message = "未配置 Drift 数据面（drift client 未初始化），请检查 DataGov 启动日志"
		httpx.Success(w, status)
		return
	}
	status.Configured = true

	ctx := r.Context()

	// 联邦：从 drift_instances 表读实例列表（独立存储拓扑，不假设共享 PG）。
	instances, err := server.deps.DB.Query(ctx, `
		SELECT id, endpoint, token, COALESCE(tags, '{}'::jsonb)
		FROM drift_instances WHERE deleted_at IS NULL ORDER BY created_at
	`)
	if err != nil {
		status.OverallStatus = "no_instances"
		status.Message = "读取 Drift 实例注册表失败：" + err.Error()
		server.deps.Logger.Warn("drift instance list failed", "error", err)
		httpx.Success(w, status)
		return
	}
	driftInstances := make([]drift.Instance, 0)
	for instances.Next() {
		var inst drift.Instance
		var tagsBytes []byte
		if err := instances.Scan(&inst.ID, &inst.Endpoint, &inst.Token, &tagsBytes); err != nil {
			instances.Close()
			status.OverallStatus = "no_instances"
			status.Message = "解析 Drift 实例失败：" + err.Error()
			httpx.Success(w, status)
			return
		}
		if len(tagsBytes) > 0 {
			_ = json.Unmarshal(tagsBytes, &inst.Tags)
		}
		driftInstances = append(driftInstances, inst)
	}
	instances.Close()

	if len(driftInstances) == 0 {
		status.OverallStatus = "no_instances"
		status.Message = "Drift 实例注册表为空。请通过配置或管理界面添加 Drift 实例。"
		httpx.Success(w, status)
		return
	}

	// 并发探活所有实例。
	healths := server.deps.DriftClient.HealthAll(ctx, driftInstances)

	infos := make([]InstanceInfo, 0, len(healths))
	reachableCount := 0
	for _, h := range healths {
		infos = append(infos, InstanceInfo{
			InstanceID: h.InstanceID, Endpoint: h.Endpoint, Tags: h.Tags,
			Reachable: h.Reachable, Status: h.Status, Version: h.Version, Error: h.Error,
		})
		if h.Reachable {
			reachableCount++
		}
	}
	status.Instances = infos

	switch {
	case reachableCount == 0:
		status.OverallStatus = "all_down"
		status.Message = "所有 Drift 实例均不可达。请检查 Drift 服务状态与实例 endpoint 配置。"
	case reachableCount < len(healths):
		status.OverallStatus = "some_down"
		status.Reachable = true
		status.Message = fmt.Sprintf("%d/%d 个 Drift 实例不可达，控制面操作将路由到健康实例。", len(healths)-reachableCount, len(healths))
	default:
		status.OverallStatus = "all_up"
		status.Reachable = true
	}

	// 联邦：各实例独立存储，逐实例查 governed 连接数求和。
	totalConns := 0
	for i, inst := range driftInstances {
		if !healths[i].Reachable {
			continue
		}
		if conns, listErr := server.deps.DriftClient.ListConnections(ctx, inst); listErr == nil {
			for _, c := range conns {
				if c.Project == "governed" {
					totalConns++
				}
			}
		} else {
			server.deps.Logger.Warn("drift connection list failed", "instanceId", inst.ID, "error", listErr)
		}
	}
	status.RegisteredCount = totalConns

	httpx.Success(w, status)
}

func (server *Server) handleOperationLogOverview(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	item, err := server.system.OperationOverview(r.Context())
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, item)
}

func (server *Server) handleOperationLogEvents(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	items, err := server.system.ListOperationEvents(r.Context(), systemmod.OperationLogQuery{
		Keyword: r.URL.Query().Get("keyword"),
		Risk:    r.URL.Query().Get("risk"),
		Result:  r.URL.Query().Get("result"),
	})
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleUpdateOperationLogEventStatus(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "system:manage")
	if !ok {
		return
	}
	var request statusUpdateRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid operation log status request")
		return
	}
	item, err := server.system.UpdateOperationEventStatus(r.Context(), r.PathValue("id"), request.Status, systemActor(profile, r))
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, item)
}

func (server *Server) handleOperationLogObjects(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	items, err := server.system.OperationObjects(r.Context())
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleOperationLogDiffs(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	items, err := server.system.OperationDiffs(r.Context(), r.URL.Query().Get("eventId"))
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleOperationLogExports(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	items, err := server.system.OperationExports(r.Context())
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateOperationLogExport(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "system:manage")
	if !ok {
		return
	}
	var request systemmod.OperationExportRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid operation log export request")
		return
	}
	item, err := server.system.CreateOperationExport(r.Context(), request, systemActor(profile, r))
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, item)
}

func (server *Server) handleSystemConfigOverview(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	item, err := server.system.ConfigOverview(r.Context())
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, item)
}

func (server *Server) handleSystemConfigParams(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	items, err := server.system.ConfigParams(r.Context(), systemmod.ConfigQuery{
		Keyword: r.URL.Query().Get("keyword"),
		Status:  r.URL.Query().Get("status"),
	})
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleUpdateSystemConfigParamStatus(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "system:manage")
	if !ok {
		return
	}
	var request statusUpdateRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid config status request")
		return
	}
	item, err := server.system.UpdateConfigParamStatus(r.Context(), r.PathValue("id"), request.Status, systemActor(profile, r))
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, item)
}

func (server *Server) handleSystemConfigIntegrations(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	items, err := server.system.ConfigIntegrations(r.Context())
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleSystemRuntimeSwitches(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	items, err := server.system.RuntimeSwitches(r.Context())
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleUpdateSystemRuntimeSwitchStatus(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "system:manage")
	if !ok {
		return
	}
	var request statusUpdateRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid runtime switch status request")
		return
	}
	item, err := server.system.UpdateRuntimeSwitchStatus(r.Context(), r.PathValue("id"), request.Status, systemActor(profile, r))
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, item)
}

func (server *Server) handleSystemEnvironmentPolicies(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	items, err := server.system.EnvironmentPolicies(r.Context())
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleSystemConfigChanges(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	items, err := server.system.ConfigChanges(r.Context())
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleUpdateSystemConfigChangeStatus(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "system:manage")
	if !ok {
		return
	}
	var request statusUpdateRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid config change status request")
		return
	}
	item, err := server.system.UpdateConfigChangeStatus(r.Context(), r.PathValue("id"), request.Status, systemActor(profile, r))
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, item)
}

func (server *Server) handleNotificationOverview(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	item, err := server.system.NotificationOverview(r.Context())
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, item)
}

func (server *Server) handleNotificationTemplates(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	items, err := server.system.NotificationTemplates(r.Context(), systemmod.NotificationQuery{
		Keyword: r.URL.Query().Get("keyword"),
		Status:  r.URL.Query().Get("status"),
	})
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleUpdateNotificationTemplateStatus(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "system:manage")
	if !ok {
		return
	}
	var request statusUpdateRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid notification template status request")
		return
	}
	item, err := server.system.UpdateNotificationTemplateStatus(r.Context(), r.PathValue("id"), request.Status, systemActor(profile, r))
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, item)
}

func (server *Server) handleCreateNotificationTemplate(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "system:manage")
	if !ok {
		return
	}
	var request systemmod.CreateNotificationTemplateRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid notification template request")
		return
	}
	item, err := server.system.CreateNotificationTemplate(r.Context(), request, systemActor(profile, r))
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, item)
}

func (server *Server) handleGetNotificationTemplate(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	items, err := server.system.NotificationTemplates(r.Context(), systemmod.NotificationQuery{})
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	id := r.PathValue("id")
	for _, item := range items {
		if item.ID == id {
			httpx.Success(w, item)
			return
		}
	}
	httpx.Error(w, http.StatusNotFound, 404, "系统管理对象不存在")
}

func (server *Server) handleUpdateNotificationTemplate(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "system:manage")
	if !ok {
		return
	}
	var request systemmod.UpdateNotificationTemplateRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid notification template request")
		return
	}
	item, err := server.system.UpdateNotificationTemplate(r.Context(), r.PathValue("id"), request, systemActor(profile, r))
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, item)
}

func (server *Server) handleDeleteNotificationTemplate(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "system:manage")
	if !ok {
		return
	}
	err := server.system.DeleteNotificationTemplate(r.Context(), r.PathValue("id"), systemActor(profile, r))
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, nil)
}

func (server *Server) handleNotificationSubscriptions(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	items, err := server.system.NotificationSubscriptions(r.Context(), r.URL.Query().Get("templateId"))
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleNotificationChannels(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	items, err := server.system.NotificationChannels(r.Context())
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleNotificationMessages(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	items, err := server.system.NotificationMessages(r.Context(), r.URL.Query().Get("templateId"))
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleUpdateNotificationMessageStatus(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "system:manage")
	if !ok {
		return
	}
	var request statusUpdateRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid notification message status request")
		return
	}
	item, err := server.system.UpdateNotificationMessageStatus(r.Context(), r.PathValue("id"), request.Status, systemActor(profile, r))
	if err != nil {
		server.writeSystemModuleError(w, err)
		return
	}
	httpx.Success(w, item)
}

func systemActor(profile iam.UserProfile, r *http.Request) systemmod.Actor {
	return systemmod.Actor{
		ID:        profile.ID,
		Name:      firstProfileName(profile),
		IPAddress: httpx.ClientIP(r),
	}
}

func firstProfileName(profile iam.UserProfile) string {
	if profile.RealName != "" {
		return profile.RealName
	}
	return profile.Username
}

func (server *Server) writeSystemModuleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, systemmod.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, 404, "系统管理对象不存在")
	case errors.Is(err, systemmod.ErrInvalidStatus):
		httpx.Error(w, http.StatusBadRequest, 400, "状态参数不合法")
	default:
		server.deps.Logger.Error("system phase2 request failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "系统管理服务异常")
	}
}
