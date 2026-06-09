package server

import (
	"errors"
	"net/http"

	"datagov/backend/internal/modules/iam"
	systemmod "datagov/backend/internal/modules/system"
	"datagov/backend/internal/platform/httpx"
)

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
