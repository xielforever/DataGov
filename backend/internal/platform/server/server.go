package server

import (
	"context"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"datagov/backend/internal/modules/ai"
	"datagov/backend/internal/modules/approvals"
	"datagov/backend/internal/modules/assets"
	"datagov/backend/internal/modules/development"
	"datagov/backend/internal/modules/iam"
	"datagov/backend/internal/modules/metadata"
	systemmod "datagov/backend/internal/modules/system"
	"datagov/backend/internal/modules/tagdict"
	"datagov/backend/internal/platform/config"
	"datagov/backend/internal/platform/drift"
	"datagov/backend/internal/platform/drift/balancer"
	"datagov/backend/internal/platform/httpx"
	"datagov/backend/internal/platform/vault"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type Dependencies struct {
	Config      config.Config
	DB          *pgxpool.Pool
	Redis       *redis.Client
	Logger      *slog.Logger
	VaultClient *vault.Client // nil = 明文遗留模式
	DriftClient *drift.Client // nil = 不向 Drift 注册连接
	// Balancer Drift 联邦负载均衡策略；nil = 不启用（testViaDrift 退到 sequential）。
	Balancer balancer.Policy
}

type Server struct {
	deps        Dependencies
	mux         *http.ServeMux
	iam         *iam.Service
	assets      *assets.Service
	metadata    *metadata.Service
	development *development.Service
	ai          *ai.Service
	approvals   *approvals.Service
	system      *systemmod.Service
	tagdict     *tagdict.Service
}

func New(deps Dependencies) *Server {
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}

	server := &Server{
		deps: deps,
		mux:  http.NewServeMux(),
		iam:  iam.NewService(deps.DB, deps.Config.Auth, deps.Logger),
		assets: assets.NewService(deps.DB),
	}
	server.metadata = metadata.NewService(deps.DB, deps.Config.Sample, deps.Logger, deps.VaultClient, deps.DriftClient, deps.Balancer)
	server.development = development.NewService(deps.DB, deps.Logger, deps.DriftClient, metadata.DriftExecutionAdapter{Service: server.metadata})
	server.ai = ai.NewService(deps.DB, deps.Config.AI, deps.Logger, deps.Redis)
	server.approvals = approvals.NewService(deps.DB)
	server.system = systemmod.NewService(deps.DB)
	server.tagdict = tagdict.NewService(deps.DB)
	server.routes()
	return server
}

func (server *Server) Handler() http.Handler {
	return server.recover(server.cors(server.requestLog(server.mux)))
}

func (server *Server) routes() {
	server.mux.HandleFunc("GET /api/v1/health", server.handleHealth)
	server.mux.HandleFunc("GET /api/v1/ready", server.handleReady)
	server.mux.HandleFunc("POST /api/v1/auth/login", server.handleLogin)
	server.mux.HandleFunc("GET /api/v1/auth/me", server.handleMe)
	server.mux.HandleFunc("POST /api/v1/auth/logout", server.handleLogout)
	server.mux.HandleFunc("GET /api/v1/iam/permissions", server.handleListPermissions)
	server.mux.HandleFunc("GET /api/v1/iam/roles/{id}/permissions", server.handleGetRolePermissions)
	server.mux.HandleFunc("PUT /api/v1/iam/roles/{id}/permissions", server.handleUpdateRolePermissions)
	server.mux.HandleFunc("GET /api/v1/business-domains", server.handleListBusinessDomains)
	server.mux.HandleFunc("GET /api/v1/business-domains/options", server.handleBusinessDomainOptions)
	server.mux.HandleFunc("POST /api/v1/business-domains", server.handleCreateBusinessDomain)
	server.mux.HandleFunc("PUT /api/v1/business-domains/{id}", server.handleUpdateBusinessDomain)
	server.mux.HandleFunc("POST /api/v1/business-domains/{id}/status", server.handleUpdateBusinessDomainStatus)
	server.mux.HandleFunc("GET /api/v1/assets/core-metrics", server.handleAssetCoreMetrics)
	server.mux.HandleFunc("GET /api/v1/assets/layer-distribution", server.handleAssetLayerDistribution)
	server.mux.HandleFunc("GET /api/v1/assets/business-domains", server.handleAssetBusinessDomains)
	server.mux.HandleFunc("GET /api/v1/assets/data-sources", server.handleAssetDataSources)
	server.mux.HandleFunc("GET /api/v1/assets/growth-trend", server.handleAssetGrowthTrend)
	server.mux.HandleFunc("GET /api/v1/assets/health-metrics", server.handleAssetHealthMetrics)
	server.mux.HandleFunc("GET /api/v1/assets/hot-assets", server.handleAssetHotAssets)
	server.mux.HandleFunc("GET /api/v1/assets/pending-items", server.handleAssetPendingItems)
	server.mux.HandleFunc("GET /api/v1/assets/catalog", server.handleAssetCatalog)
	server.mux.HandleFunc("GET /api/v1/assets/catalog/{id}/detail", server.handleAssetCatalogDetail)
	server.mux.HandleFunc("GET /api/v1/assets/register-options", server.handleAssetRegisterOptions)
	server.mux.HandleFunc("POST /api/v1/assets/register", server.handleRegisterAssets)
	server.mux.HandleFunc("GET /api/v1/assets/lineage", server.handleAssetLineage)
	server.mux.HandleFunc("GET /api/v1/assets/map", server.handleAssetMap)
	server.mux.HandleFunc("GET /api/v1/metadata/data-sources", server.handleListDataSources)
	server.mux.HandleFunc("POST /api/v1/metadata/data-sources", server.handleCreateDataSource)
	server.mux.HandleFunc("POST /api/v1/metadata/data-sources/{id}/test", server.handleTestDataSource)
	server.mux.HandleFunc("POST /api/v1/metadata/data-sources/{id}/sync", server.handleSyncDataSource)
	server.mux.HandleFunc("GET /api/v1/metadata/data-sources/{id}/sync-runs", server.handleListDataSourceSyncRuns)
	server.mux.HandleFunc("POST /api/v1/metadata/data-sources/{id}/preview", server.handlePreviewDataSource)
	server.mux.HandleFunc("POST /api/v1/metadata/data-sources/{id}/status", server.handleUpdateDataSourceStatus)
	// 数据源 ↔ Drift 实例绑定管理（详情抽屉「已绑定 Drift 实例」用：查询/补绑/解绑）
	server.mux.HandleFunc("GET /api/v1/metadata/data-sources/{id}/drift-bindings", server.handleListDataSourceDriftBindings)
	server.mux.HandleFunc("POST /api/v1/metadata/data-sources/{id}/drift-bindings/{instanceId}", server.handleRegisterDataSourceDriftBinding)
	server.mux.HandleFunc("DELETE /api/v1/metadata/data-sources/{id}/drift-bindings/{instanceId}", server.handleUnbindDataSourceDriftBinding)
	server.mux.HandleFunc("GET /api/v1/metadata/drift-instances", server.handleListDriftInstances)
	server.mux.HandleFunc("GET /api/v1/metadata/supported-db-types", server.handleListSupportedDbTypes)
	server.mux.HandleFunc("POST /api/v1/metadata/drift-instances", server.handleCreateDriftInstance)
	server.mux.HandleFunc("POST /api/v1/metadata/drift-instances/provision", server.handleProvisionDriftInstance)
	server.mux.HandleFunc("PUT /api/v1/metadata/drift-instances/{id}", server.handleUpdateDriftInstance)
	server.mux.HandleFunc("DELETE /api/v1/metadata/drift-instances/{id}", server.handleDeleteDriftInstance)
	// Drift 标签词表（受控词表）：键 + 每键可选值
	server.mux.HandleFunc("GET /api/v1/system/tag-dictionary", server.handleListTagDictionary)
	server.mux.HandleFunc("GET /api/v1/system/tag-keys", server.handleListTagKeys)
	server.mux.HandleFunc("POST /api/v1/system/tag-keys", server.handleCreateTagKey)
	server.mux.HandleFunc("PUT /api/v1/system/tag-keys/{id}", server.handleUpdateTagKey)
	server.mux.HandleFunc("DELETE /api/v1/system/tag-keys/{id}", server.handleDeleteTagKey)
	server.mux.HandleFunc("GET /api/v1/system/tag-keys/{id}/values", server.handleListTagValues)
	server.mux.HandleFunc("POST /api/v1/system/tag-keys/{id}/values", server.handleCreateTagValue)
	server.mux.HandleFunc("PUT /api/v1/system/tag-values/{id}", server.handleUpdateTagValue)
	server.mux.HandleFunc("DELETE /api/v1/system/tag-values/{id}", server.handleDeleteTagValue)
	server.mux.HandleFunc("GET /api/v1/development/scripts", server.handleListScripts)
	server.mux.HandleFunc("POST /api/v1/development/scripts", server.handleCreateScript)
	server.mux.HandleFunc("PUT /api/v1/development/scripts/{id}", server.handleUpdateScript)
	server.mux.HandleFunc("POST /api/v1/development/scripts/{id}/run", server.handleRunScript)
	server.mux.HandleFunc("POST /api/v1/development/scripts/{id}/publish", server.handlePublishScript)
	server.mux.HandleFunc("GET /api/v1/development/scripts/{id}/versions", server.handleListScriptVersions)
	server.mux.HandleFunc("GET /api/v1/ai/capabilities", server.handleListAiCapabilities)
	server.mux.HandleFunc("POST /api/v1/ai/assistant/messages", server.handleAskAiAssistant)
	server.mux.HandleFunc("GET /api/v1/ai/conversations", server.handleListAiConversations)
	server.mux.HandleFunc("POST /api/v1/ai/conversations", server.handleCreateAiConversation)
	server.mux.HandleFunc("GET /api/v1/ai/conversations/{id}", server.handleGetAiConversation)
	server.mux.HandleFunc("PATCH /api/v1/ai/conversations/{id}", server.handleUpdateAiConversation)
	server.mux.HandleFunc("POST /api/v1/ai/conversations/{id}/messages", server.handleSendAiConversationMessage)
	server.mux.HandleFunc("POST /api/v1/ai/messages/{id}/regenerate", server.handleRegenerateAiMessage)
	server.mux.HandleFunc("POST /api/v1/ai/messages/{id}/feedback", server.handleFeedbackAiMessage)
	server.mux.HandleFunc("POST /api/v1/ai/behavior-events", server.handleRecordAiBehaviorEvent)
	server.mux.HandleFunc("GET /api/v1/ai/preferences", server.handleGetAiPreferences)
	server.mux.HandleFunc("PUT /api/v1/ai/preferences", server.handleUpdateAiPreferences)
	server.mux.HandleFunc("POST /api/v1/ai/context/preview", server.handlePreviewAiContext)
	server.mux.HandleFunc("GET /api/v1/ai/token-usage", server.handleAiTokenUsage)
	server.mux.HandleFunc("GET /api/v1/ai/tools", server.handleListAiTools)
	server.mux.HandleFunc("GET /api/v1/ai/observability", server.handleAiObservability)
	server.mux.HandleFunc("GET /api/v1/approvals", server.handleListApprovals)
	server.mux.HandleFunc("POST /api/v1/approvals/{id}/process", server.handleProcessApproval)
	server.mux.HandleFunc("GET /api/v1/system/user-overview", server.handleSystemUserOverview)
	server.mux.HandleFunc("GET /api/v1/system/users", server.handleListSystemUsers)
	server.mux.HandleFunc("POST /api/v1/system/users/{id}/status", server.handleUpdateSystemUserStatus)
	server.mux.HandleFunc("GET /api/v1/system/user-login-policies", server.handleUserLoginPolicies)
	server.mux.HandleFunc("GET /api/v1/system/user-org-bindings", server.handleUserOrgBindings)
	server.mux.HandleFunc("GET /api/v1/system/user-risk-accounts", server.handleUserRiskAccounts)
	server.mux.HandleFunc("POST /api/v1/system/user-risk-accounts/{id}/status", server.handleUpdateUserRiskAccountStatus)
	server.mux.HandleFunc("GET /api/v1/system/role-overview", server.handleSystemRoleOverview)
	server.mux.HandleFunc("GET /api/v1/system/roles", server.handleListSystemRoles)
	server.mux.HandleFunc("POST /api/v1/system/roles/{id}/status", server.handleUpdateSystemRoleStatus)
	server.mux.HandleFunc("GET /api/v1/system/role-permission-groups", server.handleRolePermissionGroups)
	server.mux.HandleFunc("GET /api/v1/system/role-data-scopes", server.handleRoleDataScopes)
	server.mux.HandleFunc("GET /api/v1/system/role-members", server.handleRoleMembers)
	server.mux.HandleFunc("GET /api/v1/system/role-risks", server.handleRoleRisks)
	server.mux.HandleFunc("POST /api/v1/system/role-risks/{id}/status", server.handleUpdateRoleRiskStatus)
	server.mux.HandleFunc("GET /api/v1/system/org-overview", server.handleSystemOrgOverview)
	server.mux.HandleFunc("GET /api/v1/system/orgs", server.handleListSystemOrgs)
	server.mux.HandleFunc("POST /api/v1/system/orgs/{id}/status", server.handleUpdateSystemOrgStatus)
	server.mux.HandleFunc("GET /api/v1/system/org-responsibilities", server.handleOrgResponsibilities)
	server.mux.HandleFunc("GET /api/v1/system/org-stewards", server.handleOrgStewards)
	server.mux.HandleFunc("GET /api/v1/system/org-changes", server.handleOrgChanges)
	server.mux.HandleFunc("POST /api/v1/system/org-changes/{id}/status", server.handleUpdateOrgChangeStatus)
	server.mux.HandleFunc("GET /api/v1/system/operation-log-overview", server.handleOperationLogOverview)
	server.mux.HandleFunc("GET /api/v1/system/operation-log-events", server.handleOperationLogEvents)
	server.mux.HandleFunc("POST /api/v1/system/operation-log-events/{id}/status", server.handleUpdateOperationLogEventStatus)
	server.mux.HandleFunc("GET /api/v1/system/operation-log-objects", server.handleOperationLogObjects)
	server.mux.HandleFunc("GET /api/v1/system/operation-log-diffs", server.handleOperationLogDiffs)
	server.mux.HandleFunc("GET /api/v1/system/operation-log-exports", server.handleOperationLogExports)
	server.mux.HandleFunc("POST /api/v1/system/operation-log-exports", server.handleCreateOperationLogExport)
	server.mux.HandleFunc("GET /api/v1/system/config-overview", server.handleSystemConfigOverview)
	server.mux.HandleFunc("GET /api/v1/system/drift-status", server.handleDriftStatus)
	server.mux.HandleFunc("GET /api/v1/system/config-params", server.handleSystemConfigParams)
	server.mux.HandleFunc("POST /api/v1/system/config-params/{id}/status", server.handleUpdateSystemConfigParamStatus)
	server.mux.HandleFunc("GET /api/v1/system/config-integrations", server.handleSystemConfigIntegrations)
	server.mux.HandleFunc("GET /api/v1/system/runtime-switches", server.handleSystemRuntimeSwitches)
	server.mux.HandleFunc("POST /api/v1/system/runtime-switches/{id}/status", server.handleUpdateSystemRuntimeSwitchStatus)
	server.mux.HandleFunc("GET /api/v1/system/environment-policies", server.handleSystemEnvironmentPolicies)
	server.mux.HandleFunc("GET /api/v1/system/config-changes", server.handleSystemConfigChanges)
	server.mux.HandleFunc("POST /api/v1/system/config-changes/{id}/status", server.handleUpdateSystemConfigChangeStatus)
	server.mux.HandleFunc("GET /api/v1/system/notification-overview", server.handleNotificationOverview)
	server.mux.HandleFunc("GET /api/v1/system/notification-templates", server.handleNotificationTemplates)
	server.mux.HandleFunc("POST /api/v1/system/notification-templates/{id}/status", server.handleUpdateNotificationTemplateStatus)
	server.mux.HandleFunc("GET /api/v1/system/notification-subscriptions", server.handleNotificationSubscriptions)
	server.mux.HandleFunc("GET /api/v1/system/notification-channels", server.handleNotificationChannels)
	server.mux.HandleFunc("GET /api/v1/system/notification-messages", server.handleNotificationMessages)
	server.mux.HandleFunc("POST /api/v1/system/notification-messages/{id}/status", server.handleUpdateNotificationMessageStatus)
	server.mux.HandleFunc("/", server.handleNotFound)
}

func (server *Server) handleNotFound(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	httpx.Error(w, http.StatusNotFound, 404, "API route not found")
}

func (server *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && (strings.HasPrefix(origin, "http://127.0.0.1:") || strings.HasPrefix(origin, "http://localhost:")) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (server *Server) requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := time.Now()
		next.ServeHTTP(w, r)
		server.deps.Logger.Info("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"duration_ms", time.Since(startedAt).Milliseconds(),
		)
	})
}

func (server *Server) recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				server.deps.Logger.Error("panic recovered", "error", err, "stack", string(debug.Stack()))
				httpx.Error(w, http.StatusInternalServerError, 500, "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func checkWithTimeout(parent context.Context, timeout time.Duration, check func(context.Context) error) (string, int64, string) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	startedAt := time.Now()
	err := check(ctx)
	latencyMs := time.Since(startedAt).Milliseconds()
	if err != nil {
		return "error", latencyMs, err.Error()
	}
	return "ok", latencyMs, ""
}
