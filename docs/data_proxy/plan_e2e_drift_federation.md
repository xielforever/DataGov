# E2E Plan: Drift Federation（多实例 + 负载均衡）

> 在 [e2e_vault_test_spec.md](./e2e_vault_test_spec.md) §9 落地前的设计稿。
> 跨项目契约以 [CONTRACT.md](./CONTRACT.md) 为单一事实源；联邦架构设计以 [plan_drift_federation.md](./plan_drift_federation.md) 为准。
> 本文档是 **P0 E2E 计划**；落地形态以本计划为准，e2e_vault_test_spec.md §9 是其简化版。
>
> 关键前置：
> 1. Drift 切 SQLite 是 Drift 内部决策（已落地）。本计划双实例均用 SQLite 存储，验证零外部依赖的联邦部署形态。
> 2. **§9.5 严格 RR 分布断言**是 precondition：**plan_drift_load_balancing.md 落地后**才能跑。
> 3. 漂到联邦握手/共享 vault 的语义沿用 [CONTRACT.md](./CONTRACT.md) §3 §4，**不再重复**。

---

## 0. 背景与目标

### 0.1 背景

[e2e_vault_test_spec.md](./e2e_vault_test_spec.md) 当前最大章节号是 §3（TC-08），**没有多实例 E2E**。该文件 §4（测试环境拓扑）只画单 Drift 实例，不能验证联邦架构下：

- 同一个数据源绑定 N 个 Drift 实例
- 命中具体哪个实例
- 实例失败时自动切换
- 跨实例负载均衡（RR 分布）
- 共享中心 vault 在多实例下的一致性
- 联邦状态聚合

[plan_drift_federation.md §9 行 6](./plan_drift_federation.md) 已登记"联邦落地后需补充多实例 + 负载均衡 E2E"，本计划是其落地形态。

### 0.2 目标

在 [e2e_vault_test_spec.md](./e2e_vault_test_spec.md) 文末追加 §9（**多实例 + 负载均衡**），共 8 个 TC：

| TC | 标题 | 阻塞依赖 |
|---|---|---|
| §9.1 | 双 Drift 实例拉起（SQLite + 独立 token + 独立端口） | 无 |
| §9.2 | DataGov 创建数据源时**多选 2 个实例** | §9.1 |
| §9.3 | 测试连接命中实例 A | §9.2 |
| §9.4 | 停掉实例 A 后自动切到 B（HA 兜底） | §9.3 |
| §9.5 | **严格 RR 分布**：N=20 次连续调用，分布偏差 ≤ 1 | [plan_drift_load_balancing.md](./plan_drift_load_balancing.md) |
| §9.6 | secret_ref 跨实例一致性（两实例读同一 vault path 拿到相同 password） | §9.2 |
| §9.7 | 解绑一个实例后测试只走剩余实例 | §9.2 |
| §9.8 | 联邦状态聚合：A 上 B 下时 `overall_status=some_down` | §9.1 |

### 0.3 不在本计划范围

- 真实 round-robin 算法的实现（→ plan_drift_load_balancing.md）
- 跨实例支持类型合并（→ plan_drift_supported_types_merge.md）
- `envFilter` 清理（→ plan_drift_envfilter_cleanup.md）
- 性能压测
- 跨网络真实部署（仅本机同机模拟）

---

## 1. 测试拓扑

### 1.1 实例布局（本机同机）

```
┌───────────────────────── 本机（127.0.0.1）─────────────────────────┐
│                                                                    │
│   mini-vault :8200                                                │
│       ▲                                                            │
│       │  X-Vault-Token 读 secret                                  │
│       │                                                            │
│   ┌───┴───────────────────────┐    ┌────────────────────────┐    │
│   │  Drift-A :8090            │    │  Drift-B :8092         │    │
│   │  SQLite: /tmp/drift-A.db  │    │  SQLite: /tmp/drift-B.db│   │
│   │  token: drift_TOK_A       │    │  token: drift_TOK_B    │    │
│   │  共享 vault: DRIFT_VAULT_ADDR=8200                         │    │
│   └────────┬──────────────────┘    └──────────┬─────────────┘    │
│            │  RegisterConnection              │                  │
│            │  TestConnection                  │                  │
│            ▼                                  ▼                  │
│   ┌─────────────────────────────────────────────────────────┐    │
│   │  DataGov API :8091（联邦控制面）                          │    │
│   │  drift_instances[A,B]  + datasource_drift_bindings[A,B]   │    │
│   └────────────────────┬────────────────────────────────────┘    │
│                        │                                          │
│                   DataGov 前端 :5174                              │
│                                                                    │
│            共享目标库：PostgreSQL :5432（直连 + Drift 代理通道）   │
└────────────────────────────────────────────────────────────────────┘
```

### 1.2 关键差异点（与单实例 E2E 对比）

| 维度 | 单实例 E2E（§3） | 联邦 E2E（§9） |
|---|---|---|
| Drift 实例数 | 1 | 2 |
| Drift 存储 | Postgres | **SQLite**（与 Drift 内部决策一致） |
| DataGov 与 Drift 凭据 | 单一 `drift_TOK` | 各自 `drift_TOK_A` / `drift_TOK_B` |
| 数据源 Drift 绑定 | 无 | `datasource_drift_bindings` 2 行 |
| 测试连接响应体 | `success/via/sample` | + `instance_id` + `instance_name` |
| 负载均衡 | 隐式（单实例） | 显式 RR（precondition: plan_drift_load_balancing.md） |

---

## 2. 前置接口补全：`TestConnectionResponse.instance_id`

### 2.1 必要性

§9.3 / §9.4 / §9.5 都依赖"测试连接响应能告诉前端这次命中了哪个实例"。当前 `backend/internal/modules/metadata/datasource.go:965-1005` 的 `testViaDrift` 返回结构未携带实例标识，需补字段。

### 2.2 DataGov 侧改动

#### 2.2.1 Go 结构体（`backend/internal/modules/metadata/datasource.go`）

```go
// TestConnectionResponse 测试连接返回结果（联邦版：含命中实例标识）
type TestConnectionResponse struct {
    Success      bool                `json:"success"`
    Via          string              `json:"via"`           // "drift" 或 "direct"
    InstanceID   string              `json:"instance_id"`   // 新增：命中的 Drift 实例 ID（如 drift-A）
    InstanceName string              `json:"instance_name"` // 新增：实例展示名（如 "Drift-A"）
    Message      string              `json:"message"`
    Sample       *SamplePayload      `json:"sample,omitempty"`
    LBPolicy     string              `json:"lb_policy,omitempty"` // 新增：本次用的负载均衡策略名
}

// TestConnectionResult 服务层返回（联邦版）
type TestConnectionResult struct {
    Response TestConnectionResponse
    // 命中实例 binding 详情（供日志/metrics）
    PickedInstanceID   string
    PickedConnName     string
    PickedPolicyName   string
    FailoverChain      []string // 失败后切换过的实例 ID 列表
}
```

#### 2.2.2 service 层改写

```go
// backend/internal/modules/metadata/datasource.go testViaDrift 改造示意
func (service *Service) testViaDrift(ctx context.Context, ds *DataSource, bindings []drift.Binding) (TestConnectionResult, error) {
    var result TestConnectionResult
    result.Response.Via = "drift"
    policy := service.balancer.Pick(ctx, ds.ID, bindings) // 注册表解析
    result.Response.LBPolicy = policy.Name()
    result.PickedPolicyName = policy.Name()

    // HA 兜底：失败切换下一个 binding
    visited := []string{}
    for _, b := range policy.Order(bindings) { // 注册表决定的顺序
        visited = append(visited, b.InstanceID)
        inst, err := service.loadInstance(ctx, b.InstanceID)
        if err != nil {
            continue
        }
        ok, sample, err := service.driftClient.TestConnection(ctx, inst, b.ConnName)
        if err == nil && ok {
            result.Response.Success = true
            result.Response.InstanceID = inst.ID
            result.Response.InstanceName = inst.Name
            result.Response.Sample = sample
            result.PickedInstanceID = inst.ID
            result.PickedConnName = b.ConnName
            result.FailoverChain = visited
            return result, nil
        }
    }
    result.FailoverChain = visited
    return result, fmt.Errorf("all drift instances failed: %v", visited)
}
```

#### 2.2.3 HTTP 处理器

```go
// backend/internal/platform/server/metadata.go handleTestDataSourceConnection
// 旧：返回 TestConnectionResponse 结构体
// 新：序列化 TestConnectionResult.Response
// 响应体增加 X-Drift-Instance-Id 响应头（与 body 重复，方便脚本提取）
```

### 2.3 Drift 侧配合（**致 Drift 团队**）

`POST {drift_endpoint}/api/v1/connections/{id}/test` 响应体增 `node_id` 字段（Drift 实例自身节点 ID），DataGov 将其透传到 `instance_id`。本计划仅描述 DataGov 侧，**Drift 端实装由 Drift 团队另开 PR**。

### 2.4 前端

- `src/services/api.ts`：`TestConnectionResult` 类型加 `instanceId?` `instanceName?` `lbPolicy?`
- `src/pages/metadata/DataSource.tsx`：详情抽屉"测试结果"展示 `命中实例: Drift-A（策略: round_robin）`
- `src/types/api.ts`：类型同步

---

## 3. E2E 用例（§9.1-§9.8）

### §9.1 双 Drift 实例拉起

**前置**：
- [e2e_vault_test_spec.md](./e2e_vault_test_spec.md) §1 的 mini-vault 已起
- 2 份 Drift 二进制可执行（Drift 仓库 `cmd/drift`）

**步骤**：

```bash
# 1. 准备独立 storage
mkdir -p /tmp/drift-A /tmp/drift-B
: > /tmp/drift-A/drift.db
: > /tmp/drift-B/drift.db

# 2. 准备独立 config
cat > /tmp/drift-A/config.yaml <<'EOF'
server:
  http_addr: ":8090"
storage:
  driver: sqlite
  dsn: "/tmp/drift-A/drift.db"
security:
  vault:
    addr: "http://127.0.0.1:8200"
    token: "dev-token-please-change"
  service_token: "drift_TOK_A"  # 由 cmd/driftctl 签发
EOF

cat > /tmp/drift-B/config.yaml <<'EOF'
server:
  http_addr: ":8092"
storage:
  driver: sqlite
  dsn: "/tmp/drift-B/drift.db"
security:
  vault:
    addr: "http://127.0.0.1:8200"
    token: "dev-token-please-change"
  service_token: "drift_TOK_B"
EOF

# 3. 后台拉起
cd /data/drift && ./drift -config /tmp/drift-A/config.yaml &> /tmp/drift-A.log &
DRIFT_A_PID=$!
cd /data/drift && ./drift -config /tmp/drift-B/config.yaml &> /tmp/drift-B.log &
DRIFT_B_PID=$!

# 4. 健康检查
sleep 2
curl -sf http://127.0.0.1:8090/api/v1/system/status | jq -e '.status == "ok"'
curl -sf http://127.0.0.1:8092/api/v1/system/status | jq -e '.status == "ok"'
```

**验收**：
- 两实例 `/api/v1/system/status` 返回 `status=ok`
- `/tmp/drift-A.db`、`/tmp/drift-B.db` 各自有数据（`sqlite3 /tmp/drift-A.db ".tables"` 不为空）

---

### §9.2 创建数据源时多选 2 个 Drift 实例

**前置**：§9.1；DataGov 已登录管理员 token；目标 PG 已可达。

**步骤（API 路径，便于 E2E 脚本）**：

```bash
# 1. 准备 2 实例的 drift_instances 记录（手动或 UI 都可）
curl -s -X POST http://127.0.0.1:8091/api/v1/metadata/drift-instances \
  -H "Authorization: Bearer $DATAGOV_TOKEN" -H "Content-Type: application/json" \
  -d '{
    "id": "drift-A",
    "name": "Drift-A",
    "endpoint": "http://127.0.0.1:8090",
    "token": "drift_TOK_A",
    "tags": {"env":"dev","region":"cn","node":"A"},
    "description": "联邦测试实例 A"
  }'

curl -s -X POST http://127.0.0.1:8091/api/v1/metadata/drift-instances \
  -H "Authorization: Bearer $DATAGOV_TOKEN" -H "Content-Type: application/json" \
  -d '{
    "id": "drift-B",
    "name": "Drift-B",
    "endpoint": "http://127.0.0.1:8092",
    "token": "drift_TOK_B",
    "tags": {"env":"dev","region":"cn","node":"B"},
    "description": "联邦测试实例 B"
  }'

# 2. 创建数据源，多选 2 个 Drift 实例
DS_RESP=$(curl -s -X POST http://127.0.0.1:8091/api/v1/metadata/data-sources \
  -H "Authorization: Bearer $DATAGOV_TOKEN" -H "Content-Type: application/json" \
  -d '{
    "name": "federation-test-pg",
    "type": "postgresql",
    "env": "开发",
    "host": "127.0.0.1",
    "port": 5432,
    "database": "datagov_sample",
    "username": "postgres",
    "password": "<实际PG密码>",
    "driftInstanceIds": ["drift-A", "drift-B"]
  }')
DS_ID=$(echo "$DS_RESP" | jq -r '.dataSource.id')

# 3. 校验 datasource_drift_bindings 落 2 行
COUNT=$(curl -s "http://127.0.0.1:8091/api/v1/metadata/data-sources/$DS_ID/drift-bindings" \
  -H "Authorization: Bearer $DATAGOV_TOKEN" | jq '.bindings | length')
[ "$COUNT" -eq 2 ] || { echo "FAIL: bindings=$COUNT (expected 2)"; exit 1; }

# 4. 校验两实例都拿到了连接
curl -sf -H "Authorization: Bearer drift_TOK_A" \
  "http://127.0.0.1:8090/api/v1/connections/by-name/datagov_$DS_ID" | jq -e '.id'
curl -sf -H "Authorization: Bearer drift_TOK_B" \
  "http://127.0.0.1:8092/api/v1/connections/by-name/datagov_$DS_ID" | jq -e '.id'
```

**验收**：
- `datasource_drift_bindings` 2 行（`status=registered`）
- 两实例的 `by-name` 查询都能拿到同 connName 的连接

---

### §9.3 测试连接命中实例 A

**前置**：§9.2；假定当前 RR 策略会先选 A（创建顺序 + 游标初始 0 → 选排序首位的 A）。

**步骤**：

```bash
RESP=$(curl -s -X POST "http://127.0.0.1:8091/api/v1/metadata/data-sources/$DS_ID/test" \
  -H "Authorization: Bearer $DATAGOV_TOKEN")

echo "$RESP" | jq -e '.success == true'
echo "$RESP" | jq -e '.via == "drift"'
echo "$RESP" | jq -e '.instance_id == "drift-A"'
echo "$RESP" | jq -e '.instance_name == "Drift-A"'
```

**验收**：
- `success=true`
- `via=drift`
- `instance_id=drift-A`
- `instance_name=Drift-A`

---

### §9.4 停 A 后自动切 B（HA 兜底）

**前置**：§9.3。

**步骤**：

```bash
# 1. 停 A
kill $DRIFT_A_PID
sleep 1
curl -sf http://127.0.0.1:8090/api/v1/system/status 2>/dev/null && { echo "FAIL: A still up"; exit 1; }

# 2. 触发测试连接，断言自动切到 B
RESP=$(curl -s -X POST "http://127.0.0.1:8091/api/v1/metadata/data-sources/$DS_ID/test" \
  -H "Authorization: Bearer $DATAGOV_TOKEN")

echo "$RESP" | jq -e '.success == true'
echo "$RESP" | jq -e '.instance_id == "drift-B"'

# 3. 校验 A 的 binding 状态变为 failed（探活）
sleep 6  # 等系统下一次探活周期
A_STATUS=$(curl -s "http://127.0.0.1:8091/api/v1/metadata/drift-instances/drift-A" \
  -H "Authorization: Bearer $DATAGOV_TOKEN" | jq -r '.status')
[ "$A_STATUS" = "down" ] || echo "WARN: A status=$A_STATUS (expected down after probe)"
```

**验收**：
- 测试连接仍 `success=true`
- `instance_id=drift-B`
- A 的 `status` 在探活周期后变为 `down`

**清理**：

```bash
# 重启 A，供后续 TC 使用
cd /data/drift && ./drift -config /tmp/drift-A/config.yaml &> /tmp/drift-A.log &
DRIFT_A_PID=$!
sleep 2
```

---

### §9.5 严格 RR 分布（precondition：plan_drift_load_balancing.md 已落地）

**前置**：§9.4 收尾完成（A 已恢复）；[plan_drift_load_balancing.md](./plan_drift_load_balancing.md) 实施完毕（注册表 + `round_robin` 策略 + 持久化游标）。

**步骤**：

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

echo "distribution: A=$a B=$B diff=$diff"
[ "$diff" -le 1 ] || { echo "FAIL: distribution too skewed (a=$a b=$b diff=$diff)"; exit 1; }
[ "$((a + b))" -eq "$N" ] || { echo "FAIL: total hits=$((a + b)) (expected $N)"; exit 1; }
echo "PASS: a=$a b=$b diff=$diff (≤1)"
```

**验收**：
- A、B 调用计数偏差 ≤ 1
- 命中总数 = N

**失败兜底**：在 plan_drift_load_balancing.md 落地前，本 TC 标 `xfail` 状态，不阻塞 CI 主流程。

---

### §9.6 secret_ref 跨实例一致性

**前置**：§9.2；mini-vault 写入了目标数据源密码。

**步骤**：

```bash
# 两实例各自从 vault 读 secret_ref 解析
A_PW=$(curl -sf -H "Authorization: Bearer drift_TOK_A" \
  "http://127.0.0.1:8090/api/v1/connections/$A_CONN_ID/test" | jq -r '.sample.password_hash // empty')
# 注：Drift 不直接返回明文；改验证"两实例能基于同一 secret_ref 成功连接目标库"

# 改为：两实例分别测连接，均成功即视为 secret_ref 一致
A_OK=$(curl -sf -H "Authorization: Bearer drift_TOK_A" \
  "http://127.0.0.1:8090/api/v1/connections/$A_CONN_ID/test" | jq -e '.success')
B_OK=$(curl -sf -H "Authorization: Bearer drift_TOK_B" \
  "http://127.0.0.1:8092/api/v1/connections/$B_CONN_ID/test" | jq -e '.success')

[ "$A_OK" = "true" ] || { echo "FAIL: A cannot resolve secret_ref"; exit 1; }
[ "$B_OK" = "true" ] || { echo "FAIL: B cannot resolve secret_ref"; exit 1; }

# 再校验 vault 侧 secret_ref 路径只有一份
VAULT_DUP=$(curl -sf -H "X-Vault-Token: $VAULT_TOKEN" \
  "$VAULT_ADDR/v1/secret/metadata/datagov/$DS_ID" | jq '.versions | length')
[ "$VAULT_DUP" = "1" ] || { echo "FAIL: secret has $VAULT_DUP versions (expected 1)"; exit 1; }
```

**验收**：
- 两实例都能成功测连接
- vault 中 secret 只有 1 个版本（无重复写入）

---

### §9.7 解绑一个实例后测试只走剩余实例

**前置**：§9.3。

**步骤**：

```bash
# 1. 解绑 B
curl -s -X DELETE "http://127.0.0.1:8091/api/v1/metadata/data-sources/$DS_ID/drift-bindings/drift-B" \
  -H "Authorization: Bearer $DATAGOV_TOKEN" | jq -e '.status == "ok"'

# 2. 校验 binding 表只剩 1 行
COUNT=$(curl -s "http://127.0.0.1:8091/api/v1/metadata/data-sources/$DS_ID/drift-bindings" \
  -H "Authorization: Bearer $DATAGOV_TOKEN" | jq '.bindings | length')
[ "$COUNT" -eq 1 ] || { echo "FAIL: bindings=$COUNT (expected 1)"; exit 1; }

# 3. 测试连接必须命中 A
for i in 1 2 3; do
    resp=$(curl -s -X POST "http://127.0.0.1:8091/api/v1/metadata/data-sources/$DS_ID/test" \
      -H "Authorization: Bearer $DATAGOV_TOKEN")
    echo "$resp" | jq -e '.instance_id == "drift-A"' || { echo "FAIL: hit not A on try $i"; exit 1; }
done
echo "PASS: 3/3 hits = drift-A"
```

**验收**：
- binding 表 1 行
- 3 次测试连接全部命中 A

---

### §9.8 联邦状态聚合（A 上 B 下）

**前置**：§9.1；先停 A。

**步骤**：

```bash
# 1. 停 A
kill $DRIFT_A_PID
sleep 6  # 等探活周期

# 2. 查联邦状态
RESP=$(curl -s "http://127.0.0.1:8091/api/v1/system/drift-status" \
  -H "Authorization: Bearer $DATAGOV_TOKEN")

echo "$RESP" | jq -e '.overallStatus == "some_down"'
echo "$RESP" | jq -e '.instances | length == 2'
echo "$RESP" | jq -e '[.instances[] | select(.id=="drift-A")][0].status == "down"'
echo "$RESP" | jq -e '[.instances[] | select(.id=="drift-B")][0].status == "up"'

# 3. 校验每实例连接数
A_CONN_COUNT=$(echo "$RESP" | jq '[.instances[] | select(.id=="drift-A")][0].connectionCount')
B_CONN_COUNT=$(echo "$RESP" | jq '[.instances[] | select(.id=="drift-B")][0].connectionCount')
echo "A=$A_CONN_COUNT B=$B_CONN_COUNT (B 应 ≥ 1)"
[ "$B_CONN_COUNT" -ge 1 ] || { echo "FAIL: B connectionCount=$B_CONN_COUNT"; exit 1; }
```

**验收**：
- `overallStatus=some_down`
- A.status=down, B.status=up
- B.connectionCount ≥ 1

**清理**：

```bash
cd /data/drift && ./drift -config /tmp/drift-A/config.yaml &> /tmp/drift-A.log &
DRIFT_A_PID=$!
sleep 2
```

---

## 4. 脚本骨架（汇总）

`scripts/e2e/drift-federation/` 目录建议布局：

```
scripts/e2e/drift-federation/
├── lib/
│   ├── common.sh          # 公共变量（端口/token/URL）
│   ├── start_drift.sh     # 拉起双实例
│   ├── stop_drift.sh      # 停实例（参数：a|b|both）
│   └── assert.sh          # 断言函数库
├── tc_01_start_two_instances.sh
├── tc_02_create_ds_two_instances.sh
├── tc_03_test_connection_hits_a.sh
├── tc_04_failover_to_b.sh
├── tc_05_round_robin_distribution.sh   # precondition: plan_drift_load_balancing.md
├── tc_06_secret_ref_shared.sh
├── tc_07_unbind_one_instance.sh
└── tc_08_aggregate_status.sh
```

Makefile 入口：

```makefile
.PHONY: e2e-drift-federation
e2e-drift-federation:
	bash scripts/e2e/drift-federation/run_all.sh
```

`run_all.sh`：

```bash
#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
. ./lib/common.sh
trap './lib/stop_drift.sh both' EXIT

./lib/start_drift.sh
./tc_01_start_two_instances.sh
./tc_02_create_ds_two_instances.sh
./tc_03_test_connection_hits_a.sh
./tc_04_failover_to_b.sh
./tc_05_round_robin_distribution.sh  # 在 plan_drift_load_balancing 未落地前内部 xfail 跳过
./tc_06_secret_ref_shared.sh
./tc_07_unbind_one_instance.sh
./tc_08_aggregate_status.sh

echo "ALL E2E PASSED"
```

---

## 5. 验收标准

| TC | 阻塞 | 关联到 plan_drift_load_balancing.md |
|---|---|---|
| §9.1 | 必过 | 否 |
| §9.2 | 必过 | 否 |
| §9.3 | 必过 | 否 |
| §9.4 | 必过 | 否 |
| §9.5 | **precondition** | **是**（落地前 xfail） |
| §9.6 | 必过 | 否 |
| §9.7 | 必过 | 否 |
| §9.8 | 必过 | 否 |

CI 集成：
- 主分支 push 触发 `make e2e-drift-federation`
- 任一必过 TC 失败 → 阻塞 PR 合入
- §9.5 单独看 xfail 状态，不阻塞主流程

---

## 6. 实施顺序与依赖

```
1. [Plan 2] plan_drift_load_balancing.md（P1）—— 实现 RR + 注册表
   ↓
2. [Plan 1] 本计划 e2e 落地（§9.1-§9.8）
   ↓
3. [Plan 3] plan_drift_supported_types_merge.md（P1）—— 可并行
   ↓
4. [Plan 4] plan_drift_envfilter_cleanup.md（P2）—— 收尾
```

**本计划独立可做的部分**（不依赖 plan_drift_load_balancing.md）：
- §9.1 / §9.2 / §9.3 / §9.4 / §9.6 / §9.7 / §9.8
- §9.5 必须等 plan_drift_load_balancing.md 落地；在此之前 §9.5 在 `run_all.sh` 中以 xfail 跳过

**数据契约前置**（不依赖 plan_drift_load_balancing.md）：
- §2.2 的 `TestConnectionResponse.instance_id` 字段需先实现（否则 §9.3 断言写不出来）
- 此项约 20 行 Go + 1 行 TS，可作为本计划的 mini-前置 PR 单独合入

---

## 7. 相关文档索引

| 文档 | 关系 |
|---|---|
| [plan_drift_federation.md](./plan_drift_federation.md) | 联邦架构设计；§9 行 6 登记本 E2E |
| [CONTRACT.md](./CONTRACT.md) | 跨项目契约；§3 §4 是共享 vault + handshake 的事实源 |
| [e2e_vault_test_spec.md](./e2e_vault_test_spec.md) | 单实例 E2E；本计划在文末追加 §9 |
| [plan_drift_load_balancing.md](./plan_drift_load_balancing.md) | RR 算法落地（§9.5 precondition） |
| [plan_drift_supported_types_merge.md](./plan_drift_supported_types_merge.md) | 跨实例类型合并（并行） |
| [plan_drift_envfilter_cleanup.md](./plan_drift_envfilter_cleanup.md) | envFilter 清理（收尾） |
| 本文档 | P0 E2E 设计稿 |

---

## 8. 变更记录

| 日期 | 版本 | 变更 |
|---|---|---|
| 2026-06-23 | v1 | 初稿（plan 阶段），8 个 TC 骨架 |
