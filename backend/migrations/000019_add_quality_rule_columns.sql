-- Add missing columns to quality_rules table for backend compatibility
-- These columns are referenced by Go struct and queries but were missing from the initial schema

ALTER TABLE quality_rules ADD COLUMN IF NOT EXISTS code text NOT NULL DEFAULT '';
ALTER TABLE quality_rules ADD COLUMN IF NOT EXISTS owner text NOT NULL DEFAULT '';
ALTER TABLE quality_rules ADD COLUMN IF NOT EXISTS domain text NOT NULL DEFAULT '';
ALTER TABLE quality_rules ADD COLUMN IF NOT EXISTS last_run text NOT NULL DEFAULT '';
ALTER TABLE quality_rules ADD COLUMN IF NOT EXISTS pass_rate numeric NOT NULL DEFAULT 0;
ALTER TABLE quality_rules ADD COLUMN IF NOT EXISTS issue_count integer NOT NULL DEFAULT 0;
ALTER TABLE quality_rules ADD COLUMN IF NOT EXISTS bound_objects integer NOT NULL DEFAULT 0;
