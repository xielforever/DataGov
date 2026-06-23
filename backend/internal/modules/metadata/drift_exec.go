package metadata

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"datagov/backend/internal/platform/drift"
	"datagov/backend/internal/platform/drift/balancer"
)

var (
	ErrDriftNotConfigured = errors.New("drift client is not configured")
	ErrNoDriftBinding     = errors.New("no registered drift binding for data source")
	ErrSyncNotSupported   = errors.New("data source type does not support drift sync")
)

// DriftConnection 描述一次可执行的 Drift 连接上下文。
type DriftConnection struct {
	Instance     drift.Instance
	ConnectionID int64
	ConnName     string
	DBType       string
}

// driftSupportedType 判断数据源类型是否可走 Drift 数据面。
func driftSupportedType(dsType string) bool {
	switch strings.ToLower(strings.TrimSpace(dsType)) {
	case "mysql", "postgresql":
		return true
	default:
		return false
	}
}

// driftDialect 将 DataGov 数据源类型映射为 Drift dialect/db_type。
func driftDialect(dsType string) string {
	switch strings.ToLower(strings.TrimSpace(dsType)) {
	case "mysql":
		return "mysql"
	default:
		return "postgresql"
	}
}

// ResolveDriftConnection 为数据源解析第一个可用的 Drift 绑定与 connection_id。
//
// 联邦负载均衡（plan_drift_load_balancing.md）：按 service.balancer.Pick
// 决定的顺序逐个尝试；service.balancer == nil 时退到原始顺序（sequential 行为）。
// 失败切换下一个（HA 兜底）；首次成功即返回。
// 注意：本路径不推进游标（advanceLBCursor 只在 testViaDrift 路径触发），
// 避免把"预览/同步"流量也算进 LB 分布。
func (service *Service) ResolveDriftConnection(ctx context.Context, dataSourceID string) (DriftConnection, error) {
	var out DriftConnection
	if service.driftClient == nil {
		return out, ErrDriftNotConfigured
	}
	item, err := service.GetDataSource(ctx, dataSourceID)
	if err != nil {
		return out, err
	}
	if !driftSupportedType(item.Type) {
		return out, ErrSyncNotSupported
	}

	bindings, err := service.registeredBindings(ctx, dataSourceID)
	if err != nil {
		return out, err
	}
	if len(bindings) == 0 {
		return out, ErrNoDriftBinding
	}

	ordered := bindings
	if service.balancer != nil {
		bb := make([]balancer.Binding, len(bindings))
		for i, b := range bindings {
			bb[i] = balancer.Binding{InstanceID: b.InstanceID, ConnName: b.ConnName}
		}
		if ob, perr := service.balancer.Pick(ctx, dataSourceID, bb); perr == nil {
			byID := make(map[string]bindingRow, len(bindings))
			for _, b := range bindings {
				byID[b.InstanceID] = b
			}
			mapped := make([]bindingRow, 0, len(ob))
			for _, o := range ob {
				if r, ok := byID[o.InstanceID]; ok {
					mapped = append(mapped, r)
				}
			}
			if len(mapped) == len(bindings) {
				ordered = mapped
			} else {
				service.logger.Warn("lb pick returned mismatched length, fallback",
					"dsID", dataSourceID, "mapped", len(mapped), "expected", len(bindings))
			}
		} else {
			service.logger.Warn("lb pick failed, fallback to registered order",
				"dsID", dataSourceID, "policy", service.balancer.Name(), "error", perr)
		}
	}

	connName := "datagov_" + dataSourceID
	var lastErr error
	for _, binding := range ordered {
		inst, err := service.instanceByID(ctx, binding.InstanceID)
		if err != nil {
			lastErr = err
			continue
		}
		conn, err := service.driftClient.FindConnectionByName(ctx, inst, connName)
		if err != nil {
			lastErr = err
			continue
		}
		return DriftConnection{
			Instance:     inst,
			ConnectionID: conn.ID,
			ConnName:     connName,
			DBType:       driftDialect(item.Type),
		}, nil
	}
	if lastErr != nil {
		return out, fmt.Errorf("%w: %v", ErrNoDriftBinding, lastErr)
	}
	return out, ErrNoDriftBinding
}

// parseTableRef 将 Drift 返回的表名拆成 schema + table。
func parseTableRef(raw string, defaultSchema string) (schemaName, tableName string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultSchema, raw
	}
	if strings.Contains(raw, ".") {
		parts := strings.SplitN(raw, ".", 2)
		return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	}
	return defaultSchema, raw
}
