package metadata

import (
	"context"
	"errors"
	"strings"

	"datagov/backend/internal/platform/drift"
)

// 本文件实现 drift.TokenRefresher 的服务层落地（联调问题 1：token 生命周期）。
//
// 背景：Drift 重握手会吊销同名 DataGov 的旧 API key（RevokeAPIKeysByName），
// DataGov 静态存储在 drift_instances.token 的凭据会静默失效，导致所有 Drift
// 依赖功能（采集/查询/连接测试）集体 401。
//
// 方案：drift.Client 收到 401 时回调 RefreshDriftInstanceToken —— 用实例持久化的
// handshake_secret 重握手拿新 token → 写回 drift_instances → 客户端重试一次。
// 装配见 cmd/datagov-api/main.go（ConfigureDriftRehandshake + SetTokenRefresher）。

// ConfigureDriftRehandshake 注入本 DataGov 的联邦身份（DATAGOV_ID / 回址），
// 供 401 自动重握手使用。datagovID 为空时自动重握手不生效（保留原 401）。
func (service *Service) ConfigureDriftRehandshake(datagovID, datagovEndpoint string) {
	service.driftDatagovID = strings.TrimSpace(datagovID)
	service.driftDatagovEndpoint = strings.TrimRight(strings.TrimSpace(datagovEndpoint), "/")
}

// RefreshDriftInstanceToken 实现 drift.TokenRefresher：401 时用持久化的
// handshake_secret 重握手，刷新 drift_instances.token 并返回新 token。
//
// 并发安全：全局互斥（driftRefreshMu）+ 拿锁后复读 DB——并发 401 只握手一次，
// 后到者直接复用先到者刷新的 token（Drift 重握手会吊销旧 key，重复握手会互相作废）。
// token/secret 全程不打日志。
func (service *Service) RefreshDriftInstanceToken(ctx context.Context, inst drift.Instance) (string, error) {
	if service.driftClient == nil {
		return "", errors.New("drift client not configured")
	}
	if service.driftDatagovID == "" {
		return "", errors.New("DATAGOV_ID 未配置，无法自动重握手")
	}

	service.driftRefreshMu.Lock()
	defer service.driftRefreshMu.Unlock()

	// 拿锁后复读：另一并发请求可能已完成刷新，直接复用即可（避免重复握手互相吊销）。
	var dbToken, secret, endpoint string
	err := service.db.QueryRow(ctx, `
		SELECT token, handshake_secret, endpoint
		FROM drift_instances
		WHERE id = $1 AND deleted_at IS NULL
	`, inst.ID).Scan(&dbToken, &secret, &endpoint)
	if err != nil {
		return "", err
	}
	if dbToken != "" && dbToken != inst.Token {
		service.logger.Info("drift token already refreshed by concurrent request", "instance_id", inst.ID)
		return dbToken, nil
	}
	if secret == "" {
		// 手动 token 模式（未存 secret）：无法自动重握手，提示运维路径。
		return "", errors.New("实例未持久化 handshake_secret，无法自动重握手：请在系统管理重新自动纳管该实例")
	}

	result, err := service.driftClient.Handshake(ctx, endpoint, service.driftDatagovID, service.driftDatagovEndpoint, secret)
	if err != nil {
		// 哨兵 error 原样冒泡（ErrSecretMismatch/ErrIPNotAllowed/...），日志由 client 记录。
		return "", err
	}

	if _, err := service.db.Exec(ctx, `
		UPDATE drift_instances
		SET token = $1, status = 'online', last_check_at = now(),
		    last_check_msg = '401 自动重握手成功', updated_at = now()
		WHERE id = $2 AND deleted_at IS NULL
	`, result.Token, inst.ID); err != nil {
		// 落库失败仍返回新 token 让本次请求成功（下次 401 会再走一遍刷新）。
		service.logger.Warn("drift token refreshed but persist failed", "instance_id", inst.ID, "error", err)
	}
	service.logger.Info("drift token auto re-handshake ok", "instance_id", inst.ID, "role", result.Role)
	return result.Token, nil
}
