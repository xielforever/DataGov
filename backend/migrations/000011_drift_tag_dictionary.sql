-- Drift 标签词表（受控词表）：预定义允许的标签键及每键的可选值。
-- 供 DriftIntegration 的标签输入与标签词表管理页使用。
-- drift_instances.tags 仍是开放 jsonb，词表是「建议域」而非硬约束（UI 层约束可选项）。
--
-- 结构照 CodeManage 的 code_sets + code_values 两层范式：
--   drift_tag_keys   = 标签键（env / region / cloud）
--   drift_tag_values = 每键的可选值（env 键下 dev / prd / stg）

-- 标签键
CREATE TABLE IF NOT EXISTS drift_tag_keys (
  id          text PRIMARY KEY,                  -- 键名本身作主键，如 env / region / cloud
  name        text NOT NULL,                     -- 展示名：环境 / 地域 / 云厂商
  description text NOT NULL DEFAULT '',
  sort_order  int NOT NULL DEFAULT 0,            -- 排序，数字越小越靠前
  deleted_at  timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);

-- 每键的可选值
CREATE TABLE IF NOT EXISTS drift_tag_values (
  id          text PRIMARY KEY,                  -- 形如 env:dev
  key_id      text NOT NULL REFERENCES drift_tag_keys(id),
  value       text NOT NULL,                     -- 如 dev
  label       text NOT NULL DEFAULT '',          -- 展示标签：开发 / 生产
  sort_order  int NOT NULL DEFAULT 0,
  deleted_at  timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);

-- 同一键下 value 唯一（未删除范围内）
CREATE UNIQUE INDEX IF NOT EXISTS drift_tag_values_key_value_uk
  ON drift_tag_values (key_id, value) WHERE deleted_at IS NULL;

COMMENT ON TABLE drift_tag_keys IS 'Drift 标签词表-键（受控词表，约束 UI 可选标签键）';
COMMENT ON TABLE drift_tag_values IS 'Drift 标签词表-值（每键的可选值，约束 UI 可选标签值）';
COMMENT ON COLUMN drift_tag_keys.id IS '键名本身，如 env / region / cloud，创建后即主键';

-- 种子数据：常用键值（ON CONFLICT DO NOTHING 保证可重复执行）
INSERT INTO drift_tag_keys (id, name, description, sort_order) VALUES
  ('env',    '环境',     '部署环境标识，用于按环境路由 Drift 实例', 1),
  ('region', '地域',     '部署地域，用于按地域路由', 2),
  ('cloud',  '云厂商',   '云厂商标识', 3)
ON CONFLICT (id) DO NOTHING;

INSERT INTO drift_tag_values (id, key_id, value, label, sort_order) VALUES
  ('env:dev',      'env',    'dev',      '开发',     1),
  ('env:stg',      'env',    'stg',      '预发',     2),
  ('env:prd',      'env',    'prd',      '生产',     3),
  ('region:cn',    'region', 'cn',       '国内',     1),
  ('region:overseas', 'region', 'overseas', '海外',  2),
  ('cloud:aliyun', 'cloud',  'aliyun',   '阿里云',   1),
  ('cloud:aws',    'cloud',  'aws',      'AWS',      2),
  ('cloud:tencent','cloud',  'tencent',  '腾讯云',   3)
ON CONFLICT (id) DO NOTHING;
