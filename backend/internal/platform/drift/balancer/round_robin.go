package balancer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// round_robin 策略：按 datasource_drift_lb_state.cursor 把 bindings 起点挪到游标位置。
// 游标在调用方"成功 Pick"后由 service.advanceCursor 推进（+1 % len）。
// 失败不动游标（重试仍从同一 binding 起）。
type roundRobin struct {
	db  *pgxpool.Pool
	log *slog.Logger
}

func newRoundRobin(log *slog.Logger, db *pgxpool.Pool) Policy {
	return &roundRobin{db: db, log: log}
}

// Name 实现 Policy 接口。
func (*roundRobin) Name() string { return "round_robin" }

// Pick 读游标 → 归一化 → 旋转 bindings 起点。
// 无 cursor 记录视为 cursor=0。
// DB 查询失败时返回 error（不静默 fallback），由调用方降级到 sequential。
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
	normalized := normalizeOffset(cursor, len(bindings))
	return rotate(bindings, normalized), nil
}

// normalizeOffset 把任意整数 offset 归一化到 [0, n) 范围。
// 处理负数（DB 被人手改）与超大值（cursor % n 后归零）。
func normalizeOffset(offset, n int) int {
	if n <= 0 {
		return 0
	}
	m := offset % n
	if m < 0 {
		m += n
	}
	return m
}

// rotate 把 bindings 数组从 offset 位置起旋转到开头。
// 例如 bindings=[A,B,C] offset=1 → [B,C,A]。
// offset 会被归一化到 [0, n) 后再使用，防御负数/超界入参。
func rotate(b []Binding, offset int) []Binding {
	if len(b) == 0 {
		return b
	}
	offset = normalizeOffset(offset, len(b))
	out := make([]Binding, len(b))
	for i := range b {
		out[i] = b[(i+offset)%len(b)]
	}
	return out
}
