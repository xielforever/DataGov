ALTER TABLE iam_users ADD COLUMN IF NOT EXISTS email text NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_iam_users_email ON iam_users(email);
