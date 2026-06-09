CREATE TABLE IF NOT EXISTS system_operation_log_marks (
  event_id text PRIMARY KEY,
  status text NOT NULL DEFAULT 'open',
  risk text NOT NULL DEFAULT 'normal',
  reviewer text NOT NULL DEFAULT '',
  note text NOT NULL DEFAULT '',
  updated_by text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS system_operation_log_exports (
  id text PRIMARY KEY,
  name text NOT NULL,
  scope text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'running',
  format text NOT NULL DEFAULT 'CSV',
  created_by text NOT NULL DEFAULT '',
  request_params jsonb NOT NULL DEFAULT '{}'::jsonb,
  rows integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS system_operation_log_diffs (
  id text PRIMARY KEY,
  event_id text NOT NULL,
  field_name text NOT NULL,
  before_value text NOT NULL DEFAULT '',
  after_value text NOT NULL DEFAULT '',
  impact text NOT NULL DEFAULT '',
  reviewer text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'pending',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS system_config_params (
  id text PRIMARY KEY,
  key text NOT NULL UNIQUE,
  name text NOT NULL,
  category text NOT NULL DEFAULT '',
  value_masked text NOT NULL DEFAULT '',
  unit text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'active',
  owner text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  sensitive boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS system_runtime_switches (
  id text PRIMARY KEY,
  key text NOT NULL UNIQUE,
  name text NOT NULL,
  status text NOT NULL DEFAULT 'disabled',
  scope text NOT NULL DEFAULT '',
  risk text NOT NULL DEFAULT 'medium',
  owner text NOT NULL DEFAULT '',
  effect text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS system_config_integrations (
  id text PRIMARY KEY,
  name text NOT NULL,
  type text NOT NULL DEFAULT '',
  endpoint_masked text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'connected',
  health integer NOT NULL DEFAULT 100,
  owner text NOT NULL DEFAULT '',
  last_checked_at timestamptz NOT NULL DEFAULT now(),
  description text NOT NULL DEFAULT '',
  secret_ref text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS system_environment_policies (
  id text PRIMARY KEY,
  environment text NOT NULL,
  deploy_window text NOT NULL DEFAULT '',
  approval_required boolean NOT NULL DEFAULT true,
  data_masking text NOT NULL DEFAULT '',
  backup_policy text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'active',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS system_config_changes (
  id text PRIMARY KEY,
  title text NOT NULL,
  target text NOT NULL DEFAULT '',
  type text NOT NULL DEFAULT 'config',
  status text NOT NULL DEFAULT 'pending',
  applicant text NOT NULL DEFAULT '',
  impact text NOT NULL DEFAULT '',
  submitted_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS notification_templates (
  id text PRIMARY KEY,
  name text NOT NULL,
  code text NOT NULL UNIQUE,
  scene text NOT NULL DEFAULT '',
  channel text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'enabled',
  priority text NOT NULL DEFAULT 'medium',
  owner text NOT NULL DEFAULT '',
  variables jsonb NOT NULL DEFAULT '[]'::jsonb,
  content text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS notification_subscriptions (
  id text PRIMARY KEY,
  template_id text NOT NULL REFERENCES notification_templates(id) ON DELETE CASCADE,
  subscriber text NOT NULL,
  scope text NOT NULL DEFAULT '',
  channels jsonb NOT NULL DEFAULT '[]'::jsonb,
  quiet_time text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'active',
  hit_count integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS notification_channels (
  id text PRIMARY KEY,
  name text NOT NULL,
  type text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'healthy',
  delivery_rate numeric(5, 2) NOT NULL DEFAULT 0,
  latency text NOT NULL DEFAULT '',
  owner text NOT NULL DEFAULT '',
  endpoint_masked text NOT NULL DEFAULT '',
  secret_ref text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS notification_messages (
  id text PRIMARY KEY,
  template_id text NOT NULL REFERENCES notification_templates(id) ON DELETE CASCADE,
  title text NOT NULL,
  receiver text NOT NULL DEFAULT '',
  channel text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'sent',
  priority text NOT NULL DEFAULT 'medium',
  sent_at timestamptz NOT NULL DEFAULT now(),
  summary text NOT NULL DEFAULT '',
  error_summary text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_system_operation_log_marks_status ON system_operation_log_marks(status);
CREATE INDEX IF NOT EXISTS idx_system_operation_log_exports_status ON system_operation_log_exports(status);
CREATE INDEX IF NOT EXISTS idx_system_operation_log_diffs_event_id ON system_operation_log_diffs(event_id);
CREATE INDEX IF NOT EXISTS idx_system_config_params_status ON system_config_params(status);
CREATE INDEX IF NOT EXISTS idx_system_runtime_switches_status ON system_runtime_switches(status);
CREATE INDEX IF NOT EXISTS idx_system_config_changes_status ON system_config_changes(status);
CREATE INDEX IF NOT EXISTS idx_notification_templates_status ON notification_templates(status);
CREATE INDEX IF NOT EXISTS idx_notification_subscriptions_template_id ON notification_subscriptions(template_id);
CREATE INDEX IF NOT EXISTS idx_notification_messages_template_id ON notification_messages(template_id);
CREATE INDEX IF NOT EXISTS idx_notification_messages_status ON notification_messages(status);

INSERT INTO audit_events (id, actor_id, actor_name, action, resource_type, resource_id, details, ip_address)
VALUES
  ('audit-system-config-seed', 'user-admin', 'admin', 'system.config.initialized', 'system_config', 'cfg-ai-daily-quota', '{"module":"系统配置","objectName":"AI 助手日 Token 配额","result":"success","risk":"medium","detail":"系统管理二阶段初始化配置中心参数、运行开关与通知骨架。"}'::jsonb, '127.0.0.1')
ON CONFLICT (id) DO NOTHING;

INSERT INTO system_operation_log_marks (event_id, status, risk, reviewer, note, updated_by)
VALUES
  ('audit-system-config-seed', 'reviewing', 'medium', '系统管理员', '初始化事件需在二阶段验收后关闭。', 'system')
ON CONFLICT (event_id) DO UPDATE SET
  status = EXCLUDED.status,
  risk = EXCLUDED.risk,
  reviewer = EXCLUDED.reviewer,
  note = EXCLUDED.note,
  updated_at = now();

INSERT INTO system_operation_log_diffs (id, event_id, field_name, before_value, after_value, impact, reviewer, status)
VALUES
  ('opdiff-config-seed', 'audit-system-config-seed', 'system_management_phase', 'IAM 只读运营', '审计 + 配置 + 通知骨架', '系统管理从用户/角色/组织扩展到可审计、可配置、可运营通知。', '系统管理员', 'pending')
ON CONFLICT (id) DO NOTHING;

INSERT INTO system_operation_log_exports (id, name, scope, status, format, created_by, request_params, rows)
VALUES
  ('opexport-seed-current', '系统管理二阶段初始化审计导出', '最近 90 天系统管理操作', 'finished', 'CSV', '系统管理员', '{"risk":"all","result":"all"}'::jsonb, 1)
ON CONFLICT (id) DO UPDATE SET
  status = EXCLUDED.status,
  rows = EXCLUDED.rows,
  updated_at = now();

INSERT INTO system_config_params (id, key, name, category, value_masked, unit, status, owner, description, sensitive)
VALUES
  ('cfg-auth-session-ttl', 'auth.session_ttl_hours', '会话有效期', '认证安全', '24', '小时', 'active', '平台管理部', '账号密码登录后的默认会话有效期；变更后仅影响新会话。', false),
  ('cfg-audit-retention-days', 'audit.retention_days', '审计日志保留周期', '审计合规', '180', '天', 'active', '安全管理员', '平台操作日志和登录日志的热数据保留周期。', false),
  ('cfg-ai-daily-quota', 'ai.daily_quota_tokens', 'AI 日 Token 配额', 'AI 运营', '***', 'tokens', 'active', 'AI 运营负责人', '仅展示脱敏值，真实配额从后端本地环境或平台安全配置读取。', true),
  ('cfg-notification-provider', 'notification.external_sender', '外部通知发送器', '通知运营', 'TODO', '', 'inactive', '平台管理部', '当前阶段只记录发送意图和消息状态，不调用真实短信、邮件或企业微信。', false)
ON CONFLICT (id) DO UPDATE SET
  key = EXCLUDED.key,
  name = EXCLUDED.name,
  category = EXCLUDED.category,
  value_masked = EXCLUDED.value_masked,
  unit = EXCLUDED.unit,
  status = EXCLUDED.status,
  owner = EXCLUDED.owner,
  description = EXCLUDED.description,
  sensitive = EXCLUDED.sensitive,
  updated_at = now();

INSERT INTO system_runtime_switches (id, key, name, status, scope, risk, owner, effect)
VALUES
  ('switch-ai-assistant', 'runtime.ai_assistant', 'AI 助手入口', 'enabled', '全平台已登录用户', 'medium', 'AI 运营负责人', '控制全局 AI Copilot 是否允许唤起；不改写模型密钥。'),
  ('switch-approval-required', 'runtime.approval_required', '高风险变更审批', 'enabled', '系统配置、角色权限、资产注册', 'high', '安全管理员', '记录高风险动作必须进入审批或复核的策略意图。'),
  ('switch-external-notifier', 'runtime.external_notifier', '外部通知发送器', 'disabled', '通知管理', 'high', '平台管理部', '当前阶段保持关闭，避免开发期误发短信、邮件或企业微信。'),
  ('switch-connector-gateway', 'runtime.connector_gateway', '数据代理网关集成', 'disabled', '数据源连接测试与采集', 'medium', '数据平台组', '外部 Connector Gateway 独立项目完成前保持 TODO。')
ON CONFLICT (id) DO UPDATE SET
  key = EXCLUDED.key,
  name = EXCLUDED.name,
  status = EXCLUDED.status,
  scope = EXCLUDED.scope,
  risk = EXCLUDED.risk,
  owner = EXCLUDED.owner,
  effect = EXCLUDED.effect,
  updated_at = now();

INSERT INTO system_config_integrations (id, name, type, endpoint_masked, status, health, owner, description, secret_ref)
VALUES
  ('integration-local-auth', '本地账号密码认证', 'Auth', 'internal://iam', 'connected', 100, '平台管理部', '本地开发期账号密码登录，生产环境可切企业认证。', 'none'),
  ('integration-minimax', 'MiniMax Anthropic API', 'AI', 'https://api.minimaxi.com/anthropic', 'connected', 96, 'AI 运营负责人', '仅后端读取本地 secret，前端和文档不保存 token。', 'local-env:MINIMAX_API_KEY'),
  ('integration-notifier-placeholder', '通知发送器占位', 'Notification', 'sender://todo', 'degraded', 35, '平台管理部', '只记录模板、订阅、渠道和消息，不触发外部发送。', 'todo'),
  ('integration-connector-gateway', 'Connector Gateway', 'Data Proxy', 'gateway://external-project', 'degraded', 40, '数据平台组', '外部数据代理项目负责源端连接测试、采集和解析。', 'todo')
ON CONFLICT (id) DO UPDATE SET
  name = EXCLUDED.name,
  type = EXCLUDED.type,
  endpoint_masked = EXCLUDED.endpoint_masked,
  status = EXCLUDED.status,
  health = EXCLUDED.health,
  owner = EXCLUDED.owner,
  description = EXCLUDED.description,
  secret_ref = EXCLUDED.secret_ref,
  last_checked_at = now(),
  updated_at = now();

INSERT INTO system_environment_policies (id, environment, deploy_window, approval_required, data_masking, backup_policy, status)
VALUES
  ('env-local', '本地开发', '工作日 09:00-23:00', false, '使用样例库与脱敏 token 占位', '依赖远程 PostgreSQL 自动备份', 'active'),
  ('env-staging', '预发验证', '工作日 20:00-22:00', true, '必须启用敏感字段脱敏', '发布前生成配置快照', 'active'),
  ('env-production', '生产环境', '周二/周四 21:00-23:00', true, '强制脱敏与最小权限', '每日全量 + 15 分钟增量', 'locked')
ON CONFLICT (id) DO UPDATE SET
  environment = EXCLUDED.environment,
  deploy_window = EXCLUDED.deploy_window,
  approval_required = EXCLUDED.approval_required,
  data_masking = EXCLUDED.data_masking,
  backup_policy = EXCLUDED.backup_policy,
  status = EXCLUDED.status,
  updated_at = now();

INSERT INTO system_config_changes (id, title, target, type, status, applicant, impact)
VALUES
  ('cfg-change-ai-quota', '调整 AI 日 Token 配额策略', 'ai.daily_quota_tokens', 'quota', 'reviewing', 'AI 运营负责人', '影响用户每日 AI 调用预算，仅记录变更意图，不暴露真实 token。'),
  ('cfg-change-notifier-todo', '外部通知发送器保持关闭', 'runtime.external_notifier', 'runtime-switch', 'approved', '平台管理部', '通知接口骨架上线但不调用真实外部发送通道。'),
  ('cfg-change-audit-retention', '审计日志保留周期复核', 'audit.retention_days', 'audit', 'pending', '安全管理员', '确认当前开发期热数据保留周期是否满足验收与排查。')
ON CONFLICT (id) DO UPDATE SET
  status = EXCLUDED.status,
  impact = EXCLUDED.impact,
  updated_at = now();

INSERT INTO notification_templates (id, name, code, scene, channel, status, priority, owner, variables, content)
VALUES
  ('tpl-approval-reminder', '审批待办提醒', 'approval.pending.reminder', '审批中心', '站内信 / 邮件占位', 'enabled', 'high', '审批管理员', '["申请人","审批单号","截止时间"]'::jsonb, '你有一条待处理审批，请在截止时间前完成处理。'),
  ('tpl-quality-alert', '质量规则异常告警', 'quality.rule.failed', '数据质量', '站内信', 'enabled', 'high', '质量负责人', '["规则名称","资产名称","异常数量"]'::jsonb, '质量规则检测异常，请查看规则执行结果并处理。'),
  ('tpl-ai-quota-warning', 'AI 配额预警', 'ai.quota.warning', 'AI 运营', '站内信', 'enabled', 'medium', 'AI 运营负责人', '["用户名","已用比例","剩余额度"]'::jsonb, '你的 AI Token 使用量接近当日配额，请合理规划调用。'),
  ('tpl-task-failure', '任务失败通知', 'development.task.failed', '数据开发', '站内信 / 企业微信占位', 'disabled', 'medium', '数据开发组', '["任务名称","失败时间","错误摘要"]'::jsonb, '任务执行失败，外部发送器未接入前仅保存站内消息意图。')
ON CONFLICT (id) DO UPDATE SET
  name = EXCLUDED.name,
  code = EXCLUDED.code,
  scene = EXCLUDED.scene,
  channel = EXCLUDED.channel,
  status = EXCLUDED.status,
  priority = EXCLUDED.priority,
  owner = EXCLUDED.owner,
  variables = EXCLUDED.variables,
  content = EXCLUDED.content,
  updated_at = now();

INSERT INTO notification_subscriptions (id, template_id, subscriber, scope, channels, quiet_time, status, hit_count)
VALUES
  ('sub-approval-admin', 'tpl-approval-reminder', '审批管理员角色', '所有审批中心待办', '["站内信","邮件占位"]'::jsonb, '22:00-08:00', 'active', 18),
  ('sub-quality-owner', 'tpl-quality-alert', '质量负责人', '核心资产质量规则', '["站内信"]'::jsonb, '23:00-07:00', 'active', 9),
  ('sub-ai-ops', 'tpl-ai-quota-warning', 'AI 运营负责人', '全平台 AI 用户配额', '["站内信"]'::jsonb, '无', 'active', 6),
  ('sub-dev-duty', 'tpl-task-failure', '数据开发值班组', '生产任务失败', '["站内信","企业微信占位"]'::jsonb, '00:00-07:00', 'paused', 3)
ON CONFLICT (id) DO UPDATE SET
  subscriber = EXCLUDED.subscriber,
  scope = EXCLUDED.scope,
  channels = EXCLUDED.channels,
  quiet_time = EXCLUDED.quiet_time,
  status = EXCLUDED.status,
  hit_count = EXCLUDED.hit_count,
  updated_at = now();

INSERT INTO notification_channels (id, name, type, status, delivery_rate, latency, owner, endpoint_masked, secret_ref, description)
VALUES
  ('channel-inapp', '站内信', 'in_app', 'healthy', 99.50, '< 1s', '平台管理部', 'internal://notification/inbox', 'none', '平台内消息记录，不依赖外部通道。'),
  ('channel-email-placeholder', '邮件发送占位', 'email', 'degraded', 0.00, '未接入', '平台管理部', 'smtp://todo', 'todo', '接口骨架保留，不发送真实邮件。'),
  ('channel-sms-placeholder', '短信发送占位', 'sms', 'degraded', 0.00, '未接入', '平台管理部', 'sms://todo', 'todo', '接口骨架保留，不发送真实短信。'),
  ('channel-wecom-placeholder', '企业微信占位', 'wecom', 'degraded', 0.00, '未接入', '平台管理部', 'wecom://todo', 'todo', '接口骨架保留，不发送企业微信。')
ON CONFLICT (id) DO UPDATE SET
  name = EXCLUDED.name,
  type = EXCLUDED.type,
  status = EXCLUDED.status,
  delivery_rate = EXCLUDED.delivery_rate,
  latency = EXCLUDED.latency,
  owner = EXCLUDED.owner,
  endpoint_masked = EXCLUDED.endpoint_masked,
  secret_ref = EXCLUDED.secret_ref,
  description = EXCLUDED.description,
  updated_at = now();

INSERT INTO notification_messages (id, template_id, title, receiver, channel, status, priority, sent_at, summary, error_summary)
VALUES
  ('msg-approval-seed', 'tpl-approval-reminder', '资产注册审批待处理', '审批管理员', '站内信', 'sent', 'high', now() - interval '2 hours', '资产注册申请等待审批，已写入站内消息记录。', ''),
  ('msg-quality-seed', 'tpl-quality-alert', '订单明细质量规则异常', '质量负责人', '站内信', 'failed', 'high', now() - interval '1 hour', '唯一性校验异常，需要复核规则与分区范围。', '外部发送器未接入，仅保留失败摘要。'),
  ('msg-ai-quota-seed', 'tpl-ai-quota-warning', 'AI Token 配额使用预警', 'AI 运营负责人', '站内信', 'sent', 'medium', now() - interval '30 minutes', '用户 AI Token 使用量达到预警阈值。', '')
ON CONFLICT (id) DO UPDATE SET
  status = EXCLUDED.status,
  summary = EXCLUDED.summary,
  error_summary = EXCLUDED.error_summary,
  updated_at = now();
