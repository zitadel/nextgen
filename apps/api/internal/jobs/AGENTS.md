# Agent Instructions — `internal/jobs/`

Shared `jobs.Engine` above `service.JobStatements` (ADR 065).

- Dialects never `RegisterWorker`. Engine owns the handler map, poll /
  `RunDueOnce`, and Take / Heartbeat / Complete / Fail transactions.
- Ownership, post-Take `not_after` skip, Heartbeat lease-loss, and wake
  interrupt: follow [`docs/design/jobs/runtime.md`](../../../../docs/design/jobs/runtime.md).
- Product handlers (e.g. `sessions.gc` in `internal/service`) and server /
  Cron wiring live outside this package.
- Before `JobStatements.Enqueue`, call `ApplyEnqueueDefaults(cfg, job)` (or set
  `MaxAttempts` yourself) so `jobs.max_attempts` is honored.
- Cron drain: `Engine.Trigger()` at `/cron/jobs` when `jobs.trigger_secret`
  is set (same bearer rules as retention). Self-hosted without the secret
  uses `Start()` poll.
- Guide: [`docs/design/jobs/`](../../../../docs/design/jobs/README.md).
  Contract tests: `engine_test.go` and `stmttest` JobStatements.
