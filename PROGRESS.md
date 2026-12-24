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

## Scoreboard History

| Slice | Runs | Duplicates | Lost Runs | Tokens Re-spent | Fenced Rejections | Notes |
|---|---|---|---|---|---|---|
| S0 | — | — | — | — | — | Walking skeleton; chaos scoreboard lands in S1 |

## Next Up
- **S1 — Thin Chaos Loop / Scoreboard:** `cmd/anchor-chaos` supervisor spawning real workers with seeded `SIGKILL` faults, metrics collector, report output, and `make scoreboard`.
