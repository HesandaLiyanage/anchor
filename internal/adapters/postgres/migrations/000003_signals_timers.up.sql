ALTER TABLE runs
  ADD COLUMN IF NOT EXISTS wake_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_runs_waiting_wake
  ON runs (wake_at)
  WHERE status = 'WAITING' AND wake_at IS NOT NULL;

CREATE TABLE IF NOT EXISTS signals (
  run_id TEXT NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  payload JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (run_id, name)
);
