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
	"datagov/backend/internal/platform/idutil"
	"datagov/backend/internal/platform/tokenbroker"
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
	// TokenBroker signs and verifies HMAC-SHA256 JWT tokens for service-to-service identity.
	// nil = 未配置（DATAGOV_TOKEN_BROKER_SECRET 为空）；消费端应优雅回退。
	TokenBroker *tokenbroker.Broker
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
		deps:   deps,
		mux:    http.NewServeMux(),
		iam:    iam.NewService(deps.DB, deps.Config.Auth, deps.Logger),
		assets: assets.NewService(deps.DB),
	}
	server.metadata = metadata.NewService(deps.DB, deps.Config.Sample, deps.Logger, deps.VaultClient, deps.DriftClient, deps.Balancer, deps.Config.Drift.DriftOnlyTest, deps.Config.Drift.DriftProxyMode, deps.Config.CredentialMasterKey)
	server.development = development.NewService(deps.DB, deps.Logger, deps.DriftClient, metadata.DriftExecutionAdapter{Service: server.metadata})
	server.ai = ai.NewService(deps.DB, deps.Config.AI, deps.Logger, deps.Redis)
	server.approvals = approvals.NewService(deps.DB)
	server.system = systemmod.NewService(deps.DB)
	server.tagdict = tagdict.NewService(deps.DB)
	if deps.Config.TokenBrokerSecret != "" {
		tb, err := tokenbroker.NewBroker(deps.Config.TokenBrokerSecret, deps.Config.TokenBrokerTTL, deps.Logger)
		if err != nil {
			deps.Logger.Warn("token broker construction failed; service-to-service token support disabled", "error", err)
		} else {
			server.deps.TokenBroker = tb
			deps.Logger.Info("token broker configured", "ttl", deps.Config.TokenBrokerTTL)
		}
	}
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
	// Metadata expansion — 查询 / 维护工作台 / 模型 / 采集（FE_NO_BE 批次 1）
	server.mux.HandleFunc("GET /api/v1/metadata/query", server.handleMetadataQueryData)
	server.mux.HandleFunc("GET /api/v1/metadata/maintain", server.handleMetadataMaintainData)
	server.mux.HandleFunc("GET /api/v1/metadata/models", server.handleListMetadataModels)
	server.mux.HandleFunc("PUT /api/v1/metadata/models/{id}", server.handleUpdateMetadataModel)
	server.mux.HandleFunc("GET /api/v1/metadata/collect-tasks", server.handleListCollectTasks)
	server.mux.HandleFunc("POST /api/v1/metadata/collect-tasks", server.handleCreateCollectTask)
	server.mux.HandleFunc("PUT /api/v1/metadata/collect-tasks/{id}", server.handleUpdateCollectTask)
	server.mux.HandleFunc("POST /api/v1/metadata/collect-tasks/{id}/status", server.handleUpdateCollectTaskStatus)
	server.mux.HandleFunc("POST /api/v1/metadata/collect-tasks/{id}/run", server.handleRunCollectTask)
	server.mux.HandleFunc("GET /api/v1/metadata/collect-records", server.handleListCollectRecords)
	server.mux.HandleFunc("GET /api/v1/metadata/collect-rules", server.handleListCollectRules)
	server.mux.HandleFunc("POST /api/v1/metadata/collect-rules", server.handleCreateCollectRule)
	server.mux.HandleFunc("PUT /api/v1/metadata/collect-rules/{id}", server.handleUpdateCollectRule)
	server.mux.HandleFunc("DELETE /api/v1/metadata/collect-rules/{id}", server.handleDeleteCollectRule)
	server.mux.HandleFunc("POST /api/v1/metadata/collect-rules/{id}/toggle", server.handleToggleCollectRule)
	// Filter options — 8 类共享筛选下拉（FE_NO_BE 批次 1）
	server.mux.HandleFunc("GET /api/v1/filter-options/{category}", server.handleListFilterOptions)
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
	// Task Development — orchestration
	server.mux.HandleFunc("GET /api/v1/development/orchestrations", server.handleListOrchestrations)
	server.mux.HandleFunc("POST /api/v1/development/orchestrations", server.handleCreateOrchestration)
	server.mux.HandleFunc("GET /api/v1/development/orchestrations/{id}", server.handleGetOrchestration)
	server.mux.HandleFunc("PUT /api/v1/development/orchestrations/{id}", server.handleUpdateOrchestration)
	server.mux.HandleFunc("DELETE /api/v1/development/orchestrations/{id}", server.handleDeleteOrchestration)
	server.mux.HandleFunc("POST /api/v1/development/orchestrations/{id}/run", server.handleRunOrchestration)
	server.mux.HandleFunc("POST /api/v1/development/orchestrations/{id}/stop", server.handleStopOrchestration)
	server.mux.HandleFunc("POST /api/v1/development/orchestrations/{id}/status", server.handleUpdateOrchestrationStatus)
	server.mux.HandleFunc("GET /api/v1/development/orchestrations/{id}/dag-nodes", server.handleListDagNodes)
	server.mux.HandleFunc("GET /api/v1/development/orchestrations/{id}/dag-run-history", server.handleListDagRunHistory)
	// Task Orchestration — 无 id 回退变体（前端 orchestrationId 为空时调用，字面量路径优先匹配）
	server.mux.HandleFunc("GET /api/v1/development/orchestrations/dag-nodes", server.handleListDagNodesAggregate)
	server.mux.HandleFunc("GET /api/v1/development/orchestrations/dag-run-history", server.handleListDagRunHistoryAll)
	// Data Development — 数据建模 / 数据同步 / 实时计算（FE_NO_BE 批次 2）
	server.mux.HandleFunc("GET /api/v1/development/models", server.handleListDevModels)
	server.mux.HandleFunc("POST /api/v1/development/models", server.handleCreateDevModel)
	server.mux.HandleFunc("PUT /api/v1/development/models/{id}", server.handleUpdateDevModel)
	server.mux.HandleFunc("DELETE /api/v1/development/models/{id}", server.handleDeleteDevModel)
	server.mux.HandleFunc("POST /api/v1/development/models/{id}/status", server.handleUpdateDevModelStatus)
	server.mux.HandleFunc("POST /api/v1/development/models/{id}/sync", server.handleApplyDevModelSync)
	server.mux.HandleFunc("GET /api/v1/development/models/{id}/sync-logs", server.handleListDevModelSyncLogs)
	server.mux.HandleFunc("GET /api/v1/development/sync-overview", server.handleDevSyncOverview)
	server.mux.HandleFunc("GET /api/v1/development/sync-tasks", server.handleListDevSyncTasks)
	server.mux.HandleFunc("POST /api/v1/development/sync-tasks/{id}/status", server.handleUpdateDevSyncTaskStatus)
	server.mux.HandleFunc("GET /api/v1/development/sync-logs", server.handleListDevSyncLogs)
	server.mux.HandleFunc("GET /api/v1/development/flink-overview", server.handleDevFlinkOverview)
	server.mux.HandleFunc("GET /api/v1/development/flink-tasks", server.handleListDevFlinkTasks)
	server.mux.HandleFunc("POST /api/v1/development/flink-tasks/{id}/status", server.handleUpdateDevFlinkTaskStatus)
	// Dashboard — 首页看板（FE_NO_BE 批次 2）
	server.mux.HandleFunc("GET /api/v1/dashboard/stats", server.handleDashboardStats)
	server.mux.HandleFunc("GET /api/v1/dashboard/recent-tables", server.handleDashboardRecentTables)
	server.mux.HandleFunc("GET /api/v1/dashboard/quality-trends", server.handleDashboardQualityTrends)
	server.mux.HandleFunc("GET /api/v1/dashboard/tasks", server.handleDashboardTasks)
	// Task Development — DAG runs
	server.mux.HandleFunc("GET /api/v1/development/orch/dag-runs", server.handleListDagRuns)
	server.mux.HandleFunc("POST /api/v1/development/orch/dag-runs", server.handleTriggerDagRun)
	server.mux.HandleFunc("GET /api/v1/development/orch/dag-runs/{id}", server.handleGetDagRun)
	// Task Development — schedules
	server.mux.HandleFunc("GET /api/v1/development/schedules", server.handleListSchedules)
	server.mux.HandleFunc("POST /api/v1/development/schedules", server.handleCreateSchedule)
	server.mux.HandleFunc("PUT /api/v1/development/schedules/{id}", server.handleUpdateSchedule)
	server.mux.HandleFunc("DELETE /api/v1/development/schedules/{id}", server.handleDeleteSchedule)
	server.mux.HandleFunc("POST /api/v1/development/schedules/{id}/toggle", server.handleToggleSchedule)
	server.mux.HandleFunc("GET /api/v1/development/schedules/{id}/tasks", server.handleListScheduleTasks)
	server.mux.HandleFunc("POST /api/v1/development/schedules/{id}/tasks", server.handleAddScheduleTask)
	server.mux.HandleFunc("DELETE /api/v1/development/schedules/{id}/tasks/{taskId}", server.handleRemoveScheduleTask)
	server.mux.HandleFunc("GET /api/v1/development/schedule-overview", server.handleScheduleOverview)
	server.mux.HandleFunc("POST /api/v1/development/schedules/{id}/status", server.handleUpdateScheduleStatus)
	server.mux.HandleFunc("POST /api/v1/development/schedules/{id}/run", server.handleRunSchedule)
	server.mux.HandleFunc("GET /api/v1/development/schedule-dependencies", server.handleListScheduleDependencies)
	server.mux.HandleFunc("GET /api/v1/development/schedule-calendars", server.handleListScheduleCalendars)
	server.mux.HandleFunc("GET /api/v1/development/schedule-backfills", server.handleListScheduleBackfills)
	server.mux.HandleFunc("POST /api/v1/development/schedule-backfills", server.handleCreateScheduleBackfill)
	// Task Development — ops
	server.mux.HandleFunc("GET /api/v1/development/ops/instances", server.handleListOpsInstances)
	server.mux.HandleFunc("POST /api/v1/development/ops/instances/{id}/rerun", server.handleRerunInstance)
	server.mux.HandleFunc("POST /api/v1/development/ops/instances/{id}/stop", server.handleStopInstance)
	server.mux.HandleFunc("GET /api/v1/development/ops/alerts", server.handleListOpsAlerts)
	server.mux.HandleFunc("GET /api/v1/development/ops/queues", server.handleListOpsQueues)
	server.mux.HandleFunc("GET /api/v1/development/ops/overview", server.handleOpsOverview)
	server.mux.HandleFunc("GET /api/v1/development/ops/recovery-plans", server.handleListRecoveryPlans)
	server.mux.HandleFunc("POST /api/v1/development/ops/recovery-plans/{id}/status", server.handleUpdateRecoveryPlanStatus)
	server.mux.HandleFunc("POST /api/v1/development/ops/alerts/{id}/status", server.handleUpdateAlertStatus)
	// Task Development — logs & notifications
	server.mux.HandleFunc("GET /api/v1/development/logs", server.handleListTaskLogs)
	server.mux.HandleFunc("GET /api/v1/development/notifications", server.handleListTaskNotifications)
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
	// Home
	server.mux.HandleFunc("GET /api/v1/home/governance-overview", server.handleGovernanceOverview)
	// Quality Rules
	server.mux.HandleFunc("GET /api/v1/quality/rules", server.handleListQualityRules)
	server.mux.HandleFunc("POST /api/v1/quality/rules", server.handleCreateQualityRule)
	server.mux.HandleFunc("POST /api/v1/quality/rules/{id}/status", server.handleUpdateQualityRuleStatus)
	server.mux.HandleFunc("GET /api/v1/quality/rule-templates", server.handleListQualityRuleTemplates)
	// Quality Check
	server.mux.HandleFunc("GET /api/v1/quality/check-batches", server.handleListQualityCheckBatches)
	server.mux.HandleFunc("POST /api/v1/quality/check-batches", server.handleCreateQualityCheckBatch)
	server.mux.HandleFunc("GET /api/v1/quality/check-issues", server.handleListQualityCheckIssues)
	server.mux.HandleFunc("POST /api/v1/quality/check-issues/{id}/status", server.handleUpdateQualityIssueStatus)
	// Quality Monitor
	server.mux.HandleFunc("GET /api/v1/quality/monitor-overview", server.handleQualityMonitorOverview)
	server.mux.HandleFunc("GET /api/v1/quality/monitor-trends", server.handleQualityMonitorTrends)
	server.mux.HandleFunc("GET /api/v1/quality/monitor-alerts", server.handleListQualityMonitorAlerts)
	server.mux.HandleFunc("GET /api/v1/quality/monitor-rule-health", server.handleQualityMonitorRuleHealth)
	server.mux.HandleFunc("POST /api/v1/quality/monitor-alerts/{id}/status", server.handleUpdateQualityMonitorAlertStatus)
	// Quality Report
	server.mux.HandleFunc("GET /api/v1/quality/report-overview", server.handleQualityReportOverview)
	server.mux.HandleFunc("GET /api/v1/quality/report-trends", server.handleQualityReportTrends)
	server.mux.HandleFunc("GET /api/v1/quality/report-domains", server.handleQualityReportDomains)
	server.mux.HandleFunc("GET /api/v1/quality/report-issues", server.handleQualityReportIssues)
	server.mux.HandleFunc("GET /api/v1/quality/report-remediation", server.handleQualityReportRemediation)
	server.mux.HandleFunc("GET /api/v1/quality/reports", server.handleListQualityReports)
	server.mux.HandleFunc("POST /api/v1/quality/reports", server.handleCreateQualityReport)
	server.mux.HandleFunc("POST /api/v1/quality/reports/{id}/export", server.handleExportQualityReport)
	// Quality Metrics（FE_NO_BE 批次 3：指标管理归入质量域）
	server.mux.HandleFunc("GET /api/v1/quality/metrics", server.handleListQualityMetrics)
	server.mux.HandleFunc("POST /api/v1/quality/metrics", server.handleCreateQualityMetric)
	server.mux.HandleFunc("GET /api/v1/quality/metric-overview", server.handleQualityMetricOverview)
	server.mux.HandleFunc("POST /api/v1/quality/metrics/{id}/status", server.handleUpdateQualityMetricStatus)
	server.mux.HandleFunc("GET /api/v1/quality/metric-categories", server.handleQualityMetricCategories)
	// Service — API 服务 / 数据共享（FE_NO_BE 批次 3）
	server.mux.HandleFunc("GET /api/v1/service/api-overview", server.handleServiceApiOverview)
	server.mux.HandleFunc("GET /api/v1/service/apis", server.handleListServiceApis)
	server.mux.HandleFunc("POST /api/v1/service/apis", server.handleCreateServiceApi)
	server.mux.HandleFunc("POST /api/v1/service/apis/{id}/status", server.handleUpdateServiceApiStatus)
	server.mux.HandleFunc("GET /api/v1/service/sharing-overview", server.handleServiceSharingOverview)
	server.mux.HandleFunc("GET /api/v1/service/shares", server.handleListServiceShares)
	server.mux.HandleFunc("POST /api/v1/service/shares/{id}/apply", server.handleApplyServiceShare)
	// Ops — 运维监控（FE_NO_BE 批次 3）
	server.mux.HandleFunc("GET /api/v1/ops/services", server.handleListOpsServices)
	server.mux.HandleFunc("GET /api/v1/ops/alerts", server.handleListOpsMonitorAlerts)
	server.mux.HandleFunc("POST /api/v1/ops/alerts/{id}/resolve", server.handleResolveOpsAlert)
	// Security — level (安全分级)
	server.mux.HandleFunc("GET /api/v1/security/level-overview", server.handleSecurityLevelOverview)
	server.mux.HandleFunc("GET /api/v1/security/level-distribution", server.handleSecurityLevelDistribution)
	server.mux.HandleFunc("GET /api/v1/security/level-rules", server.handleListSecurityLevelRules)
	server.mux.HandleFunc("GET /api/v1/security/level-assets", server.handleListSecurityLevelAssets)
	server.mux.HandleFunc("GET /api/v1/security/level-reviews", server.handleListSecurityLevelReviews)
	server.mux.HandleFunc("POST /api/v1/security/level-reviews/{id}/status", server.handleUpdateSecurityLevelReviewStatus)
	// Security — sensitive scan (敏感扫描)
	server.mux.HandleFunc("GET /api/v1/security/sensitive-scan-overview", server.handleSensitiveScanOverview)
	server.mux.HandleFunc("GET /api/v1/security/sensitive-scan-tasks", server.handleListSensitiveScanTasks)
	server.mux.HandleFunc("POST /api/v1/security/sensitive-scan-tasks", server.handleCreateSensitiveScanTask)
	server.mux.HandleFunc("GET /api/v1/security/sensitive-scan-rules", server.handleListSensitiveScanRules)
	server.mux.HandleFunc("GET /api/v1/security/sensitive-scan-findings", server.handleListSensitiveScanFindings)
	server.mux.HandleFunc("POST /api/v1/security/sensitive-scan-findings/{id}/status", server.handleUpdateSensitiveFindingStatus)
	// Security — data mask (数据脱敏)
	server.mux.HandleFunc("GET /api/v1/security/data-mask-overview", server.handleDataMaskOverview)
	server.mux.HandleFunc("GET /api/v1/security/data-mask-policies", server.handleListDataMaskPolicies)
	server.mux.HandleFunc("POST /api/v1/security/data-mask-policies/{id}/status", server.handleUpdateDataMaskPolicyStatus)
	server.mux.HandleFunc("GET /api/v1/security/data-mask-rules", server.handleListDataMaskRules)
	server.mux.HandleFunc("GET /api/v1/security/data-mask-validations", server.handleListDataMaskValidations)
	// Security — access control (访问控制)
	server.mux.HandleFunc("GET /api/v1/security/access-overview", server.handleAccessControlOverview)
	server.mux.HandleFunc("GET /api/v1/security/access-policies", server.handleListAccessPolicies)
	server.mux.HandleFunc("GET /api/v1/security/access-applications", server.handleListAccessApplications)
	server.mux.HandleFunc("POST /api/v1/security/access-applications/{id}/process", server.handleProcessAccessApplication)
	server.mux.HandleFunc("GET /api/v1/security/access-grants", server.handleListAccessGrants)
	server.mux.HandleFunc("POST /api/v1/security/access-grants/{id}/revoke", server.handleRevokeAccessGrant)
	server.mux.HandleFunc("GET /api/v1/security/access-risks", server.handleListAccessRisks)
	// Security — audit log (审计日志)
	server.mux.HandleFunc("GET /api/v1/security/audit-overview", server.handleAuditLogOverview)
	server.mux.HandleFunc("GET /api/v1/security/audit-events", server.handleListAuditEvents)
	server.mux.HandleFunc("GET /api/v1/security/audit-risks", server.handleListAuditRisks)
	server.mux.HandleFunc("POST /api/v1/security/audit-risks/{id}/status", server.handleUpdateAuditRiskStatus)
	server.mux.HandleFunc("GET /api/v1/security/audit-exports", server.handleListAuditExports)
	server.mux.HandleFunc("POST /api/v1/security/audit-exports", server.handleCreateAuditExport)
	server.mux.HandleFunc("GET /api/v1/security/audit-retention-policies", server.handleAuditRetentionPolicies)
	// Standard — definitions
	server.mux.HandleFunc("POST /api/v1/standard/definitions/import", server.handleImportStandardDefinitions)
	server.mux.HandleFunc("GET /api/v1/standard/definitions", server.handleListStandardDefinitions)
	server.mux.HandleFunc("POST /api/v1/standard/definitions", server.handleCreateStandardDefinition)
	server.mux.HandleFunc("PUT /api/v1/standard/definitions/{id}", server.handleUpdateStandardDefinition)
	server.mux.HandleFunc("POST /api/v1/standard/definitions/{id}/offline", server.handleOfflineStandardDefinition)
	// Standard — mappings (rescan before parameterized)
	server.mux.HandleFunc("POST /api/v1/standard/mappings/rescan", server.handleRescanStandardMappings)
	server.mux.HandleFunc("POST /api/v1/standard/mappings", server.handleCreateStandardMapping)
	server.mux.HandleFunc("GET /api/v1/standard/mappings", server.handleListStandardMappings)
	server.mux.HandleFunc("POST /api/v1/standard/mappings/{id}/status", server.handleUpdateStandardMappingStatus)
	// Standard — evaluations (run/export before listing)
	server.mux.HandleFunc("POST /api/v1/standard/evaluations/run", server.handleRunStandardEvaluation)
	server.mux.HandleFunc("POST /api/v1/standard/evaluations/export", server.handleExportStandardEvaluation)
	server.mux.HandleFunc("GET /api/v1/standard/evaluations", server.handleListStandardEvaluations)
	// Standard — codes (import before parameterized)
	server.mux.HandleFunc("POST /api/v1/standard/codes/import", server.handleImportCodeSets)
	server.mux.HandleFunc("GET /api/v1/standard/codes", server.handleListCodeSets)
	server.mux.HandleFunc("POST /api/v1/standard/codes", server.handleCreateCodeSet)
	server.mux.HandleFunc("PUT /api/v1/standard/codes/{id}", server.handleUpdateCodeSet)
	server.mux.HandleFunc("DELETE /api/v1/standard/codes/{id}", server.handleDeleteCodeSet)
	server.mux.HandleFunc("POST /api/v1/standard/codes/{id}/clone", server.handleCloneCodeSet)
	// Standard — code values (nested under code sets)
	server.mux.HandleFunc("GET /api/v1/standard/codes/{code}/values", server.handleListCodeValues)
	server.mux.HandleFunc("POST /api/v1/standard/codes/{code}/values", server.handleCreateCodeValue)
	server.mux.HandleFunc("PUT /api/v1/standard/codes/{code}/values/{id}", server.handleUpdateCodeValue)
	server.mux.HandleFunc("DELETE /api/v1/standard/codes/{code}/values/{id}", server.handleDeleteCodeValue)
	server.mux.HandleFunc("/", server.handleNotFound)
}

func (server *Server) handleNotFound(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	httpx.Error(w, http.StatusNotFound, 404, "API route not found")
}

// ── Task Development — row types ─────────────────────────────────

type taskOrchestrationRow struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	TaskCount   int        `json:"taskCount"`
	Cron        string     `json:"cron"`
	AvgDuration string     `json:"avgDuration"`
	LastRun     *time.Time `json:"lastRun"`
	LastStatus  string     `json:"lastStatus"`
	Owner       string     `json:"owner"`
	Department  string     `json:"department"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

type taskScheduleRow struct {
	ID            string     `json:"id"`
	OrchID        *string    `json:"orchestrationId"`
	Name          string     `json:"name"`
	TaskCode      string     `json:"taskCode"`
	TaskType      string     `json:"taskType"`
	Status        string     `json:"status"`
	LastRunStatus string     `json:"lastRunStatus"`
	Priority      string     `json:"priority"`
	Owner         string     `json:"owner"`
	Domain        string     `json:"domain"`
	Cron          string     `json:"cron"`
	Cycle         string     `json:"cycle"`
	NextRunAt     *time.Time `json:"nextRunTime"`
	LastRunAt     *time.Time `json:"lastRunAt"`
	AvgDuration   string     `json:"avgDuration"`
	ResourceGroup string     `json:"resourceGroup"`
	Description   string     `json:"description"`
	ScheduleType  string     `json:"scheduleType"`
	Enabled       bool       `json:"enabled"`
	TaskCount     int        `json:"taskCount"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

type taskDagRunRow struct {
	ID              string     `json:"id"`
	OrchestrationID string     `json:"orchestrationId"`
	Status          string     `json:"status"`
	StartedAt       *time.Time `json:"startTime"`
	FinishedAt      *time.Time `json:"endTime"`
	DurationMs      int64      `json:"duration"`
	TriggeredBy     string     `json:"triggeredBy"`
	RunType         string     `json:"runType"`
	ErrorMessage    string     `json:"errorMessage"`
	RetryCount      int        `json:"retryCount"`
	MaxRetries      int        `json:"maxRetries"`
	TasksTotal      int        `json:"tasksTotal"`
	TasksSuccess    int        `json:"tasksSuccess"`
	TasksFailed     int        `json:"tasksFailed"`
	CreatedAt       time.Time  `json:"createdAt"`
}

type taskInstanceRow struct {
	ID              string     `json:"id"`
	ScheduleID      *string    `json:"scheduleId"`
	OrchestrationID *string    `json:"orchestrationId"`
	DagRunID        *string    `json:"dagRunId"`
	Name            string     `json:"name"`
	TaskName        string     `json:"taskName"`
	InstanceID      string     `json:"instanceId"`
	BizDate         string     `json:"bizDate"`
	Status          string     `json:"status"`
	Type            string     `json:"type"`
	Priority        string     `json:"priority"`
	Owner           string     `json:"owner"`
	ResourceGroup   string     `json:"resourceGroup"`
	StartedAt       *time.Time `json:"startTime"`
	FinishedAt      *time.Time `json:"endTime"`
	DurationMs      int64      `json:"duration"`
	RetryCount      int        `json:"retryCount"`
	MaxRetries      int        `json:"maxRetries"`
	ErrorMessage    string     `json:"errorMessage"`
	Output          string     `json:"output"`
	TaskOrder       int        `json:"taskOrder"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

type taskOpsAlertRow struct {
	ID            string     `json:"id"`
	InstanceID    *string    `json:"instanceId"`
	Type          string     `json:"type"`
	Name          string     `json:"name"`
	Severity      string     `json:"severity"`
	Condition     string     `json:"condition"`
	Channels      string     `json:"channels"`
	Subscribers   int        `json:"subscribers"`
	Message       string     `json:"message"`
	Status        string     `json:"status"`
	Acknowledged  bool       `json:"acknowledged"`
	LastTriggered *time.Time `json:"lastTriggered"`
	CreatedAt     time.Time  `json:"createdAt"`
}

type taskResourceQueueRow struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Status         string    `json:"status"`
	Running        int       `json:"running"`
	Waiting        int       `json:"waiting"`
	Capacity       int       `json:"capacity"`
	AvailableSlots int       `json:"availableSlots"`
	MaxSlots       int       `json:"maxSlots"`
	QueueType      string    `json:"queueType"`
	CurrentLoad    int       `json:"currentLoad"`
	Description    string    `json:"description"`
	Owner          string    `json:"owner"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type taskScheduleTaskRow struct {
	ID         string    `json:"id"`
	ScheduleID string    `json:"scheduleId"`
	TaskName   string    `json:"taskName"`
	TaskType   string    `json:"taskType"`
	TaskConfig any       `json:"taskConfig"`
	TaskOrder  int       `json:"taskOrder"`
	DependsOn  string    `json:"dependsOn"`
	CreatedAt  time.Time `json:"createdAt"`
}

type taskLogRow struct {
	ID         string    `json:"id"`
	InstanceID string    `json:"instanceId"`
	Level      string    `json:"level"`
	Message    string    `json:"message"`
	LoggedAt   time.Time `json:"loggedAt"`
	Source     string    `json:"source"`
}

type taskNotificationRow struct {
	ID         string    `json:"id"`
	TaskID     string    `json:"taskId"`
	Channel    string    `json:"channel"`
	Recipients string    `json:"recipients"`
	Template   string    `json:"template"`
	Enabled    bool      `json:"enabled"`
	CreatedAt  time.Time `json:"createdAt"`
}

// ── Quality module — row types ───────────────────────────────────

type qualityRuleRow struct {
	ID              string    `json:"id"`
	Code            string    `json:"code"`
	Name            string    `json:"name"`
	Category        string    `json:"category"`
	Severity        string    `json:"severity"`
	Status          string    `json:"status"`
	Owner           string    `json:"owner"`
	Domain          string    `json:"domain"`
	DataSource      string    `json:"dataSource"`
	TableName       string    `json:"tableName"`
	FieldName       string    `json:"fieldName"`
	CheckExpression string    `json:"checkExpression"`
	Threshold       string    `json:"threshold"`
	Schedule        string    `json:"schedule"`
	LastRun         string    `json:"lastRun"`
	PassRate        float64   `json:"passRate"`
	IssueCount      int       `json:"issueCount"`
	BoundObjects    int       `json:"boundObjects"`
	Description     string    `json:"description"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type qualityCheckBatchRow struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	RuleIds   []string  `json:"ruleIds"`
	Schedule  string    `json:"schedule"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type qualityCheckIssueRow struct {
	ID        string    `json:"id"`
	BatchID   string    `json:"batchId"`
	RuleID    string    `json:"ruleId"`
	TableName string    `json:"tableName"`
	FieldName string    `json:"fieldName"`
	IssueDesc string    `json:"issueDesc"`
	Severity  string    `json:"severity"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type qualityMonitorAlertRow struct {
	ID        string    `json:"id"`
	RuleID    string    `json:"ruleId"`
	AlertType string    `json:"alertType"`
	Message   string    `json:"message"`
	Severity  string    `json:"severity"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type qualityReportRow struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Period    string    `json:"period"`
	Domains   []string  `json:"domains"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

// qualityMetricRow 已迁至 service_ops_expansion.go（批次 3 页面契约增强）。

// ── Security module — row types ───────────────────────────────────

type securityLevelRuleRow struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Level       string    `json:"level"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	Owner       string    `json:"owner"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type securityLevelAssetRow struct {
	ID           string     `json:"id"`
	AssetName    string     `json:"assetName"`
	AssetType    string     `json:"assetType"`
	CurrentLevel string     `json:"currentLevel"`
	TargetLevel  string     `json:"targetLevel"`
	Domain       string     `json:"domain"`
	DataSource   string     `json:"dataSource"`
	Owner        string     `json:"owner"`
	Status       string     `json:"status"`
	ClassifiedAt *time.Time `json:"classifiedAt"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

type securityLevelReviewRow struct {
	ID         string     `json:"id"`
	AssetID    string     `json:"assetId"`
	FromLevel  string     `json:"fromLevel"`
	ToLevel    string     `json:"toLevel"`
	Reason     string     `json:"reason"`
	Status     string     `json:"status"`
	Reviewer   string     `json:"reviewer"`
	ReviewedAt *time.Time `json:"reviewedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type sensitiveScanTaskRow struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	ScanType   string     `json:"scanType"`
	Target     string     `json:"target"`
	Status     string     `json:"status"`
	Progress   int        `json:"progress"`
	FoundCount int        `json:"foundCount"`
	StartedAt  *time.Time `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type sensitiveScanRuleRow struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Category  string    `json:"category"`
	Pattern   string    `json:"pattern"`
	Severity  string    `json:"severity"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"createdAt"`
}

type sensitiveScanFindingRow struct {
	ID        string    `json:"id"`
	TaskID    string    `json:"taskId"`
	RuleID    string    `json:"ruleId"`
	TableName string    `json:"tableName"`
	FieldName string    `json:"fieldName"`
	Finding   string    `json:"finding"`
	Severity  string    `json:"severity"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type dataMaskPolicyRow struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	MaskType   string    `json:"maskType"`
	DataSource string    `json:"dataSource"`
	TableName  string    `json:"tableName"`
	FieldName  string    `json:"fieldName"`
	Status     string    `json:"status"`
	Owner      string    `json:"owner"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type dataMaskRuleRow struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Algorithm   string    `json:"algorithm"`
	Pattern     string    `json:"pattern"`
	Description string    `json:"description"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"createdAt"`
}

type dataMaskValidationRow struct {
	ID          string    `json:"id"`
	PolicyID    string    `json:"policyId"`
	ValidatedBy string    `json:"validatedBy"`
	Status      string    `json:"status"`
	Result      string    `json:"result"`
	CreatedAt   time.Time `json:"createdAt"`
}

type accessPolicyRow struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	PolicyType string    `json:"policyType"`
	Resource   string    `json:"resource"`
	Action     string    `json:"action"`
	Effect     string    `json:"effect"`
	Priority   int       `json:"priority"`
	Status     string    `json:"status"`
	Owner      string    `json:"owner"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type accessApplicationRow struct {
	ID         string     `json:"id"`
	Applicant  string     `json:"applicant"`
	Resource   string     `json:"resource"`
	Action     string     `json:"action"`
	Reason     string     `json:"reason"`
	Status     string     `json:"status"`
	Reviewer   string     `json:"reviewer"`
	ReviewedAt *time.Time `json:"reviewedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type accessGrantRow struct {
	ID            string     `json:"id"`
	ApplicationID string     `json:"applicationId"`
	UserName      string     `json:"userName"`
	Resource      string     `json:"resource"`
	Permission    string     `json:"permission"`
	Status        string     `json:"status"`
	GrantedAt     time.Time  `json:"grantedAt"`
	ExpiresAt     *time.Time `json:"expiresAt"`
	RevokedAt     *time.Time `json:"revokedAt"`
	CreatedAt     time.Time  `json:"createdAt"`
}

type accessRiskRow struct {
	ID          string    `json:"id"`
	RiskType    string    `json:"riskType"`
	Description string    `json:"description"`
	Severity    string    `json:"severity"`
	Source      string    `json:"source"`
	Status      string    `json:"status"`
	DetectedAt  time.Time `json:"detectedAt"`
	CreatedAt   time.Time `json:"createdAt"`
}

type auditEventRow struct {
	ID           string    `json:"id"`
	ActorID      string    `json:"actorId"`
	ActorName    string    `json:"operator"`
	Action       string    `json:"action"`
	ResourceType string    `json:"eventType"`
	ResourceID   string    `json:"target"`
	Details      string    `json:"detail"`
	IPAddress    string    `json:"clientIp"`
	CreatedAt    time.Time `json:"createdAt"`
}

type auditRiskRow struct {
	ID          string    `json:"id"`
	EventID     string    `json:"eventId"`
	RiskType    string    `json:"riskType"`
	Description string    `json:"description"`
	Severity    string    `json:"severity"`
	Status      string    `json:"status"`
	AssignedTo  string    `json:"assignedTo"`
	CreatedAt   time.Time `json:"createdAt"`
}

type auditExportRow struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Format    string    `json:"format"`
	Filter    string    `json:"filter"`
	Status    string    `json:"status"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
}

// ── Standard module — row types ───────────────────────────────────

type standardDefinitionRow struct {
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

type standardMappingRow struct {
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

type standardEvaluationRow struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Period            string    `json:"period"`
	CoverageRate      float64   `json:"coverageRate"`
	MappingScore      float64   `json:"mappingScore"`
	ComplianceScore   float64   `json:"complianceScore"`
	Score             float64   `json:"score"`
	Status            string    `json:"status"`
	MappedCount       int       `json:"mappedCount"`
	UnmappedCount     int       `json:"unmappedCount"`
	CompliantCount    int       `json:"compliantCount"`
	NonCompliantCount int       `json:"nonCompliantCount"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

type standardCodeSetRow struct {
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

type standardCodeValueRow struct {
	ID          string    `json:"id"`
	CodeSetID   string    `json:"codeSetId"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	SortOrder   int       `json:"sortOrder"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// ── Task Development — orchestration handlers ────────────────────

func (server *Server) handleListOrchestrations(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, name, description, status, task_count, cron, avg_duration, last_run, last_status, owner, department, created_at, updated_at FROM task_orchestrations ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list orchestrations failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询编排列表失败")
		return
	}
	defer rows.Close()

	items := make([]taskOrchestrationRow, 0)
	for rows.Next() {
		var row taskOrchestrationRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Description, &row.Status, &row.TaskCount, &row.Cron, &row.AvgDuration, &row.LastRun, &row.LastStatus, &row.Owner, &row.Department, &row.CreatedAt, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan orchestration failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析编排数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateOrchestration(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Cron        string `json:"cron"`
		Owner       string `json:"owner"`
		Department  string `json:"department"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "编排请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "编排名称不能为空")
		return
	}

	id := idutil.New("orch")
	now := time.Now().UTC()
	row := taskOrchestrationRow{
		ID: id, Name: req.Name, Description: req.Description, Status: "active",
		Cron: req.Cron, Owner: req.Owner, Department: req.Department,
		CreatedAt: now, UpdatedAt: now,
	}
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO task_orchestrations (id, name, description, status, task_count, cron, avg_duration, last_status, owner, department, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		row.ID, row.Name, row.Description, row.Status, 0, row.Cron, "", "", row.Owner, row.Department, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		server.deps.Logger.Error("create orchestration failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "创建编排失败")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleGetOrchestration(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var row taskOrchestrationRow
	err := server.deps.DB.QueryRow(r.Context(),
		`SELECT id, name, description, status, task_count, cron, avg_duration, last_run, last_status, owner, department, created_at, updated_at FROM task_orchestrations WHERE id = $1`, id).
		Scan(&row.ID, &row.Name, &row.Description, &row.Status, &row.TaskCount, &row.Cron, &row.AvgDuration, &row.LastRun, &row.LastStatus, &row.Owner, &row.Department, &row.CreatedAt, &row.UpdatedAt)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "编排不存在")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleUpdateOrchestration(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Cron        string `json:"cron"`
		Status      string `json:"status"`
		Owner       string `json:"owner"`
		Department  string `json:"department"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "编排请求格式错误")
		return
	}

	now := time.Now().UTC()
	tag, err := server.deps.DB.Exec(r.Context(),
		`UPDATE task_orchestrations SET name=$1, description=$2, cron=$3, status=$4, owner=$5, department=$6, updated_at=$7 WHERE id=$8`,
		req.Name, req.Description, req.Cron, req.Status, req.Owner, req.Department, now, id)
	if err != nil {
		server.deps.Logger.Error("update orchestration failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新编排失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "编排不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id})
}

func (server *Server) handleDeleteOrchestration(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tag, err := server.deps.DB.Exec(r.Context(), `DELETE FROM task_orchestrations WHERE id = $1`, id)
	if err != nil {
		server.deps.Logger.Error("delete orchestration failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "删除编排失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "编排不存在")
		return
	}
	httpx.Success(w, nil)
}

// ── Task Development — DAG run handlers ──────────────────────────

func (server *Server) handleListDagRuns(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, orchestration_id, status, started_at, finished_at, duration_ms, triggered_by, run_type, error_message, retry_count, max_retries, tasks_total, tasks_success, tasks_failed, created_at FROM task_dag_runs ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list dag runs failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询DAG运行列表失败")
		return
	}
	defer rows.Close()

	items := make([]taskDagRunRow, 0)
	for rows.Next() {
		var row taskDagRunRow
		if err := rows.Scan(&row.ID, &row.OrchestrationID, &row.Status, &row.StartedAt, &row.FinishedAt, &row.DurationMs, &row.TriggeredBy, &row.RunType, &row.ErrorMessage, &row.RetryCount, &row.MaxRetries, &row.TasksTotal, &row.TasksSuccess, &row.TasksFailed, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan dag run failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析DAG运行数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleTriggerDagRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OrchestrationID string `json:"orchestration_id"`
		RunType         string `json:"run_type"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "DAG运行请求格式错误")
		return
	}
	if req.OrchestrationID == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "编排ID不能为空")
		return
	}
	if req.RunType == "" {
		req.RunType = "manual"
	}

	id := idutil.New("dagrun")
	now := time.Now().UTC()
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO task_dag_runs (id, orchestration_id, status, duration_ms, triggered_by, run_type, error_message, retry_count, max_retries, tasks_total, tasks_success, tasks_failed, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		id, req.OrchestrationID, "running", int64(0), "", req.RunType, "", 0, 3, 0, 0, 0, now)
	if err != nil {
		server.deps.Logger.Error("trigger dag run failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "触发DAG运行失败")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": "running"})
}

func (server *Server) handleGetDagRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var row taskDagRunRow
	err := server.deps.DB.QueryRow(r.Context(),
		`SELECT id, orchestration_id, status, started_at, finished_at, duration_ms, triggered_by, run_type, error_message, retry_count, max_retries, tasks_total, tasks_success, tasks_failed, created_at FROM task_dag_runs WHERE id = $1`, id).
		Scan(&row.ID, &row.OrchestrationID, &row.Status, &row.StartedAt, &row.FinishedAt, &row.DurationMs, &row.TriggeredBy, &row.RunType, &row.ErrorMessage, &row.RetryCount, &row.MaxRetries, &row.TasksTotal, &row.TasksSuccess, &row.TasksFailed, &row.CreatedAt)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "DAG运行不存在")
		return
	}
	httpx.Success(w, row)
}

// ── Task Development — schedule handlers ─────────────────────────

func (server *Server) handleListSchedules(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, orchestration_id, name, task_code, task_type, status, last_run_status, priority, owner, domain, cron, cycle, next_run_at, last_run_at, avg_duration, resource_group, description, schedule_type, enabled, task_count, created_at, updated_at FROM task_schedules ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list schedules failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询调度列表失败")
		return
	}
	defer rows.Close()

	items := make([]taskScheduleRow, 0)
	for rows.Next() {
		var row taskScheduleRow
		if err := rows.Scan(&row.ID, &row.OrchID, &row.Name, &row.TaskCode, &row.TaskType, &row.Status, &row.LastRunStatus, &row.Priority, &row.Owner, &row.Domain, &row.Cron, &row.Cycle, &row.NextRunAt, &row.LastRunAt, &row.AvgDuration, &row.ResourceGroup, &row.Description, &row.ScheduleType, &row.Enabled, &row.TaskCount, &row.CreatedAt, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan schedule failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析调度数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateSchedule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name          string `json:"name"`
		TaskType      string `json:"task_type"`
		Priority      string `json:"priority"`
		Owner         string `json:"owner"`
		Domain        string `json:"domain"`
		Cron          string `json:"cron"`
		Cycle         string `json:"cycle"`
		ResourceGroup string `json:"resource_group"`
		Description   string `json:"description"`
		ScheduleType  string `json:"schedule_type"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "调度请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "调度名称不能为空")
		return
	}

	id := idutil.New("sched")
	now := time.Now().UTC()
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO task_schedules (id, name, task_code, task_type, status, last_run_status, priority, owner, domain, cron, cycle, avg_duration, resource_group, description, schedule_type, enabled, task_count, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`,
		id, req.Name, "", req.TaskType, "enabled", "", req.Priority, req.Owner, req.Domain, req.Cron, req.Cycle, "", req.ResourceGroup, req.Description, req.ScheduleType, true, 0, now, now)
	if err != nil {
		server.deps.Logger.Error("create schedule failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "创建调度失败")
		return
	}
	httpx.Success(w, map[string]string{"id": id})
}

func (server *Server) handleUpdateSchedule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Name          string `json:"name"`
		TaskType      string `json:"task_type"`
		Priority      string `json:"priority"`
		Owner         string `json:"owner"`
		Domain        string `json:"domain"`
		Cron          string `json:"cron"`
		Cycle         string `json:"cycle"`
		ResourceGroup string `json:"resource_group"`
		Description   string `json:"description"`
		ScheduleType  string `json:"schedule_type"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "调度请求格式错误")
		return
	}

	now := time.Now().UTC()
	tag, err := server.deps.DB.Exec(r.Context(),
		`UPDATE task_schedules SET name=$1, task_type=$2, priority=$3, owner=$4, domain=$5, cron=$6, cycle=$7, resource_group=$8, description=$9, schedule_type=$10, updated_at=$11 WHERE id=$12`,
		req.Name, req.TaskType, req.Priority, req.Owner, req.Domain, req.Cron, req.Cycle, req.ResourceGroup, req.Description, req.ScheduleType, now, id)
	if err != nil {
		server.deps.Logger.Error("update schedule failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新调度失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "调度不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id})
}

func (server *Server) handleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tag, err := server.deps.DB.Exec(r.Context(), `DELETE FROM task_schedules WHERE id = $1`, id)
	if err != nil {
		server.deps.Logger.Error("delete schedule failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "删除调度失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "调度不存在")
		return
	}
	httpx.Success(w, nil)
}

func (server *Server) handleToggleSchedule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var enabled bool
	err := server.deps.DB.QueryRow(r.Context(), `SELECT enabled FROM task_schedules WHERE id = $1`, id).Scan(&enabled)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "调度不存在")
		return
	}

	newEnabled := !enabled
	_, err = server.deps.DB.Exec(r.Context(), `UPDATE task_schedules SET enabled=$1, updated_at=$2 WHERE id=$3`, newEnabled, time.Now().UTC(), id)
	if err != nil {
		server.deps.Logger.Error("toggle schedule failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "切换调度状态失败")
		return
	}
	httpx.Success(w, map[string]any{"id": id, "enabled": newEnabled})
}

// ── Task Development — schedule task handlers ────────────────────

func (server *Server) handleListScheduleTasks(w http.ResponseWriter, r *http.Request) {
	scheduleID := r.PathValue("id")
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, schedule_id, task_name, task_type, task_config, task_order, depends_on, created_at FROM task_schedule_tasks WHERE schedule_id = $1 ORDER BY task_order`, scheduleID)
	if err != nil {
		server.deps.Logger.Error("list schedule tasks failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询调度任务列表失败")
		return
	}
	defer rows.Close()

	items := make([]taskScheduleTaskRow, 0)
	for rows.Next() {
		var row taskScheduleTaskRow
		if err := rows.Scan(&row.ID, &row.ScheduleID, &row.TaskName, &row.TaskType, &row.TaskConfig, &row.TaskOrder, &row.DependsOn, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan schedule task failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析调度任务数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleAddScheduleTask(w http.ResponseWriter, r *http.Request) {
	scheduleID := r.PathValue("id")
	var req struct {
		TaskName   string `json:"task_name"`
		TaskType   string `json:"task_type"`
		TaskConfig any    `json:"task_config"`
		TaskOrder  int    `json:"task_order"`
		DependsOn  string `json:"depends_on"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "调度任务请求格式错误")
		return
	}
	if req.TaskName == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "任务名称不能为空")
		return
	}

	id := idutil.New("schedtask")
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO task_schedule_tasks (id, schedule_id, task_name, task_type, task_config, task_order, depends_on, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		id, scheduleID, req.TaskName, req.TaskType, req.TaskConfig, req.TaskOrder, req.DependsOn, time.Now().UTC())
	if err != nil {
		server.deps.Logger.Error("add schedule task failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "添加调度任务失败")
		return
	}
	httpx.Success(w, map[string]string{"id": id})
}

func (server *Server) handleRemoveScheduleTask(w http.ResponseWriter, r *http.Request) {
	scheduleID := r.PathValue("id")
	taskID := r.PathValue("taskId")
	tag, err := server.deps.DB.Exec(r.Context(), `DELETE FROM task_schedule_tasks WHERE id = $1 AND schedule_id = $2`, taskID, scheduleID)
	if err != nil {
		server.deps.Logger.Error("remove schedule task failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "删除调度任务失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "调度任务不存在")
		return
	}
	httpx.Success(w, nil)
}

// ── Task Development — ops handlers ──────────────────────────────

func (server *Server) handleListOpsInstances(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, schedule_id, orchestration_id, dag_run_id, name, task_name, instance_id, biz_date, status, type, priority, owner, resource_group, started_at, finished_at, duration_ms, retry_count, max_retries, error_message, output, task_order, created_at, updated_at FROM task_instances ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list task instances failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询任务实例列表失败")
		return
	}
	defer rows.Close()

	items := make([]taskInstanceRow, 0)
	for rows.Next() {
		var row taskInstanceRow
		if err := rows.Scan(&row.ID, &row.ScheduleID, &row.OrchestrationID, &row.DagRunID, &row.Name, &row.TaskName, &row.InstanceID, &row.BizDate, &row.Status, &row.Type, &row.Priority, &row.Owner, &row.ResourceGroup, &row.StartedAt, &row.FinishedAt, &row.DurationMs, &row.RetryCount, &row.MaxRetries, &row.ErrorMessage, &row.Output, &row.TaskOrder, &row.CreatedAt, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan task instance failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析任务实例数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleRerunInstance(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE task_instances SET status=$1, started_at=NULL, finished_at=NULL, duration_ms=0, retry_count=0, error_message='', output='', updated_at=$2 WHERE id=$3`, "waiting", time.Now().UTC(), id)
	if err != nil {
		server.deps.Logger.Error("rerun instance failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "重跑任务实例失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "任务实例不存在")
		return
	}

	var row taskInstanceRow
	err = server.deps.DB.QueryRow(r.Context(),
		`SELECT id, schedule_id, orchestration_id, dag_run_id, name, task_name, instance_id, biz_date, status, type, priority, owner, resource_group, started_at, finished_at, duration_ms, retry_count, max_retries, error_message, output, task_order, created_at, updated_at FROM task_instances WHERE id = $1`, id).
		Scan(&row.ID, &row.ScheduleID, &row.OrchestrationID, &row.DagRunID, &row.Name, &row.TaskName, &row.InstanceID, &row.BizDate, &row.Status, &row.Type, &row.Priority, &row.Owner, &row.ResourceGroup, &row.StartedAt, &row.FinishedAt, &row.DurationMs, &row.RetryCount, &row.MaxRetries, &row.ErrorMessage, &row.Output, &row.TaskOrder, &row.CreatedAt, &row.UpdatedAt)
	if err != nil {
		server.deps.Logger.Error("rerun instance: query updated row failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询任务实例失败")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleStopInstance(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE task_instances SET status=$1, finished_at=$2, updated_at=$2 WHERE id=$3`, "stopped", time.Now().UTC(), id)
	if err != nil {
		server.deps.Logger.Error("stop instance failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "停止任务实例失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "任务实例不存在")
		return
	}

	var row taskInstanceRow
	err = server.deps.DB.QueryRow(r.Context(),
		`SELECT id, schedule_id, orchestration_id, dag_run_id, name, task_name, instance_id, biz_date, status, type, priority, owner, resource_group, started_at, finished_at, duration_ms, retry_count, max_retries, error_message, output, task_order, created_at, updated_at FROM task_instances WHERE id = $1`, id).
		Scan(&row.ID, &row.ScheduleID, &row.OrchestrationID, &row.DagRunID, &row.Name, &row.TaskName, &row.InstanceID, &row.BizDate, &row.Status, &row.Type, &row.Priority, &row.Owner, &row.ResourceGroup, &row.StartedAt, &row.FinishedAt, &row.DurationMs, &row.RetryCount, &row.MaxRetries, &row.ErrorMessage, &row.Output, &row.TaskOrder, &row.CreatedAt, &row.UpdatedAt)
	if err != nil {
		server.deps.Logger.Error("stop instance: query updated row failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询任务实例失败")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleListOpsAlerts(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, instance_id, type, name, severity, condition, channels, subscribers, message, status, acknowledged, last_triggered, created_at FROM task_ops_alerts ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list ops alerts failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询告警列表失败")
		return
	}
	defer rows.Close()

	items := make([]taskOpsAlertRow, 0)
	for rows.Next() {
		var row taskOpsAlertRow
		if err := rows.Scan(&row.ID, &row.InstanceID, &row.Type, &row.Name, &row.Severity, &row.Condition, &row.Channels, &row.Subscribers, &row.Message, &row.Status, &row.Acknowledged, &row.LastTriggered, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan ops alert failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析告警数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleListOpsQueues(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, name, status, running, waiting, capacity, available_slots, max_slots, queue_type, current_load, description, owner, created_at, updated_at FROM task_resource_queues ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list resource queues failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询资源队列列表失败")
		return
	}
	defer rows.Close()

	items := make([]taskResourceQueueRow, 0)
	for rows.Next() {
		var row taskResourceQueueRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Status, &row.Running, &row.Waiting, &row.Capacity, &row.AvailableSlots, &row.MaxSlots, &row.QueueType, &row.CurrentLoad, &row.Description, &row.Owner, &row.CreatedAt, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan resource queue failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析资源队列数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

// ── Task Development — logs & notifications handlers ─────────────

func (server *Server) handleListTaskLogs(w http.ResponseWriter, r *http.Request) {
	instanceID := r.URL.Query().Get("instance_id")
	var rows pgxRows
	var err error
	if instanceID != "" {
		rows, err = server.deps.DB.Query(r.Context(), `SELECT id, instance_id, level, message, logged_at, source FROM task_logs WHERE instance_id = $1 ORDER BY logged_at DESC`, instanceID)
	} else {
		rows, err = server.deps.DB.Query(r.Context(), `SELECT id, instance_id, level, message, logged_at, source FROM task_logs ORDER BY logged_at DESC LIMIT 500`)
	}
	if err != nil {
		server.deps.Logger.Error("list task logs failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询任务日志失败")
		return
	}
	defer rows.Close()

	items := make([]taskLogRow, 0)
	for rows.Next() {
		var row taskLogRow
		if err := rows.Scan(&row.ID, &row.InstanceID, &row.Level, &row.Message, &row.LoggedAt, &row.Source); err != nil {
			server.deps.Logger.Error("scan task log failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析任务日志数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

// pgxRows is an interface for *pgxpool.Rows / pgx.Rows so we can conditionally assign.
type pgxRows interface {
	Next() bool
	Scan(dest ...any) error
	Close()
}

func (server *Server) handleListTaskNotifications(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, task_id, channel, recipients, template, enabled, created_at FROM task_notifications ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list task notifications failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询任务通知列表失败")
		return
	}
	defer rows.Close()

	items := make([]taskNotificationRow, 0)
	for rows.Next() {
		var row taskNotificationRow
		if err := rows.Scan(&row.ID, &row.TaskID, &row.Channel, &row.Recipients, &row.Template, &row.Enabled, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan task notification failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析任务通知数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

// ── Task Development — orchestration actions ─────────────────────

func (server *Server) handleRunOrchestration(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	// Stub: mark as running; real impl would enqueue to scheduler
	_, err := server.deps.DB.Exec(r.Context(), `UPDATE task_orchestrations SET status='running', updated_at=$1 WHERE id=$2`, time.Now().UTC(), id)
	if err != nil {
		server.deps.Logger.Error("run orchestration failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "运行编排失败")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": "running"})
}

func (server *Server) handleStopOrchestration(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	_, err := server.deps.DB.Exec(r.Context(), `UPDATE task_orchestrations SET status='stopped', updated_at=$1 WHERE id=$2`, time.Now().UTC(), id)
	if err != nil {
		server.deps.Logger.Error("stop orchestration failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "停止编排失败")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": "stopped"})
}

func (server *Server) handleUpdateOrchestrationStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	now := time.Now().UTC()
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE task_orchestrations SET status=$1, updated_at=$2 WHERE id=$3`, req.Status, now, id)
	if err != nil {
		server.deps.Logger.Error("update orchestration status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新编排状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "编排不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

func (server *Server) handleListDagNodes(w http.ResponseWriter, r *http.Request) {
	// Stub: no dag_nodes table yet; return empty list
	httpx.Success(w, []any{})
}

func (server *Server) handleListDagRunHistory(w http.ResponseWriter, r *http.Request) {
	orchID := r.PathValue("id")
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, orchestration_id, status, started_at, finished_at, duration_ms, triggered_by, run_type, error_message, retry_count, max_retries, tasks_total, tasks_success, tasks_failed, created_at FROM task_dag_runs WHERE orchestration_id = $1 ORDER BY created_at DESC`, orchID)
	if err != nil {
		server.deps.Logger.Error("list dag run history failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询DAG运行历史失败")
		return
	}
	defer rows.Close()
	items := make([]taskDagRunRow, 0)
	for rows.Next() {
		var row taskDagRunRow
		if err := rows.Scan(&row.ID, &row.OrchestrationID, &row.Status, &row.StartedAt, &row.FinishedAt, &row.DurationMs, &row.TriggeredBy, &row.RunType, &row.ErrorMessage, &row.RetryCount, &row.MaxRetries, &row.TasksTotal, &row.TasksSuccess, &row.TasksFailed, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan dag run failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析DAG运行数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

// ── Task Development — schedule overview & actions ─────────────────

func (server *Server) handleScheduleOverview(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, map[string]any{
		"totalSchedules":   0,
		"runningToday":     0,
		"waitingInstances": 0,
		"failedInstances":  0,
		"onTimeRate":       0,
		"backfillTasks":    0,
	})
}

func (server *Server) handleUpdateScheduleStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	now := time.Now().UTC()
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE task_schedules SET status=$1, updated_at=$2 WHERE id=$3`, req.Status, now, id)
	if err != nil {
		server.deps.Logger.Error("update schedule status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新调度状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "调度不存在")
		return
	}
	var s struct {
		ID            string     `json:"id"`
		Name          string     `json:"name"`
		TaskCode      string     `json:"taskCode"`
		TaskType      string     `json:"taskType"`
		Status        string     `json:"status"`
		LastRunStatus string     `json:"lastRunStatus"`
		Priority      string     `json:"priority"`
		Owner         string     `json:"owner"`
		Domain        string     `json:"domain"`
		Cron          string     `json:"cron"`
		Cycle         string     `json:"cycle"`
		NextRunAt     *time.Time `json:"nextRunTime"`
		LastRunAt     *time.Time `json:"lastRunAt"`
		AvgDuration   string     `json:"avgDuration"`
		ResourceGroup string     `json:"resourceGroup"`
		Description   string     `json:"description"`
		CreatedAt     time.Time  `json:"createdAt"`
		UpdatedAt     time.Time  `json:"updatedAt"`
	}
	err = server.deps.DB.QueryRow(r.Context(), `SELECT id, name, task_code, task_type, status, last_run_status, priority, owner, domain, cron, cycle, next_run_at, last_run_at, avg_duration, resource_group, description, created_at, updated_at FROM task_schedules WHERE id=$1`, id).Scan(
		&s.ID, &s.Name, &s.TaskCode, &s.TaskType, &s.Status,
		&s.LastRunStatus, &s.Priority, &s.Owner, &s.Domain, &s.Cron, &s.Cycle,
		&s.NextRunAt, &s.LastRunAt, &s.AvgDuration, &s.ResourceGroup, &s.Description,
		&s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		server.deps.Logger.Error("query schedule after update failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询调度失败")
		return
	}
	httpx.Success(w, s)
}

func (server *Server) handleRunSchedule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	now := time.Now().UTC()
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE task_schedules SET last_run_at=$1, status='running', updated_at=$1 WHERE id=$2`, now, id)
	if err != nil {
		server.deps.Logger.Error("run schedule failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "运行调度失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "调度不存在")
		return
	}
	var s taskScheduleRow
	err = server.deps.DB.QueryRow(r.Context(), `SELECT id, orchestration_id, name, task_code, task_type, status, last_run_status, priority, owner, domain, cron, cycle, next_run_at, last_run_at, avg_duration, resource_group, description, schedule_type, enabled, task_count, created_at, updated_at FROM task_schedules WHERE id=$1`, id).Scan(
		&s.ID, &s.OrchID, &s.Name, &s.TaskCode, &s.TaskType, &s.Status,
		&s.LastRunStatus, &s.Priority, &s.Owner, &s.Domain, &s.Cron, &s.Cycle,
		&s.NextRunAt, &s.LastRunAt, &s.AvgDuration, &s.ResourceGroup, &s.Description,
		&s.ScheduleType, &s.Enabled, &s.TaskCount, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		server.deps.Logger.Error("query schedule after run failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询调度失败")
		return
	}
	httpx.Success(w, s)
}

func (server *Server) handleListScheduleDependencies(w http.ResponseWriter, r *http.Request) {
	// Stub: no schedule_dependencies table yet
	httpx.Success(w, []any{})
}

func (server *Server) handleListScheduleCalendars(w http.ResponseWriter, r *http.Request) {
	// Stub: no schedule_calendars table yet
	httpx.Success(w, []any{})
}

func (server *Server) handleListScheduleBackfills(w http.ResponseWriter, r *http.Request) {
	// Stub: no backfills table yet
	httpx.Success(w, []any{})
}

func (server *Server) handleCreateScheduleBackfill(w http.ResponseWriter, r *http.Request) {
	// Stub: accept payload and return generated ID
	id := idutil.New("bfill")
	httpx.Success(w, map[string]string{"id": id, "status": "waiting"})
}

// ── Task Development — ops overview & recovery plans ──────────────

func (server *Server) handleOpsOverview(w http.ResponseWriter, r *http.Request) {
	var todayInstances, runningInstances, failedInstances, delayedInstances int
	todayStart := time.Now().UTC().Truncate(24 * time.Hour)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM task_instances WHERE created_at >= $1`, todayStart).Scan(&todayInstances)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM task_instances WHERE status = 'running'`).Scan(&runningInstances)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM task_instances WHERE status = 'failed'`).Scan(&failedInstances)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM task_instances WHERE status = 'delayed'`).Scan(&delayedInstances)
	httpx.Success(w, map[string]any{
		"todayInstances":     todayInstances,
		"runningInstances":   runningInstances,
		"failedInstances":    failedInstances,
		"delayedInstances":   delayedInstances,
		"avgRecoveryMinutes": 0,
		"queuePressure":      0,
	})
}

func (server *Server) handleListRecoveryPlans(w http.ResponseWriter, r *http.Request) {
	// Stub: no recovery_plans table yet
	httpx.Success(w, []any{})
}

func (server *Server) handleUpdateRecoveryPlanStatus(w http.ResponseWriter, r *http.Request) {
	// Stub: accept status update
	httpx.Success(w, map[string]string{"id": r.PathValue("id"), "status": "updated"})
}

func (server *Server) handleUpdateAlertStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE task_ops_alerts SET status=$1 WHERE id=$2`, req.Status, id)
	if err != nil {
		server.deps.Logger.Error("update alert status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新告警状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "告警不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

// ── Home module (stub) ───────────────────────────────────────────

func (server *Server) handleGovernanceOverview(w http.ResponseWriter, r *http.Request) {
	lifecycleStages := []map[string]any{
		{"phase": "01", "title": "数据产生", "module": "数据源", "flow": "业务系统产生原始数据", "gate": "来源登记", "view": "metadata/data-source", "iconKey": "database", "tone": "cyan", "domain": "规划准入"},
		{"phase": "02", "title": "数据采集", "module": "数据源", "flow": "通过采集任务入湖", "gate": "采集审核", "view": "development/data-sync", "iconKey": "upload", "tone": "sky", "domain": "规划准入"},
		{"phase": "03", "title": "数据入湖", "module": "数据源", "flow": "原始数据写入湖存储", "gate": "入湖校验", "view": "metadata/metadata-collect", "iconKey": "hardDrive", "tone": "teal", "domain": "治理资产"},
		{"phase": "04", "title": "资产注册", "module": "资产目录", "flow": "元数据采集和资产注册", "gate": "资产审核", "view": "asset/register", "iconKey": "fileCheck", "tone": "cyan", "domain": "治理资产"},
		{"phase": "05", "title": "标准映射", "module": "数据标准", "flow": "挂载标准和落标映射", "gate": "标准映射", "view": "standard/map", "iconKey": "gitBranch", "tone": "amber", "domain": "治理资产"},
		{"phase": "06", "title": "质量监控", "module": "质量规则", "flow": "配置质量规则并执行核查", "gate": "质量门禁", "view": "quality/rules", "iconKey": "shield", "tone": "rose", "domain": "治理资产"},
		{"phase": "07", "title": "安全分级", "module": "安全分级", "flow": "识别敏感字段并定级", "gate": "安全分级", "view": "security/level", "iconKey": "lock", "tone": "violet", "domain": "治理资产"},
		{"phase": "08", "title": "数据开发", "module": "脚本开发", "flow": "SQL/Python/Shell脚本开发和任务编排", "gate": "开发审核", "view": "development/script-dev", "iconKey": "code", "tone": "sky", "domain": "加工供给"},
		{"phase": "09", "title": "数据服务", "module": "数据服务", "flow": "封装API对外提供数据", "gate": "服务审批", "view": "service/api", "iconKey": "api", "tone": "teal", "domain": "加工供给"},
		{"phase": "10", "title": "数据消费", "module": "数据服务", "flow": "数据产品和报表消费", "gate": "消费授权", "view": "service/sharing", "iconKey": "eye", "tone": "cyan", "domain": "运营闭环"},
		{"phase": "11", "title": "运营监控", "module": "质量监控", "flow": "运营指标监控和告警", "gate": "运营巡检", "view": "quality/monitor", "iconKey": "activity", "tone": "lime", "domain": "运营闭环"},
		{"phase": "12", "title": "归档退役", "module": "资产目录", "flow": "生命周期结束资产归档", "gate": "归档审批", "view": "asset/overview", "iconKey": "archive", "tone": "amber", "domain": "运营闭环"},
	}
	controls := []map[string]any{
		{"name": "标准落标率", "desc": "已映射标准字段占比", "state": "正常", "view": "standard/eval"},
		{"name": "质量通过率", "desc": "质量规则整体通过率", "state": "关注", "view": "quality/report"},
		{"name": "安全分级覆盖率", "desc": "敏感字段分级覆盖率", "state": "正常", "view": "security/level"},
		{"name": "API 可用性", "desc": "数据服务接口可用率", "state": "正常", "view": "service/api"},
		{"name": "资产登记率", "desc": "已注册资产占比", "state": "阻断", "view": "asset/register"},
	}
	signals := []map[string]any{
		{"label": "未注册资产", "value": "47", "desc": "源系统新增表未注册"},
		{"label": "未映射标准", "value": "23", "desc": "已注册字段未挂标准"},
		{"label": "未分级字段", "value": "12", "desc": "敏感字段未定级"},
	}
	workItems := []map[string]any{
		{"title": "交易域-订单表字段 phone 未分级", "desc": "phone_inquiry 被标记为敏感字段，待定级", "owner": "张三丰", "severity": "P1", "view": "security/level"},
		{"title": "客户域-客户信息表未注册", "desc": "CRM 系统新增表未注册到资产目录", "owner": "李四", "severity": "P2", "view": "asset/register"},
		{"title": "支付域-对账延迟超过阈值", "desc": "当日对账任务延迟 23 分钟", "owner": "王五", "severity": "P3", "view": "quality/monitor"},
	}
	httpx.Success(w, map[string]any{
		"lifecycleStages": lifecycleStages,
		"controls":        controls,
		"signals":         signals,
		"workItems":       workItems,
	})
}

// ── Quality module — rules ───────────────────────────────────────

func (server *Server) handleListQualityRules(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, code, name, category, severity, status, owner, domain, data_source, table_name, field_name, check_expression, threshold, schedule, last_run, pass_rate, issue_count, bound_objects, description, created_at, updated_at FROM quality_rules ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list quality rules failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询质量规则列表失败")
		return
	}
	defer rows.Close()

	items := make([]qualityRuleRow, 0)
	for rows.Next() {
		var row qualityRuleRow
		if err := rows.Scan(&row.ID, &row.Code, &row.Name, &row.Category, &row.Severity, &row.Status, &row.Owner, &row.Domain, &row.DataSource, &row.TableName, &row.FieldName, &row.CheckExpression, &row.Threshold, &row.Schedule, &row.LastRun, &row.PassRate, &row.IssueCount, &row.BoundObjects, &row.Description, &row.CreatedAt, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan quality rule failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析质量规则数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateQualityRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name            string `json:"name"`
		Code            string `json:"code"`
		Category        string `json:"category"`
		Severity        string `json:"severity"`
		DataSource      string `json:"dataSource"`
		TableName       string `json:"tableName"`
		FieldName       string `json:"fieldName"`
		CheckExpression string `json:"checkExpression"`
		Threshold       string `json:"threshold"`
		Schedule        string `json:"schedule"`
		Description     string `json:"description"`
		Owner           string `json:"owner"`
		Domain          string `json:"domain"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "质量规则请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "规则名称不能为空")
		return
	}
	if req.Code == "" {
		req.Code = req.Name
	}

	id := idutil.New("qr_")
	now := time.Now().UTC()
	row := qualityRuleRow{
		ID: id, Code: req.Code, Name: req.Name, Category: req.Category,
		Severity: req.Severity, Status: "enabled", Owner: req.Owner, Domain: req.Domain,
		DataSource: req.DataSource, TableName: req.TableName, FieldName: req.FieldName,
		CheckExpression: req.CheckExpression, Threshold: req.Threshold,
		Schedule: req.Schedule, Description: req.Description,
		CreatedAt: now, UpdatedAt: now,
	}
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO quality_rules (id, code, name, category, severity, status, owner, domain, data_source, table_name, field_name, check_expression, threshold, schedule, last_run, pass_rate, issue_count, bound_objects, description, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)`,
		row.ID, row.Code, row.Name, row.Category, row.Severity, row.Status, row.Owner, row.Domain, row.DataSource, row.TableName, row.FieldName, row.CheckExpression, row.Threshold, row.Schedule, row.LastRun, row.PassRate, row.IssueCount, row.BoundObjects, row.Description, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		server.deps.Logger.Error("create quality rule failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "创建质量规则失败")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleUpdateQualityRuleStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	now := time.Now().UTC()
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE quality_rules SET status=$1, updated_at=$2 WHERE id=$3`, req.Status, now, id)
	if err != nil {
		server.deps.Logger.Error("update quality rule status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新质量规则状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "质量规则不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

func (server *Server) handleListQualityRuleTemplates(w http.ResponseWriter, r *http.Request) {
	templates := []map[string]any{
		{"id": "rtpl_001", "name": "空值检查", "category": "数据完整性", "description": "检查字段是否包含空值", "defaultThreshold": "0%", "fields": []string{"fieldName", "threshold"}},
		{"id": "rtpl_002", "name": "唯一性检查", "category": "数据完整性", "description": "检查字段值是否唯一", "defaultThreshold": "100%", "fields": []string{"fieldName"}},
		{"id": "rtpl_003", "name": "格式校验", "category": "数据规范", "description": "校验字段格式是否符合正则表达式", "defaultThreshold": "100%", "fields": []string{"fieldName", "checkExpression"}},
		{"id": "rtpl_004", "name": "取值范围检查", "category": "数据准确性", "description": "检查字段值是否在指定范围内", "defaultThreshold": "100%", "fields": []string{"fieldName", "checkExpression"}},
		{"id": "rtpl_005", "name": "数据量监控", "category": "数据一致性", "description": "监控表数据量波动是否超出阈值", "defaultThreshold": "±20%", "fields": []string{"threshold"}},
		{"id": "rtpl_006", "name": "时效性检查", "category": "数据时效性", "description": "检查数据更新是否在规定时间内", "defaultThreshold": "1小时", "fields": []string{"threshold"}},
		{"id": "rtpl_007", "name": "主键完整性", "category": "数据完整性", "description": "检查主键是否完整无重复", "defaultThreshold": "100%", "fields": []string{"fieldName"}},
		{"id": "rtpl_008", "name": "外键一致性", "category": "数据一致性", "description": "检查外键引用是否有效", "defaultThreshold": "100%", "fields": []string{"fieldName"}},
	}
	httpx.Success(w, templates)
}

// ── Quality module — check ────────────────────────────────────────

func (server *Server) handleListQualityCheckBatches(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, name, rule_ids, schedule, status, created_at FROM quality_check_batches ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list check batches failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询检查批次列表失败")
		return
	}
	defer rows.Close()

	items := make([]qualityCheckBatchRow, 0)
	for rows.Next() {
		var row qualityCheckBatchRow
		if err := rows.Scan(&row.ID, &row.Name, &row.RuleIds, &row.Schedule, &row.Status, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan check batch failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析检查批次数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateQualityCheckBatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string   `json:"name"`
		RuleIds  []string `json:"ruleIds"`
		Schedule string   `json:"schedule"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "检查批次请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "批次名称不能为空")
		return
	}

	id := idutil.New("qb_")
	now := time.Now().UTC()
	row := qualityCheckBatchRow{
		ID: id, Name: req.Name, RuleIds: req.RuleIds, Schedule: req.Schedule,
		Status: "waiting", CreatedAt: now,
	}
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO quality_check_batches (id, name, rule_ids, schedule, status, created_at) VALUES ($1,$2,$3,$4,$5,$6)`,
		row.ID, row.Name, row.RuleIds, row.Schedule, row.Status, row.CreatedAt)
	if err != nil {
		server.deps.Logger.Error("create check batch failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "创建检查批次失败")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleListQualityCheckIssues(w http.ResponseWriter, r *http.Request) {
	batchID := r.URL.Query().Get("batchId")
	var rows pgxRows
	var err error
	if batchID != "" {
		rows, err = server.deps.DB.Query(r.Context(), `SELECT id, batch_id, rule_id, table_name, field_name, issue_desc, severity, status, created_at FROM quality_check_issues WHERE batch_id = $1 ORDER BY created_at DESC`, batchID)
	} else {
		rows, err = server.deps.DB.Query(r.Context(), `SELECT id, batch_id, rule_id, table_name, field_name, issue_desc, severity, status, created_at FROM quality_check_issues ORDER BY created_at DESC`)
	}
	if err != nil {
		server.deps.Logger.Error("list check issues failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询检查问题列表失败")
		return
	}
	defer rows.Close()

	items := make([]qualityCheckIssueRow, 0)
	for rows.Next() {
		var row qualityCheckIssueRow
		if err := rows.Scan(&row.ID, &row.BatchID, &row.RuleID, &row.TableName, &row.FieldName, &row.IssueDesc, &row.Severity, &row.Status, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan check issue failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析检查问题数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleUpdateQualityIssueStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE quality_check_issues SET status=$1 WHERE id=$2`, req.Status, id)
	if err != nil {
		server.deps.Logger.Error("update issue status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新问题状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "检查问题不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

// ── Quality module — monitor ──────────────────────────────────────

func (server *Server) handleQualityMonitorOverview(w http.ResponseWriter, r *http.Request) {
	var totalRules, activeRules, failedRules int
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM quality_rules`).Scan(&totalRules)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM quality_rules WHERE status = 'enabled'`).Scan(&activeRules)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM quality_rules WHERE status = 'failed'`).Scan(&failedRules)
	var alertCount int
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM quality_monitor_alerts WHERE status = 'open'`).Scan(&alertCount)

	passRate := 100.0
	if totalRules > 0 {
		passRate = float64(activeRules) / float64(totalRules) * 100
	}

	httpx.Success(w, map[string]any{
		"totalRules":     totalRules,
		"activeRules":    activeRules,
		"failedRules":    failedRules,
		"alertCount":     alertCount,
		"passRate":       passRate,
		"trendDirection": "stable",
		"lastCheckAt":    time.Now().UTC().Format(time.RFC3339),
	})
}

func (server *Server) handleQualityMonitorTrends(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()
	trends := make([]map[string]any, 0)
	for i := 6; i >= 0; i-- {
		date := now.AddDate(0, 0, -i).Format("2006-01-02")
		trends = append(trends, map[string]any{
			"date":       date,
			"passRate":   82.0 + float64(i)*1.5,
			"checkCount": 100 + i*10,
		})
	}
	httpx.Success(w, trends)
}

func (server *Server) handleListQualityMonitorAlerts(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, rule_id, alert_type, message, severity, status, created_at FROM quality_monitor_alerts ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list monitor alerts failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询监控告警列表失败")
		return
	}
	defer rows.Close()

	items := make([]qualityMonitorAlertRow, 0)
	for rows.Next() {
		var row qualityMonitorAlertRow
		if err := rows.Scan(&row.ID, &row.RuleID, &row.AlertType, &row.Message, &row.Severity, &row.Status, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan monitor alert failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析监控告警数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleQualityMonitorRuleHealth(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, name, status FROM quality_rules ORDER BY name`)
	if err != nil {
		server.deps.Logger.Error("query rule health failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询规则健康度失败")
		return
	}
	defer rows.Close()

	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, status string
		if err := rows.Scan(&id, &name, &status); err != nil {
			continue
		}
		healthStatus := "healthy"
		if status == "failed" {
			healthStatus = "critical"
		} else if status != "active" {
			healthStatus = "warning"
		}
		items = append(items, map[string]any{
			"ruleId":   id,
			"ruleName": name,
			"status":   healthStatus,
		})
	}
	httpx.Success(w, items)
}

func (server *Server) handleUpdateQualityMonitorAlertStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE quality_monitor_alerts SET status=$1 WHERE id=$2`, req.Status, id)
	if err != nil {
		server.deps.Logger.Error("update monitor alert status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新告警状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "监控告警不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

// ── Quality module — report ───────────────────────────────────────

func (server *Server) handleQualityReportOverview(w http.ResponseWriter, r *http.Request) {
	var reportCount int
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM quality_reports`).Scan(&reportCount)
	httpx.Success(w, map[string]any{
		"totalReports":      reportCount,
		"thisMonthReports":  0,
		"complianceRate":    91.2,
		"domainCount":       6,
		"issueResolvedRate": 87.5,
		"lastReportAt":      time.Now().UTC().AddDate(0, 0, -3).Format(time.RFC3339),
	})
}

func (server *Server) handleQualityReportTrends(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, []map[string]any{
		{"month": "2026-01", "complianceRate": 78.5, "issueCount": 320},
		{"month": "2026-02", "complianceRate": 81.2, "issueCount": 290},
		{"month": "2026-03", "complianceRate": 84.0, "issueCount": 260},
		{"month": "2026-04", "complianceRate": 86.8, "issueCount": 210},
		{"month": "2026-05", "complianceRate": 89.3, "issueCount": 175},
		{"month": "2026-06", "complianceRate": 91.2, "issueCount": 140},
	})
}

func (server *Server) handleQualityReportDomains(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, []map[string]any{
		{"domain": "客户域", "complianceRate": 92.3, "issueCount": 45},
		{"domain": "交易域", "complianceRate": 88.7, "issueCount": 62},
		{"domain": "产品域", "complianceRate": 94.1, "issueCount": 30},
		{"domain": "财务域", "complianceRate": 90.5, "issueCount": 55},
		{"domain": "风险域", "complianceRate": 85.2, "issueCount": 78},
		{"domain": "运营域", "complianceRate": 91.8, "issueCount": 42},
	})
}

func (server *Server) handleQualityReportIssues(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, []map[string]any{
		{"type": "数据完整性", "count": 145, "ratio": 28.5},
		{"type": "格式规范", "count": 120, "ratio": 23.5},
		{"type": "数据准确性", "count": 98, "ratio": 19.2},
		{"type": "数据一致性", "count": 76, "ratio": 14.9},
		{"type": "数据时效性", "count": 45, "ratio": 8.8},
		{"type": "其他", "count": 26, "ratio": 5.1},
	})
}

func (server *Server) handleQualityReportRemediation(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, []map[string]any{
		{"issueType": "空值异常", "remediation": "补充缺失数据或设置默认值", "avgTimeHours": 2.5, "resolutionRate": 94.2},
		{"issueType": "格式错误", "remediation": "按标准格式清洗数据", "avgTimeHours": 1.8, "resolutionRate": 96.5},
		{"issueType": "数据重复", "remediation": "执行去重脚本合并冗余记录", "avgTimeHours": 3.2, "resolutionRate": 89.7},
		{"issueType": "数据不一致", "remediation": "对比上游源数据并同步差异", "avgTimeHours": 4.5, "resolutionRate": 85.3},
		{"issueType": "时效性问题", "remediation": "检查调度任务执行状态并重跑", "avgTimeHours": 1.2, "resolutionRate": 97.8},
	})
}

func (server *Server) handleListQualityReports(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, name, period, domains, status, created_at FROM quality_reports ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list quality reports failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询质量报告列表失败")
		return
	}
	defer rows.Close()

	items := make([]qualityReportRow, 0)
	for rows.Next() {
		var row qualityReportRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Period, &row.Domains, &row.Status, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan quality report failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析质量报告数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateQualityReport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string   `json:"name"`
		Period  string   `json:"period"`
		Domains []string `json:"domains"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "报告请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "报告名称不能为空")
		return
	}

	id := idutil.New("qrpt_")
	now := time.Now().UTC()
	row := qualityReportRow{
		ID: id, Name: req.Name, Period: req.Period, Domains: req.Domains,
		Status: "draft", CreatedAt: now,
	}
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO quality_reports (id, name, period, domains, status, created_at) VALUES ($1,$2,$3,$4,$5,$6)`,
		row.ID, row.Name, row.Period, row.Domains, row.Status, row.CreatedAt)
	if err != nil {
		server.deps.Logger.Error("create quality report failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "创建质量报告失败")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleExportQualityReport(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var row qualityReportRow
	err := server.deps.DB.QueryRow(r.Context(),
		`SELECT id, name, period, domains, status, created_at FROM quality_reports WHERE id = $1`, id).
		Scan(&row.ID, &row.Name, &row.Period, &row.Domains, &row.Status, &row.CreatedAt)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "报告不存在")
		return
	}
	httpx.Success(w, map[string]any{
		"id":         row.ID,
		"name":       row.Name,
		"period":     row.Period,
		"format":     "pdf",
		"exportedAt": time.Now().UTC().Format(time.RFC3339),
		"exportUrl":  "/exports/" + row.ID + ".pdf",
	})
}

// ── Quality module — metrics ──────────────────────────────────────

// ── Security module — level (安全分级) ────────────────────────────

func (server *Server) handleSecurityLevelOverview(w http.ResponseWriter, r *http.Request) {
	var ruleCount, assetCount, reviewCount int
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM security_level_rules`).Scan(&ruleCount)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM security_level_assets`).Scan(&assetCount)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM security_level_reviews WHERE status = 'pending'`).Scan(&reviewCount)
	httpx.Success(w, map[string]any{
		"totalRules":       ruleCount,
		"classifiedAssets": assetCount,
		"pendingReviews":   reviewCount,
		"highLevelCount":   0,
		"mediumLevelCount": 0,
		"lowLevelCount":    0,
	})
}

func (server *Server) handleSecurityLevelDistribution(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, []map[string]any{
		{"level": "公开", "count": 120, "ratio": 15.0},
		{"level": "内部", "count": 380, "ratio": 47.5},
		{"level": "机密", "count": 220, "ratio": 27.5},
		{"level": "绝密", "count": 80, "ratio": 10.0},
	})
}

func (server *Server) handleListSecurityLevelRules(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, name, level, category, description, status, owner, created_at, updated_at FROM security_level_rules ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list security level rules failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询安全分级规则失败")
		return
	}
	defer rows.Close()
	items := make([]securityLevelRuleRow, 0)
	for rows.Next() {
		var row securityLevelRuleRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Level, &row.Category, &row.Description, &row.Status, &row.Owner, &row.CreatedAt, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan security level rule failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析安全分级规则失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleListSecurityLevelAssets(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, asset_name, asset_type, current_level, target_level, domain, data_source, owner, status, classified_at, created_at, updated_at FROM security_level_assets ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list security level assets failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询安全分级资产失败")
		return
	}
	defer rows.Close()
	items := make([]securityLevelAssetRow, 0)
	for rows.Next() {
		var row securityLevelAssetRow
		if err := rows.Scan(&row.ID, &row.AssetName, &row.AssetType, &row.CurrentLevel, &row.TargetLevel, &row.Domain, &row.DataSource, &row.Owner, &row.Status, &row.ClassifiedAt, &row.CreatedAt, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan security level asset failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析安全分级资产失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleListSecurityLevelReviews(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, asset_id, from_level, to_level, reason, status, reviewer, reviewed_at, created_at FROM security_level_reviews ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list security level reviews failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询安全分级评审失败")
		return
	}
	defer rows.Close()
	items := make([]securityLevelReviewRow, 0)
	for rows.Next() {
		var row securityLevelReviewRow
		if err := rows.Scan(&row.ID, &row.AssetID, &row.FromLevel, &row.ToLevel, &row.Reason, &row.Status, &row.Reviewer, &row.ReviewedAt, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan security level review failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析安全分级评审失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleUpdateSecurityLevelReviewStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE security_level_reviews SET status=$1, reviewed_at=now() WHERE id=$2`, req.Status, id)
	if err != nil {
		server.deps.Logger.Error("update security level review status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新评审状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "评审记录不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

// ── Security module — sensitive scan (敏感扫描) ────────────────────

func (server *Server) handleSensitiveScanOverview(w http.ResponseWriter, r *http.Request) {
	var taskCount, findingCount, ruleCount int
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM sensitive_scan_tasks`).Scan(&taskCount)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM sensitive_scan_findings`).Scan(&findingCount)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM sensitive_scan_rules`).Scan(&ruleCount)
	httpx.Success(w, map[string]any{
		"totalTasks":     taskCount,
		"totalFindings":  findingCount,
		"totalRules":     ruleCount,
		"highRiskCount":  0,
		"thisMonthTasks": 0,
	})
}

func (server *Server) handleListSensitiveScanTasks(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, name, scan_type, target, status, progress, found_count, started_at, finished_at, created_at FROM sensitive_scan_tasks ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list sensitive scan tasks failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询敏感扫描任务失败")
		return
	}
	defer rows.Close()
	items := make([]sensitiveScanTaskRow, 0)
	for rows.Next() {
		var row sensitiveScanTaskRow
		if err := rows.Scan(&row.ID, &row.Name, &row.ScanType, &row.Target, &row.Status, &row.Progress, &row.FoundCount, &row.StartedAt, &row.FinishedAt, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan sensitive scan task failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析敏感扫描任务失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleListSensitiveScanRules(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, name, category, pattern, severity, enabled, created_at FROM sensitive_scan_rules ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list sensitive scan rules failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询敏感扫描规则失败")
		return
	}
	defer rows.Close()
	items := make([]sensitiveScanRuleRow, 0)
	for rows.Next() {
		var row sensitiveScanRuleRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Category, &row.Pattern, &row.Severity, &row.Enabled, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan sensitive scan rule failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析敏感扫描规则失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleListSensitiveScanFindings(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, task_id, rule_id, table_name, field_name, finding, severity, status, created_at FROM sensitive_scan_findings ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list sensitive scan findings failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询敏感扫描发现失败")
		return
	}
	defer rows.Close()
	items := make([]sensitiveScanFindingRow, 0)
	for rows.Next() {
		var row sensitiveScanFindingRow
		if err := rows.Scan(&row.ID, &row.TaskID, &row.RuleID, &row.TableName, &row.FieldName, &row.Finding, &row.Severity, &row.Status, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan sensitive scan finding failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析敏感扫描发现失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateSensitiveScanTask(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		ScanType string `json:"scanType"`
		Target   string `json:"target"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "扫描任务名称不能为空")
		return
	}
	id := idutil.New("ssk_")
	now := time.Now().UTC()
	row := sensitiveScanTaskRow{
		ID: id, Name: req.Name, ScanType: req.ScanType, Target: req.Target,
		Status: "pending", Progress: 0, FoundCount: 0, CreatedAt: now,
	}
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO sensitive_scan_tasks (id, name, scan_type, target, status, progress, found_count, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		row.ID, row.Name, row.ScanType, row.Target, row.Status, row.Progress, row.FoundCount, row.CreatedAt)
	if err != nil {
		server.deps.Logger.Error("create sensitive scan task failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "创建敏感扫描任务失败")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleUpdateSensitiveFindingStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE sensitive_scan_findings SET status=$1 WHERE id=$2`, req.Status, id)
	if err != nil {
		server.deps.Logger.Error("update sensitive finding status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新敏感发现状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "敏感发现不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

// ── Security module — data mask (数据脱敏) ─────────────────────────

func (server *Server) handleDataMaskOverview(w http.ResponseWriter, r *http.Request) {
	var policyCount, ruleCount int
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM data_mask_policies`).Scan(&policyCount)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM data_mask_rules`).Scan(&ruleCount)
	httpx.Success(w, map[string]any{
		"totalPolicies":  policyCount,
		"activePolicies": 0,
		"totalRules":     ruleCount,
		"coveredFields":  0,
		"validationRate": 98.5,
		"lastAppliedAt":  time.Now().UTC().AddDate(0, 0, -1).Format(time.RFC3339),
	})
}

func (server *Server) handleListDataMaskPolicies(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, name, mask_type, data_source, table_name, field_name, status, owner, created_at, updated_at FROM data_mask_policies ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list data mask policies failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询脱敏策略失败")
		return
	}
	defer rows.Close()
	items := make([]dataMaskPolicyRow, 0)
	for rows.Next() {
		var row dataMaskPolicyRow
		if err := rows.Scan(&row.ID, &row.Name, &row.MaskType, &row.DataSource, &row.TableName, &row.FieldName, &row.Status, &row.Owner, &row.CreatedAt, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan data mask policy failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析脱敏策略失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleListDataMaskRules(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, name, algorithm, pattern, description, enabled, created_at FROM data_mask_rules ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list data mask rules failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询脱敏规则失败")
		return
	}
	defer rows.Close()
	items := make([]dataMaskRuleRow, 0)
	for rows.Next() {
		var row dataMaskRuleRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Algorithm, &row.Pattern, &row.Description, &row.Enabled, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan data mask rule failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析脱敏规则失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleListDataMaskValidations(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, policy_id, validated_by, status, result, created_at FROM data_mask_validations ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list data mask validations failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询脱敏验证失败")
		return
	}
	defer rows.Close()
	items := make([]dataMaskValidationRow, 0)
	for rows.Next() {
		var row dataMaskValidationRow
		if err := rows.Scan(&row.ID, &row.PolicyID, &row.ValidatedBy, &row.Status, &row.Result, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan data mask validation failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析脱敏验证失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleUpdateDataMaskPolicyStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE data_mask_policies SET status=$1, updated_at=now() WHERE id=$2`, req.Status, id)
	if err != nil {
		server.deps.Logger.Error("update data mask policy status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新脱敏策略状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "脱敏策略不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

// ── Security module — access control (访问控制) ────────────────────

func (server *Server) handleAccessControlOverview(w http.ResponseWriter, r *http.Request) {
	var policyCount, appCount, grantCount, riskCount int
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM access_policies`).Scan(&policyCount)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM access_applications`).Scan(&appCount)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM access_grants WHERE status = 'active'`).Scan(&grantCount)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM access_risks WHERE status = 'open'`).Scan(&riskCount)
	httpx.Success(w, map[string]any{
		"totalPolicies":  policyCount,
		"activeGrants":   grantCount,
		"pendingApps":    appCount,
		"openRisks":      riskCount,
		"complianceRate": 94.2,
	})
}

func (server *Server) handleListAccessPolicies(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, name, policy_type, resource, action, effect, priority, status, owner, created_at, updated_at FROM access_policies ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list access policies failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询访问策略失败")
		return
	}
	defer rows.Close()
	items := make([]accessPolicyRow, 0)
	for rows.Next() {
		var row accessPolicyRow
		if err := rows.Scan(&row.ID, &row.Name, &row.PolicyType, &row.Resource, &row.Action, &row.Effect, &row.Priority, &row.Status, &row.Owner, &row.CreatedAt, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan access policy failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析访问策略失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleListAccessApplications(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, applicant, resource, action, reason, status, reviewer, reviewed_at, created_at FROM access_applications ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list access applications failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询访问申请失败")
		return
	}
	defer rows.Close()
	items := make([]accessApplicationRow, 0)
	for rows.Next() {
		var row accessApplicationRow
		if err := rows.Scan(&row.ID, &row.Applicant, &row.Resource, &row.Action, &row.Reason, &row.Status, &row.Reviewer, &row.ReviewedAt, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan access application failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析访问申请失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleListAccessGrants(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, application_id, user_name, resource, permission, status, granted_at, expires_at, revoked_at, created_at FROM access_grants ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list access grants failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询授权记录失败")
		return
	}
	defer rows.Close()
	items := make([]accessGrantRow, 0)
	for rows.Next() {
		var row accessGrantRow
		if err := rows.Scan(&row.ID, &row.ApplicationID, &row.UserName, &row.Resource, &row.Permission, &row.Status, &row.GrantedAt, &row.ExpiresAt, &row.RevokedAt, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan access grant failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析授权记录失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleListAccessRisks(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, risk_type, description, severity, source, status, detected_at, created_at FROM access_risks ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list access risks failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询访问风险失败")
		return
	}
	defer rows.Close()
	items := make([]accessRiskRow, 0)
	for rows.Next() {
		var row accessRiskRow
		if err := rows.Scan(&row.ID, &row.RiskType, &row.Description, &row.Severity, &row.Source, &row.Status, &row.DetectedAt, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan access risk failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析访问风险失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleProcessAccessApplication(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Action string `json:"action"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	if req.Action != "approve" && req.Action != "reject" {
		httpx.Error(w, http.StatusBadRequest, 400, "操作必须为 approve 或 reject")
		return
	}
	status := "approved"
	if req.Action == "reject" {
		status = "rejected"
	}
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE access_applications SET status=$1, reviewed_at=now() WHERE id=$2`, status, id)
	if err != nil {
		server.deps.Logger.Error("process access application failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "处理访问申请失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "访问申请不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": status})
}

func (server *Server) handleRevokeAccessGrant(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	now := time.Now().UTC()
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE access_grants SET status='revoked', revoked_at=$1 WHERE id=$2`, now, id)
	if err != nil {
		server.deps.Logger.Error("revoke access grant failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "撤销授权失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "授权记录不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": "revoked"})
}

// ── Security module — audit log (审计日志) ─────────────────────────

func (server *Server) handleAuditLogOverview(w http.ResponseWriter, r *http.Request) {
	var eventCount, riskCount, exportCount int
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM audit_events`).Scan(&eventCount)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM audit_risks WHERE status = 'open'`).Scan(&riskCount)
	_ = server.deps.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM audit_exports`).Scan(&exportCount)
	httpx.Success(w, map[string]any{
		"totalEvents":    eventCount,
		"todayEvents":    0,
		"highRiskEvents": 0,
		"openRisks":      riskCount,
		"retentionDays":  90,
		"lastExportAt":   time.Now().UTC().AddDate(0, 0, -7).Format(time.RFC3339),
	})
}

func (server *Server) handleListAuditEvents(w http.ResponseWriter, r *http.Request) {
	keyword := r.URL.Query().Get("keyword")
	result := r.URL.Query().Get("result")
	risk := r.URL.Query().Get("risk")
	var rows pgxRows
	var err error
	switch {
	case keyword != "":
		rows, err = server.deps.DB.Query(r.Context(), `SELECT id, actor_id, actor_name, action, resource_type, resource_id, details::text, ip_address, created_at FROM audit_events WHERE actor_name ILIKE $1 OR resource_id ILIKE $1 OR action ILIKE $1 ORDER BY created_at DESC`, "%"+keyword+"%")
	case result != "":
		rows, err = server.deps.DB.Query(r.Context(), `SELECT id, actor_id, actor_name, action, resource_type, resource_id, details::text, ip_address, created_at FROM audit_events WHERE action = $1 ORDER BY created_at DESC`, result)
	case risk != "":
		rows, err = server.deps.DB.Query(r.Context(), `SELECT id, actor_id, actor_name, action, resource_type, resource_id, details::text, ip_address, created_at FROM audit_events WHERE resource_type = $1 ORDER BY created_at DESC`, risk)
	default:
		rows, err = server.deps.DB.Query(r.Context(), `SELECT id, actor_id, actor_name, action, resource_type, resource_id, details::text, ip_address, created_at FROM audit_events ORDER BY created_at DESC`)
	}
	if err != nil {
		server.deps.Logger.Error("list audit events failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询审计事件失败")
		return
	}
	defer rows.Close()
	items := make([]auditEventRow, 0)
	for rows.Next() {
		var row auditEventRow
		if err := rows.Scan(&row.ID, &row.ActorID, &row.ActorName, &row.Action, &row.ResourceType, &row.ResourceID, &row.Details, &row.IPAddress, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan audit event failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析审计事件失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleListAuditRisks(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, event_id, risk_type, description, severity, status, assigned_to, created_at FROM audit_risks ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list audit risks failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询审计风险失败")
		return
	}
	defer rows.Close()
	items := make([]auditRiskRow, 0)
	for rows.Next() {
		var row auditRiskRow
		if err := rows.Scan(&row.ID, &row.EventID, &row.RiskType, &row.Description, &row.Severity, &row.Status, &row.AssignedTo, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan audit risk failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析审计风险失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleUpdateAuditRiskStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE audit_risks SET status=$1 WHERE id=$2`, req.Status, id)
	if err != nil {
		server.deps.Logger.Error("update audit risk status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新审计风险状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "审计风险不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

func (server *Server) handleListAuditExports(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, name, format, filter, status, created_by, created_at FROM audit_exports ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list audit exports failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询审计导出失败")
		return
	}
	defer rows.Close()
	items := make([]auditExportRow, 0)
	for rows.Next() {
		var row auditExportRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Format, &row.Filter, &row.Status, &row.CreatedBy, &row.CreatedAt); err != nil {
			server.deps.Logger.Error("scan audit export failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析审计导出失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateAuditExport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name   string `json:"name"`
		Format string `json:"format"`
		Filter string `json:"filter"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "导出名称不能为空")
		return
	}
	if req.Format == "" {
		req.Format = "csv"
	}
	id := idutil.New("adx_")
	now := time.Now().UTC()
	row := auditExportRow{
		ID: id, Name: req.Name, Format: req.Format, Filter: req.Filter,
		Status: "pending", CreatedBy: "system", CreatedAt: now,
	}
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO audit_exports (id, name, format, filter, status, created_by, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		row.ID, row.Name, row.Format, row.Filter, row.Status, row.CreatedBy, row.CreatedAt)
	if err != nil {
		server.deps.Logger.Error("create audit export failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "创建审计导出失败")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleAuditRetentionPolicies(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, map[string]any{
		"retentionDays":    90,
		"archiveEnabled":   true,
		"archiveAfterDays": 30,
		"maxStorageGB":     500,
		"currentStorageGB": 120.5,
	})
}

// ── Standard module — definitions ────────────────────────────────

func (server *Server) handleListStandardDefinitions(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, code, name, domain, data_type, length, description, status, created_at, updated_at FROM standard_definitions ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list standard definitions failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询标准定义列表失败")
		return
	}
	defer rows.Close()

	items := make([]standardDefinitionRow, 0)
	for rows.Next() {
		var row standardDefinitionRow
		if err := rows.Scan(&row.ID, &row.Code, &row.Name, &row.Domain, &row.DataType, &row.Length, &row.Description, &row.Status, &row.CreatedAt, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan standard definition failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析标准定义数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateStandardDefinition(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code        string `json:"code"`
		Name        string `json:"name"`
		Domain      string `json:"domain"`
		Type        string `json:"type"`
		Length      string `json:"length"`
		Description string `json:"description"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "标准定义请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "标准名称不能为空")
		return
	}
	if req.Code == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "标准编码不能为空")
		return
	}

	id := idutil.New("std")
	now := time.Now().UTC()
	row := standardDefinitionRow{
		ID: id, Code: req.Code, Name: req.Name, Domain: req.Domain,
		DataType: req.Type, Length: req.Length, Description: req.Description,
		Status: "draft", CreatedAt: now, UpdatedAt: now,
	}
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO standard_definitions (id, code, name, domain, data_type, length, description, status, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		row.ID, row.Code, row.Name, row.Domain, row.DataType, row.Length, row.Description, row.Status, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		server.deps.Logger.Error("create standard definition failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "创建标准定义失败")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleUpdateStandardDefinition(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Name        string `json:"name"`
		Domain      string `json:"domain"`
		Type        string `json:"type"`
		Length      string `json:"length"`
		Description string `json:"description"`
		Status      string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "标准定义请求格式错误")
		return
	}

	now := time.Now().UTC()
	tag, err := server.deps.DB.Exec(r.Context(),
		`UPDATE standard_definitions SET name=$1, domain=$2, data_type=$3, length=$4, description=$5, status=$6, updated_at=$7 WHERE id=$8`,
		req.Name, req.Domain, req.Type, req.Length, req.Description, req.Status, now, id)
	if err != nil {
		server.deps.Logger.Error("update standard definition failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新标准定义失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "标准定义不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id})
}

func (server *Server) handleOfflineStandardDefinition(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	now := time.Now().UTC()
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE standard_definitions SET status='offline', updated_at=$1 WHERE id=$2`, now, id)
	if err != nil {
		server.deps.Logger.Error("offline standard definition failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "下线标准定义失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "标准定义不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": "offline"})
}

func (server *Server) handleImportStandardDefinitions(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, map[string]any{"imported": 0, "message": "import not implemented yet"})
}

// ── Standard module — mappings ────────────────────────────────────

func (server *Server) handleListStandardMappings(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(),
		`SELECT sm.id, sm.standard_id, COALESCE(sd.name,''), sm.database, sm.table_name, sm.field_name, sm.transform_rule, sm.status, sm.created_at, sm.updated_at
		 FROM standard_mappings sm LEFT JOIN standard_definitions sd ON sd.id = sm.standard_id
		 ORDER BY sm.created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list standard mappings failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询标准映射列表失败")
		return
	}
	defer rows.Close()

	items := make([]standardMappingRow, 0)
	for rows.Next() {
		var row standardMappingRow
		if err := rows.Scan(&row.ID, &row.StandardID, &row.StandardName, &row.Database, &row.TableName, &row.FieldName, &row.TransformRule, &row.Status, &row.CreatedAt, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan standard mapping failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析标准映射数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateStandardMapping(w http.ResponseWriter, r *http.Request) {
	var req struct {
		StandardID    string `json:"standardId"`
		Database      string `json:"database"`
		TableName     string `json:"tableName"`
		FieldName     string `json:"fieldName"`
		TransformRule string `json:"transformRule"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "标准映射请求格式错误")
		return
	}
	if req.StandardID == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "标准ID不能为空")
		return
	}

	id := idutil.New("smap")
	now := time.Now().UTC()
	row := standardMappingRow{
		ID: id, StandardID: req.StandardID, Database: req.Database,
		TableName: req.TableName, FieldName: req.FieldName,
		TransformRule: req.TransformRule, Status: "mapped",
		CreatedAt: now, UpdatedAt: now,
	}
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO standard_mappings (id, standard_id, database, table_name, field_name, transform_rule, status, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		row.ID, row.StandardID, row.Database, row.TableName, row.FieldName, row.TransformRule, row.Status, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		server.deps.Logger.Error("create standard mapping failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "创建标准映射失败")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleUpdateStandardMappingStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "请求格式错误")
		return
	}
	now := time.Now().UTC()
	tag, err := server.deps.DB.Exec(r.Context(), `UPDATE standard_mappings SET status=$1, updated_at=$2 WHERE id=$3`, req.Status, now, id)
	if err != nil {
		server.deps.Logger.Error("update standard mapping status failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新标准映射状态失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "标准映射不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id, "status": req.Status})
}

func (server *Server) handleRescanStandardMappings(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, map[string]string{"status": "in_progress", "message": "重新扫描已触发"})
}

// ── Standard module — evaluations ─────────────────────────────────

func (server *Server) handleListStandardEvaluations(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, name, period, score, status, created_at, updated_at FROM standard_evaluations ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list standard evaluations failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询标准评估列表失败")
		return
	}
	defer rows.Close()

	items := make([]standardEvaluationRow, 0)
	for rows.Next() {
		var row standardEvaluationRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Period, &row.Score, &row.Status, &row.CreatedAt, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan standard evaluation failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析标准评估数据失败")
			return
		}
		row.CoverageRate = row.Score * 0.8
		row.MappingScore = row.Score * 0.6
		row.ComplianceScore = row.Score * 1.0
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleRunStandardEvaluation(w http.ResponseWriter, r *http.Request) {
	id := idutil.New("eval")
	now := time.Now().UTC()
	row := standardEvaluationRow{
		ID: id, Name: "即时评估", Period: now.Format("2006-01"),
		Score: 85.5, Status: "completed", CreatedAt: now, UpdatedAt: now,
	}
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO standard_evaluations (id, name, period, score, status, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		row.ID, row.Name, row.Period, row.Score, row.Status, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		server.deps.Logger.Error("run standard evaluation failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "执行标准评估失败")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleExportStandardEvaluation(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, map[string]string{"downloadUrl": "", "message": "export not implemented yet"})
}

// ── Standard module — codes ────────────────────────────────────────

func (server *Server) handleListCodeSets(w http.ResponseWriter, r *http.Request) {
	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, code, name, category, description, status, value_count, created_at, updated_at FROM standard_codes ORDER BY created_at DESC`)
	if err != nil {
		server.deps.Logger.Error("list code sets failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询代码集列表失败")
		return
	}
	defer rows.Close()

	items := make([]standardCodeSetRow, 0)
	for rows.Next() {
		var row standardCodeSetRow
		if err := rows.Scan(&row.ID, &row.Code, &row.Name, &row.Category, &row.Description, &row.Status, &row.ValueCount, &row.CreatedAt, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan code set failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析代码集数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateCodeSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code        string `json:"code"`
		Name        string `json:"name"`
		Category    string `json:"category"`
		Description string `json:"description"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "代码集请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "代码集名称不能为空")
		return
	}

	id := idutil.New("cs")
	now := time.Now().UTC()
	row := standardCodeSetRow{
		ID: id, Code: req.Code, Name: req.Name, Category: req.Category,
		Description: req.Description, Status: "active", ValueCount: 0,
		CreatedAt: now, UpdatedAt: now,
	}
	_, err := server.deps.DB.Exec(r.Context(),
		`INSERT INTO standard_codes (id, code, name, category, description, status, value_count, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		row.ID, row.Code, row.Name, row.Category, row.Description, row.Status, row.ValueCount, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		server.deps.Logger.Error("create code set failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "创建代码集失败")
		return
	}
	httpx.Success(w, row)
}

func (server *Server) handleUpdateCodeSet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Name        string `json:"name"`
		Code        string `json:"code"`
		Category    string `json:"category"`
		Description string `json:"description"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "代码集请求格式错误")
		return
	}

	now := time.Now().UTC()
	tag, err := server.deps.DB.Exec(r.Context(),
		`UPDATE standard_codes SET name=$1, code=$2, category=$3, description=$4, updated_at=$5 WHERE id=$6`,
		req.Name, req.Code, req.Category, req.Description, now, id)
	if err != nil {
		server.deps.Logger.Error("update code set failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新代码集失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "代码集不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id})
}

func (server *Server) handleDeleteCodeSet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	_, _ = server.deps.DB.Exec(r.Context(), `DELETE FROM standard_code_values WHERE code_set_id=$1`, id)
	tag, err := server.deps.DB.Exec(r.Context(), `DELETE FROM standard_codes WHERE id=$1`, id)
	if err != nil {
		server.deps.Logger.Error("delete code set failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "删除代码集失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "代码集不存在")
		return
	}
	httpx.Success(w, nil)
}

func (server *Server) handleCloneCodeSet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var src standardCodeSetRow
	err := server.deps.DB.QueryRow(r.Context(),
		`SELECT id, code, name, category, description, status, value_count, created_at, updated_at FROM standard_codes WHERE id=$1`, id).
		Scan(&src.ID, &src.Code, &src.Name, &src.Category, &src.Description, &src.Status, &src.ValueCount, &src.CreatedAt, &src.UpdatedAt)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "代码集不存在")
		return
	}

	newID := idutil.New("cs")
	now := time.Now().UTC()
	clone := standardCodeSetRow{
		ID: newID, Code: src.Code + "_copy", Name: src.Name + "（副本）",
		Category: src.Category, Description: src.Description,
		Status: "active", ValueCount: 0, CreatedAt: now, UpdatedAt: now,
	}
	_, err = server.deps.DB.Exec(r.Context(),
		`INSERT INTO standard_codes (id, code, name, category, description, status, value_count, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		clone.ID, clone.Code, clone.Name, clone.Category, clone.Description, clone.Status, clone.ValueCount, clone.CreatedAt, clone.UpdatedAt)
	if err != nil {
		server.deps.Logger.Error("clone code set failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "克隆代码集失败")
		return
	}

	rows, err := server.deps.DB.Query(r.Context(), `SELECT id FROM standard_code_values WHERE code_set_id=$1`, id)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var vid string
			if scanErr := rows.Scan(&vid); scanErr == nil {
				var sv standardCodeValueRow
				if scanRowErr := server.deps.DB.QueryRow(r.Context(),
					`SELECT id, code_set_id, code, name, description, sort_order, status, created_at, updated_at FROM standard_code_values WHERE id=$1`, vid).
					Scan(&sv.ID, &sv.CodeSetID, &sv.Code, &sv.Name, &sv.Description, &sv.SortOrder, &sv.Status, &sv.CreatedAt, &sv.UpdatedAt); scanRowErr == nil {
					sv.ID = idutil.New("cv")
					sv.CodeSetID = newID
					sv.CreatedAt = now
					sv.UpdatedAt = now
					_, _ = server.deps.DB.Exec(r.Context(),
						`INSERT INTO standard_code_values (id, code_set_id, code, name, description, sort_order, status, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
						sv.ID, sv.CodeSetID, sv.Code, sv.Name, sv.Description, sv.SortOrder, sv.Status, sv.CreatedAt, sv.UpdatedAt)
					clone.ValueCount++
				}
			}
		}
		_, _ = server.deps.DB.Exec(r.Context(), `UPDATE standard_codes SET value_count=$1 WHERE id=$2`, clone.ValueCount, newID)
	}

	httpx.Success(w, clone)
}

func (server *Server) handleImportCodeSets(w http.ResponseWriter, r *http.Request) {
	httpx.Success(w, map[string]any{"imported": 0, "message": "import not implemented yet"})
}

// ── Standard module — code values ──────────────────────────────────

func (server *Server) handleListCodeValues(w http.ResponseWriter, r *http.Request) {
	codeSetCode := r.PathValue("code")

	var codeSetID string
	err := server.deps.DB.QueryRow(r.Context(), `SELECT id FROM standard_codes WHERE code=$1`, codeSetCode).Scan(&codeSetID)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "代码集不存在")
		return
	}

	rows, err := server.deps.DB.Query(r.Context(), `SELECT id, code_set_id, code, name, description, sort_order, status, created_at, updated_at FROM standard_code_values WHERE code_set_id=$1 ORDER BY sort_order ASC`, codeSetID)
	if err != nil {
		server.deps.Logger.Error("list code values failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "查询代码值列表失败")
		return
	}
	defer rows.Close()

	items := make([]standardCodeValueRow, 0)
	for rows.Next() {
		var row standardCodeValueRow
		if err := rows.Scan(&row.ID, &row.CodeSetID, &row.Code, &row.Name, &row.Description, &row.SortOrder, &row.Status, &row.CreatedAt, &row.UpdatedAt); err != nil {
			server.deps.Logger.Error("scan code value failed", "error", err)
			httpx.Error(w, http.StatusInternalServerError, 500, "解析代码值数据失败")
			return
		}
		items = append(items, row)
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateCodeValue(w http.ResponseWriter, r *http.Request) {
	codeSetCode := r.PathValue("code")

	var codeSetID string
	err := server.deps.DB.QueryRow(r.Context(), `SELECT id FROM standard_codes WHERE code=$1`, codeSetCode).Scan(&codeSetID)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "代码集不存在")
		return
	}

	var req struct {
		Code        string `json:"code"`
		Name        string `json:"name"`
		Description string `json:"description"`
		SortOrder   int    `json:"sortOrder"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "代码值请求格式错误")
		return
	}
	if req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, 400, "代码值名称不能为空")
		return
	}

	id := idutil.New("cv")
	now := time.Now().UTC()
	row := standardCodeValueRow{
		ID: id, CodeSetID: codeSetID, Code: req.Code, Name: req.Name,
		Description: req.Description, SortOrder: req.SortOrder,
		Status: "active", CreatedAt: now, UpdatedAt: now,
	}
	_, err = server.deps.DB.Exec(r.Context(),
		`INSERT INTO standard_code_values (id, code_set_id, code, name, description, sort_order, status, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		row.ID, row.CodeSetID, row.Code, row.Name, row.Description, row.SortOrder, row.Status, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		server.deps.Logger.Error("create code value failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "创建代码值失败")
		return
	}
	_, _ = server.deps.DB.Exec(r.Context(), `UPDATE standard_codes SET value_count = value_count + 1, updated_at = $1 WHERE id = $2`, now, codeSetID)
	httpx.Success(w, row)
}

func (server *Server) handleUpdateCodeValue(w http.ResponseWriter, r *http.Request) {
	codeSetCode := r.PathValue("code")
	id := r.PathValue("id")

	var codeSetID string
	err := server.deps.DB.QueryRow(r.Context(), `SELECT id FROM standard_codes WHERE code=$1`, codeSetCode).Scan(&codeSetID)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "代码集不存在")
		return
	}

	var req struct {
		Code        string `json:"code"`
		Name        string `json:"name"`
		Description string `json:"description"`
		SortOrder   int    `json:"sortOrder"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "代码值请求格式错误")
		return
	}

	now := time.Now().UTC()
	tag, err := server.deps.DB.Exec(r.Context(),
		`UPDATE standard_code_values SET code=$1, name=$2, description=$3, sort_order=$4, updated_at=$5 WHERE id=$6 AND code_set_id=$7`,
		req.Code, req.Name, req.Description, req.SortOrder, now, id, codeSetID)
	if err != nil {
		server.deps.Logger.Error("update code value failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "更新代码值失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "代码值不存在")
		return
	}
	httpx.Success(w, map[string]string{"id": id})
}

func (server *Server) handleDeleteCodeValue(w http.ResponseWriter, r *http.Request) {
	codeSetCode := r.PathValue("code")
	id := r.PathValue("id")

	var codeSetID string
	err := server.deps.DB.QueryRow(r.Context(), `SELECT id FROM standard_codes WHERE code=$1`, codeSetCode).Scan(&codeSetID)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, 404, "代码集不存在")
		return
	}

	tag, err := server.deps.DB.Exec(r.Context(), `DELETE FROM standard_code_values WHERE id=$1 AND code_set_id=$2`, id, codeSetID)
	if err != nil {
		server.deps.Logger.Error("delete code value failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "删除代码值失败")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, 404, "代码值不存在")
		return
	}
	_, _ = server.deps.DB.Exec(r.Context(), `UPDATE standard_codes SET value_count = GREATEST(value_count - 1, 0), updated_at = now() WHERE id = $1`, codeSetID)
	httpx.Success(w, nil)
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
