DROP INDEX IF EXISTS idx_runs_expired_lease;

ALTER TABLE runs
  DROP COLUMN IF EXISTS attempt,
  DROP COLUMN IF EXISTS lease_expires_at,
  DROP COLUMN IF EXISTS lease_owner;
