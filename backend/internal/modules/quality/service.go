package quality

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	db *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Service {
	return &Service{db: pool}
}

type qualityRuleRow struct {
	ID              string    `db:"id"`
	Name            string    `db:"name"`
	Category        string    `db:"category"`
	Severity        string    `db:"severity"`
	DataSource      string    `db:"data_source"`
	TableName       string    `db:"table_name"`
	FieldName       string    `db:"field_name"`
	CheckExpression string    `db:"check_expression"`
	Threshold       string    `db:"threshold"`
	Schedule        string    `db:"schedule"`
	Description     string    `db:"description"`
	Status          string    `db:"status"`
	CreatedAt       time.Time `db:"created_at"`
	UpdatedAt       time.Time `db:"updated_at"`
}

type qualityTemplateRow struct {
	ID        string    `db:"id"`
	Name      string    `db:"name"`
	Category  string    `db:"category"`
	Template  string    `db:"template"`
	CreatedAt time.Time `db:"created_at"`
}

type qualityCheckBatchRow struct {
	ID        string    `db:"id"`
	Name      string    `db:"name"`
	RuleIDs   []string  `db:"rule_ids"`
	Schedule  string    `db:"schedule"`
	Status    string    `db:"status"`
	CreatedAt time.Time `db:"created_at"`
}

type qualityCheckIssueRow struct {
	ID        string    `db:"id"`
	BatchID   string    `db:"batch_id"`
	RuleID    string    `db:"rule_id"`
	TableName string    `db:"table_name"`
	FieldName string    `db:"field_name"`
	IssueDesc string    `db:"issue_desc"`
	Severity  string    `db:"severity"`
	Status    string    `db:"status"`
	CreatedAt time.Time `db:"created_at"`
}

type qualityMonitorAlertRow struct {
	ID        string    `db:"id"`
	RuleID    string    `db:"rule_id"`
	AlertType string    `db:"alert_type"`
	Message   string    `db:"message"`
	Severity  string    `db:"severity"`
	Status    string    `db:"status"`
	CreatedAt time.Time `db:"created_at"`
}

type qualityReportRow struct {
	ID        string    `db:"id"`
	Name      string    `db:"name"`
	Period    string    `db:"period"`
	Domains   []string  `db:"domains"`
	Status    string    `db:"status"`
	CreatedAt time.Time `db:"created_at"`
}

type qualityMetricRow struct {
	ID          string    `db:"id"`
	Name        string    `db:"name"`
	Code        string    `db:"code"`
	Category    string    `db:"category"`
	Unit        string    `db:"unit"`
	Formula     string    `db:"formula"`
	Description string    `db:"description"`
	Owner       string    `db:"owner"`
	CreatedAt   time.Time `db:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"`
}
