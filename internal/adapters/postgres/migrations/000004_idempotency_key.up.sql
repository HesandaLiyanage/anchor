ALTER TABLE runs
  ADD COLUMN IF NOT EXISTS idempotency_key TEXT;

CREATE UNIQUE INDEX IF NOT EXISTS idx_runs_idempotency_key
  ON runs (idempotency_key)
  WHERE idempotency_key IS NOT NULL AND idempotency_key <> '';
