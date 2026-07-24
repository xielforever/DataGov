package service

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// =============================================================================
// 单元测试 — Service 构造函数
// =============================================================================

func TestNew(t *testing.T) {
	s := New(nil)
	if s == nil {
		t.Fatal("New(nil) returned nil")
	}
}

func TestService_DBField(t *testing.T) {
	pool := new(pgxpool.Pool)
	s := New(pool)
	if s.db == nil {
		t.Fatal("service.db is nil after New(pool)")
	}
	if s.db != pool {
		t.Error("service.db does not match the pool passed to New()")
	}
}

// =============================================================================
// 集成测试 — 确认 data_service_apis 表已迁移
// 需要 DATAGOV_DATABASE_URL 环境变量（未设置时自动跳过）
// =============================================================================

func TestService_TableExists(t *testing.T) {
	dsn := os.Getenv("DATAGOV_DATABASE_URL")
	if dsn == "" {
		t.Skip("DATAGOV_DATABASE_URL not set — skipping integration test")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	var exists bool
	err = pool.QueryRow(ctx,
		`SELECT EXISTS (
			SELECT FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = 'data_service_apis'
		)`,
	).Scan(&exists)
	if err != nil {
		t.Fatalf("query table existence: %v", err)
	}
	if !exists {
		t.Fatal("table data_service_apis does not exist — migrations may not have run")
	}
}
