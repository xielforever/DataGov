-- Metadata expansion: query hot keywords / saved queries, maintain workbench,
-- metadata models, collect pipeline, and shared filter options.
-- FE_NO_BE 补齐批次 1（metadata 9 条 + filter-options 8 条）。

-- ── 元数据查询（跨类型检索热词与保存查询） ─────────────────────────

CREATE TABLE IF NOT EXISTS metadata_hot_keywords (
  id text PRIMARY KEY,
  keyword text NOT NULL DEFAULT '',
  heat integer NOT NULL DEFAULT 0,
  sort_order integer NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS metadata_saved_queries (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  keyword text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  hit_count integer NOT NULL DEFAULT 0
);

-- ── 元数据维护工作台 ────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS metadata_maintain_assets (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  cn_name text NOT NULL DEFAULT '',
  layer text NOT NULL DEFAULT 'DWD',
  domain text NOT NULL DEFAULT '',
  owner text NOT NULL DEFAULT '',
  department text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'pending',
  completeness integer NOT NULL DEFAULT 0,
  update_time text NOT NULL DEFAULT '',
  issue_count integer NOT NULL DEFAULT 0,
  database_name text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  tags jsonb NOT NULL DEFAULT '[]'::jsonb,
  issues jsonb NOT NULL DEFAULT '[]'::jsonb,
  fields jsonb NOT NULL DEFAULT '[]'::jsonb,
  timeline jsonb NOT NULL DEFAULT '[]'::jsonb
);

CREATE TABLE IF NOT EXISTS metadata_work_orders (
  id text PRIMARY KEY,
  title text NOT NULL DEFAULT '',
  asset_name text NOT NULL DEFAULT '',
  assignee text NOT NULL DEFAULT '',
  priority text NOT NULL DEFAULT 'P2',
  status text NOT NULL DEFAULT 'todo',
  due_date text NOT NULL DEFAULT '',
  source text NOT NULL DEFAULT '',
  progress integer NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS metadata_snapshots (
  id text PRIMARY KEY,
  asset_name text NOT NULL DEFAULT '',
  version text NOT NULL DEFAULT '',
  changed_fields integer NOT NULL DEFAULT 0,
  changed_by text NOT NULL DEFAULT '',
  created_at text NOT NULL DEFAULT '',
  summary text NOT NULL DEFAULT '',
  snapshot_type text NOT NULL DEFAULT 'manual'
);

-- ── 元数据模型（实体关系建模） ──────────────────────────────────────

CREATE TABLE IF NOT EXISTS metadata_models (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  version text NOT NULL DEFAULT 'v1.0',
  model_type text NOT NULL DEFAULT 'logical',
  domain text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  entities jsonb NOT NULL DEFAULT '[]'::jsonb,
  relationships jsonb NOT NULL DEFAULT '[]'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- ── 元数据采集 ──────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS metadata_collect_tasks (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  data_source text NOT NULL DEFAULT '',
  ds_type text NOT NULL DEFAULT 'MySQL',
  scope text NOT NULL DEFAULT '全库',
  scope_detail text NOT NULL DEFAULT '',
  collect_type text NOT NULL DEFAULT 'full',
  schedule text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'waiting',
  last_run text NOT NULL DEFAULT '',
  next_run text NOT NULL DEFAULT '',
  duration text NOT NULL DEFAULT '',
  table_count integer NOT NULL DEFAULT 0,
  field_count integer NOT NULL DEFAULT 0,
  progress integer,
  owner text NOT NULL DEFAULT '',
  created_at text NOT NULL DEFAULT '',
  tags jsonb NOT NULL DEFAULT '[]'::jsonb
);

CREATE TABLE IF NOT EXISTS metadata_collect_records (
  id text PRIMARY KEY,
  task_id text NOT NULL DEFAULT '',
  task_name text NOT NULL DEFAULT '',
  data_source text NOT NULL DEFAULT '',
  ds_type text NOT NULL DEFAULT '',
  start_time text NOT NULL DEFAULT '',
  end_time text NOT NULL DEFAULT '',
  duration text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'success',
  table_count integer NOT NULL DEFAULT 0,
  field_count integer NOT NULL DEFAULT 0,
  new_tables integer NOT NULL DEFAULT 0,
  updated_tables integer NOT NULL DEFAULT 0,
  error_msg text NOT NULL DEFAULT '',
  trigger_type text NOT NULL DEFAULT 'schedule'
);

CREATE INDEX IF NOT EXISTS idx_metadata_collect_records_task ON metadata_collect_records(task_id);

CREATE TABLE IF NOT EXISTS metadata_collect_rules (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  rule_type text NOT NULL DEFAULT 'include',
  pattern text NOT NULL DEFAULT '',
  scope text NOT NULL DEFAULT 'table',
  enabled boolean NOT NULL DEFAULT true,
  description text NOT NULL DEFAULT ''
);

-- ── 共享筛选选项（8 类下拉数据） ────────────────────────────────────

CREATE TABLE IF NOT EXISTS filter_options (
  id text PRIMARY KEY,
  category text NOT NULL,
  value text NOT NULL DEFAULT '',
  sort_order integer NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_filter_options_category ON filter_options(category);

-- ── Seed：查询热词与保存查询 ────────────────────────────────────────

INSERT INTO metadata_hot_keywords (id, keyword, heat, sort_order) VALUES
  ('mhk-001', '用户画像', 96, 1),
  ('mhk-002', '订单明细', 88, 2),
  ('mhk-003', '支付流水', 82, 3),
  ('mhk-004', '商品维表', 75, 4),
  ('mhk-005', '风控评分', 68, 5),
  ('mhk-006', '营销活动', 61, 6)
ON CONFLICT (id) DO NOTHING;

INSERT INTO metadata_saved_queries (id, name, keyword, description, hit_count) VALUES
  ('msq-001', '交易域核心表', 'dwd_order', '交易域 DWD 层订单相关表检索', 34),
  ('msq-002', '用户敏感字段', 'user sensitive', '用户域含敏感等级字段的资产', 21),
  ('msq-003', '未认证 ADS 资产', 'ads uncertified', 'ADS 层未通过认证的应用表', 15)
ON CONFLICT (id) DO NOTHING;

-- ── Seed：维护工作台 ────────────────────────────────────────────────

INSERT INTO metadata_maintain_assets (
  id, name, cn_name, layer, domain, owner, department, status, completeness,
  update_time, issue_count, database_name, description, tags, issues, fields, timeline
) VALUES
  ('mma-001', 'dwd_order_detail', '订单明细事实表', 'DWD', '交易域', '张晓明', '数据平台部', 'in-progress', 86,
   '2026-07-25 14:30', 2, 'dwd_trade',
   '订单粒度明细宽表，覆盖下单、支付、履约全链路。',
   '["核心资产","高频访问"]'::jsonb,
   '["字段 pay_channel 缺少注释","未关联数据标准 STD-PAY-001"]'::jsonb,
   '[{"name":"order_id","type":"bigint","nullable":false,"comment":"订单ID","standard":"STD-ORD-001","status":"complete"},{"name":"user_id","type":"bigint","nullable":false,"comment":"用户ID","standard":"STD-USR-001","status":"complete"},{"name":"pay_channel","type":"string","nullable":true,"comment":"","standard":"","status":"missing"},{"name":"order_amount","type":"decimal(18,2)","nullable":false,"comment":"订单金额","standard":"STD-AMT-001","status":"complete"}]'::jsonb,
   '[{"time":"2026-07-25 14:30","action":"字段注释更新","operator":"张晓明","detail":"补齐 order_amount 注释与标准映射"},{"time":"2026-07-24 10:12","action":"发起维护工单","operator":"李华","detail":"pay_channel 字段缺注释，创建工单 WO-2087"}]'::jsonb),
  ('mma-002', 'dws_user_profile', '用户画像汇总表', 'DWS', '用户域', '李华', '数据智能部', 'pending', 72,
   '2026-07-24 09:20', 3, 'dws_analytics',
   '用户维度标签与行为聚合宽表，支撑画像圈选。',
   '["画像","待治理"]'::jsonb,
   '["缺少负责人部门信息","3 个标签字段未定义敏感等级","描述信息不完整"]'::jsonb,
   '[{"name":"user_id","type":"bigint","nullable":false,"comment":"用户ID","standard":"STD-USR-001","status":"complete"},{"name":"age_level","type":"string","nullable":true,"comment":"年龄段","standard":"","status":"missing"},{"name":"risk_score","type":"double","nullable":true,"comment":"","standard":"","status":"missing"}]'::jsonb,
   '[{"time":"2026-07-24 09:20","action":"元数据同步","operator":"系统","detail":"自动同步发现 2 个新增字段"}]'::jsonb),
  ('mma-003', 'ads_sales_report', '销售日报应用表', 'ADS', '交易域', '王芳', '数据平台部', 'review', 95,
   '2026-07-23 18:05', 1, 'ads_app',
   '面向经营分析的销售日报聚合结果表。',
   '["报表","已认证"]'::jsonb,
   '["等待元数据管理员审核"]'::jsonb,
   '[{"name":"stat_date","type":"date","nullable":false,"comment":"统计日期","standard":"STD-DT-001","status":"complete"},{"name":"gmv","type":"decimal(18,2)","nullable":false,"comment":"成交总额","standard":"STD-AMT-001","status":"complete"}]'::jsonb,
   '[{"time":"2026-07-23 18:05","action":"提交审核","operator":"王芳","detail":"完成全部字段维护，提交管理员审核"}]'::jsonb),
  ('mma-004', 'dim_product_category', '商品类目维表', 'DIM', '商品域', '赵强', '数据平台部', 'completed', 100,
   '2026-07-22 11:40', 0, 'dim_common',
   '商品类目层级维表，三级类目结构。',
   '["维表","已认证"]'::jsonb,
   '[]'::jsonb,
   '[{"name":"category_id","type":"bigint","nullable":false,"comment":"类目ID","standard":"STD-CAT-001","status":"complete"},{"name":"category_name","type":"string","nullable":false,"comment":"类目名称","standard":"STD-CAT-002","status":"complete"}]'::jsonb,
   '[{"time":"2026-07-22 11:40","action":"维护完成","operator":"赵强","detail":"全部字段注释与标准映射齐备"}]'::jsonb)
ON CONFLICT (id) DO NOTHING;

INSERT INTO metadata_work_orders (id, title, asset_name, assignee, priority, status, due_date, source, progress) VALUES
  ('mwo-001', '补齐 pay_channel 字段注释', 'dwd_order_detail', '张晓明', 'P1', 'processing', '今天 18:00', '质量扫描', 60),
  ('mwo-002', '用户画像标签敏感等级定义', 'dws_user_profile', '李华', 'P0', 'todo', '明天 12:00', '安全合规', 0),
  ('mwo-003', '销售日报元数据审核', 'ads_sales_report', '孙丽', 'P2', 'review', '07-30 18:00', '维护提交', 90),
  ('mwo-004', '商品维表标准映射复核', 'dim_product_category', '赵强', 'P3', 'done', '07-22 18:00', '例行巡检', 100)
ON CONFLICT (id) DO NOTHING;

INSERT INTO metadata_snapshots (id, asset_name, version, changed_fields, changed_by, created_at, summary, snapshot_type) VALUES
  ('msn-001', 'dwd_order_detail', 'v2.4', 3, '张晓明', '2026-07-25 14:30', '补齐金额字段注释，新增 2 个标准映射', 'manual'),
  ('msn-002', 'dws_user_profile', 'v1.8', 2, '系统', '2026-07-24 09:20', '自动同步新增 age_level、risk_score 字段', 'auto'),
  ('msn-003', 'ads_sales_report', 'v3.1', 1, '王芳', '2026-07-23 18:05', '提交审核前快照', 'review'),
  ('msn-004', 'dim_product_category', 'v1.2', 4, '赵强', '2026-07-22 11:40', '维护完成快照，类目层级字段全量确认', 'workflow')
ON CONFLICT (id) DO NOTHING;

-- ── Seed：元数据模型 ────────────────────────────────────────────────

INSERT INTO metadata_models (id, name, version, model_type, domain, description, entities, relationships) VALUES
  ('mdl-001', '交易域核心模型', 'v2.1', 'logical', '交易域',
   '订单、支付、履约核心实体及其关系。',
   '[{"id":"ent-order","name":"dwd_order_detail","cnName":"订单明细","type":"logical","domain":"交易域","layer":"DWD","fields":[{"name":"order_id","type":"bigint","comment":"订单ID","nullable":false,"primaryKey":true},{"name":"user_id","type":"bigint","comment":"用户ID","nullable":false,"foreignKey":"ent-user.user_id"},{"name":"order_amount","type":"decimal(18,2)","comment":"订单金额","nullable":false}],"description":"订单粒度明细","owner":"张晓明","version":"v2.1","updatedAt":"2026-07-25","x":120,"y":80},{"id":"ent-payment","name":"dwd_payment","cnName":"支付流水","type":"logical","domain":"交易域","layer":"DWD","fields":[{"name":"pay_id","type":"bigint","comment":"支付ID","nullable":false,"primaryKey":true},{"name":"order_id","type":"bigint","comment":"订单ID","nullable":false,"foreignKey":"ent-order.order_id"}],"description":"支付流水明细","owner":"张晓明","version":"v2.1","updatedAt":"2026-07-25","x":420,"y":80},{"id":"ent-user","name":"dim_user","cnName":"用户维表","type":"logical","domain":"用户域","layer":"DIM","fields":[{"name":"user_id","type":"bigint","comment":"用户ID","nullable":false,"primaryKey":true},{"name":"user_name","type":"string","comment":"用户名","nullable":true}],"description":"用户基础维表","owner":"李华","version":"v2.1","updatedAt":"2026-07-25","x":120,"y":300}]'::jsonb,
   '[{"from":"ent-order","to":"ent-payment","type":"1:N","label":"订单-支付"},{"from":"ent-user","to":"ent-order","type":"1:N","label":"用户-订单"}]'::jsonb),
  ('mdl-002', '用户域画像模型', 'v1.3', 'conceptual', '用户域',
   '用户、标签、行为三大概念实体。',
   '[{"id":"ent-profile","name":"dws_user_profile","cnName":"用户画像","type":"conceptual","domain":"用户域","layer":"DWS","fields":[{"name":"user_id","type":"bigint","comment":"用户ID","nullable":false,"primaryKey":true},{"name":"age_level","type":"string","comment":"年龄段","nullable":true}],"description":"画像聚合","owner":"李华","version":"v1.3","updatedAt":"2026-07-24","x":150,"y":100},{"id":"ent-tag","name":"dim_user_tag","cnName":"用户标签","type":"conceptual","domain":"用户域","layer":"DIM","fields":[{"name":"tag_id","type":"bigint","comment":"标签ID","nullable":false,"primaryKey":true},{"name":"tag_name","type":"string","comment":"标签名","nullable":false}],"description":"标签字典","owner":"李华","version":"v1.3","updatedAt":"2026-07-24","x":450,"y":100}]'::jsonb,
   '[{"from":"ent-profile","to":"ent-tag","type":"N:M","label":"画像-标签"}]'::jsonb)
ON CONFLICT (id) DO NOTHING;

-- ── Seed：元数据采集 ────────────────────────────────────────────────

INSERT INTO metadata_collect_tasks (
  id, name, data_source, ds_type, scope, scope_detail, collect_type, schedule,
  status, last_run, next_run, duration, table_count, field_count, progress, owner, created_at, tags
) VALUES
  ('mct-001', '交易库全量采集', 'mysql-trade-master', 'MySQL', '全库', 'trade_db 全部表', 'full', '每日 02:00',
   'success', '2026-07-28 02:00', '2026-07-29 02:00', '4分32秒', 86, 1247, NULL, '张晓明', '2026-05-12', '["核心","每日"]'::jsonb),
  ('mct-002', 'Hive 数仓增量采集', 'hive-warehouse', 'Hive', '指定库', 'dwd, dws, ads 三层', 'incremental', '每日 03:30',
   'running', '2026-07-28 03:30', '2026-07-29 03:30', '进行中', 42, 386, 62, '李华', '2026-05-20', '["数仓","增量"]'::jsonb),
  ('mct-003', 'ClickHouse 报表库采集', 'ck-olap-cluster', 'ClickHouse', '指定表', 'ads_sales_*, ads_user_*', 'full', '每周一 04:00',
   'failed', '2026-07-27 04:00', '2026-08-03 04:00', '1分08秒', 12, 214, NULL, '王芳', '2026-06-02', '["OLAP"]'::jsonb),
  ('mct-004', 'Kafka Topic 元数据采集', 'kafka-cdc-cluster', 'Kafka', '全库', '全部 Topic Schema', 'incremental', '每小时',
   'waiting', '2026-07-28 09:00', '2026-07-28 10:00', '46秒', 28, 312, NULL, '赵强', '2026-06-15', '["流式"]'::jsonb),
  ('mct-005', 'PostgreSQL 元数据采集', 'pg-metadata-store', 'PostgreSQL', '指定库', 'datagov_sample', 'full', '每日 01:00',
   'paused', '2026-07-20 01:00', '—', '2分14秒', 35, 486, NULL, '孙丽', '2026-06-28', '["样本库"]'::jsonb)
ON CONFLICT (id) DO NOTHING;

INSERT INTO metadata_collect_records (
  id, task_id, task_name, data_source, ds_type, start_time, end_time, duration,
  status, table_count, field_count, new_tables, updated_tables, error_msg, trigger_type
) VALUES
  ('mcr-001', 'mct-001', '交易库全量采集', 'mysql-trade-master', 'MySQL', '2026-07-28 02:00:00', '2026-07-28 02:04:32', '4分32秒',
   'success', 86, 1247, 2, 5, '', 'schedule'),
  ('mcr-002', 'mct-002', 'Hive 数仓增量采集', 'hive-warehouse', 'Hive', '2026-07-28 03:30:00', '', '进行中',
   'running', 42, 386, 0, 3, '', 'schedule'),
  ('mcr-003', 'mct-003', 'ClickHouse 报表库采集', 'ck-olap-cluster', 'ClickHouse', '2026-07-27 04:00:00', '2026-07-27 04:01:08', '1分08秒',
   'failed', 12, 214, 0, 0, 'Code: 516. Authentication failed: password is incorrect', 'schedule'),
  ('mcr-004', 'mct-001', '交易库全量采集', 'mysql-trade-master', 'MySQL', '2026-07-27 02:00:00', '2026-07-27 02:04:18', '4分18秒',
   'success', 84, 1232, 0, 8, '', 'schedule'),
  ('mcr-005', 'mct-004', 'Kafka Topic 元数据采集', 'kafka-cdc-cluster', 'Kafka', '2026-07-28 09:00:00', '2026-07-28 09:00:46', '46秒',
   'success', 28, 312, 1, 2, '', 'manual')
ON CONFLICT (id) DO NOTHING;

INSERT INTO metadata_collect_rules (id, name, rule_type, pattern, scope, enabled, description) VALUES
  ('mcl-001', '排除临时表', 'exclude', 'tmp_*, temp_*', 'table', true, '跳过所有临时表，避免元数据噪音'),
  ('mcl-002', '排除备份表', 'exclude', '*_bak, *_backup_*', 'table', true, '跳过备份表'),
  ('mcl-003', '仅采集业务库', 'include', 'trade_db, user_db, product_db', 'database', true, '仅采集核心业务库'),
  ('mcl-004', '排除审计字段', 'exclude', '_etl_*, _sys_*', 'field', false, '跳过 ETL 系统字段（当前停用）')
ON CONFLICT (id) DO NOTHING;

-- ── Seed：筛选选项 ──────────────────────────────────────────────────

INSERT INTO filter_options (id, category, value, sort_order) VALUES
  ('fo-layer-1', 'data-layers', 'ODS', 1),
  ('fo-layer-2', 'data-layers', 'DWD', 2),
  ('fo-layer-3', 'data-layers', 'DWS', 3),
  ('fo-layer-4', 'data-layers', 'ADS', 4),
  ('fo-layer-5', 'data-layers', 'DIM', 5),
  ('fo-sens-1', 'sensitivities', '公开', 1),
  ('fo-sens-2', 'sensitivities', '内部', 2),
  ('fo-sens-3', 'sensitivities', '机密', 3),
  ('fo-sens-4', 'sensitivities', '绝密', 4),
  ('fo-tag-1', 'tag-options', '核心资产', 1),
  ('fo-tag-2', 'tag-options', '高频访问', 2),
  ('fo-tag-3', 'tag-options', '已认证', 3),
  ('fo-tag-4', 'tag-options', '待治理', 4),
  ('fo-tag-5', 'tag-options', '新上线', 5),
  ('fo-st-1', 'source-types', 'MySQL', 1),
  ('fo-st-2', 'source-types', 'PostgreSQL', 2),
  ('fo-st-3', 'source-types', 'Hive', 3),
  ('fo-st-4', 'source-types', 'ClickHouse', 4),
  ('fo-st-5', 'source-types', 'Kafka', 5),
  ('fo-st-6', 'source-types', 'MongoDB', 6),
  ('fo-st-7', 'source-types', 'Elasticsearch', 7),
  ('fo-st-8', 'source-types', 'Doris', 8),
  ('fo-dsc-1', 'data-source-categories', '关系型数据库', 1),
  ('fo-dsc-2', 'data-source-categories', '大数据存储', 2),
  ('fo-dsc-3', 'data-source-categories', '消息队列', 3),
  ('fo-dsc-4', 'data-source-categories', 'NoSQL', 4),
  ('fo-dsc-5', 'data-source-categories', '搜索引擎', 5),
  ('fo-qd-1', 'quality-domains', '交易域', 1),
  ('fo-qd-2', 'quality-domains', '用户域', 2),
  ('fo-qd-3', 'quality-domains', '商品域', 3),
  ('fo-qd-4', 'quality-domains', '营销域', 4),
  ('fo-qd-5', 'quality-domains', '财务域', 5),
  ('fo-qd-6', 'quality-domains', '风控域', 6),
  ('fo-sd-1', 'standard-domains', '交易域', 1),
  ('fo-sd-2', 'standard-domains', '用户域', 2),
  ('fo-sd-3', 'standard-domains', '商品域', 3),
  ('fo-sd-4', 'standard-domains', '营销域', 4),
  ('fo-sd-5', 'standard-domains', '财务域', 5),
  ('fo-sd-6', 'standard-domains', '风控域', 6),
  ('fo-sdb-1', 'standard-databases', 'ods_app', 1),
  ('fo-sdb-2', 'standard-databases', 'dwd_trade', 2),
  ('fo-sdb-3', 'standard-databases', 'dws_analytics', 3),
  ('fo-sdb-4', 'standard-databases', 'ads_app', 4),
  ('fo-sdb-5', 'standard-databases', 'dim_common', 5)
ON CONFLICT (id) DO NOTHING;
