#!/usr/bin/env bash
# FE_NO_BE 路由补齐冒烟脚本（Linux 版，风格参照 smoke-api.ps1）
# 覆盖批次 1-3 全部新增路由：每条 GET 至少 1 次 200 + code=0 验证，
# 写路径含错误抽查（不存在 id → 404，非法 status → 400）。
# 用法：API_BASE=http://127.0.0.1:8091/api/v1 bash scripts/smoke-fe-no-be.sh

set -u

API_BASE="${API_BASE:-http://127.0.0.1:8091/api/v1}"
PASS=0
FAIL=0

# check <名称> <期望状态码> <方法> <路径> [JSON body]
check() {
  local name="$1" expect="$2" method="$3" path="$4" body="${5:-}"
  local args=(-s -o /tmp/smoke-body.$$ -w "%{http_code}" -X "$method" "$API_BASE$path")
  if [ -n "$body" ]; then
    args+=(-H "Content-Type: application/json" -d "$body")
  fi
  local status
  status=$(curl "${args[@]}")
  local code_ok=true
  if [ "$expect" = "200" ]; then
    grep -q '"code":0' /tmp/smoke-body.$$ || code_ok=false
  fi
  if [ "$status" = "$expect" ] && [ "$code_ok" = true ]; then
    PASS=$((PASS + 1))
    echo "  ok   $name ($status)"
  else
    FAIL=$((FAIL + 1))
    echo "  FAIL $name (got $status, want $expect; body: $(head -c 120 /tmp/smoke-body.$$))"
  fi
  rm -f /tmp/smoke-body.$$
}

echo "== 批次 1 — Metadata + Filter Options =="
check "GET metadata/query"           200 GET  "/metadata/query"
check "GET metadata/maintain"        200 GET  "/metadata/maintain"
check "GET metadata/models"          200 GET  "/metadata/models"
check "GET metadata/collect-tasks"   200 GET  "/metadata/collect-tasks"
check "GET metadata/collect-records" 200 GET  "/metadata/collect-records"
check "GET metadata/collect-rules"   200 GET  "/metadata/collect-rules"
check "PUT models 不存在 id → 404"   404 PUT  "/metadata/models/not-exist" '{"name":"x"}'
check "POST collect-task 非法状态 → 400" 400 POST "/metadata/collect-tasks/t-any/status" '{"status":"bogus"}'
for cat in data-layers sensitivities tag-options source-types data-source-categories quality-domains standard-domains standard-databases; do
  check "GET filter-options/$cat" 200 GET "/filter-options/$cat"
done

echo "== 批次 2 — Development + Dashboard =="
check "GET development/models"        200 GET "/development/models"
check "GET development/sync-overview" 200 GET "/development/sync-overview"
check "GET development/sync-tasks"    200 GET "/development/sync-tasks"
check "GET development/sync-logs"     200 GET "/development/sync-logs"
check "GET development/flink-overview" 200 GET "/development/flink-overview"
check "GET development/flink-tasks"   200 GET "/development/flink-tasks"
check "GET orchestrations/dag-nodes（无 id 回退）" 200 GET "/development/orchestrations/dag-nodes"
check "GET orchestrations/dag-run-history（无 id 回退）" 200 GET "/development/orchestrations/dag-run-history"
check "GET dashboard/stats"          200 GET "/dashboard/stats"
check "GET dashboard/recent-tables"  200 GET "/dashboard/recent-tables"
check "GET dashboard/quality-trends" 200 GET "/dashboard/quality-trends"
check "GET dashboard/tasks"          200 GET "/dashboard/tasks"
check "POST dev model 不存在 id sync → 404" 404 POST "/development/models/not-exist/sync" '{"reason":"冒烟验证"}'
check "POST sync-task 非法状态 → 400" 400 POST "/development/sync-tasks/dst-001/status" '{"status":"bogus"}'

echo "== 批次 3 — Quality 指标 + Service + Ops =="
check "GET quality/metric-overview"   200 GET "/quality/metric-overview"
check "GET quality/metrics"           200 GET "/quality/metrics"
check "GET quality/metrics 带过滤"    200 GET "/quality/metrics?type=atomic&status=published"
check "GET quality/metric-categories" 200 GET "/quality/metric-categories"
check "POST metric 非法状态 → 400"    400 POST "/quality/metrics/qm-001/status" '{"status":"bogus"}'
check "POST metric 不存在 id → 404"   404 POST "/quality/metrics/not-exist/status" '{"status":"published"}'
check "GET service/api-overview"      200 GET "/service/api-overview"
check "GET service/apis"              200 GET "/service/apis"
check "POST api 非法状态 → 400"       400 POST "/service/apis/sapi-001/status" '{"status":"bogus"}'
check "POST api 不存在 id → 404"      404 POST "/service/apis/not-exist/status" '{"status":"online"}'
check "GET service/sharing-overview"  200 GET "/service/sharing-overview"
check "GET service/shares"            200 GET "/service/shares"
check "POST share 不存在 id apply → 404" 404 POST "/service/shares/not-exist/apply"
check "GET ops/services"              200 GET "/ops/services"
check "GET ops/alerts"                200 GET "/ops/alerts"
check "GET ops/alerts?resolved=false" 200 GET "/ops/alerts?resolved=false"
check "POST alert resolve 幂等（已处理告警）" 200 POST "/ops/alerts/opal-004/resolve"
check "POST alert 不存在 id resolve → 404" 404 POST "/ops/alerts/not-exist/resolve"

echo
echo "结果: $PASS 通过, $FAIL 失败"
[ "$FAIL" -eq 0 ]
