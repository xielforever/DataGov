# drift-vault-hardening - Work Plan

## TL;DR (For humans)

**What you'll get:** 三阶段凭据安全加固 — (D1) 数据库中的 secret_ref 会被 AES 加密，vault 客户端不再裸奔无重试；(D2) 一个 Token Broker 服务自动签发 15 分钟有效的 JWT，替代现在写死在配置文件里的静态 token；(D3) 元数据同步时 DataGov 直连数据库查表结构，密码不再经过 Drift 中转。

**Why this approach:** 三个缺口（明文 secret_ref、共享静态 token、密码经 Drift 传输）修复难度从低到高排列，D1 独立可验证，D2 消除核心风险，D3 解决最后一公里。每阶段互不阻塞，可独立上线。

**What it will NOT do:** 不修改 Drift 本身，不改前端，不改脚本执行路径（仍走 Drift 计算面），不引入 SPIFFE/OIDC（那属于远期 D4）。

**Effort:** Large — ~15 todos across 3 phases
**Risk:** Medium — vault/drift 客户端在关键数据路径上，需 careful migration + 回滚方案
**Decisions to sanity-check:** (1) secret_ref 加密用 AES-256-GCM 本地密钥 vs KMS, (2) Token Broker HMAC-SHA256 vs ES256, (3) D3 仅覆盖元数据同步

Your next move: approve, or request a high-accuracy review. Full execution detail follows below.

---

> TL;DR (machine): Large effort / Medium risk — 3-phase Go backend hardening: encrypt secret_ref at rest, add Token Broker with 15min JWT, proxy metadata sync to bypass Drift. ~15 todos, backend only.

## Scope

### Must have

- D1: secret_ref AES-256-GCM 加密落库 (data_source_credentials.secret_ref)
- D1: vault/client.go HTTP 重试 (指数退避) + 连接池 (keep-alive)
- D1: getCredential() 审计日志 (每次 vault 读操作记录 dsID + timestamp)
- D2: internal/platform/tokenbroker/ 模块 (HMAC-SHA256 JWT, Sign/Verify/Refresh)
- D2: Drift 客户端 token 获取路径改为从 Broker 签发 (而非静态 token)
- D2: Vault 客户端 token 获取路径改为从 Broker 签发
- D2: 配置新增 DATAGOV_TOKEN_BROKER_SECRET / DATAGOV_TOKEN_BROKER_TTL
- D3: sync_service 直连 PG DB (pgx) 替代 driftClient.ListTables/GetTableColumns
- D3: CreateDataSource 支持 proxy 模式 (创建时不传凭据给 Drift)
- D3: 新增 DATAGOV_DRIFT_PROXY_MODE 开关 (默认 false，保持向后兼容)

### Must NOT have (guardrails, anti-slop, scope boundaries)

- ❌ 不修改 Drift 外部组件
- ❌ 不修改前端代码
- ❌ 不引入 SPIFFE/OIDC (D4 远期)
- ❌ 不改脚本执行/数据共享路径
- ❌ 不升级 HashiCorp Vault SDK
- ❌ 不改 credential_type='plaintext' 遗留模式的数据
- ❌ 不修改已有 migration (新建 000019_drift_vault_hardening.sql)
- ❌ 不改动已有 .env.local 的 DATAGOV_VAULT_TOKEN / DATAGOV_DRIFT_TOKEN (D2 阶段添加而非删除，保留降级回退路径)

## Verification strategy

- Test decision: tests-after (Go 标准 testing + httptest)
- Evidence: .omo/evidence/task-<N>-drift-vault-hardening.txt + .omo/evidence/task-<N>-drift-vault-hardening-curl.txt (HTTP 验证)
- Build gate: `go build ./...` + `go vet ./...`
- Integration gate: backend 重启后 health check + 现有功能回归 curl (数据源列表/创建/同步)

## Execution strategy

### Parallel execution waves

| Wave | Todos    | Description                        | Parallel?              |
| ---- | -------- | ---------------------------------- | ---------------------- |
| W1   | 1,2,3    | D1: 加密 + Vault 加固              | 1←2←3 顺序(有代码重叠) |
| W2   | 4,5,6    | D2: Token Broker 模块 + 客户端适配 | 4→5,6(5/6 依赖 4)      |
| W3   | 7,8,9    | D3: 代理连接 + 旁路注册            | 7→8,9(8/9 依赖 7)      |
| W4   | 10,11,12 | E2E 集成验证                       | 全部并行               |
| W5   | F1-F4    | 最终验证波                         | 全部并行               |

### Dependency matrix

| Todo | Depends on | Blocks | Can parallelize with |
| ---- | ---------- | ------ | -------------------- |
| 1    | —          | 2,3    | —                    |
| 2    | 1          | 3      | —                    |
| 3    | 1,2        | —      | —                    |
| 4    | —          | 5,6    | 1,2,3                |
| 5    | 4          | 6      | —                    |
| 6    | 4,5        | —      | —                    |
| 7    | —          | 8,9    | 4,5,6                |
| 8    | 7          | 9      | —                    |
| 9    | 7,8        | —      | —                    |
| 10   | 1-9        | —      | —                    |
| 11   | 1-9        | —      | —                    |
| 12   | 1-9        | —      | —                    |

## Todos

> Implementation + Test = ONE todo. Never separate.

- [ ] 1. **secret_ref AES-256-GCM 加密落库**
     What to do / Must NOT do:
  - `backend/internal/platform/crypto/aesgcm.go`: 新增 Encrypt(key, plaintext) / Decrypt(key, ciphertext) 函数。使用 AES-256-GCM, nonce 为 12 字节随机数 + ciphertext 前缀, key 来自 `DATAGOV_CREDENTIAL_MASTER_KEY` (32 字节 hex)。
  - `backend/internal/platform/config/config.go`: 新增 `CredentialMasterKey string` 字段, 从 `DATAGOV_CREDENTIAL_MASTER_KEY` env 读取。
  - `backend/internal/modules/metadata/datasource.go`: 修改 upsertDataSource() — vault 模式下写入 secret_ref 前调用 Encrypt(), secret_ref 格式变为 `enc:<base64-ciphertext>`。修改 getCredential() — 读取 secret_ref 后检测 `enc:` 前缀, 有则解密后传给 vaultClient.ReadSecret()。
  - 新建 migration `backend/migrations/000019_drift_vault_hardening.sql`: UPDATE `data_source_credentials SET secret_ref = 'enc:' || ...` 对现有 vault-mode 记录加密。
  - Must NOT: 不改 secret_ref 列类型, 不改数据源表结构, 不改 credential_type 逻辑。
  - Must NOT: 不加密非 vault 模式记录 (credential_type='plaintext' 保持原样)。

  Parallelization: Wave 1 | Blocked by: — | Blocks: 2,3
  References: datasource.go:1388-1421 (upsert 凭据写入), datasource.go:1431-1469 (getCredential 回读), config.go:75-79 (VaultConfig)
  Acceptance criteria:
  - `go build ./...` passes
  - `DATAGOV_CREDENTIAL_MASTER_KEY=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef` + backend 启动后:
    - 创建新数据源 → DB 查询 secret_ref 以 `enc:` 开头 (非明文 `vault:...`)
    - getCredential 能正确解密并返回原始 secret_ref
    - 未设置 `DATAGOV_CREDENTIAL_MASTER_KEY` 时, 行为不变 (enc: 前缀检测不匹配则原始值透传)
      QA scenarios:
  - Happy: 创建数据源 → 检查 DB secret_ref 前缀 `enc:` → 重新 getCredential 返回正确 secret_ref
  - Failure: 设置错误 KEY → 启动时报错 → `go vet ./...` 捕获
  - Evidence: .omo/evidence/task-1-drift-vault-hardening.txt
    Commit: Y | feat: 🔒 secret_ref AES-256-GCM 加密落库 + vault 客户端加固

- [ ] 2. **vault/client.go HTTP 重试 + 连接池**
     What to do / Must NOT do:
  - `backend/internal/platform/vault/client.go`:
    - `httpClient`: 从 `http.Client{Timeout:10s}` 改为使用 `http.Transport` 配置: `MaxIdleConns=10`, `MaxIdleConnsPerHost=5`, `IdleConnTimeout=30s`, `DisableCompression=false`。
    - 新增 `retryWithBackoff(ctx, maxRetries, fn)` 内部函数: 退避间隔 100ms/200ms/400ms, 仅重试可恢复错误 (timeout / 5xx / connection refused)。4xx 不重试。
    - WriteSecret/ReadSecret/DeleteSecret 三个方法调用 `retryWithBackoff` 包装实际 HTTP 调用。
    - HealthCheck 不加 retry (探活路径不需要)。
  - Must NOT: 不改变 Client 接口签名, 不改写已有单元测试 (balancer 包有 13 个测试依赖 vault 接口)。

  Parallelization: Wave 1 | Blocked by: 1 | Blocks: 3
  References: vault/client.go:24-44 (Client 构造), vault/client.go:68-104 (WriteSecret), vault/client.go:110-162 (ReadSecret), vault/client.go:166-190 (DeleteSecret)
  Acceptance criteria:
  - `go build ./...` passes
  - `go vet ./...` passes
  - 模拟 vault 超时 → retry 触发 → 3 次重试后正确返回错误
  - 现有 13 个 balancer 测试仍然通过
    QA scenarios:
  - Happy: backend 启动 + health check + 创建数据源 (经 vault 写 + 读)
  - Failure: vault 服务停止 → 后端优雅降级 (见 bootstrap 已有逻辑)
  - Evidence: .omo/evidence/task-2-drift-vault-hardening.txt
    Commit: Y (combined with 1)

- [ ] 3. **凭据访问审计日志**
     What to do / Must NOT do:
  - `backend/internal/modules/metadata/datasource.go`: 在 getCredential() 函数中, 读取 secret_ref 后、调用 vaultClient.ReadSecret() 之前, 添加 `service.logger.Info("credential read", "dataSourceId", id, "credentialType", credType, "action", "read")`。
  - 如果 `credential_type='vault'`, 额外记录 `"vaultPath", parsedPath` (但不记录密码本身)。
  - Must NOT: 不在日志中记录密码明文或 secret_ref 完整值。

  Parallelization: Wave 1 | Blocked by: 1,2 | Blocks: —
  References: datasource.go:1431-1469
  Acceptance criteria:
  - 创建数据源 → 查看 backend 日志 → 应有 `"credential read"` 行, 含 dsID 和 credentialType
  - 日志中无密码明文
    QA scenarios:
  - Happy: grep backend 日志对于 `INFO credential read` 在每次数据源列表/测试/同步操作后出现
  - Evidence: .omo/evidence/task-3-drift-vault-hardening.txt
    Commit: Y (combined with 1)

- [ ] 4. **Token Broker 模块 (HMAC-SHA256 JWT)**
     What to do / Must NOT do:
  - 新建 `backend/internal/platform/tokenbroker/tokenbroker.go`:
    - `Broker` 结构体: `secret []byte`, `ttl time.Duration`, `logger *slog.Logger`
    - `NewBroker(secret string, ttl time.Duration, logger *slog.Logger) *Broker`
    - `Sign(ctx, serviceID, scope) → (token string, expiresAt time.Time, error)` — 签发 JWT (HS256), 含 sub=serviceID, scope, exp=now+ttl, iat=now, jti=random
    - `Verify(ctx, token) → (Claims, error)` — 验证 JWT 签名和过期时间, 返回 Claims
    - `Claims` 结构体: `ServiceID string`, `Scope string`, `ExpiresAt time.Time`, `IssuedAt time.Time`, `JTI string`
    - 无需 DB 依赖 (无状态, 基于签名验证)
  - `backend/internal/platform/config/config.go`:
    - 新增 `TokenBrokerSecret string` (DATAGOV_TOKEN_BROKER_SECRET, min 32 字符)
    - 新增 `TokenBrokerTTL time.Duration` (DATAGOV_TOKEN_BROKER_TTL, default=15m)
  - `backend/internal/platform/server/server.go`:
    - Dependencies 结构体新增 `TokenBroker *tokenbroker.Broker` 字段
    - New() 中构造 Broker: `tokenbroker.NewBroker(cfg.TokenBrokerSecret, cfg.TokenBrokerTTL, logger)`
  - Must NOT: 不依赖 DB, 不引入第三方 JWT 库 (Go 1.23 标准库 crypto/hmac + encoding/json 足够)
  - Must NOT: 不与用户认证 session token 混淆 (这是服务间身份层, 非用户身份)

  Parallelization: Wave 2 | Blocked by: — | Blocks: 5,6
  References: config.go:75-95 (配置模式), server.go:30-39 (Dependencies 模式), drift/client.go:54-70 (类似无状态客户端模式)
  Acceptance criteria:
  - `go build ./...` passes
  - `DATAGOV_TOKEN_BROKER_SECRET=test-secret-thats-at-least-32-chars!!` + backend 启动正常
  - curl POST 任意需要凭证的操作 → backend 日志显示 token 签发和验证
  - 签发 token → 15 分钟后验证失效
    QA scenarios:
  - Happy: Broker.Sign("datagov", "vault:read") → 返回 JWT → Broker.Verify(jwt) → Claims 正确
  - Failure: 篡改 JWT payload → Verify 返回错误
  - Failure: 过期 JWT → Verify 返回错误
  - Evidence: .omo/evidence/task-4-drift-vault-hardening.txt
    Commit: Y | feat: 🔐 新增 Token Broker 模块 (HMAC-SHA256 JWT, 15min TTL)

- [ ] 5. **Drift 客户端换用 Broker token**
     What to do / Must NOT do:
  - `backend/internal/platform/drift/client.go`:
    - Client 新增 `broker *tokenbroker.Broker` 字段 (nil 时退回到静态 token 行为)
    - `NewClient(logger, broker)` — 可选 broker 参数 (注意现有构造签名: `NewClient(logger)` 保持不变, 新增 `NewClientWithBroker(logger, broker)`)
    - 在校验方法和 RegisterConnection/ListTables/GetTableColumns/SampleTable 等需要 token 的方法中: 如果 broker != nil, 先调用 `broker.Sign(ctx, "drift", "drift:execute")` 获取 JWT, 替换 `inst.Token`。
    - Token 获取时机: 每次 HTTP 请求前 (每次短时效, 15min 窗口够用; 不缓存避免过期)
  - 提示: Drift 的 HTTP 请求通过 `authorizedRequest` (catalog.go:170) 集中处理, 修改此函数一处即可影响 ListTables/GetTableColumns/SampleTable/ListSupportedDbTypes 全部路径, 无需逐个方法修改。
  - Must NOT: 不改 Instance 结构体, 不改现有 `NewClient` 调用方 (通过 `NewClientWithBroker` 渐进迁移)
  - Must NOT: 不改 Drift 服务端 (Drift 保持现有 token 验证)

  Parallelization: Wave 2 | Blocked by: 4 | Blocks: 6
  References: drift/client.go:54-70 (NewClient), drift/client.go:130-219 (RegisterConnection, ListTables etc), tokenbroker/tokenbroker.go (新建)
  Acceptance criteria:
  - `go build ./...` passes
  - broker != nil 时, Drift HTTP 请求头携带 Bearer JWT
  - broker == nil 时, 行为完全不变 (向后兼容)
    QA scenarios:
  - Happy: broker 模式 → Drift 注册连接成功 → 响应中 Authorization header 是 JWT
  - Regression: broker=nil → 现有 Drift 功能无变化
  - Evidence: .omo/evidence/task-5-drift-vault-hardening.txt
    Commit: Y (combined with 4)

- [ ] 6. **Vault 客户端换用 Broker token**
     What to do / Must NOT do:
  - `backend/internal/platform/vault/client.go`:
    - Client 新增 `broker *tokenbroker.Broker` 字段 (nil 时退回静态 token)
    - 新增 `NewClientWithBroker(addr, token string, logger *slog.Logger, broker *tokenbroker.Broker) *Client`
    - 在 WriteSecret/ReadSecret/DeleteSecret 方法中: 如果 broker != nil, 每次调用前 `broker.Sign(ctx, "vault", "vault:secret:read")` → 用 JWT 替换 `X-Vault-Token` header
    - Vault 端: mini-vault 需要支持 JWT 认证方式 — 如果 mini-vault 不支持 Bearer JWT, 则在 DataGov 侧的 vault client 中做适配: 将 broker token 作为 X-Vault-Token 发送 (mini-vault 仅支持 X-Vault-Token header)
  - `backend/internal/platform/server/server.go`:
    - main.go 构造 vaultClient 时传入 broker (如果 broker 存在)
  - Must NOT: 不改 X-Vault-Token header 名称 (mini-vault 只认这个)

  — **重要说明**: mini-vault (CipherVault) 目前只支持 `X-Vault-Token` header。D2 阶段 vault 客户端的 broker 适配策略:
  1. Broker 仍然签发 JWT
  2. vault 客户端在 `X-Vault-Token` header 中发送 broker JWT
  3. 后续 CipherVault 升级支持 JWT 认证后可无缝对接
  4. 当前阶段效果: vault token 从「静态、永不过期」变为「动态、15 分钟过期」— 即使 token 泄露, 攻击窗口期大幅缩短

  Parallelization: Wave 2 | Blocked by: 4,5 | Blocks: —
  References: vault/client.go:87 (X-Vault-Token), vault/client.go:129 (X-Vault-Token), vault/client.go:174 (X-Vault-Token), datasource.go:388-409 (vault 模式创建数据源)
  Acceptance criteria:
  - `go build ./...` passes
  - broker != nil 时, vault HTTP 请求的 X-Vault-Token 是 15min JWT 而非静态 token
  - broker == nil 时, 行为完全不变
    QA scenarios:
  - Happy: broker 模式 → 创建数据源 → vault HTTP 请求 X-Vault-Token 是 JWT
  - Regression: broker=nil → 创建数据源 → vault 请求 X-Vault-Token 仍是静态 token
  - Evidence: .omo/evidence/task-6-drift-vault-hardening.txt
    Commit: Y (combined with 4)

- [ ] 7. **sync_service 直连 DB (代理模式)**
     What to do / Must NOT do:
  - `backend/internal/platform/config/config.go`: 新增 `DriftProxyMode bool` (DATAGOV_DRIFT_PROXY_MODE, default false)
  - `backend/internal/modules/metadata/sync_service.go`:
    - 在 SyncDataSource() 中添加分支: 如果 `DriftProxyMode=true`, 走直连路径:
      1. 从 getCredential() 获取明文密码
      2. 使用 pgx 直接连接目标 PostgreSQL (host:port/database, username/password)
      3. SELECT table_name, table_type FROM information_schema.tables WHERE table_schema NOT IN ('pg_catalog', 'information_schema')
      4. 对每个表: SELECT column_name, data_type, is_nullable, column_default FROM information_schema.columns WHERE table_name=$1
      5. 将结果转换为与 Drift ListTables/GetTableColumns 相同的格式
      6. 写入 asset_tables + asset_columns (逻辑复用现有 catalog sync 逻辑)
    - 代理路径的同步记录写入 metadata_sync_runs (status/progress 同 Drift 路径)
  - 如果 `DriftProxyMode=false` (默认), 行为完全不变 (走 Drift)
  - 代理模式不需要 Drift 客户端存在 (driftClient==nil 也可以同步)
  - Must NOT: 不改 Drift 路径, 不改 asset_tables/asset_columns 表结构
  - Must NOT: 不引入 ORM, 使用标准 pgx 连接 (data_source_credentials 中的凭据)
  - Must NOT: 仅 PostgreSQL 支持 (MySQL 代理模式延后, 不在 D3 范围)

  Parallelization: Wave 3 | Blocked by: — | Blocks: 8,9
  References: sync_service.go:18-144 (完整 SyncDataSource), datasource.go:1431-1469 (getCredential), asset tables schema from migration 000001
  Acceptance criteria:
  - `go build ./...` passes + `go vet ./...` passes
  - `DATAGOV_DRIFT_PROXY_MODE=true` → 触发同步 → 查询 asset_tables 有数据 (来自 PG 直连)
  - `DATAGOV_DRIFT_PROXY_MODE=false` (default) → 同步走 Drift 路径, 行为不变
  - PG 直连同步的表结构和 Drift 同步的完全一致
    QA scenarios:
  - Happy: proxy=true → 同步 PG 数据源 → asset_tables 有数据
  - Regression: proxy=false → 同步 PG 数据源 → asset_tables 有数据 (走 Drift)
  - Failure: proxy=true + MySQL 数据源 → 优雅报错 (仅支持 PostgreSQL)
  - Evidence: .omo/evidence/task-7-drift-vault-hardening.txt
    Commit: Y | feat: 🔗 DataGov 直连 DB 同步元数据 (Drift 代理模式)

- [ ] 8. **CreateDataSource 旁路 Drift 注册 (代理模式)**
     What to do / Must NOT do:
  - `backend/internal/modules/metadata/datasource.go`:
    - 在 CreateDataSource() 中: 如果 `DriftProxyMode=true` 且数据源类型是 PostgreSQL:
      1. 创建数据源 (写入 data_sources + 凭据写入 vault)
      2. **跳过** registerWithDrift() — 不创建 Drift 连接, 不写 datasource_drift_bindings
      3. 设置 data_sources.status = 'online' (标记为可直接同步)
      4. 返回 CreateDataSourceResult{DriftRegistration: DriftRegistration{Registered: false, Message: "代理模式: 未注册到 Drift"}}
    - 如果 `DriftProxyMode=false` (默认), 行为完全不变
  - 注意: 旁路注册后, 数据源对 Drift 不可见 — 不影响已绑定 Drift 的数据源
  - Must NOT: 不改 registerWithDrift 函数本身 (仅添加前置分支判断)
  - Must NOT: 不改动已有数据源的绑定状态

  Parallelization: Wave 3 | Blocked by: 7 | Blocks: 9
  References: datasource.go:325-354 (CreateDataSource), datasource.go:360-426 (registerWithDrift)
  Acceptance criteria:
  - `DATAGOV_DRIFT_PROXY_MODE=true` → 创建 PostgreSQL 数据源 → datasource_drift_bindings 无对应记录
  - `DATAGOV_DRIFT_PROXY_MODE=false` → 创建 PostgreSQL 数据源 → 仍注册到 Drift (行为不变)
    QA scenarios:
  - Happy: proxy=true → 创建 PG 数据源 → 数据源状态 online, Drift 无新连接
  - Regression: proxy=false → 创建 PG 数据源 → 正常注册到 Drift
  - Evidence: .omo/evidence/task-8-drift-vault-hardening.txt
    Commit: Y (combined with 7)

- [ ] 9. **D3 集成测试: 代理模式端到端**
     What to do / Must NOT do:
  - 添加 Go test: `backend/internal/modules/metadata/sync_proxy_test.go`
    - 使用 `httptest.NewServer` 模拟 mini-vault
    - 使用 `pgx` 直连测试数据库 (datagov_sample)
    - 验证: proxy=true → sync_service 直连查询 information_schema → 返回正确表列表
    - 验证: proxy=false → sync_service 仍然走 Drift (mock drift API)
  - 添加 curl 测试:
    - proxy=true 启动后端 → 创建 PG 数据源 → POST sync → 检查 asset_tables
    - proxy=false 启动后端 → 创建 PG 数据源 → POST sync → 检查 asset_tables (走 Drift)
  - Must NOT: 不需要 mock Drift server (proxy=true 时不调用 Drift)

  Parallelization: Wave 3 | Blocked by: 7,8 | Blocks: —
  References: sync_service.go, datasource.go, datagov_sample 数据库
  Acceptance criteria:
  - `go test ./backend/internal/modules/metadata/...` passes
  - curl 验证两种模式的同步结果一致
    QA scenarios:
  - Evidence: .omo/evidence/task-9-drift-vault-hardening.txt
    Commit: Y (combined with 7)

- [ ] 10. **迁移脚本: 加密现有 secret_ref + 添加新列/配置**
      What to do / Must NOT do:
  - 新建 migration `backend/migrations/000019_drift_vault_hardening.sql`:
    1. 对 `data_source_credentials` 中 `credential_type='vault'` 且 `secret_ref IS NOT NULL` 且 `secret_ref` 不以 `enc:` 开头的记录:
       - 注: 此 migration 需要引入加密函数 — 在 SQL 层面无法直接实现 AES-256-GCM。
       - 替代方案: 此 migration 不加密现有数据, 而是由 D1 的 `upsertDataSource()` 和后台迁移任务处理。
       - Migration 内容: ALTER TABLE data_source_credentials ADD COLUMN IF NOT EXISTS secret_ref_encrypted boolean NOT NULL DEFAULT false;
    2. 添加 DATAGOV_CREDENTIAL_MASTER_KEY 到 `/data/DataGov/.env.example` (根目录, 与已有 DATAGOV_VAULT_TOKEN/DATAGOV_DRIFT_TOKEN 同文件)
    3. 添加 DATAGOV_TOKEN_BROKER_SECRET + DATAGOV_TOKEN_BROKER_TTL 到 `/data/DataGov/.env.example`
    4. 添加 DATAGOV_DRIFT_PROXY_MODE 到 `/data/DataGov/.env.example`
  - 添加启动时迁移任务: 在 datasource.go Bootstrap 或 server.go 启动后, 扫描 `secret_ref_encrypted=false` 且 `credential_type='vault'` 且 `secret_ref NOT LIKE 'enc:%'` 的记录, 逐行加密。`secret_ref` 前缀检测是双保险: 即使 `secret_ref_encrypted` 因崩溃回滚, 也不会对已加密值二次加密产生 `enc:enc:base64(...)`。

  Parallelization: Wave 4 | Blocked by: 1-9 | Blocks: —
  References: migrations/000009_vault_credential_integration.sql, .env.example
  Acceptance criteria:
  - 后端启动 → 未加密的 secret_ref 被逐行加密 → secret_ref_encrypted=true
  - .env.example 包含 4 个新配置项
    QA scenarios:
  - Happy: 启动后端 → 检查 DB 中 secret_ref 以 `enc:` 开头 → secret_ref_encrypted=true
  - Evidence: .omo/evidence/task-10-drift-vault-hardening.txt
    Commit: Y | chore: 🔧 DB migration + 配置加固 (secret_ref 加密/Token Broker/代理模式)

- [ ] 11. **回归验证: 现有功能不受影响**
      What to do / Must NOT do:
  - 在 backend 重启后, 验证以下关键 API 端点 (agent-executed curl):
    1. `GET /api/v1/health` → 200, postgres/redis/vault/drift 全部 ok
    2. `POST /api/v1/auth/login` → 200, 正常登录
    3. `GET /api/v1/metadata/data-sources` → 200, 包含已有数据源
    4. `POST /api/v1/metadata/data-sources` → 200 (新建, 然后清理)
    5. `POST /api/v1/metadata/data-sources/{id}/sync` → 200 (走 Drift 或直连)
    6. `GET /api/v1/quality/rules` → 200 (C1 模块)
    7. `GET /api/v1/security/level-overview` → 200 (C2 模块)
    8. `GET /api/v1/standard/definitions` → 200 (C3 模块)
  - 以上验证通过后, 标记回归验证完成。

  Parallelization: Wave 4 | Blocked by: 1-9 | Blocks: —
  References: server.go:79-204 (全部路由)
  Acceptance criteria:
  - 全部 8 个端点返回 200
  - 日志无异常 error/warn 行
    QA scenarios:
  - Evidence: .omo/evidence/task-11-drift-vault-hardening.txt
    Commit: N (验证步骤)

- [ ] 12. **Go build + vet + curl 全面验证**
      What to do / Must NOT do:
  - 运行: `go build ./...` → 0 errors
  - 运行: `go vet ./...` → 0 errors
  - 运行: `go build -o /dev/null ./backend/...` → 0 errors
  - 验证 balancer 测试: `go test ./backend/internal/platform/drift/balancer/...` → PASS
  - 全部通过后统一记录。

  Parallelization: Wave 4 | Blocked by: 1-9 | Blocks: —
  References: —
  Acceptance criteria:
  - 全部编译和检查通过
    QA scenarios:
  - Evidence: .omo/evidence/task-12-drift-vault-hardening.txt
    Commit: N (验证步骤)

## Final verification wave

- [ ] F1. **Plan compliance audit** — 逐条检查 Must have ✓, Must NOT have ✓
- [ ] F2. **Code quality review** — `go vet ./...` + balancer test run
- [ ] F3. **Real manual QA** — curl 验证 8 个关键端点 (todo 11)
- [ ] F4. **Scope fidelity** — 确认 D1~D3 全部完成, 不涉及排除范围

## Commit strategy

| Todo | Type      | Message                                             | Scope                             |
| ---- | --------- | --------------------------------------------------- | --------------------------------- |
| 1-3  | feat: 🔒  | secret_ref AES-256-GCM 加密落库 + vault 客户端加固  | vault, crypto, datasource         |
| 4-6  | feat: 🔐  | 新增 Token Broker 模块 (HMAC-SHA256 JWT, 15min TTL) | tokenbroker, drift, vault, config |
| 7-9  | feat: 🔗  | DataGov 直连 DB 同步元数据 (Drift 代理模式)         | sync, datasource                  |
| 10   | chore: 🔧 | DB migration + 配置加固                             | migrations, .env.example          |
| 11   | —         | 回归验证 (no commit)                                | —                                 |
| 12   | —         | Build/CI 验证 (no commit)                           | —                                 |

## Success criteria

1. **D1 完成**: 新建数据源的 secret_ref 以 `enc:` 开头; vault 客户端有重试+连接池; 凭据访问有审计日志
2. **D2 完成**: Token Broker 签发/验证 JWT; Drift 和 Vault 客户端在 broker 模式下使用动态 token; `DATAGOV_TOKEN_BROKER_SECRET`+`DATAGOV_TOKEN_BROKER_TTL` 配置生效
3. **D3 完成**: `DATAGOV_DRIFT_PROXY_MODE=true` 时, 创建 PG 数据源不注册到 Drift, 同步走直连; `false` 时行为不变
4. **回归通过**: 8 个关键端点全部 200, quality/security/standard 模块完好
5. **编译通过**: `go build ./...` + `go vet ./...` + balancer tests PASS
