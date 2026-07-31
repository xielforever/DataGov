-- 元数据采集真实化：任务关联真实数据源、结构化调度、运行记录扩展、规则约束。
-- 采集执行下沉 Drift（契约见 drift 仓库 docs/drift-metadata-collect-contract.md），本迁移只扩控制面表结构。

-- ── 采集任务：数据源外键 + 结构化调度 ──────────────────────────────

ALTER TABLE metadata_collect_tasks
  ADD COLUMN IF NOT EXISTS data_source_id text REFERENCES data_sources(id),
  ADD COLUMN IF NOT EXISTS schedule_type text NOT NULL DEFAULT 'manual',
  ADD COLUMN IF NOT EXISTS schedule_value text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS next_run_at timestamptz,
  ADD COLUMN IF NOT EXISTS last_run_at timestamptz;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'metadata_collect_tasks_schedule_type_check'
  ) THEN
    ALTER TABLE metadata_collect_tasks
      ADD CONSTRAINT metadata_collect_tasks_schedule_type_check
      CHECK (schedule_type IN ('manual', 'interval', 'daily'));
  END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_metadata_collect_tasks_next_run
  ON metadata_collect_tasks(next_run_at)
  WHERE schedule_type <> 'manual';

-- ── 采集记录：Drift 作业对账 + 时间戳 ──────────────────────────────

ALTER TABLE metadata_collect_records
  ADD COLUMN IF NOT EXISTS drift_job_id text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS started_at timestamptz,
  ADD COLUMN IF NOT EXISTS finished_at timestamptz;

-- ── 采集规则：任务级归属 + 枚举约束 ────────────────────────────────

ALTER TABLE metadata_collect_rules
  ADD COLUMN IF NOT EXISTS task_id text NOT NULL DEFAULT '';

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'metadata_collect_rules_rule_type_check'
  ) THEN
    ALTER TABLE metadata_collect_rules
      ADD CONSTRAINT metadata_collect_rules_rule_type_check
      CHECK (rule_type IN ('include', 'exclude'));
  END IF;
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'metadata_collect_rules_scope_check'
  ) THEN
    ALTER TABLE metadata_collect_rules
      ADD CONSTRAINT metadata_collect_rules_scope_check
      CHECK (scope IN ('table', 'field', 'database'));
  END IF;
END $$;

-- ── Seed 回填：样例 PostgreSQL 数据源关联到既有采集任务 ─────────────

UPDATE metadata_collect_tasks
SET data_source_id = ds.id
FROM data_sources ds
WHERE metadata_collect_tasks.id = 'mct-005'
  AND metadata_collect_tasks.data_source_id IS NULL
  AND ds.id = 'ds-sample-postgresql';
