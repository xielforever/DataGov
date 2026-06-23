-- Drift 执行与元数据同步闭环：sync 摘要、script_runs 关联、资产数据源关联

ALTER TABLE metadata_sync_runs
  ADD COLUMN IF NOT EXISTS summary jsonb NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE script_runs
  ADD COLUMN IF NOT EXISTS drift_query_job_id text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS drift_instance_id text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS error_message text NOT NULL DEFAULT '';

ALTER TABLE asset_tables
  ADD COLUMN IF NOT EXISTS data_source_id text REFERENCES data_sources(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_asset_tables_data_source_id ON asset_tables(data_source_id);
CREATE INDEX IF NOT EXISTS idx_metadata_sync_runs_data_source_id ON metadata_sync_runs(data_source_id);
