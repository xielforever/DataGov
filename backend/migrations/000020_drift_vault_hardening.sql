-- Drift Vault Hardening (Wave 1: secret_ref at-rest encryption).
-- Does NOT encrypt existing data — encryption is applied on next credential write
-- by the Go backend when DATAGOV_CREDENTIAL_MASTER_KEY is configured.
-- enc: prefix detection in Go code prevents double-encryption.

ALTER TABLE data_source_credentials
  ADD COLUMN IF NOT EXISTS secret_ref_encrypted BOOLEAN NOT NULL DEFAULT false;

COMMENT ON COLUMN data_source_credentials.secret_ref_encrypted
  IS 'true when secret_ref is AES-256-GCM encrypted with enc: prefix';

-- Wave 2 prep: Token Broker audit trail columns (not yet populated).
ALTER TABLE data_source_credentials
  ADD COLUMN IF NOT EXISTS token_checksum TEXT;

ALTER TABLE data_source_credentials
  ADD COLUMN IF NOT EXISTS token_expires_at TIMESTAMPTZ;

COMMENT ON COLUMN data_source_credentials.token_checksum
  IS 'SHA-256 checksum of a short-lived drift vault token (Wave 2)';

COMMENT ON COLUMN data_source_credentials.token_expires_at
  IS 'Expiry time of a short-lived drift vault token (Wave 2)';
