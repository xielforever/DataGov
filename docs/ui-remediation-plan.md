# UI 功能整改实施计划

> 基于 [ui-production-readiness-audit.md](./ui-production-readiness-audit.md) 评估结论，本文是可执行的整改计划。
> 每项给出：问题、改法、影响文件、验证方式。按 P0→P1→P2 优先级排序，可分批实施。
>
> 评估日期：2026-06-16。文中 `文件:行号` 均经源码核验。

---

## 0. 整改原则

1. **低风险先行**：P0 纯 bug 修复（删死代码、补 import/onClick），不改产品形态，立即可做。
2. **产品决断跟进**：P1 重叠项需产品确认合并/删除方向后再动，避免反复返工。
3. **渐进收敛**：P2 占位桩/菜单归类按迭代节奏补全，不阻塞上线。
4. **每批独立可验证**：每档完成后 `vite build` + `tsc` + 浏览器复测，确保不引入回归。

---

## 1. P0：生产阻塞项（立即修复）

### P0-1 删除死代码 ScriptDev-2.tsx

| 项 | 内容 |
|---|---|
| 问题 | `ScriptDev-2.tsx`（478 行）与 `ScriptDev.tsx` 同名同功能，registry 未引用（grep 引用数=0），是遗留死代码 |
| 改法 | 直接删除文件 |
| 影响文件 | `src/pages/development/ScriptDev-2.tsx`（删除） |
| 验证 | `vite build` 通过 + `registry.tsx` 无导入断裂 + `tsc` 无报错 |

### P0-2 补 TaskOrchestration 新建按钮 onClick

| 项 | 内容 |
|---|---|
| 问题 | `<button><Plus/></button>`（TaskOrchestration.tsx:203）无 onClick，无法创建编排 |
| 改法 | 补 onClick 打开新建编排弹窗（或临时接 `toast.info("新建编排功能开发中")` + `CapabilityPlaceholder` 模式，与项目既有"未实现用占位"约定一致） |
| 影响文件 | `src/pages/development/TaskOrchestration.tsx`（line 203 附近） |
| 验证 | 浏览器点击 Plus 按钮有反馈（弹窗或占位提示），不再无响应 |
| 注意 | 若走完整新建弹窗，需后端 `createOrchestration` API + MSW handler；若本轮只做占位，后续单独补全 |

### P0-3 补 DataServiceApi toast import

| 项 | 内容 |
|---|---|
| 问题 | `DataServiceApi.tsx:220-221` 调用 `toast.success/error` 但**未 import toast**（已核实：文件无 `react-hot-toast` import），点击批量操作即 ReferenceError |
| 改法 | 补 `import toast from "react-hot-toast";` |
| 影响文件 | `src/pages/service/DataServiceApi.tsx`（import 区） |
| 验证 | 浏览器选中 API 行 → 点批量操作 → toast 正常弹出，无控制台报错 |

### P0-4 修复 StandardEval 未定义 loadData

| 项 | 内容 |
|---|---|
| 问题 | `StandardEval.tsx:84` `onRetry={loadData}` 引用了 **loadData，但全文无此定义**（只有这一处引用，无 useCallback/function 定义），onRetry 传 undefined，错误重试按钮无效 |
| 改法 | 补 `const loadData = useCallback(async () => { ... 刷新逻辑 ... }, [])` + `useEffect(() => { void loadData(); }, [loadData])`，参照同目录 `StandardDef.tsx` / 评估文档里其他页面的 loadData 模式 |
| 影响文件 | `src/pages/standard/StandardEval.tsx`（line 67 error state 后补 loadData） |
| 验证 | 页面正常加载 + 点错误重试按钮触发刷新，无 undefined 报错 |

### P0 验收门
```bash
npx vite build --emptyOutDir=false   # 编译通过
npx tsc --noEmit                      # 0 新增错误
```
浏览器：上述 4 项各自的操作路径均无崩溃/无响应。

---

## 2. P1：功能重叠整改（需产品决断）

### P1-1 O2 合并 DataCatalog + MetadataQuery → 统一数据目录（方案 A）

| 项 | 内容 |
|---|---|
| 依据 | 评估文档 §4：四大云厂商（阿里/腾讯/华为合并，AWS 分层但不重复）。同用户群同职能应合并 |
| 改法 | 1. 以 DataCatalog 为页面主体<br>2. 整合 MetadataQuery 的搜索能力（跨类型：表/字段/源/模型/指标 + 热词 + 保存查询）到顶部全局搜索区<br>3. 保留 DataCatalog 的类目浏览/筛选/详情抽屉<br>4. 删除 MetadataQuery 独立菜单项（`registry.tsx` 移除 `metadata-query` + 路由），或降级为目录页"高级搜索"展开区<br>5. 合并 `fetchAssetCatalog` + `fetchMetadataQueryData` 的调用方 |
| 影响文件 | `src/pages/asset/DataCatalog.tsx`（主改）、`src/pages/metadata/MetadataQuery.tsx`（删除或降级）、`src/navigation/registry.tsx`（菜单+路由）、`src/services/api.ts`（查询函数合并） |
| 风险 | 中——合并两个页面的筛选/详情逻辑需仔细去重；建议先确认保留哪些独有能力 |
| 验证 | 统一页面：搜索框可跨类型检索 + 下方类目浏览正常；旧 MetadataQuery URL 不再可达或重定向 |

### P1-2 O3 AuditLog + OperationLog 抽共享组件（方案 C）

| 项 | 内容 |
|---|---|
| 依据 | 评估文档 §5：四大厂商都将操作日志与安全审计分离（职能正确），问题在 UI 重复不在概念 |
| 改法 | 1. 抽 `<AuditEventTable>`（事件列表 + 筛选 + 分页）到 `src/components/common/`<br>2. 抽 `<ExportJobPanel>`（导出任务面板）<br>3. 抽 `<OverviewKpiRow>`（概览卡）<br>4. AuditLog 复用上述 + 强化独有（traceId + 留存策略 + L2-L4 风险事件）<br>5. OperationLog 复用上述 + 强化独有（对象热榜 + 配置 diff 追踪）<br>6. 菜单文案：操作日志→"平台操作审计"；审计日志→"数据安全审计" |
| 影响文件 | 新建 `src/components/common/AuditEventTable.tsx` 等 3 组件；`src/pages/security/AuditLog.tsx` + `src/pages/system/OperationLog.tsx` 改为复用；`registry.tsx` 菜单文案 |
| 风险 | 低——不改数据流/API，纯组件抽取 + 复用 |
| 验证 | 两页各自渲染正常、独有功能保留；重复代码行数显著下降 |

### P1-3 O1 合并 DataDict + CodeManage（需确认方向）

| 项 | 内容 |
|---|---|
| 依据 | 评估文档 §3.2：两者功能近乎一致（分类/码集 + 值列表 CRUD） |
| 改法（二选一，需产品定） | **A. 合并**：保留 CodeManage（功能更全，664 行），DataDict 的业务术语能力并入，删除 DataDict 菜单<br>**B. 分区**：DataDict=业务术语表（业务定义），CodeManage=技术枚举码值（系统枚举），删除两页重复的 CRUD UI，各自只保留独有 |
| 影响文件 | `src/pages/standard/DataDict.tsx`、`CodeManage.tsx`、`registry.tsx` |
| 前置 | 需产品确认：业务术语表与枚举码值是否真需两个独立模块 |

### P1-4 O4 删除/迁移 OperationsMonitor

| 项 | 内容 |
|---|---|
| 依据 | 评估文档 §3.2：OperationsMonitor(quality/, 217行) 与 TaskOps(development/, 520+行) 重复，且错放 quality/ |
| 改法（二选一） | **A. 删除**（推荐）：OperationsMonitor 内容被 TaskOps 完全覆盖，删除文件 + 移除菜单/路由<br>**B. 迁移**：移到 system/ 作为平台基础设施监控（区别于任务运维），补全内容 |
| 影响文件 | `src/pages/quality/OperationsMonitor.tsx`、`registry.tsx`（import/菜单/路由 line 41、188、241） |
| 验证 | 删除后 build 通过；TaskOps 仍提供完整运维能力 |

### P1 验收门
合并/删除后 `vite build` + `tsc` 通过；浏览器验证合并后的页面功能完整、被删菜单不再出现。

---

## 3. P2：迭代优化（不阻塞上线）

### P2-1 补全占位桩

| 页面 | 桩 | 改法 |
|---|---|---|
| Dashboard | 导出报告/新建任务/快捷操作/血缘图(硬编码 SVG) 无 onClick | 补 onClick 或接 CapabilityPlaceholder；血缘图接 `fetchLineageData` |
| AssetOverview | 导出/收藏仅 toast | 接实际 API 或移除按钮 |
| DataCatalog | 详情抽屉 申请权限/收藏/复制/分享 是 toast | 申请权限接 ApprovalCenter 流程；其余移除或接 API |
| MetadataCollect | 实时日志面板硬编码 mock | 接 `fetchCollectRecords` 的实时日志流 |
| DataMap | 单一 mock 端点 | 补全地图数据 API 或标注为演示态 |

### P2-2 菜单结构修正

| 问题 | 改法 |
|---|---|
| MetricManage 归类错位（文件在 quality/，菜单在数据服务） | 产品确认归属后统一：要么文件移到 service/，要么菜单移到数据质量 |
| 审批中心模块覆盖窄（仅 3 种 module type） | 扩展 ApprovalCenter 支持资产/安全/开发等模块的审批类型 |

### P2-3 轻度重叠边界明确

| 重叠 | 改法 |
|---|---|
| O5 GovernanceHome/Dashboard | 明确文案定位：Home="治理战略总览"，Dashboard="个人工作台"；或合并 |
| O6 MetadataManage/DataCatalog | Manage 去掉重复的资产发现网格，聚焦维护工单 |
| O7 DataSource 三处展示 | AssetRegister/AssetOverview 消费 DataSource 列表，不各自重新查询 |

---

## 4. 实施批次与依赖

```
批次 1（P0，无依赖，立即）：
  P0-1 删 ScriptDev-2 → P0-2 补 Plus onClick → P0-3 补 toast import → P0-4 修 loadData
  ↓ 验收：build + tsc + 浏览器 4 路径
批次 2（P1，可并行）：
  P1-1 O2 合并目录  ‖  P1-2 O3 抽审计组件  ‖  P1-4 删 OperationsMonitor
  （P1-3 O1 合并字典需产品先确认方向）
  ↓ 验收：build + tsc + 合并/删除页面功能完整
批次 3（P2，渐进）：
  P2-1 占位桩 → P2-2 菜单 → P2-3 边界
```

P0 互不依赖可一次全做；P1 各项间独立可并行；P2 按迭代节奏。

---

## 5. 每批通用验证清单

每批完成后执行：

1. `npx vite build --emptyOutDir=false`——编译通过
2. `npx tsc --noEmit`——0 新增错误（历史既有 import.meta.env / unused 报错除外）
3. 浏览器复测改动页面的交互路径（按钮/表单/导航）
4. `registry.tsx` 菜单项与 `routeViews` 路由一一对应，无悬空路由
5. 被删页面无残留 import（grep 确认）

---

## 6. 相关文档

| 文档 | 关系 |
|---|---|
| [ui-production-readiness-audit.md](./ui-production-readiness-audit.md) | 本计划的评估依据（问题清单 + 云厂商对照） |
| `AGENTS.md` | UI 方向规范（企业暗色、紧凑、避免装饰性渐变） |
| `src/navigation/registry.tsx` | 菜单/路由事实源，P1 多项需改此文件 |
