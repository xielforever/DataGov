package drift

// collect.go 客户端契约测试：用 httptest.Server 模拟 Drift collect-jobs API
//（契约见 drift 仓库 docs/drift-metadata-collect-contract.md），覆盖提交/轮询/分页/
// 429 限流/400 拒绝/FAILED 透传等路径。broker 为 nil 时鉴权走 Instance.Token。

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newCollectTestClient() *Client {
	return NewClient(slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func collectTestInstance(endpoint string) Instance {
	return Instance{ID: "drift-test", Endpoint: endpoint, Token: "test-token"}
}

func TestCreateCollectJobSuccess(t *testing.T) {
	var gotReq CreateCollectJobRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/collect-jobs" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("unexpected Authorization header: %q", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&gotReq); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		w.WriteHeader(http.StatusAccepted)
		w.Write([]byte(`{"collect_job":{"collect_job_id":"cj-1","status":"PENDING"}}`))
	}))
	defer srv.Close()

	client := newCollectTestClient()
	job, err := client.CreateCollectJob(context.Background(), collectTestInstance(srv.URL), CreateCollectJobRequest{
		ConnectionID:    3,
		Scope:           "tables_and_columns",
		IncludePatterns: []string{"ods_*"},
		ExcludePatterns: []string{"*_tmp"},
		MaxTables:       500,
		WithRowEstimate: true,
		ExternalRef:     "datagov:collect:rec-1",
	})
	if err != nil {
		t.Fatalf("CreateCollectJob: %v", err)
	}
	if job.ID != "cj-1" || job.Status != "PENDING" {
		t.Errorf("unexpected job: %+v", job)
	}
	if gotReq.ConnectionID != 3 || gotReq.Scope != "tables_and_columns" || !gotReq.WithRowEstimate {
		t.Errorf("request payload not forwarded: %+v", gotReq)
	}
	if len(gotReq.IncludePatterns) != 1 || gotReq.IncludePatterns[0] != "ods_*" {
		t.Errorf("include patterns not forwarded: %+v", gotReq.IncludePatterns)
	}
}

func TestCreateCollectJobConcurrencyFull(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		w.Write([]byte(`{"error":"collect concurrency exhausted"}`))
	}))
	defer srv.Close()

	client := newCollectTestClient()
	_, err := client.CreateCollectJob(context.Background(), collectTestInstance(srv.URL), CreateCollectJobRequest{ConnectionID: 1})
	if !errors.Is(err, ErrCollectConcurrencyFull) {
		t.Fatalf("expected ErrCollectConcurrencyFull, got %v", err)
	}
}

func TestCreateCollectJobRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":"connection not found"}`))
	}))
	defer srv.Close()

	client := newCollectTestClient()
	_, err := client.CreateCollectJob(context.Background(), collectTestInstance(srv.URL), CreateCollectJobRequest{ConnectionID: 99})
	if !errors.Is(err, ErrCollectJobRejected) {
		t.Fatalf("expected ErrCollectJobRejected, got %v", err)
	}
	if !strings.Contains(err.Error(), "connection not found") {
		t.Errorf("expected error body passthrough, got %v", err)
	}
}

func TestCreateCollectJobMissingID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		w.Write([]byte(`{"collect_job":{"status":"PENDING"}}`))
	}))
	defer srv.Close()

	client := newCollectTestClient()
	_, err := client.CreateCollectJob(context.Background(), collectTestInstance(srv.URL), CreateCollectJobRequest{ConnectionID: 1})
	if err == nil || !strings.Contains(err.Error(), "collect_job_id") {
		t.Fatalf("expected missing collect_job_id error, got %v", err)
	}
}

func TestWaitCollectJobSucceedsAfterPolling(t *testing.T) {
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/collect-jobs/cj-2" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if polls.Add(1) == 1 {
			w.Write([]byte(`{"collect_job":{"collect_job_id":"cj-2","status":"RUNNING","progress":42,"tables_discovered":128,"tables_collected":54}}`))
			return
		}
		w.Write([]byte(`{"collect_job":{"collect_job_id":"cj-2","status":"SUCCEEDED","progress":100,"tables_collected":128}}`))
	}))
	defer srv.Close()

	client := newCollectTestClient()
	var progresses []int
	job, err := client.WaitCollectJob(context.Background(), collectTestInstance(srv.URL), "cj-2", 30*time.Second,
		func(polled CollectJob) { progresses = append(progresses, polled.Progress) })
	if err != nil {
		t.Fatalf("WaitCollectJob: %v", err)
	}
	if job.Status != "SUCCEEDED" || job.TablesCollected != 128 {
		t.Errorf("unexpected terminal job: %+v", job)
	}
	if len(progresses) != 2 || progresses[0] != 42 || progresses[1] != 100 {
		t.Errorf("onPoll progresses = %v, want [42 100]", progresses)
	}
}

func TestWaitCollectJobFailedPassthrough(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"collect_job":{"collect_job_id":"cj-3","status":"FAILED","error":"connect refused: 10.40.64.20:5432"}}`))
	}))
	defer srv.Close()

	client := newCollectTestClient()
	_, err := client.WaitCollectJob(context.Background(), collectTestInstance(srv.URL), "cj-3", time.Second, nil)
	if !errors.Is(err, ErrCollectJobFailed) {
		t.Fatalf("expected ErrCollectJobFailed, got %v", err)
	}
	if !strings.Contains(err.Error(), "connect refused") {
		t.Errorf("expected Drift error passthrough, got %v", err)
	}
}

func TestWaitCollectJobTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"collect_job":{"collect_job_id":"cj-4","status":"RUNNING","progress":10}}`))
	}))
	defer srv.Close()

	client := newCollectTestClient()
	// 超时设为 0：首轮轮询后立即越过 deadline，不实际等待轮询间隔。
	_, err := client.WaitCollectJob(context.Background(), collectTestInstance(srv.URL), "cj-4", 0, nil)
	if !errors.Is(err, ErrCollectJobTimeout) {
		t.Fatalf("expected ErrCollectJobTimeout, got %v", err)
	}
}

func TestFetchAllCollectResultsPagination(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/collect-jobs/cj-5/results" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		switch r.URL.Query().Get("cursor") {
		case "":
			w.Write([]byte(`{"items":[{"table_name":"ods_orders","comment":"订单原始表","row_count_estimate":182000,
				"columns":[{"name":"id","data_type":"bigint","nullable":false,"is_primary":true,"comment":"主键","ordinal":1}]}],
				"next_cursor":"p2","collect_job":{"tables_collected":2,"truncated":false}}`))
		case "p2":
			w.Write([]byte(`{"items":[{"table_name":"dim_users","row_count_estimate":300}],
				"next_cursor":null,"collect_job":{"tables_collected":2,"truncated":true}}`))
		default:
			t.Errorf("unexpected cursor: %q", r.URL.Query().Get("cursor"))
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	client := newCollectTestClient()
	tables, truncated, err := client.FetchAllCollectResults(context.Background(), collectTestInstance(srv.URL), "cj-5")
	if err != nil {
		t.Fatalf("FetchAllCollectResults: %v", err)
	}
	if len(tables) != 2 {
		t.Fatalf("expected 2 tables across pages, got %d", len(tables))
	}
	if tables[0].TableName != "ods_orders" || tables[1].TableName != "dim_users" {
		t.Errorf("unexpected tables: %+v", tables)
	}
	if len(tables[0].Columns) != 1 || !tables[0].Columns[0].IsPrimary || tables[0].Columns[0].DataType != "bigint" {
		t.Errorf("column detail lost: %+v", tables[0].Columns)
	}
	if !truncated {
		t.Errorf("expected truncated flag aggregated across pages")
	}
}

func TestRunCollectJobEndToEnd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/collect-jobs":
			w.WriteHeader(http.StatusAccepted)
			w.Write([]byte(`{"collect_job":{"collect_job_id":"cj-6","status":"PENDING"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/collect-jobs/cj-6":
			w.Write([]byte(`{"collect_job":{"collect_job_id":"cj-6","status":"SUCCEEDED","progress":100,"tables_collected":1}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/collect-jobs/cj-6/results":
			w.Write([]byte(`{"items":[{"table_name":"public.ods_orders","comment":"订单","row_count_estimate":10,
				"columns":[{"name":"id","data_type":"bigint","ordinal":1}]}],
				"next_cursor":"","collect_job":{"tables_collected":1,"truncated":false}}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := newCollectTestClient()
	job, tables, err := client.RunCollectJob(context.Background(), collectTestInstance(srv.URL),
		CreateCollectJobRequest{ConnectionID: 3, Scope: "tables_and_columns"}, 30*time.Second, nil)
	if err != nil {
		t.Fatalf("RunCollectJob: %v", err)
	}
	if job.Status != "SUCCEEDED" {
		t.Errorf("unexpected job status: %s", job.Status)
	}
	if len(tables) != 1 || tables[0].TableName != "public.ods_orders" {
		t.Errorf("unexpected tables: %+v", tables)
	}
}
