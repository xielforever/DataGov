# Implementation Plan: `envFilter` 参数清理

> 联邦架构设计见 [plan_drift_federation.md](./plan_drift_federation.md)。
> 本文是 **清理收尾**（P2），删掉已实无需的 `envFilter` 参数。
>
> 最后核验日期：2026-06-23。

---

## 0. 背景

`ListDriftInstances`（[datasource.go:471-500](./../../backend/internal/modules/metadata/datasource.go)）当前签名：

```go
func (service *Service) ListDriftInstances(ctx context.Context, envFilter string) ([]DriftInstanceInfo, error)
```

但函数体内显式忽略：

```go
_ = envFilter // 标签仅作展示，不参与过滤——实例选择是纯用户行为，与 env 无关
```

Server 层（[metadata.go:197-210](./../../backend/internal/platform/server/metadata.go)）仍解析 `r.URL.Query().Get("env")` 传给这个被忽略的参数。

前端 `fetchDriftInstances(env?)`（[api.ts:757-758](./../../src/services/api.ts)）可选地添 `?env=`，**但所有 3 个调用方都不传 env**。

这是此前（plan_drift_federation.md §2.2 / §5.1）显式设计决策"实例选择与 env 无关"的残留：参数保留以兼容调用方，但从未使用。清理掉。

---

## 1. 改动

方案：**A — 删参数**（已决策于 Plan 1 规划期问答）。

### 1.1 后端

```go
// datasource.go — 旧：
func (service *Service) ListDriftInstances(ctx context.Context, envFilter string) ([]DriftInstanceInfo, error) {
    _ = envFilter
    // ...

// 新：
func (service *Service) ListDriftInstances(ctx context.Context) ([]DriftInstanceInfo, error) {
    // ...
```

```go
// metadata.go — 旧：
items, err := server.metadata.ListDriftInstances(r.Context(), r.URL.Query().Get("env"))

// 新：
items, err := server.metadata.ListDriftInstances(r.Context())
```

### 1.2 前端

```ts
// api.ts — 旧：
export const fetchDriftInstances = (env?: string): Promise<DriftInstanceInfo[]> =>
  fetchJson(env ? `/metadata/drift-instances?env=${encodeURIComponent(env)}` : '/metadata/drift-instances');

// 新：
export const fetchDriftInstances = (): Promise<DriftInstanceInfo[]> =>
  fetchJson('/metadata/drift-instances');
```

### 1.3 调用方影响

所有 3 个调用方已不传参，改后零额外改动。

---

## 2. 文件改动清单

| 序 | 操作 | 路径 | 估行 |
|---|---|---|---|
| 1 | 新建 | `docs/data_proxy/plan_drift_envfilter_cleanup.md` | ~120（本文档） |
| 2 | 修改 | `backend/internal/modules/metadata/datasource.go:473-475` | -2 |
| 3 | 修改 | `backend/internal/platform/server/metadata.go:203` | -1 |
| 4 | 修改 | `src/services/api.ts:757-758` | -2 |
| 5 | 修改 | `PROJECT_STATUS.md` | +4 |

---

## 3. 验证

- Go 编译通过
- TS 编译通过
- curl `GET /api/v1/metadata/drift-instances` 返回全量实例
- 前端 DriftIntegration / DataSource / CreateDataSourceModal 实例列表正常加载

---

## 4. 变更记录

| 日期 | 版本 | 变更 |
|---|---|---|
| 2026-06-23 | v1 | 初稿，方案 A 删参数 |
