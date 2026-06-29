package metadata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"datagov/backend/internal/modules/assets"
	"datagov/backend/internal/platform/drift"
	"datagov/backend/internal/platform/idutil"

	"github.com/jackc/pgx/v5/pgxpool"
)

const defaultSyncMaxTables = 500

func (service *Service) SyncDataSource(ctx context.Context, id string) (SyncRun, error) {
	item, err := service.GetDataSource(ctx, id)
	if err != nil {
		return SyncRun{}, err
	}

	runID := idutil.New("sync")
	startedAt := time.Now().UTC()

	if service.driftProxyMode && strings.EqualFold(item.Type, "postgresql") {
		return service.syncViaPostgreSQLProxy(ctx, item, runID, startedAt)
	}

	if service.driftClient == nil || !driftSupportedType(item.Type) {
		return service.finishSkippedSync(ctx, id, runID, startedAt,
			"该类型暂未接入 Drift 数据面，仅登记元数据")
	}

	connCtx, err := service.ResolveDriftConnection(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNoDriftBinding) || errors.Is(err, ErrDriftNotConfigured) {
			return service.finishSkippedSync(ctx, id, runID, startedAt,
				"数据源未绑定 Drift 或 Drift 未配置，无法同步元数据")
		}
		return SyncRun{}, err
	}

	if _, err := service.db.Exec(ctx, `
		INSERT INTO metadata_sync_runs (id, data_source_id, status, message, started_at)
		VALUES ($1, $2, 'running', $3, $4)
	`, runID, id, "正在通过 Drift 同步元数据", startedAt); err != nil {
		return SyncRun{}, err
	}
	if _, err := service.db.Exec(ctx, `
		UPDATE data_sources SET status = 'syncing', updated_at = now() WHERE id = $1
	`, id); err != nil {
		return SyncRun{}, err
	}

	tables, err := service.driftClient.ListTables(ctx, connCtx.Instance, connCtx.ConnectionID)
	if err != nil {
		return service.finishFailedSync(ctx, id, runID, startedAt, "拉取表列表失败："+err.Error())
	}
	if len(tables) > defaultSyncMaxTables {
		tables = tables[:defaultSyncMaxTables]
	}

	defaultSchema := "public"
	if connCtx.DBType == "mysql" {
		defaultSchema = item.Database
	}

	catalogTables := make([]assets.CatalogTable, 0, len(tables))
	for _, rawTable := range tables {
		schemaName, tableName := parseTableRef(rawTable, defaultSchema)
		if tableName == "" {
			continue
		}
		driftCols, err := service.driftClient.GetTableColumns(ctx, connCtx.Instance, connCtx.ConnectionID, rawTable)
		if err != nil {
			service.logger.Warn("sync: skip table columns",
				"dataSourceId", id, "table", rawTable, "error", err)
			driftCols = nil
		}
		cols := make([]assets.CatalogColumn, 0, len(driftCols))
		for _, col := range driftCols {
			cols = append(cols, assets.CatalogColumn{
				Name:      col.Name,
				DataType:  col.DataType,
				Comment:   col.Comment,
				Ordinal:   col.Ordinal,
				IsPrimary: col.IsPK,
			})
		}
		catalogTables = append(catalogTables, assets.CatalogTable{
			SchemaName: schemaName,
			Name:       tableName,
			Columns:    cols,
		})
	}

	assetSvc := assets.NewSyncService(service.db)
	summary, err := assetSvc.SyncFromCatalog(ctx, assets.SyncFromCatalogInput{
		DataSourceID: id,
		SourceName:   item.Name,
		SourceType:   item.Type,
		DatabaseName: item.Database,
		Owner:        item.Owner,
		Tables:       catalogTables,
	})
	if err != nil {
		return service.finishFailedSync(ctx, id, runID, startedAt, "写入资产目录失败："+err.Error())
	}

	finishedAt := time.Now().UTC()
	runSummary := SyncRunSummary{
		TablesDiscovered:  summary.TablesDiscovered,
		TablesUpserted:    summary.TablesUpserted,
		ColumnsUpserted:   summary.ColumnsUpserted,
		TablesStale:       summary.TablesStale,
		DriftInstanceID:   connCtx.Instance.ID,
		DriftConnectionID: connCtx.ConnectionID,
	}
	summaryJSON, _ := json.Marshal(runSummary)
	message := fmt.Sprintf("同步完成：%d 张表，%d 个字段，%d 张标记为 stale",
		summary.TablesUpserted, summary.ColumnsUpserted, summary.TablesStale)

	_, err = service.db.Exec(ctx, `
		UPDATE metadata_sync_runs
		SET status = 'succeeded', message = $2, summary = $3, finished_at = $4
		WHERE id = $1
	`, runID, message, summaryJSON, finishedAt)
	if err != nil {
		return SyncRun{}, err
	}
	_, _ = service.db.Exec(ctx, `
		UPDATE data_sources
		SET status = 'online', table_count = $2, last_sync_time = $3, updated_at = now()
		WHERE id = $1
	`, id, summary.TablesUpserted, finishedAt)

	return SyncRun{
		ID:           runID,
		DataSourceID: id,
		Status:       "succeeded",
		StartedAt:    startedAt.Format(time.RFC3339),
		FinishedAt:   finishedAt.Format(time.RFC3339),
		Message:      message,
		Summary:      runSummary,
	}, nil
}

func (service *Service) ListSyncRuns(ctx context.Context, dataSourceID string, limit int) ([]SyncRun, error) {
	if _, err := service.GetDataSource(ctx, dataSourceID); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := service.db.Query(ctx, `
		SELECT id, data_source_id, status, message, summary, started_at, finished_at
		FROM metadata_sync_runs
		WHERE data_source_id = $1
		ORDER BY started_at DESC
		LIMIT $2
	`, dataSourceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]SyncRun, 0)
	for rows.Next() {
		var item SyncRun
		var summaryBytes []byte
		var startedAt time.Time
		var finishedAt *time.Time
		if err := rows.Scan(&item.ID, &item.DataSourceID, &item.Status, &item.Message, &summaryBytes, &startedAt, &finishedAt); err != nil {
			return nil, err
		}
		item.StartedAt = startedAt.UTC().Format(time.RFC3339)
		if finishedAt != nil {
			item.FinishedAt = finishedAt.UTC().Format(time.RFC3339)
		}
		if len(summaryBytes) > 0 {
			_ = json.Unmarshal(summaryBytes, &item.Summary)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) PreviewDataSource(ctx context.Context, id string, request PreviewRequest) (PreviewResult, error) {
	table := strings.TrimSpace(request.Table)
	if table == "" {
		return PreviewResult{}, errors.New("table is required")
	}
	limit := request.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}

	connCtx, err := service.ResolveDriftConnection(ctx, id)
	if err != nil {
		return PreviewResult{}, err
	}
	sample, err := service.driftClient.SampleTable(ctx, connCtx.Instance, connCtx.ConnectionID, table, drift.SampleRequest{
		Limit: limit,
		Mode:  "first_rows",
	})
	if err != nil {
		return PreviewResult{}, err
	}
	return PreviewResult{
		DataSourceID:    id,
		Table:           table,
		Items:           sample.Items,
		Columns:         sample.Columns,
		RowCount:        sample.RowCount,
		Truncated:       sample.Truncated,
		DriftInstanceID: connCtx.Instance.ID,
	}, nil
}

func (service *Service) syncViaPostgreSQLProxy(ctx context.Context, item DataSource, runID string, startedAt time.Time) (SyncRun, error) {
	service.logger.Info("sync: using proxy mode (direct PostgreSQL)", "dataSourceId", item.ID)

	credential, err := service.getCredential(ctx, item.ID)
	if err != nil {
		return service.finishFailedSync(ctx, item.ID, runID, startedAt, "获取凭证失败："+err.Error())
	}

	dsn := fmt.Sprintf(
		"postgres://%s:%s@%s:%d/%s?sslmode=disable",
		url.QueryEscape(credential.Username),
		url.QueryEscape(credential.Password),
		item.Host,
		item.Port,
		item.Database,
	)
	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return service.finishFailedSync(ctx, item.ID, runID, startedAt, "解析连接串失败："+err.Error())
	}
	poolConfig.ConnConfig.ConnectTimeout = 10 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return service.finishFailedSync(ctx, item.ID, runID, startedAt, "连接目标库失败："+err.Error())
	}
	defer pool.Close()

	if _, err := service.db.Exec(ctx, `
		INSERT INTO metadata_sync_runs (id, data_source_id, status, message, started_at)
		VALUES ($1, $2, 'running', $3, $4)
	`, runID, item.ID, "正在通过代理模式同步元数据（直连 information_schema）", startedAt); err != nil {
		return SyncRun{}, err
	}
	if _, err := service.db.Exec(ctx, `
		UPDATE data_sources SET status = 'syncing', updated_at = now() WHERE id = $1
	`, item.ID); err != nil {
		return SyncRun{}, err
	}

	// Query tables from information_schema
	tableRows, err := pool.Query(ctx, `
		SELECT table_schema, table_name
		FROM information_schema.tables
		WHERE table_schema NOT IN ('pg_catalog', 'information_schema')
		  AND table_type = 'BASE TABLE'
		ORDER BY table_schema, table_name
		LIMIT $1
	`, defaultSyncMaxTables)
	if err != nil {
		return service.finishFailedSync(ctx, item.ID, runID, startedAt, "查询表列表失败："+err.Error())
	}
	defer tableRows.Close()

	type pgTable struct {
		Schema string
		Name   string
	}
	pgTables := make([]pgTable, 0)
	for tableRows.Next() {
		var t pgTable
		if err := tableRows.Scan(&t.Schema, &t.Name); err != nil {
			tableRows.Close()
			return service.finishFailedSync(ctx, item.ID, runID, startedAt, "读取表列表失败："+err.Error())
		}
		pgTables = append(pgTables, t)
	}
	if err := tableRows.Err(); err != nil {
		return service.finishFailedSync(ctx, item.ID, runID, startedAt, "遍历表列表失败："+err.Error())
	}

	// Query columns for each table
	catalogTables := make([]assets.CatalogTable, 0, len(pgTables))
	for _, t := range pgTables {
		colRows, err := pool.Query(ctx, `
			SELECT column_name, data_type, ordinal_position
			FROM information_schema.columns
			WHERE table_schema = $1 AND table_name = $2
			ORDER BY ordinal_position
		`, t.Schema, t.Name)
		if err != nil {
			service.logger.Warn("sync proxy: skip table columns",
				"dataSourceId", item.ID, "schema", t.Schema, "table", t.Name, "error", err)
			continue
		}
		cols := make([]assets.CatalogColumn, 0)
		for colRows.Next() {
			var colName, dataType string
			var ordinal int
			if err := colRows.Scan(&colName, &dataType, &ordinal); err != nil {
				colRows.Close()
				return service.finishFailedSync(ctx, item.ID, runID, startedAt, "读取字段列表失败："+err.Error())
			}
			cols = append(cols, assets.CatalogColumn{
				Name:     colName,
				DataType: dataType,
				Ordinal:  ordinal,
			})
		}
		colRows.Close()
		if err := colRows.Err(); err != nil {
			return service.finishFailedSync(ctx, item.ID, runID, startedAt, "遍历字段列表失败："+err.Error())
		}
		catalogTables = append(catalogTables, assets.CatalogTable{
			SchemaName: t.Schema,
			Name:       t.Name,
			Columns:    cols,
		})
	}

	assetSvc := assets.NewSyncService(service.db)
	summary, err := assetSvc.SyncFromCatalog(ctx, assets.SyncFromCatalogInput{
		DataSourceID: item.ID,
		SourceName:   item.Name,
		SourceType:   item.Type,
		DatabaseName: item.Database,
		Owner:        item.Owner,
		Tables:       catalogTables,
	})
	if err != nil {
		return service.finishFailedSync(ctx, item.ID, runID, startedAt, "写入资产目录失败："+err.Error())
	}

	finishedAt := time.Now().UTC()
	runSummary := SyncRunSummary{
		TablesDiscovered: summary.TablesDiscovered,
		TablesUpserted:   summary.TablesUpserted,
		ColumnsUpserted:  summary.ColumnsUpserted,
		TablesStale:      summary.TablesStale,
	}
	summaryJSON, _ := json.Marshal(runSummary)
	message := fmt.Sprintf("代理模式同步完成：%d 张表，%d 个字段，%d 张标记为 stale",
		summary.TablesUpserted, summary.ColumnsUpserted, summary.TablesStale)

	_, err = service.db.Exec(ctx, `
		UPDATE metadata_sync_runs
		SET status = 'succeeded', message = $2, summary = $3, finished_at = $4
		WHERE id = $1
	`, runID, message, summaryJSON, finishedAt)
	if err != nil {
		return SyncRun{}, err
	}
	_, _ = service.db.Exec(ctx, `
		UPDATE data_sources
		SET status = 'online', table_count = $2, last_sync_time = $3, updated_at = now()
		WHERE id = $1
	`, item.ID, summary.TablesUpserted, finishedAt)

	return SyncRun{
		ID:           runID,
		DataSourceID: item.ID,
		Status:       "succeeded",
		StartedAt:    startedAt.Format(time.RFC3339),
		FinishedAt:   finishedAt.Format(time.RFC3339),
		Message:      message,
		Summary:      runSummary,
	}, nil
}

func (service *Service) finishSkippedSync(ctx context.Context, dataSourceID, runID string, startedAt time.Time, message string) (SyncRun, error) {
	finishedAt := time.Now().UTC()
	if _, err := service.db.Exec(ctx, `
		INSERT INTO metadata_sync_runs (id, data_source_id, status, message, started_at, finished_at)
		VALUES ($1, $2, 'skipped', $3, $4, $5)
	`, runID, dataSourceID, message, startedAt, finishedAt); err != nil {
		return SyncRun{}, err
	}
	return SyncRun{
		ID:           runID,
		DataSourceID: dataSourceID,
		Status:       "skipped",
		StartedAt:    startedAt.Format(time.RFC3339),
		FinishedAt:   finishedAt.Format(time.RFC3339),
		Message:      message,
	}, nil
}

func (service *Service) finishFailedSync(ctx context.Context, dataSourceID, runID string, startedAt time.Time, message string) (SyncRun, error) {
	finishedAt := time.Now().UTC()
	_, _ = service.db.Exec(ctx, `
		UPDATE metadata_sync_runs
		SET status = 'failed', message = $2, finished_at = $3
		WHERE id = $1
	`, runID, message, finishedAt)
	_, _ = service.db.Exec(ctx, `
		UPDATE data_sources SET status = 'warning', updated_at = now() WHERE id = $1
	`, dataSourceID)
	return SyncRun{
		ID:           runID,
		DataSourceID: dataSourceID,
		Status:       "failed",
		StartedAt:    startedAt.Format(time.RFC3339),
		FinishedAt:   finishedAt.Format(time.RFC3339),
		Message:      message,
	}, nil
}
