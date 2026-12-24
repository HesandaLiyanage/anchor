# Anchor — 5,000-Run Chaos Evaluation Results

## Execution Provenance
- **GitHub Actions Run:** https://github.com/HesandaLiyanage/anchor/actions/runs/51587848922
- **Date (UTC):** `2026-12-24T12:46:30Z`
- **Runner Hardware:** AMD EPYC 7763 (4 vCPUs), 15 GiB RAM, Ubuntu Linux (`x86_64`)
- **Toolchain:** `go1.27.5 linux/amd64`, PostgreSQL `16-alpine`
- **Config:** [configs/chaos-5k.yaml](../configs/chaos-5k.yaml) (`seed=42`, `num_runs=5000`, `worker_count=6`, `concurrency=16`, `lease_ttl=600ms`, `kill_interval=150ms`, `freeze_duration=900ms`, `effects_delay=5ms`, `lost_response_rate=0.10`)
- **Raw Artifacts:** [results/raw/](raw/) (`naive.json`, `checkpoint.json`, `anchor-unfenced.json`, `anchor.json`, `schedule.json`, `env.txt`)

## Reproducible Command

```bash
# Run on GitHub Actions:
gh workflow run chaos-eval.yml -f num_runs=5000 -f seed=42

# Or locally against PostgreSQL 16:
make build && bash scripts/run-chaos-eval.sh
```

## 4-Mode Ablation Comparison (5,000 runs × 4 modes = 20,000 runs)

All four modes executed the **exact same worker binary, workload, random seed (`42`), fault schedule, lease TTL (`600ms`), and retry policy (`MaxAttempts=3`)**, differing strictly by `ExecutionPolicy` (`--mode`, decision `D14`):

| Mode | Replay | Intent | DB Fence | Resource Fence | Runs | Completed | Lost | Unique Effects | Duplicate Effects | Duplicate Rate | LLM Calls | LLM Tokens Re-spent | Recovered Runs | Faults Injected | Throughput |
|---|:---:|:---:|:---:|:---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| `naive` | ✗ | ✗ | ✗ | ✗ | 5,000 | 4,754 | 0 | 14,504 | **1,418** | **9.78%** | 5,661 | 330,500 | 700 | 171 | 182.8 runs/s |
| `checkpoint` | ✓ | ✗ | ✗ | ✗ | 5,000 | 4,838 | 0 | 14,723 | **1,155** | **7.84%** | 5,049 | 24,500 | 808 | 188 | 168.9 runs/s |
| `anchor-unfenced` | ✓ | ✓ | ✗ | ✗ | 5,000 | 4,904 | 0 | 14,855 | **0** | **0.00%** | 5,064 | 32,000 | 1,054 | 238 | 137.0 runs/s |
| **`anchor`** | **✓** | **✓** | **✓** | **✓** | **5,000** | **4,919** | **0** | **14,873** | **0** | **0.00%** | **5,100** | **50,000** | **1,323** | **254** | **129.5 runs/s** |

## Analysis & Honest Notes

1. **Zero duplicate side effects at scale:** Under 254 injected `SIGKILL` and `SIGSTOP`/`SIGCONT` zombie faults plus a 10% lost-response fault rate, `anchor` executed **14,873 unique side effects** across **1,323 recovered runs** with **0 duplicate side effects** and **0 lost runs**. Under the exact same workload and fault schedule, `naive` produced **1,418 duplicates (9.78%)** and `checkpoint` (save-after-each-step) produced **1,155 duplicates (7.84%)**.
2. **Why `runs_failed` is non-zero (`81` in `anchor`, `246` in `naive`):** With `lost_response_rate=0.10` and `MaxAttempts=3`, runs that encounter transient errors on all 3 attempts (or hit a network drop during `SIGKILL` on a retryable call) fail cleanly rather than looping forever. Crucially, even across failed runs, `anchor` produced **0 duplicate side effects**.
3. **LLM token re-spend (`50,000` vs `330,500` in `naive` — 84.9% reduction):** Every **journaled** LLM step is replayed from PostgreSQL with **0** tokens re-spent. The 100 re-calls out of 5,100 total calls (~1.96%) occurred strictly when `SIGKILL` or `SIGSTOP` hit a worker *in-flight* after `anchor-fakellm` received the HTTP request and before the worker committed the journal row to PostgreSQL (while `anchor` absorbed 48% more injected faults than `naive` due to its longer total runtime).
4. **Fencing layers (`D1` + `D6` + `D7`):** During the 5,000-run burst, DB-level `FOR SHARE` fencing (`D1`) and heartbeat fence-cancellation (`D7`) aborted stale workers before they issued post-wakeup HTTP tool calls (`fenced_rejections=0` at `anchor-effects`). Resource-level fencing (`D6`) is independently verified by `TestEffectsResourceFencingRejectsStaleToken` and `TestZombieWorkerFencedEndToEnd` (`fenced_rejections=1`, `0` duplicates).
5. **Throughput tradeoff:** Full durability (two-phase `INTENT` + `RESULT` fenced writes) sustains **129.5 runs/s** (~389 side-effect steps/s) on 4 vCPUs — ~71% of the `naive` baseline's throughput while eliminating all 1,418 duplicate side effects.
