package jobs

import "github.com/zitadel/nextgen/internal/domain"

// ApplyEnqueueDefaults stamps process config onto job before
// service.JobStatements.Enqueue when the caller omitted overrides.
//
// Raw JobStatements.Enqueue is config-blind: if MaxAttempts is still unset it
// persists domain.JobDefaultMaxAttempts (5), not jobs.max_attempts from this
// process. Callers that honor the configured ceiling must use this helper (or
// set MaxAttempts themselves) before Enqueue.
func ApplyEnqueueDefaults(cfg Config, job *domain.Job) {
	if job == nil {
		return
	}
	cfg = applyDefaults(cfg)
	if job.MaxAttempts <= 0 {
		job.MaxAttempts = cfg.MaxAttempts
	}
}
