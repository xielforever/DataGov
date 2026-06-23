package balancer

import (
	"log/slog"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ctor 工厂：每个策略自包含自己的依赖（DB pool / logger）。
type ctor func(logger *slog.Logger, db *pgxpool.Pool) Policy

// Registry 是 Policy 的注册表（按 name 索引）。
// 起步内置 round_robin / health_first / sequential；后续新增策略只改 NewRegistry 一处。
type Registry struct {
	mu   sync.RWMutex
	impl map[string]ctor
	log  *slog.Logger
	db   *pgxpool.Pool
}

// NewRegistry 返回带默认策略安装的注册表。
// 默认安装：round_robin / health_first / sequential（无 DB 依赖）。
func NewRegistry(logger *slog.Logger, db *pgxpool.Pool) *Registry {
	if logger == nil {
		logger = slog.Default()
	}
	r := &Registry{
		impl: make(map[string]ctor),
		log:  logger,
		db:   db,
	}
	r.Register("round_robin", newRoundRobin)
	r.Register("health_first", newHealthFirst)
	return r
}

// Register 注册一个策略构造器。已存在的 name 会被覆盖。
func (r *Registry) Register(name string, c ctor) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.impl[name] = c
}

// Lookup 按 name 查策略构造器。返回的 Policy 是新构造的实例（每次调用都 new）。
func (r *Registry) Lookup(name string) (Policy, bool) {
	r.mu.RLock()
	c, ok := r.impl[name]
	r.mu.RUnlock()
	if !ok {
		return nil, false
	}
	return c(r.log, r.db), true
}

// Default 按策略名取 Policy；未注册时回退到 stateless sequential（保现有行为）。
// fallback 时打 warn 日志，便于运维发现配置拼错。
func (r *Registry) Default(name string) Policy {
	if name == "" {
		r.log.Warn("lb policy name empty, fallback to sequential")
		return NewSequential()
	}
	if p, ok := r.Lookup(name); ok {
		return p
	}
	r.log.Warn("unknown lb policy, fallback to sequential", "name", name)
	return NewSequential()
}

// Names 返回所有已注册策略名（用于健康检查/管理端点）。
func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.impl))
	for k := range r.impl {
		out = append(out, k)
	}
	return out
}
