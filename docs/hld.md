# Anchor — High-Level Design (HLD)

Anchor is a durable execution runtime for AI agents in Go. It ensures long-running, side-effecting agent workflows survive process crashes (`SIGKILL`), process freezes (`SIGSTOP`/`SIGCONT`), and database network disruptions with **effectively-once** side-effect semantics for idempotent and queryable tools, and **zero** wasted LLM tokens on crash recovery.

## 1. Architecture & Dependency Direction

Anchor uses a strict hexagonal (ports-and-adapters) architecture with **one data flow**:

```
Caller (client/)
   │  api/v1 DTO
   ▼
transport/http  ──►  service  ──►  ports.RunStore / JournalStore / SignalStore
                                          ▲
                                          │
                                   adapters/postgres (pgx/v5)
                                          ▲
                                          │
worker (claim + heartbeat) ──► engine ──► ports.LLM       ◄── adapters/llmhttp  ──► fakellm / LLM API
                                      ──► ports.ToolInvoker ◄── adapters/toolhttp ──► effects / Tool API
```

- **Public surface:** root `anchor` SDK, `api/v1` (incoming HTTP wire contracts), `api/toolproto/v1` (outgoing tool protocol headers), and `client/`.
- **Sealed core:** all execution, storage, worker, and transport logic lives under `internal/`.
- **Enforced boundaries:** `golangci-lint` (`depguard`) prevents `domain`, `ports`, `service`, `engine`, and `worker` from importing concrete adapters, HTTP transport, or wire DTOs.

## 2. Run Lifecycle State Machine

```
PENDING ──► RUNNING ──► COMPLETED
              │  ▲  └──► FAILED
              │  │  └──► NEEDS_ATTENTION (non-determinism, unsafe unresolved intent)
              ▼  │
            WAITING (AwaitSignal / Sleep; wakes via signal or wake_at <= now())
```

## 3. Guarantee Wording

- **Claim:** Effectively-once side effects for tools that are **idempotent** or **queryable** by idempotency key (`run_id:seq:step_name`), enforced with end-to-end monotonic fencing tokens.
- **Non-claim:** Not "exactly-once" for arbitrary unsafe external APIs. If a worker crashes with an unresolved intent on an `Unsafe` tool, Anchor never auto-retries; it transitions the run to `NEEDS_ATTENTION`.

## 4. Design Decisions (D1–D14)

- **D1:** Fenced DB writes execute `SELECT fencing_token FROM runs WHERE id = $1 FOR SHARE`, verify the token, and write in the same transaction (`FOR KEY SHARE` would not serialize against a concurrent claim `UPDATE`).
- **D2:** Single-round-trip `SKIP LOCKED` claim query using the PostgreSQL clock (`now()`) exclusively; due `WAITING` timers are reclaimed by the same query.
- **D3:** Step identity is `(seq, step_name)` plus SHA-256 of canonical JSON request payload; mismatch on replay transitions the run to `NEEDS_ATTENTION`.
- **D4:** Durable suspension (`AwaitSignal`/`Sleep`) uses an internal sentinel panic recovered by the executor so user agent code cannot accidentally swallow suspension.
- **D5:** Unresolved `INTENT` recovery: `Queryable` → query service first; `Idempotent` → re-invoke with same idempotency key + new token; `Unsafe` → `NEEDS_ATTENTION`.
- **D6:** Fencing tokens propagate via `api/toolproto/v1` headers to external tool resources, which reject stale tokens (`token < max_seen[run_id]`).
- **D7:** Heartbeat `ErrFenced` cancels the run's `context.Context` immediately to abort in-flight work.
- **D8:** Full journal loaded in one ordered query per claim (`O(steps)`); cost is benchmarked and documented.
- **D9:** Signal delivery inserts the signal (unique `(run_id, name)`) and wakes `WAITING` runs atomically in one transaction.
- **D10:** `anchor.Now(ctx)` and `anchor.Random(ctx)` are journaled steps so replay is deterministic.
- **D11:** `runs.agent_version` pins runs to the agent version they started on; workers only claim registered `(agent_name, version)` pairs.
- **D12:** Graceful `SIGTERM` stops claiming, drains in-flight steps up to `drain_timeout`, and releases remaining leases immediately.
- **D13:** Evaluation metrics (duplicate effects, lost runs, tokens re-spent, recovery latency) are fixed before running chaos.
- **D14:** Baselines (`naive`, `checkpoint`, `anchor-unfenced`, `anchor`) share the exact same binary, workload, seed, faults, and timeouts, differing only by `ExecutionPolicy` flags (`--mode`).
