# UI 功能项生产准入评估报告

> 评估范围：全站 UI 功能项（10 个一级模块、44 个页面）。
> 评估标准：生产准入——无死代码、无运行时崩溃、无功能重叠、无占位桩。
> 评估方法：源码逐页核查 + 关键发现源码复核 + 四大云厂商产品对照。
> 评估日期：2026-06-16。

---

## 0. 文档定位

本文整合两轮评估产出：
1. **第一轮**：全站 44 页功能审计，识别阻塞项、重叠项、占位桩、菜单问题。
2. **第二轮**：针对两组核心重叠（数据目录/元数据查询、审计日志/操作日志），联网调研 AWS、阿里云、腾讯云、华为云数据治理产品，给出有业界依据的处置建议。

本文是**事实源 + 决策依据**，修复实施时以此为准。

---

## 1. 菜单与页面总览

当前导航结构（`src/navigation/registry.tsx`）：10 个一级模块，44 个页面。

| 一级模块 | 页面数 | 子页面 |
|---|---|---|
| 首页 | 1 | GovernanceHome |
| 工作台 | 1 | Dashboard |
| 数据资产 | 7 | 资产总览/业务域/资产注册/数据目录/数据地图/数据血缘/数据源管理 |
| 元数据管理 | 4 | 元数据模型/采集/维护/查询 |
| 数据标准 | 5 | 标准定义/映射/评估/数据字典/码值管理 |
| 数据质量 | 4 | 质量规则/核查/监控/报告 |
| 数据安全 | 5 | 安全分级/敏感识别/脱敏/访问控制/审计日志 |
| 数据开发 | 7 | 数据建模/脚本开发/任务编排/调度/实时计算/数据同步/任务运维 |
| 数据服务 | 3 | 指标管理/数据服务/数据共享 |
| 审批中心 | 3 | 待我审批/我发起的/已处理（复用 1 组件） |
| 系统管理 | 8 | 用户/角色/组织/通知/操作日志/运维监控/系统配置/数据面集成 |

---

## 2. 🔴 生产阻塞项（P0：上线前必须修复）

这些是上线即暴露的硬伤，纯 bug 修复，低风险。

| # | 问题 | 位置 | 性质 | 处置 |
|---|---|---|---|---|
| **B1** | **死代码文件** `ScriptDev-2.tsx`（478 行，与 ScriptDev 同名同功能，registry 未引用，grep 引用数=0） | `src/pages/development/ScriptDev-2.tsx` | 维护污染、混淆 | 删除 |
| **B2** | **TaskOrchestration 新建按钮无 onClick**——`<button><Plus/></button>`（line 203），无法创建编排 | `src/pages/development/TaskOrchestration.tsx:203` | 功能缺失 | 补 onClick 或移除按钮 |
| **B3** | **DataServiceApi 批量操作运行时崩溃**——调用了 `toast.success/error`（L220-221）但**未 import toast**（已核实：文件无 `react-hot-toast` import），点击批量操作即 ReferenceError | `src/pages/service/DataServiceApi.tsx:220-221` | 运行时崩溃 | 补 `import toast from "react-hot-toast"` |
| **B4** | **StandardEval 引用未定义变量**——`loadData`/`error` 在定义前被 render 引用（L83-84），渲染即崩 | `src/pages/standard/StandardEval.tsx` | 运行时崩溃 | 修复定义顺序 |

---

## 3. 🔴 功能重叠项（P1：上线前应决断）

### 3.1 重叠全景

| # | 重叠对 | 重叠程度 | 差异/边界 |
|---|---|---|---|
| **O1** | **DataDict ⇄ CodeManage** | 🚨 高度重复（494 行 vs 664 行） | 都是"分类/码集 + 值列表"CRUD，UX 近乎一致（category↔codeSet, item↔codeValue） |
| **O2** | **DataCatalog ⇄ MetadataQuery** | 🚨 高度重复 | 都是资产/元数据搜索发现 + 多维筛选 + 详情。详见 §4 云厂商对照 |
| **O3** | **AuditLog(security) ⇄ OperationLog(system)** | 🚨 近似重复（523 行 vs 557 行，~70% 结构相同） | 详见 §5 云厂商对照 |
| **O4** | **OperationsMonitor(quality) ⇄ TaskOps(development)** | ⚠️ 重复 + 错位 | 都是运维告警/健康监控。TaskOps 完整(520+行)，OperationsMonitor 单薄(217行)且错放 quality/ |
| **O5** | **GovernanceHome ⇄ Dashboard** | ⚠️ 双落地页 | 都是统计+导航+任务的着陆页 |
| **O6** | **MetadataManage 资产表 ⇄ DataCatalog** | ⚠️ 资产列表重复 | Manage 应聚焦维护工单流程，不应重复发现网格 |
| **O7** | **DataSource(metadata) ⇄ AssetRegister step1 ⇄ AssetOverview 数据源面板** | ⚠️ 同一实体三处展示 | DataSource 是 CRUD 属主，其他应消费不应重新列表 |

### 3.2 处置建议（O1, O4-O7）

| 重叠项 | 建议 | 理由 |
|---|---|---|
| **O1 DataDict/CodeManage** | **合并为一个**，或明确区分：DataDict=业务术语表，CodeManage=枚举码值 | 功能近乎一致，两套维护成本 |
| **O4 OperationsMonitor/TaskOps** | **删除 OperationsMonitor**（太薄且错放 quality/），或迁到 system/ 做平台监控 | TaskOps 是完整的任务运维版；OperationsMonitor 是冗余 SRE 桩 |
| **O5 GovernanceHome/Dashboard** | 明确各自定位：Home=治理战略总览，Dashboard=个人工作台；或合并 | 双落地页让用户困惑入口 |
| **O6 MetadataManage/DataCatalog** | Manage 聚焦工单流程，去掉重复的资产发现网格 | 资产发现归 DataCatalog |
| **O7 DataSource 三处展示** | 其他两处（AssetRegister/AssetOverview）消费 DataSource，不各自重新列表 | 单一数据源属主 |

---

## 4. O2 深度评估：DataCatalog ⇄ MetadataQuery（云厂商对照）

### 4.1 四大云厂商做法

| 厂商 | 产品 | 设计 |
|---|---|---|
| **阿里云 DataWorks** | **数据地图**（一个模块）含全局检索 + 元数据详情 + 血缘 + 类目管理 | 搜索与目录**合并在同一模块**，不分两页 |
| **AWS** | Glue Data Catalog（技术元数据存储）+ **Amazon DataZone**（数据发现/业务术语） | 分两层但面向**不同用户群**（工程师 vs 业务），不重复 |
| **腾讯云 WeData** | 数据资产管理内统一提供检索 + 目录 + 血缘 | 搜索与浏览**合并** |
| **华为云 DataArts** | 数据目录模块统一提供检索 + 分类浏览 | 同样**合并** |

**业界共识**：数据目录与元数据搜索**本质是同一件事的两个入口**（浏览 vs 搜索），不应拆成两个并列页面。阿里云/腾讯云/华为云都合在一个模块；AWS 虽分 Catalog + DataZone，但二者面向完全不同用户群且有明确层级（技术 vs 业务），不是功能重复。

### 4.2 当前项目问题

`DataCatalog` 和 `MetadataQuery` 面向**同一批用户、做同一件事**（资产/元数据发现 + 多维筛选 + 详情），是真正的重复。

### 4.3 建议

**方案 A（推荐）：合并为统一"数据目录"，搜索 + 浏览双模式**
- 保留 DataCatalog 为页面主体（资产浏览），整合 MetadataQuery 的搜索能力（跨类型：表/字段/源/模型/指标 + 热词 + 保存查询）
- 顶部全局搜索框（MetadataQuery 能力）+ 下方类目浏览/筛选（DataCatalog 能力）
- 删除 MetadataQuery 独立菜单项，或降级为目录页内"高级搜索"展开区
- 对标阿里云数据地图：一个模块既有搜索框又有类目树

**方案 B（保守）：保留两页但严格分区**
- DataCatalog = 已注册资产结构化浏览（类目树 + 列表）
- MetadataQuery = 跨类型联邦搜索（表/字段/指标/模型混排）
- 删除两页重复的筛选维度和详情抽屉，各自只保留独有部分
- 风险：用户仍会困惑"去哪找数据"

---

## 5. O3 深度评估：AuditLog ⇄ OperationLog（云厂商对照）

### 5.1 业界对"审计日志 vs 操作日志"的职能划分

这是调研的关键发现——**四大厂商都将二者分离，分开是行业标准**：

| 维度 | 操作日志 | 审计日志 |
|---|---|---|
| **目的** | 运维监控、行为追踪、故障排查 | 合规检查、安全分析、敏感操作溯源、责任界定 |
| **记录内容** | 用户日常操作（建表/跑任务/改配置） | 安全事件（敏感数据访问/权限变更/越权） |
| **使用者** | 开发/运维人员 | 安全团队/合规审计人员/管理层 |
| **留存要求** | 可定期清理 | 强不可变、长期留存（等保/GDPR/SOC） |

各厂实现：
- **阿里云 DataWorks**：ActionTrail（平台操作审计）vs 数据保护伞/安全中心（敏感数据访问审计）——两层分离
- **AWS**：CloudTrail（平台操作审计）vs Lake Formation 审计（数据湖权限/访问审计）——两层分离，后者审计上下文汇入前者但独立标注
- **华为云 DataArts**：CTS（云审计，平台操作）vs 日志审计（安全合规）——明确分离
- **华为云主题页直接定义**：审计日志=安全事件+合规；操作日志=日常行为+运维

### 5.2 当前项目问题

`AuditLog`（security）和 `OperationLog`（system）**概念上分得对**（安全审计 vs 管理操作），但**实现上重复**——~70% 的 UI 结构相同（事件列表 + 风险筛选 + 导出 + 概览卡），给用户"两个差不多的页面"的错觉。

### 5.3 建议

**方案 C（推荐）：保留双页（职能正确），抽共享组件 + 强化差异**

业界证明这两个职能应分开——不要合并页面。问题是 UI 重复，解法是抽共享组件：

1. **抽公共组件**：`<AuditEventTable>`（事件列表 + 筛选 + 分页）、`<ExportJobPanel>`（导出任务面板）、`<OverviewKpiRow>`（概览卡）——两页复用，消除 ~70% 重复代码
2. **强化各自独有部分**：
   - **OperationLog**：聚焦管理操作（配置变更/状态切换/资源 CRUD），保留"对象热榜 + 配置 diff 追踪"独有能力
   - **AuditLog**：聚焦数据安全（敏感数据访问 L2-L4/越权/权限变更），保留"traceId + 留存策略 + 风险事件"独有能力
3. **菜单文案明确区分**：操作日志 → "平台操作审计"（运维向）；审计日志 → "数据安全审计"（合规向）

**方案 D（不推荐）：合并为一个页面 + 域 tab**
- 违背业界惯例（四大厂商都分离），合并后单页过重、合规审计与运维操作混在一起更乱

### 5.4 核心判断标准

> **两个页面面向同一用户群做同一件事 → 合并；面向不同用户群（运维 vs 安全合规）做不同事 → 保留但去重。**
>
> O2 是前者（合并）；O3 是后者（保留 + 抽组件）。

---

## 6. 🟡 占位/桩功能（P2：迭代补全）

不影响主流程但生产环境显得不完整，需补全实际逻辑：

| 页面 | 桩功能 |
|---|---|
| Dashboard | 导出报告/新建任务/快捷操作/任务筛选/血缘图(SVG 硬编码) 均无 onClick 或非数据驱动 |
| AssetOverview | 导出/收藏按钮仅 toast，无实际逻辑 |
| DataCatalog | 详情抽屉的 申请权限/收藏/复制/分享 是 toast 桩 |
| MetadataCollect | 实时日志面板是硬编码 mock 字符串，非 API 驱动 |
| DataMap | 仅单一 mock 端点，偏展示性 |

---

## 7. 🟡 菜单结构问题

| 问题 | 说明 |
|---|---|
| MetricManage 归类错位 | 文件在 `quality/`，菜单放"数据服务"下。指标管理既跨质量又跨服务，需明确归属 |
| 审批中心模块覆盖窄 | ApprovalCenter 只硬编码 3 种 module type（data_model/data_standard/code_value），其他模块（资产/安全/开发）审批未覆盖 |

---

## 8. 生产准入结论

**当前不可直接上线。** 按优先级分三档：

| 优先级 | 项 | 性质 | 工作量 |
|---|---|---|---|
| **P0 必须立即修** | B1-B4（死代码 + 3 个 runtime 崩溃/功能缺失） | 纯 bug 修复，低风险 | 小 |
| **P1 上线前应决断** | O1-O4（4 组强重叠） | 需产品决断（合并/删除/抽组件） | 中 |
| **P2 迭代优化** | O5-O7 + 占位桩 + 菜单归类 | 逐步收敛 | 渐进 |

### 实施建议顺序

1. **P0 先行**（B1-B4）：删除死代码、补 import/onClick/定义顺序——低风险、立即可做
2. **O2 决断**：DataCatalog/MetadataQuery 合并（方案 A）——有业界依据，方向明确
3. **O3 实施**：AuditLog/OperationLog 抽共享组件（方案 C）——保留双页、消除重复
4. **O1/O4 决断**：DataDict/CodeManage 合并、OperationsMonitor 删除——需确认合并方向
5. **P2 渐进**：占位桩补全、菜单归类、O5-O7 边界明确

---

## 9. 参考来源（云厂商调研）

| 来源 | 链接 |
|---|---|
| 阿里云 DataWorks 数据地图 | https://help.aliyun.com/zh/dataworks/user-guide/data-map/ |
| 阿里云 DataWorks 数据目录 | https://help.aliyun.com/zh/dataworks/user-guide/data-directory/ |
| 阿里云 DataWorks 元数据检索 | https://help.aliyun.com/zh/dataworks/user-guide/metadata-search |
| 阿里云 DataWorks 操作审计 | https://help.aliyun.com/zh/dataworks/user-guide/use-actiontrail-to-query-behavior-events |
| AWS Glue Data Catalog | https://docs.aws.amazon.com/glue/latest/dg/catalog-and-crawler.html |
| AWS CloudTrail | https://aws.amazon.com/cn/cloudtrail/ |
| 腾讯云 WeData 操作审计 | https://cloud.tencent.com/document/product/629/96389 |
| 腾讯云 WeData 审计日志 | https://www.tencentcloud.com/zh/document/product/1155/62008 |
| 华为云 DataArts 审计与日志 | https://support.huaweicloud.com/productdesc-dataartsstudio/dataartsstudio_07_023.html |
| 华为云 审计日志和操作日志区别 | https://www.huaweicloud.com/theme/242623-5-S |
