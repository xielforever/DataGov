// Shared API types for DataGov

export interface AuthUser {
  id: string;
  username: string;
  realName: string;
  roles: string[];
  permissions: string[];
  avatar?: string;
  department?: string;
  lastLoginAt?: string;
}

export interface LoginRequestData {
  username: string;
  password: string;
  rememberMe?: boolean;
}

export interface LoginResponseData {
  token: string;
  expiresAt: string;
  user: AuthUser;
}

export interface RegisterData {
  username: string;
  password: string;
  email: string;
  realName?: string;
}

export interface RegisterResponse {
  id: string;
  username: string;
  realName: string;
  email: string;
  status: string;
  createdAt: string;
}

export interface CreateQualityRuleData {
  name: string;
  category: string;
  severity: string;
  dataSource: string;
  tableName: string;
  fieldName: string;
  checkExpression: string;
  threshold: string;
  schedule: string;
  description?: string;
}

export interface CreateCheckBatchData {
  name: string;
  ruleIds: string[];
  schedule?: string;
}

export interface CreateReportData {
  name: string;
  period: string;
  domains?: string[];
}

export interface CreateSensitiveScanTaskData {
  name: string;
  ruleIds: string[];
  targetSources: string[];
  scope: string;
}

export interface CreateAuditLogExportData {
  startTime: string;
  endTime: string;
  format: string;
  filters?: Record<string, string>;
}

export interface CreateBusinessDomainData {
  name: string;
  code: string;
  parentId?: string;
  owner?: string;
  description?: string;
}

export interface UpdateBusinessDomainData {
  name?: string;
  owner?: string;
  description?: string;
  status?: string;
}

export interface RegisterAssetTablesData {
  dataSourceId: string;
  databaseId?: string | null;
  tableIds?: string[];
  tables?: Array<{
    id?: string;
    name: string;
    database: string;
    schema?: string;
  }>;
  assetName?: string;
  businessDomain?: string;
  domain?: string;
  dataLayer?: string;
  owner?: string;
  department?: string;
  description?: string;
  sensitivity?: string;
  tags?: string[];
}

export interface CreateMetadataDataSourceData {
  name: string;
  type: string;
  host: string;
  port: number;
  database: string;
  username: string;
  password: string;
  env: string;
  owner?: string;
  department?: string;
  description?: string;
  tags?: string[];
  driftInstanceIds?: string[]; // 用户多选的 Drift 实例。选择独立于 env/tags，
  // MySQL/PostgreSQL 创建时必须至少传一个用于数据面注册；其他类型不传。
}

// 单个 Drift 实例向其注册的结果明细（联邦：多实例分别注册）
export interface DriftBindingResult {
  instanceId: string;
  registered: boolean;
  message: string;
}

// 创建数据源返回的 Drift 注册状态（CONTRACT.md §5：创建不依赖 Drift，但反馈注册结果）
export interface DriftRegistration {
  registered: boolean; // 至少一个实例注册成功
  message: string;
  bindings: DriftBindingResult[]; // 每个选中实例的注册明细
}

// 创建数据源聚合结果：数据源 + Drift 注册状态
export interface CreateMetadataDataSourceResult {
  dataSource: Record<string, unknown>;
  driftRegistration: DriftRegistration;
}

// Drift 实例公共信息（创建表单选择 + 数据面集成管理用，不含 token）
export interface DriftInstanceInfo {
  id: string;
  name: string;
  endpoint: string;
  tags: Record<string, string>;
  status: string;
  description: string;
}

// Drift 支持的数据源类型（从 Drift 实例动态读取，前端据此渲染类型选择列表）
export interface SupportedDbTypeInfo {
  type: string; // 类型标识（DataGov 存储用），如 "MySQL"
  dbType: string; // Drift 注册用 db_type，如 "mysql"
  displayName: string; // 前端展示名
  category: string; // 分类：关系型 / 大数据 / NoSQL / OLAP ...
  defaultPort: number; // 默认端口
  registrable?: boolean; // Drift 数据面当前是否实际可注册连接（true=已接入，false=待接入）
  sources?: string[]; // 合并自哪些 Drift 实例（联邦多实例 fan-out，可选）
}

// 数据源 ↔ Drift 实例绑定的展示视图（详情抽屉「已绑定 Drift 实例」用）。
// 含实例展示名 + 注册状态，前端据此渲染并可解绑/补绑。
export interface DriftBindingInfo {
  instanceId: string;
  instanceName: string;
  endpoint: string;
  tags: Record<string, string>;
  connName: string;
  registerStatus: "registered" | "failed" | "pending";
  registerMessage: string;
  registeredAt: string;
  updatedAt: string;
}

// Drift 数据面集成状态（系统管理 → 数据面集成页）。
// 联邦多实例：Instances 为每个 Drift 实例的探活结果；OverallStatus 为聚合判定。
export interface DriftIntegrationStatus {
  configured: boolean; // driftClient 是否已配置
  reachable: boolean; // 至少一个实例可达
  overallStatus: string; // all_up / some_down / all_down / no_instances / not_configured
  instances: DriftInstanceStatus[]; // 每个 Drift 实例的探活结果
  registeredCount: number; // 所有实例 governed 连接数之和
  checkedAt: string; // 最近检查时间（UTC RFC3339）
  message: string; // 不可达/未配置/部分降级时的说明
}

// 单个 Drift 实例的状态。
export interface DriftInstanceStatus {
  instanceId: string;
  endpoint: string;
  tags: Record<string, string>;
  reachable: boolean;
  status: string; // ok/UP/...；不可达时为 "unreachable"
  version: string;
  error: string; // 不可达时的错误说明
}

// ---- Drift 标签词表（受控词表）----

// 标签键（如 env / region / cloud）。
export interface TagKey {
  id: string; // 键名本身，如 env
  name: string; // 展示名：环境 / 地域
  description: string;
  sortOrder: number;
}

// 某键下的一个可选值（如 env 键下 dev）。
export interface TagValue {
  id: string; // 形如 env:dev
  keyId: string;
  value: string; // dev
  label: string; // 展示标签：开发 / 生产
  sortOrder: number;
}

// 聚合视图：一个键及其全部可选值。供标签输入器一次加载。
export interface TagKeyWithValues extends TagKey {
  values: TagValue[];
}

export interface CreateMetricData {
  name: string;
  code: string;
  category: string;
  unit: string;
  formula: string;
  description?: string;
  owner?: string;
}

export interface UpdateMetricData {
  name?: string;
  category?: string;
  unit?: string;
  formula?: string;
  description?: string;
  status?: string;
}

export interface CreateServiceApiData {
  name: string;
  path: string;
  method: string;
  dataSource: string;
  description?: string;
  rateLimit?: number;
}

export interface CreateStandardDefinitionData {
  code: string;
  name: string;
  domain: string;
  type: string;
  length: number | string;
  description?: string;
}

export interface UpdateStandardDefinitionData {
  name?: string;
  domain?: string;
  type?: string;
  length?: number | string;
  description?: string;
  status?: string;
}

export interface CreateStandardMappingData {
  standardId: string;
  database: string;
  tableName: string;
  fieldName: string;
  transformRule?: string;
}

export interface CreateSyncTaskData {
  name: string;
  sourceId: string;
  targetId: string;
  syncType: string;
  schedule?: string;
  description?: string;
}

export interface ProcessApprovalData {
  action: "approve" | "reject";
  comment?: string;
}

export interface CreateUserData {
  username: string;
  name: string;
  email: string;
  roleIds: string[];
  orgId?: string;
}

export interface UpdateUserData {
  name?: string;
  email?: string;
  roleIds?: string[];
  orgId?: string;
  status?: string;
}

export interface CreateRoleData {
  name: string;
  code: string;
  description?: string;
  permissionIds?: string[];
}

export interface UpdateRoleData {
  name?: string;
  description?: string;
  permissionIds?: string[];
  status?: string;
}

export interface IamPermission {
  id: string;
  code: string;
  name: string;
  description: string;
  module: string;
}

export interface CreateOrgData {
  name: string;
  code: string;
  parentId?: string;
  managerId?: string;
  description?: string;
}

export interface UpdateOrgData {
  name?: string;
  managerId?: string;
  description?: string;
  status?: string;
}

export interface CreateNotificationData {
  title: string;
  content: string;
  type: string;
  targetUsers?: string[];
}

export interface UpdateSystemConfigData {
  value: string;
  description?: string;
}

export type AiCapabilityType =
  | "write-sql"
  | "review-sql"
  | "lineage-impact"
  | "knowledge-explain"
  | "quality-rule"
  | "ops-diagnosis";

export interface AiCapability {
  id: AiCapabilityType;
  title: string;
  description: string;
  prompt: string;
  icon: string;
  accent: string;
}

export interface AiAssistantContext {
  viewId: string;
  viewTitle: string;
  url: string;
  selection?: string;
  scriptId?: string;
  dialect?: string;
  blocks?: AiContextBlock[];
}

export interface AiAssistantRequest {
  capability: AiCapabilityType;
  question: string;
  context: AiAssistantContext;
}

export interface AiAssistantResponse {
  id: string;
  conversationId?: string;
  title: string;
  summary: string;
  answer: string;
  suggestions: string[];
  references: Array<{
    label: string;
    type: string;
  }>;
  createdAt: string;
  confidence: number;
  tokenUsage?: AiTokenUsage;
  contextPreview?: AiContextPreview;
  toolCalls?: AiToolCall[];
}

export interface AiContextBlock {
  id: string;
  type: string;
  title: string;
  content: string;
  priority: number;
  tokenEstimate?: number;
  included?: boolean;
}

export interface AiConversation {
  id: string;
  title: string;
  status: "active" | "archived" | string;
  sourceViewId: string;
  sourceUrl: string;
  favorite: boolean;
  messageCount: number;
  lastMessageAt: string;
  archivedAt?: string;
  context: AiAssistantContext;
}

export interface AiConversationMessage {
  id: string;
  role: "user" | "assistant";
  capability?: AiCapabilityType | string;
  content: string;
  summary?: string;
  suggestions?: string[];
  references?: AiAssistantResponse["references"];
  tokenUsage?: AiTokenUsage;
  createdAt: string;
  status: string;
}

export interface AiConversationDetail {
  conversation: AiConversation;
  messages: AiConversationMessage[];
}

export interface CreateAiConversationData {
  title?: string;
  context: AiAssistantContext;
}

export interface UpdateAiConversationData {
  title?: string;
  favorite?: boolean;
  archived?: boolean;
  status?: string;
}

export interface AiContextPreview {
  blocks: AiContextBlock[];
  totalTokens: number;
  budgetTokens: number;
  redactionHits: number;
  truncated: boolean;
  strategy: string;
  conversationId?: string;
  userMemoryUsed: boolean;
  capabilityTitle?: string;
}

export interface PreviewAiContextData {
  capability: AiCapabilityType;
  question: string;
  conversationId?: string;
  context: AiAssistantContext;
}

export interface AiPreference {
  answerStyle: string;
  sqlDialect: string;
  language: string;
  showTokenPreview: boolean;
  memoryEnabled: boolean;
  updatedAt?: string;
}

export interface AiTokenUsage {
  id?: string;
  messageId?: string;
  model: string;
  inputTokens: number;
  outputTokens: number;
  totalTokens: number;
  latencyMs: number;
}

export interface AiTokenUsageOverview {
  model: string;
  quotaTokens: number;
  usedInputTokens: number;
  usedOutputTokens: number;
  usedTotalTokens: number;
  requestCount: number;
  remainingTokens: number;
  windowDescription: string;
}

export interface AiObservabilityOverview {
  model: string;
  windowDescription: string;
  requestCount: number;
  successCount: number;
  failureCount: number;
  rateLimitedCount: number;
  averageLatencyMs: number;
  totalTokens: number;
  toolCallCount: number;
  redactionHits: number;
}

export interface AiToolCall {
  id?: string;
  toolName: string;
  args: Record<string, unknown>;
  resultSummary: string;
  status: string;
  latencyMs: number;
}

export interface AiToolInfo {
  name: string;
  title: string;
  description: string;
  readonly: boolean;
  enabled: boolean;
}

export interface AiFeedbackData {
  rating: "up" | "down" | "neutral";
  reason?: string;
  comment?: string;
}

export interface AiBehaviorEventData {
  conversationId?: string;
  messageId?: string;
  eventType: string;
  eventPayload?: Record<string, unknown>;
}

export interface ForgotPasswordResponse {
  message: string;
  resetToken?: string;
}

export interface ResetPasswordResponse {
  message: string;
}

export interface GovernanceOverviewData {
  totalRules: number;
  activeRules: number;
  complianceRate: number;
  reviewCount: number;
  pendingReviews: number;
  domainCount: number;
  issuesResolved: number;
  resolvedRate: number;
}

export interface CreateModelData {
  name: string;
  domain: string;
  type: string;
  layer: string;
  dataSourceId: string;
  description?: string;
}

export interface UpdateModelData {
  name?: string;
  domain?: string;
  description?: string;
  entities?: any[];
  relationships?: any[];
}
