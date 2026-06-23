# DataGov Project Status

Last updated: 2026-06-23

## Purpose

跟踪项目方向、已完成工作、待办事项和已知问题。供人类和 Codex 在新会话中快速恢复上下文。

## Current Product Direction

DataGov 是一个商业化数据治理与数据开发平台的纯前端原型，风格为深色、密集、结构化的企业工作台。不因实现不完整而移除架构级菜单项，未实现的能力使用 CapabilityPlaceholder 作为兜底。

## Architecture Decisions

- `AGENTS.md` 管理稳定的 Codex 项目指导；`PROJECT_STATUS.md` 跟踪变化的进度和决策。
- 保持完整商业数据治理菜单骨架。
- 移除 `task-develop`（与脚本开发、数据同步、实时计算、任务编排重叠）。
- 移除 `resource-manage`（无明确执行资源模块）。
- UI 文本使用正常中文，禁止乱码。
- 数据开发页面以 `DataModeling.tsx` 为左右一体布局参考。
- 菜单/路由集中注册在 `src/navigation/registry.tsx`。
- 业务领域作为共享主数据，筛选选项消费业务域 Mock API 而非硬编码。
- 跨页面导航统一使用 `navigateTo` 工具函数（`src/utils/navigation.ts`）。
- Mock 数据放在 `src/mock/data.ts`，通过 MSW handlers 暴露，页面通过 `src/services/api.ts` 调用。

## Core Files

| 类别 | 文件 |
|------|------|
| App Shell | `src/App.tsx` |
| 侧边栏 | `src/components/layout/Sidebar.tsx` |
| 路由注册 | `src/navigation/registry.tsx` |
| 能力占位 | `src/components/common/CapabilityPlaceholder.tsx` |
| 导航工具 | `src/utils/navigation.ts` |
| 类名合并 | `src/utils/cn.ts` |
| 项目指导 | `AGENTS.md` |
| 进度跟踪 | `PROJECT_STATUS.md` |

## Shared Infrastructure

### Hooks (4)

| Hook | 文件 | 用途 |
|------|------|------|
| `useDebounce` | `src/hooks/useDebounce.ts` | 搜索输入防抖（默认 300ms） |
| `useKeyboardShortcut` | `src/hooks/useKeyboardShortcut.ts` | 全局键盘快捷键（Ctrl+N/Escape/F） |
| `useTableSelection` | `src/hooks/useTableSelection.ts` | 表格行多选（全选/半选/切换/清除） |
| `useTableSort` | `src/hooks/useTableSort.ts` | 表格列排序（三态切换：升序/降序/无） |

### Common Components (6)

| 组件 | 文件 | 用途 |
|------|------|------|
| `Breadcrumb` | `src/components/common/Breadcrumb.tsx` | 面包屑导航 |
| `CapabilityPlaceholder` | `src/components/common/CapabilityPlaceholder.tsx` | 未实现功能占位 |
| `ErrorFallback` | `src/components/common/ErrorFallback.tsx` | API 错误兜底 + 重试 |
| `InlineEdit` | `src/components/common/InlineEdit.tsx` | 表格单元格行内编辑 |
| `Pagination` | `src/components/common/Pagination.tsx` | 分页（页码/每页条数/范围显示） |
| `Skeleton` | `src/components/common/Skeleton.tsx` | 加载占位（Table/Card/Stats） |

### Types (1)

| 文件 | 用途 |
|------|------|
| `src/types/api.ts` | 30 个 API 请求接口定义，零 `any` 参数 |

## Completed Phases

### Pre-D Phases

- **清理** — 移除 15+ 临时脚本和开发产物
- **P0/P1/P2** — 12 个页面表格布局优化（overflow + table-fixed + min-w + th 宽度）
- **A** — MetadataCollect + OperationsMonitor Mock 数据迁移
- **B** — MetadataModel Mock 数据迁移
- **C** — 全局交互增强：Toast 统一（react-hot-toast）、ErrorFallback、Skeleton 组件创建

### D Phases (2026-05-30)

| 阶段 | 内容 | 覆盖 | 构建 |
|------|------|------|------|
| D1 | Skeleton + ErrorFallback 全量集成 | 43 页 | 53s |
| D2 | 筛选选项 API 化（domains/layers/sensitivities/sources） | 5 页 + 8 API | 43s |
| D3 | 导航工具函数统一（navigateTo） | 6 页 | 41s |
| D4 | 分页组件集成 | 28 页 | 42s |
| D5 | 批量选择 Hook + 表格多选 | 6 页 | 42s |
| D6 | 表格排序 Hook + 列排序 | 6 页 | 42s |
| D7 | 搜索防抖 Hook | 28 页 | 42s |
| D8 | API 层类型安全（30 个接口替换 data: any） | 1 文件 | 41s |
| D9 | 页面层类型安全（替换 any[] 和 res: any） | 6 页 | 43s |
| D10 | 键盘快捷键 Hook + 3 页集成 | 3 页 | 43s |
| D11 | 键盘快捷键全量覆盖 | 28 页 | 43s |
| D12 | 行内编辑组件 + 3 页集成 | 3 页 | 55s |

## Project Scale

- 76 个源文件，42,468 行代码
- 14 个共享文件（hooks/components/utils/types）
- 最新构建通过：2695 modules，~55s

## Route Coverage

所有侧边栏叶子菜单项均注册在 `src/navigation/registry.tsx`，无遗漏。`CapabilityPlaceholder` 仅作为未知 route id 的兜底。

## Known Gaps

- 5 个页面保留 `as any` 类型断言（枚举字符串选择场景），Mock 前端可接受。
- `as any` 所在页面：DataModeling、MetadataModel、CodeManage、StandardDef、StandardMap。
- 主机 `8080` 被 `/opt/lineage/bge/server.py` 长期占用；本地后端改用 `DATAGOV_API_PORT`（如 8091）并同步 `VITE_BACKEND_TARGET`。

## Environment Baseline（机器环境层，非项目代码）

以下为当前主机环境的实测基线，便于新会话恢复：

- Go 工具链：`go1.22.10`，位于 `/usr/local/go/bin`，**未在默认 `PATH` 中**。
- Go 模块代理：默认 `proxy.golang.org` 不可达，已 `go env -w GOPROXY=https://goproxy.cn,direct` 固化。
- Node/npm：Node v24.13.0、npm 11.6.2；主机存在 `NODE_ENV=production`，仓库根 `.npmrc`（`include=dev`）兜底保证安装 devDependencies。
- PostgreSQL 15：本地 `127.0.0.1:5432`，库 `datagov` / `datagov_sample` 已建，用户 `datagov_app` / `datagov_reader` 已设本地密码。
- Redis：本地 `127.0.0.1:6379`，无密码，使用 DB 6 + `datagov:dev:` 前缀。
- 一键启动：`scripts/dev-up.sh`（Linux/macOS）封装 PATH 探测、proxy 回退、端口等待与进程组停止。

## 2026-06-18

- 新增 Drift 执行与元数据同步闭环技术设计（`docs/drift-execution-sync-design.md`）：基于已有数据源 + Drift 实例绑定，规划 G1 Sync→资产目录、G2 Run→Query Job、G3 Publish→审批、G4 数据预览、G5 采集页薄层真实化；明确 v1 走 Drift API（tables/query-jobs/sample）、Connector Gateway 为 v2；待评审后按 Sprint 1a→2b 编码。
- **Sprint 1a/1b 编码落地（G1/G2/G4/G6）**：
  - 迁移 `000012_drift_execution_sync.sql`：`metadata_sync_runs.summary`、`script_runs` Drift 字段、`asset_tables.data_source_id`。
  - 后端：`platform/drift/catalog.go` + `query.go`；`assets/sync.go` 目录 upsert；`metadata/sync_service.go` 实现 `SyncDataSource`/`ListSyncRuns`/`PreviewDataSource`；`development/scripts.go` `RunScript` 走 Drift Query Job；路由 `GET .../sync-runs`、`POST .../preview`。
  - 前端：`api.ts` 同步/历史/预览 service；`DataSource.tsx` 抽屉接入立即同步、同步历史、Drift 表采样预览；`handlers.ts` passthrough + mock 兜底；`endpoint-status.md` 更新。
  - 验证：`go build ./...` + `vite build` 通过。待办：Sprint 2 G3 发布审批、G5 采集页、缺口3 编辑绑定；生产库跑迁移 `000012`。

## 2026-06-17

- 完成 Drift 联邦「自动纳管」：用户在数据面集成页添加实例时填 endpoint + 握手密钥，一键从 Drift 联邦握手端点自动获取 token 并入库，不再手动搬运 token；token 全程不进日志、自动模式前端不展示明文。详见 `docs/data_proxy/plan_drift_federation.md §8`。
  - 后端：`drift/client.go` 新增 `Handshake` 方法 + 7 个握手分类哨兵 error（`ErrDriftUnreachable`/`ErrFederationDisabled`/`ErrDatagovNotDeclared`/`ErrSecretMismatch`/`ErrIPNotAllowed`/`ErrInstanceRevoked`/`ErrHandshakeRateLimited`），按 Drift 状态码+body 关键词映射；`metadata/datasource.go` 新增 `ProvisionDriftInstance(ctx, req, datagovID, datagovEndpoint)`（握手拿 token → 复用既有 `CreateDriftInstance` 落库，不新建表）；`server/metadata.go` 新增 handler `handleProvisionDriftInstance` + `writeProvisionError`（每类失败给可操作中文提示含下一步）+ `datagovPublicEndpoint()`（优先 `DATAGOV_PUBLIC_ENDPOINT`，回退 `http://HTTP.Addr()`）；路由 `POST /api/v1/metadata/drift-instances/provision`（`system:manage`）。
  - config：新增两个全局配置。`DriftConfig.DatagovID`（env `DATAGOV_ID`，如 `datagov-cn1`）——本 DataGov 在 Drift trusted_datagov 中的身份标识，握手必备。`DriftConfig.PublicEndpoint`（env `DATAGOV_PUBLIC_ENDPOINT`）——握手时告诉 Drift 本 DataGov 回址，生产环境务必配置可达回址。
  - **设计决策（datagov_id 下沉为全局配置）**：初版曾把 `datagov_id` 作为 provision 请求体字段让用户每次填，但它是本 DataGov 自身身份（不是每个 Drift 实例的属性），不管连多少个 Drift 都用同一个值。让用户每次填既累又易错（填错即 404）。故下沉为 `DATAGOV_ID` 全局配置，server 层从 cfg 注入，provision 请求体不含该字段，前端表单不再出现。未配置时返回可操作错误「请管理员设置 DATAGOV_ID」。
  - main.go 解耦：`driftClient` 始终构造（去掉 `DATAGOV_DRIFT_TOKEN != ""` 门控）；DataGov 始终连 Drift，DataGov 直连仅作概念预留不设计不编码。bootstrap 灌默认实例改由 `cfg.Drift.Token != ""` 保护（无 token 不写空 token 垃圾行）。
  - 前端（`services/api.ts` + `pages/system/DriftIntegration.tsx` + `mock/handlers.ts`）：`provisionDriftInstance` service 函数（请求体无 datagov_id）；新增/编辑弹窗顶部加「🔗 自动握手（推荐）/ 手动 Token」模式切换（仅 create 显示，edit 只走手动改 token），自动模式隐藏 Token、仅多填一个握手密钥，成功 toast 不展示 token；mock handler 走 `VITE_REAL_METADATA_DATA_SOURCES` 门控（默认 passthrough 到后端）。
  - 验证：`go build ./...` 通过；`vite build` 通过。
- Drift 实例表单优化（基于自动纳管上线后的反馈）：①实例 ID 后端自动生成（`idutil.New("drift")` → `drift_<rand>`），`CreateDriftInstanceRequest`/`ProvisionDriftInstanceRequest` 删除 ID 字段，前端表单去掉 ID 输入框，用户全程不接触 ID；`DisallowUnknownFields` 严格模式使带 id 的请求被拒（前端已不发送，安全）。②实例名称与 Endpoint 不可相同：service 层在 `CreateDriftInstance`/`ProvisionDriftInstance`/`UpdateDriftInstance` 加校验（provision 在握手前校验，避免无意义网络请求），前端亦先拦；`writeMetadataError`/`writeProvisionError` default 分支补「不能与 endpoint 相同」关键词归 400。③标签选择器从「平铺 chip 网格」（占弹窗近半空间）改为「键下拉 → 值下拉 → 添加」两级级联，紧凑省空间，底部保留 key=value 回车输入兜底（词表外自定义标签）；沿用项目既有 `<select>` 范式。
  - 验证：`go build`+`go vet`+`vite build` 通过；端到端实测：create 无 id → 自动生成 `drift_<rand>`；name==endpoint → 400「实例名称不能与 endpoint 相同」（provision 在握手前拦截）；带 id 请求 → 400 invalid request。
- 数据面集成握手日志补全（解决「握手缺少日志」）：原仅成功（Debug 级别）与 unreachable（Warn）有日志，其余握手失败（404/401/403/429/503）与编排步骤无日志，运维无法定位。补全三层：①`drift/client.go` `Handshake`：发起记 Info（endpoint/datagov_id/datagov_endpoint，不含 secret）；网络不可达/响应解码失败/空 token/非 2xx 全部记 Warn（非 2xx 含 status_code + 哨兵语义 + 截断 200 字 body，便于看 Drift 返回的 IP 提示等）；成功从 Debug 提升为 Info（补 capabilities 数量）。②`metadata/datasource.go` `ProvisionDriftInstance`：编排日志——开始（Info，name/endpoint/datagov_id/datagov_endpoint）、落库失败（Warn）、成功（Info，含生成的 instance_id + role）。③`server/metadata.go` `writeProvisionError`：所有握手哨兵失败（federation disabled/datagov not declared/secret mismatch/ip not allowed/instance revoked/rate limited）统一补 Warn（HTTP 边界视角）；输入校验类（required/未配置/冲突/name=endpoint）不打 Warn（用户输入错误，非系统异常）。约束：token/secret 全程不进日志（实测 grep 验证无泄露）。
  - 验证：`go build`+`go vet` 通过；重启后端实测一次 unreachable 握手产出 4 行有序日志（provision starting → handshake attempting → handshake unreachable[client] → provision unreachable[server]）；name==endpoint 守卫正确不打握手日志；grep 确认无 secret/token 泄露。
- 完成数据源↔Drift 实例绑定对接增强（5 个缺口中 1/2/4/5 完整落地，缺口3 中优先级暂缓）：
  - **缺口1 创建结果展示 Bindings 明细**：`CreateDataSourceModal.tsx` 创建成功后不再 toast+关闭，而是弹结果卡片展示数据源名 + Drift 注册总状态 + 各实例绑定明细列表（实例名/endpoint/registered/失败原因），让用户立即看到注册到哪些 Drift、哪些失败。
  - **缺口4 skipDrift 开关**：`CreateDataSourceRequest` 加 `SkipDrift bool`；service 层在 upsertDataSource 后短路返回 `{Registered:false, Message:"已跳过 Drift 注册..."}`，不进 registerWithDrift；表单 Drift 区块加 checkbox「跳过 Drift 注册（仅登记元数据）」。
  - **缺口2 非 MySQL/PG 提示**：表单 Drift 区块按 `driftSupported`（仅 mysql/postgresql）分流——支持时显示 skipDrift + 实例多选；不支持时显示 amber 提示「该类型暂未接入 Drift 数据面，仅登记元数据」，不展示实例选择。
  - **缺口5 详情抽屉绑定回显+解绑/补绑**：`DataSource.tsx` 详情抽屉在连接配置后、性能监控前新增「已绑定 Drift 实例」区块——已绑定列表（实例名/env/endpoint/注册状态徽章/解绑按钮）+ 补绑面板（+按钮展开候选实例列表）。后端新增 `ListBindingsByDataSource`（LEFT JOIN drift_instances）/`RegisterBinding`（复用 registerWithDrift 单实例，遗留模式从已存凭据读 password）/`UnbindDataSource`（DELETE binding 行，不调 Drift 删连接）。
  - 后端接口：3 条路由 `GET/POST/DELETE /api/v1/metadata/data-sources/{id}/drift-bindings[/{instanceId}]`；新增 `DriftBindingInfo` struct（InstanceID/InstanceName/Endpoint/Tags/ConnName/RegisterStatus/RegisterMessage/RegisteredAt/UpdatedAt）+ `ErrBindingNotFound` 哨兵；`writeMetadataError` 扩 404 case。
  - 前端全链路：`types/api.ts` 加 `DriftBindingInfo` + `skipDrift?`；`services/api.ts` 加 `fetchDataSourceDriftBindings`/`registerDriftBinding`/`unbindDriftBinding`；`mock/handlers.ts` 加独立 `driftBindingStore` + 3 个 binding 端点 mock（均含 `VITE_REAL_METADATA_DATA_SOURCES !== 'false'` passthrough 守卫）+ 创建数据源 handler 重写支持 skipDrift 返回、写 store、返回 bindings 明细。
  - 设计决策：解绑仅删本地 binding 行，不调 Drift 删连接（Drift 侧连接由其自身管理生命周期）；补绑复用 registerWithDrift 单实例路径，遗留模式从已存凭据读 password（vault 模式 secret_ref 全局命名空间不变）；mock 用独立 store + catalog 保持与后端语义一致。
  - 验证：后端 `go build ./backend/...` 通过；前端 `vite build` 通过（2702 modules）。
  - **缺口3（编辑数据源支持调整 Drift 绑定）未实施**——优先级中，编辑流程与新建流程的绑定调整语义不同（编辑时数据源已存在凭据，补绑/解绑直接走详情抽屉的绑定区块即可，编辑弹窗内重复绑定调整价值有限），暂缓。

## 2026-06-16

- 完成 UI 整改计划（`docs/ui-remediation-plan.md`）P0 全部 + P1 部分收尾，并补齐上轮 P1-1/P1-2 的功能完整性缺口：
  - P1-1 合并数据目录：将 MetadataQuery 的跨类型检索独有能力（热词带热度、保存查询）整合进 `DataCatalog.tsx` 顶部搜索区，复用既有 `fetchMetadataQueryData`/`mockMetadataQueryData`/`/api/v1/metadata/query` 全链路，原页面/菜单/路由已移除，无悬空死代码。
  - P1-2 审计/操作日志共享组件：在 `KpiCard`/`LogFilterBar` 之上新增 `AuditEventList`（事件列表+分页切片+分页器+空状态，卡片由 `renderItem` 注入保留各页独有展示）和 `ExportJobPanel`（导出任务面板，异构字段经 `toViewModel`/`renderStatusBadge`/`renderMetrics` 映射）；`AuditLog.tsx`/`OperationLog.tsx` 复用，删除两页重复的分页切片 memo 与导出卡片 DOM。
  - 菜单文案对齐职能：操作日志→「平台操作审计」、审计日志→「数据安全审计」（`registry.tsx` + 两页 Breadcrumb/标题）。
- 验证：`vite build` 通过（2702 modules）；`tsc --noEmit` 本批新增错误为 0（既有 `import.meta.env`/unused 豁免如常）；菜单叶子 id 与 `routeViews` 一一对应，无悬空路由。
- P1-3 合并数据字典与码值管理（方案 A）：保留 `CodeManage` 为统一主体，将 `DataDict` 的码值独有能力（排序 `sortOrder` + 启用/停用 `status`）并入 `CodeValue` 类型/mock/UI 表格与表单，菜单文案「码值管理」→「码值与字典」；删除 `DataDict.tsx` 页面、`registry.tsx` 的 `data-dict` 菜单/路由/import、`AiAssistant.tsx` 的 `data-dict` 上下文标签，并清理 `api.ts`/`types/api.ts`/`mock/handlers.ts`/`mock/data.ts` 中 DataDict 的 API 函数、类型定义、6 个 dictionary endpoints 与 mock 数据（`mockDataDictCategories`/`mockDataDictItems`）。
- 验证（P1-3）：`vite build` 通过且产物减小（2424→2403KB）；全仓库 `grep` 无 DataDict 残留；42 个 routeViews key 与菜单一一对应无悬空，`data-dict` 已清除、`code-manage` 保留。
- 完成 Drift 实例增删改接口 + 前端管理 UI（数据面集成页）：
  - 后端（`metadata/datasource.go` + `server/metadata.go` + `server/server.go`）：新增 `ErrDriftInstanceNotFound` 哨兵错误；扩展 `DriftInstanceInfo`（补 `endpoint`/`description`）与 `ListDriftInstances` SELECT；新增 `CreateDriftInstance`/`UpdateDriftInstance`/`DeleteDriftInstance`（软删 `deleted_at`，`RowsAffected()==0 → ErrNotFound`）service 方法 + `CreateDriftInstanceRequest`/`UpdateDriftInstanceRequest` 结构体；新增 3 个 handler（统一 `system:manage` 鉴权）+ `writeMetadataError` 扩 404/400 case；注册 `POST`/`PUT /{id}`/`DELETE /{id}` 三条路由。
  - 前端（`types/api.ts` + `services/api.ts` + `pages/system/DriftIntegration.tsx`）：`DriftInstanceInfo` 扩字段；新增 `createDriftInstance`/`updateDriftInstance`/`deleteDriftInstance` + `DriftInstanceInput` 类型；数据面集成页新增「实例管理」区（表格 + 新增/编辑/删除操作列）+ 新建/编辑弹窗（`InstanceFormModal`，ID 编辑只读、token 留空不改、env/region 标签便捷输入）+ 删除二次确认；增删改后并行刷新实例列表与探活状态，toast 反馈。
  - 验证：后端 `go build ./...` + `go test ./backend/...` 通过；前端 `vite build` 通过（2418KB）、`tsc --noEmit` 本批新增错误为 0。
  - 决策：删除走 DELETE 方法 + 软删除（与全仓 `deleted_at` 约定一致，CORS 已支持 DELETE）；权限统一 `system:manage`（不改权限种子/矩阵）。
- 数据面集成 UI 重构（解决实例过多显示 + 补标签管理）：
  - 合并原「探活表」与「实例管理表」为单一实例列表（探活状态按 `instanceId` 关联合并进管理表），消除双表内容重复与信息割裂；列含探活状态/版本/编辑/删除。
  - 加关键字搜索（ID/名称/Endpoint）+ 标签筛选 + 分页（每页 10），实例过多不再全量堆叠。
  - 新增「标签概览」聚合视图：统计全平台已用标签键值及各实例数（如 env=prd×3），点击任一标签即按其筛选实例列表；实例行内标签 chip 也可点击筛选，支持「清除筛选」。
  - 标签输入器（`TagInput`）支持输入 `key=value` 回车自动添加 + 常用标签预设下拉多选 + chip × 删除。
  - 验证：`vite build` 通过（2422KB）、`tsc --noEmit` 本文件 0 错误。
- 完成 Drift 标签受控词表（键 + 每键可选值的管理 + 标签输入联动）：
  - 后端：新增 migration `000011_drift_tag_dictionary.sql`（`drift_tag_keys` + `drift_tag_values` 两表 + env/region/cloud 种子，自动应用 applied=11）；新增独立模块 `internal/modules/tagdict`（`Service{db}` + `ListTagDictionary` 聚合 + 键/值 CRUD，软删，键删级联软删值）；新增 handler `server/tagdict.go`（9 个端点，统一 `system:manage`）+ `server.go` 注入 `tagdict` service 与路由（`/api/v1/system/tag-dictionary`、`/tag-keys[/{id}]`、`/tag-keys/{id}/values`、`/tag-values/{id}`）。
  - 前端：`types/api.ts` 加 `TagKey`/`TagValue`/`TagKeyWithValues`；`services/api.ts` 加词表 CRUD 函数；新增独立路由页 `pages/system/TagDictionary.tsx`（照 CodeManage 主表 + 详情抽屉范式：键列表 + 点键抽屉显示可选值子表 + 键/值各自 Modal 表单 + 删除二次确认）；`registry.tsx` 注册「标签词表」菜单+路由 + `AiAssistant.tsx` 上下文标签；`DriftIntegration.tsx` 的 `TagInput` 从硬编码 `PRESET_TAGS` 改为打开弹窗时 `fetchTagDictionary()` 动态加载，按键分组展示可选值（词表外自定义标签仍可输入 key=value 回车兜底）。
  - 设计：受控词表是「建议域」非硬约束——`drift_instances.tags` 仍是开放 jsonb，词表只约束 UI 可选值，不强制清除实例已有非词表标签。权限统一 `system:manage`，不改权限种子。
  - 验证：后端 `go build` + `go test` 通过、migration applied=11、`tag-dictionary` 端点返回 401（鉴权链正确）；前端 `vite build` 通过（2438KB）、`tsc --noEmit` 本批 0 新增错误；43 个 routeViews 无悬空。
- 完成 UI 整改计划 P2 迭代优化全部三档（`docs/ui-remediation-plan.md` §3）：
  - P2-1 占位桩补全：`Dashboard` 导出/新建任务/8 个快捷操作/2 个「查看全部」/添加定时任务全部接 `navigateTo` 真实导航，血缘分析卡接 `fetchLineageData` 驱动节点/链路统计（替代硬编码 13 表/14 链路），h1 截断「工作」修复为「个人工作台」；`AssetOverview` 导出/收藏 toast 明确为演示态提示；`DataCatalog` 详情抽屉「申请权限」接 `navigateTo('approvals-applies')` 跳审批中心，「复制」接剪贴板，收藏/分享明确演示态；`MetadataCollect` 实时日志面板初始日志改由 `fetchCollectRecords` 映射（替代硬编码）；`DataMap` 标注「演示态」徽章与说明。
  - P2-2 菜单结构修正：`MetricManage` 从「数据服务」归位至「数据质量」（与文件 `quality/` 目录一致）；审批中心 `moduleType` 从 3 种扩展到 6 种（新增 `asset_access`/`security_policy`/`development_publish`），补齐对应筛选选项、详情渲染分支与 3 条 mock 数据。
  - P2-3 边界明确：O5 `GovernanceHome` 标题对齐「治理战略总览」并提示个人工作台去向；O6 已确认聚焦维护工单（无需改动）；O7 `AssetRegister`/`AssetOverview` 数据源获取路径补边界注释（注册选项聚合 vs 专用接口各司其职，不重复直查）。
  - 附带质量修复：清理元数据/Dashboard 多处既有中文截断与乱码（如「元数据维」「待维护资」「已完成成」「采集集」「已完」「维护'」等，违反 AGENTS.md 禁止 garbled Chinese）。
- 验证（P2）：`vite build` 通过（2407KB）；`tsc --noEmit` 本批新增错误为 0（既有 `unknown`/unused 豁免如常）；42 个 routeViews 无悬空；`src/pages` 全量扫描无残留中文截断乱码。

## 2026-06-15

- 工程化本地环境基线：新增仓库根 `.npmrc`（`include=dev`，规避主机 `NODE_ENV=production` 跳过 devDependencies）；新增 `scripts/dev-up.sh` 一键启动前后端（封装 Go PATH 探测、`goproxy.cn` 回退、`.env.local` 读取、health 就绪等待、进程组停止）；`.gitignore` 增加 `/.run/`。
- 文档：`docs/local-development.md` 增补「端口占用需同步 `DATAGOV_API_PORT` 与 `VITE_BACKEND_TARGET`」说明和「第 8 节 Linux/macOS 环境陷阱与一键启动」。
- 验证：migration 8/8 应用；后端 `GET /api/v1/health` 200（postgres/redis/migrations 均 ok）；`POST /api/v1/auth/login`（admin / 本地密码）200 并签发 token；经 vite 代理（5174 → 8091）登录 200；`dev-up.sh stop` 释放端口干净。

## 2026-06-09

- 新增生产化加固与核心模块 Mock 退出 Goal 文档：明确运行发布基线、权限体系、核心真实后端闭环、AI 生产加固、测试与 CI 的下一阶段目标，详见 `docs/production-hardening-mock-exit-goal.md`。
- 启动生产化加固 Goal 编码并完成 Sprint 1 运行基线：新增本地开发文档、后端 `.env.example`、migration 状态健康检查、`--migrate-only`/`--check-migrations` 启动参数和 `scripts/smoke-api.ps1` 核心 API smoke；已验证 Go 测试、migration 校验、前端构建和后端 smoke。
- 完成 Sprint 2 权限闭环地基：新增权限矩阵文档、后端通配权限匹配与 403 审计，数据源/脚本/AI 核心接口接入权限点；前端基于当前用户权限过滤菜单、限制 AI 入口，并为直达无权限路由展示 403 状态。
- 完成 Sprint 3 核心 Mock 退出推进：新增 endpoint 状态矩阵，审批中心接入真实 Go 后端、`approval_requests` migration、审批列表/处理接口和 MSW passthrough；核心 smoke 已覆盖审批列表。
- 完成 Sprint 4 AI 生产加固：新增 AI Prompt 模板版本表、配额策略、限流事件、Redis 用户/全局/模型分钟级限流、日 Token 配额、工具权限过滤、AI 观测接口和 MiniMax E2E 脚本；真实 MiniMax E2E 已通过且不打印模型正文。
- 完成 Sprint 5 交付门禁基础：新增 Playwright 核心路径 `npm run e2e:core`、GitHub Actions CI（前端构建 + Go test）、扩展 API smoke 覆盖 AI Token/工具/观测与审批；本地已通过 Go test、Vite build、API smoke、MiniMax E2E 和 Playwright 核心路径。
- 启动下一阶段真实后端扩展：新增 `docs/next-stage-real-backend-expansion-plan.md`，明确数据代理层本阶段非必做，仅保留 Connector Gateway 契约和 TODO；优先推进 IAM 管理运营闭环。
- 完成 IAM 管理闭环首批编码：新增 `000006_iam_system_management` 迁移、权限/角色权限 API、用户/角色/组织管理真实后端接口，系统管理三页默认 passthrough 到 Go 后端；扩展 smoke 和 Playwright 核心路径覆盖用户、角色、组织页。
- 补齐角色权限运营体验：角色管理页接入真实 `GET/PUT /api/v1/iam/roles/{id}/permissions`，按模块展示可编辑权限矩阵；后端保护内置管理员角色，避免停用或移除 `platform:*` 导致锁定。
- 完成资产与元数据真实后端首批编码：新增 `000007_asset_foundation` 迁移、`assets` Go 模块、业务域/资产总览/资产目录/注册选项/数据地图/血缘摘要接口，前端 `/api/v1/assets*` 与 `/api/v1/business-domains*` 默认 passthrough 到 Go 后端。
- 收口资产目录运营体验：`/api/v1/assets/catalog` 支持后端关键词、业务域、分层、敏感级别、来源、标签、认证状态、排序与分页；数据目录页改为后端分页渲染，资产详情抽屉真实读取字段、血缘和质量快照。
- 明确 Connector Gateway 边界：新增 `docs/connector-gateway-contract.md`，DataGov 只保存注册、采集任务、资产/字段/血缘快照和审计结果，外部源连接测试、采集和解析由独立数据代理项目承载。
- 扩展验收门禁：API smoke 覆盖业务域、资产目录、资产详情和血缘摘要；Playwright 核心路径覆盖资产总览、数据目录和数据血缘；本轮已通过 Go test、Vite build、migration check、API smoke 和 Playwright core。
- 新增生产级 AI Copilot Goal 文档：明确会话管理、Token 优化、用户偏好/行为学习、页面上下文、只读工具、安全审计、配额限流与 MSW fallback 的分阶段开发目标，详见 `docs/ai-assistant-production-goal.md`。
- 补充 AI Copilot 最终验收策略：优先使用真实 MiniMax Anthropic-compatible `MiniMax-M3` 完成功能 E2E，真实 token 仅允许作为本地 secret 使用；供应商、网络或额度异常时记录原因并降级 MSW 兜底测试。
- 完成 AI Copilot 生产级主链路编码：新增会话历史、搜索、收藏/归档、上下文预览、Token 用量、用户偏好、反馈、行为事件、只读工具审计和 MSW fallback；后端扩展 AI 持久化表与 `/api/v1/ai/conversations/*` 等接口。
- 新增系统管理二阶段 Goal 文档：明确优先推进操作日志与系统配置真实后端化，通知管理先建设接口骨架与平台库模型，并保持外部发送器 TODO，详见 `docs/system-management-phase2-goal.md`。
- 完成系统管理二阶段核心编码：新增 `000008_system_management_phase2` 迁移、`backend/internal/modules/system` Go 模块和 `/api/v1/system/operation-log-*`、`config-*`、`runtime-switches*`、`notification-*` 真实后端接口；MSW 默认 passthrough，通知页明确外部发送器未接入；已通过 Go test、migration check、Vite build、API smoke 和 Playwright core。

## 2026-06-08

- 修复脚本开发页：清理页面与脚本 Mock 数据乱码，默认打开首个脚本，补充控制台日志/结果集切换，并修复 Tab 关闭可访问性。
- 修复全局路由阻断：移除 MetadataQuery、QualityRules、StandardDef、StandardMap 中的组件外 Hook 调用，避免脚本开发页被无关页面白屏错误阻断。
- 验证：`npx.cmd vite build --emptyOutDir=false` 通过；桌面与移动视口访问 `http://127.0.0.1:5174/?view=script-dev` 无控制台错误，脚本页无中文乱码。
- 接入全局 AI 助手 UI：登录后任意页面右下角可唤起 AI Copilot，支持写 SQL、分析 SQL、分析血缘、知识讲解、质量规则和任务诊断；前端通过 `/api/v1/ai/*` 统一访问后端 AI Gateway。
- 修复 AI 助手 UI P1/P2：普通浮窗不再被隐藏栅格挤窄，SQL 回复以代码块展示，展开态避开左侧导航，移动端默认面板高度收敛。
- 制定后端接入规划：确定 Go 平台控制面 + Python 数据/AI 执行面路线，采用模块化单体起步、异步 Worker 演进、按边界拆服务；详见 `docs/backend-architecture-plan.md`。
- 完成后端前置准备：远程 PostgreSQL 初始化 `datagov`、`datagov_sample`、专用账号和样例数据；Redis DB 6 可用；MiniMax Anthropic 接口验证通过；本地 `.env.local` 已生成且被 Git 忽略。
- 优化后端文档：将首期目标锁定为账号密码登录、数据源管理、脚本开发、AI 助手四个真实后端闭环，并补齐 Auth、Metadata、Development、AI 的 API mapping/spec。
- 启动后端编码：新增 `backend/` Go API 骨架、配置加载、PostgreSQL/Redis 健康检查、SQL migration 基础表；`go test ./backend/...` 通过，`GET /api/v1/health` 已验证远程 PG/Redis 均为 `ok`。
- 完成 Auth 后端最小闭环：实现 `/api/v1/auth/login`、`/api/v1/auth/me`、`/api/v1/auth/logout`、session token、登录审计和默认管理员初始化；端到端验证登录成功、当前用户读取成功、登出后 token 返回 401。
- 完成前端 Auth 联调基础：登录页改为调用真实 `/api/v1/auth/login`，前端保存 token/user 并用 `/auth/me` 校验登录态，Vite 只代理 `/api/v1/auth` 和 `/api/v1/health` 到 Go API，其他模块继续由 MSW Mock；临时端口浏览器验证真实登录成功。
- 完成数据源管理后端基础：实现 `/api/v1/metadata/data-sources` 列表/创建、连接测试、同步占位、状态变更，启动时种入 `datagov_sample_postgresql` 样例数据源；MSW 对数据源接口默认 passthrough 到 Go API，临时端口浏览器验证数据源页读取真实后端成功。
- 完成脚本开发后端基础：实现 `/api/v1/development/scripts` 列表/创建/保存/运行/发布/版本接口，启动时种入样例目录和 `sample_order_detail_query`；API 验证脚本创建、保存生成版本、运行记录和发布占位均成功。
- 完成 AI 助手真实后端接入：新增 Go AI Gateway、能力卡片种子、MiniMax Anthropic-compatible 模型调用、会话/消息审计记录；MSW 对 `/api/v1/ai/*` 默认 passthrough，浏览器验证 AI 浮层返回 `MiniMax-M3` 回复且无控制台错误。
- 完成全功能页白屏审查与修复：47 个 route view 全量 Playwright 审计通过，修复分页切片变量、标准定义排序 hook、元数据模型初始空状态和 MSW 过滤项漏导入；`output/page-audit-report.json` 记录结果为 47/47 通过、0 个问题页。
- 架构决策：除平台后台库外，其他源数据连接长期通过独立 Connector Gateway / CDM 类数据代理项目承载；当前 DataGov 不内置实现数据代理，只保留数据源注册、编排、审计和后续接口集成 TODO。
- 完成 Drift 联邦 4 个待决议题计划落地（2026-06-23）：P0 多实例+负载均衡 E2E（e2e_vault_test_spec.md §9）、P1 负载均衡策略（balancer 注册表+状态表+前端面板）、P1 跨实例类型合并（ListSupportedDbTypes fan-out+缓存）、P2 envFilter 清理（删三处已忽略参数）。对应 plan 文档和议题状态已在 docs/data_proxy/ 和 plan_drift_federation.md 中同步。
