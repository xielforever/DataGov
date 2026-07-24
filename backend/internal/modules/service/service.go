package service

import (
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	db *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Service {
	return &Service{db: pool}
}

type serviceApiRow struct {
	ID            string `db:"id"`
	Name          string `db:"name"`
	APIURL        string `db:"api_url"`
	RequestMethod string `db:"request_method"`
	Status        string `db:"status"`
	Description   string `db:"description"`
	CreatedBy     string `db:"created_by"`
	CreatedAt     string `db:"created_at"`
	UpdatedAt     string `db:"updated_at"`
}

type serviceShareRow struct {
	ID              string `db:"id"`
	ApiID           string `db:"api_id"`
	TargetAppID     string `db:"target_app_id"`
	AuthMethod      string `db:"auth_method"`
	RateLimitPerMin int    `db:"rate_limit_per_min"`
	Status          string `db:"status"`
	CreatedBy       string `db:"created_by"`
	CreatedAt       string `db:"created_at"`
	UpdatedAt       string `db:"updated_at"`
}
