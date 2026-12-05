# Agent Instructions — `internal/jobs/`

Shared `jobs.Engine` above `service.JobStatements` (ADR 065).

- Dialects never `RegisterWorker`. Engine owns the handler map, poll /
  `RunDueOnce`, and Take / Heartbeat / Complete / Fail transactions.
- Ownership after claim is the live lease plus fencing tokens. Before Perform,
  skip a queued row whose `not_after` is at or before Take's returned DB `now`
  plus host elapsed since Take returned; leave the lease (do not fence dead).
- Cancel Perform when Heartbeat returns `applied=false` (lease lost); track
  that with a flag independent of sticky `WithTimeoutCause`.
- Product handlers (e.g. `sessions.gc` in `internal/service`) and server /
  Cron wiring live outside this package.
- Before `JobStatements.Enqueue`, call `ApplyEnqueueDefaults(cfg, job)` (or set
  `MaxAttempts` yourself) so `jobs.max_attempts` is honored. Raw Enqueue is
  config-blind and falls back to
  [`domain.JobDefaultMaxAttempts`](../domain/job.go).
- Guide: [`docs/design/jobs/`](../../../../docs/design/jobs/README.md).
  Contract tests: `engine_test.go` and `stmttest` JobStatements.
