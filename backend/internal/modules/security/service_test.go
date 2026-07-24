package security

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
)

func decodeBody(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return body
}

// =============================================================================
// GetSecurityLevelRule — QueryRow returning a single rule
// =============================================================================

func TestGetSecurityLevelRule(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()

	tests := []struct {
		name             string
		ruleID           string
		mockExpectations func(pgxmock.PgxPoolIface)
		wantStatus       int
		wantName         string
		wantLevel        string
		wantCategory     string
		wantOwner        string
	}{
		{
			name:   "existing rule returns 200 with fields",
			ruleID: "slr_001",
			mockExpectations: func(mock pgxmock.PgxPoolIface) {
				mock.ExpectQuery(
					`SELECT id, name, level, category, description, status, owner, created_at, updated_at FROM security_level_rules WHERE id=\$1`,
				).WithArgs("slr_001").WillReturnRows(
					mock.NewRows([]string{"id", "name", "level", "category", "description", "status", "owner", "created_at", "updated_at"}).
						AddRow("slr_001", "机密数据规则", "high", "敏感数据", "description text", "draft", "admin", now, now),
				)
			},
			wantStatus:   http.StatusOK,
			wantName:     "机密数据规则",
			wantLevel:    "high",
			wantCategory: "敏感数据",
			wantOwner:    "admin",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer mock.Close()

			s := &Service{db: mock}
			tt.mockExpectations(mock)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/security/level/rules/"+tt.ruleID, nil)
			req.SetPathValue("id", tt.ruleID)
			w := httptest.NewRecorder()
			s.HandleGetSecurityLevelRule(w, req)

			resp := w.Result()
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status=%d want %d", resp.StatusCode, tt.wantStatus)
			}

			body := decodeBody(t, resp)
			if code, ok := body["code"].(float64); !ok || code != 0 {
				t.Fatalf("code=%.0f want 0", code)
			}

			data, ok := body["data"].(map[string]any)
			if !ok {
				t.Fatal("response missing data")
			}
			if data["id"] != tt.ruleID {
				t.Errorf("id=%v want %s", data["id"], tt.ruleID)
			}
			if data["name"] != tt.wantName {
				t.Errorf("name=%v want %s", data["name"], tt.wantName)
			}
			if data["level"] != tt.wantLevel {
				t.Errorf("level=%v want %s", data["level"], tt.wantLevel)
			}
			if data["category"] != tt.wantCategory {
				t.Errorf("category=%v want %s", data["category"], tt.wantCategory)
			}
			if data["owner"] != tt.wantOwner {
				t.Errorf("owner=%v want %s", data["owner"], tt.wantOwner)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unmet mock expectations: %v", err)
			}
		})
	}
}

// =============================================================================
// GetSecurityLevelRule — not found (pgx.ErrNoRows → 404)
// =============================================================================

func TestGetSecurityLevelRule_NotFound(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name             string
		ruleID           string
		mockExpectations func(pgxmock.PgxPoolIface)
		wantStatus       int
	}{
		{
			name:   "nonexistent rule returns 404",
			ruleID: "slr_nonexistent",
			mockExpectations: func(mock pgxmock.PgxPoolIface) {
				mock.ExpectQuery(
					`SELECT id, name, level, category, description, status, owner, created_at, updated_at FROM security_level_rules WHERE id=\$1`,
				).WithArgs("slr_nonexistent").WillReturnError(pgx.ErrNoRows)
			},
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer mock.Close()

			s := &Service{db: mock}
			tt.mockExpectations(mock)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/security/level/rules/"+tt.ruleID, nil)
			req.SetPathValue("id", tt.ruleID)
			w := httptest.NewRecorder()
			s.HandleGetSecurityLevelRule(w, req)

			resp := w.Result()
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status=%d want %d", resp.StatusCode, tt.wantStatus)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unmet mock expectations: %v", err)
			}
		})
	}
}

// =============================================================================
// CreateSecurityLevelRule — Exec INSERT, verify slr_ prefix on generated ID
// =============================================================================

func TestCreateSecurityLevelRule(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name             string
		requestBody      string
		mockExpectations func(pgxmock.PgxPoolIface)
		wantStatus       int
		wantName         string
		wantIDPrefix     string
	}{
		{
			name:        "create rule returns generated slr_ id",
			requestBody: `{"name":"新规则","level":"medium","category":"内部","description":"desc","owner":"admin"}`,
			mockExpectations: func(mock pgxmock.PgxPoolIface) {
				mock.ExpectExec(
					`INSERT INTO security_level_rules \(id, name, level, category, description, status, owner, created_at, updated_at\) VALUES \(\$1,\$2,\$3,\$4,\$5,\$6,\$7,\$8,\$9\)`,
				).WithArgs(
					pgxmock.AnyArg(), "新规则", "medium", "内部", "desc", "draft", "admin",
					pgxmock.AnyArg(), pgxmock.AnyArg(),
				).WillReturnResult(pgxmock.NewResult("INSERT", 1))
			},
			wantStatus:   http.StatusOK,
			wantName:     "新规则",
			wantIDPrefix: "slr_",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer mock.Close()

			s := &Service{db: mock}
			tt.mockExpectations(mock)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/security/level/rules", strings.NewReader(tt.requestBody))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			s.HandleCreateSecurityLevelRule(w, req)

			resp := w.Result()
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status=%d want %d", resp.StatusCode, tt.wantStatus)
			}

			body := decodeBody(t, resp)
			if code, ok := body["code"].(float64); !ok || code != 0 {
				t.Fatalf("code=%.0f want 0", code)
			}

			data, ok := body["data"].(map[string]any)
			if !ok {
				t.Fatal("response missing data")
			}
			if data["name"] != tt.wantName {
				t.Errorf("name=%v want %s", data["name"], tt.wantName)
			}
			id, ok := data["id"].(string)
			if !ok {
				t.Fatal("id not a string")
			}
			if !strings.HasPrefix(id, tt.wantIDPrefix) {
				t.Errorf("id=%q does not have prefix %s", id, tt.wantIDPrefix)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unmet mock expectations: %v", err)
			}
		})
	}
}

// =============================================================================
// ListDataMaskPolicies — Query returning multiple mask policy rows
// =============================================================================

func TestListDataMaskPolicies(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()

	tests := []struct {
		name             string
		mockExpectations func(pgxmock.PgxPoolIface)
		wantStatus       int
		wantItemCount    int
		wantFirstID      string
	}{
		{
			name: "list policies returns multiple rows",
			mockExpectations: func(mock pgxmock.PgxPoolIface) {
				mock.ExpectQuery(
					`SELECT id, name, mask_type, data_source, table_name, field_name, status, owner, created_at, updated_at FROM data_mask_policies ORDER BY created_at DESC`,
				).WillReturnRows(
					mock.NewRows([]string{"id", "name", "mask_type", "data_source", "table_name", "field_name", "status", "owner", "created_at", "updated_at"}).
						AddRow("dmp_001", "手机号脱敏", "partial", "pg-ds", "users", "phone", "active", "admin", now, now).
						AddRow("dmp_002", "邮箱脱敏", "full", "pg-ds", "users", "email", "draft", "admin", now, now),
				)
			},
			wantStatus:    http.StatusOK,
			wantItemCount: 2,
			wantFirstID:   "dmp_001",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer mock.Close()

			s := &Service{db: mock}
			tt.mockExpectations(mock)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/security/data-mask/policies", nil)
			w := httptest.NewRecorder()
			s.HandleListDataMaskPolicies(w, req)

			resp := w.Result()
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status=%d want %d", resp.StatusCode, tt.wantStatus)
			}

			body := decodeBody(t, resp)
			if code, ok := body["code"].(float64); !ok || code != 0 {
				t.Fatalf("code=%.0f want 0", code)
			}

			data, ok := body["data"].([]any)
			if !ok {
				t.Fatal("data is not an array")
			}
			if len(data) != tt.wantItemCount {
				t.Fatalf("got %d items, want %d", len(data), tt.wantItemCount)
			}

			first := data[0].(map[string]any)
			if first["id"] != tt.wantFirstID {
				t.Errorf("first id=%v want %s", first["id"], tt.wantFirstID)
			}
			if first["maskType"] != "partial" {
				t.Errorf("maskType=%v want partial", first["maskType"])
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unmet mock expectations: %v", err)
			}
		})
	}
}

// =============================================================================
// CreateDataMaskPolicy — Exec INSERT, verify dmp_ prefix on generated ID
// =============================================================================

func TestCreateDataMaskPolicy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name             string
		requestBody      string
		mockExpectations func(pgxmock.PgxPoolIface)
		wantStatus       int
		wantName         string
		wantIDPrefix     string
		wantMaskType     string
	}{
		{
			name:        "create policy returns generated dmp_ id",
			requestBody: `{"name":"手机号掩码","maskType":"partial","dataSource":"pg-ds","tableName":"users","fieldName":"phone","owner":"admin"}`,
			mockExpectations: func(mock pgxmock.PgxPoolIface) {
				mock.ExpectExec(
					`INSERT INTO data_mask_policies \(id, name, mask_type, data_source, table_name, field_name, status, owner, created_at, updated_at\) VALUES \(\$1,\$2,\$3,\$4,\$5,\$6,\$7,\$8,\$9,\$10\)`,
				).WithArgs(
					pgxmock.AnyArg(), "手机号掩码", "partial", "pg-ds", "users", "phone", "draft", "admin",
					pgxmock.AnyArg(), pgxmock.AnyArg(),
				).WillReturnResult(pgxmock.NewResult("INSERT", 1))
			},
			wantStatus:   http.StatusOK,
			wantName:     "手机号掩码",
			wantIDPrefix: "dmp_",
			wantMaskType: "partial",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer mock.Close()

			s := &Service{db: mock}
			tt.mockExpectations(mock)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/security/data-mask/policies", strings.NewReader(tt.requestBody))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			s.HandleCreateDataMaskPolicy(w, req)

			resp := w.Result()
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status=%d want %d", resp.StatusCode, tt.wantStatus)
			}

			body := decodeBody(t, resp)
			if code, ok := body["code"].(float64); !ok || code != 0 {
				t.Fatalf("code=%.0f want 0", code)
			}

			data, ok := body["data"].(map[string]any)
			if !ok {
				t.Fatal("response missing data")
			}
			if data["name"] != tt.wantName {
				t.Errorf("name=%v want %s", data["name"], tt.wantName)
			}
			if data["maskType"] != tt.wantMaskType {
				t.Errorf("maskType=%v want %s", data["maskType"], tt.wantMaskType)
			}
			id, ok := data["id"].(string)
			if !ok {
				t.Fatal("id not a string")
			}
			if !strings.HasPrefix(id, tt.wantIDPrefix) {
				t.Errorf("id=%q does not have prefix %s", id, tt.wantIDPrefix)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unmet mock expectations: %v", err)
			}
		})
	}
}
