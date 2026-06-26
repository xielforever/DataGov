-- Task development foundation tables
-- DataGov task orchestration, scheduling, ops, and related metadata

CREATE TABLE IF NOT EXISTS task_orchestrations (
  id text PRIMARY KEY,
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'active',
  task_count integer NOT NULL DEFAULT 0,
  cron text NOT NULL DEFAULT '',
  avg_duration text NOT NULL DEFAULT '',
  last_run timestamptz,
  last_status text NOT NULL DEFAULT '',
  owner text NOT NULL DEFAULT '',
  department text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS task_schedules (
  id text PRIMARY KEY,
  orchestration_id text,
  name text NOT NULL,
  task_code text NOT NULL DEFAULT '',
  task_type text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'enabled',
  last_run_status text NOT NULL DEFAULT '',
  priority text NOT NULL DEFAULT 'medium',
  owner text NOT NULL DEFAULT '',
  domain text NOT NULL DEFAULT '',
  cron text NOT NULL DEFAULT '',
  cycle text NOT NULL DEFAULT '',
  next_run_at timestamptz,
  last_run_at timestamptz,
  avg_duration text NOT NULL DEFAULT '',
  resource_group text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  schedule_type text NOT NULL DEFAULT 'cron',
  enabled boolean NOT NULL DEFAULT true,
  task_count integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS task_dag_runs (
  id text PRIMARY KEY,
  orchestration_id text NOT NULL,
  status text NOT NULL DEFAULT 'success',
  started_at timestamptz,
  finished_at timestamptz,
  duration_ms bigint NOT NULL DEFAULT 0,
  triggered_by text NOT NULL DEFAULT '',
  run_type text NOT NULL DEFAULT 'manual',
  error_message text NOT NULL DEFAULT '',
  retry_count integer NOT NULL DEFAULT 0,
  max_retries integer NOT NULL DEFAULT 3,
  tasks_total integer NOT NULL DEFAULT 0,
  tasks_success integer NOT NULL DEFAULT 0,
  tasks_failed integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS task_instances (
  id text PRIMARY KEY,
  schedule_id text,
  orchestration_id text,
  dag_run_id text,
  name text NOT NULL DEFAULT '',
  task_name text NOT NULL DEFAULT '',
  instance_id text NOT NULL DEFAULT '',
  biz_date text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'waiting',
  type text NOT NULL DEFAULT '',
  priority text NOT NULL DEFAULT 'medium',
  owner text NOT NULL DEFAULT '',
  resource_group text NOT NULL DEFAULT '',
  started_at timestamptz,
  finished_at timestamptz,
  duration_ms bigint NOT NULL DEFAULT 0,
  retry_count integer NOT NULL DEFAULT 0,
  max_retries integer NOT NULL DEFAULT 3,
  error_message text NOT NULL DEFAULT '',
  output text NOT NULL DEFAULT '',
  task_order integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS task_ops_alerts (
  id text PRIMARY KEY,
  instance_id text,
  type text NOT NULL DEFAULT '',
  name text NOT NULL DEFAULT '',
  severity text NOT NULL DEFAULT 'warning',
  condition text NOT NULL DEFAULT '',
  channels text NOT NULL DEFAULT '',
  subscribers integer NOT NULL DEFAULT 0,
  message text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'enabled',
  acknowledged boolean NOT NULL DEFAULT false,
  last_triggered timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS task_resource_queues (
  id text PRIMARY KEY,
  name text NOT NULL,
  status text NOT NULL DEFAULT 'normal',
  running integer NOT NULL DEFAULT 0,
  waiting integer NOT NULL DEFAULT 0,
  capacity integer NOT NULL DEFAULT 0,
  available_slots integer NOT NULL DEFAULT 0,
  max_slots integer NOT NULL DEFAULT 100,
  queue_type text NOT NULL DEFAULT '',
  current_load integer NOT NULL DEFAULT 0,
  description text NOT NULL DEFAULT '',
  owner text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS task_schedule_tasks (
  id text PRIMARY KEY,
  schedule_id text NOT NULL,
  task_name text NOT NULL DEFAULT '',
  task_type text NOT NULL DEFAULT '',
  task_config jsonb NOT NULL DEFAULT '{}'::jsonb,
  task_order integer NOT NULL DEFAULT 0,
  depends_on text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS task_orch_tasks (
  id text PRIMARY KEY,
  orchestration_id text NOT NULL,
  task_name text NOT NULL DEFAULT '',
  task_type text NOT NULL DEFAULT '',
  task_config jsonb NOT NULL DEFAULT '{}'::jsonb,
  task_order integer NOT NULL DEFAULT 0,
  depends_on text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS task_triggers (
  id text PRIMARY KEY,
  schedule_id text NOT NULL,
  type text NOT NULL DEFAULT '',
  config jsonb NOT NULL DEFAULT '{}'::jsonb,
  enabled boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS task_logs (
  id text PRIMARY KEY,
  instance_id text NOT NULL,
  level text NOT NULL DEFAULT 'info',
  message text NOT NULL DEFAULT '',
  logged_at timestamptz NOT NULL DEFAULT now(),
  source text NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS task_variables (
  id text PRIMARY KEY,
  orchestration_id text NOT NULL,
  key text NOT NULL,
  value text NOT NULL DEFAULT '',
  is_secret boolean NOT NULL DEFAULT false,
  description text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS task_notifications (
  id text PRIMARY KEY,
  task_id text NOT NULL,
  channel text NOT NULL DEFAULT '',
  recipients text NOT NULL DEFAULT '',
  template text NOT NULL DEFAULT '',
  enabled boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS task_permissions (
  id text PRIMARY KEY,
  resource_type text NOT NULL,
  resource_id text NOT NULL,
  user_id text NOT NULL DEFAULT '',
  role_id text NOT NULL DEFAULT '',
  permission_level text NOT NULL DEFAULT 'read',
  created_at timestamptz NOT NULL DEFAULT now()
);
