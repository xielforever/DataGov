-- Vault (mini-vault) 凭证集成：数据库不再持久化明文密码，改存 secret_ref。
-- 详见 docs/data_proxy/CONTRACT.md。

-- 凭证存储类型：plaintext(遗留/开发) / vault
ALTER TABLE data_source_credentials
  ADD COLUMN IF NOT EXISTS credential_type VARCHAR(32) NOT NULL DEFAULT 'plaintext';

-- Vault secret_ref 引用，格式: vault:secret/data/datagov/{dsID}#password
ALTER TABLE data_source_credentials
  ADD COLUMN IF NOT EXISTS secret_ref VARCHAR(512);

-- 使用 Vault 时 password_ciphertext 为 NULL（密码只在 mini-vault 中）
ALTER TABLE data_source_credentials
  ALTER COLUMN password_ciphertext DROP NOT NULL;

COMMENT ON COLUMN data_source_credentials.credential_type
  IS '凭证存储类型: plaintext(遗留/开发), vault';
COMMENT ON COLUMN data_source_credentials.secret_ref
  IS 'mini-vault secret 引用, 例如 vault:secret/data/datagov/ds-sample-postgresql#password';
