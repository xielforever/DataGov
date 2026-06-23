package balancer

import "context"

// sequential 是 stateless fallback：完全按输入顺序返回。
// 等价于 LB 落地前的 testViaDrift 行为（顺序重试，第一个成功就返回）。
// Registry.Default 在配置拼错时返回它，保证业务不停摆。
type sequential struct{}

// NewSequential 构造无状态 sequential 策略。
func NewSequential() Policy { return &sequential{} }

// Name 实现 Policy 接口。
func (sequential) Name() string { return "sequential" }

// Pick 返回 bindings 的拷贝（避免外部修改共享 slice）。
// 空 bindings 直接返回（与 round_robin 语义一致）。
func (sequential) Pick(_ context.Context, _ string, b []Binding) ([]Binding, error) {
	if len(b) == 0 {
		return b, nil
	}
	out := make([]Binding, len(b))
	copy(out, b)
	return out, nil
}
