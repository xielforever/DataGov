---
slug: drift-vault-hardening
status: awaiting-approval
intent: clear
pending-action: write .omo/plans/drift-vault-hardening.md
approach: 分三阶段推进 D1(加密+加固) → D2(Token Broker) → D3(代理连接)，每阶段独立验证，无交叉依赖
---

# Draft: drift-vault-hardening

## Components (topology ledger)

| id | outcome | status | evidence path |
|----|---------|--------|---------------|
| D1-a | secret_ref AES-256-GCM 加密落库 | active | .omo/evidence/d1a-encrypt-ref-* |
| D1-b | vault/client.go HTTP 重试+连接池 | active | .omo/evidence/d1b-vault-retry-* |
| D1-c | 凭据访问审计日志 | active | .omo/evidence/d1c-audit-* |
| D2-a | tokenbroker 模块：签发+验证 JWT | active | .omo/evidence/d2a-broker-* |
| D2-b | Drift 客户端改用 Broker token | active | .omo/evidence/d2b-drift-token-* |
| D2-c | Vault 客户端改用 Broker token | active | .omo/evidence/d2c-vault-token-* |
| D2-d | 配置迁移：env 中移除静态 token | deferred | 迁移后清理 |
| D3-a | sync_service 直连 DB 替代 Drift ListTables | active | .omo/evidence/d3a-direct-sync-* |
| D3-b | CreateDataSource 旁路 Drift 注册（可选 vault 路径） | active | .omo/evidence/d3b-bypass-register-* |

## Open assumptions (announced defaults)

| assumption | adopted default | rationale | reversible? |
|-----------|----------------|-----------|-------------|
| 加密密钥来源 | DATAGOV_CREDENTIAL_MASTER_KEY 环境变量（32 字节 hex） | 避免引入 KMS 依赖，适合当前部署规模 | 是 — 可迁移到 KMS |
| JWT 算法 | HMAC-SHA256 (HS256) | 对称签名，无需 PKI 基础设施 | 是 — 可升级到 ES256 |
| Token TTL | 15 分钟 | 业界标准短期令牌窗口 | 是 — 可配置 |
| 代理连接范围 | 仅元数据同步路径（ListTables/GetTableColumns），不覆盖脚本执行 | Drift 是外部组件不可修改 | 否 — 架构限制 |

## Findings (cited — path:lines)

- vault/client.go 191 行纯 net/http，无重试、无连接池、ReadSecret 用 fmt.Sprintf("%v", val) 脆弱类型转换 — 见 backup/internal/platform/vault/client.go:110-162
- data_source_credentials.credential_type 有两种值：'vault'（secret_ref 存 vault 路径）和 'plaintext'（password_ciphertext 存明文密码）— 见 migrations/000009_vault_credential_integration.sql
- dpsertDataSource() vault 模式写入顺序：vault HTTP call → DB INSERT（非事务），vault 成功+DB 失败=孤儿凭据 — 见 datasource.go:1334-1429
- registerWithDrift() 在 vault 模式下发 secret_ref 而非明文密码 — 见 datasource.go:388-409
- Drift 实例 token 明文存储于 drift_instances 表 — 见 instancesByIDs():452-469
- sync_service 完全依赖 Drift ListTables/GetTableColumns — 无法绕过 Drift 单独工作 — 见 sync_service.go:53-117
- config.go VaultConfig/DriftConfig 全部使用静态 token 配置 — 见 config.go:75-95

## Decisions (with rationale)

1. **不升级 HashiCorp Vault SDK** — mini-vault (CipherVault) 是定制 KV-v2 实现，不兼容官方 SDK。加固方向改为：给手写客户端加重试+连接池
2. **D3 仅覆盖元数据同步** — Drift 外部不可修改，脚本执行/数据共享路径无法代理。同步路径占凭据使用量的主要部分（每次同步都需读取凭据连接 DB），覆盖此路径即可消除主要风险
3. **Token Broker 独立于 auth 系统** — 不耦合用户认证 token，是独立的服务间身份层

## Scope IN

- D1: secret_ref AES-256-GCM 加密 + vault 客户端重试+连接池 + 凭据访问审计日志
- D2: tokenbroker 新模块（签发/验证/轮换）+ Drift/Vault 客户端适配 + 配置迁移
- D3: sync_service 直连 DB + CreateDataSource 可旁路 Drift 注册（新建 proxy 模式数据源）

## Scope OUT (Must NOT have)

- 不修改 Drift 外部组件
- 不升级到 HashiCorp Vault SDK（mini-vault 不兼容）
- 不改动 credential_type='plaintext' 遗留模式
- 不改动脚本执行/数据共享路径（仍走 Drift）
- 不引入 SPIFFE/OIDC（这是 D4 远期方向）
- 不修改前端代码
- 不修改已有 migration 文件（新建 migration 000017）

## Open questions

无 — scope 和默认决策已通过 user question 确认。

## Approval gate

status: awaiting-approval
pending-action: write .omo/plans/drift-vault-hardening.md
