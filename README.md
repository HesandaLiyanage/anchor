# Anchor

**A durable execution runtime for AI agents in Go.**

Anchor keeps multi-step, side-effecting AI agents running safely across worker crashes (`SIGKILL`), process freezes (`SIGSTOP`/`SIGCONT`), and lost network responses — without losing runs and without executing external side effects twice.

---

## Headline Measured Results

Verified on GitHub Actions (`ubuntu-latest`, AMD EPYC 7763, 4 vCPUs, 15 GiB RAM, PostgreSQL 16, `seed=42`, [run #51587848922](https://github.com/HesandaLiyanage/anchor/actions/runs/51587848922)):

- **5,000-run chaos evaluation** (`SIGKILL`, `SIGSTOP`/`SIGCONT` zombie freezes > lease TTL, 10% lost-response faults):
  - **`anchor`:** **0 duplicate side effects** across **14,873 unique effects** and **1,323 recovered runs**, **0 lost runs**, **129.5 runs/s**.
  - **`checkpoint` baseline** (save-after-each-step): **1,155 duplicate side effects (7.84%)**.
  - **`naive` baseline** (restart on takeover): **1,418 duplicate side effects (9.78%)** and **330,500 re-spent LLM tokens** (vs 0 re-spent tokens for every journaled LLM step in `anchor`).
- **Go micro & store benchmarks** (Apple M2, 8 cores, 16 GB RAM, Go 1.27.1, PostgreSQL 16 — [results/benchmarks.md](results/benchmarks.md)):
  - Journal replay: **41.2 µs** (10 steps) · **411.5 µs** (100 steps) · **4.20 ms** (1,000 steps) — strictly linear ~4.1 µs/step.
  - Real PostgreSQL fenced journal append (`FOR SHARE` tx): **597 µs/op**.
  - Real PostgreSQL `SKIP LOCKED` run claim: **387 µs/op**.

---

## Guarantees & Non-Guarantees

- **Effectively-once side effects:** For tools declared `Queryable` or `Idempotent` by deterministic idempotency key (`run_id:seq:step_name`), Anchor guarantees **effectively-once** execution under worker crashes, zombie freezes, and lost HTTP responses via two-phase `INTENT → CALL → RESULT` journaling (`D5`) and end-to-end monotonic fencing tokens (`D1`, `D6`, `D7`).
- **Not "exactly-once" for unsafe tools:** Anchor never guesses on arbitrary non-idempotent APIs. If a worker crashes with an unresolved intent on an `Unsafe` tool, Anchor refuses to auto-retry and transitions the run to `NEEDS_ATTENTION`.
- **Deterministic replay & drift detection:** Completed steps replay from PostgreSQL without re-calling the LLM or external tools. Every step is verified against a canonical JSON SHA-256 `request_hash`; any divergence transitions the run to `NEEDS_ATTENTION` (`D3`).
- **Durable waits:** `anchor.AwaitSignal[T]` and `anchor.Sleep` suspend runs (`WAITING`) via an internal sentinel panic (`D4`), releasing worker slots immediately until a signal arrives (`D9`) or the DB-clock timer fires (`D2`).

---

## Architecture

Anchor uses a strict hexagonal (ports-and-adapters) architecture with **one data flow** enforced in CI via `golangci-lint` (`depguard`):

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

### Package Layout

| Path | Visibility | Responsibility |
|---|---|---|
| `anchor.go`, `steps.go`, `waits.go`, `determinism.go`, `errors.go` | **Public SDK** | `Context`, `LLM[T]`, `Tool[In,Out]`, `AwaitSignal[T]`, `Sleep`, `Now`, `Random`, `TypedAgent` |
| `api/v1/`, `api/toolproto/v1/` | **Public wire contracts** | Incoming `/v1` REST DTOs and outgoing tool protocol headers (`Idempotency-Key`, `X-Anchor-Fencing-Token`) |
| `client/` | **Public Go client** | Typed HTTP client with Bearer auth, `Idempotency-Key`, signal delivery, cursor pagination |
| `internal/config/` | Sealed | Single `Default()` source, YAML + `ANCHOR_*` env overrides, validation |
| `internal/domain/`, `internal/ports/` | Sealed | Pure domain models, lifecycle state machine, sentinel errors, core interfaces (zero I/O) |
| `internal/service/` | Sealed | Application use cases (`RunService`, `SignalService`) |
| `internal/engine/` | Sealed | Registry, replay cursor, canonical SHA-256 hashing, `INTENT → CALL → RESULT` + D5 recovery, sentinel-panic suspension, `ExecutionPolicy` ablation modes |
| `internal/worker/` | Sealed | Bounded polling pool, lease heartbeat loop with fence-cancellation, graceful `SIGTERM` drain |
| `internal/transport/http/` | Sealed | `/v1` handlers, isolated DTO ↔ domain mapper, Bearer auth, body limits, `/healthz`, `/readyz`, Prometheus `/metrics` |
| `internal/adapters/` | Sealed | Real network adapters (`postgres` with `FOR SHARE` fencing + `SKIP LOCKED`, `llmhttp`, `toolhttp`, `sysclock`) |
| `internal/sim/`, `internal/chaos/` | Sealed | Standalone `fakellm` & `effects` services, seeded `SIGKILL`/`SIGSTOP` process supervisor, collector & report writer |
| `cmd/` | Composition roots | `anchor-server`, `anchor-worker`, `anchor-fakellm`, `anchor-effects`, `anchor-chaos` |
| `examples/provision/` | Example | Provisr-style `plan → price → await approval → deploy → email` agent using only the public SDK |

See [docs/hld.md](docs/hld.md) for the High-Level Design (`D1`–`D14`) and [docs/interview-qa.md](docs/interview-qa.md) for deep technical Q&A.

---

## Chaos Evaluation Results (5,000 runs × 4 modes)

All four modes run the **same worker binary, workload, seed (`42`), faults, lease TTL (`600ms`), and retry policy**, differing only by `--mode` ([full report](results/chaos.md)):

| Mode | Runs | Completed | Lost | Unique Effects | Duplicate Effects | Duplicate Rate | LLM Tokens Re-spent | Recovered Runs | Faults Injected | Throughput |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| `naive` | 5,000 | 4,754 | 0 | 14,504 | **1,418** | **9.78%** | 330,500 | 700 | 171 | 182.8 runs/s |
| `checkpoint` | 5,000 | 4,838 | 0 | 14,723 | **1,155** | **7.84%** | 24,500 | 808 | 188 | 168.9 runs/s |
| `anchor-unfenced` | 5,000 | 4,904 | 0 | 14,855 | **0** | **0.00%** | 32,000 | 1,054 | 238 | 137.0 runs/s |
| **`anchor`** | **5,000** | **4,919** | **0** | **14,873** | **0** | **0.00%** | **50,000*** | **1,323** | **254** | **129.5 runs/s** |

*\*0 LLM tokens re-spent for every journaled LLM step; 100 in-flight uncommitted LLM calls (~1.96%) were interrupted by `SIGKILL`/`SIGSTOP` before the journal row committed, compared to 661 re-calls in `naive`.*

---

## Benchmarks (Apple M2, Go 1.27.1, PostgreSQL 16)

Full output in [results/benchmarks.md](results/benchmarks.md):

| Benchmark | Median Latency | Memory / op | Allocs / op |
|---|---:|---:|---:|
| `BenchmarkCanonicalJSON` | **5.36 µs** | 5,994 B | 107 |
| `BenchmarkRequestHash` | **5.82 µs** | 6,349 B | 117 |
| `BenchmarkReplay/steps=10` | **41.2 µs** | 51.4 KB | 888 |
| `BenchmarkReplay/steps=100` | **411.5 µs** | 508.4 KB | 8,821 |
| `BenchmarkReplay/steps=1000` | **4.20 ms** | 5.10 MB | 88,804 |
| `BenchmarkFencedAppend` (Postgres) | **597 µs** | 904 B | 25 |
| `BenchmarkClaimRuns` (Postgres) | **387 µs** | 2,131 B | 39 |

---

## Quickstart

### Build & Verify Locally

```bash
make build       # Build all 5 binaries into ./bin
make vet         # go vet ./...
make lint        # golangci-lint (includes depguard boundary checks)
make test-unit   # Unit + Postgres testcontainers integration tests (-race)
make test-e2e    # Full 8-scenario multi-process E2E suite (-race)
make bench       # Engine & Postgres benchmarks
```

### Run Full Stack with Docker Compose

```bash
docker compose up --build -d

# Start a Provisr-style provision run with human approval
RUN_ID=$(curl -s -X POST http://localhost:8080/v1/runs \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: demo-run-1' \
  -d '{"agent_name":"provision-approval","agent_version":"v1","input":{"team":"platform","environment":"prod","owner_email":"ops@example.com"}}' \
  | jq -r '.id')

# Inspect status (WAITING for approval)
curl -s "http://localhost:8080/v1/runs/${RUN_ID}" | jq .

# Approve the deployment
curl -s -X POST "http://localhost:8080/v1/runs/${RUN_ID}/signals/approval" \
  -H 'Content-Type: application/json' \
  -d '{"payload":{"approved":true,"approver":"hesanda"}}'

# Inspect the full durable journal
curl -s "http://localhost:8080/v1/runs/${RUN_ID}/journal" | jq .
```

### Reproduce the 5,000-Run Chaos Evaluation

```bash
# On GitHub Actions (recommended — runs on ubuntu-latest + PostgreSQL 16):
gh workflow run chaos-eval.yml -f num_runs=5000 -f seed=42

# Or locally against PostgreSQL 16:
make build && bash scripts/run-chaos-eval.sh
```

---

## Known Limitations

- **Linear replay (`O(steps)`):** Each run claim loads the run's full journal in one query (`4.20 ms` at 1,000 steps). Designed for AI agent workflows with tens to hundreds of steps; workflows exceeding ~10,000 steps would require snapshotting.
- **Agent determinism rules:** Agent code must use `anchor.Now` / `anchor.Random` instead of `time.Now()` / `math/rand`, avoid map-iteration-dependent branching, and avoid untracked goroutines calling durable steps.
- **Single-region PostgreSQL:** Multi-region active-active coordination is out of scope.
- **Uncommitted LLM window:** If a worker is `SIGKILL`ed after sending an LLM HTTP request and before committing the journal row, the takeover worker must re-call the LLM for that uncommitted step.
