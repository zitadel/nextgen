# Agent Instructions — `internal/jobs/`

Shared `jobs.Engine` above `service.JobStatements` (ADR 065).

- Dialects never `RegisterWorker`. Engine owns the handler map, poll /
  `RunDueOnce`, and Take / Heartbeat / ExpireNotAfter / Complete / Fail
  transactions. Recheck `not_after` via `ExpireNotAfter` before Perform;
  cancel Perform when Heartbeat returns `applied=false`.
- Product handlers (e.g. `sessions.gc`) and server / Cron wiring live outside
  this package.
- Before `JobStatements.Enqueue`, call `ApplyEnqueueDefaults(cfg, job)` (or set
  `MaxAttempts` yourself) so `jobs.max_attempts` is honored. Raw Enqueue is
  config-blind and falls back to `domain.JobDefaultMaxAttempts` (5).
- Guide: [`docs/design/jobs/`](../../../../docs/design/jobs/README.md).
  Contract tests: `engine_test.go` and `stmttest` JobStatements.
