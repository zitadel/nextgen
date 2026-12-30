# Background jobs runtime

Companion to [ADR 065](../../adrs/065-background-jobs.md). ADR is the decision;
this note is the how-to for contributors and operators.

## Layers

```
jobs.Engine                    # RegisterWorker, Start/Close, RunDueOnce / drain
        │
service.JobStatements          # Enqueue / SetPeriodic / Take / Heartbeat / Complete / Fail / DeleteCompleted
        │
dialect/{postgres,sqlite}/  # migrations + claim SQL
```

- River is the **blueprint**, not a dependency.
- Statements are **tx-passive**: never `pool.Transaction`, never goroutines.
- Engine opens txs for Take / Heartbeat / Complete / Fail / DeleteCompleted.
- Callers open txs for Enqueue (product write) and SetPeriodic (boot / later ops).
- Dialects **do not** `RegisterWorker`.
- Mint IDs with `NewManagedID("job")` / `NewManagedID("sched")` inside dialect only.

## Schema

| Relation | Role |
|----------|------|
| `job_schedules` | Periodic definitions: `name`, `period`, next `run_at`, lease while in flight. PK `sched_…`. |
| `jobs` | Queued work + terminal queued rows. PK `job_…`. |

Periodic Complete/Fail only sets `run_at = now() + period` (skip missed beats).
No new row per period. On the hosted cloud, a ~1m Vercel cron wake plus a 1m
schedule often means about every-other-minute effective cadence (see ADR 065).

## One iteration

```mermaid
sequenceDiagram
  participant Wake as Wake
  participant Engine as jobs.Engine
  participant Stmts as JobStatements
  participant DB as jobs and schedules
  participant Handler as Perform

  Wake->>Engine: Start poll or RunDueOnce
  Engine->>Stmts: Take with registered names
  Stmts->>DB: claim and lease_token
  DB-->>Stmts: TakeResult and DB now
  Stmts-->>Engine: commit
  alt queued not_after <= DB now + host elapsed
    Note over Engine: skip Perform; leave lease
  else
    Engine->>Handler: Perform
    Engine->>Stmts: Heartbeat while running
    alt Heartbeat applied=false
      Note over Engine,Handler: cancel Perform ctx; skip Complete/Fail
    else wake interrupt
      Note over Engine,Handler: skip Complete/Fail; leave lease
    else handler returns
      Handler-->>Engine: ok or error
      Engine->>Stmts: Complete or Fail
      Stmts->>DB: reschedule or terminal
    end
  end
```

### Wake modes

| Mode | How work starts |
|------|-----------------|
| Self-hosted | `Engine.Start()` poll loop (`jobs.poll_interval`) |
| Serverless | Cron HTTP → `RunDueOnce` / drain until budget or shutdown. **That wake is the runner**, not a nudge-only signal. When `jobs.trigger_secret` is set, do not start the poll loop. |

Same `JobStatements` either way. Take always receives the registered-handler
**name allowlist** so old binaries do not lease work they cannot Perform.

## Ownership protocol

- Take writes `lease_until` + fencing `lease_token` and returns the DB clock from the same tx.
- Heartbeat / Complete / Fail must send the token; mismatch is a no-op.
- Queued past `not_after`: Take marks `dead` without Perform. After Take, Engine skips Perform when `not_after <= Take.now + host elapsed` (leave lease; a later Take may expire).
- Heartbeat `applied=false` (expired / wrong token) cancels the Perform context; Complete / Fail stay token-fenced.
- One Perform is bounded by `WorkerOpts.Timeout`, **4m** when unset: its context ends and the job Fails, so a stuck job gives its lease and slot back. A handler has to honor its context for this to work.
- A handler that panics Fails like one that returns an error; the process and its other jobs go on.
- Every failed Perform logs one `jobs: perform failed` line at Error with the job's name, attempt and cause.
- Default lease **30s**, heartbeat **10s** — long Performs extend via Heartbeat.
- Dialect claim SQL: Postgres `SKIP LOCKED`, SQLite single-writer.

## Recipes

### Add a periodic sweep

1. Implement a handler `func(ctx, job) error` (idempotent; Path B uses system actor).
2. `RegisterWorker(…, "my.sweep", handler, opts)`.
3. At boot, if enabled: `SetPeriodic("my.sweep", period, opts)` from server config.
4. Do **not** write claim SQL in the handler.

### Enqueue deferred work with a product write

In the same product transaction that mutates the entity, call
`ApplyEnqueueDefaults(cfg, job)` (or set `MaxAttempts`) then `Enqueue` with
optional `unique_key`, `not_after`, and `max_attempts`. If the tx rolls back,
the job is gone.

## Config (defaults)

| Knob | Default | Role |
|------|---------|------|
| `jobs.concurrency` | `1` | Simultaneous Takes/Performs per process (poll + drain; SQLite max 1) |
| `jobs.poll_interval` | `1s` | `Start()` idle wait |
| `jobs.take_batch_size` | `1` | Poll-loop `RunDueOnce` budget only (direct drains pass their own budget; each Take still claims 1) |
| `jobs.lease_duration` | `30s` | Initial lease (must be ≥ `heartbeat_interval` + 1s) |
| `jobs.heartbeat_interval` | `10s` | Heartbeat while Perform (~lease/3 preferred) |
| `jobs.max_attempts` | `5` | Default queued Fail ceiling via `ApplyEnqueueDefaults` when Enqueue omits |
| `jobs.backoff_cap` | `1h` | Backoff cap |
| `jobs.retain` | `7d` | `DeleteCompleted` window |
| `jobs.trigger_secret` | unset | Set ⇒ Cron drain, no poll |
| `sessions.gc.enabled` | `true` when Engine on | Register + SetPeriodic |
| `sessions.gc.period` | `1m` | Sweeper cadence |

## First consumer: `sessions.gc`

Reap sessions with `expires_at` in the past; emit Path B `session.expired`
(system actor); hard-delete after emit (unless a later PR changes that).
`session.gc.batch_size` bounds each delete txn; one Perform may page until a
short batch or ctx cancel (ADR 065: N deletes belong in the handler). Read-time
expiry stays. The session's user agent, which holds the person's IP address,
goes with it: a database trigger deletes it however the session ends.

The same run then deletes authorization requests and refresh grants a day after
they expired, in the same batches and without an event. Delegations stay: they
record who gave which app access.

The same run then deletes auth attempts created more than an hour ago, finished
or not, with their checks and in the same batches. They expire after 15 minutes
and leave no event.

**Local check:** short TTL exchange (or insert already-expired row) → wait →
`RunDueOnce` → session gone + event present.

## `projects.purge`

`deleteProject` marks the project (`projects.deleted_at`) and answers `202`.
This job looks for marked projects every minute and removes their rows. It
has no configuration and is always registered: without it a deleted
project's data would stay.

- A marked project does not exist for the rest of the server. Every statement
  that reads `projects` leaves it out, its tokens are refused, and the roles on
  it are deleted with the mark. A way in that asks for none of these has to
  ask for the project itself, as the sign-in, SSO callback and OAuth token
  endpoints do.
- The tables that can hold many rows are emptied first, in batches of 1,000,
  in the order of `PurgedInBatches`
  ([`purge.go`](../../../apps/api/internal/storage/project/purge.go)). Then
  the project's own row goes, and cascades to the rest and to anything a
  running request wrote meanwhile.
- It is periodic, not queued, so it never runs out of attempts. A run that
  fails or is cut off leaves the mark, and the next one goes on from there.
- It writes no events: `project.deleted` was written with the mark.

## Coexistence with retention

Until the retention cutover PR: `RetentionJob` and `/cron/events-retention`
remain. Jobs Cron (e.g. `/cron/jobs`) is separate. Do not assume every sweep
is on the Engine yet.

## Non-goals (near term)

Version→job-kinds table, per-name fairness, OpenAPI jobs
resource, Path A durable outbox (can Enqueue later on this ledger).

## Related

- [ADR 028](../../adrs/028-storage-v2-statements-and-dialects.md), [041](../../adrs/041-storage-statement-contract-tests.md), [047](../../adrs/047-dialect-id-generation.md), [048](../../adrs/048-wide-events-internal-audit-primitive.md), [049](../../adrs/049-events-api-retention-export.md)
