# Goal: 系统管理二阶段真实后端化

**生成日期**：2026-06-09  
**复杂度**：Medium-High  
**适用范围**：Go 后端、PostgreSQL migration、系统管理前端页面、MSW fallback、API smoke、Playwright 核心路径  
**推荐目标**：完成 DataGov 系统管理二阶段：优先将操作日志与系统配置中心接入真实 Go 后端，通知管理先形成生产级接口骨架与平台库记录，不接真实外部发送通道；让系统管理从“能看 IAM”推进到“能审计、能配置、能运营通知”。

## 1. 可直接用于 Goal 的目标语句

在 `D:\devops\DataGov` 中完成系统管理二阶段真实后端化：基于现有账号密码登录、`system:manage` 权限、`audit_events` 审计表、系统管理页面和 MSW mock，新增操作日志真实查询与导出记录、系统配置参数/运行开关/配置变更真实接口，并为通知模板、订阅、渠道、消息记录建立后端接口骨架和数据库模型。所有新增能力必须经过权限校验、迁移管理、endpoint 状态登记、API smoke 和 Playwright 验收；不接入真实短信、邮件、企业微信等外部发送服务，不把密钥写入仓库。

## 2. 背景与现状基线

### 已完成能力

- 登录、会话、当前用户与权限已经由 Go 后端提供。
- 系统管理中的用户管理、角色管理、组织管理已接入真实后端。
- 角色权限矩阵已支持真实读取与保存，管理员角色受保护。
- 后端已有 `audit_events`、`login_events`、IAM 相关表，可作为操作日志真实化地基。
- `src/pages/system/OperationLog.tsx`、`SystemConfig.tsx`、`NotificationManage.tsx` 已有完整工作台 UI 与服务函数。
- `src/services/api.ts` 已定义 `/system/operation-log-*`、`/system/config-*`、`/system/notification-*` 相关调用。
- MSW 仍为操作日志、系统配置、通知管理提供主要模拟数据。

### 核心短板

- 操作日志页面仍主要依赖 mock，审计事件无法按真实后端查询、过滤、归档和导出。
- 系统配置中心没有平台库模型，运行开关和参数变更无法审计。
- 通知管理缺少真实模板、订阅、渠道、消息记录表，无法支撑后续审批/AI/质量等模块通知。
- 系统管理接口状态矩阵仍不够细，已真实化与 mock-only 边界不清晰。
- smoke 与 Playwright 尚未覆盖操作日志、系统配置、通知管理。

## 3. 范围与非目标

### 本阶段必须完成

- 操作日志真实后端主链路：概览、事件列表、对象聚合、差异摘要、导出记录、事件状态处理。
- 系统配置真实后端主链路：配置参数、运行开关、集成配置摘要、环境策略、配置变更记录。
- 通知管理接口骨架：模板、订阅、渠道、消息记录、状态变更，默认不发送真实通知。
- 前端系统管理三页默认 passthrough 到 Go 后端，并保留 `VITE_REAL_SYSTEM_MANAGEMENT=false` 的 MSW fallback。
- API smoke 覆盖操作日志、系统配置和通知管理关键接口。
- Playwright 核心路径覆盖操作日志、系统配置、通知管理页面不白屏。
- `PROJECT_STATUS.md`、`docs/api-docs/endpoint-status.md`、`docs/local-development.md` 同步更新。

### 本阶段不做

- 不接真实短信、邮件、企业微信、飞书、钉钉等外部发送通道。
- 不实现复杂 SIEM、全文检索集群或审计日志冷热分层。
- 不让系统配置直接改写 `.env.local`、真实密钥或运行时进程环境变量。
- 不实现危险开关的即时热生效；运行开关可记录和展示，生效动作后续单独设计。
- 不把数据库密码、MiniMax token、通知通道 secret 写入代码、文档或 mock。

## 4. 目标架构

```mermaid
flowchart LR
  UI["系统管理页面"] --> API["src/services/api.ts"]
  API --> Go["Go system handlers"]
  Go --> Auth["system:manage 权限校验"]
  Go --> AuditSvc["OperationLog Service"]
  Go --> ConfigSvc["SystemConfig Service"]
  Go --> NotifySvc["Notification Service"]
  AuditSvc --> DB["PostgreSQL 平台库"]
  ConfigSvc --> DB
  NotifySvc --> DB
  Go --> AuditEvent["audit_events 写入"]
  NotifySvc -. "未来 TODO" .-> Sender["外部通知发送器"]
  API -. "显式 fallback" .-> MSW["MSW Mock"]
```

## 5. 设计原则

- **Audit first**：系统管理动作必须能被审计，至少写入 `audit_events` 或配置变更表。
- **Safe config**：配置中心第一阶段只管理平台库参数和运行开关记录，不直接改写真实 secret。
- **No secret echo**：集成配置和通知渠道只展示脱敏摘要，不回传密钥。
- **Mock as fallback**：真实接口默认优先；MSW 仅用于本地降级和未完成能力兜底。
- **Granular later, safe now**：本阶段可继续使用 `system:manage`；后续可拆 `system:audit:read`、`system:config:manage`、`system:notification:manage`。
- **Small and demoable**：每个 Sprint 都必须能单独跑 smoke 与页面路径验证。

## 6. Sprint 1: 操作日志真实后端

**Goal**：让管理员可以基于真实 `audit_events` 和 `login_events` 查看平台操作日志、风险事件、对象聚合、差异摘要和导出记录。

**Demo/Validation**：

- 登录管理员账号，进入系统管理 / 操作日志。
- 能看到真实后端返回的操作事件列表、风险概览、对象分布和导出记录。
- 调用事件状态处理接口后刷新仍一致。
- API smoke 覆盖操作日志概览、列表、导出创建。

### Task 1.1: 操作日志数据模型补齐

- **Location**: `backend/migrations/000008_system_management_phase2.sql`
- **Description**: 在已有 `audit_events` 基础上新增操作日志状态/风险补充字段或扩展表，例如 `system_operation_log_marks`、`system_operation_log_exports`、`system_operation_log_diffs`。
- **Dependencies**: 已有 `audit_events`、`login_events`
- **Acceptance Criteria**:
  - 迁移可重复执行。
  - 已有审计事件无需重建即可被查询。
  - 导出记录不保存真实文件内容，只保存请求参数、状态和创建人。
- **Validation**:
  - `go run ./cmd/datagov-api --migrate-only`
  - `go run ./cmd/datagov-api --check-migrations`

### Task 1.2: 操作日志 Go Service

- **Location**: `backend/internal/modules/system` 或 `backend/internal/modules/iam/system.go` 拆分后的系统模块
- **Description**: 实现操作日志概览、事件列表、对象聚合、差异摘要、导出记录、创建导出、事件状态更新。
- **Dependencies**: Task 1.1
- **Acceptance Criteria**:
  - 支持 `keyword`、`risk`、`result` 过滤。
  - 列表返回字段兼容 `src/pages/system/OperationLog.tsx`。
  - 状态更新写入审计事件或 mark 表。
  - 导出接口只创建导出任务记录，不生成真实文件。
- **Validation**:
  - `go test ./...`
  - 手动调用 `/api/v1/system/operation-log-events`

### Task 1.3: 操作日志 Handler 与路由

- **Location**: `backend/internal/platform/server/system.go`, `backend/internal/platform/server/server.go`
- **Description**: 增加 `/api/v1/system/operation-log-*` 真实接口，全部使用 `system:manage` 权限校验。
- **Dependencies**: Task 1.2
- **Acceptance Criteria**:
  - 未登录返回 401。
  - 无 `system:manage` 返回 403。
  - 错误响应中文清晰，不泄露 SQL 或连接信息。
- **Validation**:
  - `scripts/smoke-api.ps1`

### Task 1.4: 前端 passthrough 与页面验证

- **Location**: `src/mock/handlers.ts`, `vite.config.ts`, `tests/e2e/core-path.mjs`
- **Description**: 操作日志相关 MSW handler 默认 passthrough；Playwright 打开操作日志页面并检查关键文本。
- **Dependencies**: Task 1.3
- **Acceptance Criteria**:
  - `VITE_REAL_SYSTEM_MANAGEMENT !== 'false'` 时走 Go 后端。
  - 页面无白屏、无控制台错误。
  - 搜索/筛选至少触发一次真实接口。
- **Validation**:
  - `npx.cmd vite build --emptyOutDir=false`
  - `npm run e2e:core`

## 7. Sprint 2: 系统配置中心真实后端

**Goal**：让系统配置、运行开关、环境策略和配置变更记录进入平台库，支撑后续运维治理。

**Demo/Validation**：

- 管理员进入系统配置页，查看配置参数、运行开关、集成摘要、环境策略和变更记录。
- 启停参数或运行开关后生成变更记录。
- 配置变更审批状态可流转为待复核、已批准、已驳回。

### Task 2.1: 配置中心数据模型

- **Location**: `backend/migrations/000008_system_management_phase2.sql`
- **Description**: 新增 `system_config_params`、`system_runtime_switches`、`system_config_integrations`、`system_environment_policies`、`system_config_changes`。
- **Dependencies**: Sprint 1 migration 可合并同一文件
- **Acceptance Criteria**:
  - 参数含 `key`、`value_masked`、`category`、`status`、`owner`、`description`。
  - 密钥类配置只存脱敏值或 secretRef，不存明文。
  - 运行开关记录当前状态和预期影响，不保证即时热生效。
- **Validation**:
  - migration check

### Task 2.2: 配置中心 Go Service

- **Location**: `backend/internal/modules/system`
- **Description**: 实现配置概览、参数列表、参数状态更新、集成摘要、运行开关列表、运行开关状态更新、环境策略、配置变更列表与状态更新。
- **Dependencies**: Task 2.1
- **Acceptance Criteria**:
  - 返回字段兼容 `SystemConfig.tsx`。
  - 参数/开关状态变更生成 `system_config_changes` 记录。
  - 敏感配置不返回明文值。
- **Validation**:
  - Go test
  - API smoke

### Task 2.3: 前端系统配置真实接入

- **Location**: `src/mock/handlers.ts`, `src/pages/system/SystemConfig.tsx`, `src/services/api.ts`
- **Description**: 复用现有服务函数，MSW 默认 passthrough；必要时调整页面空状态和错误兜底。
- **Dependencies**: Task 2.2
- **Acceptance Criteria**:
  - 参数列表来自真实后端。
  - 运行开关状态变更后 UI 立即更新。
  - 变更记录审批状态更新后刷新仍一致。
- **Validation**:
  - Vite build
  - Playwright 系统配置路径

## 8. Sprint 3: 通知管理接口骨架

**Goal**：建立通知模板、订阅、渠道和消息记录的后端模型，为后续审批、质量、AI、任务运维通知打地基。

**Demo/Validation**：

- 管理员进入通知管理页，查看模板、订阅、渠道、消息记录。
- 模板启停和消息状态处理可持久化。
- 页面明确展示“发送通道为占位/未接真实发送器”。

### Task 3.1: 通知管理数据模型

- **Location**: `backend/migrations/000008_system_management_phase2.sql`
- **Description**: 新增 `notification_templates`、`notification_subscriptions`、`notification_channels`、`notification_messages`。
- **Dependencies**: 无，可与 Sprint 2 同 migration
- **Acceptance Criteria**:
  - 模板支持状态、变量、场景、优先级。
  - 渠道只保存类型、状态、脱敏 endpoint 或 secretRef。
  - 消息记录保存发送意图、状态、错误摘要，不保存敏感正文。
- **Validation**:
  - migration check

### Task 3.2: 通知管理 API 骨架

- **Location**: `backend/internal/modules/system`, `backend/internal/platform/server/system.go`
- **Description**: 实现通知概览、模板列表/状态、订阅列表、渠道列表、消息列表/状态。
- **Dependencies**: Task 3.1
- **Acceptance Criteria**:
  - 接口兼容 `NotificationManage.tsx`。
  - 状态变更写审计。
  - 不调用任何外部发送服务。
- **Validation**:
  - API smoke 增加 notification endpoints。

### Task 3.3: 通知页面真实优先

- **Location**: `src/mock/handlers.ts`, `tests/e2e/core-path.mjs`
- **Description**: 通知管理相关 handler 默认 passthrough；Playwright 打开通知管理页并检查模板/渠道/消息区域。
- **Dependencies**: Task 3.2
- **Acceptance Criteria**:
  - 页面无白屏。
  - 模板启停能调用真实后端。
  - 当真实发送器未接入时，UI 不误导为已真实发送。
- **Validation**:
  - Vite build
  - Playwright

## 9. Sprint 4: IAM 运营动作补强

**Goal**：在已完成用户/角色/组织读取和状态变更的基础上，补齐最小运营动作。

**Demo/Validation**：

- 管理员可以创建用户、绑定角色、重置开发期初始密码占位。
- 角色成员关系可调整。
- 组织与用户/角色关系能够被审计。

### Task 4.1: 用户创建与角色绑定

- **Location**: `backend/internal/modules/iam`, `backend/internal/platform/server/system.go`, `src/pages/system/UserManage.tsx`
- **Description**: 增加创建用户、更新用户角色、重置密码占位接口；前端可先用弹窗或抽屉承载。
- **Dependencies**: Sprint 1-3 可并行之后做
- **Acceptance Criteria**:
  - 密码只返回一次性占位提示，不返回 hash。
  - 用户禁用后新鉴权失败。
  - 角色绑定变更写审计。
- **Validation**:
  - Go test + smoke

### Task 4.2: 角色成员维护

- **Location**: `backend/internal/modules/iam/system.go`, `src/pages/system/RoleManage.tsx`
- **Description**: 支持角色成员添加/移除，保护 `role-admin` 最少保留一个可用管理员。
- **Dependencies**: Task 4.1
- **Acceptance Criteria**:
  - 不能移除最后一个管理员。
  - 不能把管理员角色置为无 `platform:*`。
  - 成员调整后角色详情刷新一致。
- **Validation**:
  - API smoke + Playwright 角色页

## 10. Testing Strategy

每个 Sprint 必跑：

- `go test ./...`
- `npx.cmd vite build --emptyOutDir=false`
- `go run ./cmd/datagov-api --check-migrations`

真实接口变更必跑：

- `.\scripts\smoke-api.ps1`
- `npm run e2e:core`

建议新增 smoke 覆盖：

- `GET /api/v1/system/operation-log-overview`
- `GET /api/v1/system/operation-log-events`
- `POST /api/v1/system/operation-log-exports`
- `GET /api/v1/system/config-overview`
- `GET /api/v1/system/config-params`
- `POST /api/v1/system/runtime-switches/{id}/status`
- `GET /api/v1/system/notification-overview`
- `GET /api/v1/system/notification-templates`

## 11. Documentation Updates

完成编码时同步更新：

- `PROJECT_STATUS.md`
- `docs/api-docs/endpoint-status.md`
- `docs/local-development.md`
- 如新增权限点，更新权限矩阵相关文档或 IAM seed。

## 12. Potential Risks & Gotchas

- **系统配置误导为热生效**：第一阶段只记录状态和变更，不承诺所有开关立即改变运行行为。
- **密钥泄露**：配置中心、通知渠道、集成配置不得返回真实 secret；只返回脱敏值或 secretRef。
- **审计事件不足**：历史 `audit_events` 可能 details 不完整，页面需要有空字段兜底。
- **通知通道误用**：接口骨架不得调用真实外部发送；避免开发期误发消息。
- **权限过粗**：先用 `system:manage` 保安全，后续再拆细粒度权限，避免半成品权限绕过。
- **Mock 分叉**：每个真实接口落地后，MSW handler 必须默认 passthrough，并保留显式 fallback。

## 13. Rollback Plan

- 数据库迁移只新增表和种子，不删除已有表；如需回滚，前端可将 `VITE_REAL_SYSTEM_MANAGEMENT=false` 暂时切回 MSW。
- 后端路由问题可临时移除新增 `/api/v1/system/operation-log-*`、`config-*`、`notification-*` 路由。
- 前端页面异常时保持 ErrorFallback，不影响已真实化的用户/角色/组织管理。
- 外部通知发送器未接入不影响本阶段验收。

## 14. Recommended First Coding Slice

优先执行：

1. `000008_system_management_phase2.sql`：操作日志补充表 + 系统配置表 + 通知骨架表。
2. 新建 `backend/internal/modules/system`，先实现操作日志 service。
3. 接入 `OperationLog.tsx` 真实后端。
4. 扩展 smoke 和 Playwright。

原因：操作日志已有 `audit_events` 基础，最容易形成可演示闭环，也能为后续配置/通知动作提供审计支撑。
