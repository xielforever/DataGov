# DataGov Backend — Agent Guide

## OVERVIEW

Go 1.22+ stdlib HTTP 模块化单体。模块在 `internal/modules/`，共享设施在 `internal/platform/`。

## WHERE TO LOOK

| 任务 | 位置 | 备注 |
|------|------|------|
| 新增 API 路由 | `internal/platform/server/server.go` → `routes()` | Go 1.22+ pattern routing: `"GET /api/v1/health"` |
| 新增业务逻辑 | `internal/modules/{module}/service.go` | 每个模块一个 `*Service` struct，DB pool 注入 |
| 新增 handler（提取后） | `internal/modules/{module}/handlers.go` + `internal/platform/server/{module}.go` | proxy handler（私有）→ 模块 handler（公开） |
| 数据库迁移 | `migrations/` | 编号 `0000XX_name.sql`，启动时自动执行 |
| 平台基础设施 | `internal/platform/{domain}/` | 每个子包独立：config, database, drift, vault, tokenbroker 等 |
| API 测试 | `backend/internal/modules/{module}/*_test.go` | Go 标准 `testing` 包 |

## STRUCTURE

```
backend/
├── cmd/datagov-api/main.go         # 入口：配置、DB、Redis、Vault、启动
├── internal/
│   ├── modules/                     # 13 个功能模块
│   │   ├── metadata/                # 最复杂：数据源CRUD + Drift绑定 + Vault集成 + 代理同步
│   │   ├── quality/                 # 已提取 handler（handlers.go + service.go）
│   │   ├── security/                # 已提取 handler
│   │   ├── standard/                # 已提取 handler
│   │   └── ...                      # 其余模块仅 service.go
│   └── platform/                    # 共享基础设施
│       ├── server/                  # HTTP 路由 + 模块装配 + 中间件 + proxy handler
│       ├── config/                  # 环境变量加载（DATAGOV_ 前缀）
│       ├── database/                # pgx/v5 pool
│       ├── vault/                   # mini-vault 客户端（纯 net/http）
│       ├── drift/                   # Drift 客户端 + balancer/ 子包
│       ├── tokenbroker/             # HMAC-SHA256 JWT 签发/验证
│       ├── crypto/                  # AES-256-GCM 加密
│       ├── httpx/                   # JSON 响应 + 请求解析工具
│       ├── redisx/                  # go-redis 客户端
│       └── idutil/                  # UUID 生成
└── migrations/                      # 编号 SQL 迁移
```

## MODULE EXTRACTION PATTERN

三层的 handler 提取模式，**新增 handler 必须遵循**：

```
platform/server/{module}.go        # proxy handler: func (s *Server) handleXxx(...)
    ↓ 调用
modules/{module}/handlers.go       # 业务 handler: func HandleXxx(service, ...) http.HandlerFunc
    ↓ 调用
modules/{module}/service.go        # DB 查询: func (s *Service) Xxx(ctx, ...)
```

- Proxy handler 是**私有方法**（小写 `handleXxx`），负责从 `*Server` 取 deps
- Module handler 是**公开函数**（大写 `HandleXxx`），接收 service + deps
- 当前仅 quality/security/standard 三个模块完成了提取

## HARD CONSTRAINTS

- **响应格式**：`httpx.Success(w, data)` / `httpx.Error(w, status, code, msg)` — 统一 `{code, message, data}` 契约
- **import 别名**：`systemmod "datagov/backend/internal/modules/system"` — `system` 与 Go 标准库冲突
- **API key 无缓存**：每次 Vault/Drift 调用实时请求，不本地缓存凭据
- **Go proxy**：`goproxy.cn`（系统级 proxy.golang.org 不可达）
- **Go 不在默认 PATH**：`/usr/local/go/bin` 需显式加入

## ANTI-PATTERNS

- 禁止在 handler 里直接操作 DB — 走 service 层
- 禁止在 `server.go` 的 `routes()` 里写业务逻辑
- 禁止硬编码配置值 — 走 `config.go` 的 `DATAGOV_` 前缀环境变量
- 禁止不写迁移就改表结构
- 修改已有 migration 是禁区 — 总是新增 migration

## MIGRATIONS

| 规则 | 说明 |
|------|------|
| 编号 | `0000XX_name.sql`，连续递增 |
| 执行时机 | 启动时 `autoMigrate()` 自动执行未跑过的 |
| 幂等 | `ADD COLUMN IF NOT EXISTS` |
| 禁改 | 不修改已有的 migration 文件 |

## DRIFT 子包

`internal/platform/drift/` 是最复杂的平台包：
- `client.go` — 无状态 HTTP 客户端，每方法接收 `Instance{endpoint, token}`
- `catalog.go` — 表发现、元数据查询、`authorizedRequest`（含 Token Broker 支持）
- `query.go` — QueryJob 提交/轮询/结果
- `balancer/` — 联邦负载均衡：round_robin / health_first / sequential 策略

## 已知缺口

- 48 个 FE_NO_BE — 前端调了 API 但后端没实现
- 30 个 BE_NO_FE — 后端有路由但前端没消费
- 47 条英文错误消息待中文化
- migration 000021 双文件冲突待合并
- 仅 3/13 模块完成 handler 提取
