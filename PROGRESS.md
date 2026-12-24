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

## Scoreboard History

| Slice | Runs | Completed | Lost Runs | Duplicates | Tokens Re-spent | Fenced Rejections | Faults Injected | Notes |
|---|---:|---:|---:|---:|---:|---:|---:|---|
| S0 | — | — | — | — | — | — | — | Walking skeleton; chaos scoreboard landed in S1 |
| S1 | 40 | 12 | **28** | 0 | 0 | 0 | 25 | Seed 42 (`chaos_smoke.json`): killed runs stay stuck `RUNNING` (no leases yet) |

## Next Up
- **S2 — Leases, Heartbeat, Takeover & Graceful Drain:** DB-clock lease expiry (`D2`), heartbeat loop, expired-lease takeover (`lost → 0`), and `SIGTERM` drain with immediate lease release (`D12`).
