package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"datagov/backend/internal/modules/ai"
	"datagov/backend/internal/modules/development"
	"datagov/backend/internal/modules/iam"
	"datagov/backend/internal/modules/metadata"
	"datagov/backend/internal/platform/config"
	"datagov/backend/internal/platform/database"
	"datagov/backend/internal/platform/drift"
	"datagov/backend/internal/platform/drift/balancer"
	"datagov/backend/internal/platform/redisx"
	"datagov/backend/internal/platform/server"
	"datagov/backend/internal/platform/tokenbroker"
	"datagov/backend/internal/platform/vault"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("datagov api stopped", "error", err)
		os.Exit(1)
	}
}

type runtimeOptions struct {
	CheckMigrations bool
	MigrateOnly     bool
}

func run(args []string) error {
	options, err := parseRuntimeOptions(args)
	if err != nil {
		return err
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel,
	}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dbPool, err := database.Open(ctx, cfg.Postgres)
	if err != nil {
		return err
	}
	defer dbPool.Close()

	if options.MigrateOnly {
		if err := database.RunMigrations(ctx, dbPool, cfg.Postgres.MigrationsDir); err != nil {
			return err
		}
		status, err := database.CheckMigrationStatus(ctx, dbPool, cfg.Postgres.MigrationsDir)
		if err != nil {
			return err
		}
		logger.Info("database migrations applied", "total", status.Total, "applied", status.Applied, "pending", status.Pending)
		return nil
	}

	if options.CheckMigrations {
		status, err := database.CheckMigrationStatus(ctx, dbPool, cfg.Postgres.MigrationsDir)
		if err != nil {
			return err
		}
		if status.Pending > 0 {
			return fmt.Errorf("%d pending database migration(s): %s", status.Pending, strings.Join(status.PendingVersions, ", "))
		}
		logger.Info("database migrations are up to date", "total", status.Total, "applied", status.Applied)
		return nil
	}

	if cfg.Postgres.AutoMigrate {
		if err := database.RunMigrations(ctx, dbPool, cfg.Postgres.MigrationsDir); err != nil {
			return err
		}
	}

	iamService := iam.NewService(dbPool, cfg.Auth, logger)
	if err := iamService.Bootstrap(ctx); err != nil {
		return err
	}
	// Token Broker：HMAC-SHA256 JWT 签发/验证器。
	// 当 DATAGOV_TOKEN_BROKER_SECRET 配置时构造；nil 时 vault/drift 回退到静态 token。
	var tokenBroker *tokenbroker.Broker
	if cfg.TokenBrokerSecret != "" {
		tb, err := tokenbroker.NewBroker(cfg.TokenBrokerSecret, cfg.TokenBrokerTTL, logger)
		if err != nil {
			logger.Warn("token broker construction failed; vault/drift will fall back to static tokens", "error", err)
		} else {
			tokenBroker = tb
			logger.Info("token broker configured", "ttl", cfg.TokenBrokerTTL)
		}
	}

	// Vault (mini-vault) client：仅当 DATAGOV_VAULT_ENABLED=true 时构造。
	var vaultClient *vault.Client
	if cfg.Vault.Enabled {
		if tokenBroker != nil {
			vaultClient = vault.NewClientWithBroker(cfg.Vault.Address, cfg.Vault.Token, logger, tokenBroker)
		} else {
			vaultClient = vault.NewClient(cfg.Vault.Address, cfg.Vault.Token, logger)
		}
		logger.Info("vault client configured", "addr", cfg.Vault.Address)
	}

	// Drift client：纯 HTTP 层（联邦多实例，无状态）。实例身份（endpoint+token+tags）
	// 在每次调用时由服务层从 drift_instances 表解析传入。
	// 始终构造：DataGov 始终连 Drift（含 provision 自动握手——该流程发生在「还没有 token」时，
	// 必须能调 Drift 公开端点 /api/v1/federation/handshake）。DataGov 直连仅作概念预留，不设计不编码。
	var driftClient *drift.Client
	if tokenBroker != nil {
		driftClient = drift.NewClientWithBroker(logger, tokenBroker)
	} else {
		driftClient = drift.NewClient(logger)
	}
	logger.Info("drift client configured (federation HTTP layer)")

	// Drift 联邦负载均衡策略（plan_drift_load_balancing.md）：
	// 注册表默认安装 round_robin / health_first；按 DriftConfig.LoadBalancingPolicy
	// 选具体策略；未注册时由 registry.Default fallback 到 sequential。
	lbRegistry := balancer.NewRegistry(logger, dbPool)
	lbPolicy := lbRegistry.Default(cfg.Drift.LoadBalancingPolicy)
	logger.Info("drift lb policy", "policy", lbPolicy.Name(), "configured", cfg.Drift.LoadBalancingPolicy)

	metadataService := metadata.NewService(dbPool, cfg.Sample, logger, vaultClient, driftClient, lbPolicy, cfg.Drift.DriftOnlyTest, cfg.Drift.DriftProxyMode, cfg.CredentialMasterKey)
	if err := metadataService.Bootstrap(ctx); err != nil {
		return err
	}
	// 401 自动重握手装配：Drift 重握手/重启会吊销旧 token，静态 token 静默失效。
	// 客户端收到 401 时回调 metadata 服务用持久化的 handshake_secret 重握手刷新 token
	// 并重试一次（drift_token_refresh.go）。回址推导与 server.datagovPublicEndpoint 一致。
	datagovEndpoint := strings.TrimRight(strings.TrimSpace(cfg.Drift.PublicEndpoint), "/")
	if datagovEndpoint == "" {
		datagovEndpoint = "http://" + cfg.HTTP.Addr()
	}
	metadataService.ConfigureDriftRehandshake(cfg.Drift.DatagovID, datagovEndpoint)
	driftClient.SetTokenRefresher(metadataService.RefreshDriftInstanceToken)
	// 采集调度器：30s 周期扫描到期的非手动任务，signal ctx 取消时自动退出。
	metadataService.StartCollectScheduler(ctx, 30*time.Second)
	// 联邦 bootstrap：drift_instances 表空时，用 DriftConfig env 灌入一条默认实例（向后兼容单实例部署）。
	// tags.env 从 DATAGOV_ENV 推导，供数据源按环境路由（plan §2.2 / §5.1）。
	// 仅当配置了 token 才灌默认实例（无 token 时不写入空 token 的垃圾行，改由 provision 自动纳管）。
	if cfg.Drift.Token != "" {
		bootstrapDriftInstance(ctx, dbPool, cfg, logger)
	}
	developmentService := development.NewService(dbPool, logger, driftClient, metadata.DriftExecutionAdapter{Service: metadataService})
	if err := developmentService.Bootstrap(ctx); err != nil {
		return err
	}
	aiService := ai.NewService(dbPool, cfg.AI, logger)
	if err := aiService.Bootstrap(ctx); err != nil {
		return err
	}

	redisClient := redisx.Open(cfg.Redis)
	defer func() {
		if err := redisClient.Close(); err != nil {
			logger.Warn("redis close failed", "error", err)
		}
	}()

	api := server.New(server.Dependencies{
		Config:      cfg,
		DB:          dbPool,
		Redis:       redisClient,
		Logger:      logger,
		VaultClient: vaultClient,
		DriftClient: driftClient,
		Balancer:    lbPolicy,
		TokenBroker: tokenBroker,
	})

	httpServer := &http.Server{
		Addr:              cfg.HTTP.Addr(),
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("datagov api listening", "addr", cfg.HTTP.Addr(), "env", cfg.Environment)
		serverErr <- httpServer.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutdownCtx)
	case err := <-serverErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func parseRuntimeOptions(args []string) (runtimeOptions, error) {
	flags := flag.NewFlagSet("datagov-api", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)

	var options runtimeOptions
	flags.BoolVar(&options.CheckMigrations, "check-migrations", false, "check whether all database migrations have been applied and exit")
	flags.BoolVar(&options.MigrateOnly, "migrate-only", false, "run pending database migrations and exit")

	if err := flags.Parse(args); err != nil {
		return options, err
	}
	if options.CheckMigrations && options.MigrateOnly {
		return options, errors.New("--check-migrations and --migrate-only cannot be used together")
	}
	return options, nil
}

// bootstrapDriftInstance 联邦 bootstrap：drift_instances 表为空时，用 DriftConfig env
// 灌入一条默认实例（向后兼容单实例部署）。tags.env 从 DATAGOV_ENV 推导，供数据源按环境路由。
// 多实例管理以 DB 表为准；本函数仅在首次启动（表空）时灌入一条。
func bootstrapDriftInstance(ctx context.Context, db *pgxpool.Pool, cfg config.Config, logger *slog.Logger) {
	var count int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM drift_instances WHERE deleted_at IS NULL`).Scan(&count); err != nil {
		logger.Warn("drift bootstrap: count instances failed", "error", err)
		return
	}
	if count > 0 {
		return // 已有实例，不覆盖
	}

	// endpoint：优先 Addresses 首个，回退 Address。
	endpoint := cfg.Drift.Address
	if len(cfg.Drift.Addresses) > 0 {
		endpoint = cfg.Drift.Addresses[0]
	}
	endpoint = strings.TrimRight(strings.TrimSpace(endpoint), "/")
	if endpoint == "" {
		return
	}

	// tags.env：DATAGOV_ENV → dev/prd 风格（development→dev, production→prd，其余原样小写）。
	envTag := strings.ToLower(strings.TrimSpace(cfg.Environment))
	switch envTag {
	case "development", "dev":
		envTag = "dev"
	case "production", "prod":
		envTag = "prd"
	}
	tags, _ := json.Marshal(map[string]string{"env": envTag})

	instanceID := "drift-" + envTag
	_, err := db.Exec(ctx, `
		INSERT INTO drift_instances (id, name, endpoint, token, tags, description, updated_at)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, now())
		ON CONFLICT (id) DO NOTHING
	`, instanceID, "默认 Drift 实例（"+envTag+"）", endpoint, cfg.Drift.Token, string(tags),
		"启动时由 DriftConfig 环境变量自动灌入；可在数据面集成页管理。")
	if err != nil {
		logger.Warn("drift bootstrap: insert default instance failed", "error", err)
		return
	}
	logger.Info("drift bootstrap: seeded default instance", "id", instanceID, "endpoint", endpoint, "env", envTag)
}
