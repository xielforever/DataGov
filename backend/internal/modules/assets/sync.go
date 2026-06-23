package assets

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"datagov/backend/internal/platform/idutil"

	"github.com/jackc/pgx/v5/pgxpool"
)

var nonAssetIDChar = regexp.MustCompile(`[^a-zA-Z0-9_]+`)

// CatalogColumn 是同步入库的字段快照。
type CatalogColumn struct {
	Name        string
	DataType    string
	Comment     string
	Ordinal     int
	IsPrimary   bool
	IsSensitive bool
}

// CatalogTable 是单表同步输入。
type CatalogTable struct {
	SchemaName string
	Name       string
	Columns    []CatalogColumn
}

// SyncFromCatalogInput 描述一次 Drift 目录同步写入资产库所需的上下文。
type SyncFromCatalogInput struct {
	DataSourceID string
	SourceName   string
	SourceType   string
	DatabaseName string
	Owner        string
	Tables       []CatalogTable
}

// SyncSummary 是同步结果摘要。
type SyncSummary struct {
	TablesDiscovered int `json:"tablesDiscovered"`
	TablesUpserted   int `json:"tablesUpserted"`
	ColumnsUpserted  int `json:"columnsUpserted"`
	TablesStale      int `json:"tablesStale"`
}

// SyncFromCatalog 将 Drift 发现的表/列 upsert 到 asset_tables/asset_columns，并标记缺失表为 stale。
func (service *Service) SyncFromCatalog(ctx context.Context, input SyncFromCatalogInput) (SyncSummary, error) {
	summary := SyncSummary{TablesDiscovered: len(input.Tables)}
	if len(input.Tables) == 0 {
		return summary, nil
	}

	tx, err := service.db.Begin(ctx)
	if err != nil {
		return summary, err
	}
	defer tx.Rollback(ctx)

	activeIDs := make([]string, 0, len(input.Tables))
	for _, table := range input.Tables {
		assetID := buildAssetID(input.DataSourceID, table.SchemaName, table.Name)
		activeIDs = append(activeIDs, assetID)

		schemaName := strings.TrimSpace(table.SchemaName)
		if schemaName == "" {
			if strings.EqualFold(input.SourceType, "PostgreSQL") {
				schemaName = "public"
			}
		}

		_, err := tx.Exec(ctx, `
			INSERT INTO asset_tables (
				id, name, database_name, schema_name, source_name, source_type,
				layer, owner, field_count, status, data_source_id, updated_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, 'ODS', $7, $8, 'active', $9, now())
			ON CONFLICT (source_name, database_name, name) DO UPDATE SET
				schema_name = EXCLUDED.schema_name,
				source_type = EXCLUDED.source_type,
				owner = EXCLUDED.owner,
				field_count = EXCLUDED.field_count,
				status = 'active',
				data_source_id = EXCLUDED.data_source_id,
				updated_at = now()
		`, assetID, table.Name, input.DatabaseName, schemaName, input.SourceName, input.SourceType,
			input.Owner, len(table.Columns), input.DataSourceID)
		if err != nil {
			return summary, err
		}
		summary.TablesUpserted++

		if _, err := tx.Exec(ctx, `DELETE FROM asset_columns WHERE asset_id = $1`, assetID); err != nil {
			return summary, err
		}
		for _, col := range table.Columns {
			colID := fmt.Sprintf("col_%s_%s", sanitizeAssetToken(assetID), sanitizeAssetToken(col.Name))
			_, err := tx.Exec(ctx, `
				INSERT INTO asset_columns (
					id, asset_id, name, data_type, comment, ordinal_position, is_primary, is_sensitive, updated_at
				)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
			`, colID, assetID, col.Name, col.DataType, col.Comment, col.Ordinal, col.IsPrimary, col.IsSensitive)
			if err != nil {
				return summary, err
			}
			summary.ColumnsUpserted++
		}
	}

	if input.DataSourceID != "" {
		tag, err := tx.Exec(ctx, `
			UPDATE asset_tables
			SET status = 'stale', updated_at = now()
			WHERE data_source_id = $1
			  AND status = 'active'
			  AND NOT (id = ANY($2))
		`, input.DataSourceID, activeIDs)
		if err != nil {
			return summary, err
		}
		summary.TablesStale = int(tag.RowsAffected())
	}

	if err := tx.Commit(ctx); err != nil {
		return summary, err
	}
	return summary, nil
}

func buildAssetID(dataSourceID, schemaName, tableName string) string {
	base := fmt.Sprintf("asset_%s_%s_%s",
		sanitizeAssetToken(dataSourceID),
		sanitizeAssetToken(schemaName),
		sanitizeAssetToken(tableName),
	)
	if len(base) <= 120 {
		return base
	}
	return idutil.New("asset")
}

func sanitizeAssetToken(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "default"
	}
	return nonAssetIDChar.ReplaceAllString(value, "_")
}

// NewSyncService 便于 metadata 包在不持有 Service 时快速构造（同 db pool）。
func NewSyncService(db *pgxpool.Pool) *Service {
	return &Service{db: db}
}
