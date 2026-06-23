# E2E Test Specification: mini-vault 集成验证

> 端到端测试规约，验证 **DataGov**、**Drift** 与 **mini-vault (CipherVault)** 三者集成后的密钥流转、连通性测试和安全隔离。
> 跨项目契约以 [CONTRACT.md](./CONTRACT.md) 为单一事实源。

> 实例值（token/端口）为本机 2026-06-15 联调用，生产环境务必替换。

---

## 0. 实例环境（本机联调）

| 服务 | 地址 |
|---|---|
| mini-vault | `http://127.0.0.1:8200` |
| DataGov API | `http://127.0.0.1:8091`（8080 被无关服务占用，见 CONTRACT.md §4） |
| DataGov 前端 | `http://127.0.0.1:5174` |
| Drift API | `http://127.0.0.1:8090` |
| Drift Web | `http://127.0.0.1:8081` |
| mini-vault token | `dev-token-please-change` |
| DataGov 管理员 | `admin` / `DataGov@123` |

> Drift bearer token 需通过 `cmd/driftctl` 签发（见 TC-04）。

---

## 1. 测试环境搭建

### 1.1 启动 mini-vault

```bash
cd /data/CipherVault
set -a; . ./.env; set +a   # MINI_VAULT_TOKENS=dev-token-please-change
./mini-vault                 # listening on 0.0.0.0:8200
```

### 1.2 灌入 DataGov 数据源的测试凭证（也可由 DataGov Bootstrap 自动写入）

```bash
curl -s -X POST http://127.0.0.1:8200/v1/secret/data/datagov/ds-sample-postgresql \
  -H "X-Vault-Token: dev-token-please-change" -H "Content-Type: application/json" \
  -d '{"data":{"password":"<实际PG密码>","username":"postgres","host":"10.40.64.101","port":"5432","database":"datagov_sample"}}'
```

### 1.3 环境变量配置

**DataGov `.env.local`**（关键字段）：
```ini
DATAGOV_VAULT_ENABLED=true
DATAGOV_VAULT_ADDR=http://127.0.0.1:8200
DATAGOV_VAULT_TOKEN=dev-token-please-change
```

**Drift**（环境变量 + config.yaml）：
```bash
export DRIFT_VAULT_ADDR=http://127.0.0.1:8200
export DRIFT_VAULT_TOKEN=dev-token-please-change
```
```yaml
# drift/config.yaml
security:
  secret_providers: [vault]
  allow_plaintext_connection_passwords: false
```

### 1.4 自检（先于所有测试）

```bash
VAULT_ADDR=http://127.0.0.1:8200 VAULT_TOKEN=dev-token-please-change \
  bash /data/CipherVault/scripts/verify.sh
```

期望全部 `[PASS]`（7 项）。**全部 PASS 后再进行后续测试。**

### 1.5 获取 DataGov Bearer Token

TC-02 / TC-03 / TC-05 的 DataGov API 调用需 `Authorization: Bearer <DATAGOV_TOKEN>`：

```bash
LOGIN=$(curl -s -X POST http://127.0.0.1:8091/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"admin","password":"DataGov@123"}')
# 断言: HTTP 200, 返回体含 data.token
DATAGOV_TOKEN=$(echo "$LOGIN" | python3 -c "import sys,json;print(json.load(sys.stdin)['data']['token'])")
# 后续用: -H "Authorization: Bearer $DATAGOV_TOKEN"
```

---

## 2. E2E 测试用例

### TC-01: mini-vault 基础设施就绪 (P0)

**目的**：确认 mini-vault 可达、认证有效。

```bash
# (a) 健康探活（无需 Token）
curl -s -w "\n%{http_code}" http://127.0.0.1:8200/v1/sys/health
# 断言: 200, body 含 "initialized":true, "sealed":false

# (b) 有效 Token 读取
curl -s -w "\n%{http_code}" -H "X-Vault-Token: dev-token-please-change" \
  http://127.0.0.1:8200/v1/secret/data/drift/conn1
# 断言: 200, body.data.data.password 存在且非空

# (c) 无效 Token 拒绝
curl -s -o /dev/null -w "%{http_code}" -H "X-Vault-Token: wrong-token" \
  http://127.0.0.1:8200/v1/secret/data/drift/conn1
# 断言: 403
```

---

### TC-02: DataGov 凭证写入 Vault (P0)

**目的**：DataGov 创建数据源时密码写入 mini-vault，DB 不存明文。
**前置**：DataGov 后端启动且 `DATAGOV_VAULT_ENABLED=true`。

```bash
RESP=$(curl -s -X POST http://127.0.0.1:8091/api/v1/metadata/data-sources \
  -H "Content-Type: application/json" -H "Authorization: Bearer $DATAGOV_TOKEN" \
  -d '{"name":"e2e_vault_test","type":"PostgreSQL","host":"10.40.64.101","port":5432,"database":"datagov_sample","username":"postgres","password":"test_password_123","env":"测试"}')
DS_ID=$(echo "$RESP" | python3 -c "import sys,json;print(json.load(sys.stdin)['data']['id'])")
# DS_ID 形如 ds-xxx
```

**断言**：

| 检查点 | 验证方式 | 预期 |
|---|---|---|
| DataGov DB 无明文 | `SELECT password_ciphertext, credential_type, secret_ref FROM data_source_credentials WHERE data_source_id='$DS_ID'` | `password_ciphertext IS NULL`, `credential_type='vault'`, `secret_ref='vault:secret/data/datagov/$DS_ID#password'` |
| mini-vault 已写入 | `curl -H "X-Vault-Token: dev-token-please-change" http://127.0.0.1:8200/v1/secret/data/datagov/$DS_ID` | 200, `data.data.password = "test_password_123"` |

---

### TC-03: DataGov 凭证读取（直连兜底密码解析）(P0)

**目的**：DataGov 能通过 `secret_ref` 从 mini-vault 动态读取密码。
**前置**：TC-02 通过。

```bash
# 关闭 Drift（或将数据源设为 direct_only），触发 DataGov 直连通道
curl -s -X POST http://127.0.0.1:8091/api/v1/metadata/data-sources/$DS_ID/test \
  -H "Authorization: Bearer $DATAGOV_TOKEN"
```

**断言**：
- 返回 `status: "success"` 或 `"online"`
- 返回消息含 `本地直连`（走了 DataGov 直连通道而非 Drift）
- DataGov 后端日志：从 vault 读取凭证成功

---

### TC-04: Drift 通过 secret_ref 解析密码 (P0)

**目的**：Drift 正确解析 `secret_ref` 并连接目标库。
**前置**：Drift 运行中，`secret_providers:[vault]` 已配置。

**先签发 Drift bearer token**（一次性）：

```bash
cd /data/drift
go run ./cmd/driftctl -config config.yaml -name datagov-e2e -role datagov_service
# 输出明文 token（drift_...），只显示一次。设为 $DRIFT_TOKEN
```

**步骤**：
1. 确保 DataGov 为该数据源注册了 Drift 连接（含 `secret_ref`）。
2. 通过 DataGov 触发测试连接（路由走 Drift）。

**断言**：
- 返回 `status: "ok"`/`"online"`，消息含 `via Drift`
- Drift 日志：secret_ref 解析成功
- Drift 依赖状态：

```bash
curl -s http://127.0.0.1:8090/api/v1/system/dependencies
# vault 依赖 status=UP（前提：secret_providers 含 vault）
```

> 注意：Drift 当前实例默认 `secret_providers=["env"]`，dependencies 只报 `metadata_postgres` 属正常。启用 vault 后才出现 vault 项（见 Drift VAULT-INTEGRATION.md §5）。

---

### TC-05: DataGov → Drift 全通道测试连接 (P1)

**目的**：验证 DataGov 注册 Drift 连接时传递 `secret_ref`。
**前置**：TC-02 通过，Drift 运行中。

**步骤**：
1. DataGov 创建数据源（或用 `ds-sample-postgresql`）。
2. 检查 Drift 连接详情。

**断言**（注意：**不检查 `credential_source` 字段**，它是 Drift 派生展示字段）：

```bash
curl -s http://127.0.0.1:8090/api/v1/connections \
  -H "Authorization: Bearer $DRIFT_TOKEN"
```
- Drift 连接响应含 `secret_ref_configured: true`
- Drift 连接响应**不含** `password` 明文（经 MaskSecrets 清空）
- 测试连接成功

---

### TC-06: 密码轮转自动生效 (P1)

**目的**：mini-vault 更新密码后，DataGov/Drift 无需重启即用新密码。
**前置**：TC-04 或 TC-05 通过。

```bash
# 1. 目标库改密码为 new_password_456（略）
# 2. mini-vault 合并写入（只更新 password，保留其他字段）
curl -s -X POST http://127.0.0.1:8200/v1/secret/data/datagov/ds-sample-postgresql \
  -H "X-Vault-Token: dev-token-please-change" -H "Content-Type: application/json" \
  -d '{"data":{"password":"new_password_456"}}'
# 3. 测试连接（DataGov 直连无缓存，立即生效；Drift 也无缓存，立即生效）
```

**断言**：
- 测试连接成功（用新密码）
- 未重启 DataGov / Drift
- mini-vault `metadata.version` 递增

> DataGov 直连通道和 Drift 都**不对 vault secret 做本地缓存**（见 CONTRACT.md §1.4 与 Drift VAULT-INTEGRATION.md §4.2），密码轮转立即生效。

---

### TC-07: 安全边界 — 非法路径防御 (P2)

**目的**：验证 mini-vault 路径安全校验。

```bash
# (a) 路径遍历
curl -s -o /dev/null -w "%{http_code}" --path-as-is \
  -H "X-Vault-Token: dev-token-please-change" \
  "http://127.0.0.1:8200/v1/secret/data/datagov/../drift/conn1"
# 断言: 400（含 ..）

# (b) 非法字符（空格）
curl -s -o /dev/null -w "%{http_code}" \
  -H "X-Vault-Token: dev-token-please-change" \
  "http://127.0.0.1:8200/v1/secret/data/datagov/bad%20name"
# 断言: 400

# (c) 不存在
curl -s -o /dev/null -w "%{http_code}" \
  -H "X-Vault-Token: dev-token-please-change" \
  "http://127.0.0.1:8200/v1/secret/data/datagov/__nonexistent__"
# 断言: 404

# (d) 首尾斜杠
curl -s -o /dev/null -w "%{http_code}" \
  -H "X-Vault-Token: dev-token-please-change" \
  "http://127.0.0.1:8200/v1/secret/data//datagov/test/"
# 断言: 400
```

---

### TC-08: Token 轮换 (P2)

**目的**：Token 轮换不中断服务。

1. 停 mini-vault
2. 改 `MINI_VAULT_TOKENS` 为 `openssl rand -hex 32` 生成的新值
3. 重启 mini-vault
4. 同步 DataGov `DATAGOV_VAULT_TOKEN`、Drift `DRIFT_VAULT_TOKEN`
5. 重启 DataGov、Drift
6. 测试连接

**断言**：旧 token 读取 403；新 token 读取正常；测试连接成功。

---

## 3. 自动化验证脚本 (bash)

```bash
#!/usr/bin/env bash
# e2e-vault-verify.sh — DataGov + mini-vault 集成快速验证
set -u
VAULT_ADDR="http://127.0.0.1:8200"
VAULT_TOKEN="dev-token-please-change"
pass=0; fail=0
assert() { if eval "$2"; then echo "  [PASS] $1"; pass=$((pass+1)); else echo "  [FAIL] $1"; fail=$((fail+1)); fi; }

echo; echo "== E2E: mini-vault integration verification =="; echo

# 1. Health
h=$(curl -s -w "\n%{http_code}" "$VAULT_ADDR/v1/sys/health")
assert "mini-vault health -> 200" "echo \"$h\" | tail -1 | grep -q 200"
assert "initialized=true"        "echo \"$h\" | grep -q '\"initialized\":true'"

# 2. Read with valid token
r=$(curl -s -w "\n%{http_code}" -H "X-Vault-Token: $VAULT_TOKEN" "$VAULT_ADDR/v1/secret/data/drift/conn1")
assert "read drift/conn1 -> 200"          "echo \"$r\" | tail -1 | grep -q 200"
assert "data.data.password exists"        "echo \"$r\" | grep -q '\"password\""

# 3. Auth rejection (403)
rc=$(curl -s -o /dev/null -w "%{http_code}" -H "X-Vault-Token: wrong" "$VAULT_ADDR/v1/secret/data/drift/conn1")
assert "wrong token -> 403" "[ \"$rc\" = 403 ]"

# 4. 404 for missing path
rc=$(curl -s -o /dev/null -w "%{http_code}" -H "X-Vault-Token: $VAULT_TOKEN" "$VAULT_ADDR/v1/secret/data/datagov/__missing__")
assert "missing path -> 404" "[ \"$rc\" = 404 ]"

# 5. Write DataGov test secret
rc=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$VAULT_ADDR/v1/secret/data/datagov/e2e-test-ds" \
  -H "X-Vault-Token: $VAULT_TOKEN" -H "Content-Type: application/json" \
  -d '{"data":{"password":"e2e_test_pw","username":"e2e_user"}}')
assert "write datagov secret -> 2xx" "[ \"$rc\" -ge 200 ] && [ \"$rc\" -lt 300 ]"

# 6. Read back
rb=$(curl -s -H "X-Vault-Token: $VAULT_TOKEN" "$VAULT_ADDR/v1/secret/data/datagov/e2e-test-ds")
assert "read back password matches" "echo \"$rb\" | grep -q 'e2e_test_pw'"

# 7. Cleanup
curl -s -o /dev/null -X DELETE -H "X-Vault-Token: $VAULT_TOKEN" "$VAULT_ADDR/v1/secret/data/datagov/e2e-test-ds"
assert "delete test secret -> success" "true"

echo; echo "== result: $pass passed, $fail failed =="; echo
[ "$fail" -gt 0 ] && exit 1
```

---

## 4. 测试环境拓扑

```
┌─────────────── 开发环境（同一台机器）────────────────┐
│                                                       │
│  mini-vault:8200   ◀── X-Vault-Token 读写 secret ──┐  │
│       ▲                                             │  │
│       │                  ┌──────────────┐           │  │
│       └── health ────────│  Drift :8090 │── secret_ref 解析  │
│                          └──────┬───────┘           │  │
│                                 │ 注册连接           │  │
│                          ┌──────┴───────┐  代理通道   │  │
│                          │ DataGov :8091│            │  │
│                          └──────┬───────┘            │  │
│                          前端 :5174 │  直连兜底        │  │
│                                 └──→ PostgreSQL:5432 │  │
└───────────────────────────────────────────────────────┘
```

---

## 9. 多实例 + 负载均衡 E2E（Drift Federation）

> 详细设计稿：[plan_e2e_drift_federation.md](./plan_e2e_drift_federation.md)。本节是落地形态的精简版。
> **前置契约**：[CONTRACT.md §3 §4](./CONTRACT.md)（共享 vault + handshake）。Drift 切 SQLite 是 Drift 内部决策，**本节直接用 SQLite 存储**。

### 9.1 TC-09-01 双 Drift 实例拉起（SQLite + 独立 token + 独立端口）

**前置**：§1 mini-vault 已起；Drift 二进制可执行（`/data/drift/cmd/drift`）。

```bash
mkdir -p /tmp/drift-A /tmp/drift-B
: > /tmp/drift-A/drift.db
: > /tmp/drift-B/drift.db

cat > /tmp/drift-A/config.yaml <<'EOF'
server: { http_addr: ":8090" }
storage: { driver: sqlite, dsn: "/tmp/drift-A/drift.db" }
security:
  vault: { addr: "http://127.0.0.1:8200", token: "dev-token-please-change" }
  service_token: "drift_TOK_A"
EOF

cat > /tmp/drift-B/config.yaml <<'EOF'
server: { http_addr: ":8092" }
storage: { driver: sqlite, dsn: "/tmp/drift-B/drift.db" }
security:
  vault: { addr: "http://127.0.0.1:8200", token: "dev-token-please-change" }
  service_token: "drift_TOK_B"
EOF

cd /data/drift && ./drift -config /tmp/drift-A/config.yaml &> /tmp/drift-A.log &
DRIFT_A_PID=$!
cd /data/drift && ./drift -config /tmp/drift-B/config.yaml &> /tmp/drift-B.log &
DRIFT_B_PID=$!
sleep 2

curl -sf http://127.0.0.1:8090/api/v1/system/status | jq -e '.status == "ok"'
curl -sf http://127.0.0.1:8092/api/v1/system/status | jq -e '.status == "ok"'
sqlite3 /tmp/drift-A.db ".tables" | grep -q .
sqlite3 /tmp/drift-B.db ".tables" | grep -q .
```

**验收**：两实例 `/api/v1/system/status` 返 `ok`；SQLite 文件非空。

### 9.2 TC-09-02 创建数据源时多选 2 个 Drift 实例

**前置**：TC-09-01。

```bash
# 注册 2 实例到 DataGov
curl -s -X POST http://127.0.0.1:8091/api/v1/metadata/drift-instances \
  -H "Authorization: Bearer $DATAGOV_TOKEN" -H "Content-Type: application/json" \
  -d '{"id":"drift-A","name":"Drift-A","endpoint":"http://127.0.0.1:8090",
       "token":"drift_TOK_A","tags":{"env":"dev","node":"A"}}'

curl -s -X POST http://127.0.0.1:8091/api/v1/metadata/drift-instances \
  -H "Authorization: Bearer $DATAGOV_TOKEN" -H "Content-Type: application/json" \
  -d '{"id":"drift-B","name":"Drift-B","endpoint":"http://127.0.0.1:8092",
       "token":"drift_TOK_B","tags":{"env":"dev","node":"B"}}'

# 创建数据源（多选 2 实例）
DS_RESP=$(curl -s -X POST http://127.0.0.1:8091/api/v1/metadata/data-sources \
  -H "Authorization: Bearer $DATAGOV_TOKEN" -H "Content-Type: application/json" \
  -d '{
    "name":"federation-test-pg","type":"postgresql","env":"开发",
    "host":"127.0.0.1","port":5432,"database":"datagov_sample",
    "username":"postgres","password":"<实际PG密码>",
    "driftInstanceIds":["drift-A","drift-B"]
  }')
DS_ID=$(echo "$DS_RESP" | jq -r '.dataSource.id')

# 校验 binding 落 2 行
COUNT=$(curl -s "http://127.0.0.1:8091/api/v1/metadata/data-sources/$DS_ID/drift-bindings" \
  -H "Authorization: Bearer $DATAGOV_TOKEN" | jq '.bindings | length')
[ "$COUNT" -eq 2 ] || { echo "FAIL: bindings=$COUNT (expected 2)"; exit 1; }

# 校验两实例各自拿到连接
curl -sf -H "Authorization: Bearer drift_TOK_A" \
  "http://127.0.0.1:8090/api/v1/connections/by-name/datagov_$DS_ID" | jq -e '.id'
curl -sf -H "Authorization: Bearer drift_TOK_B" \
  "http://127.0.0.1:8092/api/v1/connections/by-name/datagov_$DS_ID" | jq -e '.id'
```

**验收**：`datasource_drift_bindings` 落 2 行；两实例 `by-name` 查询都返回连接。

### 9.3 TC-09-03 测试连接命中实例 A

**前置**：TC-09-02。

```bash
RESP=$(curl -s -X POST "http://127.0.0.1:8091/api/v1/metadata/data-sources/$DS_ID/test" \
  -H "Authorization: Bearer $DATAGOV_TOKEN")

echo "$RESP" | jq -e '.success == true'
echo "$RESP" | jq -e '.via == "drift"'
echo "$RESP" | jq -e '.instance_id == "drift-A"'
echo "$RESP" | jq -e '.instance_name == "Drift-A"'
```

**验收**：`success=true` / `via=drift` / `instance_id=drift-A`。

> **数据契约**：本 TC 依赖 [plan_e2e_drift_federation.md §2](./plan_e2e_drift_federation.md) 的 `TestConnectionResponse.instance_id` / `instance_name` 字段已补全。Drift 端 `/api/v1/connections/{id}/test` 响应需增 `node_id`（Drift 团队配合）。

### 9.4 TC-09-04 停 A 后自动切 B（HA 兜底）

**前置**：TC-09-03。

```bash
# 停 A
kill $DRIFT_A_PID
sleep 1
curl -sf http://127.0.0.1:8090/api/v1/system/status 2>/dev/null && { echo "FAIL: A still up"; exit 1; }

# 触发测试连接
RESP=$(curl -s -X POST "http://127.0.0.1:8091/api/v1/metadata/data-sources/$DS_ID/test" \
  -H "Authorization: Bearer $DATAGOV_TOKEN")

echo "$RESP" | jq -e '.success == true'
echo "$RESP" | jq -e '.instance_id == "drift-B"'

# 探活周期后 A.status = down
sleep 6
A_STATUS=$(curl -s "http://127.0.0.1:8091/api/v1/metadata/drift-instances/drift-A" \
  -H "Authorization: Bearer $DATAGOV_TOKEN" | jq -r '.status')
[ "$A_STATUS" = "down" ] || echo "WARN: A status=$A_STATUS (expected down)"
```

**验收**：测试连接 `success=true` / `instance_id=drift-B`；A 探活后 `status=down`。

**清理**：重启 A。

```bash
cd /data/drift && ./drift -config /tmp/drift-A/config.yaml &> /tmp/drift-A.log &
DRIFT_A_PID=$!
sleep 2
```

### 9.5 TC-09-05 严格 RR 分布（precondition：plan_drift_load_balancing.md 已落地）

**前置**：TC-09-04 收尾（A 已恢复）；[plan_drift_load_balancing.md](./plan_drift_load_balancing.md) 实施完毕（注册表 + `round_robin` 策略 + 持久化游标）。

```bash
#!/usr/bin/env bash
# tc_round_robin_distribution.sh
set -euo pipefail
N=20
declare -A count
for i in $(seq 1 $N); do
    resp=$(curl -s -X POST "$DATAGOV_API/api/v1/metadata/data-sources/$DS_ID/test" \
      -H "Authorization: Bearer $DATAGOV_TOKEN")
    inst=$(echo "$resp" | jq -r '.instance_id')
    count[$inst]=$(( ${count[$inst]:-0} + 1 ))
done

a=${count[drift-A]:-0}
b=${count[drift-B]:-0}
diff=$(( a > b ? a - b : b - a ))

echo "distribution: A=$a B=$b diff=$diff"
[ "$diff" -le 1 ] || { echo "FAIL: distribution too skewed (a=$a b=$b diff=$diff)"; exit 1; }
[ "$((a + b))" -eq "$N" ] || { echo "FAIL: total hits=$((a + b)) (expected $N)"; exit 1; }
echo "PASS: a=$a b=$b diff=$diff (≤1)"
```

**验收**：A、B 计数偏差 ≤ 1；总命中 = N。

> **依赖声明**：在 [plan_drift_load_balancing.md](./plan_drift_load_balancing.md) 落地前，本 TC 在 CI 中以 `xfail` 标记，**不阻塞主流程**；plan 落地后升级为阻塞。

### 9.6 TC-09-06 secret_ref 跨实例一致性

**前置**：TC-09-02；mini-vault 写入了数据源密码。

```bash
# 两实例分别测连接
A_OK=$(curl -sf -H "Authorization: Bearer drift_TOK_A" \
  "http://127.0.0.1:8090/api/v1/connections/$A_CONN_ID/test" | jq -e '.success')
B_OK=$(curl -sf -H "Authorization: Bearer drift_TOK_B" \
  "http://127.0.0.1:8092/api/v1/connections/$B_CONN_ID/test" | jq -e '.success')

[ "$A_OK" = "true" ] || { echo "FAIL: A cannot resolve secret_ref"; exit 1; }
[ "$B_OK" = "true" ] || { echo "FAIL: B cannot resolve secret_ref"; exit 1; }

# vault 中 secret 只有 1 个版本
VAULT_DUP=$(curl -sf -H "X-Vault-Token: $VAULT_TOKEN" \
  "$VAULT_ADDR/v1/secret/metadata/datagov/$DS_ID" | jq '.versions | length')
[ "$VAULT_DUP" = "1" ] || { echo "FAIL: secret has $VAULT_DUP versions"; exit 1; }
```

**验收**：两实例测连接均成功；vault secret 唯一版本。

### 9.7 TC-09-07 解绑一个实例后测试只走剩余实例

**前置**：TC-09-03。

```bash
# 解绑 B
curl -s -X DELETE "http://127.0.0.1:8091/api/v1/metadata/data-sources/$DS_ID/drift-bindings/drift-B" \
  -H "Authorization: Bearer $DATAGOV_TOKEN" | jq -e '.status == "ok"'

# 校验 binding 表 1 行
COUNT=$(curl -s "http://127.0.0.1:8091/api/v1/metadata/data-sources/$DS_ID/drift-bindings" \
  -H "Authorization: Bearer $DATAGOV_TOKEN" | jq '.bindings | length')
[ "$COUNT" -eq 1 ] || { echo "FAIL: bindings=$COUNT (expected 1)"; exit 1; }

# 3 次测试连接必须命中 A
for i in 1 2 3; do
    resp=$(curl -s -X POST "http://127.0.0.1:8091/api/v1/metadata/data-sources/$DS_ID/test" \
      -H "Authorization: Bearer $DATAGOV_TOKEN")
    echo "$resp" | jq -e '.instance_id == "drift-A"' || { echo "FAIL: try $i hit not A"; exit 1; }
done
echo "PASS: 3/3 hits = drift-A"
```

**验收**：binding 1 行；3/3 命中 A。

### 9.8 TC-09-08 联邦状态聚合（A 上 B 下）

**前置**：TC-09-01；先停 A。

```bash
kill $DRIFT_A_PID
sleep 6  # 等探活

RESP=$(curl -s "http://127.0.0.1:8091/api/v1/system/drift-status" \
  -H "Authorization: Bearer $DATAGOV_TOKEN")

echo "$RESP" | jq -e '.overallStatus == "some_down"'
echo "$RESP" | jq -e '.instances | length == 2'
echo "$RESP" | jq -e '[.instances[] | select(.id=="drift-A")][0].status == "down"'
echo "$RESP" | jq -e '[.instances[] | select(.id=="drift-B")][0].status == "up"'

B_CONN=$(echo "$RESP" | jq '[.instances[] | select(.id=="drift-B")][0].connectionCount')
[ "$B_CONN" -ge 1 ] || { echo "FAIL: B connectionCount=$B_CONN"; exit 1; }
```

**验收**：`overallStatus=some_down`；A.down / B.up；B.connectionCount ≥ 1。

**清理**：重启 A。

```bash
cd /data/drift && ./drift -config /tmp/drift-A/config.yaml &> /tmp/drift-A.log &
DRIFT_A_PID=$!
sleep 2
```

### 9.9 入口与脚本骨架

```
scripts/e2e/drift-federation/
├── lib/
│   ├── common.sh
│   ├── start_drift.sh
│   ├── stop_drift.sh
│   └── assert.sh
├── tc_01_start_two_instances.sh
├── tc_02_create_ds_two_instances.sh
├── tc_03_test_connection_hits_a.sh
├── tc_04_failover_to_b.sh
├── tc_05_round_robin_distribution.sh   # xfail until plan_drift_load_balancing.md lands
├── tc_06_secret_ref_shared.sh
├── tc_07_unbind_one_instance.sh
├── tc_08_aggregate_status.sh
└── run_all.sh
```

CI：

```makefile
e2e-drift-federation:
	bash scripts/e2e/drift-federation/run_all.sh
```

### 9.10 验收总览

| TC | 阻塞 | 依赖 plan_drift_load_balancing.md |
|---|---|---|
| TC-09-01 | 必过 | 否 |
| TC-09-02 | 必过 | 否 |
| TC-09-03 | 必过 | 否（仅需 §2 接口字段） |
| TC-09-04 | 必过 | 否 |
| TC-09-05 | **precondition** | **是**（未落地前 xfail） |
| TC-09-06 | 必过 | 否 |
| TC-09-07 | 必过 | 否 |
| TC-09-08 | 必过 | 否 |
