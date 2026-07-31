package server

// FE_NO_BE 批次 2 单元测试：dev models CRUD / sync 触发、sync·flink overview 聚合、无 id DAG 变体。
// pgxmock 直接注入包级查询函数（expansionDB 接口），无需真实数据库。

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pashagolub/pgxmock/v4"
)

// ── 数据建模 ────────────────────────────────────────────────────────

func TestCreateDevModelDefaults(t *testing.T) {
	mock := newExpansionMock(t)
	mock.ExpectExec(`INSERT INTO dev_models`).
		WithArgs(pgxmock.AnyArg(), "dwd_test_model", "dwd_test_model", "DWD", "交易域", "draft", "管理员",
			pgxmock.AnyArg(), "ds-001", "按天分区", 365, "测试模型", "unsynced", pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))

	row, err := createDevModel(context.Background(), mock, createDevModelRequest{
		Name: "dwd_test_model", Domain: "交易域", Layer: "DWD", DataSourceID: "ds-001", Description: "测试模型",
	})
	if err != nil {
		t.Fatalf("createDevModel: %v", err)
	}
	if row.Status != "draft" || row.SyncStatus != "unsynced" || row.Lifecycle != 365 {
		t.Fatalf("defaults not applied: %+v", row)
	}
	if !strings.HasPrefix(row.ID, "devm_") {
		t.Fatalf("expected id prefix devm_, got %q", row.ID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestUpdateDevModelOverridesOnlyProvidedFields(t *testing.T) {
	mock := newExpansionMock(t)
	mock.ExpectQuery(`SELECT .+ FROM dev_models WHERE id = \$1`).
		WithArgs("devm-001").
		WillReturnRows(pgxmock.NewRows([]string{
			"id", "name", "cn_name", "layer", "domain", "status", "owner", "update_time",
			"data_source_id", "partition_type", "lifecycle", "description", "sync_status", "fields",
		}).AddRow("devm-001", "dwd_order_detail", "订单明细事实表", "DWD", "交易域", "published", "张晓明", "2026-07-25 14:30",
			"ds-001", "按天分区", 730, "旧描述", "synced", []byte(`[]`)))
	mock.ExpectExec(`UPDATE dev_models SET`).
		WithArgs("devm-001", "dwd_order_detail", "订单明细事实表", "DWD", "交易域", "published", "张晓明",
			pgxmock.AnyArg(), "ds-001", "按天分区", 730, "新描述", "synced", pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))

	newDescription := "新描述"
	row, err := updateDevModel(context.Background(), mock, "devm-001", updateDevModelRequest{
		Description: &newDescription,
		Fields:      json.RawMessage(`[{"name":"order_id"}]`),
	})
	if err != nil {
		t.Fatalf("updateDevModel: %v", err)
	}
	if row.Description != "新描述" || row.Name != "dwd_order_detail" || row.Lifecycle != 730 {
		t.Fatalf("unexpected merge result: %+v", row)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestApplyDevModelSync(t *testing.T) {
	mock := newExpansionMock(t)
	mock.ExpectQuery(`SELECT owner FROM dev_models WHERE id = \$1`).
		WithArgs("devm-002").
		WillReturnRows(pgxmock.NewRows([]string{"owner"}).AddRow("李华"))
	mock.ExpectExec(`UPDATE dev_models SET sync_status = 'sync_approving'`).
		WithArgs("devm-002", pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectExec(`INSERT INTO dev_model_sync_logs`).
		WithArgs(pgxmock.AnyArg(), "devm-002", "success", pgxmock.AnyArg(), "李华", "同步申请已提交：字段变更需要同步").
		WillReturnResult(pgxmock.NewResult("INSERT", 1))

	if err := applyDevModelSync(context.Background(), mock, "devm-002", "字段变更需要同步"); err != nil {
		t.Fatalf("applyDevModelSync: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestHandleUpdateDevModelStatusRejectsInvalidStatus(t *testing.T) {
	server := &Server{deps: Dependencies{Logger: slog.Default()}}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/development/models/devm-001/status",
		strings.NewReader(`{"status":"exploded"}`))
	request.SetPathValue("id", "devm-001")
	recorder := httptest.NewRecorder()

	server.handleUpdateDevModelStatus(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid status, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "非法的模型状态") {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
}

// ── 同步概览聚合 ────────────────────────────────────────────────────

func TestQueryDevSyncOverviewAggregation(t *testing.T) {
	mock := newExpansionMock(t)
	mock.ExpectQuery(`SELECT COUNT\(\*\), COUNT\(\*\) FILTER \(WHERE status = 'running'\)`).
		WillReturnRows(pgxmock.NewRows([]string{"total", "running", "realtime", "failed"}).
			AddRow(5, 2, 2, 1))
	mock.ExpectQuery(`SELECT source_type FROM dev_sync_tasks GROUP BY source_type`).
		WillReturnRows(pgxmock.NewRows([]string{"source_type"}).AddRow("MySQL"))
	mock.ExpectQuery(`SELECT records, COALESCE\(NULLIF\(delay, ''\), '—'\) FROM dev_sync_tasks WHERE status = 'running'`).
		WillReturnRows(pgxmock.NewRows([]string{"records", "delay"}).AddRow("2.4 亿", "1.2s"))

	overview, err := queryDevSyncOverview(context.Background(), mock)
	if err != nil {
		t.Fatalf("queryDevSyncOverview: %v", err)
	}
	if overview.TotalTasks != 5 || overview.RunningTasks != 2 || overview.RealtimeTasks != 2 || overview.FailedTasks != 1 {
		t.Fatalf("unexpected counts: %+v", overview)
	}
	if overview.WeeklySuccessRate != 80.0 {
		t.Fatalf("expected success rate 80.0, got %v", overview.WeeklySuccessRate)
	}
	if overview.TopSource != "MySQL" || overview.TotalRecords != "2.4 亿" || overview.AvgDelay != "1.2s" {
		t.Fatalf("unexpected representative values: %+v", overview)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

// ── Flink 概览聚合 ──────────────────────────────────────────────────

func TestQueryDevFlinkOverviewAggregation(t *testing.T) {
	mock := newExpansionMock(t)
	mock.ExpectQuery(`SELECT status, parallelism, cpu, memory, delay, records_in, checkpoint_count, failover_count FROM dev_flink_tasks`).
		WillReturnRows(pgxmock.NewRows([]string{
			"status", "parallelism", "cpu", "memory", "delay", "records_in", "checkpoint_count", "failover_count",
		}).
			AddRow("running", 16, "16 Core", "32 GB", "1.4s", "3.6 亿/日", 90, 5).
			AddRow("running", 8, "8 Core", "16 GB", "850ms", "1.2 亿/日", 60, 2).
			AddRow("failed", 4, "4 Core", "8 GB", "—", "6,800 万/日", 20, 13))

	overview, err := queryDevFlinkOverview(context.Background(), mock)
	if err != nil {
		t.Fatalf("queryDevFlinkOverview: %v", err)
	}
	if overview.TotalJobs != 3 || overview.RunningJobs != 2 {
		t.Fatalf("unexpected job counts: %+v", overview)
	}
	if overview.TotalParallelism != 28 {
		t.Fatalf("expected total parallelism 28, got %d", overview.TotalParallelism)
	}
	if overview.TotalCPU != "28 Core" || overview.TotalMemory != "56 GB" {
		t.Fatalf("unexpected resource totals: %+v", overview)
	}
	// checkpoint 成功率 = 170 / (170 + 20) = 89.5%（并行度最高的运行中作业为代表值来源）
	if overview.WeeklyCheckpointSuccess != 89.5 {
		t.Fatalf("expected checkpoint success 89.5, got %v", overview.WeeklyCheckpointSuccess)
	}
	if overview.AvgDelay != "1.4s" || overview.TotalRecordsIn != "3.6 亿/日" {
		t.Fatalf("unexpected representative values: %+v", overview)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestLeadingInt(t *testing.T) {
	cases := map[string]int{"8 Core": 8, "16 GB": 16, "—": 0, "": 0, "4Core": 0}
	for input, expected := range cases {
		if got := leadingInt(input); got != expected {
			t.Fatalf("leadingInt(%q) = %d, expected %d", input, got, expected)
		}
	}
}

// ── 无 id DAG 变体 ─────────────────────────────────────────────────

func TestHandleListDagNodesAggregateReturnsEmptyList(t *testing.T) {
	server := &Server{deps: Dependencies{Logger: slog.Default()}}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/development/orchestrations/dag-nodes", nil)
	recorder := httptest.NewRecorder()

	server.handleListDagNodesAggregate(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"data":[]`) {
		t.Fatalf("expected empty data array, got %s", recorder.Body.String())
	}
}
