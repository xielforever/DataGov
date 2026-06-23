# 技术设计：Drift 执行与元数据同步闭环

**文档版本**：1.0  
**生成日期**：2026-06-18  
**状态**：设计稿（待评审）  
**前置条件**：DataGov 已具备数据源 CRUD、Drift 实例注册/握手纳管、`datasource_drift_bindings` 绑定与连接测试  
**关联文档**：

- `docs/data_proxy/CONTRACT.md` — Drift / Vault 三方契约
- `docs/data_proxy/plan_drift_federation.md` — 联邦拓扑
- `docs/connector-gateway-contract.md` — 长期元数据采集契约（本设计为 Drift 直连 v1，Gateway 为 v2）
- `docs/api-docs/endpoint-status.md` — 接口状态矩阵（实现后须同步更新）

---

## 1. 背景与目标

### 1.1 问题陈述

在对标阿里云 DataWorks、腾讯云 WeData 等平台的评估中，DataGov 在 **L1 产品形态**（菜单/页面）已接近商业骨架，但 **L3 执行层**（脚本运行、元数据同步、质量阻断）几乎空白：

| 能力 | 当前实现 | 用户感知 |
|------|----------|----------|
| 脚本 Run | `scripts.go` 写入 canned logs | ScriptDev 有结果集 UI，但数据为占位 |
| 数据源 Sync | `metadata_sync_runs` 仅 `queued` | 资产目录依赖 seed，与真实源脱节 |
| 脚本 Publish | 返回随机 `approvalId`，不写库 | 审批中心与开发流程割裂 |
| 数据预览 | 前端 toast | 数据源详情无法浏览 |
| 元数据采集 | 前端 toast 假创建 | 采集页不可运营 |

**已有资产**：数据源已注册、Drift 实例已通过握手纳管、MySQL/PostgreSQL 数据源可绑定 Drift 并完成连接测试（`testViaDrift` → `FindConnectionByName` → `TestConnection`）。

### 1.2 设计目标（本阶段）

在 **不新建独立调度/ETL 引擎** 的前提下，利用 Drift 数据面已有 API，打通三条主链路：

```
G1  数据源 --[Sync]--> 平台库 asset_tables/asset_columns --> 数据目录
G2  脚本   --[Run]-->  Drift Query Job --> script_runs 结果集 --> ScriptDev
G3  脚本   --[Publish]--> approval_requests --> 审批通过 --> status=published
```

附加：

- G4 数据源详情 **数据预览**（Drift Sample API）
- G5 元数据采集页 **薄层真实化**（创建任务 = 触发 Sync）
- G6 数据源页 **UI 补线**（sync 历史、状态变更）

### 1.3 非目标（本阶段明确不做）

- 任务编排 / 周期调度 / 补数据引擎
- 数据质量规则执行与调度阻断
- Connector Gateway 完整实现（保留契约，v2 迁移）
- Python/Shell 脚本在 Drift 上执行（首期仅 SQL 类脚本）
- 字段级血缘自动解析（仍用平台库 `lineage_edges`）
- 多工作空间 / Dev-Prod 环境隔离
- 编辑数据源时 Drift 绑定调整（缺口 3，单列后续迭代）

---

## 2. 架构总览

### 2.1 组件关系

```
┌─────────────────────────────────────────────────────────────────┐
│                     DataGov 控制面 (Go API)                      │
│  metadata.Service          development.Service    approvals     │
│       │                           │                    ▲         │
│       │ SyncDataSource            │ RunScript          │ Create  │
│       │ PreviewData               │ PublishScript ───┘         │
│       ▼                           ▼                              │
│  drift.Client  ────────────────────────────────────────────────  │
└───────┬─────────────────────────────────────────────────────────┘
        │ Bearer drift_instances.token (role: datagov_service)
        ▼
┌─────────────────────────────────────────────────────────────────┐
│              Drift 实例 (每环境/地域独立部署)                      │
│  POST /api/v1/query-jobs          ← SQL 只读执行                  │
│  GET  /api/v1/connections/{id}/tables                           │
│  GET  /api/v1/connections/{id}/tables/{name}/columns            │
│  POST /api/v1/connections/{id}/tables/{name}/sample             │
└───────┬─────────────────────────────────────────────────────────┘
        │ secret_ref → mini-vault
        ▼
   目标 MySQL / PostgreSQL
```

### 2.2 路由解析（复用既有模式）

所有 Drift 调用遵循 `metadata/datasource.go` 已有 **绑定轮询** 模式：

1. 读 `datasource_drift_bindings WHERE register_status='registered'`
2. 按绑定顺序尝试；失败切换下一实例
3. `FindConnectionByName(inst, binding.conn_name)` → 得到 Drift `connection_id`（int64）
4. 用该 `connection_id` 调用 tables / query-jobs / sample

**conn_name 约定**（已有）：`datagov_<dataSourceId>`（见 `registerWithDrift`）。

### 2.3 Drift Token 权限

联邦握手返回的 `datagov_service` 角色默认 scopes 已包含（`drift/internal/pkg/auth/auth.go`）：

- `connections:read/write`
- `catalog:read`
- `data:sample`
- `query:run` / `query:read` / `query:cancel`

**前置检查**：若实例 token 为手动粘贴且 scope 不足，Run/Sync 应返回可操作错误「请重新握手纳管或更新 Drift 服务账号权限」。

---

## 3. Drift API 映射

### 3.1 Query Job（脚本运行 &  adhoc SQL）

| Drift 端点 | 方法 | 用途 |
|------------|------|------|
| `/api/v1/query-jobs` | POST | 提交 SQL，返回 202 + `query_job_id` |
| `/api/v1/query-jobs/{id}` | GET | 轮询状态（PENDING/RUNNING/SUCCEEDED/FAILED） |
| `/api/v1/query-jobs/{id}/results` | GET | 取结果页 `items[]`（每页最多 50 行） |
| `/api/v1/query-jobs/{id}/events` | GET | 可选：写入 script_runs logs |

**Create 请求体**（`drift/internal/api/query_job_handler.go`）：

```json
{
  "connection_id": 123,
  "sql": "SELECT ... LIMIT 20",
  "dialect": "postgresql",
  "limit": 100,
  "external_ref": "datagov:run:run_abc123"
}
```

**约束**（Drift 侧强制执行，DataGov 须透传友好错误）：

- 仅 **只读 SQL**（`classifyDevelopmentSQL` 拒绝 DML/DDL）
- `dialect` 须与 connection `db_type` 一致
- 默认 effective limit **100**，最大 **100**
- 单 connection 并发 active jobs ≤ **2**
- 执行超时 **30s**

### 3.2 表发现（元数据 Sync）

| Drift 端点 | 方法 | 用途 |
|------------|------|------|
| `/api/v1/connections/{id}/tables` | GET | 库内表名列表 `items[]` |
| `/api/v1/connections/{id}/tables/{name}/columns` | GET | 列元数据 `items[]` |

**PG 表名格式**：Drift `getTables` 返回 `schema.table` 或裸表名（实现为 information_schema 查询）；DataGov 解析时：

- 含 `.` → 拆为 `schema_name` + `name`
- 否则 → `schema_name = 'public'`（PG）或当前 database（MySQL）

### 3.3 数据预览（Sample）

| Drift 端点 | 方法 | 用途 |
|------------|------|------|
| `/api/v1/connections/{id}/tables/{name}/sample` | POST | 采样行，支持脱敏 |

**请求体**：

```json
{
  "limit": 50,
  "mode": "first_rows"
}
```

**响应**：`items[]`、`row_count`、`truncated`、`masking` 决策（Drift 内置敏感列脱敏）。

---

## 4. 功能设计

### 4.1 G1 — 元数据 Sync（`SyncDataSource` 增强）

#### 4.1.1 流程

```
POST /metadata/data-sources/{id}/sync
  → 创建 metadata_sync_runs (status=running)
  → 更新 data_sources.status=syncing
  → resolveDriftBinding → connection_id
  → drift.ListTables(connection_id)
  → 对每个表（可配置上限，默认 500）:
       drift.GetTableColumns(connection_id, table)
       upsert asset_tables + asset_columns
  → 更新 data_sources.table_count, last_sync_time, status=online
  → metadata_sync_runs.status=succeeded|failed
```

#### 4.1.2 资产 ID 与唯一键

`asset_tables` 已有约束：`UNIQUE (source_name, database_name, name)`。

| 字段 | 赋值规则 |
|------|----------|
| `id` | 稳定 ID：`asset_{dsId}_{schema}_{table}`（非法字符替换为 `_`） |
| `source_name` | `data_sources.name` |
| `source_type` | `data_sources.type` |
| `database_name` | `data_sources.database_name` |
| `schema_name` | 解析自 Drift 表名 |
| `name` | 表名（不含 schema） |
| `field_count` | columns 数量 |
| `layer` | 默认 `ODS`（同步不入仓分层推断，后续可规则化） |
| `owner` | 继承 `data_sources.owner` |

**列 ID**：`col_{assetId}_{columnName}`

#### 4.1.3 删除策略

- **软标记**：Sync 时不在 Drift 列表中的表 → `asset_tables.status = 'stale'`（不物理删除，保留血缘引用）
- 新出现的表 → insert 或 revive `status='active'`

#### 4.1.4 不支持 Drift 的类型

`Type` 非 MySQL/PostgreSQL，或无任何 `registered` 绑定：

- 保持现有行为：仅写 `queued` + message「该类型暂未接入 Drift，仅登记元数据」
- HTTP 200，但 `status=skipped`（扩展 SyncRun 响应）

#### 4.1.5 同步模式

| 模式 | 行为 |
|------|------|
| **sync**（默认） | 同步执行，HTTP 请求内完成（表数上限保护） |
| **async**（v1.1 可选） | 仅写 queued，后台 goroutine 执行（表数 > 200 时建议） |

**v1 采用同步模式**，单源表数上限 **500**，超出则 `partial` 成功并在 message 说明。

#### 4.1.6 新增/扩展 API

| 端点 | 变更 |
|------|------|
| `POST /api/v1/metadata/data-sources/{id}/sync` | 行为从 placeholder → Drift 执行 |
| `GET /api/v1/metadata/data-sources/{id}/sync-runs` | **新增**：最近 N 次同步记录 |

**SyncRun 响应扩展**：

```json
{
  "id": "sync_xxx",
  "dataSourceId": "ds_xxx",
  "status": "succeeded",
  "message": "同步 42 张表，0 张标记 stale",
  "startedAt": "...",
  "finishedAt": "...",
  "summary": {
    "tablesDiscovered": 42,
    "tablesUpserted": 42,
    "columnsUpserted": 318,
    "tablesStale": 0,
    "driftInstanceId": "drift_xxx",
    "driftConnectionId": 7
  }
}
```

**DB 扩展**（migration `000012`）：`metadata_sync_runs.summary jsonb NOT NULL DEFAULT '{}'`、`finished_at` 已有。

---

### 4.2 G2 — 脚本 Run（`RunScript` 增强）

#### 4.2.1 前置条件

| 条件 | 失败提示 |
|------|----------|
| 脚本 `type` 为 `sql`（或 scriptType 含 `-sql`） | 「当前仅支持 SQL 脚本执行」 |
| `data_source_id` 非空 | 「请先为脚本选择数据源」 |
| 数据源有 registered Drift 绑定 | 「数据源未绑定 Drift，请先在数据源管理中补绑」 |
| SQL 非空 | 「脚本内容为空」 |

非 SQL（python/shell）：v1 返回 400 + 明确说明，保留 MSW/占位文案不变。

#### 4.2.2 流程

```
POST /development/scripts/{id}/run
  → script_runs INSERT status=running
  → resolve binding → connection_id
  → drift.CreateQueryJob(sql, dialect, limit=100, external_ref=runId)
  → poll GetQueryJob (max 35s, interval 500ms)
  → on SUCCEEDED: GetQueryJobResults → result_preview
  → on FAILED: logs 含 Drift error + findings
  → UPDATE script_runs
```

#### 4.2.3 dialect 映射

| script.dialect / scriptType | Drift dialect |
|----------------------------|---------------|
| `postgresql`, `postgresql-sql` | `postgresql` |
| `mysql`, `mysql-sql` | `mysql` |
| 其他 | 400 不支持 |

#### 4.2.4 结果映射

Drift `items[]` 直接写入 `RunResult.Data`（`[]map[string]any`），ScriptDev 结果集 Tab 无需改结构。

`script_runs` 扩展（migration）：

- `drift_query_job_id text`
- `drift_instance_id text`
- `error_message text`

#### 4.2.5 并发与取消

- 同一脚本重复 Run：允许（新 run 记录）
- v1 不暴露 Cancel；Drift 429 时提示「Drift 查询并发已满，请稍后重试」

---

### 4.3 G3 — 发布审批闭环（`PublishScript` + `Process`）

#### 4.3.1 PublishScript 变更

```
POST /development/scripts/{id}/publish
  → 校验脚本非 folder、content 非空
  → approvals.Service.Create({
       moduleType: "development_publish",
       title: "发布脚本：{name} v{version}",
       applicant: currentUser,
       payload: { scriptId, scriptName, version, dialect, dataSourceId }
     })
  → scripts.status = 'approving'
  → 返回真实 approvalId
```

#### 4.3.2 approvals.Service 新增 Create

```go
func (s *Service) Create(ctx context.Context, req CreateApprovalRequest, applicant iam.UserProfile) (Approval, error)
```

写入 `approval_requests`，`status=pending`。

#### 4.3.3 Process 回调

`approvals.Process` 成功后，若 `module_type == development_publish`：

- `approve` → `scripts.status = 'published'`
- `reject` → `scripts.status = 'draft'`

通过 **轻量回调** 在 `server/approvals.go` handler 内调用 `development.Service.ApplyPublishDecision`，避免循环依赖（interfaces 或同 package orchestration）。

#### 4.3.4 前端

- ScriptDev publish 成功后 toast 含审批单号，可选 `navigateTo('approvals-todos')`
- ApprovalCenter 对 `development_publish` 展示 scriptName / version

---

### 4.4 G4 — 数据预览

#### 4.4.1 新 API

```
POST /api/v1/metadata/data-sources/{id}/preview
Body: { "table": "public.orders", "limit": 50 }
Response: { items, columns, rowCount, truncated, masking, driftInstanceId }
```

权限：`metadata:data_sources:read`（v1）或新增 `metadata:data_sources:preview`（v1.1）。

#### 4.4.2 实现

- 解析 `table` 参数为 Drift path param `:name`（URL encode）
- 调用 Drift Sample API
- **不持久化**预览结果；不写 audit 样本值（仅记 audit_event：谁对哪张表做了 preview）

#### 4.4.3 前端 DataSource.tsx

- 「浏览数据」→ 抽屉内表选择（来自 sync 后的 catalog 或简易 schema.table 输入）
- 展示 Drift 返回的 `items` 表格

---

### 4.5 G5 — 元数据采集页薄层真实化

#### 4.5.1 策略

不新建独立采集引擎；**采集任务 = 对某数据源的 Sync 包装**。

| 原 Mock | 新行为 |
|---------|--------|
| `POST /metadata/collect-tasks`（MSW） | **新增** `POST /api/v1/metadata/collect-tasks` → 内部调 `SyncDataSource` |
| `fetchCollectRecords` | 读 `metadata_sync_runs` JOIN `data_sources` |
| MetadataCollect 创建 wizard | 调真实 API |

#### 4.5.2 collect-tasks 表（可选 v1）

**方案 A（推荐 v1）**：不新建表，collect-tasks 列表直接聚合 `metadata_sync_runs` + 虚拟 task name = 数据源名。

**方案 B（v1.1）**：新建 `metadata_collect_tasks` 关联 `data_source_id`、cron（后续）。

v1 采用 **方案 A**，减少 migration 面。

---

### 4.6 G6 — 数据源 UI 补线

| 操作 | API | UI 位置 |
|------|-----|---------|
| 同步 | 已有 `syncMetadataDataSource` | 列表行操作 + 详情主按钮 |
| 同步历史 | 新增 `GET .../sync-runs` | 详情抽屉新区块 |
| 状态变更 | 已有 `updateMetadataDataSourceStatus` | 详情更多菜单 |

移除 placeholder toast：「更多操作将在后续接入」「数据浏览能力将在目录详情中接入」→ 接 G4/G6。

---

## 5. drift.Client 扩展

新增文件方法（`backend/internal/platform/drift/client.go` + `query.go` / `catalog.go`）：

| 方法 | Drift API |
|------|-----------|
| `FindConnectionByName` | 已有 |
| `CreateQueryJob(ctx, inst, req)` | POST query-jobs |
| `GetQueryJob(ctx, inst, jobID)` | GET query-jobs/{id} |
| `GetQueryJobResults(ctx, inst, jobID, cursor)` | GET results |
| `ListTables(ctx, inst, connectionID)` | GET connections/{id}/tables |
| `GetTableColumns(ctx, inst, connectionID, table)` | GET .../columns |
| `SampleTable(ctx, inst, connectionID, table, req)` | POST .../sample |

**共享 helper**：

```go
// ResolveConnectionID 在指定实例上按 conn_name 解析 Drift connection_id
func (c *Client) ResolveConnectionID(ctx context.Context, inst Instance, connName string) (int64, error)
```

**HTTP 超时**：

- Query job 创建：10s
- Poll 总时长：35s（由 service 层控制）
- ListTables/GetColumns：30s（大库保护）

**错误映射**（写入 `writeMetadataError` / `writeDevelopmentError`）：

| Drift 错误 | HTTP | 中文 |
|------------|------|------|
| SQL_REJECTED | 400 | SQL 未通过 Drift 只读校验：… |
| RESOURCE_EXHAUSTED | 429 | Drift 查询并发已满，请稍后重试 |
| DEPENDENCY_UNAVAILABLE | 502 | Drift 无法连接目标库：… |
| NOT_FOUND (connection) | 400 | Drift 上未找到注册连接，请重新保存数据源或补绑 |

---

## 6. 数据库变更（`000012_drift_execution_sync.sql`）

```sql
-- metadata_sync_runs 摘要
ALTER TABLE metadata_sync_runs
  ADD COLUMN IF NOT EXISTS summary jsonb NOT NULL DEFAULT '{}'::jsonb;

-- script_runs 关联 Drift
ALTER TABLE script_runs
  ADD COLUMN IF NOT EXISTS drift_query_job_id text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS drift_instance_id text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS error_message text NOT NULL DEFAULT '';

-- 可选：asset_tables 标记同步来源
ALTER TABLE asset_tables
  ADD COLUMN IF NOT EXISTS data_source_id text REFERENCES data_sources(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_asset_tables_data_source_id ON asset_tables(data_source_id);
CREATE INDEX IF NOT EXISTS idx_metadata_sync_runs_data_source_id ON metadata_sync_runs(data_source_id);
```

`asset_tables.data_source_id` 便于目录按源筛选、Dashboard 统计「未同步源」。

---

## 7. 权限与安全

### 7.1 权限点（沿用 + 可选新增）

| 操作 | 权限 |
|------|------|
| Sync | `metadata:data_sources:sync`（已有） |
| Preview | `metadata:data_sources:read`（v1） |
| Run script | `development:scripts:run`（已有） |
| Publish | `development:scripts:publish`（已有） |
| Process approval | `approvals:requests:process`（已有） |

### 7.2 安全约束

- **SQL 执行**：完全依赖 Drift 只读分类器；DataGov 不做二次解析（避免双轨不一致）
- **凭证**：Run/Sync/Preview 均不读取明文密码；仅经 Drift + secret_ref
- **日志**：禁止写入 SQL 中的 literal 密码、token、secret；query job id / connection id 可记
- **预览**：Drift 侧脱敏；DataGov 响应原样转发 masking 元数据
- **审计**：`audit_events` 记录 sync/run/publish/preview 动作（不含结果集内容）

---

## 8. 配置项

| 环境变量 | 默认 | 说明 |
|----------|------|------|
| `DATAGOV_DRIFT_SYNC_MAX_TABLES` | `500` | 单次 sync 最大表数 |
| `DATAGOV_DRIFT_QUERY_POLL_TIMEOUT` | `35s` | Run 轮询上限 |
| `DATAGOV_DRIFT_QUERY_DEFAULT_LIMIT` | `100` | 与 Drift 默认一致 |
| `DATAGOV_DRIFT_HTTP_TIMEOUT` | `10s` | 单次 Drift HTTP（已有 client 可配置化） |

---

## 9. 前端变更摘要

| 文件 | 变更 |
|------|------|
| `DataSource.tsx` | 同步按钮、sync-runs 列表、预览抽屉 |
| `ScriptDev.tsx` | Run 错误展示优化（Drift findings）；Publish 跳审批 |
| `MetadataCollect.tsx` | 创建任务 → 真实 API |
| `services/api.ts` | `fetchDataSourceSyncRuns`, `previewDataSourceTable`, `createCollectTask`（real） |
| `mock/handlers.ts` | collect/sync 相关 passthrough 守卫 |
| `types/api.ts` | SyncRunSummary, PreviewResult 类型 |
| `endpoint-status.md` | 更新状态 |

**Run 结果集**：现有 `runScript` 响应结构不变，ScriptDev 无 breaking change。

---

## 10. 测试与验收

### 10.1 后端

| 用例 | 验证 |
|------|------|
| Sync PG 源 | `asset_tables` 行数 > 0，`table_count` 更新 |
| Sync 无绑定 | `status=skipped`，message 可操作 |
| Run SELECT | `script_runs.result_preview` 含真实列 |
| Run INSERT | 400 SQL_REJECTED |
| Publish → Approve | 脚本 status=published |
| Publish → Reject | 脚本 status=draft |
| Preview sample | 返回 items，无密码泄露 |

### 10.2 集成（需 Drift + 数据源 + Vault 联调）

参考 `docs/data_proxy/e2e_vault_test_spec.md` 扩展：

- TC-SYNC-01：绑定实例 → sync → catalog 可见
- TC-RUN-01：样例脚本 run → 结果集 ≥1 行
- TC-PUB-01：publish → 审批 → published

### 10.3 CI

- `go test ./backend/...` — client 单元测试（httptest mock Drift）
- `go build ./...`
- `vite build`
- 扩展 `scripts/smoke-api.ps1`：sync + run（可选，Drift 不可达时 skip）

### 10.4 Playwright（可选 Sprint 2）

- 数据源页点击同步
- ScriptDev run 后结果 Tab 非空

---

## 11. 分阶段交付

| 阶段 | 范围 | 交付物 |
|------|------|--------|
| **Sprint 1a** | drift.Client 扩展 + SyncDataSource + migration | 后端可 API 测 sync |
| **Sprint 1b** | RunScript + DataSource UI sync/history | 前端可演示 sync + run |
| **Sprint 2a** | Publish/Approval 闭环 | 发布流程可用 |
| **Sprint 2b** | Preview + MetadataCollect 薄层 | 数据源浏览 + 采集页 |
| **Sprint 3** | Dashboard lite 待办 + smoke/E2E + 文档 | 运营可感知 |

---

## 12. 风险与缓解

| 风险 | 缓解 |
|------|------|
| 大库 Sync 超时 | 表数上限 500；v1.1 async + 进度回调 |
| Drift 与 DataGov 版本漂移 | CONTRACT.md 锁定 API；client 集成测试 |
| PG schema.table 解析差异 | 单测覆盖 `public.t` / `t` 两种格式 |
| 同步删除表导致血缘断链 | stale 软标记，不 DELETE |
| 手动 token scope 不足 | 启动时/Drift 状态页提示 re-provision |
| 同步执行阻塞 HTTP | 超 60s 返回 504 + sync run failed；建议 prod 用 async |

---

## 13. 与 Connector Gateway 的演进关系

| 能力 | v1（本设计） | v2（Gateway） |
|------|-------------|---------------|
| 元数据发现 | Drift `ListTables/Columns` | `POST /gateway/v1/metadata/collect` + callback |
| SQL 执行 | Drift Query Job | Gateway 或 Drift 统一执行面 |
| 血缘 | 仍读平台库 | Gateway lineage callback |

v1  deliberately **不阻塞** Gateway：资产 upsert 逻辑抽到 `assets.SyncFromSnapshot()`，将来 callback payload 与 Drift 发现共用同一写入路径。

---

## 14. 开放问题（评审待定）

1. **Sync 同步 vs 异步**：单 HTTP 同步 500 表是否可接受？（建议 dev 同步，prod 表数评估后定）
2. **Preview 表选择 UX**：仅手动输入 schema.table，还是必须 sync 后从 catalog 下拉？
3. **缺口 3（编辑绑定）** 是否并入 Sprint 2？
4. **collect-tasks 独立表** 是否在 v1.1 引入 cron？
5. **script_runs 历史** 是否在 ScriptDev 展示（只读列表）？

---

## 15. 实现清单（文件级）

| 路径 | 动作 |
|------|------|
| `backend/internal/platform/drift/query.go` | 新增 |
| `backend/internal/platform/drift/catalog.go` | 新增 |
| `backend/internal/modules/metadata/datasource.go` | 改 SyncDataSource、增 Preview、ListSyncRuns |
| `backend/internal/modules/metadata/collect.go` | 新增（薄包装） |
| `backend/internal/modules/development/scripts.go` | 改 RunScript、PublishScript；注入 drift + approvals |
| `backend/internal/modules/approvals/approvals.go` | 增 Create |
| `backend/internal/modules/assets/sync.go` | 新增 UpsertFromDriftCatalog |
| `backend/internal/platform/server/metadata.go` | 新 handler preview、sync-runs、collect-tasks |
| `backend/internal/platform/server/development.go` | 调整 error mapping |
| `backend/internal/platform/server/approvals.go` | publish 回调 |
| `backend/migrations/000012_drift_execution_sync.sql` | 新增 |
| `src/pages/metadata/DataSource.tsx` | UI |
| `src/pages/metadata/MetadataCollect.tsx` | UI |
| `docs/api-docs/endpoint-status.md` | 更新 |

---

**评审通过后**，按 §11 阶段顺序编码；每个阶段完成后更新 `PROJECT_STATUS.md` 与 endpoint 矩阵。
