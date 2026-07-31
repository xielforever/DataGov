-- Development expansion (models / sync / flink) + dashboard seed tables.
-- FE_NO_BE 补齐批次 2（development 14 条 + dashboard 4 条）。
-- dashboard stats 与 recent-tables 由 handler 从 asset_tables 等现有表聚合，
-- quality-trends 与 tasks 无源数据，以 seed 表承载。

-- ── 数据建模 ────────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS dev_models (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  cn_name text NOT NULL DEFAULT '',
  layer text NOT NULL DEFAULT 'DWD',
  domain text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'draft',
  owner text NOT NULL DEFAULT '',
  update_time text NOT NULL DEFAULT '',
  data_source_id text NOT NULL DEFAULT '',
  partition_type text NOT NULL DEFAULT '按天分区',
  lifecycle integer NOT NULL DEFAULT 365,
  description text NOT NULL DEFAULT '',
  sync_status text NOT NULL DEFAULT 'unsynced',
  fields jsonb NOT NULL DEFAULT '[]'::jsonb
);

CREATE TABLE IF NOT EXISTS dev_model_sync_logs (
  id text PRIMARY KEY,
  model_id text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'success',
  sync_time text NOT NULL DEFAULT '',
  operator text NOT NULL DEFAULT '',
  details text NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_dev_model_sync_logs_model ON dev_model_sync_logs(model_id);

-- ── 数据同步 ────────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS dev_sync_tasks (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  source_type text NOT NULL DEFAULT '',
  source_name text NOT NULL DEFAULT '',
  source_host text NOT NULL DEFAULT '',
  target_type text NOT NULL DEFAULT '',
  target_name text NOT NULL DEFAULT '',
  target_host text NOT NULL DEFAULT '',
  sync_type text NOT NULL DEFAULT 'batch',
  mode text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'waiting',
  progress integer,
  tables integer NOT NULL DEFAULT 0,
  records text NOT NULL DEFAULT '0',
  delay text NOT NULL DEFAULT '',
  qps text NOT NULL DEFAULT '',
  last_sync text NOT NULL DEFAULT '',
  next_sync text NOT NULL DEFAULT '',
  owner text NOT NULL DEFAULT '',
  department text NOT NULL DEFAULT '',
  created_at text NOT NULL DEFAULT '',
  config jsonb NOT NULL DEFAULT '{"concurrency":4,"batchSize":1000,"retryCount":3,"retryInterval":"30s"}'::jsonb,
  field_mapping jsonb NOT NULL DEFAULT '{"total":0,"mapped":0,"ignored":0}'::jsonb,
  error_msg text NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS dev_sync_logs (
  id text PRIMARY KEY,
  task_id text NOT NULL DEFAULT '',
  log_time text NOT NULL DEFAULT '',
  level text NOT NULL DEFAULT 'info',
  message text NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_dev_sync_logs_task ON dev_sync_logs(task_id);

-- ── 实时计算（Flink） ───────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS dev_flink_tasks (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'stopped',
  parallelism integer NOT NULL DEFAULT 1,
  cpu text NOT NULL DEFAULT '',
  memory text NOT NULL DEFAULT '',
  records_in text NOT NULL DEFAULT '0',
  records_out text NOT NULL DEFAULT '0',
  delay text NOT NULL DEFAULT '',
  backpressure text NOT NULL DEFAULT 'ok',
  checkpoint text NOT NULL DEFAULT '',
  checkpoint_count integer NOT NULL DEFAULT 0,
  failover_count integer NOT NULL DEFAULT 0,
  start_time text NOT NULL DEFAULT '',
  uptime text NOT NULL DEFAULT '',
  owner text NOT NULL DEFAULT '',
  department text NOT NULL DEFAULT '',
  jar text NOT NULL DEFAULT '',
  entry_class text NOT NULL DEFAULT '',
  kafka_topics jsonb NOT NULL DEFAULT '[]'::jsonb,
  sink_targets jsonb NOT NULL DEFAULT '[]'::jsonb,
  error_msg text NOT NULL DEFAULT ''
);

-- ── Dashboard seed 表（无源数据的趋势与任务卡片） ───────────────────

CREATE TABLE IF NOT EXISTS dashboard_quality_trends (
  id text PRIMARY KEY,
  month text NOT NULL DEFAULT '',
  score numeric(5,1) NOT NULL DEFAULT 0,
  tables integer NOT NULL DEFAULT 0,
  alerts integer NOT NULL DEFAULT 0,
  sort_order integer NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS dashboard_tasks (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'pending',
  duration text NOT NULL DEFAULT '',
  next_run text NOT NULL DEFAULT '',
  progress integer NOT NULL DEFAULT 0,
  sort_order integer NOT NULL DEFAULT 0
);

-- ── Seed：数据建模 ──────────────────────────────────────────────────

INSERT INTO dev_models (id, name, cn_name, layer, domain, status, owner, update_time, data_source_id, partition_type, lifecycle, description, sync_status, fields) VALUES
  ('devm-001', 'dwd_order_detail', '订单明细事实表', 'DWD', '交易域', 'published', '张晓明', '2026-07-25 14:30', 'ds-sample-postgresql', '按天分区', 730,
   '订单粒度明细宽表，覆盖下单、支付、履约全链路。', 'synced',
   '[{"name":"order_id","type":"BIGINT","description":"订单ID","isPrimary":true,"isNullable":false,"standardId":"STD-ORD-001"},{"name":"user_id","type":"BIGINT","description":"用户ID","isPrimary":false,"isNullable":false,"standardId":"STD-USR-001"},{"name":"order_amount","type":"DECIMAL(18,2)","description":"订单金额","isPrimary":false,"isNullable":false,"standardId":"STD-AMT-001"},{"name":"pay_channel","type":"VARCHAR(32)","description":"支付渠道","isPrimary":false,"isNullable":true,"standardId":""}]'::jsonb),
  ('devm-002', 'dws_user_profile', '用户画像汇总表', 'DWS', '用户域', 'draft', '李华', '2026-07-24 09:20', 'ds-sample-postgresql', '按天分区', 365,
   '用户维度标签与行为聚合宽表，支撑画像圈选。', 'unsynced',
   '[{"name":"user_id","type":"BIGINT","description":"用户ID","isPrimary":true,"isNullable":false,"standardId":"STD-USR-001"},{"name":"age_level","type":"VARCHAR(16)","description":"年龄段","isPrimary":false,"isNullable":true,"standardId":""},{"name":"risk_score","type":"DOUBLE","description":"风控评分","isPrimary":false,"isNullable":true,"standardId":""}]'::jsonb),
  ('devm-003', 'ads_sales_report', '销售日报应用表', 'ADS', '交易域', 'published', '王芳', '2026-07-23 18:05', 'ds-sample-postgresql', '按天分区', 180,
   '面向经营分析的销售日报聚合结果表。', 'sync_approving',
   '[{"name":"stat_date","type":"DATE","description":"统计日期","isPrimary":true,"isNullable":false,"standardId":"STD-DT-001"},{"name":"gmv","type":"DECIMAL(18,2)","description":"成交总额","isPrimary":false,"isNullable":false,"standardId":"STD-AMT-001"}]'::jsonb),
  ('devm-004', 'dim_product_category', '商品类目维表', 'DIM', '商品域', 'offline', '赵强', '2026-07-22 11:40', 'ds-sample-postgresql', '不分区', 3650,
   '商品类目层级维表，三级类目结构。', 'failed',
   '[{"name":"category_id","type":"BIGINT","description":"类目ID","isPrimary":true,"isNullable":false,"standardId":"STD-CAT-001"},{"name":"category_name","type":"VARCHAR(128)","description":"类目名称","isPrimary":false,"isNullable":false,"standardId":"STD-CAT-002"}]'::jsonb)
ON CONFLICT (id) DO NOTHING;

INSERT INTO dev_model_sync_logs (id, model_id, status, sync_time, operator, details) VALUES
  ('dmsl-001', 'devm-001', 'success', '2026-07-25 14:30:12', '张晓明', 'DDL 同步至 dwd_trade.dwd_order_detail 成功，4 个字段全部对齐。'),
  ('dmsl-002', 'devm-001', 'success', '2026-07-20 10:02:45', '张晓明', '新增字段 pay_channel 同步成功。'),
  ('dmsl-003', 'devm-004', 'failed', '2026-07-22 11:41:03', '赵强', 'ERROR: permission denied for schema dim_common，请检查目标库授权。'),
  ('dmsl-004', 'devm-003', 'success', '2026-07-18 09:15:30', '王芳', '初始建表 DDL 执行成功，2 个字段。')
ON CONFLICT (id) DO NOTHING;

-- ── Seed：数据同步 ──────────────────────────────────────────────────

INSERT INTO dev_sync_tasks (id, name, description, source_type, source_name, source_host, target_type, target_name, target_host, sync_type, mode, status, progress, tables, records, delay, qps, last_sync, next_sync, owner, department, created_at, config, field_mapping, error_msg) VALUES
  ('dst-001', '交易库实时同步', '订单/支付核心表 CDC 实时入仓', 'MySQL', 'trade_db', '10.40.64.101:3306', 'Kafka', 'cdc-trade-topic', 'kafka-cluster:9092', 'realtime', 'CDC 增量', 'running', 76, 12, '2.4 亿', '1.2s', '8,500', '2026-07-28 13:40:12', '', '张晓明', '数据平台部', '2026-05-10',
   '{"concurrency":8,"batchSize":2000,"retryCount":3,"retryInterval":"30s"}'::jsonb, '{"total":186,"mapped":180,"ignored":6}'::jsonb, ''),
  ('dst-002', '用户库每日批量同步', '用户域全量表每日凌晨批量入仓', 'PostgreSQL', 'user_db', '10.40.64.101:5432', 'Hive', 'ods_user', 'hive-metastore:9083', 'batch', '全量覆盖', 'running', 42, 28, '5,600 万', '', '', '2026-07-28 02:00:00', '2026-07-29 02:00:00', '李华', '数据智能部', '2026-05-18',
   '{"concurrency":4,"batchSize":5000,"retryCount":3,"retryInterval":"60s"}'::jsonb, '{"total":312,"mapped":298,"ignored":14}'::jsonb, ''),
  ('dst-003', '商品库增量同步', '商品/类目表按更新时间增量同步', 'MySQL', 'product_db', '10.40.64.102:3306', 'ClickHouse', 'ods_product', 'ck-olap:8123', 'batch', '增量追加', 'failed', NULL, 15, '1,200 万', '', '', '2026-07-27 03:00:00', '2026-07-28 03:00:00', '王芳', '数据平台部', '2026-06-01',
   '{"concurrency":4,"batchSize":1000,"retryCount":3,"retryInterval":"30s"}'::jsonb, '{"total":96,"mapped":96,"ignored":0}'::jsonb, '目标端 ClickHouse 连接超时：Code 209, socket timeout'),
  ('dst-004', '日志流实时同步', '埋点日志 Kafka → Doris 实时写入', 'Kafka', 'app-log-topic', 'kafka-cluster:9092', 'Doris', 'ods_applog', 'doris-fe:8030', 'realtime', '流式写入', 'stopped', NULL, 3, '18 亿', '3.5s', '22,000', '2026-07-25 18:20:00', '', '赵强', '数据平台部', '2026-06-12',
   '{"concurrency":16,"batchSize":10000,"retryCount":5,"retryInterval":"10s"}'::jsonb, '{"total":42,"mapped":42,"ignored":0}'::jsonb, ''),
  ('dst-005', '财务库定时同步', '财务凭证表每周批量同步', 'Oracle', 'fin_db', '10.40.64.103:1521', 'Hive', 'ods_finance', 'hive-metastore:9083', 'batch', '全量覆盖', 'waiting', NULL, 8, '860 万', '', '', '2026-07-21 04:00:00', '2026-07-28 04:00:00', '孙丽', '财务数据组', '2026-06-25',
   '{"concurrency":2,"batchSize":2000,"retryCount":3,"retryInterval":"120s"}'::jsonb, '{"total":128,"mapped":120,"ignored":8}'::jsonb, '')
ON CONFLICT (id) DO NOTHING;

INSERT INTO dev_sync_logs (id, task_id, log_time, level, message) VALUES
  ('dsl-001', 'dst-001', '2026-07-28 13:40:12', 'info', 'Binlog 位点推进至 mysql-bin.004212:8837421，本批写入 2,048 条。'),
  ('dsl-002', 'dst-001', '2026-07-28 13:38:45', 'warn', '目标 Topic 分区 3 写入延迟升高（2.8s），已自动扩容消费者。'),
  ('dsl-003', 'dst-001', '2026-07-28 13:35:02', 'info', 'Checkpoint 完成，耗时 420ms。'),
  ('dsl-004', 'dst-002', '2026-07-28 02:00:05', 'info', '批量任务启动，计划同步 28 张表。'),
  ('dsl-005', 'dst-002', '2026-07-28 02:42:18', 'info', 'ods_user.user_base 同步完成，1,860 万行。'),
  ('dsl-006', 'dst-003', '2026-07-27 03:00:41', 'error', 'ClickHouse 连接超时（Code 209），重试 3 次后任务失败。'),
  ('dsl-007', 'dst-004', '2026-07-25 18:20:00', 'info', '任务已手动停止，消费位点已提交。'),
  ('dsl-008', 'dst-005', '2026-07-21 04:55:12', 'info', '全量同步完成，860 万行，耗时 55 分钟。')
ON CONFLICT (id) DO NOTHING;

-- ── Seed：实时计算 ──────────────────────────────────────────────────

INSERT INTO dev_flink_tasks (id, name, description, status, parallelism, cpu, memory, records_in, records_out, delay, backpressure, checkpoint, checkpoint_count, failover_count, start_time, uptime, owner, department, jar, entry_class, kafka_topics, sink_targets, error_msg) VALUES
  ('dft-001', '实时订单宽表加工', '订单流 join 维表实时打宽写入 Doris', 'running', 8, '8 Core', '16 GB', '1.2 亿/日', '1.2 亿/日', '850ms', 'ok', '2026-07-28 13:42:00', 4218, 2, '2026-07-15 10:00:00', '13天3小时', '张晓明', '数据平台部', 'rt-order-wide-1.4.2.jar', 'com.datagov.rt.OrderWideJob',
   '["cdc-trade-topic","dim-broadcast-topic"]'::jsonb, '["doris.rt_order_wide"]'::jsonb, ''),
  ('dft-002', '实时风控特征计算', '用户行为流实时聚合风控特征', 'running', 16, '16 Core', '32 GB', '3.6 亿/日', '4,200 万/日', '1.4s', 'warn', '2026-07-28 13:41:30', 8846, 5, '2026-07-01 08:30:00', '27天5小时', '李华', '风控数据组', 'rt-risk-feature-2.1.0.jar', 'com.datagov.rt.RiskFeatureJob',
   '["app-log-topic","user-event-topic"]'::jsonb, '["redis.risk_feature","doris.rt_risk_snapshot"]'::jsonb, ''),
  ('dft-003', '实时大屏指标聚合', 'GMV/UV 分钟级聚合供经营大屏', 'failed', 4, '4 Core', '8 GB', '6,800 万/日', '120 万/日', '—', 'high', '2026-07-27 22:15:00', 2103, 11, '2026-07-20 09:00:00', '—', '王芳', '数据平台部', 'rt-dashboard-agg-1.0.8.jar', 'com.datagov.rt.DashboardAggJob',
   '["cdc-trade-topic"]'::jsonb, '["doris.rt_dashboard_metrics"]'::jsonb, 'Checkpoint 连续失败 3 次：state 大小超过 8GB 上限，作业已自动停止'),
  ('dft-004', '日志清洗入仓', '埋点日志实时清洗标准化写入 ODS', 'deploying', 8, '8 Core', '16 GB', '—', '—', '—', 'ok', '—', 0, 0, '2026-07-28 13:45:00', '—', '赵强', '数据平台部', 'rt-log-etl-3.0.1.jar', 'com.datagov.rt.LogEtlJob',
   '["app-log-topic"]'::jsonb, '["hive.ods_applog_rt"]'::jsonb, '')
ON CONFLICT (id) DO NOTHING;

-- ── Seed：Dashboard ─────────────────────────────────────────────────

INSERT INTO dashboard_quality_trends (id, month, score, tables, alerts, sort_order) VALUES
  ('dqt-001', '2月', 91.2, 10250, 46, 1),
  ('dqt-002', '3月', 92.5, 10820, 38, 2),
  ('dqt-003', '4月', 92.1, 11340, 42, 3),
  ('dqt-004', '5月', 93.8, 11920, 29, 4),
  ('dqt-005', '6月', 94.6, 12480, 21, 5),
  ('dqt-006', '7月', 95.2, 12847, 16, 6)
ON CONFLICT (id) DO NOTHING;

INSERT INTO dashboard_tasks (id, name, status, duration, next_run, progress, sort_order) VALUES
  ('dtk-001', '交易域每日全量调度', 'running', '32分钟', '明日 02:00', 64, 1),
  ('dtk-002', '用户画像标签刷新', 'success', '18分钟', '明日 03:30', 100, 2),
  ('dtk-003', '质量规则例行扫描', 'warning', '46分钟', '今日 18:00', 100, 3),
  ('dtk-004', '数据标准落地检查', 'pending', '—', '今日 20:00', 0, 4),
  ('dtk-005', '血缘解析增量更新', 'success', '9分钟', '明日 01:00', 100, 5),
  ('dtk-006', '敏感数据扫描', 'running', '24分钟', '每周一 06:00', 37, 6)
ON CONFLICT (id) DO NOTHING;
