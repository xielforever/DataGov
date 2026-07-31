package server

// FE_NO_BE 补齐批次 1：共享筛选选项（8 类下拉数据）。
// 统一查 filter_options 表按 category 过滤，返回 string[]。

import (
	"context"
	"net/http"

	"datagov/backend/internal/platform/httpx"
)

// filterOptionCategories 是 GET /api/v1/filter-options/{category} 的合法类目白名单。
var filterOptionCategories = map[string]bool{
	"data-layers":            true,
	"sensitivities":          true,
	"tag-options":            true,
	"source-types":           true,
	"data-source-categories": true,
	"quality-domains":        true,
	"standard-domains":       true,
	"standard-databases":     true,
}

func queryFilterOptions(ctx context.Context, db expansionDB, category string) ([]string, error) {
	rows, err := db.Query(ctx, `SELECT value FROM filter_options WHERE category = $1 ORDER BY sort_order`, category)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]string, 0)
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		items = append(items, value)
	}
	return items, nil
}

func (server *Server) handleListFilterOptions(w http.ResponseWriter, r *http.Request) {
	category := r.PathValue("category")
	if !filterOptionCategories[category] {
		httpx.Error(w, http.StatusNotFound, 404, "不支持的筛选类目")
		return
	}
	items, err := queryFilterOptions(r.Context(), server.deps.DB, category)
	if err != nil {
		server.deps.Logger.Error("list filter options failed", "error", err, "category", category)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询筛选选项失败")
		return
	}
	httpx.Success(w, items)
}
