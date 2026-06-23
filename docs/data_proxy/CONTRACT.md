# 三方契约事实源（DataGov × Drift × CipherVault）

> **本文件是三个项目对接「数据库密钥托管」的单一事实源（Single Source of Truth）。**
> 所有跨项目约定以此为准。任何一方改动需先改本文件，再同步各自落地文档。
>
> 本文每条契约均经三个仓库源码核验，标注 `仓库:文件:行号` 佐证。
> 最后核验日期：2026-06-16（补充联邦章节 §0.1/§4.1，详见 `plan_drift_federation.md`）。

---

## 0. 为什么有这份文件

历史文档反复引用 `CipherVault/HANDOFF.md` 作为事实源，**但该文件不存在**（CipherVault 仓库只有 `INTEGRATION.md` 与 `README.md`）。同时 DataGov 代笔的 Drift 对接文档与 Drift 实际源码多处冲突。本文件基于三个仓库的**真实源码**重建契约真相，替代那个不存在的 HANDOFF.md。

三个仓库（本机 Linux 路径）：

| 项目 | 仓库路径 | 角色 |
|---|---|---|
| **DataGov** | `/data/DataGov` | 控制面：管理数据源元数据，把密码写入 mini-vault，本地只存 `secret_ref`；向 Drift 注册连接时下发 `secret_ref` |
| **Drift** | `/data/drift` | 数据面：代理执行 SQL / 测试连接，从 `secret_ref` 动态解析密码连目标库 |
| **CipherVault (mini-vault)** | `/data/CipherVault` | 密钥服务：最小化 Vault-KV-v2 兼容 shim，提供 `secret/data/*` 读写 + `/v1/sys/health` 探活 |

> mini-vault **不是** HashiCorp Vault。仅实现 KV-v2 读写 + 健康探活，**不支持** AppRole / K8s 认证 / Lease 续约 / 动态凭证 / Transit / mount 发现 / seal-unseal。

### 0.1 联邦拓扑（多环境/多地域）

Drift 设计为**便于部署到任何环境**：一个 Drift 实例负责连接它所在环境/网络内可达的数据库，可分别部署到 dev、prd、国内云、国外云，各实例**独立存储**（各自 PG/SQLite），最终与 DataGov 控制面联通。DataGov 作为唯一控制面，持有全量数据源元数据 + Drift 实例注册表，按实例 tags（env/region/cloud）路由。

关键约定（详见 `plan_drift_federation.md`）：
- **Drift 实例独立**：每实例独立存储，连接/任务状态不跨实例共享。`CreateConnection` 只写本地存储（`drift/internal/metadata/connection_repo.go`）。
- **共享中心 mini-vault**：所有 Drift 实例 + DataGov 共用**一个**中心 CipherVault（本文件 §3-§5）。因 Drift 本就需要与 DataGov 通讯，网络天然通，跨网络回拉中心 vault 不构成问题。
- **secret_ref 全局命名空间**：`vault:secret/data/datagov/{dsID}` 在联邦下**不变**——所有实例读同一个中心 vault（§5）。
- **每实例独立 token**：DataGov 的 `drift_instances` 表为每个 Drift 实例存独立 token（`drift_instances.token`），各实例用自己的 service account token。

> 单实例部署（本机联调）是联邦的特例：一个 Drift 实例 + 一个 mini-vault，本文件 §1-§6 的单实例描述在联邦下仍然成立，只是 Drift 与 vault 从"一个"扩展到"中心 vault + 多 Drift 实例"。

---

## 1. mini-vault HTTP 契约（CipherVault 侧）

> 事实源：`CipherVault/internal/server/server.go`。下列行为均已实测。

### 1.1 端点

| 方法 | 路径 | 鉴权 | 成功状态码 | 说明 |
|---|---|---|---|---|
| `GET` | `/v1/sys/health` | **无需 token** | **200**（恒） | 健康探活，返回 `{initialized, sealed, standby, version}`（`server.go:53-60`） |
| `GET` | `/v1/secret/data/{path...}` | `X-Vault-Token` | **200** | KV-v2 读，404=不存在（`server.go:67-86`） |
| `POST` | `/v1/secret/data/{path...}` | `X-Vault-Token` | **200**（非 204） | KV-v2 写，合并语义保留旧字段（`server.go:91-123`） |
| `DELETE` | `/v1/secret/data/{path...}` | `X-Vault-Token` | **200**；不存在返 **404** | KV-v2 删（`server.go:126-144`） |

> **写/删同样需要 token**：`GET/POST/DELETE` 的 secret 端点都挂在 `s.auth(...)` 中间件下（`server.go:45-47`），token 缺失/错误统一返回 **403**。

### 1.2 token 校验

- 头名 `X-Vault-Token`，**恒定时间比较**（`crypto/subtle.ConstantTimeCompare`，`server.go:147-164`）。
- 接受的 token 集合 = CipherVault 启动时 `MINI_VAULT_TOKENS`（逗号分隔可多个，`CipherVault/.env.example`）。

### 1.3 路径校验（`ValidatePath`，`server.go:183-197`）

下列情况返回 **400**：

- 含 `..`（防遍历）
- 首尾带 `/`
- 含 `[a-zA-Z0-9_/.-]` 以外字符（空格、中文等）

合法字符集：字母、数字、`_`、`/`、`.`、`-`。**`/` 在路径中间是允许的**。

### 1.4 响应体形状

**读响应**（`server.go:77-85`）：

```json
{
  "lease_id": "",
  "lease_duration": 0,
  "renewable": false,
  "data": {
    "data":     { "password": "...", "username": "..." },
    "metadata": { "version": 1, "created_time": "...", "updated_time": "..." }
  }
}
```

**取值顺序**（三方一致）：先取 `data.data.<field>`，拿不到回退 `data.<field>`。
- CipherVault 写入时即产出 `data.data`（KV-v2）。
- Drift `vaultFieldValue` 同时认两层数据数据（KV-v2 `data.data.field` 与 KV-v1 `data.field`，`drift/internal/api/db_open.go:120-132`）。

**写响应**（`server.go:115-122`）：返回 `{data:{created_time, deletion_time:"", destroyed:false, version}}`，状态 200。

### 1.5 错误体

统一 Vault 风格：`{"errors":["<msg>"], "request_id":"..."}`（`server.go:213-215`）。

---

## 2. `secret_ref` 格式（三方共用）

```
vault:{path}#{field}
```

| 元素 | 约定 |
|---|---|
| `vault:` | 固定前缀。**注意：无 `://` 双斜杠** |
| `{path}` | KV-v2 完整 data 路径，**必须包含 `secret/data/` 前缀** |
| `#` | 分隔符 |
| `{field}` | JSON data 中的字段名，通常 `password` |

**典型值**（DataGov 下发）：

```
vault:secret/data/datagov/ds-sample-postgresql#password
```

### 2.1 为什么必须 `vault:` 而非 `vault://`

Drift 的 `SecretRefProvider` 靠前缀 `"vault:"` 判定 provider（`drift/internal/model/connection.go:216-225`）。写成 `vault://...` 会被识别为**未知 provider**，在 `ValidateSecretRef` 返回 "unsupported secret_ref provider; supported providers: env, vault"（`connection.go:211-213`）。

> ⚠️ Drift 自己的历史文档 `PRODUCTION-CHECKLIST.md` 和 `GOAL-L2.md` 部分示例误写成 `vault://`，**以源码为准，统一用 `vault:`**。

### 2.2 Drift 的字段级校验（`connection.go:198-210`）

- path 与 field 都非空
- path 长度 ≤ 512，field 长度 ≤ 128
- path 不得含 `\x00\r\n`（**允许 `/`**）
- field 不得含 `\x00\r\n/.`（**禁 `/` 和 `.`**）

---

## 3. 三方变量对应表

token 三处必须**同值**（mini-vault 接受集合 ⊇ 此值）：

| 位置 | 变量 | 仓库 |
|---|---|---|
| CipherVault 启动 | `MINI_VAULT_TOKENS`（逗号分隔多个） | `/data/CipherVault/.env` |
| DataGov | `DATAGOV_VAULT_TOKEN` | `/data/DataGov/.env.local` |
| Drift | `DRIFT_VAULT_TOKEN`（纯 env，不入 config 结构体） | Drift 进程环境 |

> **联邦下（§0.1）**：`MINI_VAULT_TOKENS` 配置为逗号分隔的**多 token 集合**——DataGov 一个 + 每个 Drift 实例各自一个（每实例独立 token）。DataGov 的 `drift_instances.token` 表为每个 Drift 实例存其专用 token；各 Drift 进程的 `DRIFT_VAULT_TOKEN` 指各自 token。中心 vault 的 `MINI_VAULT_TOKENS` 必须 ⊇ 所有这些 token。

addr 对应：

| 消费方 | 变量 | 指向 |
|---|---|---|
| DataGov | `DATAGOV_VAULT_ADDR` | mini-vault |
| Drift | `DRIFT_VAULT_ADDR`（纯 env） | mini-vault |

> **联邦下（§0.1）**：所有 Drift 实例的 `DRIFT_VAULT_ADDR` 指向**同一个**中心 CipherVault 地址（跨环境/跨云网络可达，建议 TLS + 内部 DNS/VIP）。这是"共享中心 vault"模型的核心——单点写入、全局 secret_ref 命名空间不变。

### 3.1 token 轮换流程

1. 生成新 token：`openssl rand -hex 32`
2. 改 CipherVault `MINI_VAULT_TOKENS` → 重启 mini-vault
3. 同步 DataGov `DATAGOV_VAULT_TOKEN`、Drift `DRIFT_VAULT_TOKEN`
4. 重启 DataGov、Drift
5. 旧 token 读取将返回 403

> **联邦下**：轮换某 Drift 实例的 token 时，只需更新该实例的 `DRIFT_VAULT_TOKEN` + DataGov `drift_instances.token`（对应行）+ 中心 vault `MINI_VAULT_TOKENS`（替换该实例旧 token）。各实例 token 相互独立，不影响其他实例。

> [!CAUTION]
> token 值**不要提交到 git**。本文件及各落地文档里的实例值仅作本机联调用，生产环境必须用强随机值并通过环境变量注入。

---

## 4. 实例环境快照（本机联调值）

> 以下为 2026-06-15 实测的本机运行值。**仅联调用，生产环境务必替换。**

| 项 | 实测值 | 来源 |
|---|---|---|
| mini-vault 监听 | `0.0.0.0:8200` | `CipherVault/.env` `MINI_VAULT_ADDR` |
| mini-vault token | `dev-token-please-change` | `CipherVault/.env` `MINI_VAULT_TOKENS` |
| Drift API | `0.0.0.0:8090` | `drift/config.yaml` `server.addr` |
| Drift Web | `0.0.0.0:8081` | `drift/config.yaml` `server.web_addr` |
| DataGov API | `0.0.0.0:8091` | `DataGov/.env.local` `DATAGOV_API_PORT`（8080 被无关服务占用） |
| DataGov 前端 | `0.0.0.0:5174` | vite dev server |
| mini-vault seed | 仅 `secret/data/drift/conn1` | `CipherVault/secrets.json`（无 DataGov secret，由 DataGov Bootstrap 灌入） |
| Drift 当前 secret_providers | `["env"]`（vault 未启用） | `drift/config.yaml` 默认值；启用 vault 见 Drift VAULT-INTEGRATION.md |

> DataGov API 用 8091 而非文档历史值的 8080，是因为本机 8080 被无关的 `/opt/lineage/bge/server.py` 长期占用。前后端通过 `VITE_BACKEND_TARGET` 同步。

### 4.1 联邦部署形态（生产参考）

本机联调为单实例特例。生产联邦部署示意：

```
                 DataGov 控制面（唯一）
            持有全量数据源 + drift_instances 注册表
                         │
     ┌─────────────┬─────┴──────┬──────────────┐
     ▼             ▼            ▼              ▼
 dev-Drift     prd-Drift    国内云-Drift    国外云-Drift
(独立存储)    (独立存储)    (独立存储)      (独立存储)

     ┌─────────────────────────────────────────┐
     │  共享中心 CipherVault（DataGov + 所有 Drift 共用）  │
     │  secret_ref 全局命名空间，单点写入            │
     └─────────────────────────────────────────┘
```

- 中心 vault 需 TLS（`MINI_VAULT_TLS=true`）+ 加密落盘（`MINI_VAULT_MASTER_KEY`），跨网络可达。
- 中心 vault 单进程、无 HA（README out-of-scope），是 SPOF——需运维备份 `secrets.json`。
- 每个 Drift 实例的 endpoint/token/tags 存于 DataGov `drift_instances` 表（tags jsonb：env/region/cloud）。

---

## 5. 三方数据流

```
              ┌─────────────────────┐   写 secret (X-Vault-Token)
              │  DataGov API :8091  │ ────────────────────────────┐
              │  (控制面)            │                              ▼
              └──────────┬──────────┘               ┌─────────────────────┐
                         │ 注册连接(secret_ref)        │  mini-vault :8200   │
                         ▼                            │  (CipherVault)      │
              ┌─────────────────────┐  读 secret      │  KV-v2 shim         │
              │  Drift API :8090    │ ───────────────▶│                     │
              │  (数据面)            │                 └─────────────────────┘
              └──────────┬──────────┘
                         │ 代理通道
                         ▼
                   ┌──────────┐
                   │ 目标数据库 │  ◀── DataGov 直连兜底（Drift 不可达时）
                   └──────────┘
```

1. **DataGov 创建/更新数据源**：把密码 `POST /v1/secret/data/datagov/{dsID}` 写入 mini-vault，本地 `data_source_credentials` 只存 `secret_ref`。
2. **DataGov 向 Drift 注册连接**：`POST /api/v1/connections` 下发 `secret_ref`（**不下发明文密码**，也**不下发 `credential_source` 字段**——见 §6）。
3. **Drift 执行任务/测试连接**：凭 `secret_ref` 从 mini-vault 读密码，连目标库。
4. **DataGov 直连兜底**：Drift 不可达时，DataGov 自己从 mini-vault 读密码直连。

> **联邦下（§0.1）**：step 2 改为"DataGov 向**用户选中的多个 Drift 实例**分别注册连接"（多对多绑定，冗余 + 负载均衡，见 `plan_drift_federation.md` §3）；step 3 各实例凭**同一个全局 secret_ref** 读**同一个中心 vault**——secret_ref 命名空间不变，密码单点写入、无需跨实例同步。

---

## 6. 关键澄清：Drift 连接创建不含 `credential_source` 字段

> 历史文档（DataGov 代笔）声称向 Drift 注册连接时要下发 `credential_source: "vault"`。**这是错的。**

Drift 连接创建 `POST /api/v1/connections`（`drift/internal/api/server.go:443`，protected 组）：

- 请求体即 `model.Connection` 结构体（`drift/internal/model/connection.go:28-45`）
- **`credential_source` 是 `db:"-"` 的派生展示字段**，不入库、不接受客户端传入，由 `NormalizeCredentialMetadata` 根据 `secret_ref`/`password` 自动算出（`connection.go:131-145`）
- 客户端只需提供 `secret_ref`（或 `password`），**二者互斥**（`connection.go:154-156`，`connection_handler.go:29-32`）
- 成功响应 **201**，响应体经 `MaskSecrets()` 处理，**不回显 password / secret_ref 明文**，只返回 `secret_ref_configured: true/false` 和派生的 `credential_source`（`connection_handler.go:62-80`）

**DataGov 正确的下发方式**：

```json
{
  "name": "datagov_ds-sample-postgresql",
  "db_type": "postgresql",
  "host": "10.40.64.101",
  "port": 5432,
  "database_name": "datagov_sample",
  "username": "postgres",
  "secret_ref": "vault:secret/data/datagov/ds-sample-postgresql#password",
  "credential_purpose": "migration"
}
```

（不传 `password`，不传 `credential_source`。）

### 6.1 Drift 连接创建鉴权

- 头：`Authorization: Bearer drift_<base64url>`（token 格式 `drift_` + base64url(32B)，`drift/internal/pkg/auth/auth.go:17-23`）
- scope：`connections:write`（或通配 `*`）（`drift/internal/model/public.go:17`，路由 scope 见 `public_middleware.go:336-353`）
- **不需要 `Idempotency-Key`**（连接创建不在幂等键路由表，`public_middleware.go:420-476`）
- token 签发：`cmd/driftctl -name <sa> -role datagov_service`（该 role 默认含 `connections:write`，`auth.go:79-108`）

---

## 7. 契约变更流程

1. **先改本文件**（CONTRACT.md）。
2. 三方各自落地文档同步：
   - DataGov：`docs/data_proxy/plan_datagov_vault_integration.md`
   - Drift：`docs/VAULT-INTEGRATION.md`
   - CipherVault：`INTEGRATION.md`（若涉及 mini-vault 行为变化）
3. E2E 验收文档 `docs/data_proxy/e2e_vault_test_spec.md` 跟随更新。
4. 任何与源码冲突的描述，**以源码为准**并修正文档。

---

## 8. 相关文档索引

| 文档 | 仓库 | 维护方 |
|---|---|---|
| **CONTRACT.md（本文件）** | DataGov | 三方共识 |
| [plan_drift_federation.md](./plan_drift_federation.md) | DataGov | DataGov（联邦架构设计） |
| [plan_datagov_vault_integration.md](./plan_datagov_vault_integration.md) | DataGov | DataGov |
| [e2e_vault_test_spec.md](./e2e_vault_test_spec.md) | DataGov | 三方联调 |
| `docs/VAULT-INTEGRATION.md` | Drift | Drift |
| `INTEGRATION.md`、`README.md` | CipherVault | CipherVault |
