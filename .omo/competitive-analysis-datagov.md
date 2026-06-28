# DataGov 竞品分析报告

> 编制：DataGov 架构组 | 审阅状态：已审查
> 数据截止：2026 年 6 月 | 代码基线：127 源文件 / ~55,000 行 / Go + React

---

## 1 竞品格局

从五家云提供商的治理产品线出发，按**目录、血缘、质量、安全、联邦执行、凭据托管**六个维度横向对比。每一家都在某个方向做到了生产级完整度，但几乎没有一家做到了「控制面自持 + 数据面联邦可插拔」。

### 评分方法论

以下各厂商评估表采用 5 分制：

- ★★★★★ = 行业领先，功能完整且生产级成熟
- ★★★★ = 功能完备，有少量局限
- ★★★ = 基础可用，有明显短板
- ★★ = 仅满足最低需求
- ★ = 基本缺失

### 1.1 AWS：DataZone + Lake Formation + Glue

#### 1.1.1 产品拼图

AWS 的数据治理建立在三件套之上：

| 组件               | 职责                                   | 通信方式                           |
| ------------------ | -------------------------------------- | ---------------------------------- |
| **DataZone**       | 业务目录、项目域、发布/订阅、数据门户  | 面向数据消费者的 Portal UI         |
| **Lake Formation** | 细粒度访问控制（FGAC）、表/列/行级权限 | LF-TBAC 覆盖 Glue Data Catalog     |
| **Glue**           | 技术目录、爬虫、ETL 作业、数据血缘     | Glue Crawler → Data Catalog tables |

三层之间通过 IAM Role 临时凭证串联：Lake Formation 授权给 IAM Role，Glue 作业或 DataZone 用户以该 Role 访问 S3/Redshift 等底层存储，权限生命周期由 STS 管理（默认 1 小时，最长 12 小时）。

#### 1.1.2 架构特征

- **控制面 / 数据面分离**：控制面（DataZone catalog + Lake Formation policy）与数据面（Glue ETL、Athena 查询）通过 IAM 权限边界隔开。
- **非 AWS 数据源的桥接**：Lambda Connector 模式——用户在 Lambda 中实现一个轻量连接器，Lake Formation 通过该 Lambda 获取外部源的临时凭证后访问。这套机制是 AWS 自己对「联邦执行」的回答，但 Lambda 冷启动延迟、函数超时限制和 VPC 网络复杂性推高了运维成本。
- **强绑定**：整套体系依赖 IAM、STS、Glue Data Catalog、S3 权限模型。离开 AWS 账户体系，LF-TBAC 和 STS 临时凭证完全不可用。

#### 1.1.3 评估

| 维度         | 评分  | 说明                                                    |
| ------------ | ----- | ------------------------------------------------------- |
| 目录         | ★★★★  | Glue + DataZone 双目录，字段级搜索，但 CDK 自动化成本高 |
| 血缘         | ★★★   | Glue 自动血缘（Spark/Athena），不支持自定义 ETL         |
| 质量         | ★★    | Glue Data Quality（2023 新增），推荐规则有限            |
| 安全         | ★★★★★ | LF-TBAC + IAM 边界，AWS 生态内最强 FGAC                 |
| 联邦执行     | ★★    | Lambda Connector 是「桥」不是「面」，延迟和复杂度高     |
| 凭据托管     | ★★★★  | Secrets Manager + IAM Role 临时凭证，STS 链完整         |
| **致命弱点** | —     | **AWS 锁定**：IAM/STS/LF 无法跨云工作                   |

### 1.2 华为云 DataArts Studio

#### 1.2.1 产品全景

DataArts Studio 覆盖数据治理全生命周期——集成、开发、架构、质量、资产、服务、安全七个域，30 多种数据源连接器，6 维度质量模板（完整性、唯一性、及时性、准确性、一致性、有效性），自动血缘追踪，3 档定价（初级版、专家版、企业版）。

#### 1.2.2 关键技术特征

- **血缘**：基于 Atlas 的自研引擎，SQL 解析自动构建字段级血缘；支持 Spark/Flink SQL、DWS SQL、DLI SQL 等华为生态内引擎。
- **质量**：6 维度 × 规则模板库，自定义 SQL 质量规则，质量 Dashboard 含趋势、分布、TopN 问题表。
- **安全**：基于 Ranger 的 RBAC + 动态脱敏（数据预览/导出时按密级实时遮蔽），分类分级由敏感数据发现任务驱动，对接 MRS/DWS/DLI 多个引擎。

#### 1.2.3 评估

| 维度         | 评分  | 说明                                         |
| ------------ | ----- | -------------------------------------------- |
| 目录         | ★★★★  | 技术+业务双目录，字段标签                    |
| 血缘         | ★★★★  | 字段级自动血缘，覆盖华为数据引擎             |
| 质量         | ★★★★★ | 6 维度模板 + Dashboard，行业最完整           |
| 安全         | ★★★★  | 动态脱敏 + 分级分类，依赖 Ranger             |
| 联邦执行     | ★     | 华为云内闭环，跨云无路径                     |
| 凭据托管     | ★★★   | 依赖华为云 IAM/DEW，非自持                   |
| **致命弱点** | —     | **华为云内闭环**：联邦对象仅限华为生态数据源 |

### 1.3 阿里云 DataWorks

#### 1.3.1 安全模型亮点：I(P)DR 框架

DataWorks 的安全体系有一条清晰的框架线索——I(P)DR：

- **识别**（Identify）：敏感数据自动发现，9 级分类标签（相比行业普遍的 4 级更细粒度）
- **防护**（Protect）：静态脱敏 + 动态脱敏 + 列级访问控制，MaxCompute 内置数据加密
- **检测**（Detect）：行为审计、异常访问检测、风险评分
- **响应**（Respond）：自动阻断 + 告警 + 审批流

这个框架的独特价值在于它的「纵深」——大多数治理产品只做到识别+防护两层，检测和响应往往外包给 SIEM/SOC 系统。

#### 1.3.2 生态深度

- **14 种引擎**：MaxCompute、Hologres、EMR（Spark/Hive/Presto）、Flink、AnalyticDB 等均有专属连接器和血缘解析器。非阿里引擎通过标准 JDBC 接入。
- **API 市场**：DataService Studio 把治理过的表发布为 API，含限流、鉴权、版本管理，对接 API Gateway。
- **开发工作台**：DataWorks 的「数据开发」页面本身就是一套 Web IDE——SQL 编辑、任务调度、依赖编排、发布审批在一页内完成闭环。

#### 1.3.3 评估

| 维度         | 评分  | 说明                                    |
| ------------ | ----- | --------------------------------------- |
| 目录         | ★★★★  | MaxCompute 深度目录，支持自定义标签体系 |
| 血缘         | ★★★★  | 14 引擎字段级血缘                       |
| 质量         | ★★★★  | 与 DataArts 接近，模板少一些            |
| 安全         | ★★★★★ | I(P)DR 框架 + 9 级分类，纵深最好        |
| 联邦执行     | ★     | 阿里云内闭环                            |
| 凭据托管     | ★★★   | KMS + RAM，不自持                       |
| **致命弱点** | —     | **阿里云锁定 × MaxCompute 深度绑定**    |

### 1.4 腾讯云 WeData

#### 1.4.1 Unity Semantics：语义层的差异化

WeData 在 2024 年底之后明显把战略重心转向「语义层」——Unity Semantics 提供 MCP/API/JDBC 三种协议的统一语义层出口，让 BI 工具、AI Agent、数据应用通过一致的业务语义（维度、度量、关系）访问底层数据，而不是直接面对物理表和字段名。

这是五家竞品中唯一把语义层提升到产品战略高度的方案。DataArts 和 DataWorks 的语义更多存在于血缘模型的元数据标注，没有对外开放为可查询的语义 API。

#### 1.4.2 其他特征

- **多模态目录**：结构化（表/列）+ 非结构化（HDFS/HBase/COS 对象），Ranger 统一权限。目录搜索支持自然语言。
- **AI Agent Ready**：WeData 内置 AI 助手可执行 DDL 审核、质量规则推荐、数据目录问答。
- **脱敏**：静态脱敏（批量）+ 动态脱敏（查询时实时遮蔽），按角色/密级混合策略。

#### 1.4.3 评估

| 维度         | 评分  | 说明                                       |
| ------------ | ----- | ------------------------------------------ |
| 目录         | ★★★★★ | 多模态目录 + 语义层，NLP 搜索              |
| 血缘         | ★★★   | 字段级解析覆盖有限（EMR Hive/Spark 为主）  |
| 质量         | ★★★   | 模板库较基础                               |
| 安全         | ★★★★  | Ranger + 动静态脱敏                        |
| 联邦执行     | ★     | 腾讯云内闭环                               |
| 凭据托管     | ★★★   | CAM + SSM，不自持                          |
| **致命弱点** | —     | **语义层强但执行面弱**，无法联邦到外部引擎 |

### 1.5 Microsoft Purview

#### 1.5.1 产品定位

Purview 是微软的统一数据治理 SaaS：单一目录覆盖 Azure Data Lake、Synapse、Power BI、SQL Server，外加 ~30 种非 Azure 连接器。Governance Domain 特性允许大型组织按业务域拆分目录管理边界，每个域有独立的 Owner、Steward 和 Glossary。

#### 1.5.2 AI Copilot 成熟度

Purview 的 AI Copilot 在竞品中落地最深——它不只是问答助手，而是嵌入了目录搜索、术语推荐、分类建议、质量规则生成等全部治理流程。例如：用户输入一段自然语言描述，Copilot 自动生成对应的 Glossary Term、分类标签和建议的扫描规则。这在效率维度上远超过手工配置。

#### 1.5.3 成本与局限

- **成本模型**：按「资产数 × 天」计费，目录扫描约 $0.50/asset/day。1000 个表连续扫描，月费约 $15,000。对于资产量在万级以上的大中型企业，成本快速攀升。
- **非 Azure 连接器**：约 30 个，但扫描深度和更新频率远不如 Azure 原生连接器（如 Synapse、Power BI 的血缘自动发现）。对于多云混合环境，Purview 更像 Azure 的「统一视图」而非真正的多云治理平台。
- **执行面缺失**：Purview 是纯控制面产品。它扫描、分类、构建目录，但本身不提供联邦查询、数据预览或 SQL 执行——这些能力需要由 Azure 数据引擎提供。

#### 1.5.4 评估

| 维度         | 评分  | 说明                                        |
| ------------ | ----- | ------------------------------------------- |
| 目录         | ★★★★★ | SaaS 统一目录 + 治理域，AI Copilot 嵌入最深 |
| 血缘         | ★★★★  | Azure 引擎自动血缘，非 Azure 依赖扫描器     |
| 质量         | ★★★   | 规则推荐依赖 Copilot，模板有限              |
| 安全         | ★★★★  | 分类标签 + MIP 敏感度标签联动               |
| 联邦执行     | ★     | 纯控制面，无执行能力                        |
| 凭据托管     | ★★★   | Key Vault + Managed Identity，Azure 内闭环  |
| **致命弱点** | —     | **纯控制面，无执行能力；成本高昂**          |

### 1.6 五家竞品横向汇总

| 维度         | AWS (DataZone+LF)         | 华为 DataArts             | 阿里 DataWorks           | 腾讯 WeData                  | 微软 Purview               |
| ------------ | ------------------------- | ------------------------- | ------------------------ | ---------------------------- | -------------------------- |
| 目录与搜索   | ★★★★ Glue+DataZone 双目录 | ★★★★ 技术+业务双目录      | ★★★★ MaxCompute 深度目录 | ★★★★★ 多模态+语义层 NLP 搜索 | ★★★★★ SaaS 统一目录+治理域 |
| 血缘         | ★★★ Glue 自动血缘         | ★★★★ 字段级（Atlas 引擎） | ★★★★ 14 引擎字段级       | ★★★ 字段级有限覆盖           | ★★★★ Azure 引擎自动血缘    |
| 质量         | ★★ Glue Data Quality      | ★★★★★ 6 维度+模板库       | ★★★★ 接近 DataArts       | ★★★ 基础模板                 | ★★★ Copilot 推荐           |
| 安全与分类   | ★★★★★ LF-TBAC+STS         | ★★★★ 动态脱敏+Ranger      | ★★★★★ I(P)DR 纵深        | ★★★★ 动静态脱敏+Ranger       | ★★★★ MIP 标签联动          |
| 联邦执行     | ★★ Lambda Connector（桥） | ★ 华为云内闭环            | ★ 阿里云内闭环           | ★ 腾讯云内闭环               | ★ 纯控制面无执行           |
| 凭据托管     | ★★★★ STS 临时凭证         | ★★★ IAM/DEW               | ★★★ KMS/RAM              | ★★★ SSM                      | ★★★ Key Vault              |
| **核心锁定** | IAM/STS/S3                | 华为云                    | MaxCompute               | 腾讯云                       | Azure/Power BI             |

---

## 2 联邦架构：DataGov × Drift × CipherVault

DataGov 与五家竞品最大的设计分岔在于——它不自建数据代理引擎，也不依赖云厂商的 IAM 体系来做凭据交换。它的控制面（DataGov API + PostgreSQL）与数据面（Drift 实例群）通过一个明确的「联邦契约」解耦，凭据托管在独立的 CipherVault 中。

### 2.1 三角色拓扑

```
                  DataGov 控制面（唯一）
          全量数据源元数据 + Drift 实例注册表
            密码仅写 vault，DB 只存 secret_ref
                            │
      ┌──────────┬──────────┼──────────┬──────────┐
      ▼          ▼          ▼          ▼          ▼
  dev-Drift  prd-Drift  国内云-Drift  国外云-Drift   ...   (N 个独立实例)
  独立存储    独立存储    独立存储      独立存储
      │          │          │          │
   dev 库群   prd 库群   国内云库群   国外云库群
      │          │          │          │
      └──────────┴──────────┴──────────┴──────────┘
                      ▲
          ┌───────────┴───────────┐
          │  共享中心 CipherVault  │
          │  KV-v2 shim (8200)    │
          │  secret_ref 全局命名空间 │
          └───────────────────────┘
```

核心特征：

1. **每 Drift 实例是独立部署单元**：独立进程、独立存储、独立连接池。连接/任务状态不跨实例共享。
2. **就近连接原则**：Drift 实例只管它所在环境/网络内可达的数据库。
3. **DataGov 唯一控制面**：持有全量元数据，按实例 tags（env/region/cloud）路由。
4. **共享中心 vault**：DataGov 与所有 Drift 共用同一 vault；密码单点写入，secret_ref 全局唯一。

### 2.2 凭据生命周期：WriteSecret → Bind → Sync

#### 2.2.1 Secret 写入（WriteSecret）

用户创建数据源时，DataGov 后端不走 DB 存密码。完整路径：

```
POST /v1/secret/data/datagov/{dsID}
  Header: X-Vault-Token: <shared_static_token>
  Body:   {"data":{"password":"...","username":"..."}}

返回 secret_ref: vault:secret/data/datagov/{dsID}#password
```

- DataGov 的 `vault.Client` 是纯 `net/http` 实现，不引入 HashiCorp Vault SDK。
- CipherVault（mini-vault）仅实现 KV-v2 读写 + 健康探活，不支持 AppRole、Lease 续约、动态凭证。
- DB 中 `data_source_credentials` 表只存 `secret_ref`（vault:...格式字符串）和 `credential_type='vault'`，`password_ciphertext IS NULL`。

#### 2.2.2 Drift 绑定（Bind）

DataGov 通过 Drift HTTP Client 向指定 Drift 实例注册连接：

```
POST {drift_endpoint}/api/v1/connections
  Authorization: Bearer drift_<token>
  Body:
    {
      "name": "datagov_{dsID}",
      "db_type": "postgresql",
      "host": "10.40.64.101",
      "port": 5432,
      "database_name": "datagov_sample",
      "username": "postgres",
      "secret_ref": "vault:secret/data/datagov/{dsID}#password",
      "credential_purpose": "migration"
    }
```

关键细节：

- DataGov **不下发明文密码**——只传递 `secret_ref`。Drift 收到后自行从共享 vault 读取密码。
- DataGov **不传 `credential_source`**——该字段由 Drift 端根据 `secret_ref` 自动派生。
- 多实例绑定语义：同 env 内可绑定多个 Drift 实例（冗余 + 负载均衡），绑定状态记录在 `datasource_drift_bindings` 表（pending/registered/failed）。

#### 2.2.3 目录同步（Sync）

这是 Drift 从「连接代理」升级为「联邦数据面」的关键环节：

```
DataGov 触发同步
  → 解析数据源绑定的 Drift 实例集合
  → 调 Drift: GET /api/v1/tables
  → 返回 table + column 清单
  → DataGov upsert 到 asset_tables / asset_columns
  → 写入 metadata_sync_runs 同步历史
```

与 AWS Lambda Connector 的「桥接模式」不同，Drift 不是一次性的网络桥接——它是一个**常驻联邦执行面**：管理持久连接池、缓存 schema、承载查询作业（Query Job）、返回数据采样（Preview），构成了数据面全部运行时能力。

### 2.3 联邦握手：自动纳管

用户在 DataGov 添加 Drift 实例时，不需要手动搬运 token。流程：

```
1. 用户填 endpoint + 握手密钥
2. DataGov 调 Drift: POST /api/v1/federation/handshake
   请求体: { datagov_id, datagov_endpoint, handshake_secret }
3. Drift 验证 datagov_id（是否在 trusted_datagov 列表中）、
   密钥、出口 IP（是否在 allowed_cidrs 中）
4. 成功返回 { token, service_account_id, role, capabilities }
5. DataGov 将 token 写入 drift_instances 表
```

前端全程不展示 token 明文。握手失败按 Drift 返回的哨兵错误码给出可操作的中文提示（如「请确认 endpoint 正确」「请检查握手密钥」「请加本机出口 IP 到白名单」）。

### 2.4 已知缺口：凭据模型待强化

当前 Drift+Vault 的凭据流转存在三个已知安全边界未闭合：

#### 缺口 A：密码在传输中暴露给 Drift

虽然 DataGov 不下发明文密码到 Drift（只传 `secret_ref`），但 Drift 收到 `secret_ref` 后**必须从 vault 读到明文密码才能连接目标数据库**。这意味着密码在 DataGov → vault 写入（一次）和 vault → Drift 读取（每次连接建立时）两个路径上都以明文传输。

> **行业对比**：AWS Lake Formation + STS 通过临时凭证避免了「明文密码在网络中传输」的问题——Lake Formation 下发的不是凭证而是 IAM Role 的临时 token（有效期 1 小时），即使被截获也难以长期利用。

#### 缺口 B：secret_ref 在 DB 中以明文存储

`data_source_credentials.secret_ref` 存的是 `vault:secret/data/datagov/{dsID}#password` 这样的纯文本引用。它本身不是密码，但泄露后结合被攻破的 vault token，攻击者可以直接拼出完整的 KV 路径和字段名去 vault 读取密码。AWS Secrets Manager 的方案是——DB 中只存 `arn:aws:secretsmanager:...`，而 arn 的解析需要 IAM 鉴权，提升了利用门槛。

#### 缺口 C：无 Token Broker，无 Workload Identity

当前三方的认证模型是「共享静态 token 三处同值」——DataGov `DATAGOV_VAULT_TOKEN`、Drift `DRIFT_VAULT_TOKEN`、CipherVault `MINI_VAULT_TOKENS`。这是本机联调的最小可行方案。但在多环境/多租户场景下：

- 任何一方 token 泄露，攻击者可直接读写 vault 中所有 secret。
- Token 轮换需要三方同步（停服 → 改三处 → 重启），运维窗口成本高。
- 无法按「哪个 DataGov 实例、哪个 Drift 实例、读哪个数据源」做细粒度授权。

---

## 3 行业最佳实践与架构基准

以下五个方向构成了数据治理凭据安全的「黄金标准」。DataGov 已在其中两个方向迈出了第一步，其他方向则是可规划的演进路线。

### 3.1 Token Broker：短期、作用域受限的令牌

AWS 的 STS（Security Token Service）和 GCP 的 Workload Identity Federation 都遵循同一个原则：**不发放长期密钥，只在需要时签发短期、作用域受限的令牌**。

标准流程：

```
Client → Token Broker: 我以 Workload Identity 的名义
  请求访问资源 A，scope=read，ttl=15min
Token Broker → Identity Provider: 验证 Workload Identity
Token Broker → Client: 签发 JWT (sub=client, scope=A:read, exp=now+15min)
Client → Resource: 出示 JWT
Resource → Token Broker: 验证 JWT 有效性
```

DataGov 场景下的 Token Broker 映射：

- **Client**：Drift 实例（需要连接数据库）
- **Token Broker**：待建设（当前无，由 vault 静态 token 代替）
- **Resource**：CipherVault（读取密码）或直接目标数据库
- **Scope**：仅该数据源、仅该 Drift 实例

引入 Token Broker 后的效果：即使 Drift 实例被攻破，攻击者获得的 token 也只有 15 分钟有效期且仅能读取特定数据源的密码，无法横向移动到 vault 中其他 secret。

### 3.2 五平面参考架构：决策与执行的分离

Gartner 和 Google Cloud 的数据治理参考架构普遍区分五个平面：

| 平面             | 职责                                       | DataGov 映射                                         |
| ---------------- | ------------------------------------------ | ---------------------------------------------------- |
| **策略控制面**   | 定义质量规则、分类标准、安全策略、审批策略 | DataGov 前端 + API（已具备）                         |
| **元数据控制面** | 技术/业务元数据存储、血缘、术语表          | DataGov 资产/元数据模块（已具备）                    |
| **安全控制面**   | 分类分级、脱敏策略、访问控制矩阵           | DataGov 安全模块（基础具备）                         |
| **联邦执行面**   | 代理连接、执行 SQL、数据采样、质量校验     | Drift 实例群**（已具备，DataGov 的核心差异化能力）** |
| **观测与审计面** | 同步历史、查询日志、Token 用量、操作审计   | DataGov 审计/操作日志（已具备）                      |

五家竞品中，AWS（DataZone + Lake Formation）、华为（DataArts）、阿里（DataWorks）、腾讯（WeData）都有完整的策略/元数据/安全三个控制面，但**第四面（联邦执行面）几乎全部缺位**：

- **AWS** 的 Lambda Connector 是「函数级桥接」而非常驻执行面
- **华为/阿里/腾讯** 的执行面完全在各自云平台内部闭环
- **微软 Purview** 是纯控制面产品

这意味着：DataGov + Drift 架构是目前唯一一个「**把联邦执行面作为独立可插拔产品层**」的方案。Drift 实例的部署不依赖任何云平台的 IAM、网络或存储模型——一个 Go 二进制 + 一个 SQLite 文件（或 PG 实例）即可在任何环境跑起来。

### 3.3 Sovereign Execution Broker（SEB）：认证执行边界

在高度合规的场景（如政务、金融），联邦执行面的安全性要求远超「带 token 调 HTTP」。Sovereign Execution Broker 约定了一个更严格的模型：

- **认证执行边界**：Broker 运行在独立的安全域（专用子网/namespace），连接建立前 Broker 验证请求方的 Workload Identity（SPIFFE SVID 或 OIDC JWT）。
- **即时凭证铸造**：Broker 不预存任何长期密码。收到经过认证的请求后，Broker 向 vault/KMS 请求**一次性、限时（如 5 分钟）**的数据库凭证。
- **审计签名链**：每次凭证铸造生成不可否认的审计事件（含请求方 SPIFFE ID、目标数据源、目的、时间戳），事件链可被外部审计系统重放验证。
- **边界内执行**：SQL 查询在 Broker 所在边界内执行（「带计算到数据」而非「带数据到计算」），结果集不落盘。

DataGov 当前的 Drift Bind 流程（WriteSecret → POST /connections → Drift 读 vault → 连接池）距离 SEB 模型还有三个关键差距：

1. **无 Workload Identity**：Drift 向 vault 读密码时靠的是共享静态 token，而非短期 SPIFEE SVID。
2. **凭证非一次性**：Drift 连接池长期持有密码，而非每次查询前临时铸造。
3. **审计链路不完整**：当前审计日志记录了「谁触发了同步」「同步了多少表」，但未记录「Drift 实例 X 在时间 T 以何种身份读取了 vault 中的 secret Y」。

这三项差距并非当前阶段的「缺陷」——DataGov 1.0 的定位是**多云治理工作台的快速可用原型**。当产品推进到金融/政务等强合规场景时，SEB 或类 SEB 的加固会自然成为下一阶段的架构驱动力。

### 3.4 SPIFFE / OIDC 身份控制面

跨域（cross-domain）和跨信任边界（cross-trust-boundary）的数据治理绕不开一个根本问题：**如何在不同的组织、云账号或网络域之间统一表达「谁在请求什么」**。

SPIFFE（Secure Production Identity Framework for Everyone）和 OIDC（OpenID Connect）提供了两个互补的路径：

|              | SPIFFE                                             | OIDC                                                 |
| ------------ | -------------------------------------------------- | ---------------------------------------------------- |
| 身份载体     | X.509 SVID（TLS mTLS）或 JWT SVID                  | JWT（Bearer Token）                                  |
| 适用场景     | 服务间 mTLS 通信、低延迟内部调用                   | 跨组织、浏览器到服务、第三方集成                     |
| 信任根       | SPIFFE Trust Domain（如 `spiffe://datagov.io`）    | OIDC Provider（如 Google、Auth0）                    |
| DataGov 场景 | Drift 实例 ↔ DataGov 控制面 → vault 的内部服务链路 | 联邦外部组织的 DataGov ↔ 被治理方 DataGov 的跨域授权 |

当前 DataGov 的认证模型离 SPIFFE 尚远：服务间认证靠静态 token（`DATAGOV_DRIFT_TOKEN` + `DATAGOV_VAULT_TOKEN`），没有 SVID 签发和轮换机制。引入 SPIFFE 后的理想状态：

```
Drift 实例启动
  → SPIFFE Agent 向 Trust Domain 注册
  → 获取 SVID (spiffe://datagov.io/drift/prd-cn1)
  → 以 SVID mTLS 连接 DataGov 控制面
  → DataGov 通过 SVID 识别「这是 prd 环境的 cn1 实例」
  → DataGov 向 vault 请求该实例有权访问的数据源密码
  → vault 验证 DataGov 的 SVID → 签发短期 vault token
  → Drift 用短期 token 读密码 → 建立连接池
```

这个链路上，没有任何长期静态 token 在代码、环境变量或 HTTP 头中传递。

### 3.5 GCP Workload Identity Federation + Secret Manager

Google Cloud 的凭据模式值得单独拆开看，因为它最接近 DataGov 未来可能需要面对的「多云工作负载身份」场景：

- **Workload Identity Federation**：允许非 GCP 工作负载（如 AWS EC2、Azure VM、私有 DC 的 Kubernetes Pod）通过外部 IdP（OIDC 或 SAML）获取 GCP 短期访问令牌，**不需要导出 GCP Service Account Key**。
- **Secret Manager**：按 secret → version 管理凭据。读取时 IAM 鉴权 + 审计日志记录每次 access。
- **组合效应**：一个 Drift 实例（假设跑在阿里云 ECS 上）可以通过 OIDC 向 GCP Workload Identity Federation 证明「我是 namespace=datagov 的 drift-prd-cn1 Pod」，拿到 GCP 短期 token 后去 Secret Manager 读取密码。全程无长期密钥落盘，审计日志追溯到具体的 Kubernetes Pod。

这个模式的核心理念——「工作负载身份 + 短期令牌 + 中心化秘密管理」——与前面讨论的 Token Broker 和 SPIFFE 形成完整的架构拼图。DataGov 如果未来要支持「DataGov 控制面在 A 云、Drift 在 B 云、数据库在 C 云」的完全分布式部署，GCP 的这套模式是最值得参考的实现路径。

---

## 4 DataGov 定位

### 4.1 核心差异化优势

在五家竞品的对照下，DataGov 有三个结构性优势：

1. **厂商无关，不被锁定**  
   不与任何云 IAM 体系、存储模型、计算引擎绑定。DataGov 的 PostgreSQL + Go + React 技术栈是全行业最通用的选择。用户可以把 DataGov 放在自己控制的基础设施上（私有 DC、任意云 VM、托管 Kubernetes），Drift 实例按需部署到离数据最近的网络位置。

2. **联邦数据面，不只是目录**  
   五家竞品中，四家是「治理平台 + 自家云内执行」，Purview 是纯治理平台。DataGov + Drift 是唯一一个将联邦执行作为独立产品层的方案。这意味着用户不仅能在 DataGov 上看到所有数据源的目录和血缘，还能通过 Drift 跨环境执行 SQL、采样数据、跑质量校验——控制面和执行面在同一个治理工作台上闭环。

3. **模块化界限清晰**  
   11 个前端模块（总览、资产、元数据、标准、开发、质量、安全、服务、审批、系统、AI Copilot）+ 8 个 Go 后端模块（assets、metadata、development、iam、approvals、ai、system、tagdict），每个模块有独立的数据表、服务层和路由组。这种「模块化单体」的架构在功能扩展和维护成本之间取得了较好的平衡——不像微服务那样带来分布式复杂性，也不像巨型单体那样随着代码增长快速腐化。

### 4.2 当前瓶颈

| 瓶颈                                                | 严重程度 | 影响                                                                                               |
| --------------------------------------------------- | -------- | -------------------------------------------------------------------------------------------------- |
| 凭据模型未加固（无 Token Broker、共享静态 token）   | 中       | 当前仅单机联调可接受，多租户/生产场景需升级                                                        |
| 无 Workload Identity（无 SPIFFE/OIDC）              | 中       | 服务间认证靠静态 token，无法细粒度授权                                                             |
| 密码在 Drift 侧明文解析                             | 低       | 与行业平齐（所有代理引擎都需读明文连接），可通过 SEB 即时铸造缓解                                  |
| secret_ref 在 DB 中以明文存储                       | 低       | secret_ref 本身不含密码明文，风险暴露需结合 vault token 泄露；引入短期 token 后此缺口自动闭合      |
| 前端路由缺失（质量/安全/标准/首页无 backend proxy） | 低       | 已修复 — 已添加 Vite proxy + Go backend 路由 home(1)/quality(5)/security(5)/standard(4) 共 15 端点 |
| E2E 测试覆盖率低（仅 1 条 Playwright 核心路径）     | 低       | 当前为原型阶段可接受，生产前需补联邦执行 E2E                                                       |

### 4.3 推荐 Roadmap

#### 近期（原型验证期）

- **联邦执行端到端闭环**：完成「创建数据源 → vault 写密码 → Drift 绑定 → 目录同步 → SQL 执行 → 结果预览」全链路 E2E 测试。
- **多实例负载均衡**：Drift 实例绑定集合的 round_robin / health_first 选择策略已设计，完成编码和联调验证。
- **Mock 退出第二阶段**：质量规则、数据标准、安全分类等模块接入真实后端，减少 MSW 兜底的页面数量。
- **AI Copilot 联邦工具链**：AI 助手接入 Drift 联邦查询能力（「这张表里有没有符合条件的数据」「帮我分析 day-over-day 的变化趋势」），让 Copilot 不仅能解释 SQL，还能通过 Drift 真正执行和获取数据。

#### 中期（生产加固期）

- **Token Broker 引入**：在 DataGov ↔ Drift ↔ CipherVault 之间引入短期令牌机制，取代共享静态 token。初版可走 JWT + 固定 scope，不强制上 SPIFFE。
- **秘密轮换自动化**：凭据自动轮换（每 30 天），DataGov 通知 Drift 重建连接池，轮换历史写入审计日志。
- **Workload Identity 基础**：Drift 实例启动时向 DataGov 注册身份（实例 ID + 自签证书），DataGov 在允许的连接请求中携带该身份信息给 vault/vault 代理层。
- **质量/安全模块后端化**：质量规则引擎后端（质量检查执行）、安全分类扫描后端（敏感数据发现任务）。

#### 远期（多租户/多组织期）

- **SPIFFE 身份控制面**：建立 DataGov Trust Domain，所有 Drift 实例以 SPIFFE SVID 进行 mTLS 通信。
- **Sovereign Execution Broker**：将 Drift 升级为 SEB 兼容的执行边界——即时凭证铸造、边界内执行、不可否认审计签名链。
- **跨组织联邦**：组织 A 的 DataGov 授权组织 B 的 Drift 代理查询组织 A 的特定数据源，通过 OIDC 跨信任边界传递身份和权限。

### 4.4 一句话定位

**DataGov 是目前唯一一个把「厂商无关的多云治理控制面」和「可插拔联邦执行面」作为独立产品层来设计的开源治理工作台。** 它的控制面在竞品中不算最丰富（目录不如 Purview，质量不如 DataArts，安全不如 DataWorks），但它的联邦执行面是所有竞品都不具备的结构性优势——这个优势不是因为 DataGov 做得更多，而是因为它做得更少：它把执行交给 Drift 而不是自己内置，从而天然避免了云锁定。

---

## 附录 A：术语对照

| 术语         | 英文                       | DataGov 语境                                                 |
| ------------ | -------------------------- | ------------------------------------------------------------ |
| 控制面       | Control Plane              | DataGov API + PostgreSQL + 前端，管理元数据、策略、审计      |
| 数据面       | Data Plane                 | Drift 实例群，代理执行 SQL、数据采样、连接管理               |
| 联邦         | Federation                 | 多 Drift 实例按环境/地域独立部署，DataGov 统一路由           |
| 凭据引用     | Secret Reference           | `vault:secret/data/datagov/{dsID}#password` 格式的引用字符串 |
| 令牌代理     | Token Broker               | 签发短期、作用域受限令牌的中间服务（DataGov 当前缺失）       |
| 工作负载身份 | Workload Identity          | 服务实例的可验证身份标识（SPIFFE SVID 或 OIDC JWT）          |
| 主权执行边界 | Sovereign Execution Broker | 认证边界内即时凭证铸造 + 不可否认审计的联邦执行增强模型      |

## 附录 B：竞品信息来源

分析基于各厂商公开文档和产品页面（2025-2026 版本），技术实现细节以产品文档为准：

- AWS DataZone + Lake Formation：`docs.aws.amazon.com/datazone`、`docs.aws.amazon.com/lake-formation`
- 华为云 DataArts Studio：`support.huaweicloud.com/dataartsstudio`
- 阿里云 DataWorks：`help.aliyun.com/zh/dataworks`
- 腾讯云 WeData：`cloud.tencent.com/document/product/1267`
- Microsoft Purview：`learn.microsoft.com/en-us/purview`

> 产品能力评分和功能细节可能随厂商版本更新而变化。本报告旨在提供架构层面的结构性对比，而非功能清单的逐项校对。
