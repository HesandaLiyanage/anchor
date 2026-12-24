#!/usr/bin/env bash
set -euo pipefail

NUM_RUNS="${NUM_RUNS:-5000}"
SEED="${SEED:-42}"
OUT_DIR="${OUT_DIR:-results/raw}"
DSN="${ANCHOR_DB_DSN:-postgres://anchor:anchor_dev_password@127.0.0.1:5432/anchor?sslmode=disable}"

mkdir -p "$OUT_DIR"

{
  echo "Date: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "Go: $(go version)"
  echo "OS: $(uname -a)"
  if command -v nproc >/dev/null 2>&1; then
    echo "CPUs: $(nproc)"
  fi
  if command -v lscpu >/dev/null 2>&1; then
    lscpu | grep -E 'Model name|CPU\(s\):' || true
  fi
  if command -v free >/dev/null 2>&1; then
    free -h || true
  fi
} > "${OUT_DIR}/env.txt"

wait_ready() {
  local url="$1"
  for _ in $(seq 1 100); do
    if curl -fsS "$url" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.1
  done
  echo "Service at $url failed to become ready" >&2
  return 1
}

export ANCHOR_DB_DSN="$DSN"
export ANCHOR_CHAOS_NUM_RUNS="$NUM_RUNS"
export ANCHOR_CHAOS_SEED="$SEED"

for mode in naive checkpoint anchor-unfenced anchor; do
  echo "=========================================="
  echo "Running chaos evaluation: mode=${mode} runs=${NUM_RUNS} seed=${SEED}"
  echo "=========================================="

  if [ "$mode" = "anchor" ]; then
    export ANCHOR_SIM_ENFORCE_FENCING="true"
  else
    export ANCHOR_SIM_ENFORCE_FENCING="false"
  fi

  ./bin/anchor-fakellm -config configs/chaos-5k.yaml >/tmp/fakellm.log 2>&1 &
  LLM_PID=$!
  ./bin/anchor-effects -config configs/chaos-5k.yaml >/tmp/effects.log 2>&1 &
  FX_PID=$!
  ./bin/anchor-server -config configs/chaos-5k.yaml >/tmp/server.log 2>&1 &
  SRV_PID=$!

  cleanup_procs() {
    kill "$SRV_PID" "$FX_PID" "$LLM_PID" 2>/dev/null || true
    wait "$SRV_PID" "$FX_PID" "$LLM_PID" 2>/dev/null || true
  }
  trap cleanup_procs EXIT

  wait_ready "http://127.0.0.1:8081/healthz"
  wait_ready "http://127.0.0.1:8082/healthz"
  wait_ready "http://127.0.0.1:8080/healthz"

  # Truncate tables between modes so every mode starts on an identical clean database.
  psql "$DSN" -v ON_ERROR_STOP=1 -c "TRUNCATE TABLE signals, journal_entries, runs;" >/dev/null

  ./bin/anchor-chaos \
    -config configs/chaos-5k.yaml \
    -mode "$mode" \
    -output "${OUT_DIR}/${mode}.json" \
    -schedule "${OUT_DIR}/schedule.json"

  cleanup_procs
  trap - EXIT
done

# Hard gate: Anchor mode MUST have 0 duplicate effects and 0 lost runs.
ANCHOR_DUPS=$(jq -r '.duplicate_effects' "${OUT_DIR}/anchor.json")
ANCHOR_LOST=$(jq -r '.runs_lost' "${OUT_DIR}/anchor.json")
echo "Anchor verification: duplicate_effects=${ANCHOR_DUPS} runs_lost=${ANCHOR_LOST}"
if [ "$ANCHOR_DUPS" -ne 0 ] || [ "$ANCHOR_LOST" -ne 0 ]; then
  echo "FAIL: Anchor mode violated 0-duplicate / 0-lost invariant!" >&2
  exit 1
fi
