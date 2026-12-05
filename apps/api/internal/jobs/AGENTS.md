# Agent Instructions — `internal/jobs/`

Shared `jobs.Engine` above `service.JobStatements` (ADR 065).

- Dialects never `RegisterWorker`. Engine owns the handler map, poll /
  `RunDueOnce`, and Take / Heartbeat / PrepareDispatch / Complete / Fail
  transactions.
- Before Perform, call `PrepareDispatch`: only `runnable` starts the handler;
  `expired` fences dead; `lost` skips with no outcome write.
- Cancel Perform when Heartbeat returns `applied=false` (lease lost).
- Product handlers (e.g. `sessions.gc` in `internal/service`) and server /
  Cron wiring live outside this package.
- Before `JobStatements.Enqueue`, call `ApplyEnqueueDefaults(cfg, job)` (or set
  `MaxAttempts` yourself) so `jobs.max_attempts` is honored. Raw Enqueue is
  config-blind and falls back to
  [`domain.JobDefaultMaxAttempts`](../domain/job.go).
- Guide: [`docs/design/jobs/`](../../../../docs/design/jobs/README.md).
  Contract tests: `engine_test.go` and `stmttest` JobStatements.
