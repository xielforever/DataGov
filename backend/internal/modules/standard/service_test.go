package standard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v4"
)

// apiResponse mirrors httpx.Response for decoding test responses.
type apiResponse struct {
	Code    int              `json:"code"`
	Message string           `json:"message"`
	Data    json.RawMessage  `json:"data,omitempty"`
}

// standardDefResponse is the JSON shape returned by standard-definition handlers.
type standardDefResponse struct {
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Domain      string    `json:"domain"`
	DataType    string    `json:"type"`
	Length      string    `json:"length"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// offlineResponse is the shape returned by HandleOfflineStandardDefinition.
type offlineResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// =============================================================================
//  ListStandardDefinitions — table-driven pgxmock test
// =============================================================================

func TestListStandardDefinitions(t *testing.T) {
	now := time.Now().UTC()

	tests := []struct {
		name       string
		rows       func(m pgxmock.PgxPoolIface) *pgxmock.Rows
		wantCount  int
		wantFirst  string
		wantErr404 bool
	}{
		{
			name: "returns multiple definitions",
			rows: func(m pgxmock.PgxPoolIface) *pgxmock.Rows {
				r := m.NewRows([]string{"id", "code", "name", "domain", "data_type", "length", "description", "status", "created_at", "updated_at"})
				r.AddRow("sd_001", "STD001", "姓名标准", "person", "string", "50", "姓名", "published", now, now)
				r.AddRow("sd_002", "STD002", "年龄标准", "person", "int", "3", "年龄", "draft", now, now)
				return r
			},
			wantCount: 2,
			wantFirst: "sd_001",
		},
		{
			name: "returns empty slice when no definitions",
			rows: func(m pgxmock.PgxPoolIface) *pgxmock.Rows {
				return m.NewRows([]string{"id", "code", "name", "domain", "data_type", "length", "description", "status", "created_at", "updated_at"})
			},
			wantCount: 0,
			wantFirst: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer mock.Close()

			mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, code, name, domain, data_type, length, description, status, created_at, updated_at FROM standard_definitions ORDER BY created_at DESC`)).
				WillReturnRows(tt.rows(mock))

			svc := &Service{db: mock}
			req := httptest.NewRequest(http.MethodGet, "/api/v1/standard/definitions", nil)
			w := httptest.NewRecorder()
			svc.HandleListStandardDefinitions(w, req)

			resp := w.Result()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("expected 200, got %d", resp.StatusCode)
			}

			var ar apiResponse
			if err := json.NewDecoder(resp.Body).Decode(&ar); err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()

			if ar.Code != 0 {
				t.Fatalf("expected code 0, got %d: %s", ar.Code, ar.Message)
			}

			if tt.wantCount == 0 {
				if string(ar.Data) != "[]" && string(ar.Data) != "null" {
					t.Errorf("expected empty data, got %s", string(ar.Data))
				}
				return
			}

			var items []standardDefResponse
			if err := json.Unmarshal(ar.Data, &items); err != nil {
				t.Fatal(err)
			}
			if len(items) != tt.wantCount {
				t.Fatalf("expected %d items, got %d", tt.wantCount, len(items))
			}
			if items[0].ID != tt.wantFirst {
				t.Errorf("first item ID = %s, want %s", items[0].ID, tt.wantFirst)
			}
			if items[0].Name == "" {
				t.Error("expected non-empty Name")
			}
			if items[0].Code == "" {
				t.Error("expected non-empty Code")
			}
			if items[0].Status == "" {
				t.Error("expected non-empty Status")
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}
		})
	}
}

// =============================================================================
//  CreateStandardDefinition — table-driven pgxmock test
// =============================================================================

func TestCreateStandardDefinition(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		code       string
		wantPrefix string
		wantErr    bool
	}{
		{
			name:       "creates standard definition with std prefix",
			body:       `{"code":"STD003","name":"邮箱标准","domain":"contact","type":"string","length":"100","description":"邮箱格式标准"}`,
			code:       "STD003",
			wantPrefix: "std",
			wantErr:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer mock.Close()

			mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO standard_definitions (id, code, name, domain, data_type, length, description, status, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`)).
				WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg()).
				WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))

			svc := &Service{db: mock}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/standard/definitions", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			svc.HandleCreateStandardDefinition(w, req)

			resp := w.Result()
			var ar apiResponse
			if err := json.NewDecoder(resp.Body).Decode(&ar); err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()

			if tt.wantErr {
				if ar.Code == 0 {
					t.Fatal("expected error, got success")
				}
				return
			}

			if ar.Code != 0 {
				t.Fatalf("expected code 0, got %d: %s", ar.Code, ar.Message)
			}

			var item standardDefResponse
			if err := json.Unmarshal(ar.Data, &item); err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(item.ID, tt.wantPrefix+"_") {
				t.Errorf("ID %q does not have prefix %q", item.ID, tt.wantPrefix+"_")
			}
			if item.Code != tt.code {
				t.Errorf("Code = %s, want %s", item.Code, tt.code)
			}
			if item.Status != "draft" {
				t.Errorf("Status = %s, want draft", item.Status)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}
		})
	}
}

// =============================================================================
//  OfflineStandardDefinition — pgxmock test for Exec with RowsAffected
// =============================================================================

func TestOfflineStandardDefinition(t *testing.T) {
	tests := []struct {
		name       string
		id         string
		affected   int64
		wantStatus int
	}{
		{
			name:       "offlines existing definition",
			id:         "sd_001",
			affected:   1,
			wantStatus: http.StatusOK,
		},
		{
			name:       "returns 404 when definition not found",
			id:         "nonexistent",
			affected:   0,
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

			result := pgconn.NewCommandTag("UPDATE 0")
			if tt.affected > 0 {
				result = pgconn.NewCommandTag("UPDATE 1")
			}
			mock.ExpectExec(regexp.QuoteMeta(`UPDATE standard_definitions SET status='offline', updated_at=$1 WHERE id=$2`)).
				WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg()).
				WillReturnResult(result)

			svc := &Service{db: mock}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/standard/definitions/"+tt.id+"/offline", nil)
			req.SetPathValue("id", tt.id)
			w := httptest.NewRecorder()
			svc.HandleOfflineStandardDefinition(w, req)

			resp := w.Result()
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, resp.StatusCode)
			}

			if tt.wantStatus == http.StatusOK {
				var ar apiResponse
				if err := json.NewDecoder(resp.Body).Decode(&ar); err != nil {
					t.Fatal(err)
				}
				if ar.Code != 0 {
					t.Fatalf("expected code 0, got %d: %s", ar.Code, ar.Message)
				}
				var off offlineResponse
				if err := json.Unmarshal(ar.Data, &off); err != nil {
					t.Fatal(err)
				}
				if off.ID != tt.id {
					t.Errorf("ID = %s, want %s", off.ID, tt.id)
				}
				if off.Status != "offline" {
					t.Errorf("Status = %s, want offline", off.Status)
				}
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}
		})
	}
}

// =============================================================================
//  ListStandardMappings — table-driven pgxmock test
// =============================================================================

func TestListStandardMappings(t *testing.T) {
	now := time.Now().UTC()

	tests := []struct {
		name          string
		rows          func(m pgxmock.PgxPoolIface) *pgxmock.Rows
		wantCount     int
		wantStandID   string
	}{
		{
			name: "returns mappings with standard ID",
			rows: func(m pgxmock.PgxPoolIface) *pgxmock.Rows {
				r := m.NewRows([]string{"id", "standard_id", "standard_name", "database", "table_name", "field_name", "transform_rule", "status", "created_at", "updated_at"})
				r.AddRow("smap_001", "sd_001", "姓名标准", "ds_main", "user", "name", "trim", "mapped", now, now)
				r.AddRow("smap_002", "sd_002", "年龄标准", "ds_main", "user", "age", "round", "mapped", now, now)
				return r
			},
			wantCount:   2,
			wantStandID: "sd_001",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer mock.Close()

			mock.ExpectQuery(regexp.QuoteMeta(`SELECT sm.id, sm.standard_id, COALESCE(sd.name,''), sm.database, sm.table_name, sm.field_name, sm.transform_rule, sm.status, sm.created_at, sm.updated_at
		 FROM standard_mappings sm LEFT JOIN standard_definitions sd ON sd.id = sm.standard_id
		 ORDER BY sm.created_at DESC`)).
				WillReturnRows(tt.rows(mock))

			svc := &Service{db: mock}
			req := httptest.NewRequest(http.MethodGet, "/api/v1/standard/mappings", nil)
			w := httptest.NewRecorder()
			svc.HandleListStandardMappings(w, req)

			resp := w.Result()
			var ar apiResponse
			if err := json.NewDecoder(resp.Body).Decode(&ar); err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()

			if ar.Code != 0 {
				t.Fatalf("expected code 0, got %d: %s", ar.Code, ar.Message)
			}

			type mappingRow struct {
				ID            string    `json:"id"`
				StandardID    string    `json:"standardId"`
				StandardName  string    `json:"standardName"`
				Database      string    `json:"database"`
				TableName     string    `json:"tableName"`
				FieldName     string    `json:"fieldName"`
				TransformRule string    `json:"transformRule"`
				Status        string    `json:"status"`
				CreatedAt     time.Time `json:"createdAt"`
				UpdatedAt     time.Time `json:"updatedAt"`
			}

			var items []mappingRow
			if err := json.Unmarshal(ar.Data, &items); err != nil {
				t.Fatal(err)
			}
			if len(items) != tt.wantCount {
				t.Fatalf("expected %d items, got %d", tt.wantCount, len(items))
			}
			if items[0].StandardID != tt.wantStandID {
				t.Errorf("first standard_id = %s, want %s", items[0].StandardID, tt.wantStandID)
			}
			if items[0].Database == "" {
				t.Error("expected non-empty Database")
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}
		})
	}
}

// =============================================================================
//  ListCodeSets — table-driven pgxmock test
// =============================================================================

func TestListCodeSets(t *testing.T) {
	now := time.Now().UTC()

	tests := []struct {
		name       string
		rows       func(m pgxmock.PgxPoolIface) *pgxmock.Rows
		wantCount  int
		wantFirst  string
		wantCat    string
	}{
		{
			name: "returns code sets with fields",
			rows: func(m pgxmock.PgxPoolIface) *pgxmock.Rows {
				r := m.NewRows([]string{"id", "code", "name", "category", "description", "status", "value_count", "created_at", "updated_at"})
				r.AddRow("cs_001", "GENDER", "性别代码集", "common", "男/女", "active", 2, now, now)
				r.AddRow("cs_002", "STATUS", "状态代码集", "common", "启用/禁用", "active", 2, now, now)
				return r
			},
			wantCount: 2,
			wantFirst: "cs_001",
			wantCat:   "common",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer mock.Close()

			mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, code, name, category, description, status, value_count, created_at, updated_at FROM standard_codes ORDER BY created_at DESC`)).
				WillReturnRows(tt.rows(mock))

			svc := &Service{db: mock}
			req := httptest.NewRequest(http.MethodGet, "/api/v1/standard/codes", nil)
			w := httptest.NewRecorder()
			svc.HandleListCodeSets(w, req)

			resp := w.Result()
			var ar apiResponse
			if err := json.NewDecoder(resp.Body).Decode(&ar); err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()

			if ar.Code != 0 {
				t.Fatalf("expected code 0, got %d: %s", ar.Code, ar.Message)
			}

			type codeSetRow struct {
				ID          string    `json:"id"`
				Code        string    `json:"code"`
				Name        string    `json:"name"`
				Category    string    `json:"category"`
				Description string    `json:"description"`
				Status      string    `json:"status"`
				ValueCount  int       `json:"valueCount"`
				CreatedAt   time.Time `json:"createdAt"`
				UpdatedAt   time.Time `json:"updatedAt"`
			}

			var items []codeSetRow
			if err := json.Unmarshal(ar.Data, &items); err != nil {
				t.Fatal(err)
			}
			if len(items) != tt.wantCount {
				t.Fatalf("expected %d items, got %d", tt.wantCount, len(items))
			}
			if items[0].ID != tt.wantFirst {
				t.Errorf("first item ID = %s, want %s", items[0].ID, tt.wantFirst)
			}
			if items[0].Category != tt.wantCat {
				t.Errorf("category = %s, want %s", items[0].Category, tt.wantCat)
			}
			if items[0].Code == "" {
				t.Error("expected non-empty Code")
			}
			if items[0].Status == "" {
				t.Error("expected non-empty Status")
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}
		})
	}
}
