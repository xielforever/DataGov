# Implementation Plan: Drift 联邦负载均衡（注册表 + 状态表 + RR + HA 兑底）

> 联邦架构设计见 [plan_drift_federation.md](./plan_drift_federation.md)。本计划是议题 6（"📌 待定"）的落地形态。
> 跨项目契约以 [CONTRACT.md](./CONTRACT.md) 为单一事实源。
>
> **本文档为设计稿，尚未实施。代码改动需在本文评审通过后另开一轮进行。**
>
> 最后核验日期：2026-06-23。文中 `仓库:文件:行号` 均经源码核验。

---

## 0. 为什么有这份文档

[plan_drift_federation.md §9 议题 6](./plan_drift_federation.md) 标 "📌 待定（轮询/健康优先/最少连接），实施时定，可从轮询起步"。

当前代码 [datasource.go:965-1005](./../../backend/internal/modules/metadata/datasource.go) `testViaDrift` 是**顺序重试**（注释"轮询...失败则切换下一个"，实际每次从 bindings[0] 起步、无游标）：

- 看似有均衡语义，实际所有健康请求都命中最先注册的那个实例
- 故障切换是 HA 兑底但**不是**负载均衡
- 没有持久化游标，重启行为不稳定
- 没有策略可插拔点，新增策略要改核心代码

本文给出"**注册表 + 独立状态表 + 起步 round_robin + 调用方负责 HA**"的设计，把议题 6 落实为可实施的代码。

---

## 1. 设计目标

### 1.1 必须满足

- **G1 真正的轮询**：N 个健康 binding 在 N 次连续 Pick 中**每个实例至少被命中一次**，分布偏差 ≤ 1
- **G2 重启一致性**：游标持久化到 DB，重启后从上次游标继续；不会重置到 0
- **G3 HA 兑底保留**：失败切换到下一个 binding；成功才推进游标；失败不动游标
- **G4 策略可插拔**：新增策略只注册到注册表，**不需改调用方**
- **G5 nil-safe**：`balancer == nil` 时退化到现有顺序重试，bootstrap 路径不变
- **G6 单一调用点改造**：`testViaDrift` + `ResolveDriftConnection` 都走 policy

### 1.2 不做（明确排除）

- ❌ **最少连接数**：需 Drift 端暴露 in-flight job 数；当前不可得
- ❌ **加权（CPU/内存）**：当前实例无 metric 采集
- ❌ **跨进程/跨节点 RR 协调**：单机 atomic 即可；分布式一致性是另一议题
- ❌ **替换 NodeDiscoverer**：DRift 实例发现是另一抽象（[discovery.go:33](./../../backend/internal/platform/drift/discovery.go)），本计划不动

---

## 2. 核心抽象

### 2.1 `Binding` 类型

放在 `drift/balancer` 包；与 `metadata.bindingRow` 字段一致但**不依赖 metadata**（保持单向依赖：metadata → drift/balancer）。

```go
// backend/internal/platform/drift/balancer/policy.go
package balancer

// Binding 描述一次"按策略选中的实例绑定"，
// 供 service 层继续完成"在该实例上找连接/测连接"。
type Binding struct {
    InstanceID string  // drift_instances.id
    ConnName   string  // 该实例内的连接名（datagov_<dsID>）
    // 健康信息（health_first 用；其他策略忽略）
    Status     string  // drift_instances.status（up/down/unknown）
}
```

**与 `metadata.bindingRow` 的关系**：`registeredBindings` 查询后做一次轻量转换 `row → balancer.Binding`，mapper 在 `metadata` 包内（保持依赖方向正确）。

### 2.2 `Policy` 接口

```go
// backend/internal/platform/drift/balancer/policy.go

// Policy 把"按绑定集合返回一个执行顺序"这件事抽象成策略。
// 返回的 bindings 已按策略排序；调用方按顺序逐个尝试，失败前进下一个。
// Pick 本身不负责 HA 兑底——HA 兑底在调用方（testViaDrift / ResolveDriftConnection）。
type Policy interface {
    // Name 返回策略名（与 DriftConfig.LoadBalancingPolicy 对应）。
    Name() string

    // Pick 返回按策略排序后的 binding 列表。
    // dsID: 数据源 ID；bindings: 候选 binding（已按 register_status='registered' 过滤）。
    // 错误：状态存储读取失败时返回 error（不返 fallback，避免静默偏分布）。
    Pick(ctx context.Context, dsID string, bindings []Binding) ([]Binding, error)
}
```

### 2.3 `Registry`

```go
// backend/internal/platform/drift/balancer/registry.go
package balancer

// ctor 工厂：每个策略自包含自己的依赖（DB pool / logger）。
type ctor func(logger *slog.Logger, db *pgxpool.Pool) Policy

type Registry struct {
    mu   sync.RWMutex
    impl map[string]ctor
    log  *slog.Logger
}

// NewRegistry 返回带默认策略安装的注册表。
func NewRegistry(logger *slog.Logger, db *pgxpool.Pool) *Registry {
    r := &Registry{impl: make(map[string]ctor), log: logger}
    r.Register("round_robin", newRoundRobin)
    r.Register("health_first", newHealthFirst)
    return r
}

func (r *Registry) Register(name string, c ctor) { ... }
func (r *Registry) Lookup(name string) (Policy, bool) { ... }

// Default 按策略名取 Policy；未注册时回退到 stateless sequential（保现有行为）。
func (r *Registry) Default(name string) Policy {
    if p, ok := r.Lookup(name); ok {
        return p
    }
    r.log.Warn("unknown lb policy, fallback to sequential", "name", name)
    return NewSequential()
}
```

**Stateless `sequential`**：与现有 `testViaDrift` 行为完全一致；fallback 安全网。

```go
// backend/internal/platform/drift/balancer/sequential.go
type sequential struct{}
func NewSequential() Policy { return &sequential{} }
func (sequential) Name() string { return "sequential" }
func (sequential) Pick(_ context.Context, _ string, b []Binding) ([]Binding, error) {
    out := make([]Binding, len(b))
    copy(out, b)
    return out, nil
}
```

---

## 3. 状态存储：独立表

### 3.1 表设计

```sql
-- backend/migrations/000013_drift_load_balancing.sql

-- LB 状态与 binding 独立存储：游标按 (datasource_id) 持久化。
-- 与 datasource_drift_bindings 解耦的好处：
--   1. binding 表频繁 CUD（注册/解绑/重注册）时不会触碰游标
--   2. 策略可独立变更（policy 字段记录当前用的策略名）
--   3. 单行单列的 UPDATE 不会与 binding 的写竞争
CREATE TABLE IF NOT EXISTS datasource_drift_lb_state (
  datasource_id text PRIMARY KEY
                 REFERENCES data_sources(id) ON DELETE CASCADE,
  policy        text NOT NULL DEFAULT 'round_robin',  -- 实际生效的策略名（与 DriftConfig 一致时可不同，记录最后一次 Pick 用的）
  cursor        int  NOT NULL DEFAULT 0,              -- 下次 Pick 的起始索引（在 0..len(bindings)-1 之间）
  updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS datasource_drift_lb_state_updated_at_idx
  ON datasource_drift_lb_state (updated_at);

COMMENT ON TABLE datasource_drift_lb_state IS
  'Drift 联邦负载均衡游标状态：每个数据源一游标，跨进程重启可恢复';
COMMENT ON COLUMN datasource_drift_lb_state.cursor IS
  '下次 Pick 的起始索引（在 0..len(bindings)-1 范围）；成功 Pick 后 UPDATE 为 (prev + 1) % count';
```

### 3.2 游标推进语义

```
Pick(ctx, dsID, bindings):
  1. SELECT cursor FROM datasource_drift_lb_state WHERE datasource_id = dsID
     （无记录 → cursor = 0）
  2. reorder bindings：起点 = cursor
  3. 返回 reorder 后的列表

调用方：
  for i, b := range ordered:
      ok = try(b)
      if ok:
          new_cursor = (cursor + i + 1) % len(bindings)
          UPDATE datasource_drift_lb_state
            SET cursor = new_cursor, policy = policyName, updated_at = now()
            WHERE datasource_id = dsID
          return success
      // 失败不更新游标（i 没递增到底，下次还是从这个 cursor 起）
```

**关键性质**：
- 失败不动游标 → 重试仍从同一 binding 起，符合"fault-free 起点"原则
- 成功才推进 → 真正被命中的实例下次会被跳过（直到绕回）
- 游标独立于 binding 集合大小变更：若 `len(bindings)` 改变，`cursor % len(bindings)` 隐式取模

### 3.3 边界条件

- **bindings 为空**：Pick 直接返 `[]Binding{}, nil`；调用方走"无可用绑定"分支（直连兑底）
- **cursor 越界**（DB 被人手改 / 旧值）：Pick 内 `cursor % len(bindings)` 归一化
- **DB 写失败**：UPDATE 失败时仅记 warn log；下次 Pick 仍能正确工作（游标偏 1 而已）
- **并发 Pick**：同一 dsID 并发场景下，两个 Pick 拿到同一游标都成功 → 两次都 UPDATE 游标 → 游标推进 2 次；最坏情况连续两次命中同一实例（不是 bug，是"无锁 RR"的代价；分布式锁不在本期范围）

---

## 4. 出厂策略实现

### 4.1 `round_robin`

```go
// backend/internal/platform/drift/balancer/round_robin.go
package balancer

type roundRobin struct {
    db   *pgxpool.Pool
    log  *slog.Logger
}

func newRoundRobin(log *slog.Logger, db *pgxpool.Pool) Policy {
    return &roundRobin{db: db, log: log}
}

func (*roundRobin) Name() string { return "round_robin" }

func (p *roundRobin) Pick(ctx context.Context, dsID string, bindings []Binding) ([]Binding, error) {
    if len(bindings) == 0 {
        return bindings, nil
    }
    var cursor int
    err := p.db.QueryRow(ctx, `
        SELECT cursor FROM datasource_drift_lb_state
        WHERE datasource_id = $1
    `, dsID).Scan(&cursor)
    if err != nil && !errors.Is(err, pgx.ErrNoRows) {
        return nil, fmt.Errorf("read lb cursor: %w", err)
    }
    cursor = ((cursor % len(bindings)) + len(bindings)) % len(bindings)  // 归一化
    return rotate(bindings, cursor), nil
}

func rotate(b []Binding, offset int) []Binding {
    out := make([]Binding, len(b))
    for i := range b {
        out[i] = b[(i+offset)%len(b)]
    }
    return out
}
```

### 4.2 `health_first`

```go
// backend/internal/platform/drift/balancer/health_first.go
package balancer

type healthFirst struct {
    db  *pgxpool.Pool
    log *slog.Logger
}

func newHealthFirst(log *slog.Logger, db *pgxpool.Pool) Policy {
    return &healthFirst{db: db, log: log}
}

func (*healthFirst) Name() string { return "health_first" }

func (p *healthFirst) Pick(ctx context.Context, dsID string, bindings []Binding) ([]Binding, error) {
    if len(bindings) == 0 {
        return bindings, nil
    }
    // 读所有候选实例的 status（一次 IN 查询）
    ids := make([]string, len(bindings))
    for i, b := range bindings {
        ids[i] = b.InstanceID
    }
    rows, err := p.db.Query(ctx, `
        SELECT id, status FROM drift_instances
        WHERE id = ANY($1) AND deleted_at IS NULL
    `, ids)
    if err != nil {
        return nil, fmt.Errorf("read instance status: %w", err)
    }
    defer rows.Close()
    status := map[string]string{}
    for rows.Next() {
        var id, st string
        if err := rows.Scan(&id, &st); err != nil {
            return nil, err
        }
        status[id] = st
    }
    // 优先 status=up，其余降级
    up, rest := []Binding{}, []Binding{}
    for _, b := range bindings {
        if status[b.InstanceID] == "up" {
            up = append(up, b)
        } else {
            rest = append(rest, b)
        }
    }
    if len(up) == 0 {
        return rest, nil  // 无 up 实例时降级到全集（不阻塞）
    }
    return append(up, rest...), nil
}
```

---

## 5. 注入点与服务层改造

### 5.1 `Service` 增字段

```go
// backend/internal/modules/metadata/datasource.go
import driftbalancer "github.com/.../backend/internal/platform/drift/balancer"

type Service struct {
    db          *pgxpool.Pool
    cfg         config.SampleDataSourceConfig
    logger      *slog.Logger
    vaultClient *vault.Client
    driftClient *drift.Client
    balancer    driftbalancer.Policy  // 新增；可为 nil（fallback to sequential）
}

func NewService(
    db *pgxpool.Pool,
    cfg config.SampleDataSourceConfig,
    logger *slog.Logger,
    vaultClient *vault.Client,
    driftClient *drift.Client,
    balancer driftbalancer.Policy,  // 新增
) *Service {
    if logger == nil {
        logger = slog.Default()
    }
    return &Service{
        db: db, cfg: cfg, logger: logger,
        vaultClient: vaultClient, driftClient: driftClient,
        balancer: balancer,
    }
}
```

### 5.2 `testViaDrift` 改造

```go
// backend/internal/modules/metadata/datasource.go (替换现有 for-range 块)
func (service *Service) testViaDrift(ctx context.Context, item DataSource, startedAt time.Time, checkedAt time.Time) (ConnectionTestResult, bool) {
    if service.driftClient == nil {
        return ConnectionTestResult{}, false
    }
    bindings, err := service.registeredBindings(ctx, item.ID)
    if err != nil || len(bindings) == 0 {
        return ConnectionTestResult{}, false
    }
    policyName := "sequential"
    var ordered []driftbalancer.Binding
    if service.balancer != nil {
        ob, perr := service.balancer.Pick(ctx, item.ID, bindings)
        if perr != nil {
            service.logger.Warn("lb pick failed, fallback to registered order", "dsID", item.ID, "error", perr)
            ordered = bindings
        } else {
            ordered = ob
            policyName = service.balancer.Name()
        }
    } else {
        ordered = bindings
    }

    connName := "datagov_" + item.ID
    var lastErr string
    for i, b := range ordered {
        inst, err := service.instanceByID(ctx, b.InstanceID)
        if err != nil || inst.ID == "" {
            lastErr = "实例 " + b.InstanceID + " 不可解析"
            continue
        }
        conn, err := service.driftClient.FindConnectionByName(ctx, inst, connName)
        if err != nil {
            lastErr = "Drift 实例 " + inst.ID + " 中未找到连接：" + err.Error()
            continue
        }
        if err := service.driftClient.TestConnection(ctx, inst, conn.ID); err != nil {
            lastErr = "Drift 实例 " + inst.ID + " 代理测试失败：" + err.Error()
            continue
        }
        // 成功 → 推进游标
        if service.balancer != nil && service.balancer.Name() == "round_robin" {
            service.advanceCursor(ctx, item.ID, ordered, i)  // best-effort
        }
        return ConnectionTestResult{
            Status: "success", LatencyMs: time.Since(startedAt).Milliseconds(),
            Message:     "Drift 代理连接成功（实例 " + inst.ID + "）",
            CheckedAt:   checkedAt.Format(time.RFC3339),
            Sample: map[string]any{
                "via":               "drift",
                "instanceId":        inst.ID,
                "driftConnectionId": conn.ID,
                "lbPolicy":          policyName,
            },
        }, true
    }
    return ConnectionTestResult{
        Status: "failed", LatencyMs: time.Since(startedAt).Milliseconds(),
        Message: "所有绑定的 Drift 实例测试均失败：" + lastErr,
        CheckedAt: checkedAt.Format(time.RFC3339),
        Sample: map[string]any{"via": "drift", "lbPolicy": policyName},
    }, true
}

// advanceCursor 把游标推到"这次命中位置"之后一位。
func (service *Service) advanceCursor(ctx context.Context, dsID string, ordered []driftbalancer.Binding, hitIdx int) {
    if len(ordered) == 0 {
        return
    }
    newCursor := (hitIdx + 1) % len(ordered)
    _, err := service.db.Exec(ctx, `
        INSERT INTO datasource_drift_lb_state (datasource_id, policy, cursor, updated_at)
        VALUES ($1, $2, $3, now())
        ON CONFLICT (datasource_id) DO UPDATE
          SET cursor = EXCLUDED.cursor,
              policy = EXCLUDED.policy,
              updated_at = now()
    `, dsID, service.balancer.Name(), newCursor)
    if err != nil {
        service.logger.Warn("advance lb cursor failed", "dsID", dsID, "error", err)
    }
}
```

### 5.3 `ResolveDriftConnection` 改造

```go
// backend/internal/modules/metadata/drift_exec.go
func (service *Service) ResolveDriftConnection(ctx context.Context, dataSourceID string) (DriftConnection, error) {
    // ...（保留前置：driftClient 判空、driftSupportedType、GetDataSource）
    bindings, err := service.registeredBindings(ctx, dataSourceID)
    if err != nil {
        return out, err
    }
    if len(bindings) == 0 {
        return out, ErrNoDriftBinding
    }
    ordered := bindings
    if service.balancer != nil {
        if ob, perr := service.balancer.Pick(ctx, dataSourceID, bindings); perr == nil {
            ordered = ob
        } else {
            service.logger.Warn("lb pick failed, fallback to registered order", "dsID", dataSourceID, "error", perr)
        }
    }
    connName := "datagov_" + dataSourceID
    var lastErr error
    for _, binding := range ordered {
        // ...（保留原循环体）
    }
    // ...（保留错误返回）
}
```

### 5.4 `registeredBindings` 加 status 列

```go
// backend/internal/modules/metadata/datasource.go
type bindingRow struct {
    InstanceID string
    ConnName   string
    Status     string  // 新增，供 health_first 直接使用，省一次 IN 查询（可选优化）
}
```

> **优化备注**：本期可暂不加 `Status` 列（保留 `registeredBindings` 不变），等 health_first 实际用上 `status` 时再加；plan 不阻塞。

### 5.5 main.go / server.go 注入

```go
// backend/cmd/datagov-api/main.go
import driftbalancer "github.com/.../backend/internal/platform/drift/balancer"

// ... existing setup ...
driftClient := drift.NewClient(logger)
lbRegistry := driftbalancer.NewRegistry(logger, dbPool)
lbPolicy := lbRegistry.Default(cfg.Drift.LoadBalancingPolicy)
logger.Info("drift lb policy", "policy", lbPolicy.Name(), "configured", cfg.Drift.LoadBalancingPolicy)

metadataService := metadata.NewService(dbPool, cfg.Sample, logger, vaultClient, driftClient, lbPolicy)
// ... rest unchanged ...
```

```go
// backend/internal/platform/server/server.go
type Dependencies struct {
    Config      config.Config
    DB          *pgxpool.Pool
    Redis       *redis.Client
    Logger      *slog.Logger
    VaultClient *vault.Client
    DriftClient *drift.Client
    Balancer    driftbalancer.Policy  // 新增
}

// 在 NewServer 里：
lb := driftbalancer.NewRegistry(deps.Logger, deps.DB).Default(deps.Config.Drift.LoadBalancingPolicy)
server.metadata = metadata.NewService(deps.DB, deps.Config.Sample, deps.Logger, deps.VaultClient, deps.DriftClient, lb)
```

### 5.6 Config

```go
// backend/internal/platform/config/config.go
type DriftConfig struct {
    Address             string
    Addresses           []string
    Token               string
    PublicEndpoint      string
    DatagovID           string
    LoadBalancingPolicy string  // 新增；env DATAGOV_DRIFT_LB_POLICY；默认 round_robin
}

// 在 Loader 里：
Drift: DriftConfig{
    // ... existing ...
    LoadBalancingPolicy: envString("DATAGOV_DRIFT_LB_POLICY", "round_robin"),
},
```

`.env.example` 同步加：

```ini
# Drift 联邦负载均衡策略：round_robin | health_first | sequential（默认 round_robin）
DATAGOV_DRIFT_LB_POLICY=round_robin
```

---

## 6. 前端

### 6.1 类型（无需新增）

`DataSourceConnectionTestResult.sample` 已是 `Record<string, unknown>`（[api.ts:399-405](./../../src/services/api.ts)），新键 `instanceId` / `lbPolicy` 自动透传。

### 6.2 展示

`src/pages/metadata/DataSource.tsx` 在"已绑定 Drift 实例"面板（行 861-933 附近）下方新增"测试结果"展示区：

```tsx
{testResult && (
  <div className="rounded border border-slate-800 bg-slate-900/40 p-3 text-xs">
    <div className="text-slate-400">最近一次测试结果</div>
    <div className="mt-1 flex items-center gap-3">
      <Badge variant={testResult.status === 'success' ? 'success' : 'destructive'}>
        {testResult.status === 'success' ? '成功' : '失败'}
      </Badge>
      {testResult.sample?.instanceId && (
        <span className="text-slate-300">
          命中实例：<code className="text-cyan-300">{String(testResult.sample.instanceId)}</code>
        </span>
      )}
      {testResult.sample?.lbPolicy && (
        <span className="text-slate-300">
          策略：<code className="text-cyan-300">{String(testResult.sample.lbPolicy)}</code>
        </span>
      )}
      <span className="text-slate-500">{testResult.latencyMs} ms</span>
    </div>
    {testResult.message && (
      <div className="mt-1 text-slate-400">{testResult.message}</div>
    )}
  </div>
)}
```

### 6.3 handleTest 缓存结果

```tsx
const [testResult, setTestResult] = useState<DataSourceConnectionTestResult | null>(null);

const handleTest = async (id: string) => {
  setTestingId(id);
  try {
    const result = await testMetadataDataSource(id);
    setTestResult(result);
    // ... existing toast ...
  } catch { /* ... */ }
  finally { setTestingId(null); }
};
```

---

## 7. Go 单测（立先例）

`backend/internal/platform/drift/balancer/policy_test.go`：

```go
package balancer

import (
    "context"
    "errors"
    "log/slog"
    "testing"
)

// 内存 state store，绕开 pgxpool
type memStore struct{ m map[string]int }
func (s *memStore) Get(_ context.Context, ds string) (int, error) {
    if v, ok := s.m[ds]; ok { return v, nil }
    return 0, nil  // 视为游标=0
}
func (s *memStore) Set(_ context.Context, ds string, c int) error {
    s.m[ds] = c
    return nil
}

func TestRoundRobin_Rotation(t *testing.T) {
    bs := []Binding{
        {InstanceID: "A"}, {InstanceID: "B"}, {InstanceID: "C"},
    }
    // 简化：直接调 rotate()，不走 DB
    got := rotate(bs, 0)
    wantIDs := []string{"A", "B", "C"}
    assertSeq(t, got, wantIDs)

    got = rotate(bs, 1)
    wantIDs = []string{"B", "C", "A"}
    assertSeq(t, got, wantIDs)

    got = rotate(bs, 2)
    wantIDs = []string{"C", "A", "B"}
    assertSeq(t, got, wantIDs)
}

func TestSequential_Stable(t *testing.T) {
    p := NewSequential()
    bs := []Binding{{InstanceID: "A"}, {InstanceID: "B"}}
    got, err := p.Pick(context.Background(), "ds-1", bs)
    if err != nil { t.Fatal(err) }
    assertSeq(t, got, []string{"A", "B"})
    if p.Name() != "sequential" { t.Errorf("name=%s", p.Name()) }
}

func TestRegistry_Default_Fallback(t *testing.T) {
    r := NewRegistry(slog.Default(), nil)
    p := r.Default("does-not-exist")
    if p.Name() != "sequential" { t.Errorf("fallback name=%s", p.Name()) }
}

func TestRegistry_Default_RoundRobin(t *testing.T) {
    r := NewRegistry(slog.Default(), nil)
    p := r.Default("round_robin")
    if p.Name() != "round_robin" { t.Errorf("name=%s", p.Name()) }
}

// 边界：空 binding
func TestPick_EmptyBindings(t *testing.T) {
    p := NewSequential()
    got, err := p.Pick(context.Background(), "ds-1", nil)
    if err != nil { t.Fatal(err) }
    if len(got) != 0 { t.Errorf("expected empty, got %d", len(got)) }
}

// 边界：rotate 边界 offset
func TestRotate_OffsetOverLen(t *testing.T) {
    bs := []Binding{{InstanceID: "A"}, {InstanceID: "B"}}
    got := rotate(bs, 5)  // 5 % 2 = 1
    assertSeq(t, got, []string{"B", "A"})
}

// 边界：负 offset
func TestRotate_NegativeOffset(t *testing.T) {
    bs := []Binding{{InstanceID: "A"}, {InstanceID: "B"}}
    got := rotate(bs, -1)  // 归一化后 = 1
    assertSeq(t, got, []string{"B", "A"})
}

func assertSeq(t *testing.T, got []Binding, wantIDs []string) {
    t.Helper()
    if len(got) != len(wantIDs) {
        t.Fatalf("len mismatch: got %d want %d", len(got), len(wantIDs))
    }
    for i := range got {
        if got[i].InstanceID != wantIDs[i] {
            t.Errorf("[%d] got %s want %s", i, got[i].InstanceID, wantIDs[i])
        }
    }
}

// errors sentinel
var errMock = errors.New("mock failure")
```

> **说明**：单测只覆盖**纯逻辑**（rotate、sequential、registry）；涉及 DB 的 `round_robin.Pick` 真实路径由 e2e §9.5 验证（[e2e_vault_test_spec.md](./e2e_vault_test_spec.md)）。

---

## 8. 端点矩阵

新增端点：**无**。LB 状态写入仅在 `testViaDrift` 成功路径发生，对外不暴露。

更新：
- `docs/api-docs/endpoint-status.md`：标注"测试数据源连接响应 `sample` 增 `instanceId` / `lbPolicy` 字段"。

---

## 9. 文件改动清单

| 序 | 操作 | 路径 | 估行 |
|---|---|---|---|
| 1 | 新建 | `docs/data_proxy/plan_drift_load_balancing.md` | ~370（本文档） |
| 2 | 新建 | `backend/migrations/000013_drift_load_balancing.sql` | ~15 |
| 3 | 新建 | `backend/internal/platform/drift/balancer/policy.go` | ~30 |
| 4 | 新建 | `backend/internal/platform/drift/balancer/registry.go` | ~60 |
| 5 | 新建 | `backend/internal/platform/drift/balancer/sequential.go` | ~15 |
| 6 | 新建 | `backend/internal/platform/drift/balancer/round_robin.go` | ~60 |
| 7 | 新建 | `backend/internal/platform/drift/balancer/health_first.go` | ~70 |
| 8 | 新建 | `backend/internal/platform/drift/balancer/policy_test.go` | ~120 |
| 9 | 修改 | `backend/internal/platform/config/config.go` | +2 |
| 10 | 修改 | `.env.example` | +3 |
| 11 | 修改 | `backend/internal/modules/metadata/datasource.go` | +30 / -5 |
| 12 | 修改 | `backend/internal/modules/metadata/drift_exec.go` | +8 / -2 |
| 13 | 修改 | `backend/cmd/datagov-api/main.go` | +5 |
| 14 | 修改 | `backend/internal/platform/server/server.go` + `Dependencies` | +6 |
| 15 | 修改 | `src/pages/metadata/DataSource.tsx` | +30 / -2 |
| 16 | 修改 | `docs/data_proxy/plan_drift_federation.md` §9 议题 6 | +1 |
| 17 | 修改 | `docs/api-docs/endpoint-status.md` | +2 |

---

## 10. 验证

### 10.1 单元测试

```bash
cd backend
go test ./internal/platform/drift/balancer/...
```

期望 7+ 个用例全过；为仓库立首个 `*_test.go` 先例。

### 10.2 集成验证（e2e）

[plan_e2e_drift_federation.md §9.5](./plan_e2e_drift_federation.md) **TC-09-05 严格 RR 分布**：

- precondition: 本计划已落地
- N=20 次连续 `POST /api/v1/metadata/data-sources/{id}/test`
- 统计 `instance_id` 分布，断言偏差 ≤ 1
- 断言命中总数 = 20

### 10.3 HA 兑底回归

[plan_e2e_drift_federation.md §9.4](./plan_e2e_drift_federation.md) **TC-09-04 停 A 后自动切 B**：
- 已有；本计划仅在实现上保证不破坏其语义（Pick 返全列表 → 调用方逐个试）

### 10.4 端点回归

`make e2e-drift-federation`（来自 [plan_e2e_drift_federation.md §9.9](./plan_e2e_drift_federation.md)）整链路跑通，TC-09-05 由 xfail 升级为必过。

---

## 11. 实施顺序

```
1. 本计划落地（含 §10.1 单测）
2. e2e 脚本调整：TC-09-05 从 xfail 升级为阻塞
3. 跑 make e2e-drift-federation 全过
4. 同步 plan_drift_federation.md 议题 6 状态
```

---

## 12. 风险与缓解

| 风险 | 缓解 |
|---|---|
| 并发 Pick 推进游标偏 N | 接受（无锁 RR 的代价）；生产中测试连接非高并发；后续可加 advisory lock |
| 策略名拼错导致 fallback | `Default()` 已 warn log + 返 sequential；不动业务 |
| `bindingRow → balancer.Binding` 转换漏字段 | 测试覆盖；新增字段时类型报错 |
| `datasource_drift_lb_state` 与 binding 的事务边界 | 不需要事务：游标偏 1 是可接受的；状态最终一致 |
| 旧环境无此表 | 启动时按迁移号顺序执行；新部署自动创建；旧部署需手动跑 000013 |
| `instanceByID` 查询开销 | 每 Pick 一次；非热路径；优化留待后续 |
| 多个 service 实例 + 单 DB | 当前为单进程；多实例需 advisory lock，**不在本期范围** |

---

## 13. 同步动作

- [plan_drift_federation.md §9 议题 6](./plan_drift_federation.md)：本计划落地时同步把状态从 "📌 待定" 改为 "✅ round_robin 起步，详见 plan_drift_load_balancing.md"
- `PROJECT_STATUS.md` Drift 议题表：本计划标 to-do（待 4 份 plan 全部 ExitPlanMode 后做最后同步）

---

## 14. 相关文档索引

| 文档 | 关系 |
|---|---|
| [plan_drift_federation.md](./plan_drift_federation.md) | 联邦架构设计；本计划是议题 6 落地 |
| [plan_e2e_drift_federation.md](./plan_e2e_drift_federation.md) | E2E 计划；§9.5 严格 RR 验证是本计划的回归门 |
| [e2e_vault_test_spec.md](./e2e_vault_test_spec.md) | §9 是本计划的集成验证基线 |
| [CONTRACT.md](./CONTRACT.md) | 跨项目契约；本计划不触碰 |
| [plan_drift_supported_types_merge.md](./plan_drift_supported_types_merge.md) | 议题 8（跨实例类型合并），并行 |
| [plan_drift_envfilter_cleanup.md](./plan_drift_envfilter_cleanup.md) | 议题 7（envFilter 清理），收尾 |
| 本文档 | P1 LB 算法 + 注册表 + 状态表 + HA 兑底 |

---

## 15. 变更记录

| 日期 | 版本 | 变更 |
|---|---|---|
| 2026-06-23 | v1 | 初稿，议题 6 落地形态 |
