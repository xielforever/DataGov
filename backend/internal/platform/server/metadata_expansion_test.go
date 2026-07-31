package server

// FE_NO_BE 批次 1 单元测试：filter-options 按类目过滤、采集任务创建/状态流转。
// pgxmock 直接注入包级查询函数（expansionDB 接口），无需真实数据库。

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pashagolub/pgxmock/v4"
)

func newExpansionMock(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	t.Cleanup(mock.Close)
	return mock
}

// ── filter-options ──────────────────────────────────────────────────

func TestQueryFilterOptionsByCategory(t *testing.T) {
	mock := newExpansionMock(t)
	mock.ExpectQuery(`SELECT value FROM filter_options WHERE category = \$1 ORDER BY sort_order`).
		WithArgs("data-layers").
		WillReturnRows(pgxmock.NewRows([]string{"value"}).
			AddRow("ODS").AddRow("DWD").AddRow("DWS").AddRow("ADS").AddRow("DIM"))

	items, err := queryFilterOptions(context.Background(), mock, "data-layers")
	if err != nil {
		t.Fatalf("queryFilterOptions: %v", err)
	}
	if len(items) != 5 || items[0] != "ODS" || items[4] != "DIM" {
		t.Fatalf("unexpected items: %v", items)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestFilterOptionsCategoryWhitelist(t *testing.T) {
	for _, category := range []string{
		"data-layers", "sensitivities", "tag-options", "source-types",
		"data-source-categories", "quality-domains", "standard-domains", "standard-databases",
	} {
		if !filterOptionCategories[category] {
			t.Fatalf("category %q should be allowed", category)
		}
	}
	if filterOptionCategories["not-a-category"] {
		t.Fatal("unknown category should be rejected")
	}
}

func TestHandleListFilterOptionsRejectsUnknownCategory(t *testing.T) {
	server := &Server{deps: Dependencies{Logger: slog.Default()}}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/filter-options/nope", nil)
	request.SetPathValue("category", "nope")
	recorder := httptest.NewRecorder()

	server.handleListFilterOptions(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", recorder.Code)
	}
}

// ── 采集任务：创建 ──────────────────────────────────────────────────

func TestCreateCollectTaskDefaults(t *testing.T) {
	mock := newExpansionMock(t)
	mock.ExpectExec(`INSERT INTO metadata_collect_tasks`).
		WithArgs(pgxmock.AnyArg(), "测试采集任务", "mysql-test", "MySQL", "全库", "", "full",
			"", "waiting", "—", "手动触发", "—", 0, 0, "张晓明", pgxmock.AnyArg(), []string{},
			nil, "manual", "", nil).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))

	row, err := createCollectTask(context.Background(), mock, createCollectTaskRequest{
		Name: "测试采集任务", DataSource: "mysql-test", Owner: "张晓明",
	})
	if err != nil {
		t.Fatalf("createCollectTask: %v", err)
	}
	if row.Status != "waiting" {
		t.Fatalf("expected status waiting, got %q", row.Status)
	}
	if row.DsType != "MySQL" || row.Scope != "全库" || row.CollectType != "full" {
		t.Fatalf("defaults not applied: %+v", row)
	}
	if !strings.HasPrefix(row.ID, "mct_") {
		t.Fatalf("expected id prefix mct_, got %q", row.ID)
	}
	if row.Tags == nil {
		t.Fatal("tags should be non-nil empty slice")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

// ── 采集任务：状态流转 ──────────────────────────────────────────────

func TestUpdateCollectTaskStatus(t *testing.T) {
	mock := newExpansionMock(t)
	mock.ExpectExec(`UPDATE metadata_collect_tasks SET status = \$2 WHERE id = \$1`).
		WithArgs("mct-001", "paused").
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))

	ok, err := updateCollectTaskStatus(context.Background(), mock, "mct-001", "paused")
	if err != nil {
		t.Fatalf("updateCollectTaskStatus: %v", err)
	}
	if !ok {
		t.Fatal("expected update to affect one row")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestUpdateCollectTaskStatusNotFound(t *testing.T) {
	mock := newExpansionMock(t)
	mock.ExpectExec(`UPDATE metadata_collect_tasks SET status = \$2 WHERE id = \$1`).
		WithArgs("missing", "running").
		WillReturnResult(pgxmock.NewResult("UPDATE", 0))

	ok, err := updateCollectTaskStatus(context.Background(), mock, "missing", "running")
	if err != nil {
		t.Fatalf("updateCollectTaskStatus: %v", err)
	}
	if ok {
		t.Fatal("expected not found (zero rows affected)")
	}
}

func TestHandleUpdateCollectTaskStatusRejectsInvalidStatus(t *testing.T) {
	server := &Server{deps: Dependencies{Logger: slog.Default()}}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/metadata/collect-tasks/mct-001/status",
		strings.NewReader(`{"status":"exploded"}`))
	request.SetPathValue("id", "mct-001")
	recorder := httptest.NewRecorder()

	server.handleUpdateCollectTaskStatus(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid status, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "非法的采集任务状态") {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
}

// ── 采集任务：过滤查询 ──────────────────────────────────────────────

func TestQueryCollectTasksWithFilters(t *testing.T) {
	mock := newExpansionMock(t)
	mock.ExpectQuery(`SELECT .+ FROM metadata_collect_tasks WHERE 1=1 AND \(name ILIKE \$1 OR data_source ILIKE \$1\) AND status = \$2 ORDER BY created_at DESC`).
		WithArgs("%交易%", "success").
		WillReturnRows(pgxmock.NewRows([]string{
			"id", "name", "data_source", "data_source_id", "ds_type", "scope", "scope_detail", "collect_type", "schedule", "schedule_type", "schedule_value",
			"status", "last_run", "next_run", "duration", "table_count", "field_count", "progress", "owner", "created_at", "tags",
		}).AddRow("mct-001", "交易库全量采集", "mysql-trade-master", "", "MySQL", "全库", "trade_db 全部表", "full", "每日 02:00", "daily", "02:00",
			"success", "2026-07-28 02:00", "2026-07-29 02:00", "4分32秒", 86, 1247, nil, "张晓明", "2026-05-12", []string{"核心", "每日"}))

	items, err := queryCollectTasks(context.Background(), mock, "交易", "success")
	if err != nil {
		t.Fatalf("queryCollectTasks: %v", err)
	}
	if len(items) != 1 || items[0].ID != "mct-001" || items[0].Status != "success" {
		t.Fatalf("unexpected items: %+v", items)
	}
	if items[0].Progress != nil {
		t.Fatalf("expected nil progress, got %v", *items[0].Progress)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
