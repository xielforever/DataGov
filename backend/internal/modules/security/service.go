package security

import (
  "context"
  "time"

  "github.com/jackc/pgx/v5"
  "github.com/jackc/pgx/v5/pgconn"
)

// PgxPool is satisfied by *pgxpool.Pool (production) and *pgxmock.Pool (tests).
type PgxPool interface {
  Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
  Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
  QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type Service struct {
  db PgxPool
}

func New(pool PgxPool) *Service {
  return &Service{db: pool}
}

type securityLevelRow struct {
  ID          string    `db:"id"`
  Name        string    `db:"name"`
  Level       string    `db:"level"`
  Category    string    `db:"category"`
  Description string    `db:"description"`
  Status      string    `db:"status"`
  Owner       string    `db:"owner"`
  CreatedAt   time.Time `db:"created_at"`
  UpdatedAt   time.Time `db:"updated_at"`
}

type sensitiveScanRow struct {
  ID         string     `db:"id"`
  Name       string     `db:"name"`
  ScanType   string     `db:"scan_type"`
  Target     string     `db:"target"`
  Status     string     `db:"status"`
  Progress   int        `db:"progress"`
  FoundCount int        `db:"found_count"`
  StartedAt  *time.Time `db:"started_at"`
  FinishedAt *time.Time `db:"finished_at"`
  CreatedAt  time.Time  `db:"created_at"`
}

type dataMaskRow struct {
  ID         string    `db:"id"`
  Name       string    `db:"name"`
  MaskType   string    `db:"mask_type"`
  DataSource string    `db:"data_source"`
  TableName  string    `db:"table_name"`
  FieldName  string    `db:"field_name"`
  Status     string    `db:"status"`
  Owner      string    `db:"owner"`
  CreatedAt  time.Time `db:"created_at"`
  UpdatedAt  time.Time `db:"updated_at"`
}

type accessRuleRow struct {
  ID         string    `db:"id"`
  Name       string    `db:"name"`
  PolicyType string    `db:"policy_type"`
  Resource   string    `db:"resource"`
  Action     string    `db:"action"`
  Effect     string    `db:"effect"`
  Priority   int       `db:"priority"`
  Status     string    `db:"status"`
  Owner      string    `db:"owner"`
  CreatedAt  time.Time `db:"created_at"`
  UpdatedAt  time.Time `db:"updated_at"`
}

type auditLogRow struct {
  ID          string    `db:"id"`
  EventID     string    `db:"event_id"`
  RiskType    string    `db:"risk_type"`
  Description string    `db:"description"`
  Severity    string    `db:"severity"`
  Status      string    `db:"status"`
  AssignedTo  string    `db:"assigned_to"`
  CreatedAt   time.Time `db:"created_at"`
}
