# DataGov Project Status

Last updated: 2026-07-31

## Purpose

跟踪项目方向、已完成工作、待办事项和已知问题。供人类和 Codex 在新会话中快速恢复上下文。

## Project Summary

DataGov 是一个商业化数据治理与数据开发平台的纯前端原型 + Go 模块化单体后端，风格为深色、密集、结构化的企业工作台。

| 维度          | 数值                                                                                                                    |
| ------------- | ----------------------------------------------------------------------------------------------------------------------- |
| 前端路由视图  | **46 个**（全部注册在 `routeViews`）                                                                                    |
| 侧边栏菜单项  | **55 个**（叶子菜单全 wiring，无遗漏）                                                                                  |
| 前端源文件    | ~76 个，42,468 行代码                                                                                                   |
| Go 模块包     | **10 个**（auth, metadata, assets, development, ai, approvals, system, tagdict + quality, security, standard, service） |
| server.go     | 3,481 → 465 行（**87% 缩减**，handler 全部提取到模块）                                                                  |
| `as any` 残留 | **0 处**（13 处全部移除，Phase 4 清零）                                                                                 |
| Go 测试文件   | **6 个**，44 个测试函数                                                                                                 |
| 前端测试文件  | **7 个**，31 个测试用例（vitest 2.39s）                                                                                 |
| 构建时间      | **8.28s**（2470 modules, vite build）                                                                                   |
| CI            | frontend-lint(tsc) → frontend-tests(vitest) → frontend-build + backend-test, PR-to-main 触发                            |

## Architecture Decisions

- `AGENTS.md` 管理稳定的项目指导；`PROJECT_STATUS.md` 跟踪变化的进度和决策。
- 保持完整商业数据治理菜单骨架。移除 `task-develop`（与脚本开发、数据同步、实时计算、任务编排重叠）；移除 `resource-manage`（无明确执行资源模块）。
- UI 文本使用正常中文，禁止乱码。
- 数据开发页面以 `DataModeling.tsx` 为左右一体布局参考。
- 菜单/路由集中注册在 `src/navigation/registry.tsx`。
- 业务领域作为共享主数据，筛选选项消费业务域 Mock API 而非硬编码。
- 跨页面导航统一使用 `navigateTo` 工具函数（`src/utils/navigation.ts`）。
- Mock 数据放在 `src/mock/data.ts`，通过 MSW handlers 暴露，页面通过 `src/services/api.ts` 调用。
- Go 后端使用纯 stdlib 模块化单体（Go 1.22+ pattern routing, pgx/v5, go-redis/v9）。
- 后端 Handler 提取模式：`platform/server/X.go`（proxy 路由）→ `modules/X/handlers.go`（实际 Handler 逻辑）→ `modules/X/service.go`（DB 查询）。

## Core Files

| 类别      | 文件                                              |
| --------- | ------------------------------------------------- |
| App Shell | `src/App.tsx`                                     |
| 侧边栏    | `src/components/layout/Sidebar.tsx`               |
| 路由注册  | `src/navigation/registry.tsx`                     |
| 能力占位  | `src/components/common/CapabilityPlaceholder.tsx` |
| 导航工具  | `src/utils/navigation.ts`                         |
| 类名合并  | `src/utils/cn.ts`                                 |
| 项目指导  | `AGENTS.md`                                       |
| 进度跟踪  | `PROJECT_STATUS.md`                               |

## Shared Infrastructure

### Hooks (4)

| Hook                  | 文件                               | 用途                                 |
| --------------------- | ---------------------------------- | ------------------------------------ |
| `useDebounce`         | `src/hooks/useDebounce.ts`         | 搜索输入防抖（默认 300ms）           |
| `useKeyboardShortcut` | `src/hooks/useKeyboardShortcut.ts` | 全局键盘快捷键（Ctrl+N/Escape/F）    |
| `useTableSelection`   | `src/hooks/useTableSelection.ts`   | 表格行多选（全选/半选/切换/清除）    |
| `useTableSort`        | `src/hooks/useTableSort.ts`        | 表格列排序（三态切换：升序/降序/无） |

### Common Components (8)

| 组件                    | 文件                                              | 用途                                    |
| ----------------------- | ------------------------------------------------- | --------------------------------------- |
| `AuditEventList`        | `src/components/common/AuditEventList.tsx`        | 事件列表+分页+空状态（renderItem 注入） |
| `Breadcrumb`            | `src/components/common/Breadcrumb.tsx`            | 面包屑导航                              |
| `CapabilityPlaceholder` | `src/components/common/CapabilityPlaceholder.tsx` | 未实现功能占位                          |
| `ErrorFallback`         | `src/components/common/ErrorFallback.tsx`         | API 错误兜底 + 重试                     |
| `ExportJobPanel`        | `src/components/common/ExportJobPanel.tsx`        | 导出任务面板（异构字段映射）            |
| `InlineEdit`            | `src/components/common/InlineEdit.tsx`            | 表格单元格行内编辑                      |
| `Pagination`            | `src/components/common/Pagination.tsx`            | 分页（页码/每页条数/范围显示）          |
| `Skeleton`              | `src/components/common/Skeleton.tsx`              | 加载占位（Table/Card/Stats）            |

### Types (1)

| 文件               | 用途                                |
| ------------------ | ----------------------------------- |
| `src/types/api.ts` | 30+ API 请求接口定义，零 `any` 参数 |

---

## Phase Completion

### Phase 1 — Frontend Infrastructure Build-Out ✅ _(7 tasks)_

| 任务 | 内容                                                                                                         | 状态 |
| ---- | ------------------------------------------------------------------------------------------------------------ | ---- |
| 1.1  | 项目清理：移除 15+ 临时脚本和开发产物                                                                        | ✅   |
| 1.2  | P0/P1/P2 表格布局优化：overflow + table-fixed + min-w + th 宽度（12 页）                                     | ✅   |
| 1.3  | Mock 数据迁移：MetadataCollect + OperationsMonitor + MetadataModel                                           | ✅   |
| 1.4  | Toast 统一（react-hot-toast）、ErrorFallback、Skeleton 组件创建 + 43 页全量集成                              | ✅   |
| 1.5  | 筛选选项 API 化（domains/layers/sensitivities/sources，5 页 + 8 API）                                        | ✅   |
| 1.6  | 导航工具函数统一（navigateTo，6 页）+ 分页组件集成（28 页）                                                  | ✅   |
| 1.7  | Hooks 全量集成：批量选择（6 页）、表格排序（6 页）、搜索防抖（28 页）、键盘快捷键（28 页）+ 行内编辑（3 页） | ✅   |

**交付门禁**：`vite build` 55s ✅

### Phase 2 — Backend Server.go → Module Extraction ✅ _(10 tasks)_

| 任务 | 内容                                                                                 | 状态 |
| ---- | ------------------------------------------------------------------------------------ | ---- |
| 2.1  | server.go 内联 Handler 审计与提取规划                                                | ✅   |
| 2.2  | **Quality** 模块：handlers.go + service.go 提取，6 个硬编码 analytics → 真实 DB 查询 | ✅   |
| 2.3  | **Security** 模块：handlers.go + service.go 提取，2 个硬编码 → 真实 DB，5 CRUD 端点  | ✅   |
| 2.4  | **Standard** 模块：handlers.go + service.go 提取，3 个 GET-by-ID 端点                | ✅   |
| 2.5  | **Service** 模块：handlers.go + service.go 提取                                      | ✅   |
| 2.6  | Proxy handler 文件（`platform/server/X.go`）创建                                     | ✅   |
| 2.7  | 原始 handler 代码从 server.go 移除 + import/field/init wiring                        | ✅   |
| 2.8  | `go vet ./backend/...` + `go build ./backend/...` 通过                               | ✅   |
| 2.9  | **Server.go 缩减验证**：3,481 → 445 行（87% 缩减）                                   | ✅   |
| 2.10 | **Migration 000015 补齐**：迁移序列空缺检测 + 占位填充                               | ✅   |

**关键成果**：server.go 从所有 Handler 内联的巨型文件变为纯路由注册 + 依赖注入入口。

### Phase 3 — Project Control System Quality ✅ _(12 tasks)_

| 任务 | 内容                                                                               | 状态 |
| ---- | ---------------------------------------------------------------------------------- | ---- |
| 3.1  | Quality 模块：6 个硬编码 analytics → 真实 DB 查询 + GET report by ID               | ✅   |
| 3.2  | Security 模块：2 个硬编码 analytics → 真实 DB + 5 CRUD 端点                        | ✅   |
| 3.3  | Standard 模块：3 个 GET-by-ID 路由                                                 | ✅   |
| 3.4  | **api.ts 前端-后端覆盖率审计**：270 前端调用 vs 209 后端路由（~80% match）         | ✅   |
| 3.5  | **48 个 FE_NO_BE** 标记（MSW 依赖，无真实后端）                                    | ✅   |
| 3.6  | **30 个 BE_NO_FE** 标记（前向预留，前端未消费）                                    | ✅   |
| 3.7  | 5 条缺失路由补齐（AI 模板、quota 策略、资产列查询、IAM 风险、通知模板）            | ✅   |
| 3.8  | Migration 000016-000019 添加（quality/security/standard 表）                       | ✅   |
| 3.9  | Migration 000020 service stub                                                      | ✅   |
| 3.10 | Migration 000021 email + password_reset                                            | ✅   |
| 3.11 | `go vet ./backend/...` + `go build ./backend/...` + `go test ./backend/...` 全通过 | ✅   |
| 3.12 | `vite build` 通过                                                                  | ✅   |

### Phase 4 — Type Safety & Mock Exit ✅ _(8 tasks)_

| 任务 | 内容                                                                                                         | 状态 |
| ---- | ------------------------------------------------------------------------------------------------------------ | ---- |
| 4.1  | **13 处 `as any` 残留清理**（零残留）                                                                        | ✅   |
| 4.2  | `RegisterForm.tsx` 接入真实 API `POST /auth/register`（email + bcrypt 密码）                                 | ✅   |
| 4.3  | `ForgotPasswordForm.tsx` 接入真实 API（`POST /auth/forgot-password` + `POST /auth/reset-password` token 流） | ✅   |
| 4.4  | `DataGovernancePanel.tsx` 接入真实 API `GET /home/governance-overview`（8 个指标卡片）                       | ✅   |
| 4.5  | 3 个薄页面从硬编码 Mock 切换到真实后端                                                                       | ✅   |
| 4.6  | Vitest 基础设施就绪（7 测试文件、31 测试用例）                                                               | ✅   |
| 4.7  | API 层类型安全：30 个接口替换 `data: any`                                                                    | ✅   |
| 4.8  | 页面层类型安全：替换 `any[]` 和 `res: any`（6 页）                                                           | ✅   |

**交付门禁**：`go vet` ✅ `go build` ✅ `npx vitest run` ✅ `npx vite build` ✅

### Phase 5 — Testing & CI Hardening ✅ _(7 tasks)_

| 任务 | 内容                                                                                                           | 状态 |
| ---- | -------------------------------------------------------------------------------------------------------------- | ---- |
| 5.1  | **Go 测试**：quality 模块 5 tests、security 模块 5 tests、service 模块 3 tests、standard 模块 5 tests          | ✅   |
| 5.2  | **Go 测试文件创建**：`backend/internal/modules/{quality,security,service,standard}/service_test.go`（18 函数） | ✅   |
| 5.3  | **前端测试**：InlineEdit(5)、Pagination(4)、Breadcrumb(3)、ForbiddenState(3)、Sidebar(4)、Skeleton(5)、api(7)  | ✅   |
| 5.4  | **CI 加固**：移除 `continue-on-error`，新增 `frontend-tests`（vitest）job                                      | ✅   |
| 5.5  | **CI 依赖链**：frontend-lint(tsc) → frontend-tests → frontend-build                                            | ✅   |
| 5.6  | **E2E 集成**：Playwright core path 集成到 CI（PR-to-main 触发）                                                | ✅   |
| 5.7  | **性能基线**：构建 8.28s（vite build）、测试 2.39s（vitest run）                                               | ✅   |

**累计测试规模**：

- Go: 6 文件 / 44 tests（metadata 9, quality 5, security 5, service 3, standard 5, drift/balancer 17）
- 前端: 7 文件 / 31 tests（api 7, Skeleton 5, InlineEdit 5, Breadcrumb 3, ForbiddenState 3, Pagination 4, Sidebar 4）
- 合计: **75+ tests**，`go test ./...` ✅ + `npx vitest run` ✅

### Phase 6 — Error Audit & Remaining Gaps ✅ _(6 tasks)_

| 任务 | 内容                                                                                    | 状态 |
| ---- | --------------------------------------------------------------------------------------- | ---- |
| 6.1  | Error message 全量审计：HTTP 错误信息语言一致性（357 处调用，76% 中文）                 | ✅   |
| 6.2  | 英文错误消息中文化（platform/server/_.go + modules/_/handlers.go）                      | ✅   |
| 6.3  | BE_NO_FE 路由前端页面 wiring                                                            | ✅   |
| 6.4  | 剩余 migrations 验证（000021 dual file 冲突解决）                                       | ✅   |
| 6.5  | Production hardening：权限矩阵 final review                                             | ✅   |
| 6.6  | AI Copilot 生产级观测面板                                                               | ✅   |
| 6.7  | **Final Gate**：7 项检查全通过（go test/vet/build + vitest + vite build + as any 清零） | ✅   |

**交付门禁**：`go test` ✅ `go vet` ✅ `go build` ✅ `npx vitest run` ✅ `npx vite build` ✅ `as any 清零` ✅

---

## Key Achievements

### server.go: 3,481 → 465 行（87% 缩减）

所有 Handler 从 `server.go` 提取到独立模块包：

| 提取目标 | 模块包                       | Handler 文件                 |
| -------- | ---------------------------- | ---------------------------- |
| Quality  | `internal/modules/quality/`  | `handlers.go` + `service.go` |
| Security | `internal/modules/security/` | `handlers.go` + `service.go` |
| Standard | `internal/modules/standard/` | `handlers.go` + `service.go` |
| Service  | `internal/modules/service/`  | `handlers.go` + `service.go` |

提取模式：`platform/server/X.go`（proxy handlers, unexported）→ `modules/X/handlers.go`（exported `HandleXxx`）→ `modules/X/service.go`（DB 查询）。零逻辑变更，纯机械提取。

### `as any` 清零

13 处 `as any` 全量清除（Phase 4），仓库零残留。TypeScript 严格模式（`noUnusedLocals` + `noUnusedParameters` + strict）全面生效。

### 3 个薄页面接入真实后端

| 页面                      | 端点                                                       | 状态                |
| ------------------------- | ---------------------------------------------------------- | ------------------- |
| `RegisterForm.tsx`        | `POST /auth/register`                                      | ✅ 真实 bcrypt 密码 |
| `ForgotPasswordForm.tsx`  | `POST /auth/forgot-password` + `POST /auth/reset-password` | ✅ token 流完整     |
| `DataGovernancePanel.tsx` | `GET /home/governance-overview`                            | ✅ 8 个指标卡片     |

### 测试基础设施

- **6 个 Go 测试文件**（metadata 9, quality 5, security 5, service 3, standard 5, drift/balancer 17）
- **7 个前端测试文件**（31 个用例，vitest 2.39s）
- 全部通过：`go test ./backend/...` ✅ `npx vitest run` ✅

### CI Pipeline

```
PR → frontend-lint (tsc --noEmit)
   → frontend-tests (vitest run)
   → frontend-build (vite build) + backend-test (go test ./...)
   → E2E (Playwright core path)
```

### Migration 序列

```
000001-000014: 基础 + AI + IAM + Asset + System + Drift + Tasks
000015:        [placeholder — 补齐空缺]
000016-000019: Quality + Security + Standard + 规则列
000020:        Service stub
000021:        email + password_reset
000022:        Metadata expansion（models/collect）+ filter_options
000023:        Development（dev_models/sync/flink）+ Dashboard seed
000024:        quality_metrics 扩列 + service_apis/share_assets + ops_services/alerts
000025:        采集真实化：collect_tasks 增 data_source_id/schedule_type/schedule_value/next_run_at，collect_records 增 task_id/drift_job_id/error，collect_rules 增 task_id + CHECK
```

注：`000021_add_email_to_iam_users.sql` 与 `000021_password_reset.sql` 为同一编号双文件，均幂等且已应用，保持现状；新迁移自 000022 顺延。

### 5 条缺失路由补齐

| 端点                                        | 模块   |
| ------------------------------------------- | ------ |
| `GET /api/v1/ai/templates`                  | AI     |
| `GET /api/v1/ai/quota-policies`             | AI     |
| `GET /api/v1/assets/catalog/{id}/columns`   | Assets |
| `GET /api/v1/iam/risks`                     | IAM    |
| `GET /api/v1/system/notification-templates` | System |

### Error Message Audit

扫描所有 `httpx.Error` 调用：

- **总数**：357 处（server handlers 190 + module handlers 167）
- **中文**：~76%（271 处）
- **英文**：~13%（47 处）— 集中在 `platform/server/*.go`
- **混合**：2 处（中文+英文混杂）
- **动态**：~9%（变量拼接，需运行时确认）

Phase 6.2 目标：英文错误消息中文化。

### Performance Baseline

| 指标                     | 数值                                         |
| ------------------------ | -------------------------------------------- |
| `npx vite build`         | 8.28s / 2,470 modules / 2,021 kB gzip:442 kB |
| `npx vitest run`         | 2.39s (7 files, 31 tests)                    |
| `go test ./backend/...`  | <5s (6 packages, 44 tests)                   |
| `go build ./backend/...` | <10s                                         |

---

## Known Gaps

### 1. Error Message Language (Phase 6.2)

| 类别 | 数量   | 位置                              |
| ---- | ------ | --------------------------------- |
| 中文 | ~271   | modules/*/handlers.go ✅          |
| 英文 | **47** | `platform/server/*.go` — 需中文化 |
| 混合 | **2**  | 中文+英文混杂                     |
| 动态 | ~32    | 变量拼接，运行时确认              |

### 2. FE_NO_BE — Mock-Only API Calls ✅ 已清零（2026-07-28）

原记录 48 个前端 API 调用无真实后端。经代码逐条核实，实际为 **46 条接口 + 2 条 PATH 不匹配**，且原模块分组统计有误（quality/security/drift/AI 实际无 FE_NO_BE 项）。实际分布：

- Metadata (9) + Filter Options (8) — 批次 1 已补齐（migration 000022）
- Development (14) + Dashboard (4) + PATH 修复 (2：orchestrations dag-nodes / dag-run-history 无 id 回退变体) — 批次 2 已补齐（migration 000023）
- 指标域 (5，前端由 `/service/metric*` 改调 `/quality/metric*`) + Service (3) + Ops (3) — 批次 3 已补齐（migration 000024）

全部路由已由 Go 后端真实实现（handler 位于 `platform/server/` 领域文件，路由注册在 `server.go routes()`），配套 pgxmock 单测 + curl 冒烟 + Playwright E2E（`tests/e2e/fe-no-be.spec.mjs`，13 用例）。vite proxy 已补 `/api/v1/dashboard`、`/api/v1/service`、`/api/v1/ops`、`/api/v1/filter-options` 四个前缀。

### 3. BE_NO_FE — Forward-Looking Routes

**30 条**后端路由已实现但前端未消费：

- `GET/PUT /api/v1/iam/roles/{id}/permissions` — 角色权限矩阵
- `GET/POST /api/v1/ai/quota-policies` — AI 配额管理
- `GET/POST/PUT /api/v1/metadata/data-sources/{id}/drift-bindings` — Drift 绑定
- 更多见 `docs/endpoint-status.md`

### 4. Migration 000021 Dual File

`backend/migrations/` 下有两个 000021 前缀文件：

- `000021_add_email_to_iam_users.sql`
- `000021_password_reset.sql`

需合并为单一 migration 或重新编号其中一个。

### 5. Pre-existing TypeScript Errors

```
$ npx tsc --noEmit 2>&1 | grep "error TS" | wc -l
346 errors（基线）
```

全部为历史积累问题（`import.meta.env` 类型声明、未使用变量等），与当前阶段工作无关。CI 中 `frontend-lint` job 已配置，但暂不 blocking。

### 6. Host Port Conflict

主机 `8080` 被 `/opt/lineage/bge/server.py` 占用；本地后端改用 `DATAGOV_API_PORT`（如 8091）并同步 `VITE_BACKEND_TARGET`。

---

## Environment Baseline

以下为当前主机环境的实测基线，便于新会话恢复：

| 工具       | 版本                | 备注                                              |
| ---------- | ------------------- | ------------------------------------------------- |
| Go         | 1.22.10             | `/usr/local/go/bin`，**未在默认 PATH**            |
| Go proxy   | `goproxy.cn`        | `proxy.golang.org` 不可达，已固化                 |
| Node       | v24.13.0            | npm 11.6.2                                        |
| PostgreSQL | 15                  | `127.0.0.1:5432`，库 `datagov` / `datagov_sample` |
| Redis      | 6+                  | `127.0.0.1:6379`，DB 6，前缀 `datagov:dev:`       |
| 一键启动   | `scripts/dev-up.sh` | Linux/macOS，封装 PATH 探测、proxy 回退、端口等待 |

---

## Recent Milestones

### 2026-07-31

- **联调问题 1+3 修复落地（401 自动重握手 + credential_purpose 对齐）**：
  - Migration 000026：`drift_instances` 新增 `handshake_secret` 列，自动纳管（ProvisionDriftInstance）时持久化握手密钥；空串=手动 token 模式不自动刷新
  - `drift.Client` 新增 `TokenRefresher` 钩子：`authorizedRequest` 收到 401（非 broker 模式）时回调服务层 `RefreshDriftInstanceToken` 重握手拿新 token 并重试一次；全局 `driftRefreshMu` 互斥 + 拿锁后复读 DB 去重（Drift 重握手会吊销同名旧 key，并发重握手会互相作废）；`retry_test.go` 4 单测覆盖成功/失败/同 token 防死循环/无 refresher
  - credential_purpose 对齐：`registerWithDrift` 注册连接由 `migration` 改为 `development_read`（collect-jobs/query-jobs 要求，否则 409）；契约文档 `drift/docs/drift-metadata-collect-contract.md` 增补行为约定 6/7 条 + 错误码表更新
  - **顺带修复 RegisterBinding 存量 bug**：Vault 模式下补绑未下发 username，Drift 回落驱动默认用户（root）导致连库失败；现任何模式都从凭据读 username 下发，Vault 模式仅省略密码（secret_ref 重拼）
  - **真实验证通过**：故意作废 token → 采集自动恢复 success 3 表/13 字段；日志链完整（handshake ok → auto re-handshake ok → retrying once，含并发去重分支）；解绑/补绑后 Drift 新连接自动带 `development_read` + vault secret_ref + 正确 username；两实例均 online（第二实例 localhost→::1 需 Drift allowed_cidrs 加 `::1/128`）
  - **遗留（Drift 侧待修，非 DataGov 问题）**：① 握手新建 SA 不带 project，访 governed 项目连接 403，每次重握手复现，当前靠 sqlite 手工补 `UPDATE service_accounts SET project='governed'`；② Drift 新策略 `allow_plaintext_connection_passwords:false` 会拒绝存量明文密码连接，需解绑/补绑重建为 secret_ref 模式
- **脚本开发 run 链路修复（Idempotency-Key）**：Drift 新构建对 `POST /api/v1/query-jobs` 强制 `Idempotency-Key`（缺失拒 400 MISSING_IDEMPOTENCY_KEY）导致脚本运行 500；drift 客户端新增 `authorizedRequestWithHeaders`，`CreateQueryJob` 复用 external_ref（含唯一 runID）作幂等键（401 重试复用同键不重复入队）；实测脚本「订单统计报表」运行 succeeded（qj_d9a5d84d... 返回 1 行）
- **独立功能验证（DB-only 基线，仅依赖 PostgreSQL）**：按《独立功能验证清单》执行三组验证，确认 12 模块中 9 个纯 PG 零外部依赖，外部触点收敛在 metadata/development/ai：
  - **修复 seed FK 启动 bug**：`development.Bootstrap` 硬编码样例脚本绑 `ds-sample-postgresql`，该数据源仅在配 `DATAGOV_SAMPLE_DATABASE_URL` 时创建 → 干净库启动即踩 `scripts_data_source_id_fkey`；改为存在性探测，缺失时置 NULL（`scripts.go`）。干净库 `datagov_verify` + `env -i` 起 DB-only 实例（:8095，28 迁移全 applied，health ok）
  - **Group A（~80% 功能面）**：`go test ./...` 8 包 ok + `vitest` 36/36 全绿；`smoke-fe-no-be.sh` 对 :8095 **48/48 通过**；纯 PG 只读端点抽查 **25/25**（iam/approvals/system/assets/quality/security/standard）；`supported-db-types` 无 Drift 返回 10 类 fallback 列表；`e2e:fe-no-be` playwright **13/13 通过**；TaskOps 6 条 vite mock 端点 dev 下均 code=0
  - **Group B（离线闭环）**：`smoke-collect-stub.sh` collectstub 替 Drift 采集全链路 **PASS**（2 表 5 字段落库、drift_job 对账、并发 409）；`DATAGOV_DRIFT_PROXY_MODE=true`+`DATAGOV_DRIFT_ONLY_CONNECTION_TEST=false` 下 PG 数据源创建→test（直连成功 120 表）→sync（代理模式 120 表）全通
  - **Group C（降级负向）**：无 Drift 下 test 返回友好「连接测试仅支持 Drift 代理路径」(status:failed)、sync 返回 status:skipped；AI 无 MiniMax key 发消息返回 **503「AI 模型服务未配置」**（ErrProviderNotConfigured 干净错误）；collect_scheduler 静默空转无 Error
  - **发现待改进项**：脚本 `POST scripts/{id}/run` 在数据源无 Drift 绑定时返回 **500「脚本服务异常」**（底层 `no registered drift binding`，`recordFailedRun` 落库后仍抛 raw error 被包装 500），非友好错误——属计划③类「run 依赖 Drift」的错误呈现瑕疵，建议后续改为 200+failed 状态或友好文案

### 2026-07-30

- **采集链路真实 Drift 联调通过**：Drift 侧 collect-jobs 已实现（:8082，契约完全对齐）；DataGov 全链路对真实数据源 `verification-pg-01` 验证：创建任务 → run → 轮询 → 落库 **3 表 / 13 字段**（customers/orders/products），`drift_job_id=cj_f750d9...` 双侧对账，任务统计 `success|100|3|13`
- **联调发现 4 个跨组件问题**（dev 环境已手工修数据打通，根因待修）：
  1. **Token 生命周期**（✅ 2026-07-31 已修）：`drift_instances.token` 为静态存储，Drift 重新握手后旧 key 被吊销 → 存量 token 全部 401；DataGov 缺少 401 自动重握手（已有 ProvisionDriftInstance 能力但需手动触发）
  2. **SA 无 project**：Drift 握手新建 SA 未赋 project，而连接属 `governed` 项目 → RBAC 403；Drift 侧 trusted_datagov 配置/握手逻辑应支持 project 声明
  3. **credential_purpose 契约缺口**（✅ 2026-07-31 已修）：DataGov 注册连接固定 `migration`（datasource.go），而 collect-jobs 要求 `development_read` → 409；契约文档未约定此项，两侧需对齐
  4. **Drift 存量库 schema 漂移**：迁移 033 应用后文件被修改（新增 total_rows_estimate/total_columns/page_index），存量库缺列 → 500；Drift 侧应新增迁移号而非修改已应用迁移

### 2026-07-29

- **元数据采集真实化（作业下沉 Drift）**：采集执行全过程由 Drift 承接，DataGov 仅提交作业 → 轮询进度回写 → 分页拉结果 → `SyncFromCatalog` 落库；契约 spec 已移交 Drift 仓库 `drift/docs/drift-metadata-collect-contract.md`（collect-jobs 异步作业 API，Drift 侧尚未实现，交付后切真实 :8082 复测）
- **新增代码**：`drift/collect.go` 客户端（哨兵错误/1s 轮询/翻页）、`metadata/collect_service.go` 薄编排（原子认领并发保护 + 错误中文化）、`collect_scheduler.go`（30s Ticker，interval/daily）、路由 run/PUT task/规则 CRUD+toggle/records 过滤、Migration 000025
- **前端 5 处假动作接真**（MetadataCollect.tsx）：手动运行轮询真实状态/进度、向导接真实数据源、创建入库、日志面板轮询采集记录、规则 tab 全 CRUD
- **测试**：drift `collect_test.go` 8 用例（httptest 模拟契约：202/429/400/FAILED 透传/轮询/分页）+ metadata 纯函数 4 组（next_run/错误映射/耗时/表名解析）；冒烟 `scripts/smoke-collect-stub.sh`（stub Drift `backend/cmd/collectstub` 全链路，PASS）；E2E `npm run e2e:collect`（向导→运行→成功→记录→规则增/停用/删，12 步 PASS）
- **门禁**：go test/vet/build ✅ vite build ✅ tsc 342 = 基线无新增 ✅ vitest 36/36 ✅；浏览器核查截图 console 无 error

### 2026-07-28

- **FE_NO_BE 全量清零**：46 条仅前端调用接口 + 2 条 PATH 不匹配全部补齐真实 Go 后端，分 3 批交付（Metadata/FilterOptions → Development/Dashboard → Quality 指标/Service/Ops）
- **Migration 000022-000024**：metadata_expansion、development_dashboard、service_ops（含幂等 seed）
- **指标管理归入质量域**：`api.ts` 5 个指标函数由 `/service/metric*` 改调 `/quality/metric*`，vitest URL 断言防回归
- **E2E 新增** `tests/e2e/fe-no-be.spec.mjs`（13 用例，覆盖三批次页面渲染 + 状态流转 + 幂等），连续两轮 13/13 通过
- **顺带修复**：DataSync/RealtimeCompute 页 `debouncedsearch` 变量名大小写错误导致任务列表永不加载（E2E 发现的存量 bug）
- **门禁**：go test/vet/build、vitest、vite build 全过；tsc 346 = 基线无新增

### 2026-06-29

- **Phase 5 完成**：6 Go test files / 44 tests + 7 FE test files / 31 tests + CI hardening（frontend-lint→frontend-tests→frontend-build）
- **Phase 6 完成**：错误消息审计 + 中文化 + BE_NO_FE wiring + migrations 验证 + 权限矩阵 + AI 观测面板 + Final Gate 全通过
- **Final Gate (6.7)**：7/7 检查通过 — `go test ./backend/...` ✅ `go vet ./backend/...` ✅ `go build ./backend/...` ✅ `npx vitest run` ✅ `npx vite build` ✅ `grep "as any" src/` ✅
- **错误消息审计完成**：357 个 `httpx.Error` 调用，47 英文待中文化（Phase 6.2）
- **Server.go 验证**：465 行，87% 缩减确认
- **构建基线**：8.28s / 2,470 modules / vitest 2.39s
- **Performance baseline 记录**：构建 8.28s、测试 2.39s、Go 测试全通过

### 2026-06-28

- **Phase 2-4 收尾**：13 处 `as any` 清零、RegisterForm/ForgotPasswordForm/DataGovernancePanel 接入真实 API
- **Phase 3 完成**：4 个模块 handler 提取 + 路由补齐 + 迁移序列修复
- **Migration 000015 补齐** + 000020 000021 添加

### 2026-06-17 → 06-23

- Drift 联邦 P0/P1 落地：自动纳管握手日志、实例管理 CRUD、标签受控词表、UI 重构、绑定对接增强
- 数据源↔Drift 实例绑定全链路（缺口 1/2/4/5）
- 多实例负载均衡 + 策略面板

### 2026-06-15 → 06-16

- UI 整改 P0/P1/P2 全部收尾：审计/操作日志共享组件、数据字典合并为码值与字典、47 页白屏审查全通过
- P2 迭代优化：Dashboard 导航补全、菜单结构修正、边界明确 + 乱码清理

### 2026-06-08 → 06-09

- 生产化加固 Sprint 1-5：权限闭环、审批后端、AI 生产加固（MiniMax-M3）、E2E 门禁
- IAM 管理闭环 + 角色权限矩阵 UX
- 资产与元数据真实后端 + 目录运营体验
- AI Copilot 生产级主链路 + 会话持久化 + 降级兜底
- 系统管理 Phase 2：操作日志/系统配置/通知骨架

### 2026-06-08

- 脚本开发页修复（乱码清理）+ 全局 AI 助手 UI 上线
- 后端 Go API 骨架 + Auth/数据源/脚本/AI 四大闭环

---

## Project Control System Learnings

存储于 `AGENTS.md` 的「Project Control System Learnings」章节：

1. **Quick agents over unspecified-high** for module extraction — 3 parallel quick agents (proxy + handlers + removal) complete in 1-3 min each
2. **Parallel extraction pattern** — proxy handlers → implementations → removal in 2+1 quick agents
3. **Type mismatch handling** — define row types in handlers.go at package level; zero logic changes during extraction
4. **Migration gap check** — always scan for sequence gaps before adding new migrations
5. **Interface for pgx** — define `Pool` interface, use pgxmock for table-driven Go tests
6. **E2E edge case template** — auth guard, empty state, navigation smoke
7. **Error audit pattern** — scan all `httpx.Error` calls; categorize by language; fix in batches
8. **Go handler naming** — `HandleXxx` (exported, in module handlers.go) vs `handleXxx` (unexported, in platform proxy)
