// Package balancer 提供 Drift 联邦负载均衡的策略抽象。
//
// 联邦负载均衡（docs/data_proxy/plan_drift_load_balancing.md）：
// 一个数据源可绑定 N 个 Drift 实例，调用前需决定"按什么顺序尝试"——
// 这件事被抽象为 Policy.Pick。Pick 本身不负责 HA 兜底；调用方按 Pick
// 返回的顺序逐个尝试，失败前进下一个。
//
// 设计与项目唯一现有扩展点抽象 drift.NodeDiscoverer（discovery.go）保持一致：
// 单方法接口 + "current impl + future impl" 注释。注册表模式（Registry）
// 是新增的，本包为它立先例。
package balancer

import "context"

// Binding 描述一次"按策略选中的实例绑定"。
// 供 service 层继续完成"在该实例上找连接/测连接"。
// 字段保持精简，与 metadata.bindingRow 解耦（避免 balancer → metadata 反向依赖）。
type Binding struct {
	// InstanceID drift_instances.id（如 drift-A）。
	InstanceID string
	// ConnName 该实例内的连接名（datagov_<dsID>）。
	ConnName string
	// Status drift_instances.status（up/down/unknown）。仅 health_first 使用，其他策略可忽略。
	Status string
}

// Policy 把"按绑定集合返回一个执行顺序"这件事抽象成策略。
// 返回的 bindings 已按策略排序；调用方按顺序逐个尝试，失败前进下一个。
// Pick 本身不负责 HA 兜底——HA 兜底在调用方（testViaDrift / ResolveDriftConnection）。
type Policy interface {
	// Name 返回策略名（与 DriftConfig.LoadBalancingPolicy 对应）。
	Name() string

	// Pick 返回按策略排序后的 binding 列表。
	// dsID: 数据源 ID；bindings: 候选 binding（已按 register_status='registered' 过滤）。
	// 错误：状态存储读取失败时返回 error（不返 fallback，避免静默偏分布）。
	Pick(ctx context.Context, dsID string, bindings []Binding) ([]Binding, error)
}
