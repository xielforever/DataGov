-- Drift 联邦架构：Drift 实例注册表 + 数据源↔Drift 实例绑定。
-- 详见 docs/data_proxy/plan_drift_federation.md。
--
-- Drift 按环境/地域独立部署（dev/prd/国内云/国外云），每实例独立存储，
-- 管其本地可达数据库。DataGov 作为唯一控制面，持有全量数据源元数据 +
-- Drift 实例注册表，按 tags 路由。同一数据源可绑定多个 Drift 实例（冗余 + 负载均衡）。

-- Drift 实例注册表
CREATE TABLE IF NOT EXISTS drift_instances (
  id             text PRIMARY KEY,                  -- 如 drift-dev-cn1
  name           text NOT NULL,                     -- 展示名：dev-Drift / 国内云-Drift
  endpoint       text NOT NULL,                     -- API 地址，如 http://10.40.64.10:8090
  token          text NOT NULL DEFAULT '',          -- 该实例 Bearer token（drift_<base64>），每实例独立
  tags           jsonb NOT NULL DEFAULT '{}'::jsonb,-- 开放标签键值对：{"env":"dev","region":"cn","cloud":"aliyun"}
  status         text NOT NULL DEFAULT 'unknown',   -- up / down / unknown（探活缓存）
  last_check_at  timestamptz,                       -- 最近探活时间
  last_check_msg text NOT NULL DEFAULT '',          -- 探活信息/错误
  description    text NOT NULL DEFAULT '',
  deleted_at     timestamptz,
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now()
);

-- endpoint 唯一（未删除范围内）
CREATE UNIQUE INDEX IF NOT EXISTS drift_instances_endpoint_uk
  ON drift_instances (endpoint) WHERE deleted_at IS NULL;

-- tags GIN 索引，支持按 tag 键值高效过滤（如查所有 env=dev 的实例）
CREATE INDEX IF NOT EXISTS drift_instances_tags_gin
  ON drift_instances USING gin (tags);

COMMENT ON TABLE drift_instances IS 'Drift 数据面实例注册表（联邦：每环境/地域独立部署）';
COMMENT ON COLUMN drift_instances.tags IS '开放标签，如 {"env":"dev","region":"cn","cloud":"aliyun"}，用于路由';
COMMENT ON COLUMN drift_instances.token IS '该实例的 Bearer token，联邦下每实例独立签发';

-- 数据源 ↔ Drift 实例绑定（多对多：一个数据源可绑定多个 Drift 实例做冗余/负载均衡）
CREATE TABLE IF NOT EXISTS datasource_drift_bindings (
  datasource_id     text NOT NULL REFERENCES data_sources(id) ON DELETE CASCADE,
  drift_instance_id text NOT NULL REFERENCES drift_instances(id),
  conn_name         text NOT NULL,                       -- 该实例内的连接名（datagov_<dsID>）
  secret_ref        text,                                -- 共享中心 vault 的 secret_ref（全局）
  register_status   text NOT NULL DEFAULT 'pending',     -- pending / registered / failed
  register_message  text NOT NULL DEFAULT '',            -- 注册结果/错误说明
  registered_at     timestamptz,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (datasource_id, drift_instance_id)
);

COMMENT ON TABLE datasource_drift_bindings IS '数据源与 Drift 实例的绑定（多对多：冗余 + 负载均衡）';
COMMENT ON COLUMN datasource_drift_bindings.register_status IS '注册状态: pending/registered/failed（best-effort，单实例失败不阻断其他）';
