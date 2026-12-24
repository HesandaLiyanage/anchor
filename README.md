# Anchor

**A durable execution runtime for AI agents in Go.**

Anchor keeps multi-step, side-effecting AI agents running safely across worker crashes (`SIGKILL`), process freezes (`SIGSTOP`/`SIGCONT`), and database disruptions — without losing runs, without re-spending LLM tokens on recovery, and without executing external side effects twice.

---

## Why Anchor?

Most AI agents run inside a single in-memory process. When a worker crashes mid-workflow (e.g., `plan → price → await human approval → deploy infrastructure → send email`):

1. **Restarting from scratch** re-invokes the LLM (wasting tokens and producing non-deterministic plans) and risks repeating side effects.
2. **Checkpointing after each step** still duplicates side effects whenever a crash occurs *after* the external API succeeds and *before* the checkpoint commits.
3. **Frozen ("zombie") workers** wake up after a GC pause or network stall, unaware that another worker has already taken over the run, and issue duplicate writes or tool calls.

Anchor solves these with an append-only **PostgreSQL journal**, **deterministic replay** with request-hash verification, a two-phase **intent → call → result** side-effect protocol, and **monotonic fencing tokens** enforced both in PostgreSQL transactions and at external tool boundaries.

---

## Guarantees & Non-Guarantees

- **Guarantee (Effectively-Once):** For tools declared `Queryable` or `Idempotent` by deterministic idempotency key (`run_id:seq:step_name`), Anchor provides **effectively-once** side-effect execution under worker crashes, zombie freezes, and database faults.
- **Zero wasted LLM tokens on recovery:** Completed LLM steps are replayed from the journal without re-calling the model.
- **Explicit safety for unsafe tools (Not "Exactly-Once"):** Anchor never claims "exactly-once" for arbitrary non-idempotent APIs. If a worker crashes with an unresolved intent on an `Unsafe` tool, Anchor refuses to guess or auto-retry and transitions the run to `NEEDS_ATTENTION`.
- **Non-determinism detection:** If agent code or step inputs diverge during replay, Anchor detects the SHA-256 request-hash mismatch and transitions the run to `NEEDS_ATTENTION`.

---

## Architecture

Anchor follows a strict hexagonal (ports-and-adapters) architecture with **one data flow** enforced in CI via `golangci-lint` (`depguard`):

```mermaid
flowchart LR
  C["Caller / client pkg"] -->|"api/v1 DTO"| HTTP["internal/transport/http"]
  HTTP -->|"domain"| SVC["internal/service"]
  SVC --> PG[("adapters/postgres (pgx/v5)")]
  W["internal/worker"] -->|"SKIP LOCKED claim"| PG
  W --> ENG["internal/engine"]
  ENG -->|"ports.LLM"| LLM["adapters/llmhttp"] -->|"HTTP"| FL["anchor-fakellm / LLM API"]
  ENG -->|"ports.ToolInvoker"| TOOL["adapters/toolhttp"] -->|"HTTP + toolproto/v1"| FX["anchor-effects / Tool API"]
  ENG -->|"ports.JournalStore"| PG
```

### Repository Layout

| Path | Visibility | Responsibility |
|---|---|---|
| `anchor.go`, `steps.go`, `errors.go` | **Public SDK** | Durable `Context`, generic `LLM[T]` / `Tool[In, Out]` steps, `TypedAgent` |
| `api/v1/` | **Public wire contract** | Incoming REST DTOs (`CreateRunRequest`, `RunView`, `JournalEntryView`, `ErrorResponse`) |
| `api/toolproto/v1/` | **Public wire contract** | Outgoing tool HTTP headers (`Idempotency-Key`, `X-Anchor-Fencing-Token`, etc.) |
| `client/` | **Public Go client** | Typed HTTP client for `/v1` endpoints |
| `internal/config/` | Sealed | Typed config, single `Default()` source, YAML + `ANCHOR_*` env loading & validation |
| `internal/domain/` | Sealed | Pure domain models, run lifecycle state machine, sentinel errors (zero I/O) |
| `internal/ports/` | Sealed | Interfaces owned by the core (`RunStore`, `JournalStore`, `Claimer`, `LLM`, `ToolInvoker`) |
| `internal/service/` | Sealed | Application use cases called by HTTP transport |
| `internal/engine/` | Sealed | Agent registry, durable `StepContext`, replay, side-effect protocol, execution policies |
| `internal/worker/` | Sealed | `SKIP LOCKED` polling pool, lease heartbeats, graceful drain |
| `internal/transport/http/` | Sealed | `/v1` HTTP handlers and isolated DTO ↔ domain mapper |
| `internal/adapters/` | Sealed | Real network adapters (`postgres`, `llmhttp`, `toolhttp`, `sysclock`) |
| `internal/sim/` | Sealed | Standalone simulated services (`fakellm` token ledger, `effects` ground-truth ledger) |
| `cmd/` | Composition roots | `anchor-server`, `anchor-worker`, `anchor-fakellm`, `anchor-effects` |
| `examples/provision/` | Example | Provisr-style infrastructure provisioning agent using only the public SDK |
| `test/e2e/` | E2E suite | Multi-process harness launching real binaries + `testcontainers` Postgres via `client/` |

See [docs/hld.md](docs/hld.md) for the full High-Level Design and design decisions (`D1`–`D14`).

---

## Agent Example

Agents are written as normal Go functions using the public `anchor` SDK:

```go
func Agent(ctx anchor.Context, req Request) (Result, error) {
    plan, err := anchor.LLM[Plan](ctx, "plan", prompt)
    if err != nil {
        return Result{}, err
    }

    price, err := anchor.Tool(ctx, "price", CostTool, plan)
    if err != nil {
        return Result{}, err
    }

    dep, err := anchor.Tool(ctx, "deploy", DeployTool, plan)
    if err != nil {
        return Result{}, err
    }

    email, err := anchor.Tool(ctx, "email", EmailTool, EmailNotice{
        To:         req.OwnerEmail,
        Deployment: dep.IdempotencyKey,
    })
    if err != nil {
        return Result{}, err
    }

    return Result{Plan: plan, PriceKey: price.IdempotencyKey, DeployKey: dep.IdempotencyKey, EmailKey: email.IdempotencyKey, DeployDone: dep.Status == "applied"}, nil
}
```

---

## Quickstart

### Prerequisites
- Go 1.26+
- Docker (for PostgreSQL 16 and `testcontainers-go` integration/E2E tests)
- `golangci-lint` v2 (optional, for local lint checks)

### Build & Run Tests

```bash
# Build all binaries into ./bin
make build

# Run static analysis & architectural boundary checks
make vet
make lint

# Run unit + Postgres integration tests with race detector
make test-unit

# Run full multi-process E2E suite (real binaries + Postgres container)
make test-e2e
```

### Run Locally

```bash
# 1. Start PostgreSQL 16
make compose-up

# 2. Start simulated external services, API server, and a worker
./bin/anchor-fakellm -config configs/default.yaml
./bin/anchor-effects -config configs/default.yaml
./bin/anchor-server  -config configs/default.yaml
./bin/anchor-worker  -config configs/default.yaml

# 3. Enqueue a provision run
curl -s -X POST http://localhost:8080/v1/runs \
  -H 'Content-Type: application/json' \
  -d '{"agent_name":"provision","agent_version":"v1","input":{"team":"platform","environment":"staging","owner_email":"ops@example.com"}}'
```

---

## Chaos Evaluation & Benchmarks

All comparison modes (`naive`, `checkpoint`, `anchor-unfenced`, `anchor`) execute the **exact same worker binary, workload, random seed, fault schedule, lease TTL, and retry policy**, differing only by `--mode` (`ExecutionPolicy`).

> **Note:** Numbers below are strictly populated from committed reproducible runs (no estimates or synthetic values). See [PROGRESS.md](PROGRESS.md) for current slice status.

| Mode | Runs | Duplicate Effects | Lost Runs | Tokens Re-spent | Fenced Rejections | Recovery p99 |
|---|---:|---:|---:|---:|---:|---:|
| `naive` | `[pending]` | `[pending]` | `[pending]` | `[pending]` | `[pending]` | `[pending]` |
| `checkpoint` | `[pending]` | `[pending]` | `[pending]` | `[pending]` | `[pending]` | `[pending]` |
| `anchor-unfenced` | `[pending]` | `[pending]` | `[pending]` | `[pending]` | `[pending]` | `[pending]` |
| `anchor` | `[pending]` | `[pending]` | `[pending]` | `[pending]` | `[pending]` | `[pending]` |

---

## Known Limitations

- **Journal replay scaling:** Each run claim loads the run's full journal in one ordered query (`O(steps)`). Designed for AI agent workflows with tens to hundreds of steps; workflows exceeding ~10k steps would require snapshotting.
- **Agent determinism rules:** Agent code must avoid wall-clock calls, unseeded randomness, map-iteration-dependent branching, and untracked goroutines performing durable steps.
- **Single-region PostgreSQL:** Multi-region active-active coordination is out of scope.
