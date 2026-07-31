package server

// FE_NO_BE 批次 3 单元测试：metric-overview 聚合、指标过滤 SQL、
// shares apply 状态流转、alerts resolve 幂等、展示文本解析。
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

// ── 指标概览聚合 ────────────────────────────────────────────────────

func TestQueryQualityMetricOverviewAggregation(t *testing.T) {
	mock := newExpansionMock(t)
	mock.ExpectQuery(`SELECT COUNT\(\*\), COUNT\(\*\) FILTER \(WHERE type = 'atomic'\)`).
		WillReturnRows(pgxmock.NewRows([]string{"total", "atomic", "derived", "composite", "certified"}).
			AddRow(8, 3, 3, 2, 4))
	mock.ExpectQuery(`SELECT category, COUNT\(\*\) FROM quality_metrics GROUP BY category`).
		WillReturnRows(pgxmock.NewRows([]string{"category", "count"}).
			AddRow("交易域", 3).AddRow("用户域", 3).AddRow("商品域", 1).AddRow("风控域", 1))

	overview, err := queryQualityMetricOverview(context.Background(), mock)
	if err != nil {
		t.Fatalf("queryQualityMetricOverview: %v", err)
	}
	if overview.TotalMetrics != 8 || overview.AtomicCount != 3 || overview.DerivedCount != 3 || overview.CompositeCount != 2 {
		t.Fatalf("unexpected counts: %+v", overview)
	}
	if overview.CertifiedRate != 50.0 {
		t.Fatalf("expected certified rate 50.0, got %v", overview.CertifiedRate)
	}
	if len(overview.CoverageByDomain) != 4 || overview.CoverageByDomain[0].Domain != "交易域" || overview.CoverageByDomain[0].Count != 3 {
		t.Fatalf("unexpected coverage: %+v", overview.CoverageByDomain)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

// ── 指标列表过滤 ────────────────────────────────────────────────────

func TestQueryQualityMetricsWithFilters(t *testing.T) {
	mock := newExpansionMock(t)
	mock.ExpectQuery(`SELECT .+ FROM quality_metrics WHERE \(name ILIKE \$1 OR biz_name ILIKE \$1 OR code ILIKE \$1\) AND type = \$2 AND status = \$3`).
		WithArgs("%dau%", "atomic", "published").
		WillReturnRows(pgxmock.NewRows([]string{
			"id", "name", "biz_name", "code", "type", "category", "status", "unit", "formula", "dimensions",
			"used_by", "certified", "definition", "update_freq", "source_table", "version", "owner", "department",
			"description", "tags", "created_at", "updated_at",
		}).AddRow("qm-001", "dau", "日活跃用户数", "M_DAU_001", "atomic", "用户域", "published", "人",
			"COUNT(DISTINCT user_id)", []string{"日期", "渠道"}, 42, true, "去重活跃用户", "每日",
			"dwd_user_action_log", "v2.1", "张晓明", "数据平台部", "当日活跃", []string{"核心"}, "2026-04-29", "2026-07-26"))

	items, err := queryQualityMetrics(context.Background(), mock, qualityMetricFilter{
		Keyword: "dau", Type: "atomic", Status: "published",
	})
	if err != nil {
		t.Fatalf("queryQualityMetrics: %v", err)
	}
	if len(items) != 1 || items[0].ID != "qm-001" || !items[0].Certified || items[0].UsedBy != 42 {
		t.Fatalf("unexpected items: %+v", items)
	}
	if len(items[0].Dimensions) != 2 || items[0].Dimensions[0] != "日期" {
		t.Fatalf("unexpected dimensions: %+v", items[0].Dimensions)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestHandleUpdateQualityMetricStatusRejectsInvalidStatus(t *testing.T) {
	server := &Server{deps: Dependencies{Logger: slog.Default()}}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/quality/metrics/qm-001/status",
		strings.NewReader(`{"status":"exploded"}`))
	request.SetPathValue("id", "qm-001")
	recorder := httptest.NewRecorder()

	server.handleUpdateQualityMetricStatus(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid status, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "非法的指标状态") {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
}

// ── 共享资产申请状态流转 ────────────────────────────────────────────

func TestApplyServiceShareAssetTransitions(t *testing.T) {
	mock := newExpansionMock(t)
	mock.ExpectQuery(`SELECT status FROM service_share_assets WHERE id = \$1`).
		WithArgs("ssa-001").
		WillReturnRows(pgxmock.NewRows([]string{"status"}).AddRow("approved"))
	mock.ExpectExec(`UPDATE service_share_assets SET status = 'applied'`).
		WithArgs("ssa-001", pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))

	status, err := applyServiceShareAsset(context.Background(), mock, "ssa-001")
	if err != nil || status != http.StatusOK {
		t.Fatalf("expected 200, got %d err=%v", status, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestApplyServiceShareAssetRejectsNonApproved(t *testing.T) {
	mock := newExpansionMock(t)
	mock.ExpectQuery(`SELECT status FROM service_share_assets WHERE id = \$1`).
		WithArgs("ssa-004").
		WillReturnRows(pgxmock.NewRows([]string{"status"}).AddRow("pending"))

	status, err := applyServiceShareAsset(context.Background(), mock, "ssa-004")
	if status != http.StatusBadRequest || err == nil {
		t.Fatalf("expected 400 for pending asset, got %d err=%v", status, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestApplyServiceShareAssetNotFound(t *testing.T) {
	mock := newExpansionMock(t)
	mock.ExpectQuery(`SELECT status FROM service_share_assets WHERE id = \$1`).
		WithArgs("ssa-nope").
		WillReturnRows(pgxmock.NewRows([]string{"status"}))

	status, err := applyServiceShareAsset(context.Background(), mock, "ssa-nope")
	if status != http.StatusNotFound || err == nil {
		t.Fatalf("expected 404 for missing asset, got %d err=%v", status, err)
	}
}

// ── 告警 resolve 幂等 ───────────────────────────────────────────────

func TestResolveOpsAlertIdempotent(t *testing.T) {
	mock := newExpansionMock(t)
	// 第一次与重复调用走同一条 UPDATE，已处理的行保留原 resolved_at，均返回成功
	for i := 0; i < 2; i++ {
		mock.ExpectExec(`UPDATE ops_alerts SET resolved = true`).
			WithArgs("opal-001", pgxmock.AnyArg()).
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	}

	for i := 0; i < 2; i++ {
		found, err := resolveOpsAlert(context.Background(), mock, "opal-001")
		if err != nil || !found {
			t.Fatalf("call %d: expected found=true, got found=%v err=%v", i+1, found, err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestResolveOpsAlertNotFound(t *testing.T) {
	mock := newExpansionMock(t)
	mock.ExpectExec(`UPDATE ops_alerts SET resolved = true`).
		WithArgs("opal-nope", pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("UPDATE", 0))

	found, err := resolveOpsAlert(context.Background(), mock, "opal-nope")
	if err != nil || found {
		t.Fatalf("expected found=false for missing alert, got found=%v err=%v", found, err)
	}
}

// ── API 概览聚合与展示文本解析 ──────────────────────────────────────

func TestQueryServiceApiOverviewAggregation(t *testing.T) {
	mock := newExpansionMock(t)
	mock.ExpectQuery(`SELECT status, qps, avg_latency, p99_latency, error_rate, sla FROM service_apis`).
		WillReturnRows(pgxmock.NewRows([]string{"status", "qps", "avg_latency", "p99_latency", "error_rate", "sla"}).
			AddRow("online", 1240, "45ms", "180ms", "0.02%", "99.95%").
			AddRow("online", 860, "62ms", "240ms", "0.05%", "99.9%").
			AddRow("offline", 0, "-", "-", "0.00%", "99.5%"))

	overview, err := queryServiceApiOverview(context.Background(), mock)
	if err != nil {
		t.Fatalf("queryServiceApiOverview: %v", err)
	}
	if overview.TotalApis != 3 || overview.OnlineApis != 2 || overview.TotalQps != 2100 {
		t.Fatalf("unexpected counts: %+v", overview)
	}
	if overview.AvgLatencyMs != 54 || overview.P99LatencyMs != 210 {
		t.Fatalf("unexpected latency: %+v", overview)
	}
	if overview.SLACompliance != 99.78 || overview.AvgErrorRate != 0.04 {
		t.Fatalf("unexpected sla/error: %+v", overview)
	}
	if overview.TotalCallsToday != "1.8 亿" {
		t.Fatalf("unexpected totalCallsToday: %q", overview.TotalCallsToday)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestNumericPrefix(t *testing.T) {
	cases := map[string]float64{"45ms": 45, "99.95%": 99.95, "0.02%": 0.02, "-": 0, "": 0}
	for input, expected := range cases {
		if got := numericPrefix(input); got != expected {
			t.Fatalf("numericPrefix(%q) = %v, expected %v", input, got, expected)
		}
	}
}

func TestFormatCallCount(t *testing.T) {
	cases := map[int64]string{181_440_000: "1.8 亿", 8_640_000: "864 万", 500: "500"}
	for input, expected := range cases {
		if got := formatCallCount(input); got != expected {
			t.Fatalf("formatCallCount(%d) = %q, expected %q", input, got, expected)
		}
	}
}
