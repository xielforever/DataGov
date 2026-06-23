package metadata

import (
	"context"

	"datagov/backend/internal/platform/drift"
)

// DriftExecutionAdapter 供 development 包解析 Drift 连接，避免 development 直接依赖 metadata 类型。
type DriftExecutionAdapter struct {
	Service *Service
}

func (adapter DriftExecutionAdapter) ResolveForExecution(ctx context.Context, dataSourceID string) (drift.Instance, int64, string, error) {
	conn, err := adapter.Service.ResolveDriftConnection(ctx, dataSourceID)
	if err != nil {
		return drift.Instance{}, 0, "", err
	}
	return conn.Instance, conn.ConnectionID, conn.DBType, nil
}
