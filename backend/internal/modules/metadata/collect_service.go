package metadata

// 元数据采集编排：执行全过程下沉 Drift（契约见 drift 仓库 docs/drift-metadata-collect-contract.md），
// 本文件只做薄编排——认领任务 → 提交 collect-job → 轮询同步进度 → 拉结果 →
// SyncFromCatalog 落库 asset_tables/asset_columns → 回填 collect_records 与任务统计。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"datagov/backend/internal/modules/assets"
	"datagov/backend/internal/platform/drift"
	"datagov/backend/internal/platform/idutil"
)

const (
	collectJobTimeout = 10 * time.Minute
	collectMaxTables  = 500
	collectTimeLayout = "2006-01-02 15:04:05"
	collectRunLayout  = "2006-01-02 15:04"
)

var (
	ErrCollectTaskNotFound = errors.New("collect task not found")
	ErrCollectTaskRunning  = errors.New("collect task already running")
)

// CollectRunStart 是采集触发的即时响应；实际执行在后台 goroutine 完成。
type CollectRunStart struct {
	RecordID string `json:"recordId"`
	TaskID   string `json:"taskId"`
	Status   string `json:"status"`
}

type collectTaskInfo struct {
	ID           string
	Name         string
	DataSource   string
	DsType       string
	DataSourceID string
}

// StartCollectTask 认领任务（并发保护）、创建运行记录并异步执行采集。
func (service *Service) StartCollectTask(ctx context.Context, taskID, triggerType string) (CollectRunStart, error) {
	task, err := service.getCollectTaskInfo(ctx, taskID)
	if err != nil {
		return CollectRunStart{}, err
	}
	// 原子认领：仅非 running 状态可触发，同任务重复触发直接拒绝。
	tag, err := service.db.Exec(ctx, `
		UPDATE metadata_collect_tasks SET status = 'running', progress = 0
		WHERE id = $1 AND status <> 'running'
	`, taskID)
	if err != nil {
		return CollectRunStart{}, err
	}
	if tag.RowsAffected() == 0 {
		return CollectRunStart{}, ErrCollectTaskRunning
	}

	recordID := idutil.New("mcr_")
	startedAt := time.Now()
	if _, err := service.db.Exec(ctx, `
		INSERT INTO metadata_collect_records
			(id, task_id, task_name, data_source, ds_type, start_time, end_time, duration, status, trigger_type, started_at)
		VALUES ($1, $2, $3, $4, $5, $6, '', '进行中', 'running', $7, $8)
	`, recordID, task.ID, task.Name, task.DataSource, task.DsType,
		startedAt.Format(collectTimeLayout), triggerType, startedAt.UTC()); err != nil {
		// 记录创建失败：释放认领，避免任务卡死在 running。
		_, _ = service.db.Exec(ctx, `UPDATE metadata_collect_tasks SET status = 'waiting', progress = NULL WHERE id = $1`, taskID)
		return CollectRunStart{}, err
	}

	go service.executeCollectTask(task, recordID, startedAt)
	return CollectRunStart{RecordID: recordID, TaskID: taskID, Status: "running"}, nil
}

func (service *Service) getCollectTaskInfo(ctx context.Context, taskID string) (collectTaskInfo, error) {
	var task collectTaskInfo
	var dataSourceID *string
	err := service.db.QueryRow(ctx, `
		SELECT id, name, data_source, ds_type, data_source_id
		FROM metadata_collect_tasks WHERE id = $1
	`, taskID).Scan(&task.ID, &task.Name, &task.DataSource, &task.DsType, &dataSourceID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return task, ErrCollectTaskNotFound
		}
		return task, err
	}
	if dataSourceID != nil {
		task.DataSourceID = *dataSourceID
	}
	return task, nil
}

// executeCollectTask 在后台 goroutine 中完成一次采集（生命周期独立于 HTTP 请求）。
func (service *Service) executeCollectTask(task collectTaskInfo, recordID string, startedAt time.Time) {
	ctx, cancel := context.WithTimeout(context.Background(), collectJobTimeout+2*time.Minute)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			service.logger.Error("collect task panicked", "taskId", task.ID, "panic", r)
			service.finishFailedCollect(ctx, task.ID, recordID, startedAt, "", fmt.Sprintf("采集执行异常：%v", r))
		}
	}()

	if strings.TrimSpace(task.DataSourceID) == "" {
		service.finishFailedCollect(ctx, task.ID, recordID, startedAt, "",
			"任务未关联数据源，请先编辑任务绑定真实数据源")
		return
	}
	item, err := service.GetDataSource(ctx, task.DataSourceID)
	if err != nil {
		service.finishFailedCollect(ctx, task.ID, recordID, startedAt, "", "数据源不存在或已删除")
		return
	}
	connCtx, err := service.ResolveDriftConnection(ctx, task.DataSourceID)
	if err != nil {
		service.finishFailedCollect(ctx, task.ID, recordID, startedAt, "", collectErrorMessage(err))
		return
	}
	includes, excludes, err := service.collectPatterns(ctx, task.ID)
	if err != nil {
		service.finishFailedCollect(ctx, task.ID, recordID, startedAt, "", "读取采集规则失败："+err.Error())
		return
	}

	req := drift.CreateCollectJobRequest{
		ConnectionID:    connCtx.ConnectionID,
		Scope:           "tables_and_columns",
		IncludePatterns: includes,
		ExcludePatterns: excludes,
		MaxTables:       collectMaxTables,
		WithRowEstimate: true,
		ExternalRef:     "datagov:collect:" + recordID,
	}
	job, collected, err := service.driftClient.RunCollectJob(ctx, connCtx.Instance, req, collectJobTimeout,
		func(polled drift.CollectJob) {
			// Drift 侧进度实时回写任务表，前端轮询即可看到真实进度。
			_, _ = service.db.Exec(ctx, `UPDATE metadata_collect_tasks SET progress = $2 WHERE id = $1`, task.ID, polled.Progress)
		})
	if err != nil {
		service.finishFailedCollect(ctx, task.ID, recordID, startedAt, job.ID, collectErrorMessage(err))
		return
	}

	defaultSchema := "public"
	if connCtx.DBType == "mysql" {
		defaultSchema = item.Database
	}
	catalogTables := make([]assets.CatalogTable, 0, len(collected))
	for _, tbl := range collected {
		schemaName, tableName := parseTableRef(tbl.TableName, defaultSchema)
		if tableName == "" {
			continue
		}
		cols := make([]assets.CatalogColumn, 0, len(tbl.Columns))
		for _, col := range tbl.Columns {
			cols = append(cols, assets.CatalogColumn{
				Name:      col.Name,
				DataType:  col.DataType,
				Comment:   col.Comment,
				Ordinal:   col.Ordinal,
				IsPrimary: col.IsPrimary,
			})
		}
		catalogTables = append(catalogTables, assets.CatalogTable{
			SchemaName: schemaName,
			Name:       tableName,
			Columns:    cols,
		})
	}

	// 新增/更新表数：以该数据源的 asset_tables 行数差近似（upsert 无法直接区分）。
	var beforeCount int
	_ = service.db.QueryRow(ctx, `SELECT count(*) FROM asset_tables WHERE data_source_id = $1`, task.DataSourceID).Scan(&beforeCount)

	assetSvc := assets.NewSyncService(service.db)
	summary, err := assetSvc.SyncFromCatalog(ctx, assets.SyncFromCatalogInput{
		DataSourceID: task.DataSourceID,
		SourceName:   item.Name,
		SourceType:   item.Type,
		DatabaseName: item.Database,
		Owner:        item.Owner,
		Tables:       catalogTables,
	})
	if err != nil {
		service.finishFailedCollect(ctx, task.ID, recordID, startedAt, job.ID, "写入资产目录失败："+err.Error())
		return
	}
	var afterCount int
	_ = service.db.QueryRow(ctx, `SELECT count(*) FROM asset_tables WHERE data_source_id = $1`, task.DataSourceID).Scan(&afterCount)
	newTables := afterCount - beforeCount
	if newTables < 0 {
		newTables = 0
	}
	updatedTables := summary.TablesUpserted - newTables
	if updatedTables < 0 {
		updatedTables = 0
	}

	finishedAt := time.Now()
	duration := formatCollectDuration(finishedAt.Sub(startedAt))

	// metadata_sync_runs 留痕：与手动数据源同步同源可追溯。
	runSummary := SyncRunSummary{
		TablesDiscovered:  summary.TablesDiscovered,
		TablesUpserted:    summary.TablesUpserted,
		ColumnsUpserted:   summary.ColumnsUpserted,
		TablesStale:       summary.TablesStale,
		DriftInstanceID:   connCtx.Instance.ID,
		DriftConnectionID: connCtx.ConnectionID,
	}
	summaryJSON, _ := json.Marshal(runSummary)
	_, _ = service.db.Exec(ctx, `
		INSERT INTO metadata_sync_runs (id, data_source_id, status, message, summary, started_at, finished_at)
		VALUES ($1, $2, 'succeeded', $3, $4, $5, $6)
	`, idutil.New("sync"), task.DataSourceID,
		fmt.Sprintf("采集任务「%s」通过 Drift 完成：%d 张表，%d 个字段", task.Name, summary.TablesUpserted, summary.ColumnsUpserted),
		summaryJSON, startedAt.UTC(), finishedAt.UTC())
	_, _ = service.db.Exec(ctx, `
		UPDATE data_sources SET status = 'online', table_count = $2, last_sync_time = $3, updated_at = now()
		WHERE id = $1
	`, task.DataSourceID, summary.TablesUpserted, finishedAt.UTC())

	_, _ = service.db.Exec(ctx, `
		UPDATE metadata_collect_records
		SET status = 'success', end_time = $2, duration = $3, table_count = $4, field_count = $5,
		    new_tables = $6, updated_tables = $7, drift_job_id = $8, finished_at = $9
		WHERE id = $1
	`, recordID, finishedAt.Format(collectTimeLayout), duration, summary.TablesUpserted, summary.ColumnsUpserted,
		newTables, updatedTables, job.ID, finishedAt.UTC())
	_, _ = service.db.Exec(ctx, `
		UPDATE metadata_collect_tasks
		SET status = 'success', progress = 100, table_count = $2, field_count = $3,
		    last_run = $4, last_run_at = $5, duration = $6
		WHERE id = $1
	`, task.ID, summary.TablesUpserted, summary.ColumnsUpserted,
		startedAt.Format(collectRunLayout), startedAt.UTC(), duration)

	service.logger.Info("collect task finished",
		"taskId", task.ID, "recordId", recordID, "driftJobId", job.ID,
		"tables", summary.TablesUpserted, "columns", summary.ColumnsUpserted)
}

// collectPatterns 汇总启用的表级采集规则（任务级 + 全局），转为 Drift 下推的通配数组。
// 单条规则 pattern 允许逗号分隔多个通配（沿用既有 seed 形态："tmp_*, temp_*"）。
// field/database 级规则本期仅存储，不参与下推。
func (service *Service) collectPatterns(ctx context.Context, taskID string) (includes, excludes []string, err error) {
	rows, err := service.db.Query(ctx, `
		SELECT rule_type, pattern FROM metadata_collect_rules
		WHERE enabled = true AND scope = 'table' AND (task_id = '' OR task_id = $1)
	`, taskID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ruleType, pattern string
		if err := rows.Scan(&ruleType, &pattern); err != nil {
			return nil, nil, err
		}
		for _, piece := range strings.Split(pattern, ",") {
			piece = strings.TrimSpace(piece)
			if piece == "" {
				continue
			}
			if ruleType == "include" {
				includes = append(includes, piece)
			} else {
				excludes = append(excludes, piece)
			}
		}
	}
	return includes, excludes, rows.Err()
}

func (service *Service) finishFailedCollect(ctx context.Context, taskID, recordID string, startedAt time.Time, driftJobID, message string) {
	finishedAt := time.Now()
	duration := formatCollectDuration(finishedAt.Sub(startedAt))
	_, _ = service.db.Exec(ctx, `
		UPDATE metadata_collect_records
		SET status = 'failed', end_time = $2, duration = $3, error_msg = $4, drift_job_id = $5, finished_at = $6
		WHERE id = $1
	`, recordID, finishedAt.Format(collectTimeLayout), duration, message, driftJobID, finishedAt.UTC())
	_, _ = service.db.Exec(ctx, `
		UPDATE metadata_collect_tasks
		SET status = 'failed', progress = NULL, last_run = $2, last_run_at = $3, duration = $4
		WHERE id = $1
	`, taskID, startedAt.Format(collectRunLayout), startedAt.UTC(), duration)
	service.logger.Warn("collect task failed", "taskId", taskID, "recordId", recordID, "error", message)
}

// collectErrorMessage 将执行链路错误统一映射为用户可读的中文消息。
func collectErrorMessage(err error) string {
	switch {
	case errors.Is(err, ErrSyncNotSupported):
		return "该数据源类型暂不支持通过 Drift 采集，当前支持 MySQL/PostgreSQL"
	case errors.Is(err, ErrNoDriftBinding):
		return "数据源未绑定 Drift 实例，无法执行采集"
	case errors.Is(err, ErrDriftNotConfigured):
		return "Drift 数据面未配置，无法执行采集"
	case errors.Is(err, drift.ErrCollectConcurrencyFull):
		return "Drift 采集并发已满，请稍后重试"
	case errors.Is(err, drift.ErrCollectJobTimeout):
		return "采集作业执行超时，请检查 Drift 数据面状态"
	case errors.Is(err, drift.ErrCollectJobRejected):
		return "Drift 拒绝了采集作业：" + err.Error()
	case errors.Is(err, drift.ErrCollectJobFailed):
		return "采集作业执行失败：" + err.Error()
	default:
		return "采集执行失败：" + err.Error()
	}
}

func formatCollectDuration(elapsed time.Duration) string {
	totalSeconds := int(elapsed.Seconds())
	if totalSeconds < 1 {
		return "1秒内"
	}
	if totalSeconds < 60 {
		return fmt.Sprintf("%d秒", totalSeconds)
	}
	return fmt.Sprintf("%d分%02d秒", totalSeconds/60, totalSeconds%60)
}
