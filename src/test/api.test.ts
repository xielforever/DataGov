import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { hasPermission } from "@/utils/permissions";
import {
  fetchMetricOverview,
  fetchMetrics,
  createMetric,
  updateMetricStatus,
  fetchMetricCategories,
} from "@/services/api";

describe("hasPermission", () => {
  it("returns true when no permission is required", () => {
    expect(hasPermission(["any"], undefined)).toBe(true);
    expect(hasPermission(["any"], [])).toBe(true);
    expect(hasPermission(undefined, undefined)).toBe(true);
  });

  it("returns true when user has the exact required permission", () => {
    expect(hasPermission(["asset:read"], "asset:read")).toBe(true);
  });

  it("returns false when user lacks the required permission", () => {
    expect(hasPermission(["asset:read"], "asset:write")).toBe(false);
  });

  it("returns true when user has platform wildcard", () => {
    expect(hasPermission(["platform:*"], "asset:write")).toBe(true);
  });

  it("matches wildcard scoped permissions", () => {
    expect(hasPermission(["asset:*"], "asset:read")).toBe(true);
    expect(hasPermission(["asset:*"], "data:read")).toBe(false);
  });

  it("handles multiple required permissions (OR logic)", () => {
    expect(hasPermission(["asset:read"], ["asset:read", "asset:write"])).toBe(
      true,
    );
    expect(hasPermission(["data:read"], ["asset:read", "asset:write"])).toBe(
      false,
    );
  });

  it("handles undefined user permissions gracefully", () => {
    expect(hasPermission(undefined, "asset:read")).toBe(false);
  });
});

// 指标管理归入质量域（FE_NO_BE 批次 3）：
// 5 个指标函数必须请求 /quality/metric*，防止回归到 /service/metric*。
describe("metric api routes to quality domain", () => {
  const fetchMock = vi.fn(
    async (..._args: unknown[]) =>
      new Response(JSON.stringify({ code: 0, message: "success", data: [] })),
  );

  beforeEach(() => {
    fetchMock.mockClear();
    vi.stubGlobal("fetch", fetchMock);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const requestedUrl = () => String(fetchMock.mock.calls[0][0]);

  it("fetchMetricOverview calls /quality/metric-overview", async () => {
    await fetchMetricOverview();
    expect(requestedUrl()).toContain("/quality/metric-overview");
    expect(requestedUrl()).not.toContain("/service/");
  });

  it("fetchMetrics calls /quality/metrics with filters", async () => {
    await fetchMetrics({ keyword: "dau", type: "atomic" });
    expect(requestedUrl()).toContain("/quality/metrics?");
    expect(requestedUrl()).toContain("keyword=dau");
    expect(requestedUrl()).not.toContain("/service/");
  });

  it("createMetric posts to /quality/metrics", async () => {
    await createMetric({
      name: "dau",
      code: "M_DAU",
      category: "用户域",
      unit: "人",
      formula: "COUNT(1)",
    });
    expect(requestedUrl()).toContain("/quality/metrics");
    expect(requestedUrl()).not.toContain("/service/");
  });

  it("updateMetricStatus posts to /quality/metrics/{id}/status", async () => {
    await updateMetricStatus("qm-001", "published");
    expect(requestedUrl()).toContain("/quality/metrics/qm-001/status");
    expect(requestedUrl()).not.toContain("/service/");
  });

  it("fetchMetricCategories calls /quality/metric-categories", async () => {
    await fetchMetricCategories();
    expect(requestedUrl()).toContain("/quality/metric-categories");
    expect(requestedUrl()).not.toContain("/service/");
  });
});
