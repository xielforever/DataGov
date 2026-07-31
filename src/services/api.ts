import type {
  AuthUser,
  LoginRequestData,
  LoginResponseData,
  ForgotPasswordResponse,
  ResetPasswordResponse,
  RegisterData,
  RegisterResponse,
  CreateQualityRuleData,
  CreateCheckBatchData,
  CreateReportData,
  CreateSensitiveScanTaskData,
  CreateAuditLogExportData,
  CreateBusinessDomainData,
  UpdateBusinessDomainData,
  RegisterAssetTablesData,
  CreateMetadataDataSourceData,
  CreateMetadataDataSourceResult,
  DriftIntegrationStatus,
  DriftInstanceInfo,
  DriftRegistration,
  DriftBindingInfo,
  TagKey,
  TagValue,
  TagKeyWithValues,
  CreateMetricData,
  UpdateMetricData,
  CreateServiceApiData,
  CreateStandardDefinitionData,
  UpdateStandardDefinitionData,
  CreateStandardMappingData,
  CreateSyncTaskData,
  ProcessApprovalData,
  CreateUserData,
  UpdateUserData,
  CreateRoleData,
  UpdateRoleData,
  CreateOrgData,
  UpdateOrgData,
  CreateNotificationData,
  UpdateSystemConfigData,
  CreateModelData,
  UpdateModelData,
  AiAssistantRequest,
  AiBehaviorEventData,
  AiConversation,
  AiConversationDetail,
  AiFeedbackData,
  AiPreference,
  AiContextPreview,
  AiTokenUsageOverview,
  AiObservabilityOverview,
  AiToolInfo,
  CreateAiConversationData,
  PreviewAiContextData,
  UpdateAiConversationData,
  AiAssistantResponse,
  IamPermission,
  GovernanceOverviewData,
} from "../types/api";

// 相对路径，Vite dev proxy 转发到 Go 后端，生产环境由 nginx/CDN 反向代理
const BASE_URL = "/api/v1";
export const AUTH_TOKEN_STORAGE_KEY = "datagov.auth.token";
export const AUTH_USER_STORAGE_KEY = "datagov.auth.user";

export function getStoredAuthToken() {
  return localStorage.getItem(AUTH_TOKEN_STORAGE_KEY) || "";
}

export function getStoredAuthUser(): AuthUser | null {
  const raw = localStorage.getItem(AUTH_USER_STORAGE_KEY);
  if (!raw) return null;
  try {
    return JSON.parse(raw) as AuthUser;
  } catch {
    clearAuthSession();
    return null;
  }
}

export function persistAuthSession(session: LoginResponseData) {
  localStorage.setItem(AUTH_TOKEN_STORAGE_KEY, session.token);
  localStorage.setItem(AUTH_USER_STORAGE_KEY, JSON.stringify(session.user));
}

export function clearAuthSession() {
  localStorage.removeItem(AUTH_TOKEN_STORAGE_KEY);
  localStorage.removeItem(AUTH_USER_STORAGE_KEY);
  localStorage.removeItem("datagov.authenticated");
}

function withAuthHeaders(options?: RequestInit) {
  const headers = new Headers(options?.headers);
  const token = getStoredAuthToken();
  if (token && !headers.has("Authorization")) {
    headers.set("Authorization", `Bearer ${token}`);
  }
  return { ...options, headers };
}

async function fetchJson(url: string, options?: RequestInit): Promise<any> {
  const response = await fetch(`${BASE_URL}${url}`, withAuthHeaders(options));
  let json: { code?: number; message?: string; data?: unknown } | null = null;
  try {
    json = await response.json();
  } catch {
    json = null;
  }
  if (!response.ok) {
    throw new Error(json?.message || `Failed to fetch: ${response.statusText}`);
  }
  if (!json || json.code !== 0) {
    throw new Error(json?.message || "API Error");
  }
  return json.data;
}

// Auth
export const login = (data: LoginRequestData) =>
  fetchJson("/auth/login", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  }) as Promise<LoginResponseData>;

export const registerUser = (data: RegisterData) =>
  fetchJson("/auth/register", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  }) as Promise<RegisterResponse>;

export const fetchCurrentUser = () =>
  fetchJson("/auth/me") as Promise<AuthUser>;

export const logout = () =>
  fetchJson("/auth/logout", {
    method: "POST",
  }) as Promise<{ success: boolean }>;

export const forgotPassword = (email: string) =>
  fetchJson("/auth/forgot-password", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email }),
  }) as Promise<ForgotPasswordResponse>;

export const resetPassword = (token: string, newPassword: string) =>
  fetchJson("/auth/reset-password", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ token, newPassword }),
  }) as Promise<ResetPasswordResponse>;

// Home
export const fetchHomeGovernanceOverview =
  (): Promise<GovernanceOverviewData> => fetchJson("/home/governance-overview");

// AI Assistant
export const fetchAiCapabilities = () => fetchJson("/ai/capabilities");
export const askAiAssistant = (data: AiAssistantRequest) =>
  fetchJson("/ai/assistant/messages", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  }) as Promise<AiAssistantResponse>;
export const fetchAiConversations = (params?: {
  search?: string;
  includeArchived?: boolean;
  limit?: number;
}) => {
  const query = new URLSearchParams();
  if (params?.search) query.set("search", params.search);
  if (params?.includeArchived) query.set("includeArchived", "true");
  if (params?.limit) query.set("limit", String(params.limit));
  const suffix = query.toString() ? `?${query.toString()}` : "";
  return fetchJson(`/ai/conversations${suffix}`) as Promise<AiConversation[]>;
};
export const createAiConversation = (data: CreateAiConversationData) =>
  fetchJson("/ai/conversations", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  }) as Promise<AiConversation>;
export const fetchAiConversationDetail = (id: string) =>
  fetchJson(`/ai/conversations/${id}`) as Promise<AiConversationDetail>;
export const updateAiConversation = (
  id: string,
  data: UpdateAiConversationData,
) =>
  fetchJson(`/ai/conversations/${id}`, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  }) as Promise<AiConversation>;
export const sendAiConversationMessage = (
  conversationId: string,
  data: AiAssistantRequest,
) =>
  fetchJson(`/ai/conversations/${conversationId}/messages`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  }) as Promise<AiAssistantResponse>;
export const regenerateAiMessage = (messageId: string) =>
  fetchJson(`/ai/messages/${messageId}/regenerate`, {
    method: "POST",
  }) as Promise<AiAssistantResponse>;
export const submitAiMessageFeedback = (
  messageId: string,
  data: AiFeedbackData,
) =>
  fetchJson(`/ai/messages/${messageId}/feedback`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  }) as Promise<{ success: boolean }>;
export const recordAiBehaviorEvent = (data: AiBehaviorEventData) =>
  fetchJson("/ai/behavior-events", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  }) as Promise<{ success: boolean }>;
export const fetchAiPreferences = () =>
  fetchJson("/ai/preferences") as Promise<AiPreference>;
export const updateAiPreferences = (data: AiPreference) =>
  fetchJson("/ai/preferences", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  }) as Promise<AiPreference>;
export const previewAiContext = (data: PreviewAiContextData) =>
  fetchJson("/ai/context/preview", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  }) as Promise<AiContextPreview>;
export const fetchAiTokenUsage = () =>
  fetchJson("/ai/token-usage") as Promise<AiTokenUsageOverview>;
export const fetchAiTools = () =>
  fetchJson("/ai/tools") as Promise<AiToolInfo[]>;
export const fetchAiObservability = () =>
  fetchJson("/ai/observability") as Promise<AiObservabilityOverview>;

// Dashboard
export const fetchDashboardStats = () => fetchJson("/dashboard/stats");
export const fetchDashboardRecentTables = () =>
  fetchJson("/dashboard/recent-tables");
export const fetchDashboardQualityTrends = () =>
  fetchJson("/dashboard/quality-trends");
export const fetchDashboardTasks = () => fetchJson("/dashboard/tasks");

// Data Quality
export const fetchQualityRules = () => fetchJson("/quality/rules");
export const createQualityRule = (data: CreateQualityRuleData) =>
  fetchJson("/quality/rules", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const updateQualityRuleStatus = (id: string, status: string) =>
  fetchJson(`/quality/rules/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchQualityRuleTemplates = () =>
  fetchJson("/quality/rule-templates");
export const fetchQualityCheckBatches = () =>
  fetchJson("/quality/check-batches");
export const fetchQualityCheckIssues = (batchId?: string) =>
  fetchJson(
    batchId
      ? `/quality/check-issues?batchId=${batchId}`
      : "/quality/check-issues",
  );
export const createQualityCheckBatch = (data: CreateCheckBatchData) =>
  fetchJson("/quality/check-batches", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const updateQualityIssueStatus = (id: string, status: string) =>
  fetchJson(`/quality/check-issues/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchQualityMonitorOverview = () =>
  fetchJson("/quality/monitor-overview");
export const fetchQualityMonitorTrends = () =>
  fetchJson("/quality/monitor-trends");
export const fetchQualityMonitorAlerts = () =>
  fetchJson("/quality/monitor-alerts");
export const fetchQualityMonitorRuleHealth = () =>
  fetchJson("/quality/monitor-rule-health");
export const updateQualityMonitorAlertStatus = (id: string, status: string) =>
  fetchJson(`/quality/monitor-alerts/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchQualityReportOverview = () =>
  fetchJson("/quality/report-overview");
export const fetchQualityReportTrends = () =>
  fetchJson("/quality/report-trends");
export const fetchQualityReportDomains = () =>
  fetchJson("/quality/report-domains");
export const fetchQualityReportIssues = () =>
  fetchJson("/quality/report-issues");
export const fetchQualityReportRemediation = () =>
  fetchJson("/quality/report-remediation");
export const fetchQualityReportReports = () => fetchJson("/quality/reports");
export const createQualityReport = (data: CreateReportData) =>
  fetchJson("/quality/reports", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const exportQualityReport = (id: string) =>
  fetchJson(`/quality/reports/${id}/export`, {
    method: "POST",
  });

// Data Security
export const fetchSecurityLevelOverview = () =>
  fetchJson("/security/level-overview");
export const fetchSecurityLevelDistribution = () =>
  fetchJson("/security/level-distribution");
export const fetchSecurityLevelRules = () => fetchJson("/security/level-rules");
export const fetchSecurityLevelAssets = () =>
  fetchJson("/security/level-assets");
export const fetchSecurityLevelReviews = () =>
  fetchJson("/security/level-reviews");
export const updateSecurityLevelReviewStatus = (id: string, status: string) =>
  fetchJson(`/security/level-reviews/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchSensitiveScanOverview = () =>
  fetchJson("/security/sensitive-scan-overview");
export const fetchSensitiveScanTasks = () =>
  fetchJson("/security/sensitive-scan-tasks");
export const fetchSensitiveScanRules = () =>
  fetchJson("/security/sensitive-scan-rules");
export const fetchSensitiveScanFindings = () =>
  fetchJson("/security/sensitive-scan-findings");
export const createSensitiveScanTask = (data: CreateSensitiveScanTaskData) =>
  fetchJson("/security/sensitive-scan-tasks", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const updateSensitiveFindingStatus = (id: string, status: string) =>
  fetchJson(`/security/sensitive-scan-findings/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchDataMaskOverview = () =>
  fetchJson("/security/data-mask-overview");
export const fetchDataMaskPolicies = () =>
  fetchJson("/security/data-mask-policies");
export const fetchDataMaskRules = () => fetchJson("/security/data-mask-rules");
export const fetchDataMaskValidations = () =>
  fetchJson("/security/data-mask-validations");
export const updateDataMaskPolicyStatus = (id: string, status: string) =>
  fetchJson(`/security/data-mask-policies/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchAccessControlOverview = () =>
  fetchJson("/security/access-overview");
export const fetchAccessControlPolicies = () =>
  fetchJson("/security/access-policies");
export const fetchAccessControlApplications = () =>
  fetchJson("/security/access-applications");
export const fetchAccessControlGrants = () =>
  fetchJson("/security/access-grants");
export const fetchAccessControlRisks = () =>
  fetchJson("/security/access-risks");
export const processAccessApplication = (
  id: string,
  action: "approve" | "reject",
) =>
  fetchJson(`/security/access-applications/${id}/process`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ action }),
  });
export const revokeAccessGrant = (id: string) =>
  fetchJson(`/security/access-grants/${id}/revoke`, {
    method: "POST",
  });
export const fetchAuditLogOverview = () =>
  fetchJson("/security/audit-overview");
export const fetchAuditLogEvents = (params?: {
  keyword?: string;
  result?: string;
  risk?: string;
}) => {
  const search = new URLSearchParams();
  if (params?.keyword) search.set("keyword", params.keyword);
  if (params?.result) search.set("result", params.result);
  if (params?.risk) search.set("risk", params.risk);
  const query = search.toString();
  return fetchJson(
    query ? `/security/audit-events?${query}` : "/security/audit-events",
  );
};
export const fetchAuditLogRisks = () => fetchJson("/security/audit-risks");
export const updateAuditLogRiskStatus = (id: string, status: string) =>
  fetchJson(`/security/audit-risks/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchAuditLogExports = () => fetchJson("/security/audit-exports");
export const createAuditLogExport = (data: CreateAuditLogExportData) =>
  fetchJson("/security/audit-exports", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const fetchAuditLogRetentionPolicies = () =>
  fetchJson("/security/audit-retention-policies");

// Business Domain
export const fetchBusinessDomains = (params?: {
  status?: string;
  keyword?: string;
}) => {
  const search = new URLSearchParams();
  if (params?.status) search.set("status", params.status);
  if (params?.keyword) search.set("keyword", params.keyword);
  const query = search.toString();
  return fetchJson(query ? `/business-domains?${query}` : "/business-domains");
};
export const fetchBusinessDomainOptions = () =>
  fetchJson("/business-domains/options");
export const createBusinessDomain = (data: CreateBusinessDomainData) =>
  fetchJson("/business-domains", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const updateBusinessDomain = (
  id: string,
  data: UpdateBusinessDomainData,
) =>
  fetchJson(`/business-domains/${id}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const updateBusinessDomainStatus = (id: string, status: string) =>
  fetchJson(`/business-domains/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });

// Asset Overview
export const fetchAssetCoreMetrics = () => fetchJson("/assets/core-metrics");
export const fetchAssetLayerDistribution = () =>
  fetchJson("/assets/layer-distribution");
export const fetchAssetBusinessDomains = () =>
  fetchJson("/assets/business-domains");
export const fetchAssetDataSources = () => fetchJson("/assets/data-sources");
export const fetchAssetGrowthTrend = () => fetchJson("/assets/growth-trend");
export const fetchAssetHealthMetrics = () =>
  fetchJson("/assets/health-metrics");
export const fetchAssetHotAssets = () => fetchJson("/assets/hot-assets");
export const fetchAssetPendingItems = () => fetchJson("/assets/pending-items");
export const fetchAssetCatalog = (params?: {
  keyword?: string;
  domains?: string[];
  layers?: string[];
  sensitivities?: string[];
  sources?: string[];
  tags?: string[];
  certified?: boolean;
  sortField?: string;
  sortOrder?: string;
  page?: number;
  pageSize?: number;
}) => {
  const search = new URLSearchParams();
  if (params?.keyword) search.set("keyword", params.keyword);
  params?.domains?.forEach((value) => search.append("domain", value));
  params?.layers?.forEach((value) => search.append("layer", value));
  params?.sensitivities?.forEach((value) =>
    search.append("sensitivity", value),
  );
  params?.sources?.forEach((value) => search.append("source", value));
  params?.tags?.forEach((value) => search.append("tag", value));
  if (params?.certified) search.set("certified", "true");
  if (params?.sortField) search.set("sortField", params.sortField);
  if (params?.sortOrder) search.set("sortOrder", params.sortOrder);
  if (params?.page) search.set("page", String(params.page));
  if (params?.pageSize) search.set("pageSize", String(params.pageSize));
  const query = search.toString();
  return fetchJson(query ? `/assets/catalog?${query}` : "/assets/catalog");
};
export const fetchAssetCatalogDetail = (id: string) =>
  fetchJson(`/assets/catalog/${id}/detail`);
export const fetchAssetRegisterOptions = () =>
  fetchJson("/assets/register-options");
export const registerAssetTables = (data: RegisterAssetTablesData) =>
  fetchJson("/assets/register", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const fetchLineageData = (center?: string) =>
  fetchJson(center ? `/assets/lineage?center=${center}` : "/assets/lineage");
export const fetchMapData = () => fetchJson("/assets/map");

// Metadata
export const fetchMetadataDataSources = () =>
  fetchJson("/metadata/data-sources");
export const createMetadataDataSource = (
  data: CreateMetadataDataSourceData,
): Promise<CreateMetadataDataSourceResult> =>
  fetchJson("/metadata/data-sources", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const syncMetadataDataSource = (id: string): Promise<MetadataSyncRun> =>
  fetchJson(`/metadata/data-sources/${id}/sync`, {
    method: "POST",
  });
export interface MetadataSyncRunSummary {
  tablesDiscovered?: number;
  tablesUpserted?: number;
  columnsUpserted?: number;
  tablesStale?: number;
  driftInstanceId?: string;
  driftConnectionId?: number;
}
export interface MetadataSyncRun {
  id: string;
  dataSourceId: string;
  status: string;
  startedAt: string;
  finishedAt?: string;
  message: string;
  summary?: MetadataSyncRunSummary;
}
export const fetchDataSourceSyncRuns = (
  id: string,
): Promise<MetadataSyncRun[]> =>
  fetchJson(`/metadata/data-sources/${id}/sync-runs`);
export interface DataSourcePreviewResult {
  dataSourceId: string;
  table: string;
  items: Record<string, unknown>[];
  columns: Record<string, unknown>[];
  rowCount: number;
  truncated: boolean;
  driftInstanceId?: string;
}
export const previewDataSourceTable = (
  id: string,
  table: string,
  limit = 50,
): Promise<DataSourcePreviewResult> =>
  fetchJson(`/metadata/data-sources/${id}/preview`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ table, limit }),
  });
export const updateMetadataDataSourceStatus = (id: string, status: string) =>
  fetchJson(`/metadata/data-sources/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export interface DataSourceConnectionTestResult {
  status: "success" | "failed";
  latencyMs: number;
  message: string;
  checkedAt: string;
  sample: Record<string, unknown>;
}
// 测试数据源连接。契约优先经 Drift 数据面代理测试（CONTRACT.md §5 step3）；
// Drift 未配置时后端退回 DataGov 直连兜底。结果 sample.via 标识实际路径。
export const testMetadataDataSource = (
  id: string,
): Promise<DataSourceConnectionTestResult> =>
  fetchJson(`/metadata/data-sources/${id}/test`, { method: "POST" });
export const fetchMetadataQueryData = () => fetchJson("/metadata/query");
export const fetchMetadataMaintainData = () => fetchJson("/metadata/maintain");

// Data Service — Metric Manage（指标管理归入质量域，后端路由为 /quality/metric*）
export const fetchMetricOverview = () => fetchJson("/quality/metric-overview");
export const fetchMetrics = (params?: {
  keyword?: string;
  type?: string;
  category?: string;
  status?: string;
}) => {
  const search = new URLSearchParams();
  if (params?.keyword) search.set("keyword", params.keyword);
  if (params?.type) search.set("type", params.type);
  if (params?.category) search.set("category", params.category);
  if (params?.status) search.set("status", params.status);
  const query = search.toString();
  return fetchJson(query ? `/quality/metrics?${query}` : "/quality/metrics");
};
export const createMetric = (data: CreateMetricData) =>
  fetchJson("/quality/metrics", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const updateMetricStatus = (id: string, status: string) =>
  fetchJson(`/quality/metrics/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchMetricCategories = () =>
  fetchJson("/quality/metric-categories");

// Data Service — API Management
export const fetchServiceApiOverview = () => fetchJson("/service/api-overview");
export const fetchServiceApis = (params?: {
  keyword?: string;
  status?: string;
  category?: string;
}) => {
  const search = new URLSearchParams();
  if (params?.keyword) search.set("keyword", params.keyword);
  if (params?.status) search.set("status", params.status);
  if (params?.category) search.set("category", params.category);
  const query = search.toString();
  return fetchJson(query ? `/service/apis?${query}` : "/service/apis");
};
export const createServiceApi = (data: CreateServiceApiData) =>
  fetchJson("/service/apis", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const updateServiceApiStatus = (id: string, status: string) =>
  fetchJson(`/service/apis/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });

// Data Service — Data Sharing
export const fetchDataSharingOverview = () =>
  fetchJson("/service/sharing-overview");
export const fetchServiceShares = (params?: {
  keyword?: string;
  level?: string;
  type?: string;
  category?: string;
}) => {
  const search = new URLSearchParams();
  if (params?.keyword) search.set("keyword", params.keyword);
  if (params?.level) search.set("level", params.level);
  if (params?.type) search.set("type", params.type);
  if (params?.category) search.set("category", params.category);
  const query = search.toString();
  return fetchJson(query ? `/service/shares?${query}` : "/service/shares");
};
export const applyShareAsset = (id: string) =>
  fetchJson(`/service/shares/${id}/apply`, {
    method: "POST",
  });

// Data Standard
export const fetchStandardDefinitions = () =>
  fetchJson("/standard/definitions");
export const createStandardDefinition = (data: CreateStandardDefinitionData) =>
  fetchJson("/standard/definitions", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const updateStandardDefinition = (
  id: string,
  data: UpdateStandardDefinitionData,
) =>
  fetchJson(`/standard/definitions/${id}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const offlineStandardDefinition = (id: string) =>
  fetchJson(`/standard/definitions/${id}/offline`, {
    method: "POST",
  });
export const importStandardDefinitions = (file: File) => {
  const formData = new FormData();
  formData.append("file", file);
  return fetchJson("/standard/definitions/import", {
    method: "POST",
    body: formData,
  });
};
export const fetchStandardMappings = () => fetchJson("/standard/mappings");
export const updateStandardMappingStatus = (id: string, status: string) =>
  fetchJson(`/standard/mappings/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const rescanStandardMappings = () =>
  fetchJson("/standard/mappings/rescan", {
    method: "POST",
  });
export const createManualMapping = (data: any) =>
  fetchJson("/standard/mappings", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const fetchStandardEvaluations = () =>
  fetchJson("/standard/evaluations");
export const triggerStandardEvaluation = () =>
  fetchJson("/standard/evaluations/run", {
    method: "POST",
  });
export const exportStandardEvalReport = () =>
  fetchJson("/standard/evaluations/export", {
    method: "POST",
  });

// Code Manage
export const fetchCodeSets = () => fetchJson("/standard/codes");
export const createCodeSet = (data: any) =>
  fetchJson("/standard/codes", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const updateCodeSet = (id: string, data: any) =>
  fetchJson(`/standard/codes/${id}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const deleteCodeSet = (id: string) =>
  fetchJson(`/standard/codes/${id}`, {
    method: "DELETE",
  });
export const cloneCodeSet = (id: string) =>
  fetchJson(`/standard/codes/${id}/clone`, {
    method: "POST",
  });
export const importCodeSets = (file: File) => {
  const formData = new FormData();
  formData.append("file", file);
  return fetchJson("/standard/codes/import", {
    method: "POST",
    body: formData,
  });
};
export const fetchCodeValues = (code: string) =>
  fetchJson(`/standard/codes/${code}/values`);
export const createCodeValue = (code: string, data: any) =>
  fetchJson(`/standard/codes/${code}/values`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const updateCodeValue = (code: string, id: string, data: any) =>
  fetchJson(`/standard/codes/${code}/values/${id}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const deleteCodeValue = (code: string, id: string) =>
  fetchJson(`/standard/codes/${code}/values/${id}`, {
    method: "DELETE",
  });

// Data Development
export const fetchModels = () => fetchJson("/development/models");
export const createModel = (data: CreateModelData) =>
  fetchJson("/development/models", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const updateModel = (id: string, data: UpdateModelData) =>
  fetchJson(`/development/models/${id}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const deleteModel = (id: string) =>
  fetchJson(`/development/models/${id}`, {
    method: "DELETE",
  });
export const updateModelStatus = (id: string, status: string) =>
  fetchJson(`/development/models/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const applyModelSync = (id: string, reason: string) =>
  fetchJson(`/development/models/${id}/sync`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ reason }),
  });
export const fetchModelSyncLogs = (id: string) =>
  fetchJson(`/development/models/${id}/sync-logs`);
export const fetchTaskScheduleOverview = () =>
  fetchJson("/development/schedule-overview");
export const fetchTaskSchedules = (params?: {
  keyword?: string;
  status?: string;
  cycle?: string;
}) => {
  const search = new URLSearchParams();
  if (params?.keyword) search.set("keyword", params.keyword);
  if (params?.status) search.set("status", params.status);
  if (params?.cycle) search.set("cycle", params.cycle);
  const query = search.toString();
  return fetchJson(
    query ? `/development/schedules?${query}` : "/development/schedules",
  );
};
export const updateTaskScheduleStatus = (id: string, status: string) =>
  fetchJson(`/development/schedules/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const runTaskSchedule = (id: string) =>
  fetchJson(`/development/schedules/${id}/run`, {
    method: "POST",
  });
export const fetchTaskScheduleDependencies = () =>
  fetchJson("/development/schedule-dependencies");
export const fetchTaskScheduleCalendars = () =>
  fetchJson("/development/schedule-calendars");
export const fetchTaskScheduleBackfills = () =>
  fetchJson("/development/schedule-backfills");
export const createTaskScheduleBackfill = (data: any) =>
  fetchJson("/development/schedule-backfills", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const fetchTaskOpsOverview = () =>
  fetchJson("/development/ops/overview");
export const fetchTaskOpsInstances = (params?: {
  keyword?: string;
  status?: string;
}) => {
  const search = new URLSearchParams();
  if (params?.keyword) search.set("keyword", params.keyword);
  if (params?.status) search.set("status", params.status);
  const query = search.toString();
  return fetchJson(
    query
      ? `/development/ops/instances?${query}`
      : "/development/ops/instances",
  );
};
export const rerunTaskInstance = (id: string) =>
  fetchJson(`/development/ops/instances/${id}/rerun`, {
    method: "POST",
  });
export const stopTaskInstance = (id: string) =>
  fetchJson(`/development/ops/instances/${id}/stop`, {
    method: "POST",
  });
export const fetchTaskOpsLogs = (instanceId?: string) =>
  fetchJson(
    instanceId
      ? `/development/logs?instance_id=${instanceId}`
      : "/development/logs",
  );
export const fetchTaskOpsRecoveryPlans = () =>
  fetchJson("/development/ops/recovery-plans");
export const updateTaskOpsRecoveryPlanStatus = (id: string, status: string) =>
  fetchJson(`/development/ops/recovery-plans/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchTaskOpsAlerts = () => fetchJson("/development/ops/alerts");
export const updateTaskOpsAlertStatus = (id: string, status: string) =>
  fetchJson(`/development/ops/alerts/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchTaskOpsQueues = () => fetchJson("/development/ops/queues");

// System Management
export const fetchIamPermissions = () =>
  fetchJson("/iam/permissions") as Promise<IamPermission[]>;
export const fetchIamRolePermissions = (roleId: string) =>
  fetchJson(`/iam/roles/${roleId}/permissions`) as Promise<string[]>;
export const updateIamRolePermissions = (
  roleId: string,
  permissions: string[],
) =>
  fetchJson(`/iam/roles/${roleId}/permissions`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ permissions }),
  }) as Promise<string[]>;
export const fetchUserManageOverview = () => fetchJson("/system/user-overview");
export const fetchSystemUsers = (params?: {
  keyword?: string;
  status?: string;
}) => {
  const search = new URLSearchParams();
  if (params?.keyword) search.set("keyword", params.keyword);
  if (params?.status) search.set("status", params.status);
  const query = search.toString();
  return fetchJson(query ? `/system/users?${query}` : "/system/users");
};
export const updateSystemUserStatus = (id: string, status: string) =>
  fetchJson(`/system/users/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchUserLoginPolicies = () =>
  fetchJson("/system/user-login-policies");
export const fetchUserOrgBindings = () =>
  fetchJson("/system/user-org-bindings");
export const fetchUserRiskAccounts = () =>
  fetchJson("/system/user-risk-accounts");
export const updateUserRiskAccountStatus = (id: string, status: string) =>
  fetchJson(`/system/user-risk-accounts/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchRoleManageOverview = () => fetchJson("/system/role-overview");
export const fetchSystemRoles = (params?: {
  keyword?: string;
  status?: string;
}) => {
  const search = new URLSearchParams();
  if (params?.keyword) search.set("keyword", params.keyword);
  if (params?.status) search.set("status", params.status);
  const query = search.toString();
  return fetchJson(query ? `/system/roles?${query}` : "/system/roles");
};
export const updateSystemRoleStatus = (id: string, status: string) =>
  fetchJson(`/system/roles/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchRolePermissionGroups = (roleId?: string) =>
  fetchJson(
    roleId
      ? `/system/role-permission-groups?roleId=${roleId}`
      : "/system/role-permission-groups",
  );
export const fetchRoleDataScopes = (roleId?: string) =>
  fetchJson(
    roleId
      ? `/system/role-data-scopes?roleId=${roleId}`
      : "/system/role-data-scopes",
  );
export const fetchRoleMembers = (roleId?: string) =>
  fetchJson(
    roleId ? `/system/role-members?roleId=${roleId}` : "/system/role-members",
  );
export const fetchRoleRisks = (roleId?: string) =>
  fetchJson(
    roleId ? `/system/role-risks?roleId=${roleId}` : "/system/role-risks",
  );
export const updateRoleRiskStatus = (id: string, status: string) =>
  fetchJson(`/system/role-risks/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchOrgManageOverview = () => fetchJson("/system/org-overview");
export const fetchSystemOrgs = (params?: {
  keyword?: string;
  status?: string;
}) => {
  const search = new URLSearchParams();
  if (params?.keyword) search.set("keyword", params.keyword);
  if (params?.status) search.set("status", params.status);
  const query = search.toString();
  return fetchJson(query ? `/system/orgs?${query}` : "/system/orgs");
};
export const updateSystemOrgStatus = (id: string, status: string) =>
  fetchJson(`/system/orgs/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchOrgResponsibilities = (orgId?: string) =>
  fetchJson(
    orgId
      ? `/system/org-responsibilities?orgId=${orgId}`
      : "/system/org-responsibilities",
  );
export const fetchOrgStewards = (orgId?: string) =>
  fetchJson(
    orgId ? `/system/org-stewards?orgId=${orgId}` : "/system/org-stewards",
  );
export const fetchOrgChanges = (orgId?: string) =>
  fetchJson(
    orgId ? `/system/org-changes?orgId=${orgId}` : "/system/org-changes",
  );
export const updateOrgChangeStatus = (id: string, status: string) =>
  fetchJson(`/system/org-changes/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchNotificationOverview = () =>
  fetchJson("/system/notification-overview");
export const fetchNotificationTemplates = (params?: {
  keyword?: string;
  status?: string;
}) => {
  const search = new URLSearchParams();
  if (params?.keyword) search.set("keyword", params.keyword);
  if (params?.status) search.set("status", params.status);
  const query = search.toString();
  return fetchJson(
    query
      ? `/system/notification-templates?${query}`
      : "/system/notification-templates",
  );
};
export const updateNotificationTemplateStatus = (id: string, status: string) =>
  fetchJson(`/system/notification-templates/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchNotificationSubscriptions = (templateId?: string) =>
  fetchJson(
    templateId
      ? `/system/notification-subscriptions?templateId=${templateId}`
      : "/system/notification-subscriptions",
  );
export const fetchNotificationChannels = () =>
  fetchJson("/system/notification-channels");
export const fetchNotificationMessages = (templateId?: string) =>
  fetchJson(
    templateId
      ? `/system/notification-messages?templateId=${templateId}`
      : "/system/notification-messages",
  );
export const updateNotificationMessageStatus = (id: string, status: string) =>
  fetchJson(`/system/notification-messages/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchOperationLogOverview = () =>
  fetchJson("/system/operation-log-overview");
export const fetchOperationLogEvents = (params?: {
  keyword?: string;
  risk?: string;
  result?: string;
}) => {
  const search = new URLSearchParams();
  if (params?.keyword) search.set("keyword", params.keyword);
  if (params?.risk) search.set("risk", params.risk);
  if (params?.result) search.set("result", params.result);
  const query = search.toString();
  return fetchJson(
    query
      ? `/system/operation-log-events?${query}`
      : "/system/operation-log-events",
  );
};
export const updateOperationLogEventStatus = (id: string, status: string) =>
  fetchJson(`/system/operation-log-events/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchOperationLogObjects = () =>
  fetchJson("/system/operation-log-objects");
export const fetchOperationLogDiffs = (eventId?: string) =>
  fetchJson(
    eventId
      ? `/system/operation-log-diffs?eventId=${eventId}`
      : "/system/operation-log-diffs",
  );
export const fetchOperationLogExports = () =>
  fetchJson("/system/operation-log-exports");
export const createOperationLogExport = (data: any) =>
  fetchJson("/system/operation-log-exports", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const fetchSystemConfigOverview = () =>
  fetchJson("/system/config-overview");
// Drift 数据面集成状态（联邦实例级聚合）
export const fetchDriftStatus = (): Promise<DriftIntegrationStatus> =>
  fetchJson("/system/drift-status");
// Drift 实例列表（创建数据源表单多选用，不再支持 env 过滤；实例选择与 env 无关）
export const fetchDriftInstances = (): Promise<DriftInstanceInfo[]> =>
  fetchJson("/metadata/drift-instances");

// Drift 支持的数据源类型列表（从 Drift 实例动态读取，前端据此渲染类型选择列表）
export interface SupportedDbTypeInfo {
  type: string; // 类型标识（DataGov 存储用），如 "MySQL"
  dbType: string; // Drift 注册用 db_type，如 "mysql"
  displayName: string; // 前端展示名
  category: string; // 分类：关系型 / 大数据 / NoSQL / OLAP ...
  defaultPort: number; // 默认端口
  registrable?: boolean; // Drift 数据面当前是否实际可注册连接（true=已接入，false=待接入）
}
export const fetchSupportedDbTypes = (): Promise<SupportedDbTypeInfo[]> =>
  fetchJson("/metadata/supported-db-types");

// 数据源 ↔ Drift 实例绑定管理（详情抽屉「已绑定 Drift 实例」用）
// 查询某数据源已绑定的 Drift 实例列表（含注册状态明细）
export const fetchDataSourceDriftBindings = (
  datasourceId: string,
): Promise<DriftBindingInfo[]> =>
  fetchJson(`/metadata/data-sources/${datasourceId}/drift-bindings`);
// 补绑单个 Drift 实例（向该实例注册连接），返回 DriftRegistration 含单实例明细
export const registerDriftBinding = (
  datasourceId: string,
  instanceId: string,
): Promise<DriftRegistration> =>
  fetchJson(
    `/metadata/data-sources/${datasourceId}/drift-bindings/${instanceId}`,
    { method: "POST" },
  );
// 解绑单个 Drift 实例（仅删本地绑定行，不调 Drift 删连接）
export const unbindDriftBinding = (
  datasourceId: string,
  instanceId: string,
): Promise<{ datasourceId: string; instanceId: string }> =>
  fetchJson(
    `/metadata/data-sources/${datasourceId}/drift-bindings/${instanceId}`,
    { method: "DELETE" },
  );

// Drift 实例增删改（数据面集成页管理用）
export interface DriftInstanceInput {
  id?: string; // create 不传（后端自动生成 drift_<rand>）；edit 用路径参数，不用此字段
  name: string;
  endpoint: string;
  token?: string;
  tags?: Record<string, string>;
  description?: string;
}
export const createDriftInstance = (
  data: DriftInstanceInput,
): Promise<DriftInstanceInfo> =>
  fetchJson("/metadata/drift-instances", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const updateDriftInstance = (
  id: string,
  data: DriftInstanceInput,
): Promise<DriftInstanceInfo> =>
  fetchJson(`/metadata/drift-instances/${id}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const deleteDriftInstance = (id: string): Promise<{ id: string }> =>
  fetchJson(`/metadata/drift-instances/${id}`, { method: "DELETE" });

// 自动纳管 Drift 实例（联邦握手自动获取 token）。
// 用户选「自动握手」模式提交 endpoint + handshake_secret，后端调 Drift 握手端点
// 拿 token 并入库，前端全程不见 token 明文。失败时后端返回可操作中文 message（成为 Error.message）。
// 注：datagov_id 不在请求体里——它是本 DataGov 的全局身份（env DATAGOV_ID），由后端从 cfg 注入。
// 注：id 不在请求体里——后端自动生成 drift_<rand>，前端全程不接触实例 ID。
export interface ProvisionDriftInstanceInput {
  name: string;
  endpoint: string;
  tags?: Record<string, string>;
  handshake_secret: string;
  description?: string;
}
export interface ProvisionDriftInstanceResult {
  instance: DriftInstanceInfo;
  handshake: string; // "ok"
}
export const provisionDriftInstance = (
  data: ProvisionDriftInstanceInput,
): Promise<ProvisionDriftInstanceResult> =>
  fetchJson("/metadata/drift-instances/provision", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });

// Drift 标签词表（受控词表）：键 + 每键可选值
export const fetchTagDictionary = (): Promise<TagKeyWithValues[]> =>
  fetchJson("/system/tag-dictionary");
export const fetchTagKeys = (): Promise<TagKey[]> =>
  fetchJson("/system/tag-keys");
export const createTagKey = (data: Partial<TagKey>): Promise<TagKey> =>
  fetchJson("/system/tag-keys", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const updateTagKey = (
  id: string,
  data: Partial<TagKey>,
): Promise<TagKey> =>
  fetchJson(`/system/tag-keys/${id}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const deleteTagKey = (id: string): Promise<{ id: string }> =>
  fetchJson(`/system/tag-keys/${id}`, { method: "DELETE" });
export const fetchTagValues = (keyId: string): Promise<TagValue[]> =>
  fetchJson(`/system/tag-keys/${keyId}/values`);
export const createTagValue = (
  keyId: string,
  data: Partial<TagValue>,
): Promise<TagValue> =>
  fetchJson(`/system/tag-keys/${keyId}/values`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const updateTagValue = (
  id: string,
  data: Partial<TagValue>,
): Promise<TagValue> =>
  fetchJson(`/system/tag-values/${id}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const deleteTagValue = (id: string): Promise<{ id: string }> =>
  fetchJson(`/system/tag-values/${id}`, { method: "DELETE" });
export const fetchSystemConfigParams = (params?: {
  keyword?: string;
  status?: string;
}) => {
  const search = new URLSearchParams();
  if (params?.keyword) search.set("keyword", params.keyword);
  if (params?.status) search.set("status", params.status);
  const query = search.toString();
  return fetchJson(
    query ? `/system/config-params?${query}` : "/system/config-params",
  );
};
export const updateSystemConfigParamStatus = (id: string, status: string) =>
  fetchJson(`/system/config-params/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchSystemConfigIntegrations = () =>
  fetchJson("/system/config-integrations");
export const fetchSystemRuntimeSwitches = () =>
  fetchJson("/system/runtime-switches");
export const updateSystemRuntimeSwitchStatus = (id: string, status: string) =>
  fetchJson(`/system/runtime-switches/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchSystemEnvironmentPolicies = () =>
  fetchJson("/system/environment-policies");
export const fetchSystemConfigChanges = () =>
  fetchJson("/system/config-changes");
export const updateSystemConfigChangeStatus = (id: string, status: string) =>
  fetchJson(`/system/config-changes/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });

// Approvals
export const fetchApprovals = () => fetchJson("/approvals");
export const processApproval = (id: string, action: "approve" | "reject") =>
  fetchJson(`/approvals/${id}/process`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ action }),
  });

// Development Scripts
export const fetchScripts = () => fetchJson("/development/scripts");
export const createScript = (data: any) =>
  fetchJson("/development/scripts", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const updateScript = (id: string, data: any) =>
  fetchJson(`/development/scripts/${id}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const runScript = (id: string) =>
  fetchJson(`/development/scripts/${id}/run`, {
    method: "POST",
  });
export const publishScript = (id: string) =>
  fetchJson(`/development/scripts/${id}/publish`, {
    method: "POST",
  });
export const fetchScriptVersions = (id: string) =>
  fetchJson(`/development/scripts/${id}/versions`);

// Data Sync
export const fetchSyncOverview = () => fetchJson("/development/sync-overview");
export const fetchSyncTasks = (params?: {
  keyword?: string;
  status?: string;
  syncType?: string;
}) => {
  const search = new URLSearchParams();
  if (params?.keyword) search.set("keyword", params.keyword);
  if (params?.status) search.set("status", params.status);
  if (params?.syncType) search.set("syncType", params.syncType);
  const query = search.toString();
  return fetchJson(
    query ? `/development/sync-tasks?${query}` : "/development/sync-tasks",
  );
};
export const updateSyncTaskStatus = (id: string, status: string) =>
  fetchJson(`/development/sync-tasks/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const fetchSyncLogs = (taskId?: string) =>
  fetchJson(
    taskId
      ? `/development/sync-logs?taskId=${taskId}`
      : "/development/sync-logs",
  );

// Realtime Compute (Flink)
export const fetchFlinkOverview = () =>
  fetchJson("/development/flink-overview");
export const fetchFlinkTasks = (params?: {
  keyword?: string;
  status?: string;
}) => {
  const search = new URLSearchParams();
  if (params?.keyword) search.set("keyword", params.keyword);
  if (params?.status) search.set("status", params.status);
  const query = search.toString();
  return fetchJson(
    query ? `/development/flink-tasks?${query}` : "/development/flink-tasks",
  );
};
export const updateFlinkTaskStatus = (id: string, status: string) =>
  fetchJson(`/development/flink-tasks/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });

// Task Orchestration
export const fetchOrchestrations = () =>
  fetchJson("/development/orchestrations");
export const fetchDagNodes = (orchestrationId?: string) =>
  fetchJson(
    orchestrationId
      ? `/development/orchestrations/${orchestrationId}/dag-nodes`
      : "/development/orchestrations/dag-nodes",
  );
export const fetchDagRunHistory = (orchestrationId?: string) =>
  fetchJson(
    orchestrationId
      ? `/development/orchestrations/${orchestrationId}/dag-run-history`
      : "/development/orchestrations/dag-run-history",
  );
export const updateOrchestrationStatus = (id: string, status: string) =>
  fetchJson(`/development/orchestrations/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const runOrchestration = (id: string) =>
  fetchJson(`/development/orchestrations/${id}/run`, {
    method: "POST",
  });

// Metadata Collect
export const fetchCollectTasks = (params?: {
  keyword?: string;
  status?: string;
}) => {
  const search = new URLSearchParams();
  if (params?.keyword) search.set("keyword", params.keyword);
  if (params?.status) search.set("status", params.status);
  const query = search.toString();
  return fetchJson(
    query ? `/metadata/collect-tasks?${query}` : "/metadata/collect-tasks",
  );
};
export const fetchCollectRecords = (taskId?: string) =>
  fetchJson(
    taskId
      ? `/metadata/collect-records?taskId=${taskId}`
      : "/metadata/collect-records",
  );
export const fetchCollectRules = () => fetchJson("/metadata/collect-rules");
export const createCollectTask = (data: any) =>
  fetchJson("/metadata/collect-tasks", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const updateCollectTaskStatus = (id: string, status: string) =>
  fetchJson(`/metadata/collect-tasks/${id}/status`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ status }),
  });
export const runCollectTask = (id: string) =>
  fetchJson(`/metadata/collect-tasks/${id}/run`, { method: "POST" });
export const updateCollectTask = (id: string, data: any) =>
  fetchJson(`/metadata/collect-tasks/${id}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const createCollectRule = (data: any) =>
  fetchJson("/metadata/collect-rules", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const updateCollectRule = (id: string, data: any) =>
  fetchJson(`/metadata/collect-rules/${id}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
export const deleteCollectRule = (id: string) =>
  fetchJson(`/metadata/collect-rules/${id}`, { method: "DELETE" });
export const toggleCollectRule = (id: string) =>
  fetchJson(`/metadata/collect-rules/${id}/toggle`, { method: "POST" });

// Operations Monitor
export const fetchOpsServices = () => fetchJson("/ops/services");
export const fetchOpsAlerts = (resolved?: boolean) => {
  const params = resolved !== undefined ? `?resolved=${resolved}` : "";
  return fetchJson(`/ops/alerts${params}`);
};
export const resolveOpsAlert = (id: string) =>
  fetchJson(`/ops/alerts/${id}/resolve`, {
    method: "POST",
  });

// Metadata Models
export const fetchMetadataModels = () => fetchJson("/metadata/models");
export const updateMetadataModel = (id: string, data: UpdateModelData) =>
  fetchJson(`/metadata/models/${id}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });

// Filter Options
export const fetchDataLayers = () => fetchJson("/filter-options/data-layers");
export const fetchSensitivities = () =>
  fetchJson("/filter-options/sensitivities");
export const fetchTagOptions = () => fetchJson("/filter-options/tag-options");
export const fetchSourceTypes = () => fetchJson("/filter-options/source-types");
export const fetchDataSourceCategories = () =>
  fetchJson("/filter-options/data-source-categories");
export const fetchQualityDomains = () =>
  fetchJson("/filter-options/quality-domains");
export const fetchStandardDomains = () =>
  fetchJson("/filter-options/standard-domains");
export const fetchStandardDatabases = () =>
  fetchJson("/filter-options/standard-databases");
