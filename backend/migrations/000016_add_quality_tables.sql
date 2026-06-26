-- Quality module foundation tables
-- DataGov quality rules, check batches/issues, monitor alerts, reports, and metrics

CREATE TABLE IF NOT EXISTS quality_rules (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  category text NOT NULL DEFAULT '',
  severity text NOT NULL DEFAULT 'medium',
  data_source text NOT NULL DEFAULT '',
  table_name text NOT NULL DEFAULT '',
  field_name text NOT NULL DEFAULT '',
  check_expression text NOT NULL DEFAULT '',
  threshold text NOT NULL DEFAULT '',
  schedule text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'active',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS quality_rule_templates (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  category text NOT NULL DEFAULT '',
  template text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS quality_check_batches (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  rule_ids text[] NOT NULL DEFAULT '{}'::text[],
  schedule text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'waiting',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS quality_check_issues (
  id text PRIMARY KEY,
  batch_id text NOT NULL DEFAULT '',
  rule_id text NOT NULL DEFAULT '',
  table_name text NOT NULL DEFAULT '',
  field_name text NOT NULL DEFAULT '',
  issue_desc text NOT NULL DEFAULT '',
  severity text NOT NULL DEFAULT 'medium',
  status text NOT NULL DEFAULT 'open',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS quality_monitor_alerts (
  id text PRIMARY KEY,
  rule_id text NOT NULL DEFAULT '',
  alert_type text NOT NULL DEFAULT '',
  message text NOT NULL DEFAULT '',
  severity text NOT NULL DEFAULT 'warning',
  status text NOT NULL DEFAULT 'open',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS quality_reports (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  period text NOT NULL DEFAULT '',
  domains text[] NOT NULL DEFAULT '{}'::text[],
  status text NOT NULL DEFAULT 'draft',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS quality_metrics (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  code text NOT NULL DEFAULT '',
  category text NOT NULL DEFAULT '',
  unit text NOT NULL DEFAULT '',
  formula text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  owner text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
