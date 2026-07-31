-- Service / Ops expansion + quality_metrics 页面契约列补齐。
-- FE_NO_BE 补齐批次 3（quality 指标 3 条 + service 7 条 + ops 3 条）。
-- data_service_apis / data_service_shares（000020 stub）为 API 授权关系模型，
-- 与页面契约完全不符，保持不动；页面契约由新表 service_apis / service_share_assets 承载。

-- ── 质量指标：补齐 MetricManage.tsx 所需展示列 ──────────────────────

ALTER TABLE quality_metrics ADD COLUMN IF NOT EXISTS biz_name text NOT NULL DEFAULT '';
ALTER TABLE quality_metrics ADD COLUMN IF NOT EXISTS type text NOT NULL DEFAULT 'atomic';
ALTER TABLE quality_metrics ADD COLUMN IF NOT EXISTS status text NOT NULL DEFAULT 'draft';
ALTER TABLE quality_metrics ADD COLUMN IF NOT EXISTS dimensions jsonb NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE quality_metrics ADD COLUMN IF NOT EXISTS used_by integer NOT NULL DEFAULT 0;
ALTER TABLE quality_metrics ADD COLUMN IF NOT EXISTS certified boolean NOT NULL DEFAULT false;
ALTER TABLE quality_metrics ADD COLUMN IF NOT EXISTS definition text NOT NULL DEFAULT '';
ALTER TABLE quality_metrics ADD COLUMN IF NOT EXISTS update_freq text NOT NULL DEFAULT '每日';
ALTER TABLE quality_metrics ADD COLUMN IF NOT EXISTS source_table text NOT NULL DEFAULT '';
ALTER TABLE quality_metrics ADD COLUMN IF NOT EXISTS version text NOT NULL DEFAULT 'v1.0';
ALTER TABLE quality_metrics ADD COLUMN IF NOT EXISTS department text NOT NULL DEFAULT '';
ALTER TABLE quality_metrics ADD COLUMN IF NOT EXISTS tags jsonb NOT NULL DEFAULT '[]'::jsonb;

INSERT INTO quality_metrics (id, name, code, category, unit, formula, description, owner, created_at, updated_at,
  biz_name, type, status, dimensions, used_by, certified, definition, update_freq, source_table, version, department, tags)
VALUES
  ('qm-001', 'dau', 'M_DAU_001', '用户域', '人', 'COUNT(DISTINCT user_id)', '当日活跃去重用户数', '张晓明',
   now() - interval '90 days', now() - interval '2 days',
   '日活跃用户数', 'atomic', 'published', '["日期","渠道","城市"]'::jsonb, 42, true,
   '统计周期内至少产生一次访问行为的去重用户数量', '每日', 'dwd_user_action_log', 'v2.1', '数据平台部', '["核心","北极星"]'::jsonb),
  ('qm-002', 'gmv', 'M_GMV_001', '交易域', '元', 'SUM(pay_amount)', '成交总额（含退款）', '李华',
   now() - interval '85 days', now() - interval '1 day',
   '成交总额', 'atomic', 'published', '["日期","品类","渠道"]'::jsonb, 38, true,
   '统计周期内所有支付成功订单的实付金额总和', '每日', 'dwd_trade_order_detail', 'v3.0', '交易中台部', '["核心","财务口径"]'::jsonb),
  ('qm-003', 'order_cnt', 'M_ORD_001', '交易域', '笔', 'COUNT(order_id)', '支付成功订单数', '李华',
   now() - interval '80 days', now() - interval '3 days',
   '订单量', 'atomic', 'published', '["日期","品类"]'::jsonb, 25, false,
   '统计周期内支付成功的订单笔数（不含取消）', '每小时', 'dwd_trade_order_detail', 'v1.4', '交易中台部', '["交易"]'::jsonb),
  ('qm-004', 'arpu', 'M_ARPU_001', '用户域', '元', 'gmv / dau', '每活跃用户平均收入', '张晓明',
   now() - interval '70 days', now() - interval '5 days',
   '人均收入', 'derived', 'published', '["日期","渠道"]'::jsonb, 19, true,
   '成交总额除以日活跃用户数，衡量单用户价值', '每日', 'dws_user_trade_summary', 'v1.2', '数据平台部', '["派生","经营分析"]'::jsonb),
  ('qm-005', 'conversion_rate', 'M_CVR_001', '交易域', '%', 'order_cnt / visit_uv', '访问到下单转化率', '王强',
   now() - interval '60 days', now() - interval '7 days',
   '下单转化率', 'derived', 'reviewing', '["日期","渠道","页面"]'::jsonb, 11, false,
   '统计周期内下单用户数占访问用户数的比例', '每日', 'dws_traffic_conversion', 'v1.0', '增长分析部', '["漏斗"]'::jsonb),
  ('qm-006', 'repurchase_rate', 'M_RPR_001', '用户域', '%', 'repurchase_users / paid_users', '30 日复购率', '王强',
   now() - interval '45 days', now() - interval '10 days',
   '复购率', 'derived', 'draft', '["月份","品类"]'::jsonb, 4, false,
   '首购后 30 天内再次支付的用户占比', '每周', 'dws_user_trade_summary', 'v0.9', '增长分析部', '[]'::jsonb),
  ('qm-007', 'product_health_score', 'M_PHS_001', '商品域', '分', '0.4*sales + 0.3*rating + 0.3*stock', '商品综合健康度', '赵敏',
   now() - interval '40 days', now() - interval '4 days',
   '商品健康分', 'composite', 'published', '["日期","品类","店铺"]'::jsonb, 15, true,
   '销量、评分、库存周转三项加权得到的综合评分', '每日', 'ads_product_health', 'v2.0', '商品运营部', '["复合","运营"]'::jsonb),
  ('qm-008', 'risk_index', 'M_RSK_001', '风控域', '分', '0.5*fraud_rate + 0.5*chargeback_rate', '交易风险综合指数', '孙磊',
   now() - interval '120 days', now() - interval '30 days',
   '风险指数', 'composite', 'deprecated', '["日期","支付方式"]'::jsonb, 2, false,
   '欺诈率与拒付率加权的历史风险指数，已由新模型替代', '每日', 'ads_risk_index', 'v1.0', '风控合规部', '["已废弃"]'::jsonb)
ON CONFLICT (id) DO NOTHING;

-- ── API 服务（DataServiceApi.tsx 契约）───────────────────────────────

CREATE TABLE IF NOT EXISTS service_apis (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  path text NOT NULL DEFAULT '',
  method text NOT NULL DEFAULT 'GET',
  status text NOT NULL DEFAULT 'offline',
  qps integer NOT NULL DEFAULT 0,
  avg_latency text NOT NULL DEFAULT '-',
  p99_latency text NOT NULL DEFAULT '-',
  error_rate text NOT NULL DEFAULT '0.00%',
  caller_count integer NOT NULL DEFAULT 0,
  version text NOT NULL DEFAULT 'v1.0',
  description text NOT NULL DEFAULT '',
  total_calls text NOT NULL DEFAULT '0',
  auth_type text NOT NULL DEFAULT 'Token',
  sla text NOT NULL DEFAULT '99.9%',
  category text NOT NULL DEFAULT '',
  owner text NOT NULL DEFAULT '',
  department text NOT NULL DEFAULT '',
  data_source text NOT NULL DEFAULT '',
  rate_limit integer NOT NULL DEFAULT 0,
  created_at text NOT NULL DEFAULT '',
  updated_at text NOT NULL DEFAULT ''
);

INSERT INTO service_apis (id, name, path, method, status, qps, avg_latency, p99_latency, error_rate, caller_count,
  version, description, total_calls, auth_type, sla, category, owner, department, data_source, rate_limit, created_at, updated_at)
VALUES
  ('sapi-001', '用户画像查询', '/api/data/user/profile', 'GET', 'online', 1240, '45ms', '180ms', '0.02%', 18,
   'v2.3', '按用户 ID 查询画像标签与分层信息，支持批量', '2.4 亿', 'Token', '99.95%', '用户服务', '张晓明', '数据平台部', 'dws_user_profile', 2000, '2025-03-12 10:20', '2026-07-28 09:15'),
  ('sapi-002', '订单明细查询', '/api/data/trade/orders', 'GET', 'online', 860, '62ms', '240ms', '0.05%', 12,
   'v1.8', '按条件分页查询订单明细，供下游对账与报表', '1.1 亿', 'AK/SK', '99.9%', '交易服务', '李华', '交易中台部', 'dwd_trade_order_detail', 1500, '2025-05-08 14:40', '2026-07-27 18:02'),
  ('sapi-003', '商品信息推送', '/api/data/product/push', 'POST', 'online', 320, '88ms', '350ms', '0.01%', 6,
   'v1.2', '商品主数据变更实时推送给下游系统', '3,600 万', 'Token', '99.9%', '商品服务', '赵敏', '商品运营部', 'dim_product', 800, '2025-09-19 09:00', '2026-07-28 08:40'),
  ('sapi-004', '风控评分服务', '/api/data/risk/score', 'POST', 'maintaining', 0, '-', '-', '0.00%', 4,
   'v3.0', '实时交易风控评分，维护中切换新模型', '8,200 万', 'AK/SK', '99.99%', '风控服务', '孙磊', '风控合规部', 'ads_risk_index', 3000, '2025-01-25 16:30', '2026-07-26 22:10'),
  ('sapi-005', '营销标签导出', '/api/data/marketing/tags', 'GET', 'offline', 0, '-', '-', '0.00%', 2,
   'v1.0', '营销活动人群标签批量导出，已下线待重构', '450 万', 'Token', '99.5%', '营销服务', '王强', '增长分析部', 'dws_user_profile', 500, '2025-11-02 11:15', '2026-06-30 17:45')
ON CONFLICT (id) DO NOTHING;

-- ── 共享资产（DataSharing.tsx 契约）─────────────────────────────────

CREATE TABLE IF NOT EXISTS service_share_assets (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  biz_name text NOT NULL DEFAULT '',
  type text NOT NULL DEFAULT 'dataset',
  level text NOT NULL DEFAULT 'internal',
  status text NOT NULL DEFAULT 'pending',
  category text NOT NULL DEFAULT '',
  downloads integer NOT NULL DEFAULT 0,
  visits integer NOT NULL DEFAULT 0,
  rating numeric(2,1) NOT NULL DEFAULT 0,
  description text NOT NULL DEFAULT '',
  schema_count integer,
  size text NOT NULL DEFAULT '',
  update_freq text NOT NULL DEFAULT '每日',
  provider text NOT NULL DEFAULT '',
  provider_dept text NOT NULL DEFAULT '',
  tags jsonb NOT NULL DEFAULT '[]'::jsonb,
  updated_at text NOT NULL DEFAULT ''
);

INSERT INTO service_share_assets (id, name, biz_name, type, level, status, category, downloads, visits, rating,
  description, schema_count, size, update_freq, provider, provider_dept, tags, updated_at)
VALUES
  ('ssa-001', 'dws_user_profile_wide', '用户画像宽表', 'dataset', 'internal', 'approved', '用户域', 328, 12680, 4.8,
   '整合注册、行为、交易的用户全维度画像宽表，覆盖标签 200+', 216, '1.8 TB', '每日', '张晓明', '数据平台部', '["画像","高热"]'::jsonb, '2026-07-27 06:30'),
  ('ssa-002', 'dwd_trade_order_detail', '订单明细事实表', 'dataset', 'sensitive', 'approved', '交易域', 256, 9420, 4.6,
   '订单粒度交易明细，含金额、优惠、履约信息，脱敏后共享', 88, '3.2 TB', '每小时', '李华', '交易中台部', '["交易","脱敏"]'::jsonb, '2026-07-28 07:00'),
  ('ssa-003', 'api_user_profile', '用户画像查询 API', 'api', 'internal', 'approved', '用户域', 145, 8350, 4.7,
   '实时查询用户画像标签的 REST API，QPS 上限 2000', NULL, '-', '实时', '张晓明', '数据平台部', '["API","实时"]'::jsonb, '2026-07-28 09:15'),
  ('ssa-004', 'dim_product_master', '商品主数据维表', 'dataset', 'public', 'pending', '商品域', 96, 4210, 4.3,
   '商品 SPU/SKU 主数据，含类目、品牌、上下架状态', 64, '120 GB', '每日', '赵敏', '商品运营部', '["主数据"]'::jsonb, '2026-07-25 20:10'),
  ('ssa-005', 'ads_marketing_crowd', '营销人群包', 'dataset', 'sensitive', 'pending', '营销域', 61, 2980, 4.1,
   '营销活动圈选人群包，按活动周期更新', 32, '45 GB', '每周', '王强', '增长分析部', '["营销"]'::jsonb, '2026-07-24 15:40'),
  ('ssa-006', 'api_risk_score', '风控评分 API', 'api', 'sensitive', 'applied', '风控域', 40, 1860, 4.5,
   '实时交易风控评分服务，需审批后接入', NULL, '-', '实时', '孙磊', '风控合规部', '["风控","API"]'::jsonb, '2026-07-26 22:10')
ON CONFLICT (id) DO NOTHING;

-- ── 运维监控（ops services / alerts）────────────────────────────────

CREATE TABLE IF NOT EXISTS ops_services (
  id text PRIMARY KEY,
  name text NOT NULL DEFAULT '',
  type text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'healthy',
  uptime text NOT NULL DEFAULT '',
  cpu text NOT NULL DEFAULT '',
  memory text NOT NULL DEFAULT '',
  qps integer NOT NULL DEFAULT 0,
  latency text NOT NULL DEFAULT '',
  instances integer NOT NULL DEFAULT 1,
  updated_at text NOT NULL DEFAULT ''
);

INSERT INTO ops_services (id, name, type, status, uptime, cpu, memory, qps, latency, instances, updated_at)
VALUES
  ('opsv-001', '数据服务网关', 'gateway', 'healthy', '99.98%', '38%', '52%', 2460, '32ms', 4, '2026-07-28 09:30'),
  ('opsv-002', '元数据服务', 'core', 'healthy', '99.95%', '24%', '41%', 380, '18ms', 2, '2026-07-28 09:30'),
  ('opsv-003', '调度引擎', 'core', 'warning', '99.80%', '76%', '68%', 120, '95ms', 3, '2026-07-28 09:30'),
  ('opsv-004', '质量检测服务', 'worker', 'healthy', '99.92%', '45%', '55%', 60, '210ms', 2, '2026-07-28 09:30'),
  ('opsv-005', '实时计算集群', 'compute', 'down', '98.60%', '0%', '0%', 0, '-', 6, '2026-07-28 09:12')
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS ops_alerts (
  id text PRIMARY KEY,
  level text NOT NULL DEFAULT 'info',
  title text NOT NULL DEFAULT '',
  message text NOT NULL DEFAULT '',
  service text NOT NULL DEFAULT '',
  resolved boolean NOT NULL DEFAULT false,
  created_at text NOT NULL DEFAULT '',
  resolved_at text NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_ops_alerts_resolved ON ops_alerts(resolved);

INSERT INTO ops_alerts (id, level, title, message, service, resolved, created_at, resolved_at)
VALUES
  ('opal-001', 'critical', '实时计算集群不可用', 'Flink JobManager 连续 3 次健康检查失败，作业已全部暂停', '实时计算集群', false, '2026-07-28 09:12', ''),
  ('opal-002', 'warning', '调度引擎 CPU 超阈值', 'CPU 使用率连续 10 分钟超过 75%，可能影响任务准点率', '调度引擎', false, '2026-07-28 08:47', ''),
  ('opal-003', 'warning', '数据服务网关限流触发', '用户画像查询 API 触发限流 32 次/小时', '数据服务网关', false, '2026-07-28 08:05', ''),
  ('opal-004', 'info', '质量检测任务延迟', '日检测批次完成时间较基线晚 12 分钟', '质量检测服务', true, '2026-07-27 07:20', '2026-07-27 08:10'),
  ('opal-005', 'critical', '元数据库连接池耗尽', '连接池占用 100% 持续 5 分钟，已自动扩容恢复', '元数据服务', true, '2026-07-26 14:33', '2026-07-26 14:52'),
  ('opal-006', 'info', '网关证书即将过期', 'TLS 证书将于 30 天后过期，请及时续期', '数据服务网关', true, '2026-07-25 10:00', '2026-07-25 11:30')
ON CONFLICT (id) DO NOTHING;
