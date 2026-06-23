// Package drift 的实例发现与身份模型。
//
// 联邦拓扑（docs/data_proxy/plan_drift_federation.md）：Drift 按环境/地域独立部署，
// 每实例独立存储，管其本地可达数据库。DataGov 作为控制面，按实例身份（tags）路由。
//
// Instance 是联邦中一个 Drift 实例的完整身份：endpoint + token + tags。
// client（纯 HTTP 层）的方法接收 Instance 值，由服务层（持有 DB）从 drift_instances
// 表解析出 Instance 传入。节点发现的抽象（NodeDiscoverer）保留为 Nacos 等注册中心的扩展点。
package drift

import "context"

// Instance 表示联邦中的一个 Drift 数据面实例。
// 包含完整调用所需信息：endpoint（去哪调）+ token（鉴权）+ tags（身份/路由）。
type Instance struct {
	ID       string            `json:"id"`       // 实例标识，如 drift-dev-cn1
	Endpoint string            `json:"endpoint"` // API 地址，如 http://10.40.64.10:8090
	Token    string            `json:"-"`        // Bearer token（不序列化到前端）
	Tags     map[string]string `json:"tags"`     // 身份标签：env/region/cloud...
}

// Tag 取某个标签值，缺失返回空串。
func (i Instance) Tag(key string) string {
	if i.Tags == nil {
		return ""
	}
	return i.Tags[key]
}

// NodeDiscoverer 返回当前已知的 Drift 实例列表（联邦实例发现抽象）。
// 当前由服务层从 drift_instances 表提供；后续 Nacos 等注册中心可实现此接口。
// 保留为扩展点（plan §2.2 / §8 议题5）。
type NodeDiscoverer interface {
	Nodes(ctx context.Context) ([]Instance, error)
}
