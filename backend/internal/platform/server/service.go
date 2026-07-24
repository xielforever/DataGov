package server

import (
	"net/http"

	"datagov/backend/internal/platform/httpx"
)

func (s *Server) handleListServiceApis(w http.ResponseWriter, r *http.Request) {
	// Stub: returns static service APIs list
	apis := []map[string]any{
		{"id": "svc-001", "name": "数据查询服务", "api_url": "/api/v1/data/query", "request_method": "POST", "status": "published", "description": "通用数据查询API", "created_by": "admin", "created_at": "2025-01-01T00:00:00Z"},
		{"id": "svc-002", "name": "数据共享服务", "api_url": "/api/v1/data/share", "request_method": "POST", "status": "draft", "description": "跨域数据共享API", "created_by": "admin", "created_at": "2025-01-15T00:00:00Z"},
	}
	httpx.Success(w, apis)
}

func (s *Server) handleCreateServiceApi(w http.ResponseWriter, r *http.Request) {
	// Stub
	httpx.Success(w, map[string]string{"message": "服务API创建成功", "id": "svc-new"})
}

func (s *Server) handleGetServiceApi(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, map[string]any{"id": "svc-001", "name": "数据查询服务", "api_url": "/api/v1/data/query", "request_method": "POST", "status": "published"})
}

func (s *Server) handleUpdateServiceApi(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, map[string]string{"message": "服务API更新成功"})
}

func (s *Server) handleDeleteServiceApi(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, map[string]string{"message": "服务API删除成功"})
}

func (s *Server) handleListServiceShares(w http.ResponseWriter, r *http.Request) {
	shares := []map[string]any{
		{"id": "shr-001", "api_id": "svc-001", "target_app_id": "app-analytics", "auth_method": "token", "rate_limit_per_min": 100, "status": "active", "created_by": "admin", "created_at": "2025-02-01T00:00:00Z"},
	}
	httpx.Success(w, shares)
}

func (s *Server) handleCreateServiceShare(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, map[string]string{"message": "数据共享创建成功", "id": "shr-new"})
}
