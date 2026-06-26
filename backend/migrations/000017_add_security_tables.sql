-- Security module foundation tables
-- DataGov data security: level classification, sensitive scan, data mask, access control, audit log

-- ── Security Level (安全分级) ──────────────────────────────────────

CREATE TABLE IF NOT EXISTS security_level_rules (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  level text NOT NULL DEFAULT 'internal',
  category text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'active',
  owner text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS security_level_assets (
  id text PRIMARY KEY,
  asset_name text NOT NULL DEFAULT '',
  asset_type text NOT NULL DEFAULT '',
  current_level text NOT NULL DEFAULT 'internal',
  target_level text NOT NULL DEFAULT '',
  domain text NOT NULL DEFAULT '',
  data_source text NOT NULL DEFAULT '',
  owner text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'classified',
  classified_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS security_level_reviews (
  id text PRIMARY KEY,
  asset_id text NOT NULL DEFAULT '',
  from_level text NOT NULL DEFAULT '',
  to_level text NOT NULL DEFAULT '',
  reason text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'pending',
  reviewer text NOT NULL DEFAULT '',
  reviewed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);

-- ── Sensitive Scan (敏感扫描) ──────────────────────────────────────

CREATE TABLE IF NOT EXISTS sensitive_scan_tasks (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  scan_type text NOT NULL DEFAULT '',
  target text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'pending',
  progress int NOT NULL DEFAULT 0,
  found_count int NOT NULL DEFAULT 0,
  started_at timestamptz,
  finished_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS sensitive_scan_rules (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  category text NOT NULL DEFAULT '',
  pattern text NOT NULL DEFAULT '',
  severity text NOT NULL DEFAULT 'high',
  enabled boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS sensitive_scan_findings (
  id text PRIMARY KEY,
  task_id text NOT NULL DEFAULT '',
  rule_id text NOT NULL DEFAULT '',
  table_name text NOT NULL DEFAULT '',
  field_name text NOT NULL DEFAULT '',
  finding text NOT NULL DEFAULT '',
  severity text NOT NULL DEFAULT 'high',
  status text NOT NULL DEFAULT 'open',
  created_at timestamptz NOT NULL DEFAULT now()
);

-- ── Data Mask (数据脱敏) ───────────────────────────────────────────

CREATE TABLE IF NOT EXISTS data_mask_policies (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  mask_type text NOT NULL DEFAULT '',
  data_source text NOT NULL DEFAULT '',
  table_name text NOT NULL DEFAULT '',
  field_name text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'active',
  owner text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS data_mask_rules (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  algorithm text NOT NULL DEFAULT '',
  pattern text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  enabled boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS data_mask_validations (
  id text PRIMARY KEY,
  policy_id text NOT NULL DEFAULT '',
  validated_by text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'pending',
  result text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);

-- ── Access Control (访问控制) ──────────────────────────────────────

CREATE TABLE IF NOT EXISTS access_policies (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  policy_type text NOT NULL DEFAULT '',
  resource text NOT NULL DEFAULT '',
  action text NOT NULL DEFAULT '',
  effect text NOT NULL DEFAULT 'allow',
  priority int NOT NULL DEFAULT 0,
  status text NOT NULL DEFAULT 'active',
  owner text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS access_applications (
  id text PRIMARY KEY,
  applicant text NOT NULL DEFAULT '',
  resource text NOT NULL DEFAULT '',
  action text NOT NULL DEFAULT '',
  reason text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'pending',
  reviewer text NOT NULL DEFAULT '',
  reviewed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS access_grants (
  id text PRIMARY KEY,
  application_id text NOT NULL DEFAULT '',
  user_name text NOT NULL DEFAULT '',
  resource text NOT NULL DEFAULT '',
  permission text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'active',
  granted_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz,
  revoked_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS access_risks (
  id text PRIMARY KEY,
  risk_type text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  severity text NOT NULL DEFAULT 'medium',
  source text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'open',
  detected_at timestamptz NOT NULL DEFAULT now(),
  created_at timestamptz NOT NULL DEFAULT now()
);

-- ── Audit Log (审计日志) ───────────────────────────────────────────
-- Note: audit_events table already exists from 000001_core_foundation.sql

CREATE TABLE IF NOT EXISTS audit_risks (
  id text PRIMARY KEY,
  event_id text NOT NULL DEFAULT '',
  risk_type text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  severity text NOT NULL DEFAULT 'medium',
  status text NOT NULL DEFAULT 'open',
  assigned_to text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS audit_exports (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  format text NOT NULL DEFAULT 'csv',
  filter text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'pending',
  created_by text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);
