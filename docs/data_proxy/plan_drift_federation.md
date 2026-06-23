# Implementation Plan: Drift 联邦架构（多环境/多地域数据面）

> 跨项目契约以 [CONTRACT.md](./CONTRACT.md) 为单一事实源；本文是 DataGov 侧的架构设计文档。
> 本文纠正前序「共享 PG 扁平多活」的模型假设，描述 Drift 作为**按环境/地域独立部署、联邦联通**的真实拓扑。
> **本文档为设计稿，尚未实施。代码改动需在本文评审通过后另开一轮进行。**
>
> 最后核验日期：2026-06-16。文中 `仓库:文件:行号` 均经源码核验。

---

## 0. 为什么有这份文档

前一轮「多活多节点」改动（`drift/discovery.go`、`drift/client.go` 的 `NodeDiscoverer`/`HealthAll`、`StaticDiscoverer`）建立在**错误假设**上：所有 Drift 节点共享一个 Postgres、地址列表扁平、任一节点等价。这与 Drift 的真实部署形态不符——Drift 的设计意图是**便于部署到任何环境**：一个 Drift 实例负责连接它所在环境/网络内可达的数据库，可以分别部署到 dev、prd、国内云、国外云，最终各实例与 DataGov 控制面联通。

本文重新建立正确的联邦模型，并明确前一轮哪些假设被推翻、哪些可保留。

三个仓库（本机 Linux 路径，沿用 CONTRACT.md §0）：

| 项目 | 仓库 | 角色 |
|---|---|---|
| **DataGov** | `/data/DataGov` | 唯一控制面：持有全量数据源元数据 + Drift 实例注册表，按 tags 路由到 Drift 实例 |
| **Drift** | `/data/drift` | 数据面（多实例联邦）：每实例独立部署、独立存储，管其本地可达数据库 |
| **CipherVault** | `/data/CipherVault` | 密钥服务：**共享中心部署**（见 §4 已决策） |

---

## 1. 真实联邦拓扑与前序假设的纠正

### 1.1 真实拓扑

```
                         DataGov 控制面（唯一）
              持有全量数据源元数据 + Drift 实例注册表
              密码写入共享中心 mini-vault（§4）
                                │
          ┌─────────────┬───────┴────────┬──────────────┐
          ▼             ▼                ▼              ▼
     dev-Drift     prd-Drift       国内云-Drift     国外云-Drift
   (独立存储)     (独立存储)       (独立存储)       (独立存储)
       │             │                │              │
    dev 库群      prd 库群         国内云库群      国外云库群
   (本地可达)    (本地可达)       (本地可达)      (本地可达)

          ┌─────────────────────────────────────────────┐
          │   共享中心 mini-vault（DataGov 与所有 Drift 共用）  │
          │   secret_ref 全局命名空间，单点写入              │
          └─────────────────────────────────────────────┘
```

核心特征：
1. **每个 Drift 实例是独立部署单元**：独立进程、独立存储（见 §1.4 对存储选型的建议）、独立连接池。连接/任务状态**不跨实例共享**。
2. **就近连接原则**：Drift 实例只管它所在环境/网络内可达的数据库。
3. **DataGov 是唯一控制面**：与多个异构 Drift 实例联通，持有全量数据源元数据，按实例 tags 路由。
4. **实例有身份（tags）**：每个 Drift 实例带 tags（env=dev/prd、region=cn/overseas、cloud=...），用于路由。tags 是开放键值对，便于后期扩展。
5. **共享中心 mini-vault**（§4 已决策）：DataGov 与所有 Drift 共用一个中心 vault；网络天然通（Drift 本就要与 DataGov 通讯）。

### 1.2 前一轮「共享 PG 扁平多活」被推翻的假设

| 前一轮假设 | 联邦真实情况 | 影响的代码 |
|---|---|---|
| 所有节点共享一个 PG | 每实例独立存储，连接不跨实例共享 | `client.go:58` `pickNode` 返回 `nodes[0]`（"任一等价"）失效 |
| 扁平 `[]Node` 地址列表 | 节点需带 tags 身份 | `discovery.go:16` `Node{ID,Address}` 无 tags |
| 单一共享 token | 不同环境/云的 Drift 可能有独立 token | `client.go:36` `Client.token` 单字段 |
| 全局 `datagov_<dsID>` 连接名 | name 在每个实例内重复，查找须限定实例 | `datasource.go:237,360` name 派生 + `FindConnectionByName` |
| 无数据源↔实例绑定 | 需显式绑定（冗余 + 负载均衡，§3） | 无对应表，需新增 |

> 注：`secret_ref` 全局命名（`datasource.go:248`）在共享中心 vault（§4）下**仍然成立**，无需命名空间化——这是方案 A 带来的简化。

### 1.3 当前代码事实（核验）

- **Drift 实例未持久化**：全 `migrations/` 无 `drift_instances`/`drift_nodes`/`data_planes` 表；Drift 配置仅 env-var（`config.go:81-86` `DriftConfig{Address,Addresses,Token}`）。
- **数据源无 Drift 绑定**：`data_sources` 表（`000001_core_foundation.sql:77-100`）无 `drift_instance_id`/绑定列；`data_source_credentials`（同文件 + `000009_vault_credential_integration.sql`）亦无。
- **`env` 仅为标签**：`env text NOT NULL DEFAULT '开发'`（`000001_core_foundation.sql:89`），无约束，`registerWithDrift`/`Client`/`pickNode` 从不读取它做路由。
- **连接名/secret_ref 全局派生**：`"datagov_" + id`（`datasource.go:237`）、`"vault:secret/data/datagov/" + id`（`datasource.go:248`）。

### 1.4 对 Drift 存储选型的建议（致 Drift 团队）

> 当前 Drift 仍依赖 Postgres（`drift/internal/metadata/store.go` pgxpool + DSN，`CONTRACT.md:149-164`）。本节是 DataGov 侧基于联邦定位提出的**架构建议**，非既成事实，依赖 Drift 团队决策。

联邦的核心理念是"Drift 便于部署到任何环境"。Postgres 作为外部依赖抬高了单实例部署门槛（每环境/每云都要起一个 PG）。建议 Drift 评估迁移到**嵌入式轻量库**（如 SQLite）：

- ✅ 零外部依赖：单二进制 + 单文件 DB，`scp + run` 即可部署到任意环境/云，极贴合"部署到任何环境"的定位。
- ✅ 降低联邦运维成本：N 个 Drift 实例不再需要 N 个 PG 实例。
- ✅ 性能足够：Drift 单实例管本地连接/任务元数据，非高并发写入场景，SQLite 足堪；联邦横向扩展由多实例承担，而非单实例 PG 性能。
- ⚠️ 需 Drift 评估：迁移成本（现有 27 个 migration 要适配）、并发写模型（SQLite WAL 模式）、与 lease 机制（`execution_leases`，依赖 PG 行锁）的兼容性。

> DataGov 侧的联邦模型**不依赖** Drift 的存储选型——无论 Drift 用 PG 还是 SQLite，DataGov 都把每个 Drift 当作独立黑盒实例。本建议仅为降低 Drift 联邦部署门槛。

---

## 2. Drift 实例注册表模型

### 2.1 新增 `drift_instances` 表

联邦下 Drift 实例必须作为**持久化、有身份**的对象管理（取代 env-var-only 配置）。

```sql
CREATE TABLE IF NOT EXISTS drift_instances (
  id            text PRIMARY KEY,                -- 如 drift-dev-cn1
  name          text NOT NULL,                   -- 展示名：dev-Drift / 国内云-Drift
  endpoint      text NOT NULL,                   -- API 地址，如 http://10.40.64.10:8090
  token         text NOT NULL DEFAULT '',        -- 该实例的 Bearer token（drift_<base64>）
  tags          jsonb NOT NULL DEFAULT '{}'::jsonb, -- 开放标签键值对：{"env":"dev","region":"cn","cloud":"aliyun"}
  status        text NOT NULL DEFAULT 'unknown', -- up / down / unknown（探活缓存）
  last_check_at timestamptz,                     -- 最近探活时间
  last_check_msg text NOT NULL DEFAULT '',       -- 探活信息/错误
  description   text NOT NULL DEFAULT '',
  deleted_at    timestamptz,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS drift_instances_endpoint_uk ON drift_instances(endpoint) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS drift_instances_tags_gin ON drift_instances USING gin (tags);
```

**tags 设计（采纳反馈）**：用单一 `tags jsonb` 字段存键值对，替代僵化的 `env`/`region` 列。
- 常见键：`env`（dev/prd）、`region`（cn/overseas）、`cloud`（aliyun/aws/azure）、`az`、`cluster`。
- 后期扩展新维度（如 `tier`、`cost-center`）无需改 schema，只加键值对。
- GIN 索引支持按 tag 高效过滤（如"查所有 env=dev 的实例"）。
- 路由匹配（§5）按 tags 键值过滤，而非固定列。

字段说明：
- `token`：**每实例独立 token**——联邦下不同环境/云的 Drift 实例用不同 service account 签发。
- `status`/`last_check_*`：探活缓存，供数据面集成页展示，减轻跨网络实时探活频率。

### 2.2 实例来源

- **引导（bootstrap）**：保留 `DATAGOV_DRIFT_ADDR`/`DATAGOV_DRIFT_ADDRESSES`/`DATAGOV_DRIFT_TOKEN` 作为启动时灌入默认实例的入口（向后兼容单实例部署）。tags 从 `DATAGOV_ENV` 等推导。
- **配置管理（近期）**：UI 增删改 Drift 实例（系统管理 → 数据面集成扩展）。
- **动态发现（后续）**：`NodeDiscoverer` 接口的 Nacos 实现，从注册中心拉取实例（tags 从 Nacos metadata 取）。

### 2.3 与前一轮 `DriftConfig` 的关系

前一轮 `DriftConfig{Address, Addresses, Token}`（`config.go:81-86`）降级为**单实例引导入口**：启动时若 `drift_instances` 为空，用 env 灌入一条默认实例。多实例管理以 DB 表为准。

---

## 3. 数据源 ↔ Drift 多对多绑定模型（冗余 + 负载均衡）

### 3.1 语义（采纳反馈）

同一个数据源可绑定**多个 Drift 实例**，目的是**冗余（HA）+ 性能负载均衡**：
- 绑定的多个实例是**同一环境内对该数据源的等价副本**（如 dev 环境部署 2 个 Drift 实例，都连同一个 dev 库；一个挂了另一个接管，正常时分担测试/查询负载）。
- **不是**把一个数据源分发到不同环境的 Drift（那是"跨环境"——由数据源本身的 env + 路由决定走哪个环境的实例群，绑定是在选定环境内的多副本）。

> 区分两个维度：
> - **环境路由**：数据源 env=dev → 在 tags.env=dev 的实例群中选（§5）。
> - **绑定冗余**：在该实例群内，用户可绑定多个实例做 HA/负载均衡（本节）。

### 3.2 新增 `datasource_drift_bindings` 关联表

```sql
CREATE TABLE IF NOT EXISTS datasource_drift_bindings (
  datasource_id    text NOT NULL REFERENCES data_sources(id) ON DELETE CASCADE,
  drift_instance_id text NOT NULL REFERENCES drift_instances(id),
  conn_name        text NOT NULL,                -- 该实例内的连接名（见 §5.2）
  secret_ref       text,                         -- 共享中心 vault 的 secret_ref（全局，§4）
  register_status  text NOT NULL DEFAULT 'pending', -- pending / registered / failed
  register_message text NOT NULL DEFAULT '',
  registered_at    timestamptz,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (datasource_id, drift_instance_id)
);
```

- 一对多：一个 `datasource_id` 对应多条 binding（绑定的每个 Drift 实例一条）。
- `secret_ref`：共享中心 vault 下全局不变（§4），多 binding 共享同一 secret_ref。
- `register_status`：best-effort（守 CONTRACT §5 step4：某实例注册失败不阻断其他）。

### 3.3 创建数据源流程（联邦版）

```
CreateDataSource(req):
  1. DataGov 落全量 data_sources 记录（单一事实源）
  2. 密码写入共享中心 mini-vault（单次，secret_ref 全局）
  3. 解析用户选择的 Drift 实例集合（默认按 env 路由 + 用户手动增减）
  4. 对每个选中实例：
       a. 用该实例 endpoint+token 调 POST /api/v1/connections（下发全局 secret_ref）
       b. 写一条 datasource_drift_bindings（registered/failed）
       c. 单实例失败不阻断其他
  5. 返回 CreateDataSourceResult{ DataSource, Bindings: [{instance, status, msg}] }
```

前端创建表单：在 env 选定后，展示该 env 下的可用 Drift 实例列表供用户**多选**（默认全选，用于冗余/负载均衡）。

### 3.4 测试数据源流程（联邦版）

```
TestConnection(dsID):
  1. 查 datasource_drift_bindings(dsID) 中 status=registered 的实例集合
  2. 按负载均衡策略选一个实例（轮询 / 健康优先 / 最少连接）
  3. 用该实例 endpoint+token 调 POST /api/v1/connections/<connID>/test
  4. 失败可自动切换到绑定集合中的下一个实例（HA 兜底）
```

不再用全局 `FindConnectionByName`（那是共享存储假设）；改为按绑定实例查找该实例内的连接。

---

## 4. 密码模型：共享中心 mini-vault（已决策）

### 4.1 决策

**采用共享中心 mini-vault**：DataGov 与所有 Drift 实例共用一个中心 CipherVault。

理由（采纳反馈）：
- Drift 本就需要与 DataGov 通讯，**网络天然通**，不存在跨网络回拉问题。
- 最大化复用现有 CONTRACT（§3 token 三处同值、§5 step1 DataGov 写 vault、step3 Drift 读 vault），**CONTRACT 几乎不动**。
- 密码单点写入、secret_ref 全局命名空间不变，**无一致性/轮换同步问题**。

### 4.2 与原 CONTRACT 的关系

- `secret/data/datagov/<dsID>` 全局命名空间**保留不变**（`datasource.go:248` 的派生逻辑继续有效）。
- 所有 Drift 实例的 `DRIFT_VAULT_ADDR` 指向同一中心 vault。
- 唯一需补充：CONTRACT §0/§4 明确 vault 是**共享中心部署**，且 `DRIFT_VAULT_ADDR` 对所有联邦实例指向同一地址（当前文档隐含单实例，需显式说明联邦共用）。

### 4.3 被排除的方案（仅作记录）

- 每实例独立 vault + DataGov 推密码：因网络已通，多 vault 带来的一致性复杂度无收益，排除。
- Drift 自带密码注册：违背 DataGov 控制面统一管理凭据定位，排除。

---

## 5. 路由依据与命名

### 5.1 路由层（按 tags 匹配）

`env` 列当前仅为标签（`000001_core_foundation.sql:89`）。联邦需路由层：

- **环境路由（第一维度）**：数据源 `env` 匹配 `drift_instances.tags->>'env'` 相同的实例群（dev 数据源 → tags.env=dev 的实例群）。
- **绑定冗余（第二维度）**：在该实例群内，用户可绑定多个实例（§3，HA/负载均衡）。
- **多标签路由**：tags 可承载更多维度（region/cloud），支持"dev + cn"组合过滤，后期无需改 schema。

### 5.2 连接名 / secret_ref

- **secret_ref**：全局保留 `vault:secret/data/datagov/<dsID>#password`（共享中心 vault，§4）。多 binding 共享同一 secret_ref。
- **连接名**：保留 `datagov_<dsID>`（每个 Drift 实例独立存储，name 在实例内唯一即可，无需跨实例命名空间化）。
- 绑定表 `conn_name`/`secret_ref` 列记录每 binding 的实际值（虽当前全局一致，留字段为未来弹性）。

---

## 6. 对现有代码的影响清单（不改代码，仅列）

### 6.1 需推翻

| 文件 | 现状 | 联邦下问题 |
|---|---|---|
| `drift/client.go:33-67` | `Client{discoverer, token}` 单 token，`pickNode` 取 nodes[0] | 需按绑定实例路由，每实例独立 token |
| `drift/discovery.go:16` | `Node{ID,Address}` 无 tags | Node 需带 tags 身份 |
| `system_phase2.go` `handleDriftStatus` | 聚合假设共享存储（`ListConnections` 查一次） | 需按实例分别探活 + 分别统计连接数 |
| `datasource.go:237,360` | name 派生 + `FindConnectionByName` | 需按绑定实例查找 |

### 6.2 可保留

- `NodeDiscoverer` 接口抽象（`discovery.go:23`）——联邦实例发现仍可用此接口（Nacos 实现时 Node 携带 tags）。
- HTTP 方法线格式：`RegisterConnection`/`TestConnection`/`ListConnections`（`client.go`）。
- `CreateConnectionRequest` 结构 + password/secret_ref 互斥规则（`client.go:86-97`）。
- `HealthAll` 并发探活模式（`client.go:275`）——改为按 drift_instances 表逐实例探活。
- best-effort 注册不阻断创建（`datasource.go:205-218`，守 CONTRACT §5 step4）。
- secret_ref 全局派生（`datasource.go:248`，共享中心 vault 下仍成立，§4）。

### 6.3 需新增

- `drift_instances`（tags jsonb）/ `datasource_drift_bindings` 两张表（§2.1、§3.2）。
- 按实例路由的 client（实例注册表驱动，取代扁平 pickNode）。
- Drift 实例管理 UI（系统管理 → 数据面集成扩展，增删改实例 + tags）。
- 创建数据源表单：env 选定后多选 Drift 实例。
- 绑定集合内的负载均衡选择策略。

---

## 7. 与上一轮多活改动的差异 + 迁移路径

### 7.1 差异

前一轮 `StaticDiscoverer`/`HealthAll`（`drift/discovery.go`、`drift/client.go`）是**过渡产物**，假设共享存储扁平多活。联邦模型下：

- `Node` 需从 `{ID,Address}` 扩展为 `{ID,Address,Tags map[string]string,Token,...}`（携带身份与凭据）。
- `HealthAll` 从"并发探活扁平节点列表"改为"按 drift_instances 表逐实例探活"。
- `pickNode`（任一等价）改为"按数据源绑定集合 + 负载均衡策略选具体实例"。
- secret_ref 全局命名**保留**（共享中心 vault，§4）——这是联邦相对前一轮少改动的一点。

### 7.2 迁移路径（增量，不破坏单实例部署）

1. **引入 `drift_instances` 表**（tags jsonb），启动时若表空则用 `DriftConfig` env 灌入一条默认实例（tags 从 `DATAGOV_ENV` 推导）。现有单实例部署无感。
2. **client 改为实例注册表驱动**：方法接收 `instanceID` 参数，按实例取 endpoint+token。
3. **引入 `datasource_drift_bindings`**：现有数据源迁移时，按默认实例补一条 binding。
4. **逐步废弃扁平 `pickNode`/`StaticDiscoverer`**：单实例场景退化为一实例的特例。
5. 前端创建表单升级 env→实例群多选；数据面集成页升级为实例列表（带 tags）+ 每实例健康/连接数。

---

## 8. 自动纳管：联邦握手自动获取 token

### 8.1 目标

用户在 DataGov「添加 Drift 实例」时，填 endpoint + 握手密钥 + datagov_id，点一下即从 Drift 自动获取 token 并注册入库，**不再手动搬运 token**。token 全程不进入日志、不在前端展示明文。

### 8.2 Drift 握手端点（Drift 侧已就绪，DataGov 直接调）

```
POST <drift_endpoint>/api/v1/federation/handshake
Content-Type: application/json
（无 Bearer，公开端点）

请求体：
{
  "datagov_id": "datagov-cn1",
  "datagov_endpoint": "http://<本DataGov回址>:8080",
  "handshake_secret": "双方约定的密钥"
}

成功 200 返回：
{ "status":"ok", "token":"drift_xxx", "service_account_id":"sa_xxx", "role":"datagov_service", "capabilities":[...] }
```

### 8.3 DataGov 侧实现

- **drift client**（`drift/client.go`）新增 `Handshake(ctx, endpoint, datagovID, datagovEndpoint, secret) (*HandshakeResult, error)`：10s 超时；失败按状态码 + body 关键词分类成哨兵 error（`ErrDriftUnreachable`/`ErrSecretMismatch`/`ErrIPNotAllowed`/`ErrInstanceRevoked`/`ErrDatagovNotDeclared`/`ErrFederationDisabled`/`ErrHandshakeRateLimited`）。token 不打日志。
- **服务层**（`metadata/datasource.go`）新增 `ProvisionDriftInstance(ctx, req, datagovID, datagovEndpoint)`：握手拿 token → 复用现有 `CreateDriftInstance` 落库（**不新建表**）→ 返回 `{instance, handshake:"ok"}`。`datagovID` 与 `datagovEndpoint` 均由 server 层从 cfg 注入（平台级全局身份，不让用户每次填）。
- **编排端点** `POST /api/v1/metadata/drift-instances/provision`（权限 `system:manage`）。请求体只含 `{id, name, endpoint, tags, handshake_secret, description}`——**不含 `datagov_id`**。
- **config** 新增两个全局配置：
  - `DriftConfig.DatagovID`（env `DATAGOV_ID`，如 `datagov-cn1`）：本 DataGov 在 Drift trusted_datagov 中的身份标识。联邦握手必备，全局唯一——一个 DataGov 只有一个 id，不管连多少个 Drift 实例都用同一个。未配置时 provision 返回可操作错误「请管理员设置 DATAGOV_ID」。
  - `DriftConfig.PublicEndpoint`（env `DATAGOV_PUBLIC_ENDPOINT`）：握手时告诉 Drift 本 DataGov 回址。空则回退 `http://HTTP.Addr()`（默认 `127.0.0.1:8080`，对 Drift 通常不可达——**生产环境务必配置 PUBLIC_ENDPOINT**）。
- **main.go 解耦**：`driftClient` 始终构造（不再受 `DATAGOV_DRIFT_TOKEN != ""` 门控）。DataGov 始终连 Drift；provision 流程发生在「还没有 token」时，必须能调 Drift 公开端点。DataGov 直连仅作概念预留，不设计不编码。

> **设计决策（datagov_id 下沉为全局配置）**：初版曾把 `datagov_id` 作为 provision 请求体字段让用户每次填，但这违背其语义——`datagov_id` 是**本 DataGov 自身的身份**（"我是谁"），不是每个 Drift 实例的属性。不管连 dev/prd/国内云/国外云哪个 Drift，握手里带的都是同一个值。让用户每次填既累又易错（填错即 404 NOT_FOUND）。故下沉为 `DATAGOV_ID` 全局配置，server 层注入，前端表单不再出现该字段。

### 8.4 错误码 → 可操作中文提示（server 层 `writeProvisionError`）

| Drift 响应 | 哨兵 error | HTTP | DataGov UI 提示（含下一步） |
|------------|-----------|------|---------------------------|
| 网络超时/拒绝 | `ErrDriftUnreachable` | 502 | 无法连接 Drift，请检查 endpoint 是否正确、Drift 是否正在运行 |
| 503 FEDERATION_DISABLED | `ErrFederationDisabled` | 502 | Drift 未启用联邦，请联系 Drift 管理员开启联邦功能 |
| 404 NOT_FOUND | `ErrDatagovNotDeclared` | 400 | Drift 侧未配置该 DataGov，请先在 Drift 调 trusted-datagov 添加本 DataGov |
| 401 | `ErrSecretMismatch` | 401 | 握手密钥不匹配，请确认与 Drift 侧 trusted_datagov 配置的 secret 一致 |
| 403 (含 IP) | `ErrIPNotAllowed` | 403 | 本机出口 IP 不在 Drift 白名单，请在 allowed_cidrs 加入本 DataGov 出口 IP |
| 403 (含 revoked) | `ErrInstanceRevoked` | 403 | 该 DataGov 实例已被 Drift 吊销，请联系 Drift 管理员解除吊销 |
| 429 | `ErrHandshakeRateLimited` | 429 | 握手过于频繁，请稍后再试 |
| 落库冲突 | — | 400 | 透传 service 中文消息（endpoint 已占用 / ID 已存在） |
| `DATAGOV_ID` 未配置 | — | 400 | datagov_id 未配置：请管理员设置环境变量 DATAGOV_ID |

### 8.5 前端（`src/pages/system/DriftIntegration.tsx`）

新增/编辑弹窗顶部加「🔗 自动握手（推荐）/ 手动 Token」模式切换（仅 create 显示；edit 只走手动改 token）：
- **自动握手模式**：隐藏 Token 字段，改填**握手密钥**（仅此一项额外输入）；提交调 `provisionDriftInstance`；成功后 toast「token 已自动获取并入库（不展示明文）」，全程不见 token 明文。`datagov_id` 不在表单里（全局配置，后端注入）。
- **手动模式**：保留原有 Token 字段与 create/update 路径（兜底）。

### 8.6 约束

- 复用现有 `CreateDriftInstance`，**不新建表**。
- token 敏感：不打日志、自动模式前端不展示明文。
- 错误必须可操作（告诉用户下一步：加 CIDR / 改 secret / 启用联邦 / 在 Drift 声明 DataGov）。
- 不改 Drift、不改现有手动模式表单。

### 8.7 验证

1. Drift 侧先配：`POST /api/v1/federation/trusted-datagov`（id=datagov-cn1, secret=xxx, allowed_cidrs=[DataGov 出口 IP]）。
2. DataGov UI 填 endpoint + secret + datagov_id → 自动获取 token → 实例探活 UP → 用 token 调 Drift `/system/status` 成功。

---

## 9. 待决议题汇总

| # | 议题 | 状态 | 备注 |
|---|---|---|---|
| 1 | 密码分发模型 | ✅ 已决策：共享中心 mini-vault（§4） | 网络已通，复用 CONTRACT，secret_ref 全局 |
| 2 | Drift 存储选型 | 📌 建议（致 Drift 团队，§1.4） | 建议 SQLite 等嵌入式库降低部署门槛；DataGov 不依赖该选型 |
| 3 | tags schema | ✅ 已决策：单 `tags jsonb` 字段（§2.1） | 后期扩展维度不改 schema |
| 4 | 多绑定语义 | ✅ 已决策：冗余 + 负载均衡（§3.1） | 同 env 等价副本，非跨环境分发 |
| 5 | 实例发现机制 | 📌 近期 DB 表 + 后续 Nacos | NodeDiscoverer 接口已预留 |
| 6 | 负载均衡策略 | ✅ 已决策：round_robin 起步，详见 [plan_drift_load_balancing.md](./plan_drift_load_balancing.md) | 注册表 + 独立状态表 + HA 兜底，health_first 预留可插拔 |
| 7 | 连接名命名空间化 | ✅ 已决策：保留 `datagov_<dsID>`（§5.2） | 实例内唯一即可 |
| 8 | 支持类型跨实例合并 | ✅ 已实现：fan-out 合并 + 30s 缓存，详见 [plan_drift_supported_types_merge.md](./plan_drift_supported_types_merge.md) | 合集语义：按 Type 去重，Registrable = any true = true |

> 核心决策（议题 1/3/4/6/7/8）已定，本文可据此实施。议题 2/5 为实施期细化项。

---

## 10. 相关文档索引

| 文档 | 维护方 | 与本文关系 |
|---|---|---|
| [CONTRACT.md](./CONTRACT.md) | 三方共识 | §4 共享中心 vault 与之一致；需在 §0/§4 显式说明联邦共用 vault |
| [plan_datagov_vault_integration.md](./plan_datagov_vault_integration.md) | DataGov | 单实例 vault 集成基础，本文是其联邦化扩展 |
| [e2e_vault_test_spec.md](./e2e_vault_test_spec.md) | 三方联调 | 联邦落地后需补充多实例 + 负载均衡 E2E |
| 本文档 | DataGov | 联邦架构设计（本稿，含四项反馈修订） |
