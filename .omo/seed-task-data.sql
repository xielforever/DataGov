-- Seed data for 13 task tables
-- Matches TypeScript interfaces for TaskOrchestration, TaskSchedule, TaskOps pages

-- Clean existing data (order matters for FK references)
TRUNCATE task_permissions, task_notifications, task_variables, task_triggers,
         task_orch_tasks, task_schedule_tasks, task_logs, task_resource_queues,
         task_ops_alerts, task_instances, task_dag_runs, task_schedules,
         task_orchestrations CASCADE;

-- ============================================
-- 1. task_orchestrations (3 rows)
-- ============================================
INSERT INTO task_orchestrations (id, name, description, status, task_count, cron, avg_duration, last_run, last_status, owner, department) VALUES
('orch-001', '每日ETL数据管道', '每日凌晨从业务库抽取增量数据，经过清洗转换后加载到数仓ODS层', 'active',    5, '0 2 * * *',   '45m',   now() - interval '6 hours',  'success', '张三', '数据平台部'),
('orch-002', '跨域数据同步流程', '将数据湖文件分批同步至实时分析集群，支持MySQL/ClickHouse双写', 'paused',   3, '0 */2 * * *', '12m',   now() - interval '2 days',  'paused',  '李四', '数据治理部'),
('orch-003', '月度报表生成', '按月汇总各业务线指标，生成管理层看板与PDF分发',        'active',    8, '0 6 1 * *',   '2h15m', now() - interval '23 hours', 'running', '王五', 'BI分析部');

-- ============================================
-- 2. task_schedules (7 rows)
-- ============================================
INSERT INTO task_schedules (id, orchestration_id, name, task_code, task_type, status, last_run_status, priority, owner, domain, cron, cycle, next_run_at, last_run_at, avg_duration, resource_group, description, schedule_type, enabled, task_count) VALUES
('sched-001', 'orch-001', 'ODS层增量抽取',     'ETL_INCR_EXTRACT',  'sync',    'enabled', 'success', 'high',   '张三', '数据平台', '0 2 * * *',  '每天',   now() + interval '20 hours', now() - interval '4 hours',  '15m',  'default', '从业务库抽取昨日变更数据', 'cron', true, 2),
('sched-002', 'orch-001', 'DWD层数据清洗',     'ETL_DATA_CLEAN',    'compute', 'enabled', 'success', 'high',   '张三', '数据平台', '30 2 * * *', '每天',   now() + interval '20 hours 30 min', now() - interval '3 hours 30 min', '22m',  'default', '对ODS数据进行去重/格式标准化', 'cron', true, 1),
('sched-003', 'orch-001', 'DWS层汇总指标计算',  'ETL_SUMMARY_CALC',  'compute', 'enabled', 'running', 'high',   '赵六', '数据平台', '0 4 * * *',  '每天',   now() + interval '22 hours', now() - interval '2 hours',  '8m',   'compute-8c', '计算日汇总指标', 'cron', true, 2),
('sched-004', 'orch-002', 'MySQL实时同步',      'SYNC_MYSQL_TO_CK',  'sync',    'paused',  'paused',  'medium', '李四', '数据治理', '0 */2 * * *', '每2小时', now() + interval '2 hours', now() - interval '2 days',  '10m',  'default', 'MySQL → ClickHouse CDC同步', 'cron', false, 1),
('sched-005', 'orch-003', '营收数据聚合',       'REV_AGG_MONTHLY',   'compute', 'enabled', 'failed',  'high',   '王五', 'BI分析',  '0 6 1 * *',  '每月',   now() + interval '7 days', now() - interval '23 hours', '55m',  'compute-16c', '月度营收多维度聚合', 'cron', true, 2),
('sched-006', 'orch-003', 'PDF报表生成与分发',  'REPORT_PDF_GEN',    'service', 'enabled', 'running', 'medium', '王五', 'BI分析',  '30 6 1 * *', '每月',   now() + interval '7 days 30 min', now() - interval '22 hours 30 min', '20m',  'default', '生成PDF并通过邮件分发', 'cron', true, 1),
('sched-007', NULL,       '数据质量巡检',       'DQ_DAILY_CHECK',    'quality', 'enabled', 'success', 'low',    '刘七', '数据治理', '0 8 * * *',  '每天',   now() + interval '26 hours', now() + interval '2 hours',  '5m',   'default', '每日数据质量自动巡检', 'cron', true, 1);

-- ============================================
-- 3. task_dag_runs (4 rows)
-- ============================================
INSERT INTO task_dag_runs (id, orchestration_id, status, started_at, finished_at, duration_ms, triggered_by, run_type, error_message, retry_count, max_retries, tasks_total, tasks_success, tasks_failed) VALUES
('dagrun-001', 'orch-001', 'success', now() - interval '6 hours',  now() - interval '5 hours 15 min', 2700000, 'cron', 'scheduled', '',     0, 3, 5, 5, 0),
('dagrun-002', 'orch-001', 'running', now() - interval '1 hour',   NULL,                               0,       'manual', 'manual',   '',     0, 3, 5, 2, 0),
('dagrun-003', 'orch-003', 'failed',  now() - interval '23 hours', now() - interval '21 hours 45 min', 4500000, 'cron', 'scheduled', '上游数据未就绪导致聚合任务超时', 1, 3, 8, 5, 3),
('dagrun-004', 'orch-003', 'success', now() - interval '24 days',  now() - interval '23 days 21 hours', 10000000, 'manual', 'backfill',  '',     0, 3, 8, 8, 0);

-- ============================================
-- 4. task_instances (8 rows)
-- ============================================
INSERT INTO task_instances (id, schedule_id, orchestration_id, dag_run_id, name, task_name, instance_id, biz_date, status, type, priority, owner, resource_group, started_at, finished_at, duration_ms, retry_count, max_retries, error_message, output, task_order) VALUES
('inst-001', 'sched-001', 'orch-001', 'dagrun-001', 'ODS增量抽取_20260624',      'ODS增量抽取',      'inst-001', '2026-06-24', 'success', 'sync',    'high',   '张三', 'default',      now() - interval '6 hours',  now() - interval '5 hours 45 min',  900000,  0, 3, '', '抽取完成，共处理 124,536 条记录', 1),
('inst-002', 'sched-002', 'orch-001', 'dagrun-001', 'DWD数据清洗_20260624',       'DWD数据清洗',      'inst-002', '2026-06-24', 'success', 'compute', 'high',   '张三', 'default',      now() - interval '5 hours 40 min', now() - interval '5 hours 18 min',  1320000, 0, 3, '', '清洗完成，去重率 3.2%', 2),
('inst-003', 'sched-003', 'orch-001', 'dagrun-001', 'DWS汇总计算_20260624',      'DWS汇总计算',     'inst-003', '2026-06-24', 'success', 'compute', 'high',   '赵六', 'compute-8c',   now() - interval '5 hours 15 min', now() - interval '5 hours 07 min',  480000,  0, 3, '', '汇总完成，输出 47 张中间表', 3),
('inst-004', 'sched-001', 'orch-001', 'dagrun-002', 'ODS增量抽取_20260624_重跑',  'ODS增量抽取',     'inst-004', '2026-06-24', 'running', 'sync',    'high',   '张三', 'default',      now() - interval '1 hour',   NULL,                              0,       0, 3, '', '', 1),
('inst-005', 'sched-005', 'orch-003', 'dagrun-003', '营收数据聚合_202606',        '营收数据聚合',    'inst-005', '2026-06-01', 'failed',  'compute', 'high',   '王五', 'compute-16c',  now() - interval '23 hours', now() - interval '22 hours 05 min', 3300000, 1, 3, 'ClickHouse连接超时，socket timeout 30s', '', 1),
('inst-006', 'sched-006', 'orch-003', 'dagrun-003', 'PDF报表生成_202606',         'PDF报表生成',     'inst-006', '2026-06-01', 'failed',  'service', 'medium', '王五', 'default',      now() - interval '22 hours', now() - interval '21 hours 50 min', 600000,  0, 3, '上游聚合数据异常，报表模板渲染失败', '', 2),
('inst-007', 'sched-004', 'orch-002', NULL,          'MySQL实时同步_批次20260624', 'MySQL实时同步',   'inst-007', '2026-06-24', 'waiting', 'sync',    'medium', '李四', 'default',      NULL,                               NULL,                            0,       0, 3, '', '', 1),
('inst-008', 'sched-007', NULL,       NULL,           '质量巡检_20260624',         '数据质量巡检',    'inst-008', '2026-06-24', 'success', 'quality', 'low',    '刘七', 'default',      now() + interval '2 hours',  NULL,                              0,       0, 3, '', '巡检完成：通过率 97.8%，5项告警', 1);

-- ============================================
-- 5. task_ops_alerts (4 rows)
-- ============================================
INSERT INTO task_ops_alerts (id, instance_id, type, name, severity, condition, channels, subscribers, message, status, acknowledged, last_triggered) VALUES
('alert-001', 'inst-005', 'timeout',   '运行超时告警',          'critical', 'duration > 30min', 'wechat,phone', 3, '任务 inst-005 (营收数据聚合) 运行时长 55分钟，超过阈值 30分钟', 'enabled', false, now() - interval '22 hours'),
('alert-002', 'inst-006', 'error',    '任务失败告警',          'critical', 'status == failed',  'wechat,phone', 3, '任务 inst-006 (PDF报表生成) 执行失败：上游聚合数据异常',     'enabled', false, now() - interval '21 hours'),
('alert-003', NULL,        'resource', '资源队列拥堵告警',      'warning',  'queue_load > 80%',  'wechat',       5, 'compute-16c 队列当前负载 87%，剩余槽位 2',                   'enabled', true,  now() - interval '3 hours'),
('alert-004', NULL,        'data',     '上游数据未就绪告警',    'warning',  'upstream_delay',    'wechat,mail',  2, 'dagrun-003 上游ODS层数据未按时完成，影响下游3个任务',         'paused',  true,  now() - interval '1 day');

-- ============================================
-- 6. task_resource_queues (3 rows)
-- ============================================
INSERT INTO task_resource_queues (id, name, status, running, waiting, capacity, available_slots, max_slots, queue_type, current_load, description, owner) VALUES
('queue-001', 'default',      'normal', 12, 3,  20, 8,  20, 'general', 60, '通用资源队列，适用于同步/服务类任务',  '系统管理员'),
('queue-002', 'compute-8c',   'busy',   8,  6,  10, 2,  10, 'compute', 87, '8核计算密集型队列',                 '赵六'),
('queue-003', 'compute-16c',  'busy',   8,  10, 16, 3,  16, 'compute', 92, '16核高算力队列，用于聚合/模型训练',    '王五');

-- ============================================
-- 7. task_logs (6 rows)
-- ============================================
INSERT INTO task_logs (id, instance_id, level, message, logged_at, source) VALUES
('log-001', 'inst-001', 'info',  '开始执行 ODS增量抽取 任务',                             now() - interval '6 hours',  'scheduler'),
('log-002', 'inst-001', 'info',  '连接MySQL数据源 prod-mysql-01 成功',                     now() - interval '5 hours 59 min', 'executor'),
('log-003', 'inst-001', 'info',  '增量数据抽取完成: 124,536条, 耗时12.3秒',                now() - interval '5 hours 46 min', 'executor'),
('log-004', 'inst-005', 'error', 'ClickHouse连接池获取连接超时 (30s)',                      now() - interval '22 hours 30 min', 'executor'),
('log-005', 'inst-005', 'error', '第2次重试：连接 ClickHouse 集群 clickhouse-01:9000 失败',  now() - interval '22 hours 10 min', 'executor'),
('log-006', 'inst-006', 'warn',  '上游聚合任务 inst-005 状态为 failed, 跳过报表生成步骤',    now() - interval '21 hours 55 min', 'executor');

-- ============================================
-- 8. task_schedule_tasks (3 rows)
-- ============================================
INSERT INTO task_schedule_tasks (id, schedule_id, task_name, task_type, task_config, task_order, depends_on) VALUES
('schedtask-001', 'sched-001', '连接MySQL数据源',     'sql',    '{"datasource":"prod-mysql-01","sql":"SELECT * FROM orders WHERE update_time > $last_run"}',      1, ''),
('schedtask-002', 'sched-001', '写入ODS层Hive表',    'sql',    '{"datasource":"hive-warehouse","sql":"INSERT INTO ods.orders PARTITION(dt=$biz_date) VALUES ..."}', 2, 'schedtask-001'),
('schedtask-003', 'sched-003', '时间维度回填',        'python', '{"script":"fill_time_dim.py","params":{"biz_date":"$biz_date"}}',                                     1, '');

-- ============================================
-- 9. task_orch_tasks (3 rows)
-- ============================================
INSERT INTO task_orch_tasks (id, orchestration_id, task_name, task_type, task_config, task_order, depends_on) VALUES
('orchtask-001', 'orch-001', 'ODS增量抽取',  'sync',    '{"source":"mysql.prod","target":"hive.ods","mode":"incremental","key":"update_time"}',     1, ''),
('orchtask-002', 'orch-001', 'DWD清洗去重',  'compute', '{"engine":"spark","sql":"cleansing.sql","dedup_keys":"order_id,shop_id"}',               2, 'orchtask-001'),
('orchtask-003', 'orch-001', 'DWS汇总',      'compute', '{"engine":"spark","sql":"daily_summary.sql","dimensions":"shop_id,product_category"}',    3, 'orchtask-002');

-- ============================================
-- 10. task_triggers (2 rows)
-- ============================================
INSERT INTO task_triggers (id, schedule_id, type, config, enabled) VALUES
('trig-001', 'sched-001', 'cron',  '{"expression":"0 2 * * *","timezone":"Asia/Shanghai"}', true),
('trig-002', 'sched-004', 'event', '{"topic":"binlog.mysql.prod","filter":"db=orders_db"}', false);

-- ============================================
-- 11. task_variables (2 rows)
-- ============================================
INSERT INTO task_variables (id, orchestration_id, key, value, is_secret, description) VALUES
('var-001', 'orch-001', 'last_run_time', '2026-06-24 02:00:00', false, 'ETL管道最近一次成功执行时间'),
('var-002', 'orch-001', 'db_password',  'ENC(AES256)...',       true,  'MySQL生产库只读密码');

-- ============================================
-- 12. task_notifications (2 rows)
-- ============================================
INSERT INTO task_notifications (id, task_id, channel, recipients, template, enabled) VALUES
('notif-001', 'orch-001', 'wechat', 'zhangsan,lisi',     'etl_failure_template',    true),
('notif-002', 'orch-003', 'mail',   'bi-team@datagov.cn', 'monthly_report_ready',    true);

-- ============================================
-- 13. task_permissions (2 rows)
-- ============================================
INSERT INTO task_permissions (id, resource_type, resource_id, user_id, role_id, permission_level, created_at) VALUES
('perm-001', 'orchestration', 'orch-001', 'user-zhangsan', '', 'admin', now()),
('perm-002', 'orchestration', 'orch-003', '', 'role-bi-analyst', 'view', now());
