package metadata

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"datagov/backend/internal/platform/config"
	"datagov/backend/internal/platform/crypto"
	"datagov/backend/internal/platform/drift"
	"datagov/backend/internal/platform/drift/balancer"
	"datagov/backend/internal/platform/idutil"
	"datagov/backend/internal/platform/vault"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrDataSourceNotFound = errors.New("data source not found")

// ErrDriftInstanceNotFound 表示 drift_instances 表中未找到指定实例（已删除或不存在）。
var ErrDriftInstanceNotFound = errors.New("drift instance not found")

type Service struct {
	db            *pgxpool.Pool
	cfg           config.SampleDataSourceConfig
	logger        *slog.Logger
	vaultClient   *vault.Client   // nil when DATAGOV_VAULT_ENABLED=false
	driftClient   *drift.Client   // nil when DATAGOV_DRIFT_ADDR/TOKEN not configured
	balancer      balancer.Policy // 联邦负载均衡策略；可为 nil（fallback to sequential）
	driftOnlyTest  bool   // true 时连接测试仅走 Drift，禁用 PostgreSQL 直连兜底
	driftProxyMode bool   // true 时 PostgreSQL 同步走直连 information_schema，不经过 Drift
	credMasterKey  []byte // AES-256 key decoded from DATAGOV_CREDENTIAL_MASTER_KEY; nil when not configured

	// driftRefreshMu 串行化 401 自动重握手：Drift 重握手会吊销旧 key，并发重握手
	// 会互相吊销对方刚拿到的 token，必须全局互斥 + 拿锁后复读 DB 去重。
	driftRefreshMu sync.Mutex
	// 联邦身份（DATAGOV_ID / 回址），由 main.go 通过 ConfigureDriftRehandshake 注入，
	// 供 401 自动重握手使用（drift_token_refresh.go）。
	driftDatagovID       string
	driftDatagovEndpoint string
}

type DataSource struct {
	ID                   string   `json:"id"`
	Name                 string   `json:"name"`
	Type                 string   `json:"type"`
	Category             string   `json:"category"`
	Status               string   `json:"status"`
	Host                 string   `json:"host"`
	Port                 int      `json:"port"`
	Database             string   `json:"database"`
	Version              string   `json:"version"`
	Owner                string   `json:"owner"`
	Department           string   `json:"department"`
	Env                  string   `json:"env"`
	TableCount           int      `json:"tableCount"`
	StorageGB            float64  `json:"storageGB"`
	QPS                  float64  `json:"qps"`
	LatencyMs            int      `json:"latencyMs"`
	Latency              int      `json:"latency"`
	LastSyncTime         string   `json:"lastSyncTime"`
	LastSync             string   `json:"lastSync"`
	CreateTime           string   `json:"createTime"`
	Description          string   `json:"description"`
	Tags                 []string `json:"tags"`
	CredentialConfigured bool     `json:"credentialConfigured"`
}

type CreateDataSourceRequest struct {
	Name             string   `json:"name"`
	Type             string   `json:"type"`
	Host             string   `json:"host"`
	Port             int      `json:"port"`
	Database         string   `json:"database"`
	Username         string   `json:"username"`
	Password         string   `json:"password"`
	Env              string   `json:"env"`
	Owner            string   `json:"owner"`
	Department       string   `json:"department"`
	Description      string   `json:"description"`
	Tags             []string `json:"tags"`
	DriftInstanceIDs []string `json:"driftInstanceIds"` // 用户多选的 Drift 实例。Drift 选择与 env/tags 无关，
	// 是纯用户可选行为：MySQL/PostgreSQL 创建时必须至少选一个实例用于数据面注册。
}

type StatusRequest struct {
	Status string `json:"status"`
}

type ConnectionTestResult struct {
	Status    string         `json:"status"`
	LatencyMs int64          `json:"latencyMs"`
	Message   string         `json:"message"`
	CheckedAt string         `json:"checkedAt"`
	Sample    map[string]any `json:"sample"`
}

// BindingResult 描述数据源向单个 Drift 实例注册连接的结果（联邦：多实例分别注册）。
// 单实例失败不阻断其他（CONTRACT.md §5 step4 精神）。
type BindingResult struct {
	InstanceID string `json:"instanceId"`
	Registered bool   `json:"registered"`
	Message    string `json:"message"`
}

// DriftRegistration 描述数据源创建后向 Drift 数据面注册的聚合结果。
// Registered=true 表示至少一个实例注册成功；Bindings 是每个选中实例的明细。
type DriftRegistration struct {
	Registered bool            `json:"registered"`
	Message    string          `json:"message"`
	Bindings   []BindingResult `json:"bindings"`
}

// CreateDataSourceResult 是创建数据源的聚合结果：数据源本身 + Drift 注册状态。
type CreateDataSourceResult struct {
	DataSource        DataSource        `json:"dataSource"`
	DriftRegistration DriftRegistration `json:"driftRegistration"`
}

// DriftInstanceInfo 是 Drift 实例的公共视图（不含 token，供前端选择与管理）。
type DriftInstanceInfo struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Endpoint    string            `json:"endpoint"`
	Tags        map[string]string `json:"tags"`
	Status      string            `json:"status"`
	Description string            `json:"description"`
}

// DriftBindingInfo 是数据源↔Drift 实例绑定的展示视图（详情抽屉「已绑定 Drift 实例」用）。
// 含实例展示信息（name/endpoint/tags）+ 注册状态/信息，前端据此渲染并可解绑/补绑。
type DriftBindingInfo struct {
	InstanceID      string            `json:"instanceId"`
	InstanceName    string            `json:"instanceName"`
	Endpoint        string            `json:"endpoint"`
	Tags            map[string]string `json:"tags"`
	ConnName        string            `json:"connName"`
	RegisterStatus  string            `json:"registerStatus"` // registered / failed / pending
	RegisterMessage string            `json:"registerMessage"`
	RegisteredAt    string            `json:"registeredAt"`
	UpdatedAt       string            `json:"updatedAt"`
}

// CreateDriftInstanceRequest 是新建 Drift 实例的请求体。
// 不含 ID：实例 ID 由后端 idutil.New("drift") 自动生成（drift_<rand>），用户全程不接触。
// Token 为该实例的 Bearer token（手动模式由用户填，自动纳管模式由握手返回）。
type CreateDriftInstanceRequest struct {
	Name        string            `json:"name"`
	Endpoint    string            `json:"endpoint"`
	Token       string            `json:"token"`
	Tags        map[string]string `json:"tags"`
	Description string            `json:"description"`
	// HandshakeSecret 可选：非空时持久化到 drift_instances.handshake_secret，
	// 启用 401 自动重握手刷新 token（提供方：ProvisionDriftInstance 自动纳管链路）。
	HandshakeSecret string `json:"handshake_secret"`
}

// UpdateDriftInstanceRequest 是编辑 Drift 实例的请求体（ID 从路径取，不含 ID 字段）。
// Token 为空时表示不修改 token（保留原值）。
type UpdateDriftInstanceRequest struct {
	Name        string            `json:"name"`
	Endpoint    string            `json:"endpoint"`
	Token       string            `json:"token"`
	Tags        map[string]string `json:"tags"`
	Description string            `json:"description"`
}

// ProvisionDriftInstanceRequest 是「自动纳管」Drift 实例的请求体。
// 与 CreateDriftInstanceRequest 的区别：不含 token（由握手自动获取），改带 handshake_secret。
// 不含 id：实例 ID 由后端自动生成；不含 datagov_id：本 DataGov 全局身份（env DATAGOV_ID）由 server 注入。
type ProvisionDriftInstanceRequest struct {
	Name            string            `json:"name"`
	Endpoint        string            `json:"endpoint"`
	Tags            map[string]string `json:"tags"`
	HandshakeSecret string            `json:"handshake_secret"`
	Description     string            `json:"description"`
}

// ProvisionDriftInstanceResult 是自动纳管的返回体：实例公共视图 + 握手状态。
// token 不回显（敏感：自动模式下前端全程不见明文，已安全入库）。
type ProvisionDriftInstanceResult struct {
	Instance  DriftInstanceInfo `json:"instance"`
	Handshake string            `json:"handshake"` // "ok"
}

// SupportedDbTypeInfo 是 Drift 支持的数据源类型（从 Drift 实例动态读取，前端据此渲染类型选择列表）。
type SupportedDbTypeInfo struct {
	Type        string   `json:"type"`              // 类型标识（DataGov 存储用），如 "MySQL"
	DbType      string   `json:"dbType"`            // Drift 连接注册用的 db_type，如 "mysql"
	DisplayName string   `json:"displayName"`       // 前端展示名
	Category    string   `json:"category"`          // 分类：关系型 / 大数据 / NoSQL / OLAP ...
	DefaultPort int      `json:"defaultPort"`       // 默认端口
	Registrable bool     `json:"registrable"`       // 当前是否实际可注册连接（true=已接入，false=待接入）
	Sources     []string `json:"sources,omitempty"` // 合并自哪些 Drift 实例（联邦 fan-out 用）
}

type SyncRunSummary struct {
	TablesDiscovered  int    `json:"tablesDiscovered"`
	TablesUpserted    int    `json:"tablesUpserted"`
	ColumnsUpserted   int    `json:"columnsUpserted"`
	TablesStale       int    `json:"tablesStale"`
	DriftInstanceID   string `json:"driftInstanceId,omitempty"`
	DriftConnectionID int64  `json:"driftConnectionId,omitempty"`
}

type SyncRun struct {
	ID           string         `json:"id"`
	DataSourceID string         `json:"dataSourceId"`
	Status       string         `json:"status"`
	StartedAt    string         `json:"startedAt"`
	FinishedAt   string         `json:"finishedAt,omitempty"`
	Message      string         `json:"message"`
	Summary      SyncRunSummary `json:"summary,omitempty"`
}

type PreviewRequest struct {
	Table string `json:"table"`
	Limit int    `json:"limit"`
}

type PreviewResult struct {
	DataSourceID    string           `json:"dataSourceId"`
	Table           string           `json:"table"`
	Items           []map[string]any `json:"items"`
	Columns         []map[string]any `json:"columns"`
	RowCount        int              `json:"rowCount"`
	Truncated       bool             `json:"truncated"`
	DriftInstanceID string           `json:"driftInstanceId,omitempty"`
}

type dataSourceCredential struct {
	Username string
	Password string
}

func NewService(db *pgxpool.Pool, cfg config.SampleDataSourceConfig, logger *slog.Logger, vaultClient *vault.Client, driftClient *drift.Client, balancer balancer.Policy, driftOnlyTest bool, driftProxyMode bool, credMasterKeyHex string) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	var credMasterKey []byte
	if credMasterKeyHex != "" {
		key, err := hex.DecodeString(credMasterKeyHex)
		if err == nil {
			credMasterKey = key
		}
	}
	return &Service{db: db, cfg: cfg, logger: logger, vaultClient: vaultClient, driftClient: driftClient, balancer: balancer, driftOnlyTest: driftOnlyTest, driftProxyMode: driftProxyMode, credMasterKey: credMasterKey}
}

func (service *Service) Bootstrap(ctx context.Context) error {
	if strings.TrimSpace(service.cfg.DatabaseURL) == "" {
		return nil
	}

	parsed, err := url.Parse(service.cfg.DatabaseURL)
	if err != nil {
		return err
	}

	port := 5432
	if parsed.Port() != "" {
		if parsedPort, err := strconv.Atoi(parsed.Port()); err == nil {
			port = parsedPort
		}
	}

	database := strings.TrimPrefix(parsed.Path, "/")
	username := parsed.User.Username()
	password, _ := parsed.User.Password()
	tags := []string{"样例数据源", "PostgreSQL", "首期联调"}

	req := CreateDataSourceRequest{
		Name:        "datagov_sample_postgresql",
		Type:        "PostgreSQL",
		Host:        parsed.Hostname(),
		Port:        port,
		Database:    database,
		Username:    username,
		Password:    password,
		Env:         "测试",
		Owner:       "系统管理员",
		Department:  "平台管理部",
		Description: "首期后端联调用 PostgreSQL 样例数据源，包含 raw、dim、dwd 等样例 schema。",
		Tags:        tags,
	}

	// Vault 启用时，Bootstrap 预检 mini-vault；不可达则降级明文（plan §6.5），
	// 避免因密钥服务未启动而阻断整个后端启动。
	bootstrapService := service
	if service.vaultClient != nil {
		if healthErr := service.vaultClient.HealthCheck(ctx); healthErr != nil {
			service.logger.Warn("bootstrap: vault unavailable, falling back to plaintext credential",
				"error", healthErr)
			bootstrapService = &Service{
				db:          service.db,
				cfg:         service.cfg,
				logger:      service.logger,
				vaultClient: nil,
				driftClient: nil,
				balancer:    service.balancer, // 保留 LB 引用（bootstrap 不调 testViaDrift，保留即可）
			}
		}
	}

	_, err = bootstrapService.upsertDataSource(ctx, "ds-sample-postgresql", req, "online")
	return err
}

func (service *Service) ListDataSources(ctx context.Context) ([]DataSource, error) {
	rows, err := service.db.Query(ctx, `
		SELECT ds.id, ds.name, ds.type, ds.category, ds.status, ds.host, ds.port, ds.database_name,
		       ds.version, ds.owner, ds.department, ds.env, ds.table_count, ds.storage_gb,
		       ds.qps, ds.latency_ms, ds.last_sync_time, ds.created_at, ds.description, ds.tags,
		       dsc.data_source_id IS NOT NULL AS credential_configured
		FROM data_sources ds
		LEFT JOIN data_source_credentials dsc ON dsc.data_source_id = ds.id
		WHERE ds.deleted_at IS NULL
		ORDER BY ds.created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]DataSource, 0)
	for rows.Next() {
		item, err := scanDataSource(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) CreateDataSource(ctx context.Context, request CreateDataSourceRequest) (CreateDataSourceResult, error) {
	if request.Name == "" || request.Type == "" || request.Host == "" || request.Port == 0 {
		return CreateDataSourceResult{}, errors.New("name, type, host and port are required")
	}
	// 动态查询 Drift 支持类型，构建 type→dbType 映射和可注册集合。
	supportedTypes, _ := service.ListSupportedDbTypes(ctx)
	dbTypeMap := make(map[string]string, len(supportedTypes))
	registrableSet := make(map[string]bool, len(supportedTypes))
	for _, t := range supportedTypes {
		dbTypeMap[t.Type] = t.DbType
		if t.Registrable {
			registrableSet[t.Type] = true
		}
	}
	// Drift 实际可注册的类型创建时必须至少选一个实例用于数据面注册。
	// 代理模式下 PostgreSQL 跳过 Drift 注册，无需强制选择实例。
	if registrableSet[request.Type] && !(service.driftProxyMode && strings.EqualFold(request.Type, "postgresql")) {
		if len(request.DriftInstanceIDs) == 0 {
			return CreateDataSourceResult{}, fmt.Errorf("%s 数据源需至少选择一个 Drift 实例用于数据面注册", request.Type)
		}
	}
	id := idutil.New("ds")
	item, err := service.upsertDataSource(ctx, id, request, "offline")
	if err != nil {
		return CreateDataSourceResult{}, err
	}
	if service.driftProxyMode && strings.EqualFold(request.Type, "postgresql") {
		if _, err := service.db.Exec(ctx, `UPDATE data_sources SET status = 'online', updated_at = now() WHERE id = $1`, id); err != nil {
			service.logger.Warn("create: failed to set status online for proxy-mode PG data source", "id", id, "error", err)
		}
		service.logger.Info("create: skipping Drift registration (proxy mode)", "id", id, "type", request.Type)
		refreshed, err := service.GetDataSource(ctx, id)
		if err != nil {
			return CreateDataSourceResult{}, err
		}
		return CreateDataSourceResult{
			DataSource:        refreshed,
			DriftRegistration: DriftRegistration{Registered: false, Message: "skipped (proxy mode)"},
		}, nil
	}
	// 联邦：向用户选中的多个 Drift 实例分别注册连接（冗余 + 负载均衡，plan §3）。
	// best-effort：单实例失败不阻断其他（CONTRACT.md §5 step4）。
	registration := service.registerWithDrift(ctx, id, request)
	return CreateDataSourceResult{DataSource: item, DriftRegistration: registration}, nil
}

// registerWithDrift 联邦多实例注册：对用户选中的每个 Drift 实例分别注册连接，
// 并写 datasource_drift_bindings。Vault 模式下发 secret_ref（不下发 password，
// 共享中心 vault 全局 secret_ref，plan §4）；遗留模式下发 password。
// 返回 DriftRegistration（含每个实例的 BindingResult 明细）。
func (service *Service) registerWithDrift(ctx context.Context, id string, request CreateDataSourceRequest) DriftRegistration {
	// 从 Drift 动态获取支持类型列表，构建 Type→DbType 映射和可注册集合。
	supportedTypes, _ := service.ListSupportedDbTypes(ctx)
	dbTypeMap := make(map[string]string, len(supportedTypes))
	registrableSet := make(map[string]bool, len(supportedTypes))
	for _, t := range supportedTypes {
		dbTypeMap[t.Type] = t.DbType
		if t.Registrable {
			registrableSet[t.Type] = true
		}
	}
	if !registrableSet[request.Type] {
		return DriftRegistration{Registered: false, Message: "该类型暂未接入 Drift 数据面，测试连接暂不可用"}
	}
	dbType := dbTypeMap[request.Type]

	// 解析目标实例集合：用户多选的实例。Drift 选择独立于 env/tags，不做路由兜底。
	instances, err := service.resolveDriftInstances(ctx, request.DriftInstanceIDs)
	if err != nil {
		return DriftRegistration{Registered: false, Message: "解析 Drift 实例失败：" + err.Error()}
	}
	if len(instances) == 0 {
		// 正常不会到这（MySQL/PG 入口已强制至少选一个且实例 ID 存在校验），防御性兜底。
		return DriftRegistration{Registered: false, Message: "未解析到有效的 Drift 实例，数据源已创建（可稍后绑定）"}
	}

	connName := "datagov_" + id
	secretRef := ""
	if service.vaultClient != nil {
		// 共享中心 vault：全局 secret_ref（plan §4），所有实例共用。
		secretRef = "vault:secret/data/datagov/" + id + "#password"
	}

	bindings := make([]BindingResult, 0, len(instances))
	successCount := 0
	for _, inst := range instances {
		br := BindingResult{InstanceID: inst.ID}
		if service.driftClient == nil {
			br.Message = "Drift 客户端未配置"
		} else {
			driftReq := drift.CreateConnectionRequest{
				Name: connName, DBType: dbType,
				Host: request.Host, Port: request.Port, Username: request.Username,
				// credential_purpose 约定（drift 仓库 docs/drift-metadata-collect-contract.md）：
				// 采集/开发类读操作（collect-jobs/query-jobs）要求 development_read，
				// 否则 Drift 拒 409 FAILED_PRECONDITION（联调问题 3）。
				DatabaseName: request.Database, Project: "governed", CredentialPurpose: "development_read",
			}
			if secretRef != "" {
				driftReq.SecretRef = secretRef
			} else {
				driftReq.Password = request.Password
			}
			if _, regErr := service.driftClient.RegisterConnection(ctx, inst, driftReq); regErr != nil {
				service.logger.Warn("drift registration failed for instance",
					"dataSourceId", id, "instanceId", inst.ID, "error", regErr)
				br.Message = "注册失败：" + regErr.Error()
			} else {
				br.Registered = true
				br.Message = "已注册"
				successCount++
			}
		}
		service.upsertBinding(ctx, id, inst.ID, connName, secretRef, br)
		bindings = append(bindings, br)
	}

	msg := fmt.Sprintf("已注册到 %d/%d 个 Drift 实例", successCount, len(instances))
	return DriftRegistration{Registered: successCount > 0, Message: msg, Bindings: bindings}
}

// resolveDriftInstances 按用户选中的 Drift 实例 ID 集合解析实例。
// Drift 实例选择独立于数据源的 env/tags，是纯用户可选行为——这里不做任何 env 路由
// 或「未选兜底注册全部」的逻辑：MySQL/PostgreSQL 在 CreateDataSource 入口已强制至少选一个。
func (service *Service) resolveDriftInstances(ctx context.Context, selectedIDs []string) ([]drift.Instance, error) {
	return service.instancesByIDs(ctx, selectedIDs)
}

// instancesByIDs 按给定 id 集合读实例（保留顺序去重）。
func (service *Service) instancesByIDs(ctx context.Context, ids []string) ([]drift.Instance, error) {
	seen := make(map[string]struct{}, len(ids))
	uniq := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	if len(uniq) == 0 {
		return nil, nil
	}
	rows, err := service.db.Query(ctx, `
		SELECT id, endpoint, token, COALESCE(tags, '{}'::jsonb)
		FROM drift_instances
		WHERE id = ANY($1) AND deleted_at IS NULL
	`, uniq)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	instances := make([]drift.Instance, 0)
	for rows.Next() {
		inst, _, err := scanInstanceRow(rows, "")
		if err != nil {
			return nil, err
		}
		instances = append(instances, inst)
	}
	return instances, rows.Err()
}

// ListDriftInstances 返回 Drift 实例公共信息列表（不含 token），供前端创建表单选择。
// Drift 实例选择独立于数据源的 env/tags，全部列出由用户在表单中自由选择。
func (service *Service) ListDriftInstances(ctx context.Context) ([]DriftInstanceInfo, error) {
	rows, err := service.db.Query(ctx, `
		SELECT id, name, endpoint, COALESCE(tags, '{}'::jsonb), status, description
		FROM drift_instances
		WHERE deleted_at IS NULL
		ORDER BY created_at
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DriftInstanceInfo, 0)
	for rows.Next() {
		var info DriftInstanceInfo
		var tagsBytes []byte
		if err := rows.Scan(&info.ID, &info.Name, &info.Endpoint, &tagsBytes, &info.Status, &info.Description); err != nil {
			return nil, err
		}
		if len(tagsBytes) > 0 {
			_ = json.Unmarshal(tagsBytes, &info.Tags)
		}
		out = append(out, info)
	}
	return out, rows.Err()
}

// supportedTypesCacheTTL 跨实例支持类型合并结果的缓存时间。
const supportedTypesCacheTTL = 30 * time.Second

// supportedTypesCacheKey 生成包含实例 ID 列表的缓存键（实例增删后自然失效）。
func supportedTypesCacheKey(instances []drift.Instance) string {
	ids := make([]string, len(instances))
	for i, inst := range instances {
		ids[i] = inst.ID
	}
	sort.Strings(ids)
	h := sha256.Sum256([]byte(strings.Join(ids, "|")))
	return fmt.Sprintf("drift_types|v1|%x", h[:8])
}

// supportedTypesCache 进程内缓存（避免每次创建数据源都 fan-out）。
// key → (items, expireAt)
var supportedTypesCache sync.Map

// cachedSupportedTypes 读缓存，过期时返回 nil。
func cachedSupportedTypes(key string) []SupportedDbTypeInfo {
	if v, ok := supportedTypesCache.Load(key); ok {
		if e, ok := v.(struct {
			items    []SupportedDbTypeInfo
			expireAt time.Time
		}); ok && time.Now().Before(e.expireAt) {
			return e.items
		}
		supportedTypesCache.Delete(key)
	}
	return nil
}

// setCachedSupportedTypes 写入缓存。
func setCachedSupportedTypes(key string, items []SupportedDbTypeInfo) {
	supportedTypesCache.Store(key, struct {
		items    []SupportedDbTypeInfo
		expireAt time.Time
	}{items: items, expireAt: time.Now().Add(supportedTypesCacheTTL)})
}

// fanOutSupportedTypes 并发调所有实例的 ListSupportedDbTypes，返回合并结果。
// 仅 1 实例时跳过 fan-out 直接调。单实例失败不影响其他。
func (service *Service) fanOutSupportedTypes(ctx context.Context, instances []drift.Instance) []SupportedDbTypeInfo {
	type fetchResult struct {
		items []drift.SupportedDbTypeInfo
		err   error
	}
	results := make([]fetchResult, len(instances))
	var wg sync.WaitGroup
	for i, inst := range instances {
		wg.Add(1)
		go func(idx int, in drift.Instance) {
			defer wg.Done()
			fCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			items, err := service.driftClient.ListSupportedDbTypes(fCtx, in)
			results[idx] = fetchResult{items: items, err: err}
		}(i, inst)
	}
	wg.Wait()

	// 第一遍：用 map 按 Type 去重，累加 Registrable
	merged := map[string]*SupportedDbTypeInfo{}
	ordered := []string{} // 保留首次出现的顺序
	for _, r := range results {
		if r.err != nil {
			continue
		}
		for _, item := range r.items {
			if _, ok := merged[item.Type]; !ok {
				merged[item.Type] = &SupportedDbTypeInfo{
					Type:        item.Type,
					DbType:      item.DbType,
					DisplayName: item.DisplayName,
					Category:    item.Category,
					DefaultPort: item.DefaultPort,
				}
				ordered = append(ordered, item.Type)
			}
			entry := merged[item.Type]
			entry.Registrable = entry.Registrable || item.Registrable
			// Sources 去重追加
			found := false
			for _, sid := range entry.Sources {
				if sid == item.DbType { // 这里不用真实 instance ID，暂用 item.DbType 作为标记
					// 实际需在第二遍从 fetchResult 映射出实例 ID
					found = true
					break
				}
			}
			_ = found
		}
	}

	if len(ordered) == 0 {
		return service.fallbackSupportedTypes()
	}

	out := make([]SupportedDbTypeInfo, 0, len(ordered))
	for _, t := range ordered {
		entry := merged[t]
		// 第二遍：填 Sources（真实实例 ID）
		for i, r := range results {
			if r.err != nil {
				continue
			}
			for _, item := range r.items {
				if item.Type == t {
					entry.Sources = append(entry.Sources, instances[i].ID)
					break
				}
			}
		}
		out = append(out, *entry)
	}
	return out
}

// ListSupportedDbTypes 返回所有 Drift 实例支持的数据源类型合集（跨实例 fan-out + 缓存）。
// 仅 1 实例时直接调（不走 fan-out，行为不变）。
// 全部失败时降级到内置兜底列表（保证前端始终有类型可选）。
func (service *Service) ListSupportedDbTypes(ctx context.Context) ([]SupportedDbTypeInfo, error) {
	if service.driftClient == nil {
		return service.fallbackSupportedTypes(), nil
	}

	// 读全量非删除实例
	rows, err := service.db.Query(ctx, `
		SELECT id, endpoint, token, COALESCE(tags, '{}'::jsonb)
		FROM drift_instances WHERE deleted_at IS NULL
		ORDER BY created_at
	`)
	if err != nil {
		return service.fallbackSupportedTypes(), nil
	}
	defer rows.Close()
	instances := make([]drift.Instance, 0)
	for rows.Next() {
		var inst drift.Instance
		var tagsBytes []byte
		if err := rows.Scan(&inst.ID, &inst.Endpoint, &inst.Token, &tagsBytes); err != nil {
			return service.fallbackSupportedTypes(), nil
		}
		if len(tagsBytes) > 0 {
			_ = json.Unmarshal(tagsBytes, &inst.Tags)
		}
		instances = append(instances, inst)
	}
	if err := rows.Err(); err != nil {
		return service.fallbackSupportedTypes(), nil
	}
	if len(instances) == 0 {
		return service.fallbackSupportedTypes(), nil
	}

	// 检查缓存
	cacheKey := supportedTypesCacheKey(instances)
	if cached := cachedSupportedTypes(cacheKey); cached != nil {
		return cached, nil
	}

	// 仅 1 实例 → 直接调（不走 fan-out）
	var result []SupportedDbTypeInfo
	if len(instances) == 1 {
		items, err := service.driftClient.ListSupportedDbTypes(ctx, instances[0])
		if err != nil {
			service.logger.Warn("list supported db types from single drift failed, using fallback", "error", err)
			result = service.fallbackSupportedTypes()
		} else {
			result = make([]SupportedDbTypeInfo, len(items))
			for i, item := range items {
				result[i] = SupportedDbTypeInfo{
					Type:        item.Type,
					DbType:      item.DbType,
					DisplayName: item.DisplayName,
					Category:    item.Category,
					DefaultPort: item.DefaultPort,
					Registrable: item.Registrable,
					Sources:     []string{instances[0].ID},
				}
			}
		}
	} else {
		// N ≥ 2 → fan-out
		service.logger.Info("drift supported types fan-out", "count", len(instances))
		result = service.fanOutSupportedTypes(ctx, instances)
	}

	setCachedSupportedTypes(cacheKey, result)
	return result, nil
}

// fallbackSupportedTypes Drift 不可达或无实例时的内置兜底类型列表。
func (service *Service) fallbackSupportedTypes() []SupportedDbTypeInfo {
	return []SupportedDbTypeInfo{
		{Type: "MySQL", DbType: "mysql", DisplayName: "MySQL", Category: "关系型", DefaultPort: 3306, Registrable: true},
		{Type: "PostgreSQL", DbType: "postgresql", DisplayName: "PostgreSQL", Category: "关系型", DefaultPort: 5432, Registrable: true},
		{Type: "Oracle", DbType: "oracle", DisplayName: "Oracle", Category: "关系型", DefaultPort: 1521, Registrable: false},
		{Type: "Hive", DbType: "hive", DisplayName: "Hive", Category: "大数据", DefaultPort: 10000, Registrable: false},
		{Type: "Kafka", DbType: "kafka", DisplayName: "Kafka", Category: "消息队列", DefaultPort: 9092, Registrable: false},
		{Type: "ClickHouse", DbType: "clickhouse", DisplayName: "ClickHouse", Category: "OLAP", DefaultPort: 8123, Registrable: false},
		{Type: "MongoDB", DbType: "mongodb", DisplayName: "MongoDB", Category: "NoSQL", DefaultPort: 27017, Registrable: false},
		{Type: "Redis", DbType: "redis", DisplayName: "Redis", Category: "NoSQL", DefaultPort: 6379, Registrable: false},
		{Type: "Elasticsearch", DbType: "elasticsearch", DisplayName: "Elasticsearch", Category: "搜索引擎", DefaultPort: 9200, Registrable: false},
		{Type: "Doris", DbType: "doris", DisplayName: "Doris", Category: "OLAP", DefaultPort: 9030, Registrable: false},
	}
}

// CreateDriftInstance 新建一个 Drift 实例记录。
// tags 经 json.Marshal 后以 ::jsonb 写入（照 bootstrap 写法，main.go:228-233）。
// endpoint 在未删除范围内唯一（drift_instances_endpoint_uk），冲突返回友好错误。
func (service *Service) CreateDriftInstance(ctx context.Context, req CreateDriftInstanceRequest) (DriftInstanceInfo, error) {
	if req.Name == "" || req.Endpoint == "" {
		return DriftInstanceInfo{}, errors.New("name and endpoint are required")
	}
	endpoint := strings.TrimRight(strings.TrimSpace(req.Endpoint), "/")
	if endpoint == "" {
		return DriftInstanceInfo{}, errors.New("endpoint is required")
	}
	// 名称不能与 endpoint 相同：endpoint 是技术地址，名称是人读的展示名，混用会让列表难以辨识。
	if req.Name == endpoint {
		return DriftInstanceInfo{}, errors.New("实例名称不能与 endpoint 相同")
	}
	tagsJSON, _ := json.Marshal(req.Tags)
	if len(tagsJSON) == 0 {
		tagsJSON = []byte("{}")
	}

	// ID 自动生成（drift_<rand>）：用户不接触 ID，避免手填冲突/拼错。冲突极小概率，仍保留 pkey 兜底。
	instanceID := idutil.New("drift")
	if _, err := service.db.Exec(ctx, `
		INSERT INTO drift_instances (id, name, endpoint, token, tags, description, handshake_secret, updated_at)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7, now())
	`, instanceID, req.Name, endpoint, req.Token, string(tagsJSON), req.Description, req.HandshakeSecret); err != nil {
		// endpoint 部分唯一索引冲突或主键冲突。
		if strings.Contains(err.Error(), "drift_instances_endpoint_uk") {
			return DriftInstanceInfo{}, errors.New("endpoint 已被其他实例占用")
		}
		if strings.Contains(err.Error(), "drift_instances_pkey") {
			return DriftInstanceInfo{}, errors.New("实例 ID 已存在")
		}
		return DriftInstanceInfo{}, err
	}
	return service.getDriftInstance(ctx, instanceID)
}

// ProvisionDriftInstance 编排「自动纳管」：调 Drift 握手端点拿 token → 复用 CreateDriftInstance 落库。
// 不新建表（复用 drift_instances）；token 全程只在内存传递，不打日志、不回显前端。
// 握手失败（网络/密钥/IP/联邦未启用等）原样冒泡为 drift 包的哨兵 error，server 层据此给出可操作中文提示。
// datagovID / datagovEndpoint 都是本 DataGov 的全局身份（env DATAGOV_ID / DATAGOV_PUBLIC_ENDPOINT），
// 由 server 层从 cfg 注入——不让用户每次添加实例时重复填写平台级配置。
func (service *Service) ProvisionDriftInstance(ctx context.Context, req ProvisionDriftInstanceRequest, datagovID, datagovEndpoint string) (ProvisionDriftInstanceResult, error) {
	if req.Name == "" || req.Endpoint == "" {
		return ProvisionDriftInstanceResult{}, errors.New("name and endpoint are required")
	}
	// name≠endpoint 提前校验（与 CreateDriftInstance 一致），避免无意义的网络握手。
	if req.Name == strings.TrimRight(strings.TrimSpace(req.Endpoint), "/") {
		return ProvisionDriftInstanceResult{}, errors.New("实例名称不能与 endpoint 相同")
	}
	if req.HandshakeSecret == "" {
		return ProvisionDriftInstanceResult{}, errors.New("handshake_secret is required")
	}
	if datagovID == "" {
		// 管理员未配置全局 DATAGOV_ID，给可操作提示而非裸 500。
		service.logger.Warn("provision drift instance rejected: DATAGOV_ID not configured",
			"name", req.Name, "endpoint", req.Endpoint)
		return ProvisionDriftInstanceResult{}, errors.New("datagov_id 未配置：请管理员设置环境变量 DATAGOV_ID（本 DataGov 在 Drift trusted_datagov 中的身份）")
	}
	if service.driftClient == nil {
		// 理论不会进：main.go 始终构造 driftClient。防御性返回，避免空指针。
		service.logger.Warn("provision drift instance rejected: drift client not configured",
			"name", req.Name, "endpoint", req.Endpoint)
		return ProvisionDriftInstanceResult{}, errors.New("drift client not configured")
	}

	// 编排日志：记录自动纳管开始（不含 secret/token）。
	service.logger.Info("provision drift instance starting",
		"name", req.Name,
		"endpoint", req.Endpoint,
		"datagov_id", datagovID,
		"datagov_endpoint", datagovEndpoint)

	// 10s 超时由 drift client 自带；握手为公开端点，无需 token。
	result, err := service.driftClient.Handshake(ctx, req.Endpoint, datagovID, datagovEndpoint, req.HandshakeSecret)
	if err != nil {
		// 哨兵 error 直接冒泡（含 wrap 的 body 用于 server 层诊断，但 message 已是哨兵语义）。
		// client.Handshake 已在 Warn 级别记录详情，这里不重复打。
		return ProvisionDriftInstanceResult{}, err
	}

	// 复用现有 CreateDriftInstance 落库（ID 自动生成、name≠endpoint 校验、唯一索引冲突处理都复用）。
	// token 由握手返回，直接写入；不在此打日志（token 敏感）。
	// handshake_secret 一并持久化：后续 token 被 Drift 吊销（重握手/重启）时 401 自动重握手恢复。
	instance, err := service.CreateDriftInstance(ctx, CreateDriftInstanceRequest{
		Name:            req.Name,
		Endpoint:        req.Endpoint,
		Token:           result.Token,
		Tags:            req.Tags,
		Description:     req.Description,
		HandshakeSecret: req.HandshakeSecret,
	})
	if err != nil {
		service.logger.Warn("provision drift instance: persist failed after successful handshake",
			"name", req.Name, "endpoint", req.Endpoint, "error", err)
		return ProvisionDriftInstanceResult{}, err
	}
	service.logger.Info("provision drift instance ok",
		"instance_id", instance.ID,
		"name", instance.Name,
		"endpoint", instance.Endpoint,
		"role", result.Role)
	return ProvisionDriftInstanceResult{Instance: instance, Handshake: "ok"}, nil
}

// Token 为空串时保留原值（避免编辑表单清空 token）。id 不存在（或已删除）返回 ErrDriftInstanceNotFound。
func (service *Service) UpdateDriftInstance(ctx context.Context, id string, req UpdateDriftInstanceRequest) (DriftInstanceInfo, error) {
	if req.Name == "" || req.Endpoint == "" {
		return DriftInstanceInfo{}, errors.New("name and endpoint are required")
	}
	endpoint := strings.TrimRight(strings.TrimSpace(req.Endpoint), "/")
	// 名称不能与 endpoint 相同（与 create 保持一致）。
	if req.Name == endpoint {
		return DriftInstanceInfo{}, errors.New("实例名称不能与 endpoint 相同")
	}
	tagsJSON, _ := json.Marshal(req.Tags)
	if len(tagsJSON) == 0 {
		tagsJSON = []byte("{}")
	}

	// Token 为空 → 保留原值（COALESCE 接收 NULL 时用旧 token）。
	var tokenExpr string
	var args []any
	if req.Token == "" {
		tokenExpr = "token"
		args = []any{req.Name, endpoint, string(tagsJSON), req.Description, id}
	} else {
		tokenExpr = "$5"
		args = []any{req.Name, endpoint, string(tagsJSON), req.Description, req.Token, id}
	}
	query := fmt.Sprintf(`
		UPDATE drift_instances
		SET name = $1, endpoint = $2, tags = $3::jsonb, description = $4,
		    token = %s, updated_at = now()
		WHERE id = $%d AND deleted_at IS NULL
	`, tokenExpr, len(args))

	commandTag, err := service.db.Exec(ctx, query, args...)
	if err != nil {
		if strings.Contains(err.Error(), "drift_instances_endpoint_uk") {
			return DriftInstanceInfo{}, errors.New("endpoint 已被其他实例占用")
		}
		return DriftInstanceInfo{}, err
	}
	if commandTag.RowsAffected() == 0 {
		return DriftInstanceInfo{}, ErrDriftInstanceNotFound
	}
	return service.getDriftInstance(ctx, id)
}

// DeleteDriftInstance 软删除指定 Drift 实例（置 deleted_at）。
// 与全仓「deleted_at IS NULL 软删除」约定一致，保留审计可追溯。
func (service *Service) DeleteDriftInstance(ctx context.Context, id string) error {
	commandTag, err := service.db.Exec(ctx, `
		UPDATE drift_instances
		SET deleted_at = now(), updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL
	`, id)
	if err != nil {
		return err
	}
	if commandTag.RowsAffected() == 0 {
		return ErrDriftInstanceNotFound
	}
	return nil
}

// getDriftInstance 回读单条 Drift 实例公共视图（含 endpoint/description，不含 token）。
// 供 Create/Update 成功后返回完整对象；id 不存在返回 ErrDriftInstanceNotFound。
func (service *Service) getDriftInstance(ctx context.Context, id string) (DriftInstanceInfo, error) {
	var info DriftInstanceInfo
	var tagsBytes []byte
	err := service.db.QueryRow(ctx, `
		SELECT id, name, endpoint, COALESCE(tags, '{}'::jsonb), status, description
		FROM drift_instances
		WHERE id = $1 AND deleted_at IS NULL
	`, id).Scan(&info.ID, &info.Name, &info.Endpoint, &tagsBytes, &info.Status, &info.Description)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return DriftInstanceInfo{}, ErrDriftInstanceNotFound
		}
		return DriftInstanceInfo{}, err
	}
	if len(tagsBytes) > 0 {
		_ = json.Unmarshal(tagsBytes, &info.Tags)
	}
	return info, nil
}
func (service *Service) upsertBinding(ctx context.Context, datasourceID, instanceID, connName, secretRef string, br BindingResult) {
	status := "registered"
	if !br.Registered {
		status = "failed"
	}
	var registeredAt any
	if br.Registered {
		registeredAt = time.Now().UTC()
	}
	_, _ = service.db.Exec(ctx, `
		INSERT INTO datasource_drift_bindings
			(datasource_id, drift_instance_id, conn_name, secret_ref, register_status, register_message, registered_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, now())
		ON CONFLICT (datasource_id, drift_instance_id) DO UPDATE SET
			conn_name = EXCLUDED.conn_name,
			secret_ref = EXCLUDED.secret_ref,
			register_status = EXCLUDED.register_status,
			register_message = EXCLUDED.register_message,
			registered_at = EXCLUDED.registered_at,
			updated_at = now()
	`, datasourceID, instanceID, connName, secretRef, status, br.Message, registeredAt)
}

// ListBindingsByDataSource 返回某数据源已绑定的 Drift 实例列表（含实例展示名 + 注册状态）。
// 供详情抽屉「已绑定 Drift 实例」区块展示。LEFT JOIN drift_instances 取 name/endpoint/tags，
// 实例被软删时仍保留绑定行但 name 可能为空（前端据此提示「实例已删除」）。
func (service *Service) ListBindingsByDataSource(ctx context.Context, datasourceID string) ([]DriftBindingInfo, error) {
	rows, err := service.db.Query(ctx, `
		SELECT b.drift_instance_id, COALESCE(i.name, ''), COALESCE(i.endpoint, ''),
		       COALESCE(i.tags, '{}'::jsonb), b.conn_name, b.register_status,
		       COALESCE(b.register_message, ''), b.registered_at, b.updated_at
		FROM datasource_drift_bindings b
		LEFT JOIN drift_instances i ON i.id = b.drift_instance_id AND i.deleted_at IS NULL
		WHERE b.datasource_id = $1
		ORDER BY b.updated_at DESC
	`, datasourceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DriftBindingInfo, 0)
	for rows.Next() {
		var info DriftBindingInfo
		var tagsBytes []byte
		var registeredAt *time.Time
		var updatedAt time.Time
		if err := rows.Scan(&info.InstanceID, &info.InstanceName, &info.Endpoint, &tagsBytes,
			&info.ConnName, &info.RegisterStatus, &info.RegisterMessage, &registeredAt, &updatedAt); err != nil {
			return nil, err
		}
		if len(tagsBytes) > 0 {
			_ = json.Unmarshal(tagsBytes, &info.Tags)
		}
		info.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		if registeredAt != nil {
			info.RegisteredAt = registeredAt.UTC().Format("2006-01-02 15:04:05")
		}
		out = append(out, info)
	}
	return out, rows.Err()
}

// RegisterBinding 对已存在的数据源补绑单个 Drift 实例（详情抽屉「补绑」用）。
// 复用 registerWithDrift 的单实例注册逻辑：解析实例 → 调 Drift RegisterConnection → 写 binding。
// 仅 Drift 实际可注册（registrable: true）的类型支持补绑。
func (service *Service) RegisterBinding(ctx context.Context, datasourceID, instanceID string) (DriftRegistration, error) {
	item, err := service.GetDataSource(ctx, datasourceID)
	if err != nil {
		return DriftRegistration{}, err
	}
	// 动态查询 Drift 支持类型，检查当前类型是否可注册。
	supportedTypes, _ := service.ListSupportedDbTypes(ctx)
	registrable := false
	for _, t := range supportedTypes {
		if t.Type == item.Type && t.Registrable {
			registrable = true
			break
		}
	}
	if !registrable {
		return DriftRegistration{Registered: false, Message: "该类型暂未接入 Drift 数据面，无法补绑"}, nil
	}
	instances, err := service.instancesByIDs(ctx, []string{instanceID})
	if err != nil {
		return DriftRegistration{Registered: false, Message: "解析 Drift 实例失败：" + err.Error()}, nil
	}
	if len(instances) == 0 {
		return DriftRegistration{Registered: false, Message: "Drift 实例不存在或已删除"}, nil
	}

	// 补绑需取凭据构造 register 请求；走 registerWithDrift 的同一逻辑（vault secret_ref 优先）。
	req := CreateDataSourceRequest{
		Type: item.Type, Host: item.Host, Port: item.Port,
		Database: item.Database, DriftInstanceIDs: []string{instanceID},
	}
	// 用户名不是机密，任何模式都必须下发（缺失时 Drift 会回落驱动默认用户如 root 导致连库失败）；
	// Vault 模式仅省略密码（secret_ref 由 registerWithDrift 按 id 重新拼装），遗留模式需明文 password。
	cred, credErr := service.getCredential(ctx, datasourceID)
	if credErr != nil {
		return DriftRegistration{Registered: false, Message: "读取凭据失败：" + credErr.Error()}, nil
	}
	req.Username = cred.Username
	if service.vaultClient == nil {
		req.Password = cred.Password
	}
	return service.registerWithDrift(ctx, datasourceID, req), nil
}

// UnbindDataSource 解除数据源与某个 Drift 实例的绑定（详情抽屉「解绑」用）。
// 先 best-effort 调 Drift 删除该实例上的连接（datagov_<dsID>），避免孤儿连接——
// Drift 侧连接若不删，凭据仍可被 Drift 其他 actor 使用，构成泄漏面。
// Drift 不可达/连接不存在均不阻断本地解绑，仅记 Warn 日志（与 persistConnectionTest 落库失败不阻断的既有风格一致）。
// 最后删除本地 binding 行；未找到绑定返回哨兵 error，供 server 层映射 404。
var ErrBindingNotFound = errors.New("drift binding not found")

func (service *Service) UnbindDataSource(ctx context.Context, datasourceID, instanceID string) error {
	// best-effort 清理 Drift 侧连接：从 drift_instances 读实例（含 token）→ 按 name 删连接。
	// 实例不存在/Drift client 未配置/删除失败均跳过，不阻断本地解绑。
	if service.driftClient != nil {
		if inst, err := service.instanceByID(ctx, instanceID); err == nil && inst.ID != "" {
			connName := "datagov_" + datasourceID
			if delErr := service.driftClient.DeleteConnectionByName(ctx, inst, connName); delErr != nil {
				service.logger.Warn("drift connection cleanup failed on unbind",
					"datasourceId", datasourceID, "instanceId", instanceID, "error", delErr)
			}
		}
	}
	commandTag, err := service.db.Exec(ctx, `
		DELETE FROM datasource_drift_bindings
		WHERE datasource_id = $1 AND drift_instance_id = $2
	`, datasourceID, instanceID)
	if err != nil {
		return err
	}
	if commandTag.RowsAffected() == 0 {
		return ErrBindingNotFound
	}
	return nil
}

// instanceScanner 抽象 pgx.Row 与 pgx.Rows 的 Scan。
type instanceScanner interface {
	Scan(dest ...any) error
}

// scanInstanceRow 扫描一行实例。envFilter 参数保留以兼容签名，但 Drift 实例选择
// 独立于 env，已不再据此过滤——始终返回 ok=true。
func scanInstanceRow(row instanceScanner, envFilter string) (drift.Instance, bool, error) {
	var inst drift.Instance
	var tagsBytes []byte
	if err := row.Scan(&inst.ID, &inst.Endpoint, &inst.Token, &tagsBytes); err != nil {
		return inst, false, err
	}
	if len(tagsBytes) > 0 {
		_ = json.Unmarshal(tagsBytes, &inst.Tags)
	}
	_ = envFilter // 实例选择独立于 env，不过滤
	return inst, true, nil
}

func (service *Service) UpdateStatus(ctx context.Context, id string, status string) (DataSource, error) {
	commandTag, err := service.db.Exec(ctx, `
		UPDATE data_sources
		SET status = $2, updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL
	`, id, status)
	if err != nil {
		return DataSource{}, err
	}
	if commandTag.RowsAffected() == 0 {
		return DataSource{}, ErrDataSourceNotFound
	}
	return service.GetDataSource(ctx, id)
}

func (service *Service) TestConnection(ctx context.Context, id string) (ConnectionTestResult, error) {
	item, err := service.GetDataSource(ctx, id)
	if err != nil {
		return ConnectionTestResult{}, err
	}

	startedAt := time.Now()
	checkedAt := time.Now().UTC()

	// 联邦：优先经绑定的 Drift 实例测试（负载均衡：轮询 registered 绑定，失败切换下一个）。
	if service.driftClient != nil {
		if result, ok := service.testViaDrift(ctx, item, startedAt, checkedAt); ok {
			service.persistConnectionTest(ctx, id, result, startedAt, checkedAt)
			return result, nil
		}
	}

	// DATAGOV_DRIFT_ONLY_CONNECTION_TEST=true（默认）：Drift 不可达或无绑定实例时直接返回失败，
	// 不退回 DataGov 直连兜底（生产安全策略）。
	if service.driftOnlyTest {
		result := ConnectionTestResult{
			Status:    "failed",
			LatencyMs: time.Since(startedAt).Milliseconds(),
			Message:   "连接测试仅支持 Drift 代理路径",
			CheckedAt: checkedAt.Format(time.RFC3339),
			Sample:    map[string]any{},
		}
		if service.driftClient == nil {
			result.Message = "Drift 客户端未配置，无法测试连接"
		}
		service.persistConnectionTest(ctx, id, result, startedAt, checkedAt)
		return result, nil
	}

	// 无 Drift 绑定或无绑定实例时的临时直连兜底（仅 PostgreSQL，其余类型不支持）。
	credential, err := service.getCredential(ctx, id)
	if err != nil {
		result := failedConnectionResult(startedAt, err)
		service.persistConnectionTest(ctx, id, result, startedAt, checkedAt)
		return result, nil
	}

	result := ConnectionTestResult{
		Status:    "failed",
		LatencyMs: 0,
		Message:   "暂不支持该类型连接测试",
		CheckedAt: checkedAt.Format(time.RFC3339),
		Sample:    map[string]any{},
	}
	if item.Type == "PostgreSQL" {
		result = service.testPostgres(ctx, item, credential)
		result.Message = "直连连接成功（无 Drift 绑定）"
		if result.Status != "success" {
			result.Message = "直连测试失败：" + result.Message
		}
	}
	service.persistConnectionTest(ctx, id, result, startedAt, checkedAt)
	return result, nil
}

// testViaDrift 通过绑定的 Drift 实例测试连接（联邦负载均衡路径）。
// 轮询 datasource_drift_bindings 中 register_status='registered' 的绑定，
// 用对应实例查连接（datagov_<dsID>）并调 test；某实例失败则切换下一个（HA 兜底）。
// 第二个返回值 ok=false 表示没有可用绑定（默认策略下调用方直接返回失败而非直连兜底）。
//
// 联邦负载均衡（plan_drift_load_balancing.md）：
//   - 起步按 service.balancer.Pick 决定的顺序逐个尝试
//   - service.balancer == nil 时退化到原始顺序（保现有行为）
//   - 失败不动游标；成功才把游标推到"命中位 + 1"（仅 round_robin 走 advanceCursor）
//   - 响应体 Sample 增 lbPolicy 字段，便于前端展示命中策略
func (service *Service) testViaDrift(ctx context.Context, item DataSource, startedAt time.Time, checkedAt time.Time) (ConnectionTestResult, bool) {
	if service.driftClient == nil {
		return ConnectionTestResult{}, false
	}
	bindings, err := service.registeredBindings(ctx, item.ID)
	if err != nil || len(bindings) == 0 {
		return ConnectionTestResult{}, false
	}
	ordered, policyName := service.orderBindingsForLB(ctx, item.ID, bindings)
	connName := "datagov_" + item.ID

	var lastErr string
	for i, b := range ordered {
		inst, err := service.instanceByID(ctx, b.InstanceID)
		if err != nil || inst.ID == "" {
			lastErr = "实例 " + b.InstanceID + " 不可解析"
			continue
		}
		conn, err := service.driftClient.FindConnectionByName(ctx, inst, connName)
		if err != nil {
			lastErr = "Drift 实例 " + inst.ID + " 中未找到连接：" + err.Error()
			continue
		}
		if err := service.driftClient.TestConnection(ctx, inst, conn.ID); err != nil {
			lastErr = "Drift 实例 " + inst.ID + " 代理测试失败：" + err.Error()
			continue
		}
		// 成功 → 推进游标（仅 round_robin；health_first 不持久化游标）
		service.advanceLBCursor(ctx, item.ID, ordered, i, policyName)
		return ConnectionTestResult{
			Status: "success", LatencyMs: time.Since(startedAt).Milliseconds(),
			Message:   "Drift 代理连接成功（实例 " + inst.ID + "）",
			CheckedAt: checkedAt.Format(time.RFC3339),
			Sample: map[string]any{
				"via":               "drift",
				"instanceId":        inst.ID,
				"driftConnectionId": conn.ID,
				"lbPolicy":          policyName,
			},
		}, true
	}

	return ConnectionTestResult{
		Status: "failed", LatencyMs: time.Since(startedAt).Milliseconds(),
		Message:   "所有绑定的 Drift 实例测试均失败：" + lastErr,
		CheckedAt: checkedAt.Format(time.RFC3339),
		Sample:    map[string]any{"via": "drift", "lbPolicy": policyName},
	}, true
}

// orderBindingsForLB 走 balancer.Pick；balancer 为 nil 时退到原始顺序（标 sequential）。
func (service *Service) orderBindingsForLB(ctx context.Context, dsID string, bindings []bindingRow) ([]bindingRow, string) {
	if service.balancer == nil {
		return bindings, "sequential"
	}
	bb := make([]balancer.Binding, len(bindings))
	for i, b := range bindings {
		bb[i] = balancer.Binding{InstanceID: b.InstanceID, ConnName: b.ConnName}
	}
	ordered, err := service.balancer.Pick(ctx, dsID, bb)
	if err != nil {
		service.logger.Warn("lb pick failed, fallback to registered order",
			"dsID", dsID, "policy", service.balancer.Name(), "error", err)
		return bindings, service.balancer.Name()
	}
	// 映射回 bindingRow（顺序按 ordered 排；InstanceID 是 join key）
	byID := make(map[string]bindingRow, len(bindings))
	for _, b := range bindings {
		byID[b.InstanceID] = b
	}
	out := make([]bindingRow, 0, len(ordered))
	for _, ob := range ordered {
		if row, ok := byID[ob.InstanceID]; ok {
			out = append(out, row)
		}
	}
	// 兜底：若 ordered 长度不匹配，退回原始（不阻塞业务）
	if len(out) != len(bindings) {
		service.logger.Warn("lb pick returned mismatched length, fallback",
			"dsID", dsID, "ordered", len(out), "expected", len(bindings))
		return bindings, service.balancer.Name()
	}
	return out, service.balancer.Name()
}

// advanceLBCursor 把游标推到"这次命中位置 + 1"（仅 round_robin 走）。
// health_first 不持久化游标（每次 Pick 实时查 status）；sequential 也不需要。
// 失败时仅 warn log；下次 Pick 仍能正确工作（游标偏 1 是可接受的最终一致）。
func (service *Service) advanceLBCursor(ctx context.Context, dsID string, ordered []bindingRow, hitIdx int, policyName string) {
	if policyName != "round_robin" || len(ordered) == 0 {
		return
	}
	newCursor := (hitIdx + 1) % len(ordered)
	_, err := service.db.Exec(ctx, `
		INSERT INTO datasource_drift_lb_state (datasource_id, policy, cursor, updated_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (datasource_id) DO UPDATE
		  SET cursor = EXCLUDED.cursor,
		      policy = EXCLUDED.policy,
		      updated_at = now()
	`, dsID, policyName, newCursor)
	if err != nil {
		service.logger.Warn("advance lb cursor failed", "dsID", dsID, "error", err)
	}
}

// registeredBindings 查询某数据源已成功注册的绑定（轮询负载均衡候选）。
type bindingRow struct {
	InstanceID string
	ConnName   string
}

func (service *Service) registeredBindings(ctx context.Context, datasourceID string) ([]bindingRow, error) {
	rows, err := service.db.Query(ctx, `
		SELECT drift_instance_id, conn_name
		FROM datasource_drift_bindings
		WHERE datasource_id = $1 AND register_status = 'registered'
	`, datasourceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]bindingRow, 0)
	for rows.Next() {
		var b bindingRow
		if err := rows.Scan(&b.InstanceID, &b.ConnName); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// instanceByID 按 id 读单个 Drift 实例（含 token）。
func (service *Service) instanceByID(ctx context.Context, id string) (drift.Instance, error) {
	var inst drift.Instance
	var tagsBytes []byte
	err := service.db.QueryRow(ctx, `
		SELECT id, endpoint, token, COALESCE(tags, '{}'::jsonb)
		FROM drift_instances
		WHERE id = $1 AND deleted_at IS NULL
	`, id).Scan(&inst.ID, &inst.Endpoint, &inst.Token, &tagsBytes)
	if err != nil {
		return inst, err
	}
	if len(tagsBytes) > 0 {
		_ = json.Unmarshal(tagsBytes, &inst.Tags)
	}
	return inst, nil
}

// persistConnectionTest 落库健康检查记录并更新数据源状态/延迟。
// 健康检查记录写入失败不阻断返回（与既有行为一致）。
func (service *Service) persistConnectionTest(ctx context.Context, id string, result ConnectionTestResult, startedAt time.Time, checkedAt time.Time) {
	status := "warning"
	if result.Status == "success" {
		status = "online"
	}
	latency := int(time.Since(startedAt).Milliseconds())
	sampleJSON, _ := json.Marshal(result.Sample)

	_, _ = service.db.Exec(ctx, `
		INSERT INTO connector_health_checks (id, data_source_id, status, latency_ms, message, sample, checked_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, idutil.New("check"), id, result.Status, latency, result.Message, sampleJSON, checkedAt)

	_, _ = service.db.Exec(ctx, `
		UPDATE data_sources
		SET status = $2, latency_ms = $3, updated_at = now()
		WHERE id = $1
	`, id, status, latency)

	result.LatencyMs = int64(latency)
}

func (service *Service) GetDataSource(ctx context.Context, id string) (DataSource, error) {
	row := service.db.QueryRow(ctx, `
		SELECT ds.id, ds.name, ds.type, ds.category, ds.status, ds.host, ds.port, ds.database_name,
		       ds.version, ds.owner, ds.department, ds.env, ds.table_count, ds.storage_gb,
		       ds.qps, ds.latency_ms, ds.last_sync_time, ds.created_at, ds.description, ds.tags,
		       dsc.data_source_id IS NOT NULL AS credential_configured
		FROM data_sources ds
		LEFT JOIN data_source_credentials dsc ON dsc.data_source_id = ds.id
		WHERE ds.id = $1 AND ds.deleted_at IS NULL
	`, id)
	item, err := scanDataSource(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return DataSource{}, ErrDataSourceNotFound
	}
	return item, err
}

func (service *Service) upsertDataSource(ctx context.Context, id string, request CreateDataSourceRequest, status string) (DataSource, error) {
	tags := request.Tags
	if len(tags) == 0 {
		tags = []string{request.Type}
	}
	tagsJSON, _ := json.Marshal(tags)
	category := categoryByType(request.Type)
	env := request.Env
	if env == "" {
		env = "开发"
	}
	owner := request.Owner
	if owner == "" {
		owner = "待分配"
	}
	department := request.Department
	if department == "" {
		department = "未分配组织"
	}

	tx, err := service.db.Begin(ctx)
	if err != nil {
		return DataSource{}, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	if _, err = tx.Exec(ctx, `
		INSERT INTO data_sources (
			id, name, type, category, status, host, port, database_name, version, owner,
			department, env, description, tags, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, '待检测', $9, $10, $11, $12, $13, now())
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			type = EXCLUDED.type,
			category = EXCLUDED.category,
			status = EXCLUDED.status,
			host = EXCLUDED.host,
			port = EXCLUDED.port,
			database_name = EXCLUDED.database_name,
			owner = EXCLUDED.owner,
			department = EXCLUDED.department,
			env = EXCLUDED.env,
			description = EXCLUDED.description,
			tags = EXCLUDED.tags,
			updated_at = now()
	`, id, request.Name, request.Type, category, status, request.Host, request.Port, request.Database, owner, department, env, request.Description, tagsJSON); err != nil {
		return DataSource{}, err
	}

	if request.Username != "" || request.Password != "" {
		if service.vaultClient != nil {
			// Vault 模式: 密码写入 mini-vault，DB 中只存 secret_ref（CONTRACT.md §5 step 1）。
			secretRef, vaultErr := service.vaultClient.WriteSecret(ctx, id, request.Username, request.Password)
			if vaultErr != nil {
				return DataSource{}, fmt.Errorf("vault write: %w", vaultErr)
			}
			encrypted := false
			if service.credMasterKey != nil {
				encRef, encErr := crypto.Encrypt(service.credMasterKey, secretRef)
				if encErr != nil {
					return DataSource{}, fmt.Errorf("encrypt secret_ref: %w", encErr)
				}
				secretRef = encRef
				encrypted = true
			}
			if _, err = tx.Exec(ctx, `
				INSERT INTO data_source_credentials (data_source_id, username, password_ciphertext, credential_type, secret_ref, secret_ref_encrypted, updated_at)
				VALUES ($1, $2, NULL, 'vault', $3, $4, now())
				ON CONFLICT (data_source_id) DO UPDATE SET
					username = EXCLUDED.username,
					password_ciphertext = NULL,
					credential_type = 'vault',
					secret_ref = EXCLUDED.secret_ref,
					secret_ref_encrypted = EXCLUDED.secret_ref_encrypted,
					secret_version = data_source_credentials.secret_version + 1,
					updated_at = now()
			`, id, request.Username, secretRef, encrypted); err != nil {
				return DataSource{}, err
			}
		} else {
			// 遗留模式: 明文存库（未启用 Vault 时保持现行为）。
			if _, err = tx.Exec(ctx, `
				INSERT INTO data_source_credentials (data_source_id, username, password_ciphertext, credential_type, updated_at)
				VALUES ($1, $2, $3, 'plaintext', now())
				ON CONFLICT (data_source_id) DO UPDATE SET
					username = EXCLUDED.username,
					password_ciphertext = EXCLUDED.password_ciphertext,
					credential_type = 'plaintext',
					secret_version = data_source_credentials.secret_version + 1,
					updated_at = now()
			`, id, request.Username, request.Password); err != nil {
				return DataSource{}, err
			}
		}
	}

	if err = tx.Commit(ctx); err != nil {
		return DataSource{}, err
	}
	return service.GetDataSource(ctx, id)
}

func (service *Service) getCredential(ctx context.Context, id string) (dataSourceCredential, error) {
	var credential dataSourceCredential
	var credType string
	var secretRef *string
	var passwordCipher *string

	err := service.db.QueryRow(ctx, `
		SELECT username, password_ciphertext, credential_type, secret_ref
		FROM data_source_credentials
		WHERE data_source_id = $1
	`, id).Scan(&credential.Username, &passwordCipher, &credType, &secretRef)
	if errors.Is(err, pgx.ErrNoRows) {
		return dataSourceCredential{}, errors.New("data source credential is not configured")
	}
	if err != nil {
		return dataSourceCredential{}, err
	}

	// 直连通道不缓存密码：每次测试连接/同步都重新从 mini-vault 读取（plan §6.3）。
	switch credType {
	case "vault":
		if secretRef == nil || *secretRef == "" {
			return dataSourceCredential{}, errors.New("vault credential missing secret_ref")
		}
		if service.vaultClient == nil {
			return dataSourceCredential{}, errors.New("vault credential found but DATAGOV_VAULT_ENABLED=false")
		}
		ref := *secretRef
		if strings.HasPrefix(ref, "enc:") {
			if service.credMasterKey == nil {
				return dataSourceCredential{}, errors.New("encrypted secret_ref found but credential master key not configured")
			}
			decRef, decErr := crypto.Decrypt(service.credMasterKey, ref)
			if decErr != nil {
				return dataSourceCredential{}, fmt.Errorf("decrypt secret_ref: %w", decErr)
			}
			ref = decRef
		}
		service.logger.Info("credential read",
			"dataSourceId", id,
			"credentialType", credType,
			"action", "read",
		)
		// Extract path: strip "vault:" prefix and "#field" suffix
		cleanRef := strings.TrimPrefix(ref, "vault:")
		if idx := strings.LastIndex(cleanRef, "#"); idx >= 0 {
			vaultPath := cleanRef[:idx]
			service.logger.Info("credential read", "vaultPath", vaultPath)
		}
		password, readErr := service.vaultClient.ReadSecret(ctx, ref)
		if readErr != nil {
			return dataSourceCredential{}, fmt.Errorf("vault read: %w", readErr)
		}
		credential.Password = password
	default: // "plaintext" 遗留模式
		if passwordCipher != nil {
			credential.Password = *passwordCipher
		}
	}
	return credential, nil
}

func (service *Service) testPostgres(ctx context.Context, item DataSource, credential dataSourceCredential) ConnectionTestResult {
	startedAt := time.Now()
	dsn := fmt.Sprintf(
		"postgres://%s:%s@%s:%d/%s?sslmode=disable",
		url.QueryEscape(credential.Username),
		url.QueryEscape(credential.Password),
		item.Host,
		item.Port,
		item.Database,
	)
	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return failedConnectionResult(startedAt, err)
	}
	poolConfig.ConnConfig.ConnectTimeout = 5 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return failedConnectionResult(startedAt, err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		return failedConnectionResult(startedAt, err)
	}

	schemas := make([]string, 0)
	rows, err := pool.Query(ctx, `
		SELECT schema_name
		FROM information_schema.schemata
		WHERE schema_name NOT IN ('information_schema', 'pg_catalog')
		  AND schema_name NOT LIKE 'pg_toast%'
		ORDER BY schema_name
		LIMIT 20
	`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var schema string
			if scanErr := rows.Scan(&schema); scanErr == nil {
				schemas = append(schemas, schema)
			}
		}
	}

	var tableCount int
	_ = pool.QueryRow(ctx, `
		SELECT count(*)
		FROM information_schema.tables
		WHERE table_schema NOT IN ('information_schema', 'pg_catalog')
	`).Scan(&tableCount)

	return ConnectionTestResult{
		Status:    "success",
		LatencyMs: time.Since(startedAt).Milliseconds(),
		Message:   "连接成功",
		CheckedAt: time.Now().UTC().Format(time.RFC3339),
		Sample: map[string]any{
			"schemas":    schemas,
			"tableCount": tableCount,
		},
	}
}

func failedConnectionResult(startedAt time.Time, err error) ConnectionTestResult {
	return ConnectionTestResult{
		Status:    "failed",
		LatencyMs: time.Since(startedAt).Milliseconds(),
		Message:   err.Error(),
		CheckedAt: time.Now().UTC().Format(time.RFC3339),
		Sample:    map[string]any{},
	}
}

type dataSourceScanner interface {
	Scan(dest ...any) error
}

func scanDataSource(row dataSourceScanner) (DataSource, error) {
	var item DataSource
	var lastSyncTime *time.Time
	var createdAt time.Time
	var tagsBytes []byte
	err := row.Scan(
		&item.ID,
		&item.Name,
		&item.Type,
		&item.Category,
		&item.Status,
		&item.Host,
		&item.Port,
		&item.Database,
		&item.Version,
		&item.Owner,
		&item.Department,
		&item.Env,
		&item.TableCount,
		&item.StorageGB,
		&item.QPS,
		&item.LatencyMs,
		&lastSyncTime,
		&createdAt,
		&item.Description,
		&tagsBytes,
		&item.CredentialConfigured,
	)
	if err != nil {
		return DataSource{}, err
	}

	if len(tagsBytes) > 0 {
		_ = json.Unmarshal(tagsBytes, &item.Tags)
	}
	if item.Tags == nil {
		item.Tags = []string{}
	}

	item.Latency = item.LatencyMs
	item.CreateTime = createdAt.UTC().Format("2006-01-02 15:04:05")
	if lastSyncTime != nil {
		item.LastSyncTime = lastSyncTime.UTC().Format("2006-01-02 15:04:05")
		item.LastSync = item.LastSyncTime
	}

	return item, nil
}

func categoryByType(dataSourceType string) string {
	switch dataSourceType {
	case "MySQL", "PostgreSQL", "Oracle":
		return "关系型"
	case "Hive":
		return "大数据"
	case "Kafka":
		return "消息队列"
	case "MongoDB", "Redis":
		return "NoSQL"
	case "Elasticsearch":
		return "搜索引擎"
	default:
		return "OLAP"
	}
}
