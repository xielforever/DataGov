// Package drift 提供 DataGov 向 Drift 数据面注册数据库连接的 HTTP 客户端。
//
// 联邦模型（docs/data_proxy/plan_drift_federation.md）：Drift 按环境/地域独立部署，
// 每实例独立存储。本客户端是纯 HTTP 层——不连 DB、不持有实例列表；
// 方法接收 Instance 值（含 endpoint+token），由服务层从 drift_instances 表解析后传入。
//
// Drift 连接创建契约见 docs/data_proxy/CONTRACT.md §6：
//   - POST /api/v1/connections，protected 组，需 Bearer drift_... + scope connections:write
//   - 请求体即 model.Connection：无 credential_source 字段（Drift 自动派生），
//     password 与 secret_ref 互斥
//   - 成功 201，响应不回显 password/secret_ref 明文
package drift

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ErrConnectionNotFound 表示在 Drift 连接列表中未找到按 name 定位的连接。
// 通常意味着该数据源尚未成功注册到该 Drift 实例（CONTRACT.md §5 step 2）。
var ErrConnectionNotFound = errors.New("drift connection not found by name")

// 握手（自动纳管）分类哨兵 error。server 层据此给出可操作的中文提示。
// 设计意图（docs/data_proxy/plan_drift_federation.md §自动纳管）：每种失败都告诉用户下一步
// （加 CIDR / 改 secret / 启用联邦 / 在 Drift 声明 DataGov 等），而非裸错误。
var (
	// ErrDriftUnreachable 网络层失败/超时：Drift 不可达。
	ErrDriftUnreachable = errors.New("drift unreachable")
	// ErrFederationDisabled Drift 未启用联邦（503 FEDERATION_DISABLED）。
	ErrFederationDisabled = errors.New("drift federation disabled")
	// ErrDatagovNotDeclared Drift 侧未配置该 DataGov（404，需先 trusted-datagov 添加）。
	ErrDatagovNotDeclared = errors.New("datagov not declared in drift trusted list")
	// ErrSecretMismatch 握手密钥不匹配（401）。
	ErrSecretMismatch = errors.New("drift handshake secret mismatch")
	// ErrIPNotAllowed 本 DataGov 出口 IP 不在 Drift 白名单（403 含 IP）。
	ErrIPNotAllowed = errors.New("datagov ip not allowed by drift")
	// ErrInstanceRevoked 该实例已被 Drift 吊销（403 含 revoked）。
	ErrInstanceRevoked = errors.New("drift instance revoked")
	// ErrHandshakeRateLimited 握手过于频繁（429）。
	ErrHandshakeRateLimited = errors.New("drift handshake rate limited")
)

// Client 是 Drift 数据面的 HTTP 客户端（纯 HTTP 层，联邦多实例）。
// 不持有实例列表与凭据；每个方法调用时由服务层传入具体 Instance（endpoint+token）。
type Client struct {
	httpClient *http.Client
	logger     *slog.Logger
}

// NewClient 构造无状态 HTTP 客户端。实例身份（endpoint+token）在每次方法调用时通过 Instance 传入。
func NewClient(logger *slog.Logger) *Client {
	if logger == nil {
		logger = slog.Default()
	}
	return &Client{
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		logger: logger,
	}
}

// normalizeAddress 去尾斜杠，空串原样返回（bootstrap 灌默认实例时用）。
func normalizeAddress(addr string) string {
	return strings.TrimRight(strings.TrimSpace(addr), "/")
}

// CreateConnectionRequest 对齐 Drift model.Connection（drift/internal/model/connection.go:28-45）。
//
// 重要：不含 credential_source 字段（Drift 不接受客户端传入，自动派生）。
// Password 与 SecretRef 互斥：Vault 模式只填 SecretRef，遗留模式只填 Password。
type CreateConnectionRequest struct {
	Name              string `json:"name"`
	DBType            string `json:"db_type"`
	Host              string `json:"host"`
	Port              int    `json:"port"`
	Username          string `json:"username"`
	Password          string `json:"password,omitempty"`      // 遗留模式填，Vault 模式留空
	SecretRef         string `json:"secret_ref,omitempty"`    // Vault 模式填: vault:secret/data/datagov/{dsID}#password
	DatabaseName      string `json:"database_name,omitempty"`
	Project           string `json:"project,omitempty"`
	CredentialPurpose string `json:"credential_purpose,omitempty"`
}

// ConnectionResponse 是 Drift 连接创建成功的响应体（经 MaskSecrets，不含明文）。
type ConnectionResponse struct {
	ID                  int64  `json:"id"`
	Name                string `json:"name"`
	Project             string `json:"project"`
	DBType              string `json:"db_type"`
	Host                string `json:"host"`
	Port                int    `json:"port"`
	Username            string `json:"username"`
	CredentialPurpose   string `json:"credential_purpose"`
	CredentialSource    string `json:"credential_source,omitempty"` // 派生展示字段
	SecretRefConfigured bool   `json:"secret_ref_configured,omitempty"`
	DatabaseName        string `json:"database_name"`
}

// HandshakeRequest 是 DataGov 向 Drift 发起联邦握手的请求体。
// 对应 Drift 公开端点 POST /api/v1/federation/handshake（无 Bearer）。
type HandshakeRequest struct {
	DatagovID       string `json:"datagov_id"`        // 本 DataGov 在 Drift trusted_datagov 中的 id
	DatagovEndpoint string `json:"datagov_endpoint"`  // 本 DataGov 回址（Drift 反向调用控制面用）
	HandshakeSecret string `json:"handshake_secret"`  // 双方约定密钥
}

// RegisterConnection 调用指定实例的 POST /api/v1/connections 注册连接，成功返回 201 响应。
func (c *Client) RegisterConnection(ctx context.Context, inst Instance, req CreateConnectionRequest) (ConnectionResponse, error) {
	var resp ConnectionResponse
	if inst.Token == "" {
		return resp, fmt.Errorf("drift instance %s token not configured", inst.ID)
	}
	body, err := json.Marshal(req)
	if err != nil {
		return resp, err
	}

	url := inst.Endpoint + "/api/v1/connections"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return resp, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+inst.Token)
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return resp, fmt.Errorf("drift register connection failed: %w", err)
	}
	defer httpResp.Body.Close()

	respBody, _ := io.ReadAll(httpResp.Body)
	if httpResp.StatusCode == http.StatusCreated {
		if err := json.Unmarshal(respBody, &resp); err != nil {
			return resp, fmt.Errorf("drift response decode failed: %w", err)
		}
		return resp, nil
	}

	// 鉴权/scope 失败等：返回带状态码的错误，便于上层降级判断。
	return resp, fmt.Errorf("drift register connection error %d: %s", httpResp.StatusCode, string(respBody))
}

// FindConnectionByName 按 name 在指定实例的连接列表中定位连接。
// 联邦下连接不跨实例共享，必须在具体实例内查找（datasource.go 用绑定实例调用）。
func (c *Client) FindConnectionByName(ctx context.Context, inst Instance, name string) (ConnectionResponse, error) {
	var resp ConnectionResponse
	items, err := c.ListConnections(ctx, inst)
	if err != nil {
		return resp, err
	}
	for _, item := range items {
		if item.Name == name {
			return item, nil
		}
	}
	return resp, ErrConnectionNotFound
}

// ListConnections 调用指定实例的 GET /api/v1/connections，返回当前 actor 可见的连接列表。
func (c *Client) ListConnections(ctx context.Context, inst Instance) ([]ConnectionResponse, error) {
	if inst.Token == "" {
		return nil, fmt.Errorf("drift instance %s token not configured", inst.ID)
	}
	url := inst.Endpoint + "/api/v1/connections"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+inst.Token)

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("drift list connections failed: %w", err)
	}
	defer httpResp.Body.Close()

	respBody, _ := io.ReadAll(httpResp.Body)
	if httpResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("drift list connections error %d: %s", httpResp.StatusCode, string(respBody))
	}

	var envelope struct {
		Items []ConnectionResponse `json:"items"`
	}
	if err := json.Unmarshal(respBody, &envelope); err != nil {
		return nil, fmt.Errorf("drift list connections decode failed: %w", err)
	}
	return envelope.Items, nil
}

// TestConnection 调用指定实例的 POST /api/v1/connections/:id/test（需 connections:read scope）。
// 成功返回 nil；Drift 侧 ping 失败或鉴权失败返回 error。
func (c *Client) TestConnection(ctx context.Context, inst Instance, connID int64) error {
	if inst.Token == "" {
		return fmt.Errorf("drift instance %s token not configured", inst.ID)
	}
	url := fmt.Sprintf("%s/api/v1/connections/%d/test", inst.Endpoint, connID)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return err
	}
	httpReq.Header.Set("Authorization", "Bearer "+inst.Token)

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("drift test connection failed: %w", err)
	}
	defer httpResp.Body.Close()

	respBody, _ := io.ReadAll(httpResp.Body)
	if httpResp.StatusCode == http.StatusOK {
		return nil
	}
	return fmt.Errorf("drift test connection error %d: %s", httpResp.StatusCode, string(respBody))
}

// DeleteConnectionByName 删除指定实例中按 name 定位的连接。
// 联邦下连接不跨实例共享，需在具体实例内删除（与 FindConnectionByName 一致）。
// 幂等：连接不存在（FindConnectionByName 返回 ErrConnectionNotFound，或 DELETE 返 404）视为已删除，返回 nil。
// 其他错误（鉴权/scope/网络）以 error 返回，交调用方记日志——best-effort，由调用方决定是否阻断。
func (c *Client) DeleteConnectionByName(ctx context.Context, inst Instance, name string) error {
	conn, err := c.FindConnectionByName(ctx, inst, name)
	if err != nil {
		if errors.Is(err, ErrConnectionNotFound) {
			return nil // 已不存在，幂等成功
		}
		return err // 解析失败（ListConnections 出错/鉴权失败等），交调用方记日志
	}
	url := fmt.Sprintf("%s/api/v1/connections/%d", inst.Endpoint, conn.ID)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodDelete, url, nil)
	if err != nil {
		return err
	}
	httpReq.Header.Set("Authorization", "Bearer "+inst.Token)

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("drift delete connection failed: %w", err)
	}
	defer httpResp.Body.Close()

	// 200 成功；404 视为已删除（并发/重复解绑），均幂等返回 nil。
	if httpResp.StatusCode == http.StatusOK || httpResp.StatusCode == http.StatusNotFound {
		return nil
	}
	respBody, _ := io.ReadAll(httpResp.Body)
	return fmt.Errorf("drift delete connection error %d: %s", httpResp.StatusCode, string(respBody))
}

// DriftHealth 是 Drift 数据面 /health 探活的精简结果。
type DriftHealth struct {
	Status  string `json:"status"`  // ok / UP / DEGRADED / DOWN
	Version string `json:"version"` // Drift 版本（未注入 ldflags 时为 "dev"）
}

// NodeHealth 是单个 Drift 实例的探活结果（HealthAll 用）。
type NodeHealth struct {
	InstanceID string            `json:"instanceId"`
	Endpoint   string            `json:"endpoint"`
	Tags       map[string]string `json:"tags"`
	Reachable  bool              `json:"reachable"`
	Status     string            `json:"status"` // ok/UP/...；不可达时为 "unreachable"
	Version    string            `json:"version"`
	Error      string            `json:"error"` // 不可达时的错误说明
}

// Health 调指定实例的 GET /health（无需 token），轻量探活。
func (c *Client) Health(ctx context.Context, inst Instance) (DriftHealth, error) {
	return c.probeHealth(ctx, inst.Endpoint)
}

// HealthAll 并发探活给定实例列表，返回每个实例的 NodeHealth。
// 用于 drift-status 的实例级聚合视图。单实例探活失败不影响其他实例的结果。
// 调用方（服务层）负责从 drift_instances 表解析出实例列表传入。
func (c *Client) HealthAll(ctx context.Context, instances []Instance) []NodeHealth {
	results := make([]NodeHealth, len(instances))
	var wg sync.WaitGroup
	for i, inst := range instances {
		wg.Add(1)
		go func(idx int, in Instance) {
			defer wg.Done()
			results[idx] = c.probeInstanceHealth(ctx, in)
		}(i, inst)
	}
	wg.Wait()
	return results
}

// probeInstanceHealth 探活单个实例，把结果（含错误）封装为 NodeHealth。
func (c *Client) probeInstanceHealth(ctx context.Context, inst Instance) NodeHealth {
	nh := NodeHealth{InstanceID: inst.ID, Endpoint: inst.Endpoint, Tags: inst.Tags, Status: "unreachable"}
	h, err := c.probeHealth(ctx, inst.Endpoint)
	if err != nil {
		nh.Error = err.Error()
		return nh
	}
	nh.Reachable = true
	nh.Status = h.Status
	nh.Version = h.Version
	return nh
}

// probeHealth 调指定地址的 GET /health（无需 token）。
func (c *Client) probeHealth(ctx context.Context, address string) (DriftHealth, error) {
	var health DriftHealth
	url := address + "/health"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return health, err
	}

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return health, fmt.Errorf("drift health check failed: %w", err)
	}
	defer httpResp.Body.Close()

	respBody, _ := io.ReadAll(httpResp.Body)
	if httpResp.StatusCode != http.StatusOK {
		return health, fmt.Errorf("drift health error %d: %s", httpResp.StatusCode, string(respBody))
	}
	// /health 返回 {status, ...}；status 缺失时按 UP 处理（200 即视为存活）。
	var parsed struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(respBody, &parsed); err == nil {
		health.Status = parsed.Status
		health.Version = parsed.Version
	}
	if health.Status == "" {
		health.Status = "UP"
	}
	return health, nil
}

// SupportedDbTypeInfo 是 Drift 实例声明其支持的数据源类型。
// DataGov 前端据此动态渲染类型选择列表，不再硬编码。
type SupportedDbTypeInfo struct {
	Type        string `json:"type"`        // 类型标识（DataGov 存储用），如 "MySQL"
	DbType      string `json:"dbType"`      // Drift 连接注册用的 db_type，如 "mysql"
	DisplayName string `json:"displayName"` // 前端展示名，如 "MySQL"
	Category    string `json:"category"`    // 分类：关系型 / 大数据 / NoSQL / OLAP ...
	DefaultPort int    `json:"defaultPort"` // 默认端口
	Registrable bool   `json:"registrable"` // 当前是否实际可注册连接（true=已接入，false=待接入）
}

// ListSupportedDbTypes 调用指定实例的 GET /api/v1/system/supported-db-types，
// 返回该 Drift 实例当前支持的所有数据源连接器类型。
// Drift 实际响应格式：{"db_types":[...],"request_id":"..."}，
// 每个 db_type 含 type(如"mysql")、label(如"MySQL")、description、roles、workflows。
func (c *Client) ListSupportedDbTypes(ctx context.Context, inst Instance) ([]SupportedDbTypeInfo, error) {
	body, status, err := c.authorizedRequest(ctx, inst, http.MethodGet, inst.Endpoint+"/api/v1/system/supported-db-types", nil)
	if err != nil {
		return nil, fmt.Errorf("drift list supported db types failed: %w", err)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("drift list supported db types error %d: %s", status, string(body))
	}
	var raw struct {
		DBTypes []struct {
			Type        string   `json:"type"`
			Label       string   `json:"label"`
			Description string   `json:"description"`
			Roles       []string `json:"roles"`
			Workflows   []string `json:"workflows"`
		} `json:"db_types"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("drift list supported db types decode failed: %w", err)
	}
	items := make([]SupportedDbTypeInfo, 0, len(raw.DBTypes))
	for _, dbt := range raw.DBTypes {
		items = append(items, enrichSupportedDbType(dbt.Type, dbt.Label))
	}
	return items, nil
}

// enrichSupportedDbType 将 Drift 返回的原始类型信息映射为 DataGov 的 SupportedDbTypeInfo。
// Drift 只提供 type/label，DataGov 补充 category/defaultPort/displayName。
func enrichSupportedDbType(driftType, label string) SupportedDbTypeInfo {
	typeName := normalizeDriftType(driftType)
	cat, port := lookupTypeMeta(driftType)
	return SupportedDbTypeInfo{
		Type:        typeName,
		DbType:      driftType,
		DisplayName: label,
		Category:    cat,
		DefaultPort: port,
		Registrable: true,
	}
}

// normalizeDriftType 将 Drift 的 db_type 转为 DataGov 前端展示用的类型标识。
// 如 "mysql" -> "MySQL"，"huawei_obs" -> "华为云 OBS"。
func normalizeDriftType(driftType string) string {
	typeMap := map[string]string{
		"mysql":         "MySQL",
		"postgresql":    "PostgreSQL",
		"mongodb":       "MongoDB",
		"elasticsearch": "Elasticsearch",
		"clickhouse":    "ClickHouse",
		"huawei_obs":    "华为云 OBS",
		"hana":          "SAP HANA",
	}
	if v, ok := typeMap[driftType]; ok {
		return v
	}
	// 默认：下划线变空格，各单词首字母大写
	parts := strings.Split(driftType, "_")
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

// typeMeta 记录 Drift 类型的元数据（category + defaultPort）。
type typeMeta struct {
	Category    string
	DefaultPort int
}

var knownTypeMeta = map[string]typeMeta{
	"mysql":         {"关系型", 3306},
	"postgresql":    {"关系型", 5432},
	"oracle":        {"关系型", 1521},
	"hive":          {"大数据", 10000},
	"kafka":         {"消息队列", 9092},
	"clickhouse":    {"OLAP", 8123},
	"mongodb":       {"NoSQL", 27017},
	"redis":         {"NoSQL", 6379},
	"elasticsearch": {"搜索引擎", 9200},
	"doris":         {"OLAP", 9030},
}

func lookupTypeMeta(driftType string) (string, int) {
	if m, ok := knownTypeMeta[driftType]; ok {
		return m.Category, m.DefaultPort
	}
	return "其他", 0
}

// HandshakeResult 是 Drift 联邦握手成功（200）的响应体。
// Token 是新签发的 Bearer token（敏感：调用方负责落库，不打日志、不回显前端）。
type HandshakeResult struct {
	Status           string   `json:"status"`            // "ok"
	Token            string   `json:"token"`             // drift_<base64>
	ServiceAccountID string   `json:"service_account_id"` // sa_xxx
	Role             string   `json:"role"`              // 如 datagov_service
	Capabilities     []string `json:"capabilities"`      // 该 token 授予的能力集
}

// Handshake 调用指定 endpoint 的 POST /api/v1/federation/handshake（公开端点，无 Bearer）。
// 用于 DataGov「添加 Drift 实例」时自动从 Drift 获取 token 并纳管，替代手动搬运 token。
//
// 参数：
//   - endpoint: Drift 实例地址（如 http://10.40.64.10:8090），方法内 normalizeAddress
//   - datagovID: 本 DataGov 在 Drift trusted_datagov 中的 id（如 datagov-cn1）
//   - datagovEndpoint: 本 DataGov 的回址（Drift 反向调用本控制面用），由 server 层从 cfg 推导
//   - secret: 双方约定的 handshake_secret
//
// 错误分类成哨兵 error（ErrDriftUnreachable/ErrSecretMismatch/...），供 server 层给出可操作中文提示。
// token 全程不进入日志。
func (c *Client) Handshake(ctx context.Context, endpoint, datagovID, datagovEndpoint, secret string) (*HandshakeResult, error) {
	normalized := normalizeAddress(endpoint)
	if normalized == "" {
		c.logger.Warn("drift handshake rejected: empty endpoint", "datagov_id", datagovID)
		return nil, fmt.Errorf("%w: empty endpoint", ErrDriftUnreachable)
	}

	// 记录握手发起（不含 secret/token）。运维据此把后续的成功/失败与发起者关联。
	c.logger.Info("drift handshake attempting",
		"endpoint", normalized,
		"datagov_id", datagovID,
		"datagov_endpoint", datagovEndpoint)

	body, err := json.Marshal(HandshakeRequest{
		DatagovID:       datagovID,
		DatagovEndpoint: datagovEndpoint,
		HandshakeSecret: secret,
	})
	if err != nil {
		return nil, err
	}

	url := normalized + "/api/v1/federation/handshake"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		// 网络层失败（连接拒绝、DNS、超时）统一归 ErrDriftUnreachable，wrap 原始 err 保留诊断。
		c.logger.Warn("drift handshake unreachable",
			"endpoint", normalized,
			"datagov_id", datagovID,
			"error", err)
		return nil, fmt.Errorf("%w: %v", ErrDriftUnreachable, err)
	}
	defer httpResp.Body.Close()

	respBody, _ := io.ReadAll(httpResp.Body)
	if httpResp.StatusCode == http.StatusOK {
		var result HandshakeResult
		if err := json.Unmarshal(respBody, &result); err != nil {
			c.logger.Warn("drift handshake response decode failed",
				"endpoint", normalized, "datagov_id", datagovID, "error", err)
			return nil, fmt.Errorf("drift handshake decode failed: %w", err)
		}
		if result.Token == "" {
			c.logger.Warn("drift handshake returned empty token",
				"endpoint", normalized, "datagov_id", datagovID,
				"status_code", httpResp.StatusCode)
			return nil, fmt.Errorf("drift handshake returned empty token")
		}
		// 成功：Info 级别记 endpoint/datagov_id/role/service_account_id/capabilities 数量。
		// 不打 token（敏感）。
		c.logger.Info("drift handshake ok",
			"endpoint", normalized,
			"datagov_id", datagovID,
			"role", result.Role,
			"service_account_id", result.ServiceAccountID,
			"capabilities", len(result.Capabilities))
		return &result, nil
	}

	// 失败：按状态码 + body 关键词映射到可操作哨兵。
	// 记 Warn（含 status_code + 哨兵语义，不含 secret/token；body 可能含 IP 提示，截断保留便于诊断）。
	bodySnippet := string(respBody)
	if len(bodySnippet) > 200 {
		bodySnippet = bodySnippet[:200]
	}
	classified := classifyHandshakeError(httpResp.StatusCode, string(respBody))
	c.logger.Warn("drift handshake failed",
		"endpoint", normalized,
		"datagov_id", datagovID,
		"status_code", httpResp.StatusCode,
		"error", classified.Error(),
		"body", bodySnippet)
	return nil, classified
}

// classifyHandshakeError 把 Drift 握手失败响应映射成哨兵 error。
// body 关键词判断用于区分同状态码的不同语义（403 同时表示 IP 不允许 / 已吊销）。
func classifyHandshakeError(status int, body string) error {
	lower := strings.ToLower(body)
	switch status {
	case http.StatusServiceUnavailable:
		// 503 FEDERATION_DISABLED
		if strings.Contains(lower, "federation_disabled") || strings.Contains(lower, "federation") {
			return fmt.Errorf("%w: %s", ErrFederationDisabled, body)
		}
	case http.StatusNotFound:
		// 404 NOT_FOUND：Drift 侧未配置该 DataGov
		return fmt.Errorf("%w: %s", ErrDatagovNotDeclared, body)
	case http.StatusUnauthorized:
		// 401：握手密钥不匹配
		return fmt.Errorf("%w: %s", ErrSecretMismatch, body)
	case http.StatusForbidden:
		// 403：IP 不在白名单 / 已吊销，靠 body 关键词区分
		if strings.Contains(lower, "revoked") {
			return fmt.Errorf("%w: %s", ErrInstanceRevoked, body)
		}
		return fmt.Errorf("%w: %s", ErrIPNotAllowed, body)
	case http.StatusTooManyRequests:
		// 429：握手过于频繁
		return fmt.Errorf("%w: %s", ErrHandshakeRateLimited, body)
	}
	// 其他未知状态码：保留原始信息便于诊断。
	return fmt.Errorf("drift handshake error %d: %s", status, body)
}
