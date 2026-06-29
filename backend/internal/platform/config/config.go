package config

import (
	"bufio"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Environment string
	LogLevel    slog.Level
	HTTP        HTTPConfig
	Postgres    PostgresConfig
	Redis       RedisConfig
	Auth        AuthConfig
	Sample      SampleDataSourceConfig
	AI          AIConfig
	Vault       VaultConfig
	Drift       DriftConfig

	// CredentialMasterKey is the AES-256 master key for secret_ref at-rest encryption.
	// Read from DATAGOV_CREDENTIAL_MASTER_KEY (64 hex chars = 32 bytes). Empty means no encryption.
	CredentialMasterKey string

	// TokenBrokerSecret is the HMAC-SHA256 signing secret for service-to-service JWT tokens.
	// Read from DATAGOV_TOKEN_BROKER_SECRET. Must be >= 32 chars. Empty means token broker disabled.
	TokenBrokerSecret string
	// TokenBrokerTTL is the lifetime of issued tokens. Read from DATAGOV_TOKEN_BROKER_TTL.
	// Default 15m. Parsed via time.ParseDuration.
	TokenBrokerTTL time.Duration
}

type HTTPConfig struct {
	Host string
	Port int
}

func (cfg HTTPConfig) Addr() string {
	return fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
}

type PostgresConfig struct {
	DatabaseURL    string
	ConnectTimeout time.Duration
	MigrationsDir  string
	AutoMigrate    bool
}

type RedisConfig struct {
	Addr      string
	Password  string
	DB        int
	KeyPrefix string
}

type AuthConfig struct {
	TokenTTLHours          int
	RememberTokenTTLHours  int
	BootstrapAdminUsername string
	BootstrapAdminPassword string
	BootstrapAdminRealName string
}

type SampleDataSourceConfig struct {
	DatabaseURL string
}

type AIConfig struct {
	BaseURL                  string
	APIKey                   string
	Model                    string
	DailyQuotaTokens         int
	UserRateLimitPerMinute   int
	GlobalRateLimitPerMinute int
	CacheKeyPrefix           string
}

// VaultConfig 配置 mini-vault (CipherVault) 集成。
// Enabled=false 时，datasource 服务走遗留明文模式，不创建 vault client。
type VaultConfig struct {
	Enabled bool   // DATAGOV_VAULT_ENABLED, default false
	Address string // DATAGOV_VAULT_ADDR, default "http://127.0.0.1:8200"
	Token   string // DATAGOV_VAULT_TOKEN, 静态共享 token (X-Vault-Token)
}

// DriftConfig 配置 DataGov 向 Drift 数据面注册连接所需的信息。
type DriftConfig struct {
	Address        string   // DATAGOV_DRIFT_ADDR, 单节点地址（向后兼容）
	Addresses      []string // DATAGOV_DRIFT_ADDRESSES, 多活节点地址（逗号分隔）；为空时回退 Address
	Token          string   // DATAGOV_DRIFT_TOKEN, drift_<base64> bearer token
	PublicEndpoint string   // DATAGOV_PUBLIC_ENDPOINT, 握手时告诉 Drift 本 DataGov 回址（Drift 反向调用控制面用）；空则回退 http://HTTP.Addr()
	DatagovID      string   // DATAGOV_ID, 本 DataGov 在 Drift trusted_datagov 中的身份标识（如 datagov-cn1）；联邦握手必备，全局唯一
	// LoadBalancingPolicy 联邦负载均衡策略名（DATAGOV_DRIFT_LB_POLICY）。
	// 可选值：round_robin（默认）/ health_first / sequential。
	// 未注册时由 registry 自动 fallback 到 sequential 并打 warn log。
	LoadBalancingPolicy string
	// DriftOnlyTest 连接测试仅走 Drift 代理，禁用直连兜底（DATAGOV_DRIFT_ONLY_CONNECTION_TEST）。
	// 默认 true：Drift 不可达或无绑定实例时返回失败而非退回到 DataGov 直连测试。
	DriftOnlyTest bool
	// DriftProxyMode 启用元数据同步代理模式；true 时 PostgreSQL 类型数据源走直连 information_schema 查询，
	// 不经过 Drift 数据面（DATAGOV_DRIFT_PROXY_MODE，默认 false）。
	DriftProxyMode bool
}

func Load() (Config, error) {
	_ = loadDotEnv(".env.local")
	_ = loadDotEnv(filepath.Join("backend", ".env.local"))

	cfg := Config{
		Environment: envString("DATAGOV_ENV", "development"),
		LogLevel:    parseLogLevel(envString("DATAGOV_LOG_LEVEL", "info")),
		HTTP: HTTPConfig{
			Host: envString("DATAGOV_API_HOST", "127.0.0.1"),
			Port: envInt("DATAGOV_API_PORT", 8080),
		},
		Postgres: PostgresConfig{
			DatabaseURL:    envString("DATAGOV_DATABASE_URL", ""),
			ConnectTimeout: time.Duration(envInt("DATAGOV_PG_CONNECT_TIMEOUT_SECONDS", 5)) * time.Second,
			MigrationsDir:  firstExistingPath(envString("DATAGOV_MIGRATIONS_DIR", ""), filepath.Join("backend", "migrations"), "migrations"),
			AutoMigrate:    envBool("DATAGOV_AUTO_MIGRATE", true),
		},
		Redis: RedisConfig{
			Addr:      envString("DATAGOV_REDIS_ADDR", "127.0.0.1:6379"),
			Password:  envString("DATAGOV_REDIS_PASSWORD", ""),
			DB:        envInt("DATAGOV_REDIS_DB", 0),
			KeyPrefix: envString("DATAGOV_REDIS_KEY_PREFIX", "datagov:dev:"),
		},
		Auth: AuthConfig{
			TokenTTLHours:          envInt("DATAGOV_AUTH_TOKEN_TTL_HOURS", 8),
			RememberTokenTTLHours:  envInt("DATAGOV_AUTH_REMEMBER_TTL_HOURS", 168),
			BootstrapAdminUsername: envString("DATAGOV_BOOTSTRAP_ADMIN_USERNAME", "admin"),
			BootstrapAdminPassword: envString("DATAGOV_BOOTSTRAP_ADMIN_PASSWORD", developmentDefaultPassword()),
			BootstrapAdminRealName: envString("DATAGOV_BOOTSTRAP_ADMIN_REAL_NAME", "系统管理员"),
		},
		Sample: SampleDataSourceConfig{
			DatabaseURL: envString("DATAGOV_SAMPLE_DATABASE_URL", ""),
		},
		AI: AIConfig{
			BaseURL:                  firstNonEmpty(envString("ANTHROPIC_BASE_URL", ""), envString("MINIMAX_BASE_URL", "")),
			APIKey:                   firstNonEmpty(envString("ANTHROPIC_API_KEY", ""), envString("MINIMAX_API_KEY", "")),
			Model:                    firstNonEmpty(envString("ANTHROPIC_MODEL", ""), envString("MINIMAX_MODEL", ""), "MiniMax-M3"),
			DailyQuotaTokens:         envInt("DATAGOV_AI_DAILY_QUOTA_TOKENS", 200000),
			UserRateLimitPerMinute:   envInt("DATAGOV_AI_USER_RATE_LIMIT_PER_MINUTE", 20),
			GlobalRateLimitPerMinute: envInt("DATAGOV_AI_GLOBAL_RATE_LIMIT_PER_MINUTE", 120),
			CacheKeyPrefix:           envString("DATAGOV_AI_REDIS_KEY_PREFIX", envString("DATAGOV_REDIS_KEY_PREFIX", "datagov:dev:")+"ai:"),
		},
		Vault: VaultConfig{
			Enabled: envBool("DATAGOV_VAULT_ENABLED", false),
			Address: envString("DATAGOV_VAULT_ADDR", "http://127.0.0.1:8200"),
			Token:   envString("DATAGOV_VAULT_TOKEN", ""),
		},
		Drift: DriftConfig{
			Address:             envString("DATAGOV_DRIFT_ADDR", "http://127.0.0.1:8090"),
			Addresses:           envStringSlice("DATAGOV_DRIFT_ADDRESSES"),
			Token:               envString("DATAGOV_DRIFT_TOKEN", ""),
			PublicEndpoint:      envString("DATAGOV_PUBLIC_ENDPOINT", ""),
			DatagovID:           envString("DATAGOV_ID", ""),
			LoadBalancingPolicy: envString("DATAGOV_DRIFT_LB_POLICY", "round_robin"),
			DriftOnlyTest:       envBool("DATAGOV_DRIFT_ONLY_CONNECTION_TEST", true),
				DriftProxyMode:      envBool("DATAGOV_DRIFT_PROXY_MODE", false),
			},
		CredentialMasterKey: readCredentialMasterKey(),
		TokenBrokerSecret:   envString("DATAGOV_TOKEN_BROKER_SECRET", ""),
		TokenBrokerTTL:      time.Duration(envInt("DATAGOV_TOKEN_BROKER_TTL", 0)) * time.Second,
	}

	if cfg.TokenBrokerTTL <= 0 {
		cfg.TokenBrokerTTL = 15 * time.Minute
	}

	if cfg.TokenBrokerSecret != "" && len(cfg.TokenBrokerSecret) < 32 {
		return cfg, errors.New("DATAGOV_TOKEN_BROKER_SECRET must be at least 32 characters")
	}

	if cfg.Postgres.DatabaseURL == "" {
		return cfg, errors.New("DATAGOV_DATABASE_URL is required")
	}
	if cfg.Redis.KeyPrefix == "" {
		return cfg, errors.New("DATAGOV_REDIS_KEY_PREFIX is required")
	}
	if cfg.Environment == "production" && cfg.Auth.BootstrapAdminPassword == "" {
		return cfg, errors.New("DATAGOV_BOOTSTRAP_ADMIN_PASSWORD is required in production")
	}
	if cfg.Vault.Enabled && cfg.Vault.Token == "" {
		return cfg, errors.New("DATAGOV_VAULT_TOKEN is required when DATAGOV_VAULT_ENABLED=true")
	}

	return cfg, nil
}

func loadDotEnv(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}

		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if key == "" {
			continue
		}

		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, value)
		}
	}

	return scanner.Err()
}

func envString(key string, fallback string) string {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

func envInt(key string, fallback int) int {
	value := envString(key, "")
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envBool(key string, fallback bool) bool {
	value := strings.ToLower(envString(key, ""))
	if value == "" {
		return fallback
	}
	return value == "1" || value == "true" || value == "yes" || value == "on"
}

// envStringSlice 读取逗号分隔的字符串列表，自动去空白与空项。
// 未设置或全空时返回 nil（调用方据此回退到单地址配置）。
func envStringSlice(key string) []string {
	value, ok := os.LookupEnv(key)
	if !ok {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func parseLogLevel(value string) slog.Level {
	switch strings.ToLower(value) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func firstExistingPath(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			continue
		}
		if _, err := os.Stat(value); err == nil {
			return value
		}
	}
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func readCredentialMasterKey() string {
	key := envString("DATAGOV_CREDENTIAL_MASTER_KEY", "")
	if key == "" {
		return ""
	}
	if len(key) != 64 {
		return ""
	}
	for _, c := range key {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return ""
		}
	}
	return key
}

func developmentDefaultPassword() string {
	if strings.EqualFold(os.Getenv("DATAGOV_ENV"), "production") {
		return ""
	}
	return "DataGov@123"
}
