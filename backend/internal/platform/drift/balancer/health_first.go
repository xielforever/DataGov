package balancer

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
)

// health_first 策略：先按 binding 对应实例的 status='up' 过滤；空集降级到全集。
// 不持久化游标（每次 Pick 实时查 drift_instances.status，与探活周期一致）。
// 适合"实例健康度差异大"的场景（如长期挂掉的实例要被自动跳过）。
type healthFirst struct {
	db  *pgxpool.Pool
	log *slog.Logger
}

func newHealthFirst(log *slog.Logger, db *pgxpool.Pool) Policy {
	return &healthFirst{db: db, log: log}
}

// Name 实现 Policy 接口。
func (*healthFirst) Name() string { return "health_first" }

// Pick 一次 IN 查询拿所有候选实例的 status，按 up / 其他分组。
// up 集非空时返 [up..., rest...]；空时降级到原始顺序。
// DB 失败返 error（由调用方降级到 sequential）。
func (p *healthFirst) Pick(ctx context.Context, _ string, bindings []Binding) ([]Binding, error) {
	if len(bindings) == 0 {
		return bindings, nil
	}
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
	status := make(map[string]string, len(ids))
	for rows.Next() {
		var id, st string
		if err := rows.Scan(&id, &st); err != nil {
			return nil, err
		}
		status[id] = st
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// 优先 status=up；其他降级
	up := make([]Binding, 0, len(bindings))
	rest := make([]Binding, 0, len(bindings))
	for _, b := range bindings {
		if status[b.InstanceID] == "up" {
			up = append(up, b)
		} else {
			rest = append(rest, b)
		}
	}
	if len(up) == 0 {
		// 无 up 实例时降级到全集（不阻塞业务；探活可能滞后）
		return append(rest, rest[:0]...), nil
	}
	return append(up, rest...), nil
}
