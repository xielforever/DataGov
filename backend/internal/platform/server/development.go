package server

import (
	"errors"
	"net/http"
	"strings"

	"datagov/backend/internal/modules/development"
	"datagov/backend/internal/platform/drift"
	"datagov/backend/internal/platform/httpx"
)

func (server *Server) handleListScripts(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "development:scripts:read"); !ok {
		return
	}
	items, err := server.development.ListScripts(r.Context())
	if err != nil {
		server.writeDevelopmentError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateScript(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "development:scripts:write"); !ok {
		return
	}

	var request development.ScriptRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid script request")
		return
	}

	item, err := server.development.CreateScript(r.Context(), request)
	if err != nil {
		server.writeDevelopmentError(w, err)
		return
	}
	httpx.Success(w, item)
}

func (server *Server) handleUpdateScript(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "development:scripts:write"); !ok {
		return
	}

	var request development.ScriptRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid script request")
		return
	}

	item, err := server.development.UpdateScript(r.Context(), r.PathValue("id"), request)
	if err != nil {
		server.writeDevelopmentError(w, err)
		return
	}
	httpx.Success(w, item)
}

func (server *Server) handleRunScript(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "development:scripts:run"); !ok {
		return
	}

	result, err := server.development.RunScript(r.Context(), r.PathValue("id"))
	if err != nil {
		server.writeDevelopmentError(w, err)
		return
	}
	httpx.Success(w, result)
}

func (server *Server) handlePublishScript(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "development:scripts:publish"); !ok {
		return
	}

	result, err := server.development.PublishScript(r.Context(), r.PathValue("id"))
	if err != nil {
		server.writeDevelopmentError(w, err)
		return
	}
	httpx.Success(w, result)
}

func (server *Server) handleListScriptVersions(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "development:scripts:read"); !ok {
		return
	}

	items, err := server.development.ListVersions(r.Context(), r.PathValue("id"))
	if err != nil {
		server.writeDevelopmentError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) writeDevelopmentError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, development.ErrScriptNotFound):
		httpx.Error(w, http.StatusNotFound, 404, "脚本不存在")
	default:
		msg := err.Error()
		if strings.Contains(msg, "请先为脚本") || strings.Contains(msg, "当前仅支持") || strings.Contains(msg, "script content") || strings.Contains(msg, "folder cannot") || strings.Contains(msg, "Drift 执行面") {
			httpx.Error(w, http.StatusBadRequest, 400, msg)
			return
		}
		if errors.Is(err, drift.ErrQueryJobRejected) || errors.Is(err, drift.ErrQueryJobFailed) {
			httpx.Error(w, http.StatusBadRequest, 400, "SQL 执行失败："+msg)
			return
		}
		if errors.Is(err, drift.ErrQueryConcurrencyFull) {
			httpx.Error(w, http.StatusTooManyRequests, 429, "Drift 查询并发已满，请稍后重试")
			return
		}
		if errors.Is(err, drift.ErrQueryJobTimeout) {
			httpx.Error(w, http.StatusGatewayTimeout, 504, "SQL 执行超时，请简化查询或稍后重试")
			return
		}
		server.deps.Logger.Error("development request failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "脚本服务异常")
	}
}
