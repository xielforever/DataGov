#!/usr/bin/env bash
# 元数据采集全链路冒烟（stub Drift 版）
#
# 在 Drift 侧 collect-jobs API 交付前，用本地 stub（scripts/collectstub）
# 验证 DataGov 全链路：创建任务 → run → Drift 作业轮询/进度回写 → 分页拉结果
# → SyncFromCatalog 落库 asset_tables/asset_columns → collect_records 回填。
# Drift 交付后，将数据源绑定切回真实实例（:8082）复测即可。
#
# 用法：
#   bash scripts/smoke-collect-stub.sh            # 假设 datagov-api 已是最新二进制
#   bash scripts/smoke-collect-stub.sh --rebuild  # 先重编译部署后端再冒烟
set -euo pipefail
cd "$(dirname "$0")/.."

export PATH="$PATH:/usr/local/go/bin"
BASE="${SMOKE_BASE:-http://127.0.0.1:8091/api/v1}"
STUB_PORT="${SMOKE_STUB_PORT:-18082}"
DS_ID="ds-smoke-collect"
INST_ID="drift-smoke"
CONN_NAME="datagov_${DS_ID}"
ADMIN_USER="${SMOKE_ADMIN_USER:-admin}"
ADMIN_PASS="${SMOKE_ADMIN_PASS:-DataGov@123}"
export PGPASSWORD="${SMOKE_PGPASSWORD:-DataGov@local123}"
PSQL=(psql -h 127.0.0.1 -U datagov_app -d datagov -v ON_ERROR_STOP=1 -qtA)

STUB_PID=""
TASK_ID=""

json() { python3 -c "import json,sys;d=json.load(sys.stdin);print(eval(sys.argv[1]))" "$1"; }

cleanup() {
  set +e
  [ -n "$STUB_PID" ] && kill "$STUB_PID" 2>/dev/null
  "${PSQL[@]}" <<SQL >/dev/null 2>&1
DELETE FROM metadata_collect_records WHERE task_id IN (SELECT id FROM metadata_collect_tasks WHERE data_source_id = '$DS_ID');
DELETE FROM metadata_collect_tasks WHERE data_source_id = '$DS_ID';
DELETE FROM asset_columns WHERE asset_id IN (SELECT id FROM asset_tables WHERE data_source_id = '$DS_ID');
DELETE FROM asset_tables WHERE data_source_id = '$DS_ID';
DELETE FROM metadata_sync_runs WHERE data_source_id = '$DS_ID';
DELETE FROM datasource_drift_bindings WHERE datasource_id = '$DS_ID';
DELETE FROM data_sources WHERE id = '$DS_ID';
DELETE FROM drift_instances WHERE id = '$INST_ID';
SQL
  echo "[cleanup] 冒烟数据已清理"
}
trap cleanup EXIT

# ── 0. 可选：重编译部署后端（迁移 000025 随启动自动执行）────────────────────
if [ "${1:-}" = "--rebuild" ]; then
  echo "[0] 重编译后端并重启 datagov-api…"
  go build -o /opt/datagov/bin/datagov-api ./backend/cmd/datagov-api
  systemctl restart datagov-api
  for i in $(seq 1 30); do
    CODE=$(curl -s -o /dev/null -w '%{http_code}' "$BASE/metadata/collect-tasks" || true)
    [ "$CODE" != "000" ] && break
    sleep 1
  done
  echo "    API 已就绪 (http $CODE)"
fi

# ── 1. 启动 stub Drift ───────────────────────────────────────────────────────
echo "[1] 启动 stub Drift (:$STUB_PORT)…"
go build -o /tmp/collectstub ./backend/cmd/collectstub
/tmp/collectstub -port "$STUB_PORT" -conn "$CONN_NAME" >/tmp/collectstub.log 2>&1 &
STUB_PID=$!
for i in $(seq 1 20); do
  curl -sf "http://127.0.0.1:$STUB_PORT/api/v1/connections" >/dev/null && break
  sleep 0.5
done
curl -sf "http://127.0.0.1:$STUB_PORT/api/v1/connections" >/dev/null || { echo "FAIL: stub 未就绪"; exit 1; }

# ── 2. 注入冒烟数据源 + stub 实例 + 绑定 ─────────────────────────────────────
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

# ── 3. 登录 ──────────────────────────────────────────────────────────────────
echo "[3] 登录获取 token…"
TOKEN=$(curl -sf "$BASE/auth/login" -H 'Content-Type: application/json' \
  -d "{\"username\":\"$ADMIN_USER\",\"password\":\"$ADMIN_PASS\",\"rememberMe\":false}" | json "d['data']['token']")
[ -n "$TOKEN" ] || { echo "FAIL: 登录未返回 token"; exit 1; }
AUTH=(-H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json')

# ── 4. 创建采集任务（绑定冒烟数据源，手动调度）──────────────────────────────
echo "[4] 创建采集任务…"
CREATE_RESP=$(curl -sf "${AUTH[@]}" "$BASE/metadata/collect-tasks" -d "{
  \"name\": \"冒烟-Drift采集链路\",
  \"dataSourceId\": \"$DS_ID\",
  \"collectType\": \"full\",
  \"scope\": \"全库\",
  \"schedule\": \"手动触发\",
  \"scheduleType\": \"manual\",
  \"owner\": \"冒烟脚本\"
}")
TASK_ID=$(echo "$CREATE_RESP" | json "d['data']['id']")
echo "    task=$TASK_ID"

# ── 5. 触发运行 ──────────────────────────────────────────────────────────────
echo "[5] 触发采集运行…"
RUN_RESP=$(curl -sf "${AUTH[@]}" -X POST "$BASE/metadata/collect-tasks/$TASK_ID/run")
RECORD_ID=$(echo "$RUN_RESP" | json "d['data']['recordId']")
echo "    record=$RECORD_ID"

# 重复触发应 409（并发保护）
DUP_CODE=$(curl -s -o /dev/null -w '%{http_code}' "${AUTH[@]}" -X POST "$BASE/metadata/collect-tasks/$TASK_ID/run")
[ "$DUP_CODE" = "409" ] || { echo "FAIL: 运行中重复触发应 409，实际 $DUP_CODE"; exit 1; }
echo "    并发保护 409 ✓"

# ── 6. 轮询记录直至终态 ──────────────────────────────────────────────────────
echo "[6] 轮询采集记录…"
STATUS="running"
for i in $(seq 1 60); do
  REC=$(curl -sf "${AUTH[@]}" "$BASE/metadata/collect-records?taskId=$TASK_ID")
  STATUS=$(echo "$REC" | json "d['data'][0]['status']")
  [ "$STATUS" != "running" ] && break
  sleep 1
done
echo "    record status=$STATUS"
if [ "$STATUS" != "success" ]; then
  echo "$REC" | json "d['data'][0]"
  echo "FAIL: 采集记录未成功"
  exit 1
fi
TABLES=$(echo "$REC" | json "d['data'][0]['tableCount']")
FIELDS=$(echo "$REC" | json "d['data'][0]['fieldCount']")
DRIFT_JOB=$("${PSQL[@]}" -c "SELECT drift_job_id FROM metadata_collect_records WHERE id = '$RECORD_ID'")
echo "    tables=$TABLES fields=$FIELDS drift_job=$DRIFT_JOB"
[ "$TABLES" = "2" ] && [ "$FIELDS" = "5" ] || { echo "FAIL: 期望 2 表 5 字段"; exit 1; }
[ "$DRIFT_JOB" = "cj-smoke-1" ] || { echo "FAIL: drift_job_id 未对账"; exit 1; }

# ── 7. 校验资产落库 ──────────────────────────────────────────────────────────
echo "[7] 校验 asset_tables/asset_columns 落库…"
AT=$("${PSQL[@]}" -c "SELECT count(*) FROM asset_tables WHERE data_source_id = '$DS_ID'")
AC=$("${PSQL[@]}" -c "SELECT count(*) FROM asset_columns WHERE asset_id IN (SELECT id FROM asset_tables WHERE data_source_id = '$DS_ID')")
SR=$("${PSQL[@]}" -c "SELECT count(*) FROM metadata_sync_runs WHERE data_source_id = '$DS_ID' AND status = 'succeeded'")
echo "    asset_tables=$AT asset_columns=$AC sync_runs=$SR"
[ "$AT" = "2" ] && [ "$AC" = "5" ] && [ "$SR" = "1" ] || { echo "FAIL: 落库计数不符"; exit 1; }

# 任务统计回填
TASK_STAT=$("${PSQL[@]}" -c "SELECT status || '|' || progress || '|' || table_count || '|' || field_count FROM metadata_collect_tasks WHERE id = '$TASK_ID'")
echo "    task stat=$TASK_STAT"
[ "$TASK_STAT" = "success|100|2|5" ] || { echo "FAIL: 任务统计回填不符"; exit 1; }

echo ""
echo "PASS ✅ 采集全链路冒烟通过（stub Drift）"
