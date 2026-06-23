package server

import (
	"errors"
	"net/http"
	"strings"

	"datagov/backend/internal/modules/tagdict"
	"datagov/backend/internal/platform/httpx"
)

// 标签词表（受控词表）handler，统一 system:manage 鉴权。
// 照 metadata.go 的 drift 实例 handler 模式。

// handleListTagDictionary 返回聚合结构（键 + 每键可选值），供前端标签输入器一次加载。
func (server *Server) handleListTagDictionary(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	items, err := server.tagdict.ListTagDictionary(r.Context())
	if err != nil {
		writeTagDictError(w, server, err)
		return
	}
	httpx.Success(w, items)
}

// handleListTagKeys 返回标签键列表。
func (server *Server) handleListTagKeys(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	items, err := server.tagdict.ListTagKeys(r.Context())
	if err != nil {
		writeTagDictError(w, server, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateTagKey(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	var request tagdict.CreateTagKeyRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid tag key request")
		return
	}
	item, err := server.tagdict.CreateTagKey(r.Context(), request)
	if err != nil {
		writeTagDictError(w, server, err)
		return
	}
	httpx.Success(w, item)
}

func (server *Server) handleUpdateTagKey(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	var request tagdict.UpdateTagKeyRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid tag key request")
		return
	}
	item, err := server.tagdict.UpdateTagKey(r.Context(), r.PathValue("id"), request)
	if err != nil {
		writeTagDictError(w, server, err)
		return
	}
	httpx.Success(w, item)
}

func (server *Server) handleDeleteTagKey(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	if err := server.tagdict.DeleteTagKey(r.Context(), r.PathValue("id")); err != nil {
		writeTagDictError(w, server, err)
		return
	}
	httpx.Success(w, map[string]string{"id": r.PathValue("id")})
}

// 标签值（按 key 作用域）

func (server *Server) handleListTagValues(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	items, err := server.tagdict.ListTagValues(r.Context(), r.PathValue("id"))
	if err != nil {
		writeTagDictError(w, server, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateTagValue(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	var request tagdict.CreateTagValueRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid tag value request")
		return
	}
	item, err := server.tagdict.CreateTagValue(r.Context(), r.PathValue("id"), request)
	if err != nil {
		writeTagDictError(w, server, err)
		return
	}
	httpx.Success(w, item)
}

func (server *Server) handleUpdateTagValue(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	var request tagdict.UpdateTagValueRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid tag value request")
		return
	}
	item, err := server.tagdict.UpdateTagValue(r.Context(), r.PathValue("id"), request)
	if err != nil {
		writeTagDictError(w, server, err)
		return
	}
	httpx.Success(w, item)
}

func (server *Server) handleDeleteTagValue(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	if err := server.tagdict.DeleteTagValue(r.Context(), r.PathValue("id")); err != nil {
		writeTagDictError(w, server, err)
		return
	}
	httpx.Success(w, map[string]string{"id": r.PathValue("id")})
}

// writeTagDictError 映射词表服务错误：ErrNotFound→404，校验/冲突类→400，其余→500。
func writeTagDictError(w http.ResponseWriter, server *Server, err error) {
	switch {
	case errors.Is(err, tagdict.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, 404, "标签词表条目不存在")
	default:
		msg := err.Error()
		if strings.Contains(msg, "are required") || strings.Contains(msg, "已存在") {
			httpx.Error(w, http.StatusBadRequest, 400, msg)
			return
		}
		server.deps.Logger.Error("tag dictionary request failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "标签词表服务异常")
	}
}
