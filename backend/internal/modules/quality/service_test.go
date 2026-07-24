package quality

import (
	"context"
	"strings"
	"testing"
	"time"

	"datagov/backend/internal/platform/idutil"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v4"
)

// =============================================================================
// poolIface — matches the DB methods that quality handlers use.
// Both *pgxpool.Pool and *pgxmock.Pool satisfy this interface.
// =============================================================================

type poolIface interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// =============================================================================
// Test helpers — replicate the exact DB query + scan logic from handlers.go.
// =============================================================================

// queryQualityRules replicates HandleListQualityRules DB logic.
func queryQualityRules(ctx context.Context, db poolIface) ([]qualityRuleRow, error) {
	rows, err := db.Query(ctx, `SELECT id, name, category, severity, status, data_source, table_name, field_name, check_expression, threshold, schedule, description, created_at, updated_at FROM quality_rules ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]qualityRuleRow, 0)
	for rows.Next() {
		var row qualityRuleRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Category, &row.Severity, &row.Status, &row.DataSource, &row.TableName, &row.FieldName, &row.CheckExpression, &row.Threshold, &row.Schedule, &row.Description, &row.CreatedAt, &row.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, row)
	}
	return items, rows.Err()
}

type createRuleReq struct {
	Name            string
	Category        string
	Severity        string
	DataSource      string
	TableName       string
	FieldName       string
	CheckExpression string
	Threshold       string
	Schedule        string
	Description     string
}

// insertQualityRule replicates HandleCreateQualityRule DB logic.
func insertQualityRule(ctx context.Context, db poolIface, req createRuleReq) (qualityRuleRow, error) {
	id := idutil.New("qr_")
	now := time.Now().UTC()
	row := qualityRuleRow{
		ID: id, Name: req.Name, Category: req.Category,
		Severity: req.Severity, Status: "enabled",
		DataSource: req.DataSource, TableName: req.TableName, FieldName: req.FieldName,
		CheckExpression: req.CheckExpression, Threshold: req.Threshold,
		Schedule: req.Schedule, Description: req.Description,
		CreatedAt: now, UpdatedAt: now,
	}
	_, err := db.Exec(ctx,
		`INSERT INTO quality_rules (id, name, category, severity, status, data_source, table_name, field_name, check_expression, threshold, schedule, description, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		row.ID, row.Name, row.Category, row.Severity, row.Status,
		row.DataSource, row.TableName, row.FieldName,
		row.CheckExpression, row.Threshold, row.Schedule, row.Description,
		row.CreatedAt, row.UpdatedAt)
	if err != nil {
		return qualityRuleRow{}, err
	}
	return row, nil
}

// queryQualityCheckBatches replicates HandleListQualityCheckBatches DB logic.
func queryQualityCheckBatches(ctx context.Context, db poolIface) ([]qualityCheckBatchRow, error) {
	rows, err := db.Query(ctx, `SELECT id, name, rule_ids, schedule, status, created_at FROM quality_check_batches ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]qualityCheckBatchRow, 0)
	for rows.Next() {
		var row qualityCheckBatchRow
		if err := rows.Scan(&row.ID, &row.Name, &row.RuleIDs, &row.Schedule, &row.Status, &row.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, row)
	}
	return items, rows.Err()
}

// queryQualityMetrics replicates HandleListQualityMetrics DB logic.
func queryQualityMetrics(ctx context.Context, db poolIface) ([]qualityMetricRow, error) {
	rows, err := db.Query(ctx, `SELECT id, name, code, category, unit, formula, description, owner, created_at, updated_at FROM quality_metrics ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]qualityMetricRow, 0)
	for rows.Next() {
		var row qualityMetricRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Code, &row.Category, &row.Unit, &row.Formula, &row.Description, &row.Owner, &row.CreatedAt, &row.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, row)
	}
	return items, rows.Err()
}

// =============================================================================
// Tests
// =============================================================================

func TestListQualityRules(t *testing.T) {
	t.Parallel()

	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()

	now := time.Now().UTC()
	mockRows := mock.NewRows([]string{
		"id", "name", "category", "severity", "status",
		"data_source", "table_name", "field_name",
		"check_expression", "threshold", "schedule", "description",
		"created_at", "updated_at",
	}).
		AddRow("qr_001", "空值检查", "数据完整性", "high", "enabled",
			"ds_001", "users", "email", "IS NOT NULL", "95%", "daily",
			"检查邮箱非空", now, now).
		AddRow("qr_002", "唯一性检查", "数据完整性", "critical", "enabled",
			"ds_001", "users", "username", "UNIQUE", "100%", "daily",
			"检查用户名唯一", now, now)

	mock.ExpectQuery(
		`SELECT id, name, category, severity, status, data_source, table_name, field_name, check_expression, threshold, schedule, description, created_at, updated_at FROM quality_rules`,
	).WillReturnRows(mockRows)

	results, err := queryQualityRules(context.Background(), mock)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 rules, got %d", len(results))
	}
	if results[0].ID != "qr_001" {
		t.Errorf("results[0].ID = %q, want %q", results[0].ID, "qr_001")
	}
	if results[0].Name != "空值检查" {
		t.Errorf("results[0].Name = %q, want %q", results[0].Name, "空值检查")
	}
	if results[0].Severity != "high" {
		t.Errorf("results[0].Severity = %q, want %q", results[0].Severity, "high")
	}
	if results[0].Status != "enabled" {
		t.Errorf("results[0].Status = %q, want %q", results[0].Status, "enabled")
	}
	if results[1].ID != "qr_002" {
		t.Errorf("results[1].ID = %q, want %q", results[1].ID, "qr_002")
	}
	if results[1].Category != "数据完整性" {
		t.Errorf("results[1].Category = %q, want %q", results[1].Category, "数据完整性")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet mock expectations: %s", err)
	}
}

func TestCreateQualityRule(t *testing.T) {
	t.Parallel()

	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()

	mock.ExpectExec(`INSERT INTO quality_rules`).
		WithArgs(
			pgxmock.AnyArg(), // id (random)
			"字段完整性检查",     // name
			"数据完整性",        // category
			"high",            // severity
			"enabled",         // status
			"ds_001",          // data_source
			"users",           // table_name
			"email",           // field_name
			"IS NOT NULL",     // check_expression
			"95%",             // threshold
			"daily",           // schedule
			"确保邮箱字段非空",   // description
			pgxmock.AnyArg(),  // created_at (random)
			pgxmock.AnyArg(),  // updated_at (random)
		).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))

	req := createRuleReq{
		Name:            "字段完整性检查",
		Category:        "数据完整性",
		Severity:        "high",
		DataSource:      "ds_001",
		TableName:       "users",
		FieldName:       "email",
		CheckExpression: "IS NOT NULL",
		Threshold:       "95%",
		Schedule:        "daily",
		Description:     "确保邮箱字段非空",
	}

	result, err := insertQualityRule(context.Background(), mock, req)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(result.ID, "qr_") {
		t.Errorf("generated id %q does not have prefix 'qr_'", result.ID)
	}
	if result.Status != "enabled" {
		t.Errorf("result.Status = %q, want %q", result.Status, "enabled")
	}
	if result.Severity != "high" {
		t.Errorf("result.Severity = %q, want %q", result.Severity, "high")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet mock expectations: %s", err)
	}
}

func TestListQualityRules_DBError(t *testing.T) {
	t.Parallel()

	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()

	mock.ExpectQuery(
		`SELECT id, name, category, severity, status, data_source, table_name, field_name, check_expression, threshold, schedule, description, created_at, updated_at FROM quality_rules`,
	).WillReturnError(context.DeadlineExceeded)

	_, err = queryQualityRules(context.Background(), mock)
	if err == nil {
		t.Fatal("expected error from queryQualityRules, got nil")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet mock expectations: %s", err)
	}
}

func TestListQualityCheckBatches(t *testing.T) {
	t.Parallel()

	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()

	now := time.Now().UTC()
	mockRows := mock.NewRows([]string{
		"id", "name", "rule_ids", "schedule", "status", "created_at",
	}).
		AddRow("qb_001", "每日批量检查", []string{"qr_001", "qr_002"}, "daily", "active", now).
		AddRow("qb_002", "每小时检查", []string{"qr_003"}, "hourly", "active", now)

	mock.ExpectQuery(
		`SELECT id, name, rule_ids, schedule, status, created_at FROM quality_check_batches`,
	).WillReturnRows(mockRows)

	results, err := queryQualityCheckBatches(context.Background(), mock)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 batches, got %d", len(results))
	}
	if results[0].ID != "qb_001" {
		t.Errorf("results[0].ID = %q, want %q", results[0].ID, "qb_001")
	}
	if results[0].Name != "每日批量检查" {
		t.Errorf("results[0].Name = %q, want %q", results[0].Name, "每日批量检查")
	}
	if len(results[0].RuleIDs) != 2 {
		t.Errorf("results[0].RuleIDs len = %d, want 2", len(results[0].RuleIDs))
	}
	if results[0].RuleIDs[0] != "qr_001" {
		t.Errorf("results[0].RuleIDs[0] = %q, want %q", results[0].RuleIDs[0], "qr_001")
	}
	if results[0].RuleIDs[1] != "qr_002" {
		t.Errorf("results[0].RuleIDs[1] = %q, want %q", results[0].RuleIDs[1], "qr_002")
	}
	if results[1].Schedule != "hourly" {
		t.Errorf("results[1].Schedule = %q, want %q", results[1].Schedule, "hourly")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet mock expectations: %s", err)
	}
}

func TestListQualityMetrics(t *testing.T) {
	t.Parallel()

	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()

	now := time.Now().UTC()
	mockRows := mock.NewRows([]string{
		"id", "name", "code", "category", "unit",
		"formula", "description", "owner", "created_at", "updated_at",
	}).
		AddRow("qm_001", "数据完整率", "completeness", "完整性", "%",
			"non_null/total", "数据完整性指标", "张三", now, now).
		AddRow("qm_002", "数据准确率", "accuracy", "准确性", "%",
			"correct/total", "数据准确性指标", "李四", now, now)

	mock.ExpectQuery(
		`SELECT id, name, code, category, unit, formula, description, owner, created_at, updated_at FROM quality_metrics`,
	).WillReturnRows(mockRows)

	results, err := queryQualityMetrics(context.Background(), mock)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 metrics, got %d", len(results))
	}
	if results[0].ID != "qm_001" {
		t.Errorf("results[0].ID = %q, want %q", results[0].ID, "qm_001")
	}
	if results[0].Code != "completeness" {
		t.Errorf("results[0].Code = %q, want %q", results[0].Code, "completeness")
	}
	if results[0].Owner != "张三" {
		t.Errorf("results[0].Owner = %q, want %q", results[0].Owner, "张三")
	}
	if results[1].Category != "准确性" {
		t.Errorf("results[1].Category = %q, want %q", results[1].Category, "准确性")
	}
	if results[1].Unit != "%" {
		t.Errorf("results[1].Unit = %q, want %q", results[1].Unit, "%")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet mock expectations: %s", err)
	}
}
