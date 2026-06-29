package drift

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// ColumnInfo 是 Drift 表字段发现结果的归一化结构。
type ColumnInfo struct {
	Name     string `json:"name"`
	DataType string `json:"dataType"`
	Nullable bool   `json:"nullable"`
	IsPK     bool   `json:"isPrimary"`
	Comment  string `json:"comment"`
	Ordinal  int    `json:"ordinal"`
}

// SampleRequest 对应 Drift POST .../tables/{name}/sample。
type SampleRequest struct {
	Limit  int    `json:"limit"`
	Mode   string `json:"mode"`
	Columns []string `json:"columns,omitempty"`
}

// SampleResult 是表采样响应的归一化结构。
type SampleResult struct {
	ConnectionID int64            `json:"connection_id"`
	TableName    string           `json:"table_name"`
	Items        []map[string]any `json:"items"`
	Columns      []map[string]any `json:"columns"`
	RowCount     int              `json:"row_count"`
	Truncated    bool             `json:"truncated"`
}

// ResolveConnectionID 在指定实例上按 conn_name 解析 Drift connection_id。
func (c *Client) ResolveConnectionID(ctx context.Context, inst Instance, connName string) (int64, error) {
	conn, err := c.FindConnectionByName(ctx, inst, connName)
	if err != nil {
		return 0, err
	}
	return conn.ID, nil
}

// ListTables 调用 GET /api/v1/connections/{id}/tables。
func (c *Client) ListTables(ctx context.Context, inst Instance, connectionID int64) ([]string, error) {
	path := fmt.Sprintf("%s/api/v1/connections/%d/tables", inst.Endpoint, connectionID)
	body, status, err := c.authorizedRequest(ctx, inst, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("drift list tables error %d: %s", status, string(body))
	}

	var envelope struct {
		Items  []string `json:"items"`
		Tables []string `json:"tables"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("drift list tables decode failed: %w", err)
	}
	items := envelope.Items
	if len(items) == 0 {
		items = envelope.Tables
	}
	return items, nil
}

// GetTableColumns 调用 GET /api/v1/connections/{id}/tables/{name}/columns。
func (c *Client) GetTableColumns(ctx context.Context, inst Instance, connectionID int64, tableName string) ([]ColumnInfo, error) {
	escaped := url.PathEscape(tableName)
	path := fmt.Sprintf("%s/api/v1/connections/%d/tables/%s/columns", inst.Endpoint, connectionID, escaped)
	body, status, err := c.authorizedRequest(ctx, inst, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("drift list columns error %d: %s", status, string(body))
	}

	var envelope struct {
		Items   []json.RawMessage `json:"items"`
		Columns []json.RawMessage `json:"columns"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("drift list columns decode failed: %w", err)
	}
	raw := envelope.Items
	if len(raw) == 0 {
		raw = envelope.Columns
	}
	out := make([]ColumnInfo, 0, len(raw))
	for i, item := range raw {
		col, err := parseDriftColumn(item, i+1)
		if err != nil {
			return nil, err
		}
		out = append(out, col)
	}
	return out, nil
}

// SampleTable 调用 POST /api/v1/connections/{id}/tables/{name}/sample。
func (c *Client) SampleTable(ctx context.Context, inst Instance, connectionID int64, tableName string, req SampleRequest) (SampleResult, error) {
	var result SampleResult
	if req.Limit <= 0 {
		req.Limit = 50
	}
	if req.Mode == "" {
		req.Mode = "first_rows"
	}
	escaped := url.PathEscape(tableName)
	path := fmt.Sprintf("%s/api/v1/connections/%d/tables/%s/sample", inst.Endpoint, connectionID, escaped)
	payload, err := json.Marshal(req)
	if err != nil {
		return result, err
	}
	body, status, err := c.authorizedRequest(ctx, inst, http.MethodPost, path, payload)
	if err != nil {
		return result, err
	}
	if status != http.StatusOK {
		return result, fmt.Errorf("drift sample table error %d: %s", status, string(body))
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return result, fmt.Errorf("drift sample decode failed: %w", err)
	}
	if result.TableName == "" {
		result.TableName = tableName
	}
	result.ConnectionID = connectionID
	return result, nil
}

func parseDriftColumn(raw json.RawMessage, ordinal int) (ColumnInfo, error) {
	var generic map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return ColumnInfo{}, err
	}
	col := ColumnInfo{Ordinal: ordinal}
	col.Name = firstString(generic, "Name", "name", "column_name", "columnName")
	col.DataType = firstString(generic, "Type", "type", "data_type", "dataType", "column_type")
	col.Comment = firstString(generic, "Comment", "comment")
	if v, ok := generic["Nullable"].(bool); ok {
		col.Nullable = v
	} else if s := strings.ToLower(firstString(generic, "Nullable", "nullable", "is_nullable")); s == "yes" || s == "true" {
		col.Nullable = true
	}
	key := strings.ToUpper(firstString(generic, "IsPK", "isPK", "is_pk", "column_key", "ColumnKey"))
	col.IsPK = key == "PRI" || key == "TRUE" || key == "1"
	return col, nil
}

func firstString(values map[string]any, keys ...string) string {
	for _, key := range keys {
		if v, ok := values[key]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
	}
	return ""
}

func (c *Client) authorizedRequest(ctx context.Context, inst Instance, method, url string, body []byte) ([]byte, int, error) {
	authToken := inst.Token
	if c.broker != nil {
		token, expiresAt, err := c.broker.Sign(ctx, "drift", "drift:execute")
		if err != nil {
			return nil, 0, fmt.Errorf("drift token broker sign failed: %w", err)
		}
		authToken = token
		c.logger.Info("drift authorized request using broker token", "expires_at", expiresAt)
	}
	if authToken == "" {
		return nil, 0, fmt.Errorf("drift instance %s token not configured", inst.ID)
	}
	var reader io.Reader
	if len(body) > 0 {
		reader = strings.NewReader(string(body))
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return nil, 0, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+authToken)
	if len(body) > 0 {
		httpReq.Header.Set("Content-Type", "application/json")
	}

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, 0, fmt.Errorf("drift request failed: %w", err)
	}
	defer httpResp.Body.Close()
	respBody, _ := io.ReadAll(httpResp.Body)
	return respBody, httpResp.StatusCode, nil
}
