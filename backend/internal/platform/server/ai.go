package server

import (
	"errors"
	"net/http"
	"strconv"

	"datagov/backend/internal/modules/ai"
	"datagov/backend/internal/platform/httpx"
)

func (server *Server) handleListAiCapabilities(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "ai:assistant:use"); !ok {
		return
	}

	items, err := server.ai.ListCapabilities(r.Context())
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleAskAiAssistant(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "ai:assistant:use")
	if !ok {
		return
	}

	var request ai.AssistantRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid ai assistant request")
		return
	}

	response, err := server.ai.Ask(r.Context(), profile.ID, request)
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, response)
}

func (server *Server) handleListAiConversations(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "ai:assistant:use")
	if !ok {
		return
	}

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := server.ai.ListConversations(r.Context(), profile.ID, ai.ConversationListQuery{
		Search:          r.URL.Query().Get("search"),
		IncludeArchived: r.URL.Query().Get("includeArchived") == "true",
		Limit:           limit,
	})
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateAiConversation(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "ai:assistant:use")
	if !ok {
		return
	}

	var request ai.ConversationCreateRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid ai conversation request")
		return
	}
	conversation, err := server.ai.CreateConversation(r.Context(), profile.ID, request)
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, conversation)
}

func (server *Server) handleGetAiConversation(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "ai:assistant:use")
	if !ok {
		return
	}

	detail, err := server.ai.GetConversationDetail(r.Context(), profile.ID, r.PathValue("id"))
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, detail)
}

func (server *Server) handleUpdateAiConversation(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "ai:assistant:use")
	if !ok {
		return
	}

	var request ai.ConversationUpdateRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid ai conversation update request")
		return
	}
	conversation, err := server.ai.UpdateConversation(r.Context(), profile.ID, r.PathValue("id"), request)
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, conversation)
}

func (server *Server) handleSendAiConversationMessage(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "ai:assistant:use")
	if !ok {
		return
	}

	var request ai.AssistantRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid ai message request")
		return
	}
	response, err := server.ai.SendMessage(r.Context(), profile.ID, r.PathValue("id"), request)
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, response)
}

func (server *Server) handleRegenerateAiMessage(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "ai:assistant:use")
	if !ok {
		return
	}

	response, err := server.ai.RegenerateMessage(r.Context(), profile.ID, r.PathValue("id"))
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, response)
}

func (server *Server) handleFeedbackAiMessage(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "ai:assistant:use")
	if !ok {
		return
	}

	var request ai.FeedbackRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid ai feedback request")
		return
	}
	if err := server.ai.RecordFeedback(r.Context(), profile.ID, r.PathValue("id"), request); err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, map[string]bool{"success": true})
}

func (server *Server) handleRecordAiBehaviorEvent(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "ai:assistant:use")
	if !ok {
		return
	}

	var request ai.BehaviorEventRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid ai behavior event request")
		return
	}
	if err := server.ai.RecordBehaviorEvent(r.Context(), profile.ID, request); err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, map[string]bool{"success": true})
}

func (server *Server) handleGetAiPreferences(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "ai:assistant:use")
	if !ok {
		return
	}

	preference, err := server.ai.GetPreferences(r.Context(), profile.ID)
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, preference)
}

func (server *Server) handleUpdateAiPreferences(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "ai:assistant:use")
	if !ok {
		return
	}

	var request ai.Preference
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid ai preference request")
		return
	}
	preference, err := server.ai.UpdatePreferences(r.Context(), profile.ID, request)
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, preference)
}

func (server *Server) handlePreviewAiContext(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "ai:assistant:use")
	if !ok {
		return
	}

	var request ai.ContextPreviewRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid ai context preview request")
		return
	}
	preview, err := server.ai.PreviewContext(r.Context(), profile.ID, request)
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, preview)
}

func (server *Server) handleAiTokenUsage(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "ai:assistant:use")
	if !ok {
		return
	}

	overview, err := server.ai.TokenUsageOverview(r.Context(), profile.ID)
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, overview)
}

func (server *Server) handleListAiTools(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "ai:tools:read")
	if !ok {
		return
	}

	tools, err := server.ai.ListTools(r.Context(), profile.ID)
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, tools)
}

func (server *Server) handleAiObservability(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "ai:observability:read"); !ok {
		return
	}

	overview, err := server.ai.ObservabilityOverview(r.Context())
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, overview)
}

func (server *Server) handleListAiPromptTemplates(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "ai:assistant:use"); !ok {
		return
	}

	items, err := server.ai.ListPromptTemplates(r.Context())
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateAiPromptTemplate(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "ai:assistant:use"); !ok {
		return
	}

	var request ai.CreatePromptTemplateRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid ai prompt template request")
		return
	}

	template, err := server.ai.CreatePromptTemplate(r.Context(), request)
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, template)
}

func (server *Server) handleUpdateAiPromptTemplate(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "ai:assistant:use"); !ok {
		return
	}

	var request ai.UpdatePromptTemplateRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid ai prompt template request")
		return
	}

	template, err := server.ai.UpdatePromptTemplate(r.Context(), r.PathValue("id"), request)
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, template)
}

func (server *Server) handleDeleteAiPromptTemplate(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "ai:assistant:use"); !ok {
		return
	}

	if err := server.ai.DeletePromptTemplate(r.Context(), r.PathValue("id")); err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, map[string]bool{"success": true})
}

func (server *Server) handleListAiQuotaPolicies(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "ai:quota:manage"); !ok {
		return
	}

	items, err := server.ai.ListQuotaPolicies(r.Context())
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateAiQuotaPolicy(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "ai:quota:manage"); !ok {
		return
	}

	var req ai.CreateQuotaPolicyRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "无效的配额策略请求")
		return
	}

	policy, err := server.ai.CreateQuotaPolicy(r.Context(), req)
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, policy)
}

func (server *Server) handleUpdateAiQuotaPolicy(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "ai:quota:manage"); !ok {
		return
	}

	var req ai.UpdateQuotaPolicyRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "无效的配额策略请求")
		return
	}

	policy, err := server.ai.UpdateQuotaPolicy(r.Context(), r.PathValue("id"), req)
	if err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, policy)
}

func (server *Server) handleDeleteAiQuotaPolicy(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "ai:quota:manage"); !ok {
		return
	}

	if err := server.ai.DeleteQuotaPolicy(r.Context(), r.PathValue("id")); err != nil {
		server.writeAiError(w, err)
		return
	}
	httpx.Success(w, map[string]bool{"success": true})
}

func (server *Server) writeAiError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ai.ErrPromptTemplateNotFound):
		httpx.Error(w, http.StatusNotFound, 404, "AI 提示模板不存在")
	case errors.Is(err, ai.ErrQuotaPolicyNotFound):
		httpx.Error(w, http.StatusNotFound, 404, "AI 配额策略不存在")
	case errors.Is(err, ai.ErrQuotaPolicyConflict):
		httpx.Error(w, http.StatusConflict, 409, "已存在相同范围与主体的配额策略")
	case errors.Is(err, ai.ErrQuestionRequired):
		httpx.Error(w, http.StatusBadRequest, 400, "AI 问题不能为空")
	case errors.Is(err, ai.ErrCapabilityNotFound):
		httpx.Error(w, http.StatusBadRequest, 400, "AI 能力不存在")
	case errors.Is(err, ai.ErrConversationNotFound):
		httpx.Error(w, http.StatusNotFound, 404, "AI 会话不存在")
	case errors.Is(err, ai.ErrProviderNotConfigured):
		httpx.Error(w, http.StatusServiceUnavailable, 503, "AI 模型服务未配置")
	case errors.Is(err, ai.ErrProviderUnavailable):
		server.deps.Logger.Warn("ai provider unavailable", "error", err)
		httpx.Error(w, http.StatusBadGateway, 502, "AI 模型服务暂不可用")
	case errors.Is(err, ai.ErrRateLimited):
		httpx.Error(w, http.StatusTooManyRequests, 429, "AI 请求过于频繁，请稍后再试")
	case errors.Is(err, ai.ErrQuotaExceeded):
		httpx.Error(w, http.StatusTooManyRequests, 429, "今日 AI Token 配额已用尽，请明天再试或联系管理员")
	default:
		server.deps.Logger.Error("ai request failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "AI 服务异常")
	}
}
