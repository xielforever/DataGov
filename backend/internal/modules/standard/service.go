package standard

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool is the database interface used by Service, allowing mock injection.
type Pool interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type Service struct {
	db Pool
}

func New(pool *pgxpool.Pool) *Service {
	return &Service{db: pool}
}

type standardDefRow struct {
	ID          string  `db:"id"`
	Code        string  `db:"code"`
	Name        string  `db:"name"`
	Domain      string  `db:"domain"`
	DataType    string  `db:"data_type"`
	Length      string  `db:"length"`
	Description string  `db:"description"`
	Status      string  `db:"status"`
	CreatedAt   string  `db:"created_at"`
	UpdatedAt   string  `db:"updated_at"`
}

type standardMapRow struct {
	ID           string `db:"id"`
	StandardID   string `db:"standard_id"`
	Database     string `db:"database"`
	TableName    string `db:"table_name"`
	FieldName    string `db:"field_name"`
	TransformRule string `db:"transform_rule"`
	Status       string `db:"status"`
	CreatedAt    string `db:"created_at"`
	UpdatedAt    string `db:"updated_at"`
}

type standardEvalRow struct {
	ID        string  `db:"id"`
	Name      string  `db:"name"`
	Period    string  `db:"period"`
	Score     float64 `db:"score"`
	Status    string  `db:"status"`
	CreatedAt string  `db:"created_at"`
	UpdatedAt string  `db:"updated_at"`
}

type codeRow struct {
	ID          string `db:"id"`
	Code        string `db:"code"`
	Name        string `db:"name"`
	Category    string `db:"category"`
	Description string `db:"description"`
	Status      string `db:"status"`
	ValueCount  int    `db:"value_count"`
	CreatedAt   string `db:"created_at"`
	UpdatedAt   string `db:"updated_at"`
}

type codeValueRow struct {
	ID          string `db:"id"`
	CodeSetID   string `db:"code_set_id"`
	Code        string `db:"code"`
	Name        string `db:"name"`
	Description string `db:"description"`
	SortOrder   int    `db:"sort_order"`
	Status      string `db:"status"`
	CreatedAt   string `db:"created_at"`
	UpdatedAt   string `db:"updated_at"`
}
