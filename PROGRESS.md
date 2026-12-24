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

## Scoreboard History

| Slice | Runs | Completed | Lost Runs | Duplicates | Tokens Re-spent | Fenced Rejections | Faults Injected | Notes |
|---|---:|---:|---:|---:|---:|---:|---:|---|
| S0 | — | — | — | — | — | — | — | Walking skeleton; chaos scoreboard landed in S1 |
| S1 | 40 | 12 | **28** | 0 | 0 | 0 | 25 | Seed 42 (`chaos_smoke.json`): killed runs stay stuck `RUNNING` (no leases yet) |
| S2 | 40 | **40** | **0** | **68** | **42,000** | 0 | 40 | Seed 42: leases drive lost → 0; takeover restarts from step 1 (no replay yet) |
| S3 | 40 | **40** | **0** | **1** | **0** | 0 | 36 | Seed 42: replay drives re-spent tokens → 0; 1 crash-window duplicate remains (S5 target) |

## Next Up
- **S4 — Fencing End-to-End:** `SELECT ... FOR SHARE` atomic fenced writes (`D1`), `Fencing-Token` enforcement at `anchor-effects` (`D6`), `SIGSTOP`/`SIGCONT` zombie fault in chaos, looped claim-vs-stale-write race test (200 iters), and `zombie_worker_fenced` E2E.
