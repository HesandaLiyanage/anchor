# Anchor — Technical Deep-Dive & Interview Q&A

Concise answers to the hardest distributed-systems questions about Anchor, referencing exact files and measured results.

---

### 1. Why not just use Temporal?
Temporal is a general-purpose workflow engine, and Anchor borrows its event-sourced replay model. Anchor is purpose-built for AI agents:
- **Cost & non-determinism of LLMs:** Re-calling an LLM costs money and produces different outputs; Anchor journals every LLM response and measures re-spent tokens directly (`84.9%` reduction vs naive under chaos).
- **End-to-end fencing to external tools:** Temporal activities can still have zombie workers overlap if an external service doesn't check fencing tokens. Anchor propagates monotonic fencing tokens all the way through `api/toolproto/v1` headers (`D6`) and pairs them with a 3-mode side-effect recovery table (`Queryable` / `Idempotent` / `Unsafe`, `D5`).
- **Lightweight footprint:** Single Go binary + PostgreSQL (`SKIP LOCKED`), no separate cluster/matching/history services.

### 2. Is Anchor "exactly-once"?
**No.** In distributed systems, true "exactly-once delivery" is impossible over unreliable networks. Anchor provides **effectively-once side effects** for tools that are `Queryable` or `Idempotent` by deterministic idempotency key (`run_id:seq:step_name`). For `Unsafe` tools (neither idempotent nor queryable), if a crash leaves an unresolved `INTENT`, Anchor **never guesses or auto-retries** — it transitions the run to `NEEDS_ATTENTION` (`internal/engine/sideeffect.go`).

### 3. Why `SELECT ... FOR SHARE` instead of `FOR KEY SHARE` or a pre-check? (`D1`)
Under PostgreSQL `READ COMMITTED`, a naive `INSERT ... WHERE EXISTS (SELECT ... fencing_token = $t)` can race with a concurrent `ClaimRuns` `UPDATE`.
- `SELECT fencing_token FROM runs WHERE id = $1 FOR SHARE` acquires a row-level share lock that **conflicts with `ClaimRuns`'s `UPDATE`**, serializing ownership handoff and journal writes inside a single transaction (`internal/adapters/postgres/fence.go`).
- `FOR KEY SHARE` would **not** work because `fencing_token` is not part of the primary key, so `FOR KEY SHARE` does not block a non-key `UPDATE`!
- Proven by `TestFencedAppendVsClaimRace200Iters` (200 concurrent iterations, 0 stale commits).

### 4. What happened when a `SIGSTOP`ped worker held a `FOR SHARE` lock?
CI's `TestZombieWorkerFencedEndToEnd` caught a real production failure mode: if a worker is frozen (`SIGSTOP` / long GC pause) *inside* a `FOR SHARE` transaction, PostgreSQL keeps the transaction open (`idle in transaction`), causing `FOR UPDATE SKIP LOCKED` to skip the row until the socket closes. Setting `idle_in_transaction_session_timeout=1500` ms on the `pgxpool` connection config (`internal/adapters/postgres/pool.go`) ensures PostgreSQL aborts any frozen transaction promptly so lease takeover is never starved.

### 5. Why must the *external resource* also check the fencing token? (`D6`)
DB fencing (`D1`) prevents a zombie worker from corrupting the journal or completing a run, **but** if a worker freezes *after* reading the journal and *before* its outgoing HTTP tool call reaches the external service, DB fencing alone cannot stop that in-flight HTTP request from executing after another worker has already taken over. Propagating `X-Anchor-Fencing-Token` to the resource (`FenceGuard` in `internal/sim/effects/fencing.go`) lets the resource reject any token `< max_seen[run_id]` with HTTP `412 Precondition Failed`.

### 6. What happens if agent code changes mid-run? (`D3`, `D11`)
Two layers protect in-flight runs:
1. **Preventive (`D11`):** Every run records `agent_version` at creation; workers only claim runs matching registered `agent_name@agent_version` pairs (`internal/adapters/postgres/claim.go`).
2. **Detective (`D3`):** Every journal entry stores a SHA-256 `request_hash` of canonical JSON `(kind, step_name, payload)`. If replay diverges, `ReplayCursor` returns `ErrNonDeterminism` and the run transitions to `NEEDS_ATTENTION` instead of silently corrupting state.

### 7. What happens if a lease expires during a long tool call? (`D7`)
Each claimed run spawns a background heartbeat goroutine ticking every `lease_ttl / 3` (`internal/worker/heartbeat.go`). If `HeartbeatLease` returns `ErrFenced`, the worker cancels the run's `context.Context` immediately to abort in-flight work. If the tool already applied the effect externally, the new owner reconciles via `INTENT` + `Query(idempotency_key)` (`D5`) with 0 duplicates.

### 8. Why sentinel-panic suspension for `AwaitSignal` and `Sleep`? (`D4`)
If `AwaitSignal` returned a normal `ErrSuspended` error, user agent code could accidentally ignore or wrap it and keep executing non-deterministically. Panicking with an unexported internal sentinel (`suspendSignal` in `internal/engine/suspend.go`) guarantees immediate unwinding back to `Executor.runWithRecover`, which transitions the run to `WAITING` and releases the worker slot. Real user panics are distinguished from `suspendSignal` and recorded as `FAILED` with their stack trace.

### 9. Why `FOR UPDATE SKIP LOCKED`? (`D2`)
`SKIP LOCKED` lets multiple workers concurrently claim disjoint batches of ready runs (`PENDING`, expired `RUNNING`, or due `WAITING` timers) in a single round trip (`387 µs/op` on PostgreSQL 16) without blocking each other on locked rows, and without requiring a separate timer-sweeper service.
