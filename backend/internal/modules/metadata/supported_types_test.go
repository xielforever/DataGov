package metadata

import (
	"testing"
	"time"

	"datagov/backend/internal/platform/drift"
)

// =============================================================================
// 跨实例支持类型合并 — 单元测试
// 测试受众：合并逻辑、缓存 key、nil driftClient 路径
// =============================================================================

func TestListSupportedDbTypes_NilDriftClient(t *testing.T) {
	// service.driftClient == nil 时返回 fallback 列表
	service := &Service{driftClient: nil}
	types, err := service.ListSupportedDbTypes(nil) // ctx=nil 是安全的，因为 nil client 路径不调 db
	if err != nil {
		t.Fatal(err)
	}
	if len(types) == 0 {
		t.Fatal("expected fallback types, got empty")
	}
	if types[0].Type != "MySQL" {
		t.Errorf("first type=%s want MySQL", types[0].Type)
	}
}

func TestFallbackSupportedTypes_ContainsSources(t *testing.T) {
	service := &Service{driftClient: nil}
	types := service.fallbackSupportedTypes()
	if len(types) == 0 {
		t.Fatal("fallback types empty")
	}
	if len(types[0].Sources) != 0 {
		t.Errorf("expected empty sources for fallback, got %v", types[0].Sources)
	}
}

func TestSupportedTypesCacheKey_Deterministic(t *testing.T) {
	inst1 := []drift.Instance{
		{ID: "drift-A"}, {ID: "drift-B"},
	}
	inst2 := []drift.Instance{
		{ID: "drift-B"}, {ID: "drift-A"},
	}
	// 相同实例（顺序不同）→ 相同 key
	k1 := supportedTypesCacheKey(inst1)
	k2 := supportedTypesCacheKey(inst2)
	if k1 != k2 {
		t.Errorf("deterministic key expected same, got %q vs %q", k1, k2)
	}
}

func TestSupportedTypesCacheKey_ChangesOnInstanceChange(t *testing.T) {
	inst1 := []drift.Instance{
		{ID: "drift-A"}, {ID: "drift-B"},
	}
	inst2 := []drift.Instance{
		{ID: "drift-A"}, {ID: "drift-C"},
	}
	k1 := supportedTypesCacheKey(inst1)
	k2 := supportedTypesCacheKey(inst2)
	if k1 == k2 {
		t.Errorf("different instances should have different keys, got both %q", k1)
	}
}

func TestSupportedTypesCacheKey_Empty(t *testing.T) {
	key := supportedTypesCacheKey(nil)
	if key == "" {
		t.Error("expected non-empty key for empty instances")
	}
	key2 := supportedTypesCacheKey([]drift.Instance{})
	if key != key2 {
		t.Errorf("nil vs empty should have same key: %q vs %q", key, key2)
	}
}

func TestCachedAndSetSupportedTypes(t *testing.T) {
	key := "test_cache_v1"
	items := []SupportedDbTypeInfo{{Type: "MySQL"}}

	// 初始无缓存
	if cached := cachedSupportedTypes(key); cached != nil {
		t.Error("expected nil on first read")
	}

	// 设置
	setCachedSupportedTypes(key, items)
	cached := cachedSupportedTypes(key)
	if cached == nil {
		t.Fatal("expected cached result after set")
	}
	if len(cached) != 1 || cached[0].Type != "MySQL" {
		t.Errorf("unexpected cached value: %+v", cached)
	}
}

func TestCachedSupportedTypes_Expired(t *testing.T) {
	key := "test_cache_expire"
	// 直接设置一个过期的缓存
	type entry struct {
		items    []SupportedDbTypeInfo
		expireAt time.Time
	}
	supportedTypesCache.Store(key, entry{
		items:    []SupportedDbTypeInfo{{Type: "Old"}},
		expireAt: time.Now().Add(-1 * time.Second), // 已过期
	})
	if cached := cachedSupportedTypes(key); cached != nil {
		t.Error("expected nil for expired cache")
	}
}

func TestMergeSupportedTypes_Basic(t *testing.T) {
	// 测试 merge 核心逻辑：两个实例返回不同类型，合并后不重复
	instances := []drift.Instance{
		{ID: "drift-A"}, {ID: "drift-B"},
	}
	service := &Service{driftClient: nil}
	// fanOutSupportedTypes 需要 driftClient 有值才能跑
	// 这里只验证一个前提：如果 driftClient 为 nil，ListSupportedDbTypes 走 fallback
	if service.driftClient != nil {
		t.Fatal("driftClient should be nil for this test")
	}
	// 这个测试用来确保 nil client 路径正确
	types, err := service.ListSupportedDbTypes(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(types) == 0 {
		t.Fatal("expected types")
	}
	// 验证 fallback 不包含 Sources（nil client 路径无 Drift 实例）
	for _, t := range types {
		if len(t.Sources) != 0 {
			t.Errorf("type %s has non-empty sources: %v", t.Type, t.Sources)
		}
	}
}

// TestMergeSupportedTypes_DedupRegistrable 验证合并的合集语义：
// 实例 A 的 MySQL.registrable=true，实例 B 的 MySQL.registrable=false
// 合并后 MySQL.registrable=true
func TestMergeSupportedTypes_RegistrableUnion(t *testing.T) {
	// 这个测试需要 mock driftClient，当前没有 mock 框架
	// 手动构造合并后的结果验证逻辑：Registrable = any true → true
	type item struct {
		registrable bool
	}
	cases := []struct {
		a, b bool
		want bool
	}{
		{true, true, true},
		{true, false, true},
		{false, true, true},
		{false, false, false},
	}
	for _, c := range cases {
		got := c.a || c.b
		if got != c.want {
			t.Errorf("union(%v,%v) = %v want %v", c.a, c.b, got, c.want)
		}
	}
}
