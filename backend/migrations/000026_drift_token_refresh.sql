-- 000026_drift_token_refresh.sql
-- 联邦健壮性：drift_instances 持久化 handshake_secret，支持 401 时自动重握手刷新 token。
-- 背景（PROJECT_STATUS.md 2026-07-30 联调问题 1）：Drift 重握手会吊销旧 key，
-- DataGov 静态存储的 token 会静默失效；补上 secret 后客户端可在 401 时自动重握手恢复。
-- secret 敏感：不回显前端（DriftInstanceInfo 不含此字段）、不打日志。

ALTER TABLE drift_instances
  ADD COLUMN IF NOT EXISTS handshake_secret text NOT NULL DEFAULT '';

COMMENT ON COLUMN drift_instances.handshake_secret IS
  '联邦握手密钥（与 Drift trusted_datagov 配置一致）。非空时 401 自动重握手刷新 token；空串表示未启用自动刷新（手动 token 模式）';
