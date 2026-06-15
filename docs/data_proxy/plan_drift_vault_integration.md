# Implementation Plan: Drift 对接 mini-vault (数据面接入)

> 基于 [CipherVault/HANDOFF.md](file:///D:/devops/CipherVault/HANDOFF.md) 与 [INTEGRATION.md](file:///D:/devops/CipherVault/INTEGRATION.md) 的实际 API 契约编写。

> [!NOTE]
> **文档归属**：本文档由 **DataGov 仓库** 维护，是 DataGov 团队对 **Drift 服务** 的契约需求规约
> （Drift 与 mini-vault 均为外部微服务，不在 DataGov 仓库内）。
> - **Drift 团队**：按本文档在 Drift 仓库实现（缓存、健康探活、配置项、secret 解析运行时）。
> - **DataGov 团队**：只需保证向 Drift 注册连接时下发 `credential_source=vault` + `secret_ref`，
>   详见 [plan_datagov_vault_integration.md](./plan_datagov_vault_integration.md) §6.4。
> - **CipherVault 团队**：维护 mini-vault 的 KV-v2 + 健康探活契约，见 [README.md](./README.md)。
>
> 三仓库的协作入口与启动顺序见 [README.md](./README.md)。

---

## 1. 目标与边界

| 维度 | 说明 |
|---|---|
| **目标** | Drift 代理不存储数据库明文密码。连接密码通过 `secret_ref` 从 mini-vault KV-v2 动态解析 |
| **密钥服务** | CipherVault / mini-vault，仅实现 KV-v2 读写 + 健康探活 |
| **认证方式** | 静态共享 Token，经 `X-Vault-Token` 头传递 |
| **作用域** | Drift 应用配置、连接管理、secret 解析引擎、依赖健康检查 |

> [!IMPORTANT]
> mini-vault **不支持**以下 Vault 行为（参考 HANDOFF.md §6）：
> - ❌ mount 类型发现 `GET /v1/sys/internal/ui/mounts/...`
> - ❌ Lease 续约/撤销 `/v1/sys/leases/*`
> - ❌ 多种 auth 方法（AppRole / userpass / AWS / K8s）— 仅静态 token
> - ❌ 动态 secret、Transit、Database 引擎 — 仅 KV-v2
> - ❌ seal/unseal — 始终 unsealed
>
> **Drift 的 Vault client 必须是"已知 data 路径直读"模式**（直接打 `/v1/secret/data/<path>`），
> 不能依赖 mount 发现或 lease 续约。这是唯一的兼容性风险点。

---

## 2. 环境变量配置

参考 [.env.drift.example](file:///D:/devops/CipherVault/.env.drift.example)：

```bash
# mini-vault 连接配置
DRIFT_VAULT_ADDR=http://127.0.0.1:8200
DRIFT_VAULT_TOKEN=x2era.com
```

> [!WARNING]
> **前置条件**：`DRIFT_VAULT_TOKEN` 必须出现在 CipherVault 启动时的
> `MINI_VAULT_TOKENS` 环境变量中，否则读取 secret 返回 403。三团队约定统一使用
> `x2era.com`（与 DataGov 的 `DATAGOV_VAULT_TOKEN` 同值）。轮换时同步更新三处，
> 详见 [README.md](./README.md) §Token 管理。

| 场景 | `DRIFT_VAULT_ADDR` |
|---|---|
| Drift 与 mini-vault 同机 | `http://127.0.0.1:8200` |
| Drift 在容器，mini-vault 在宿主 | `http://host.docker.internal:8200` |
| 同一 docker-compose | `http://mini-vault:8200`（service 名） |
| 跨网络 | `https://<host>:8200`（需 TLS） |

> [!WARNING]
> 容器里的 `127.0.0.1` 是容器自身，不是宿主机 — 这是最常见的连不上的原因。

---

## 3. Drift 应用配置

```yaml
secret_providers: [vault]
allow_plaintext_connection_passwords: false
```

- `secret_providers: [vault]` — 启用 Vault 作为密钥提供者
- `allow_plaintext_connection_passwords: false` — 强制密码必须走 `secret_ref` 解析，不能硬编码进连接串

---

## 4. `secret_ref` 格式与解析

### 4.1 格式规范

```
vault:{path}#{field}
```

| 元素 | 说明 |
|---|---|
| `vault:` | 固定前缀（注意：**无** `://` 双斜杠） |
| `{path}` | KV-v2 完整 data 路径，**必须包含 `secret/data/` 前缀** |
| `#` | 分隔符 |
| `{field}` | JSON data 中的字段名，通常为 `password` |

### 4.2 DataGov 下发的典型 secret_ref

```
vault:secret/data/datagov/ds-sample-postgresql#password
```

### 4.3 解析流程

```
输入: vault:secret/data/datagov/ds-sample-postgresql#password
  ↓
提取 path: secret/data/datagov/ds-sample-postgresql
提取 field: password
  ↓
HTTP: GET http://127.0.0.1:8200/v1/secret/data/datagov/ds-sample-postgresql
Header: X-Vault-Token: <DRIFT_VAULT_TOKEN>
  ↓
响应 JSON:
{
  "data": {
    "data": {"password": "真实密码", "username": "postgres"},
    "metadata": {"version": 1, ...}
  },
  "lease_duration": 0,
  "renewable": false
}
  ↓
取值: data.data.password → "真实密码"
回退: data.password（如果 data.data 不存在）
```

---

## 5. 连接创建 API 变更

### 5.1 接收 DataGov 下发的连接

当 DataGov 创建数据源并注册 Drift 连接时，Payload 结构变化：

```json
{
  "name": "datagov_ds-sample-postgresql",
  "db_type": "postgresql",
  "host": "10.40.64.101",
  "port": 5432,
  "database_name": "datagov_sample",
  "username": "postgres",
  "credential_source": "vault",
  "secret_ref": "vault:secret/data/datagov/ds-sample-postgresql#password"
}
```

| 字段 | 变化 |
|---|---|
| `password` | 当 `credential_source="vault"` 时**省略**或为空 |
| `credential_source` | 新增，值为 `"vault"` |
| `secret_ref` | 新增，vault 引用 URI |

### 5.2 向后兼容

- 若 `credential_source` 为空或 `"plaintext"`，继续接受 `password` 字段（过渡期）
- 当 `allow_plaintext_connection_passwords: false` 时，缺少 `secret_ref` 的明文密码请求应被拒绝

---

## 6. Secret 解析运行时流程

```mermaid
graph TD
    A[收到任务 / 测试连接请求] --> B{连接有 secret_ref?}
    B -- 否 --> C[使用本地存储的密码]
    B -- 是 --> D{本地缓存有效?}
    D -- 是 --> E[使用缓存密码]
    D -- 否 --> F["GET /v1/{path}<br/>X-Vault-Token: ..."]
    F --> G{响应状态码}
    G -- 200 --> H["解析 data.data.{field}"]
    H --> I[更新本地缓存]
    I --> E
    G -- 403 --> J[token 错误 → 报错]
    G -- 404 --> K[secret 未灌入 → 报错]
    G -- 网络异常 --> L[连接目标库失败]
    E --> M[建立数据库连接池]
```

### 6.1 缓存策略

由于 mini-vault **无 lease 机制**（`lease_duration: 0`, `renewable: false`），Drift 应自行管理缓存：

| 参数 | 建议值 | 说明 |
|---|---|---|
| 缓存 TTL | 5 分钟 | 密码更新后最多 5 分钟生效 |
| 失败重读 | 即时 | 数据库连接失败时，立即重新从 Vault 读取（可能密码已轮转） |
| 并发控制 | singleflight | 多个连接同时请求时只发一次 Vault 读取 |

> [!IMPORTANT]
> **不要**尝试 lease 续约（`/v1/sys/leases/renew`），mini-vault 不实现此接口，会返回 404。
> 按需重新读取即可。

---

## 7. 健康探活集成

Drift 应周期性调用健康探活：

```
GET http://127.0.0.1:8200/v1/sys/health
```

- **无需 Token**
- 200 → UP，包含 `{"initialized":true,"sealed":false,"standby":false,"version":"mini-vault-1.0"}`
- 非 200 或网络不通 → DOWN

Drift 的依赖状态上报：
```bash
curl -s <drift>/api/v1/system/dependencies | jq
# vault 依赖应显示 status=UP
```

---

## 8. 错误处理与状态码映射

| mini-vault 状态码 | 原因 | Drift 应如何处理 |
|---|---|---|
| 200 | 成功 | 解析 `data.data.<field>` |
| 400 | path 含非法字符 / `..` / 首尾斜杠 | 记录错误，拒绝该连接 |
| 403 | Token 不匹配或缺失 | 记录错误，上报 `DEPENDENCY_UNAVAILABLE` |
| 404 | path 不存在 / secret 未灌入 | 记录错误，上报配置问题 |

---

## 9. Acceptance Checklist（验收清单）

参考 [CipherVault README §Drift acceptance checklist](file:///D:/devops/CipherVault/README.md)：

| # | 检查项 | 验证方式 |
|---|---|---|
| 1 | mini-vault 运行且 seed 包含 `secret/data/datagov/ds-sample-postgresql` → `password` | `curl /v1/sys/health` → 200 |
| 2 | Drift 配置 `secret_providers:[vault]`, `allow_plaintext_connection_passwords:false` | 检查配置文件 |
| 3 | Drift 环境变量 `DRIFT_VAULT_ADDR` 和 `DRIFT_VAULT_TOKEN` 正确 | 检查 `.env` |
| 4 | DataGov 注册的连接包含 `secret_ref: vault:secret/data/datagov/ds-sample-postgresql#password` | 检查 Drift 连接详情 |
| 5 | Drift 能成功解析 `secret_ref` 并连接目标数据库 | 测试连接 → 成功 |
| 6 | `GET <drift>/api/v1/system/dependencies` → vault 依赖 `status=UP` | curl 验证 |
| 7 | `GET <drift>/api/v1/system/capabilities` → `production_blockers` 中 `L2_EXTERNAL_SECRET_PROVIDER_*` 消失 | curl 验证 |

---

## 10. 排错速查

| 现象 | 处理 |
|---|---|
| 读 secret 返回 403 | `DRIFT_VAULT_TOKEN` 与 mini-vault 的 `MINI_VAULT_TOKENS` 不一致（注意空格） |
| 返回 404 | `secret_ref` 路径拼错；必须含 `secret/data/`；或 secret 尚未灌入 |
| 健康探活失败 / vault 依赖 DOWN | Drift 进程所在网络到 `DRIFT_VAULT_ADDR` 不可达（检查容器网络） |
| 联调时报 lease / mount 相关 404 | mini-vault 不实现这些接口。Drift client 必须直读 data 路径，不能依赖 mount 发现 |
| TLS 握手失败 | 自签证书需 Drift 侧信任 CA 或 dev 跳过校验 |

---

## 11. 自检脚本

在对接 Drift 前，先用 CipherVault 自带的验证脚本确认 mini-vault 侧 100% 就绪：

```bash
VAULT_ADDR=http://127.0.0.1:8200 VAULT_TOKEN=x2era.com bash D:/devops/CipherVault/scripts/verify.sh
```

期望全部 `[PASS]`：

```
== mini-vault / Drift contract verification ==
  health  GET /v1/sys/health -> 200                         [PASS]
  health  initialized=true sealed=false                     [PASS]
  read    GET /v1/secret/data/drift/conn1 (good token) -> 200 [PASS]
  read    body has data.data.password (Drift's parse path)  [PASS]
  auth    read with wrong token -> 403                      [PASS]
  nf      read missing path -> 404                          [PASS]
  guard   invalid-char path -> 400                          [PASS]
== result: 7 passed, 0 failed ==
```

> **只要这步全过，mini-vault 这侧就 100% 就绪。** 后续问题一定出在 Drift 配置或网络。
