package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"datagov/backend/internal/modules/metadata"
	systemmod "datagov/backend/internal/modules/system"
	"datagov/backend/internal/platform/drift"
	"datagov/backend/internal/platform/httpx"
)

func (server *Server) handleListDataSources(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "metadata:data_sources:read"); !ok {
		return
	}
	items, err := server.metadata.ListDataSources(r.Context())
	if err != nil {
		server.writeMetadataError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handleCreateDataSource(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "metadata:data_sources:create"); !ok {
		return
	}

	var request metadata.CreateDataSourceRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid data source request")
		return
	}

	result, err := server.metadata.CreateDataSource(r.Context(), request)
	if err != nil {
		server.writeMetadataError(w, err)
		return
	}
	httpx.Success(w, result)
}

func (server *Server) handleTestDataSource(w http.ResponseWriter, r *http.Request) {
	profile, ok := server.requirePermission(w, r, "metadata:data_sources:test")
	if !ok {
		return
	}
	id := r.PathValue("id")

	// 取数据源名称用于审计展示。对象本身不存在则直接 404，不记审计。
	item, err := server.metadata.GetDataSource(r.Context(), id)
	if err != nil {
		server.writeMetadataError(w, err)
		return
	}

	result, err := server.metadata.TestConnection(r.Context(), id)
	if err != nil {
		// 凭证/Vault 读取失败等以 error 形式返回：同样记一条失败审计，便于运维追溯。
		server.recordDataSourceTestAudit(r.Context(), systemActor(profile, r), id, item.Name, "测试数据源连接失败："+err.Error(), "failed")
		server.writeMetadataError(w, err)
		return
	}

	resultStatus := "success"
	if result.Status != "success" {
		resultStatus = "failed"
	}
	server.recordDataSourceTestAudit(r.Context(), systemActor(profile, r), id, item.Name, "测试数据源连接："+result.Message, resultStatus)
	httpx.Success(w, result)
}

// recordDataSourceTestAudit 记录一次数据源连接测试的审计事件。
// 审计失败不阻断主流程（与 system 模块 RecordAudit 既有调用点一致）。
func (server *Server) recordDataSourceTestAudit(ctx context.Context, actor systemmod.Actor, id, name, detail, status string) {
	risk := "normal"
	if status != "success" {
		risk = "medium"
	}
	_ = server.system.RecordAudit(ctx, actor,
		"metadata.data_source.test", "data_source", id, map[string]any{
			"module":     "元数据管理",
			"objectName": name,
			"detail":     detail,
			"risk":       risk,
			"status":     status,
		})
}

func (server *Server) handleSyncDataSource(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "metadata:data_sources:sync"); !ok {
		return
	}

	run, err := server.metadata.SyncDataSource(r.Context(), r.PathValue("id"))
	if err != nil {
		server.writeMetadataError(w, err)
		return
	}
	httpx.Success(w, run)
}

func (server *Server) handleListDataSourceSyncRuns(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "metadata:data_sources:read"); !ok {
		return
	}
	items, err := server.metadata.ListSyncRuns(r.Context(), r.PathValue("id"), 20)
	if err != nil {
		server.writeMetadataError(w, err)
		return
	}
	httpx.Success(w, items)
}

func (server *Server) handlePreviewDataSource(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "metadata:data_sources:read"); !ok {
		return
	}
	var request metadata.PreviewRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid preview request")
		return
	}
	result, err := server.metadata.PreviewDataSource(r.Context(), r.PathValue("id"), request)
	if err != nil {
		server.writeMetadataError(w, err)
		return
	}
	httpx.Success(w, result)
}

func (server *Server) handleUpdateDataSourceStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "metadata:data_sources:status"); !ok {
		return
	}

	var request metadata.StatusRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid data source status request")
		return
	}

	item, err := server.metadata.UpdateStatus(r.Context(), r.PathValue("id"), request.Status)
	if err != nil {
		server.writeMetadataError(w, err)
		return
	}
	httpx.Success(w, item)
}

// handleListDataSourceDriftBindings 返回某数据源已绑定的 Drift 实例列表（详情抽屉展示用）。
// 权限与读取数据源一致（metadata:data_sources:read）。
func (server *Server) handleListDataSourceDriftBindings(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "metadata:data_sources:read"); !ok {
		return
	}
	items, err := server.metadata.ListBindingsByDataSource(r.Context(), r.PathValue("id"))
	if err != nil {
		server.writeMetadataError(w, err)
		return
	}
	httpx.Success(w, items)
}

// handleRegisterDataSourceDriftBinding 对已存在数据源补绑单个 Drift 实例。
// 权限与创建数据源一致（metadata:data_sources:create，因会向 Drift 注册连接）。
// 返回 DriftRegistration（含单实例 BindingResult 明细）。
func (server *Server) handleRegisterDataSourceDriftBinding(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "metadata:data_sources:create"); !ok {
		return
	}
	registration, err := server.metadata.RegisterBinding(r.Context(), r.PathValue("id"), r.PathValue("instanceId"))
	if err != nil {
		server.writeMetadataError(w, err)
		return
	}
	httpx.Success(w, registration)
}

// handleUnbindDataSourceDriftBinding 解除数据源与某 Drift 实例的绑定（仅删本地 binding 行）。
// 权限与创建数据源一致（metadata:data_sources:create，绑定变更属于写操作）。
func (server *Server) handleUnbindDataSourceDriftBinding(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "metadata:data_sources:create"); !ok {
		return
	}
	if err := server.metadata.UnbindDataSource(r.Context(), r.PathValue("id"), r.PathValue("instanceId")); err != nil {
		server.writeMetadataError(w, err)
		return
	}
	httpx.Success(w, map[string]string{"datasourceId": r.PathValue("id"), "instanceId": r.PathValue("instanceId")})
}

// handleListDriftInstances 返回 Drift 实例公共信息列表（供创建数据源表单选择目标实例）。
// 查询参数 env 可选，按 tags->>'env' 过滤。
func (server *Server) handleListDriftInstances(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "metadata:data_sources:read"); !ok {
		return
	}
		items, err := server.metadata.ListDriftInstances(r.Context())
	if err != nil {
		server.deps.Logger.Error("list drift instances failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "Drift 实例查询失败")
		return
	}
	httpx.Success(w, items)
}

// handleListSupportedDbTypes 返回 Drift 支持的数据源类型列表（前端类型选择渲染用）。
// 失败时降级返回内置兆底列表（不报 500）。
func (server *Server) handleListSupportedDbTypes(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "metadata:data_sources:read"); !ok {
		return
	}
	items, err := server.metadata.ListSupportedDbTypes(r.Context())
	if err != nil {
		server.deps.Logger.Error("list supported db types failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "数据源类型查询失败")
		return
	}
	httpx.Success(w, items)
}

// handleCreateDriftInstance 新建 Drift 实例（权限 system:manage，与数据面集成管理同域）。
func (server *Server) handleCreateDriftInstance(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	var request metadata.CreateDriftInstanceRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid drift instance request")
		return
	}
	item, err := server.metadata.CreateDriftInstance(r.Context(), request)
	if err != nil {
		server.writeMetadataError(w, err)
		return
	}
	httpx.Success(w, item)
}

// handleProvisionDriftInstance 自动纳管 Drift 实例（权限 system:manage）。
// 用户选「自动握手」模式提交 endpoint + handshake_secret，后端调 Drift 联邦握手端点拿 token，
// 复用 CreateDriftInstance 落库，前端全程不见 token 明文。
// datagov_id（本 DataGov 身份）与 datagov_endpoint（本 DataGov 回址）均为平台级全局配置，
// 从 cfg 注入：DATAGOV_ID / DATAGOV_PUBLIC_ENDPOINT（后者空则回退 http://HTTP.Addr()）。
func (server *Server) handleProvisionDriftInstance(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	var request metadata.ProvisionDriftInstanceRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid drift provision request")
		return
	}
	result, err := server.metadata.ProvisionDriftInstance(
		r.Context(), request,
		server.deps.Config.Drift.DatagovID,
		server.datagovPublicEndpoint(),
	)
	if err != nil {
		server.writeProvisionError(w, err)
		return
	}
	httpx.Success(w, result)
}

// handleUpdateDriftInstance 编辑指定 Drift 实例的可编辑字段。
func (server *Server) handleUpdateDriftInstance(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	var request metadata.UpdateDriftInstanceRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.Error(w, http.StatusBadRequest, 400, "invalid drift instance request")
		return
	}
	item, err := server.metadata.UpdateDriftInstance(r.Context(), r.PathValue("id"), request)
	if err != nil {
		server.writeMetadataError(w, err)
		return
	}
	httpx.Success(w, item)
}

// handleDeleteDriftInstance 软删除指定 Drift 实例（置 deleted_at）。
func (server *Server) handleDeleteDriftInstance(w http.ResponseWriter, r *http.Request) {
	if _, ok := server.requirePermission(w, r, "system:manage"); !ok {
		return
	}
	if err := server.metadata.DeleteDriftInstance(r.Context(), r.PathValue("id")); err != nil {
		server.writeMetadataError(w, err)
		return
	}
	httpx.Success(w, map[string]string{"id": r.PathValue("id")})
}

func (server *Server) writeMetadataError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, metadata.ErrDataSourceNotFound):
		httpx.Error(w, http.StatusNotFound, 404, "数据源不存在")
	case errors.Is(err, metadata.ErrDriftInstanceNotFound):
		httpx.Error(w, http.StatusNotFound, 404, "Drift 实例不存在")
	case errors.Is(err, metadata.ErrBindingNotFound):
		httpx.Error(w, http.StatusNotFound, 404, "Drift 绑定不存在")
	case errors.Is(err, metadata.ErrNoDriftBinding):
		httpx.Error(w, http.StatusBadRequest, 400, "数据源未绑定 Drift 实例，请先在详情中补绑")
	case errors.Is(err, metadata.ErrDriftNotConfigured):
		httpx.Error(w, http.StatusBadGateway, 502, "Drift 数据面未配置")
	case errors.Is(err, metadata.ErrSyncNotSupported):
		httpx.Error(w, http.StatusBadRequest, 400, "该数据源类型暂不支持 Drift 同步")
	default:
		// Drift 实例校验类错误（必填缺失、endpoint/ID 冲突、name=endpoint）是裸 errors.New 字符串，
		// 直接把消息透传给前端，并归为 400 而非 500。
		msg := err.Error()
		if strings.Contains(msg, "are required") || strings.Contains(msg, "已被其他实例占用") || strings.Contains(msg, "实例 ID 已存在") || strings.Contains(msg, "不能与 endpoint 相同") || strings.Contains(msg, "请先为脚本") || strings.Contains(msg, "当前仅支持") || strings.Contains(msg, "script content") || strings.Contains(msg, "table is required") {
			httpx.Error(w, http.StatusBadRequest, 400, msg)
			return
		}
		server.deps.Logger.Error("metadata request failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "数据源服务异常")
	}
}

// datagovPublicEndpoint 返回握手时告诉 Drift 的本 DataGov 回址（Drift 反向调用控制面用）。
// 优先配置的 DATAGOV_PUBLIC_ENDPOINT（生产部署须填可达回址）；空则回退 http://HTTP.Addr()。
// 注意：HTTP.Addr() 默认 127.0.0.1:8080，对 Drift 通常不可达——生产环境务必配置 PUBLIC_ENDPOINT。
func (server *Server) datagovPublicEndpoint() string {
	if ep := strings.TrimSpace(server.deps.Config.Drift.PublicEndpoint); ep != "" {
		return strings.TrimRight(ep, "/")
	}
	return fmt.Sprintf("http://%s", server.deps.Config.HTTP.Addr())
}

// writeProvisionError 把自动纳管（握手）失败映射成可操作中文提示 + 合适 HTTP 码。
// 每种失败都告诉用户下一步（加 CIDR / 改 secret / 启用联邦 / 在 Drift 声明 DataGov），
// 符合「错误必须可操作」约束。落库冲突（endpoint/ID 冲突）透传 service 的中文消息，走 400。
func (server *Server) writeProvisionError(w http.ResponseWriter, err error) {
	// 所有握手/纳管失败统一记 Warn（client.Handshake 已记录 Drift 响应详情，
	// 这里补 HTTP 边界视角：哪类失败被返回给前端）。便于运维统计失败频率/模式。
	switch {
	case errors.Is(err, drift.ErrDriftUnreachable):
		server.deps.Logger.Warn("provision drift handshake unreachable", "error", err)
		httpx.Error(w, http.StatusBadGateway, 502, "无法连接 Drift，请检查 endpoint 是否正确、Drift 是否正在运行")
	case errors.Is(err, drift.ErrFederationDisabled):
		server.deps.Logger.Warn("provision drift handshake: federation disabled", "error", err)
		httpx.Error(w, http.StatusBadGateway, 502, "Drift 未启用联邦，请联系 Drift 管理员开启联邦功能（federation.enabled）")
	case errors.Is(err, drift.ErrDatagovNotDeclared):
		// datagov_id 现为全局配置（DATAGOV_ID），提示里点名该配置值，便于运维核对。
		server.deps.Logger.Warn("provision drift handshake: datagov not declared in drift",
			"datagov_id", server.deps.Config.Drift.DatagovID, "error", err)
		httpx.Error(w, http.StatusBadRequest, 400, fmt.Sprintf("Drift 侧未配置本 DataGov，请先在 Drift 调 POST /api/v1/federation/trusted-datagov 添加本 DataGov（id = 当前 DATAGOV_ID 配置值「%s」）", server.deps.Config.Drift.DatagovID))
	case errors.Is(err, drift.ErrSecretMismatch):
		server.deps.Logger.Warn("provision drift handshake: secret mismatch", "error", err)
		httpx.Error(w, http.StatusUnauthorized, 401, "握手密钥不匹配，请确认与 Drift 侧 trusted_datagov 配置的 handshake_secret 完全一致")
	case errors.Is(err, drift.ErrIPNotAllowed):
		server.deps.Logger.Warn("provision drift handshake: ip not allowed", "error", err)
		httpx.Error(w, http.StatusForbidden, 403, "本机出口 IP 不在 Drift 白名单，请在 Drift 的 trusted_datagov.allowed_cidrs 加入本 DataGov 出口 IP/CIDR")
	case errors.Is(err, drift.ErrInstanceRevoked):
		server.deps.Logger.Warn("provision drift handshake: instance revoked", "error", err)
		httpx.Error(w, http.StatusForbidden, 403, "该 DataGov 实例已被 Drift 吊销，请联系 Drift 管理员解除吊销后重试")
	case errors.Is(err, drift.ErrHandshakeRateLimited):
		server.deps.Logger.Warn("provision drift handshake: rate limited", "error", err)
		httpx.Error(w, http.StatusTooManyRequests, 429, "握手过于频繁，请稍后再试")
	default:
		// 配置缺失（DATAGOV_ID 未配）、落库冲突（endpoint/ID 冲突）、必填校验、name=endpoint：裸 errors.New 字符串，
		// 透传中文消息，归 400（配置/输入问题，非 500）。输入校验类不打 Warn（用户输入错误，非系统异常）。
		msg := err.Error()
		if strings.Contains(msg, "are required") || strings.Contains(msg, "未配置") || strings.Contains(msg, "已被其他实例占用") || strings.Contains(msg, "实例 ID 已存在") || strings.Contains(msg, "不能与 endpoint 相同") {
			httpx.Error(w, http.StatusBadRequest, 400, msg)
			return
		}
		server.deps.Logger.Error("provision drift instance failed", "error", err)
		httpx.Error(w, http.StatusInternalServerError, 500, "自动纳管 Drift 实例失败")
	}
}
