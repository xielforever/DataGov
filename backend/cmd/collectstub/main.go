// Command collectstub 是本地 mock Drift 服务，仅供采集链路冒烟使用：
// 在 Drift 侧 collect-jobs API（契约见 drift 仓库 docs/drift-metadata-collect-contract.md）
// 交付前，验证 DataGov 提交作业 → 轮询进度 → 分页拉结果 → 落库全链路。
// 用法：go run datagov/backend/cmd/collectstub -port 18082 -conn datagov_ds-smoke-collect
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"sync/atomic"
)

func main() {
	port := flag.Int("port", 18082, "监听端口")
	connName := flag.String("conn", "datagov_ds-smoke-collect", "对外暴露的连接名")
	flag.Parse()

	var polls atomic.Int32
	mux := http.NewServeMux()

	// ResolveDriftConnection → FindConnectionByName 依赖的连接列表。
	mux.HandleFunc("GET /api/v1/connections", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"items": []map[string]any{{
			"id": 301, "name": *connName, "project": "datagov",
			"db_type": "postgresql", "host": "127.0.0.1", "port": 5432,
			"username": "stub", "database_name": "stubdb",
		}}})
	})

	mux.HandleFunc("POST /api/v1/collect-jobs", func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		log.Printf("collect-job submitted: %v", req)
		polls.Store(0)
		w.WriteHeader(http.StatusAccepted)
		writeJSON(w, map[string]any{"collect_job": map[string]any{
			"collect_job_id": "cj-smoke-1", "status": "PENDING",
		}})
	})

	// 前两次轮询返回 RUNNING（验证进度回写），之后 SUCCEEDED。
	mux.HandleFunc("GET /api/v1/collect-jobs/cj-smoke-1", func(w http.ResponseWriter, r *http.Request) {
		n := polls.Add(1)
		job := map[string]any{"collect_job_id": "cj-smoke-1", "tables_discovered": 2}
		switch {
		case n == 1:
			job["status"], job["progress"], job["tables_collected"] = "RUNNING", 40, 1
		case n == 2:
			job["status"], job["progress"], job["tables_collected"] = "RUNNING", 80, 2
		default:
			job["status"], job["progress"], job["tables_collected"] = "SUCCEEDED", 100, 2
		}
		writeJSON(w, map[string]any{"collect_job": job})
	})

	// 两页分页：第一页 next_cursor=p2，第二页收尾。
	mux.HandleFunc("GET /api/v1/collect-jobs/cj-smoke-1/results", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("cursor") == "p2" {
			writeJSON(w, map[string]any{
				"items": []map[string]any{{
					"table_name": "public.smoke_users", "comment": "冒烟用户表", "row_count_estimate": 300,
					"columns": []map[string]any{
						{"name": "id", "data_type": "bigint", "nullable": false, "is_primary": true, "comment": "主键", "ordinal": 1},
						{"name": "name", "data_type": "text", "nullable": true, "comment": "姓名", "ordinal": 2},
					},
				}},
				"next_cursor": "",
				"collect_job": map[string]any{"tables_collected": 2, "truncated": false},
			})
			return
		}
		writeJSON(w, map[string]any{
			"items": []map[string]any{{
				"table_name": "public.smoke_orders", "comment": "冒烟订单表", "row_count_estimate": 182000,
				"columns": []map[string]any{
					{"name": "id", "data_type": "bigint", "nullable": false, "is_primary": true, "comment": "主键", "ordinal": 1},
					{"name": "amount", "data_type": "numeric", "nullable": true, "comment": "金额", "ordinal": 2},
					{"name": "created_at", "data_type": "timestamptz", "nullable": false, "comment": "创建时间", "ordinal": 3},
				},
			}},
			"next_cursor": "p2",
			"collect_job": map[string]any{"tables_collected": 2, "truncated": false},
		})
	})

	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	log.Printf("collect stub drift listening on %s (conn=%s)", addr, *connName)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
