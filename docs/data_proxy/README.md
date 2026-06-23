# 数据密钥代理集成（DataGov × Drift × CipherVault）

本目录是 **DataGov / Drift / CipherVault(mini-vault)** 三个项目对接 **数据库密码密钥托管** 的协作入口。
三个项目依据本目录的文档并行开发，前提是遵守同一份契约。

> 跨项目契约的**单一事实源**是 [CONTRACT.md](./CONTRACT.md)（基于三仓库源码核验）。
> 历史文档曾引用 `CipherVault/HANDOFF.md`，**该文件不存在**；已统一改指 CONTRACT.md。

---

## 1. 目标一句话

数据库密码不再明文落库 / 明文在服务间传递。统一由 **mini-vault** 托管，三方通过 `secret_ref` 引用：

```
vault:secret/data/datagov/{dsID}#password
```

---

## 2. 三个项目的角色

| 项目 | 仓库位置 | 角色 | 对接文档 |
|---|---|---|---|
| **DataGov** | `/data/DataGov`（本仓库） | 控制面：管理数据源元数据，把密码写入 mini-vault，DB 只存 `secret_ref`；向 Drift 注册连接时下发 `secret_ref`；Drift 不可达时直连兜底 | [plan_datagov_vault_integration.md](./plan_datagov_vault_integration.md) |
| **Drift** | `/data/drift` | 数据面：代理执行 SQL / 测试连接，从 `secret_ref` 动态解析密码连目标库 | `/data/drift/docs/VAULT-INTEGRATION.md` |
| **CipherVault (mini-vault)** | `/data/CipherVault` | 密钥服务：最小化 Vault-KV-v2 兼容 shim，提供 `secret/data/*` 读写 + `/v1/sys/health` 探活 | `/data/CipherVault/INTEGRATION.md`、`README.md` |

> mini-vault **不是** HashiCorp Vault，仅实现 KV-v2 读写 + 健康探活，
> **不支持** AppRole / Lease 续约 / 动态凭证 / Transit / mount 发现 / seal-unseal。

---

## 3. 拓扑与密钥流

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

---

## 4. 契约单一事实源

所有跨项目约定以 [CONTRACT.md](./CONTRACT.md) 为最终事实源（基于三仓库源码核验）。关键锚点：

| 锚点 | 约定值 |
|---|---|
| secret_ref 格式 | `vault:{path}#{field}`（**无** `://`） |
| 路径前缀 | 必须含 `secret/data/` |
| 取值顺序 | `data.data.<field>` → 回退 `data.<field>` |
| 认证头 | `X-Vault-Token`，mini-vault 恒定时间比较 |
| 健康探活 | `GET /v1/sys/health`，**无需 token**，200=UP |
| Drift 连接字段 | 客户端只传 `secret_ref`，**不传 `credential_source`**（Drift 自动派生） |
| Drift 连接创建响应 | **201**，不回显 password/secret_ref 明文 |

> 改契约时，**先改 CONTRACT.md**，再同步三份落地文档。

---

## 5. 启动顺序（联调前）

```
1. CipherVault:  启动 mini-vault（MINI_VAULT_TOKENS=dev-token-please-change）
                 → 跑 scripts/verify.sh 全 [PASS]
2. DataGov:      配 DATAGOV_VAULT_*，启动后端（bash scripts/dev-up.sh backend）
                 → Bootstrap 自动灌种 ds-sample-postgresql
3. Drift:        配 DRIFT_VAULT_* + security.secret_providers:[vault]，启动
                 → /api/v1/system/dependencies 显示 vault=UP
4. 跑 e2e:       按 e2e_vault_test_spec.md §1 → §2 逐项验证
```

> mini-vault 必须最先启动；DataGov 的 Bootstrap 会写 secret，若 mini-vault 未起会降级为明文。

---

## 6. Token 管理

三方共享同一个静态 Token，本机联调值为 `dev-token-please-change`（来自 `/data/CipherVault/.env`）。该值必须同时出现在：

| 位置 | 变量 | 仓库 |
|---|---|---|
| CipherVault 启动 | `MINI_VAULT_TOKENS` | `/data/CipherVault` |
| DataGov `.env.local` | `DATAGOV_VAULT_TOKEN` | 本仓库 |
| Drift 环境变量 | `DRIFT_VAULT_TOKEN` | `/data/drift` |

**轮换流程**：详见 [CONTRACT.md](./CONTRACT.md) §3.1。

> [!CAUTION]
> Token 值**不要提交到 git**。文档里的 `dev-token-please-change` 仅作本机联调示例，
> 生产环境必须用强随机值（`openssl rand -hex 32`）并通过环境变量注入。

---

## 7. 文档清单

| 文件 | 维护方 | 读者 |
|---|---|---|
| **CONTRACT.md** | 三方共识（DataGov 仓库托管） | 三团队（事实源） |
| [README.md](./README.md)（本文件） | DataGov | 三团队 |
| [plan_datagov_vault_integration.md](./plan_datagov_vault_integration.md) | DataGov | DataGov 团队 |
| [e2e_vault_test_spec.md](./e2e_vault_test_spec.md) | DataGov | 三团队联调 |
| `/data/drift/docs/VAULT-INTEGRATION.md` | Drift | Drift 团队 |
| `/data/CipherVault/INTEGRATION.md`、`README.md` | CipherVault | 三团队 |

---

## 8. 常见对齐问题

| 现象 | 根因 | 解决 |
|---|---|---|
| 三方都实现了，但测试连接失败 | Token 三处不一致 | 按 §6 核对三处变量值（实例值 `dev-token-please-change`） |
| DataGov 写 vault 成功，Drift 读 404 | secret 路径前缀不一致 | DataGov 用 `secret/data/datagov/{dsID}`，Drift 接收的 `secret_ref` 原样使用，不改前缀 |
| Drift 报 `unsupported secret_ref provider` | secret_ref 写成 `vault://` | 改为 `vault:`（无 `//`），见 CONTRACT.md §2.1 |
| Drift 报连接字段错误 | DataGov 下发了 `credential_source` 字段 | Drift 不接受该字段，只下发 `secret_ref`，见 CONTRACT.md §6 |
| 报 lease / mount 相关 404 | Drift 误用 Vault SDK 调 mount 发现 / lease 续约 | mini-vault 不实现这些接口，必须直读 data 路径 |
| 容器里 Drift 连不上 mini-vault | `127.0.0.1` 指向容器自身 | 改用 `host.docker.internal:8200` 或 compose service 名 |
| DataGov 直连读到旧密码 | 直连通道不缓存，每次读 vault | 检查 mini-vault 里 secret 是否已更新 |
| Drift dependencies 不显示 vault | `secret_providers` 未含 vault | 见 Drift VAULT-INTEGRATION.md §5.1，启用 vault 后才出现 |
