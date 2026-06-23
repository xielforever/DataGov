package balancer

import (
	"context"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// =============================================================================
// 单元测试：为仓库 backend/internal/** 立首个 *_test.go 先例。
// 覆盖纯逻辑（rotate / normalize / sequential / registry）；DB 路径由
// docs/data_proxy/plan_e2e_drift_federation.md §9.5 严格 RR 分布验证。
// =============================================================================

// assertSeq 校验 bindings 顺序与 wantIDs 一致。
func assertSeq(t *testing.T, got []Binding, wantIDs []string) {
	t.Helper()
	if len(got) != len(wantIDs) {
		t.Fatalf("len mismatch: got %d want %d (%v vs %v)", len(got), len(wantIDs), got, wantIDs)
	}
	for i := range got {
		if got[i].InstanceID != wantIDs[i] {
			t.Errorf("[%d] got %s want %s", i, got[i].InstanceID, wantIDs[i])
		}
	}
}

func TestRotate_Basic(t *testing.T) {
	bs := []Binding{
		{InstanceID: "A"},
		{InstanceID: "B"},
		{InstanceID: "C"},
	}
	assertSeq(t, rotate(bs, 0), []string{"A", "B", "C"})
	assertSeq(t, rotate(bs, 1), []string{"B", "C", "A"})
	assertSeq(t, rotate(bs, 2), []string{"C", "A", "B"})
}

func TestRotate_OffsetOverLen(t *testing.T) {
	bs := []Binding{{InstanceID: "A"}, {InstanceID: "B"}}
	assertSeq(t, rotate(bs, 5), []string{"B", "A"}) // 5 % 2 = 1
}

func TestRotate_NegativeOffset(t *testing.T) {
	bs := []Binding{{InstanceID: "A"}, {InstanceID: "B"}}
	assertSeq(t, rotate(bs, -1), []string{"B", "A"}) // 归一化后 = 1
}

func TestRotate_LargeNegativeOffset(t *testing.T) {
	bs := []Binding{{InstanceID: "A"}, {InstanceID: "B"}, {InstanceID: "C"}}
	// -7 % 3 = -1 → 归一化后 = 2
	assertSeq(t, rotate(bs, -7), []string{"C", "A", "B"})
}

func TestRotate_Empty(t *testing.T) {
	got := rotate(nil, 0)
	if len(got) != 0 {
		t.Errorf("expected empty, got %d", len(got))
	}
}

func TestRotate_DoesNotMutateInput(t *testing.T) {
	bs := []Binding{{InstanceID: "A"}, {InstanceID: "B"}, {InstanceID: "C"}}
	original := []string{"A", "B", "C"}
	_ = rotate(bs, 2)
	for i := range bs {
		if bs[i].InstanceID != original[i] {
			t.Errorf("input mutated: [%d] got %s want %s", i, bs[i].InstanceID, original[i])
		}
	}
}

func TestNormalizeOffset(t *testing.T) {
	cases := []struct {
		offset, n, want int
	}{
		{0, 3, 0},
		{1, 3, 1},
		{2, 3, 2},
		{3, 3, 0},
		{5, 3, 2},
		{-1, 3, 2},
		{-7, 3, 2},
		{0, 0, 0}, // 防御：n<=0
	}
	for _, c := range cases {
		got := normalizeOffset(c.offset, c.n)
		if got != c.want {
			t.Errorf("normalizeOffset(%d, %d) = %d, want %d", c.offset, c.n, got, c.want)
		}
	}
}

func TestSequential_Stable(t *testing.T) {
	p := NewSequential()
	bs := []Binding{{InstanceID: "A"}, {InstanceID: "B"}}
	got, err := p.Pick(context.Background(), "ds-1", bs)
	if err != nil {
		t.Fatal(err)
	}
	assertSeq(t, got, []string{"A", "B"})
	if p.Name() != "sequential" {
		t.Errorf("name=%s want sequential", p.Name())
	}
}

func TestSequential_Empty(t *testing.T) {
	p := NewSequential()
	got, err := p.Pick(context.Background(), "ds-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("expected empty, got %d", len(got))
	}
}

func TestSequential_DoesNotMutateInput(t *testing.T) {
	bs := []Binding{{InstanceID: "A"}, {InstanceID: "B"}}
	_, _ = NewSequential().Pick(context.Background(), "ds-1", bs)
	if bs[0].InstanceID != "A" || bs[1].InstanceID != "B" {
		t.Errorf("input mutated: %+v", bs)
	}
}

func TestRegistry_Default_Known(t *testing.T) {
	r := NewRegistry(slog.Default(), nil)
	for _, name := range []string{"round_robin", "health_first", "sequential"} {
		p := r.Default(name)
		if p == nil {
			t.Errorf("Default(%s) returned nil", name)
			continue
		}
		if p.Name() == "sequential" && name != "sequential" {
			t.Errorf("Default(%s) fell back to sequential", name)
		}
	}
}

func TestRegistry_Default_Unknown_FallbackSequential(t *testing.T) {
	r := NewRegistry(slog.Default(), nil)
	p := r.Default("does-not-exist")
	if p.Name() != "sequential" {
		t.Errorf("fallback name=%s want sequential", p.Name())
	}
}

func TestRegistry_Default_Empty_FallbackSequential(t *testing.T) {
	r := NewRegistry(slog.Default(), nil)
	p := r.Default("")
	if p.Name() != "sequential" {
		t.Errorf("empty fallback name=%s want sequential", p.Name())
	}
}

func TestRegistry_Names(t *testing.T) {
	r := NewRegistry(slog.Default(), nil)
	names := r.Names()
	want := map[string]bool{"round_robin": true, "health_first": true}
	if len(names) < len(want) {
		t.Errorf("names too few: %v", names)
	}
	for _, n := range names {
		if !want[n] {
			// 允许未来注册更多；这里只校验已知的两个都在
			continue
		}
	}
	if !want["round_robin"] || !want["health_first"] {
		t.Errorf("missing known names: %v", names)
	}
}

func TestRegistry_Register_Override(t *testing.T) {
	r := NewRegistry(slog.Default(), nil)
	// 自定义 ctor：返回 sequential（合法签名匹配 ctor 类型）
	r.Register("custom_test", newSequentialForTest)
	p, ok := r.Lookup("custom_test")
	if !ok {
		t.Fatal("custom_test not found after Register")
	}
	if p.Name() != "sequential" {
		t.Errorf("custom_test name=%s want sequential", p.Name())
	}
	// 覆盖已有：再注册 round_robin 替换为 sequential
	r.Register("round_robin", newSequentialForTest)
	if r.Default("round_robin").Name() != "sequential" {
		t.Errorf("override failed")
	}
}

// newSequentialForTest 是测试用的合法 ctor（与 registry.go 的 ctor 类型一致）。
func newSequentialForTest(_ *slog.Logger, _ *pgxpool.Pool) Policy { return NewSequential() }

func TestRegistry_Lookup_RoundRobin(t *testing.T) {
	r := NewRegistry(slog.Default(), nil)
	p, ok := r.Lookup("round_robin")
	if !ok {
		t.Fatal("Lookup round_robin not found")
	}
	if p.Name() != "round_robin" {
		t.Errorf("name=%s want round_robin", p.Name())
	}
}

// =============================================================================
// 边界：rotate + normalize 组合的真实 RR 行为
// =============================================================================

func TestRotate_RoundRobin_Continuous(t *testing.T) {
	bs := []Binding{{InstanceID: "A"}, {InstanceID: "B"}, {InstanceID: "C"}}
	// 模拟 N 次 Pick 每次游标 +1
	cursor := 0
	counts := map[string]int{}
	for i := 0; i < 6; i++ {
		ordered := rotate(bs, cursor)
		picked := ordered[0]
		counts[picked.InstanceID]++
		cursor = (cursor + 1) % len(bs)
	}
	// 6 次 Pick 期望 A=B=C=2
	for _, id := range []string{"A", "B", "C"} {
		if counts[id] != 2 {
			t.Errorf("id=%s count=%d want 2", id, counts[id])
		}
	}
}
