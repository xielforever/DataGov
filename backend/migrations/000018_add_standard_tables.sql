-- Standard module foundation tables
-- DataGov standard definitions, mappings, evaluations, codes, and code values

CREATE TABLE IF NOT EXISTS standard_definitions (
  id text PRIMARY KEY,
  code text NOT NULL DEFAULT '',
  name text NOT NULL DEFAULT '',
  domain text NOT NULL DEFAULT '',
  data_type text NOT NULL DEFAULT '',
  length text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'draft',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS standard_mappings (
  id text PRIMARY KEY,
  standard_id text NOT NULL DEFAULT '',
  database text NOT NULL DEFAULT '',
  table_name text NOT NULL DEFAULT '',
  field_name text NOT NULL DEFAULT '',
  transform_rule text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'unmapped',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS standard_evaluations (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  period text NOT NULL DEFAULT '',
  score real NOT NULL DEFAULT 0,
  status text NOT NULL DEFAULT 'pending',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS standard_codes (
  id text PRIMARY KEY,
  code text NOT NULL DEFAULT '',
  name text NOT NULL DEFAULT '',
  category text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'active',
  value_count int NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS standard_code_values (
  id text PRIMARY KEY,
  code_set_id text NOT NULL DEFAULT '',
  code text NOT NULL DEFAULT '',
  name text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  sort_order int NOT NULL DEFAULT 0,
  status text NOT NULL DEFAULT 'active',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
