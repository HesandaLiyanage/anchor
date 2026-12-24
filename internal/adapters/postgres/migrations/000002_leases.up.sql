ALTER TABLE runs
  ADD COLUMN IF NOT EXISTS lease_owner TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS lease_expires_at TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS attempt INT NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_runs_expired_lease
  ON runs (lease_expires_at)
  WHERE status = 'RUNNING';
