#!/usr/bin/env bash
# 采集链路 E2E 编排：起 stub Drift + 注入冒烟数据源绑定 → 跑 playwright 用例 → 清理。
# 前置：datagov-api :8091（含 collect 路由的新二进制）与 vite :5174 均在运行。
# 用法：bash scripts/e2e-collect.sh
set -euo pipefail
cd "$(dirname "$0")/.."

export PATH="$PATH:/usr/local/go/bin"
STUB_PORT="${SMOKE_STUB_PORT:-18082}"
DS_ID="ds-smoke-collect"
INST_ID="drift-smoke"
CONN_NAME="datagov_${DS_ID}"
export PGPASSWORD="${SMOKE_PGPASSWORD:-DataGov@local123}"
PSQL=(psql -h 127.0.0.1 -U datagov_app -d datagov -v ON_ERROR_STOP=1 -qtA)

STUB_PID=""
cleanup() {
  set +e
  [ -n "$STUB_PID" ] && kill "$STUB_PID" 2>/dev/null
  "${PSQL[@]}" <<SQL >/dev/null 2>&1
DELETE FROM metadata_collect_records WHERE task_id IN (SELECT id FROM metadata_collect_tasks WHERE data_source_id = '$DS_ID');
DELETE FROM metadata_collect_tasks WHERE data_source_id = '$DS_ID';
DELETE FROM metadata_collect_rules WHERE name LIKE 'E2E排除规则-%';
DELETE FROM asset_columns WHERE asset_id IN (SELECT id FROM asset_tables WHERE data_source_id = '$DS_ID');
DELETE FROM asset_tables WHERE data_source_id = '$DS_ID';
DELETE FROM metadata_sync_runs WHERE data_source_id = '$DS_ID';
DELETE FROM datasource_drift_bindings WHERE datasource_id = '$DS_ID';
DELETE FROM data_sources WHERE id = '$DS_ID';
DELETE FROM drift_instances WHERE id = '$INST_ID';
SQL
  echo "[cleanup] E2E 冒烟数据已清理"
}
trap cleanup EXIT

echo "[1] 启动 stub Drift (:$STUB_PORT)…"
go build -o /tmp/collectstub ./backend/cmd/collectstub
/tmp/collectstub -port "$STUB_PORT" -conn "$CONN_NAME" >/tmp/collectstub-e2e.log 2>&1 &
STUB_PID=$!
for i in $(seq 1 20); do
  curl -sf "http://127.0.0.1:$STUB_PORT/api/v1/connections" >/dev/null && break
  sleep 0.5
done

echo "[2] 注入冒烟数据源与 Drift 绑定…"
"${PSQL[@]}" <<SQL >/dev/null
INSERT INTO drift_instances (id, name, endpoint, token, status)
VALUES ('$INST_ID', '冒烟 stub 实例', 'http://127.0.0.1:$STUB_PORT', 'smoke-token', 'online')
ON CONFLICT (id) DO UPDATE SET endpoint = EXCLUDED.endpoint, deleted_at = NULL;
INSERT INTO data_sources (id, name, type, category, status, host, port, database_name, env, owner)
VALUES ('$DS_ID', '采集冒烟数据源', 'PostgreSQL', '关系型', 'online', '127.0.0.1', 5432, 'stubdb', '测试', '冒烟脚本')
ON CONFLICT (id) DO UPDATE SET deleted_at = NULL;
INSERT INTO datasource_drift_bindings (datasource_id, drift_instance_id, conn_name, register_status, registered_at)
VALUES ('$DS_ID', '$INST_ID', '$CONN_NAME', 'registered', now())
ON CONFLICT (datasource_id, drift_instance_id) DO UPDATE SET register_status = 'registered';
SQL

echo "[3] 运行 collect-flow E2E…"
node tests/e2e/collect-flow.spec.mjs
