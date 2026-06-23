# Implementation Plan: 跨 Drift 实例支持类型合并（Fan-out + 缓存）

> 联邦架构设计见 [plan_drift_federation.md](./plan_drift_federation.md)。
> 负载均衡策略见 [plan_drift_load_balancing.md](./plan_drift_load_balancing.md)。
> 本文档是 **议题 8** 的落地形态。
>
> 最后核验日期：2026-06-23。

---

## 0. 背景与目标

### 0.1 现状

`ListSupportedDbTypes`（[datasource.go:497-540](./../../backend/internal/modules/metadata/datasource.go)）当前实现：

```go
SELECT id, endpoint, token, COALESCE(tags, '{}'::jsonb)
FROM drift_instances WHERE deleted_at IS NULL ORDER BY created_at LIMIT 1
```

**只查第一个实例**。在联邦多实例部署下（dev + prd + 国内云 + 国外云各有一个 Drift），不同实例可能支持不同的连接器类型（如国内云支持 `Oracle` / `达梦`，国外云不支持）。LIMIT 1 会导致**类型列表不全**，某些数据源类型在前端不可选。

### 0.2 目标

把 `ListSupportedDbTypes` 改为**跨所有 active 实例 fan-out merge**，前端显示合集：

- 所有实例都支持的类型 → 正常显示
- 仅部分实例支持的类型 → 显示 + 标记 `sources` 字段
- 增加进程内缓存（30s）减少重复 fan-out

---

## 1. 设计

### 1.1 Fan-out + 合并

```
ListSupportedDbTypes(ctx):
  1. 查 drift_instances 得 [inst_A, inst_B, ...]
  2. 仅 1 实例 → 直接调该实例的 ListSupportedDbTypes（跳过 fan-out，行为不变）
  3. N ≥ 2 实例 →
     并发调所有实例的 ListSupportedDbTypes（sync.WaitGroup）
     每个实例 5s context timeout
  4. 合并结果：
     按 Type 去重（保留第一个出现的顺序）
     Registrable = 任一实例为 true → true（合集语义）
     Sources = [该类型出现过的实例 ID 列表]
  5. 全部失败 → fallbackSupportedTypes() 兜底
  6. 部分失败 → 合并成功实例的结果（失败实例的 Sources 不贡献）
```

### 1.2 缓存

```go
type supportedTypesCache struct {
    mu       sync.Mutex
    items    []SupportedDbTypeInfo
    expireAt time.Time
    cacheKey string    // "drift_types|v1|{sortedInstanceIDs}"
}

// 惰性淘汰：调用时检查 time.Now().After(expireAt)
// 缓存 key 含实例 ID 列表 hash —— 实例增删后自然失效
// TTL：30 秒
```

不引入外部缓存（redis / DB），纯进程内 `sync.Map` + 懒淘汰。

### 1.3 并发控制

复用 `client.go:286-298` 的 `sync.WaitGroup` 模式（已用于 `HealthAll`）：

```go
type result struct {
    items []drift.SupportedDbTypeInfo
    err   error
}

results := make([]result, len(instances))
var wg sync.WaitGroup
for i, inst := range instances {
    wg.Add(1)
    go func(idx int, in drift.Instance) {
        defer wg.Done()
        ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
        defer cancel()
        items, err := service.driftClient.ListSupportedDbTypes(ctx, in)
        results[idx] = result{items: items, err: err}
    }(i, inst)
}
wg.Wait()
```

### 1.4 合并函数

```go
func mergeSupportedTypes(results []result) []SupportedDbTypeInfo {
    seen := map[string]bool{}
    out := []SupportedDbTypeInfo{}
    for _, r := range results {
        if r.err != nil || r.items == nil {
            continue
        }
        for _, item := range r.items {
            if existing, ok := seen[item.Type]; ok && existing {
                continue // 已处理过该 type
            }
            seen[item.Type] = item.Registrable
            out = append(out, item)
            out[len(out)-1].Sources = []string{/* ... */} // 待第二遍合并
        }
    }
    // 第二遍：补 Sources 字段（标记每个 type 被哪些实例提到）
    for i := range out {
        for _, r := range results {
            if r.err != nil { continue }
            for _, item := range r.items {
                if item.Type == out[i].Type {
                    out[i].Registrable = out[i].Registrable || item.Registrable
                    out[i].Sources = append(out[i].Sources, ...) // 按实例 ID 去重
                }
            }
        }
    }
    if len(out) == 0 {
        return fallbackSupportedTypes()
    }
    return out
}
```

> 实际实现会合并到一遍遍历（用 `map[string]*SupportedDbTypeInfo` 累加）。

### 1.5 单实例特例

```go
if len(instances) == 1 {
    // 直接调（不走 fan-out），保持与现有行为一致
    items, err := service.driftClient.ListSupportedDbTypes(ctx, instances[0])
    if err != nil {
        return service.fallbackSupportedTypes(), nil
    }
    result := service.toSupportedDbTypeInfo(items)
    // 填 Sources
    for i := range result {
        result[i].Sources = []string{instances[0].ID}
    }
    return result, nil
}
```

---

## 2. 接口与数据契约

### 2.1 后端 `SupportedDbTypeInfo` 增字段

```go
// backend/internal/modules/metadata/datasource.go
type SupportedDbTypeInfo struct {
    Type        string   `json:"type"`
    DbType      string   `json:"dbType"`
    DisplayName string   `json:"displayName"`
    Category    string   `json:"category"`
    DefaultPort int      `json:"defaultPort"`
    Registrable bool     `json:"registrable"`
    Sources     []string `json:"sources,omitempty"` // 新增
}
```

### 2.2 前端 `SupportedDbTypeInfo` 同步

```ts
// src/types/api.ts:144-151
export interface SupportedDbTypeInfo {
  type: string;
  dbType: string;
  displayName: string;
  category: string;
  defaultPort: number;
  registrable?: boolean;
  sources?: string[];  // 新增，可选
}
```

### 2.3 响应头

```text
X-Drift-Sources-Count: 3    # 贡献了类型列表的实例数
X-Drift-Cache-Hit: true     # 是否命中缓存
```

---

## 3. 文件改动清单

| 序 | 操作 | 路径 | 估行 |
|---|---|---|---|
| 1 | 新建 | `docs/data_proxy/plan_drift_supported_types_merge.md` | ~180（本文档） |
| 2 | 修改 | `backend/internal/modules/metadata/datasource.go:497-556` | +60 / -40 |
| 3 | 新建 | `backend/internal/modules/metadata/supported_types_test.go` | ~80 |
| 4 | 修改 | `src/types/api.ts` `SupportedDbTypeInfo` 增 `sources?: string[]` | +1 |
| 5 | 修改 | `docs/data_proxy/plan_drift_federation.md` §9 议题 8 状态 📌 → ✅ | +1 |

---

## 4. Go 单测

`backend/internal/modules/metadata/supported_types_test.go`：

```go
package metadata

import (
    "sort"
    "testing"
)

// mockDriftItems 构造测试用 drift.SupportedDbTypeInfo
func TestMergeSupportedTypes_Basic(t *testing.T) {
    results := []result{
        {items: []drift.SupportedDbTypeInfo{
            {Type: "MySQL", Registrable: true},
            {Type: "PostgreSQL", Registrable: true},
        }},
        {items: []drift.SupportedDbTypeInfo{
            {Type: "PostgreSQL", Registrable: true},
            {Type: "Oracle", Registrable: false},
        }},
    }
    merged := mergeSupportedTypes(results)
    // 期望: MySQL(reg=true), PG(reg=true), Oracle(reg=false)
    if len(merged) != 3 { t.Fatalf("len=%d want 3", len(merged)) }
    // MySQL.Sources = [实例ID0, 实例ID1]? 实际 Sources 看具体实现
}

func TestMergeSupportedTypes_AllFail(t *testing.T) {
    results := []result{
        {err: errors.New("timeout")},
        {err: errors.New("unreachable")},
    }
    merged := mergeSupportedTypes(results)
    // 空 → 退 fallback
    if len(merged) == 0 || merged[0].Type != "MySQL" {
        t.Errorf("expected fallback, got %v", merged[:min(1, len(merged))])
    }
}

func TestMergeSupportedTypes_PartialFail(t *testing.T) {
    // 1 成功 1 失败 → 用成功实例的结果
}

func TestMergeSupportedTypes_RegistrableUnion(t *testing.T) {
    // A 实例 MySQL.registrable=true, B 实例 MySQL.registrable=false
    // 合并后 registrable=true
}
```

---

## 5. 验证

### 5.1 单元测试

```bash
cd backend
go test ./internal/modules/metadata/ -run TestMergeSupportedTypes -v
```

期望 4+ 用例全过。

### 5.2 集成验证

```bash
curl -s http://127.0.0.1:8091/api/v1/metadata/supported-db-types | jq '[.[].type]'
```

返回非重复类型列表（如 `["MySQL","PostgreSQL","Oracle"]`），不含重复的 MySQL。

响应头检查：

```bash
curl -sI http://127.0.0.1:8091/api/v1/metadata/supported-db-types | grep -i x-drift-
```

期望 `X-Drift-Sources-Count: N`。

### 5.3 缓存验证

30s 内重复调两次，观察后端日志：第一次打印 "drift supported types fan-out: 3 instances"，第二次不打印（cache hit）。

---

## 6. 实施顺序

```
1. 修改 datasource.go（fan-out + 合并 + 缓存 + 单实例特例）
2. 新建 supported_types_test.go
3. 修改 types/api.ts（sources 字段）
4. 同步 plan_drift_federation.md 议题 8 状态
5. 手动集成验证（curl 两次，检查响应头）
```

---

## 7. 风险与缓解

| 风险 | 缓解 |
|---|---|
| 多个实例返回类型冲突（如不同 DbType 但同 DisplayName） | 按 Type 去重是显式设计；若出现冲突实例优先（第一个响应的为准） |
| 缓存导致新增实例不立即出现 | TTL 仅 30s；最多滞后半分钟 |
| 全部实例超时时前端类型列表变窄 | 降级到 `fallbackSupportedTypes()` 返回 10 个内置类型，不会变窄 |

---

## 8. 同步动作

- `plan_drift_federation.md` §9 议题 8：从 📌 改为 ✅ 已实现：fan-out 合并 + 30s 缓存，详见此文档

---

## 9. 相关文档索引

| 文档 | 关系 |
|---|---|
| [plan_drift_federation.md](./plan_drift_federation.md) | 联邦架构设计；议题 8 是本计划的登记位 |
| [plan_drift_load_balancing.md](./plan_drift_load_balancing.md) | 负载均衡（P1），与本计划并行 |
| [plan_e2e_drift_federation.md](./plan_e2e_drift_federation.md) | E2E 计划（P0），多实例基础验证 |
| 本文档 | P1 跨实例支持类型合并 |

---

## 10. 变更记录

| 日期 | 版本 | 变更 |
|---|---|---|
| 2026-06-23 | v1 | 初稿 |
