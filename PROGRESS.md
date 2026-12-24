# Anchor Build Progress (`main` branch)

## Completed Slices

### S0 — Walking Skeleton
- **Status:** Complete
- **What landed:**
  - Go module, `Makefile`, `.golangci.yml` with `depguard` architectural boundary enforcement, GitHub Actions CI (`lint`, `unit`, `e2e`), `docker-compose.yml`, and `docs/hld.md`.
  - Typed `internal/config` with single defaults source (`Default()`), YAML + `ANCHOR_*` env loading, and validation.
  - Pure `internal/domain` types + lifecycle state machine and `internal/ports` interfaces.
  - Real `internal/adapters/postgres` (`pgx/v5`, embedded `golang-migrate` SQL migrations, `runs` + `journal_entries`, `SKIP LOCKED` claim).
  - Separate simulated services (`anchor-fakellm` with fixture-driven responses + re-spent token ledger; `anchor-effects` with ground-truth duplicate/fencing ledger) + `api/toolproto/v1` headers.
  - Real HTTP adapters (`internal/adapters/llmhttp`, `internal/adapters/toolhttp`).
  - Public root SDK (`anchor.go`, `steps.go`, `errors.go`), `internal/engine`, `internal/worker`, and `examples/provision` (4-step flow using only the public SDK).
  - Public wire contracts (`api/v1`), Go `client/`, `internal/service`, `internal/transport/http` with dedicated DTO↔domain mapper, and `anchor-server` / `anchor-worker` binaries.
  - Real multi-process E2E harness (`test/e2e`) + `TestHappyPathEndToEnd` passing against real Postgres + all 4 binaries via `client/`.

### S1 — Thin Chaos Loop / Scoreboard
- **Status:** Complete
- **What landed:**
  - `ChaosConfig` in `internal/config` + `configs/chaos-smoke.yaml` + configurable `SimConfig.EffectsDelay`.
  - `internal/chaos`: deterministic seeded `Schedule` (`SIGKILL`), real OS process `Supervisor` (`os/exec` + respawn), `Runner`/collector reading `anchor-fakellm` and `anchor-effects` stats, and `Report` formatter/JSON writer.
  - `cmd/anchor-chaos` binary and `make scoreboard` target.
  - `test/e2e/chaos_smoke_test.go` running real `anchor-chaos` + `anchor-worker` processes against real Postgres; verified 25 `SIGKILL`s landed mid-run and exposed **28/40 lost runs** prior to lease takeover.

### S2 — Leases, Heartbeat, Expiry Takeover & Graceful Drain
- **Status:** Complete
- **What landed:**
  - Migration `000002_leases`: `lease_owner`, `lease_expires_at`, `attempt` + partial index `idx_runs_expired_lease`.
  - DB-clock `SKIP LOCKED` expiry-aware `ClaimRuns` (`D2`), `HeartbeatLease`, and `ReleaseLease` (`D12`) in `internal/adapters/postgres`.
  - Per-run worker heartbeat loop cancelling execution context on `ErrFenced` (`D7`) and graceful `SIGTERM` drain releasing unfinished leases (`internal/worker/heartbeat.go`, `drain.go`, `pool.go`).
  - Integration tests (`lease_test.go`, `pool_test.go`) and E2E crash-takeover scenario (`worker_crash_test.go`).

### S3 — Journal Replay & Determinism
- **Status:** Complete
- **What landed:**
  - `internal/engine/hashing.go`: canonical JSON encoding + SHA-256 `RequestHash` (+ `FuzzCanonicalJSON` passing 287k+ execs).
  - `internal/engine/replay.go`: `ReplayCursor` loaded in one query (`D8`), returning cached step outputs and transitioning to `NEEDS_ATTENTION` on `ErrNonDeterminism` (`D3`).
  - `determinism.go`: public `anchor.Now` and `anchor.Random` durable steps (`D10`).
  - `agent_version` claim filtering (`D11`) in `ClaimRuns` + `Registry.RegisteredKeys`.
  - E2E crash takeover now asserts `0` re-spent LLM tokens on recovery.

### S4 — Fencing End-to-End
- **Status:** Complete
- **What landed:**
  - `internal/adapters/postgres/fence.go`: atomic `SELECT fencing_token FROM runs WHERE id = $1 FOR SHARE` + token verification + write inside one tx (`D1`), plus fenced `CompleteRun`/`FailRun`/`MarkNeedsAttention`.
  - `fence_test.go`: 200-iteration concurrent `ClaimRuns` vs stale `AppendJournalEntry` race test (`fenced=199, pre_claim=1`, 0 stale commits).
  - `internal/sim/effects/fencing.go`: monotonic `FenceGuard` per `run_id` (`D6`), returning HTTP 412 + incrementing `fenced_rejections`, toggleable via `ANCHOR_SIM_ENFORCE_FENCING`.
  - `internal/chaos`: `SIGSTOP`/`SIGCONT` zombie freeze faults (`freeze_duration > lease_ttl`).
  - `test/e2e/zombie_worker_test.go`: freezes worker 1 with `SIGSTOP`, lets worker 2 take over and complete, wakes worker 1 with `SIGCONT`, and verifies 0 stale effects after wakeup.

### S5 — Intent → Call → Result Protocol & Crash Recovery
- **Status:** Complete
- **What landed:**
  - `internal/sim/effects`: `GET /v1/tools/{tool}/effects/{key}` query endpoint, native `idempotent` dedup (`queryable`/`unsafe` intentionally do NOT dedup on POST so Anchor's protocol is genuinely tested), and seeded `LostResponseRate` fault injection.
  - `internal/adapters/toolhttp`: `Query(ctx, toolName, idempotencyKey)` method.
  - `internal/engine/sideeffect.go`, `retry.go`: two-phase `INTENT → CALL → RESULT` protocol, full `D5` recovery decision table (`Queryable` → Query first; `Idempotent` → re-call same key; `Unsafe` → `NEEDS_ATTENTION`), bounded backoff+jitter retry policy, and `ports.Failpoints`.
  - `internal/engine/failpoint_test.go`: 12-case deterministic failpoint matrix (4 crash boundaries × 3 tool modes) all green with 0 duplicates.
  - E2E (`chaos_smoke_test.go`, `zombie_worker_test.go`): hard assertions `RunsLost == 0` and `DuplicateEffects == 0` under `SIGKILL` + `SIGSTOP/CONT` + 15% lost responses.

### S6 — Durable Timers & Approval Signals
- **Status:** Complete
- **What landed:**
  - Migration `000003_signals_timers`: `runs.wake_at` + partial index `idx_runs_waiting_wake` + `signals(run_id, name)` table.
  - Wake-aware `SKIP LOCKED` claim (`D2`) picking up due `WAITING` timers without a separate sweeper, fenced `SuspendRun`, and atomic `DeliverSignal` (`D9`, duplicate POST is a no-op).
  - Sentinel-panic suspension (`D4`) in `internal/engine/suspend.go` + user panic capture as `FAILED` + public SDK `anchor.AwaitSignal[T]` and `anchor.Sleep`.
  - `POST /v1/runs/{id}/signals/{name}` endpoint + `client.DeliverSignal` + `provision-approval@v1` agent.
  - E2E: `TestApprovalAfterWorkerCrashAndDuplicateSignal` (0 duplicates, 0 re-spent tokens) and `TestApprovalSignalTimeoutWakesViaDBTimer`.

### S7 — Production Hardening
- **Status:** Complete
- **What landed:**
  - Migration `000004_idempotency_key`: unique partial index on `runs.idempotency_key` so duplicate `POST /v1/runs` with the same `Idempotency-Key` header returns the existing run.
  - Cursor pagination (`?after_seq=&limit=`, `next_cursor`) on `GET /v1/runs/{id}/journal`.
  - HTTP middleware: `X-Request-ID`, `http.MaxBytesReader` body size limits, constant-time Bearer token auth (`ANCHOR_SERVER_AUTH_TOKEN`), and Prometheus `/metrics` (`internal/observability/metrics.go`).
  - `/readyz` readiness probe checking PostgreSQL connectivity.
  - Multi-stage distroless `Dockerfile`, full-stack `docker-compose.yml`, and `govulncheck` CI job.
  - E2E (`hardening_test.go`): verifies 401 auth rejection, idempotent run creation, journal cursor pagination, `/readyz`, and `/metrics`.

### S8 — Full Chaos & Fair Baselines (`D14`)
- **Status:** Complete
- **What landed:**
  - `internal/engine/policy.go`: `ExecutionPolicy{Replay, Intent, DBFence, ResourceFence}` supporting all 4 ablation modes (`naive`, `checkpoint`, `anchor-unfenced`, `anchor`) via the exact same binary and `--mode` / `ANCHOR_WORKER_MODE`.
  - `internal/chaos`: recovery latency `p50`/`p99`, throughput (`runs/s`), `schedule.json` writer, and `FormatMarkdownTable`.
  - `configs/chaos-5k.yaml`: reproducible config for the final 5,000-run evaluation.
  - `test/e2e/baselines_test.go`: 4-mode ablation E2E passing under identical seeded faults (`naive`: 57 dups / 21,000 re-spent tokens; `checkpoint`: 21 dups / 0 re-spent; `anchor`: **0 dups / 0 lost / 0 re-spent**).

### S9 — Go Benchmarks
- **Status:** Complete
- **What landed:**
  - `internal/engine/bench_test.go`: `BenchmarkCanonicalJSON`, `BenchmarkRequestHash`, `BenchmarkReplay` (10 / 100 / 1000 steps).
  - `internal/adapters/postgres/bench_test.go`: `BenchmarkFencedAppend` (`FOR SHARE` tx), `BenchmarkClaimRuns` (`SKIP LOCKED`).
  - Measured on Apple M2 (`results/benchmarks.md`): 10-step replay **41.2 µs**, 100-step **411.5 µs**, 1,000-step **4.20 ms**; fenced append **597 µs**; `SKIP LOCKED` claim **387 µs**.

### S10 — 5,000-Run Evaluation & Ship
- **Status:** Complete
- **What landed:**
  - `.github/workflows/chaos-eval.yml` + `scripts/run-chaos-eval.sh`: reproducible 5,000-run × 4-mode chaos evaluation on GitHub Actions (`ubuntu-latest`, AMD EPYC 7763 4 vCPUs, PostgreSQL 16).
  - Run [#51587848922](https://github.com/HesandaLiyanage/anchor/actions/runs/51587848922) completed with **0 duplicates** and **0 lost runs** across 5,000 `anchor` runs (14,873 unique effects, 1,323 recovered runs, 254 faults) vs **1,418 duplicates (9.78%)** in `naive` and **1,155 duplicates (7.84%)** in `checkpoint`.
  - Committed raw JSON artifacts (`results/raw/`), `results/chaos.md`, `docs/interview-qa.md`, and final `README.md`.

## Scoreboard History

| Slice | Runs | Completed | Lost Runs | Duplicates | Tokens Re-spent | Fenced Rejections | Faults Injected | Notes |
|---|---:|---:|---:|---:|---:|---:|---:|---|
| S0 | — | — | — | — | — | — | — | Walking skeleton; chaos scoreboard landed in S1 |
| S1 | 40 | 12 | **28** | 0 | 0 | 0 | 25 | Seed 42 (`SIGKILL` only): killed runs stay stuck `RUNNING` (no leases yet) |
| S2 | 40 | **40** | **0** | **68** | **42,000** | 0 | 40 | Seed 42 (`SIGKILL` only): leases drive lost → 0; takeover restarts from step 1 |
| S3 | 40 | **40** | **0** | **1** | **0** | 0 | 36 | Seed 42 (`SIGKILL` only): replay drives re-spent tokens → 0; 1 crash-window dup |
| S4 | 40 | **40** | **0** | **21** | **0** | 0 | 40 | Seed 42 (`SIGKILL` + `SIGSTOP/CONT`): zombies fenced; 21 in-flight crash-window dups |
| S5 | 40 | **40** | **0** | **0** | **0** | 0 | 40 | Seed 42 (`SIGKILL` + `SIGSTOP/CONT` + 15% lost-response): **0 duplicates**, **0 lost**, **0 re-spent tokens** |
| S10 | **5,000** | **4,919** | **0** | **0** | 50,000* | 0 | **254** | GitHub Actions (`ubuntu-latest`, seed 42): **0 duplicates** across 14,873 effects vs 1,418 (`naive`) & 1,155 (`checkpoint`) |

## Status
All 10 slices (**S0–S10**) are complete on `main`. Ready for CV publication and collaborative hand-rebuild on a separate branch!
