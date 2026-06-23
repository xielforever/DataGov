-- ============================================================================
-- Migration: 000013_drift_load_balancing
-- Purpose:   Drift 联邦负载均衡游标状态（独立表，详见
--            docs/data_proxy/plan_drift_load_balancing.md）
--
-- LB 状态与 datasource_drift_bindings 解耦的好处：
--   1. binding 表频繁 CUD（注册/解绑/重注册）时不会触碰游标
--   2. 策略可独立变更（policy 字段记录当前用的策略名）
--   3. 单行单列的 UPDATE 不会与 binding 的写竞争
--
-- 游标推进语义：
--   Pick(ctx, dsID, bindings) → 读 cursor → reorder bindings 起点 = cursor
--   调用方 try 成功 → UPDATE cursor = (hitIdx + 1) % len(bindings)
--   失败不动游标（重试仍从同一 binding 起）
-- ============================================================================

CREATE TABLE IF NOT EXISTS datasource_drift_lb_state (
  datasource_id text PRIMARY KEY
                 REFERENCES data_sources(id) ON DELETE CASCADE,
  policy        text NOT NULL DEFAULT 'round_robin',  -- 实际生效的策略名
  cursor        int  NOT NULL DEFAULT 0,              -- 下次 Pick 的起始索引
  updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS datasource_drift_lb_state_updated_at_idx
  ON datasource_drift_lb_state (updated_at);

COMMENT ON TABLE datasource_drift_lb_state IS
  'Drift 联邦负载均衡游标状态：每个数据源一游标，跨进程重启可恢复';
COMMENT ON COLUMN datasource_drift_lb_state.cursor IS
  '下次 Pick 的起始索引（在 0..len(bindings)-1 范围）；成功 Pick 后 UPDATE 为 (prev + 1) % count';
