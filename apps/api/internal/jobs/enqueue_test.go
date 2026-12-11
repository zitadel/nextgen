package jobs_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/jobs"
)

func TestApplyEnqueueDefaults_UsesConfigMaxAttempts(t *testing.T) {
	t.Parallel()
	cfg := jobs.DefaultConfig()
	cfg.MaxAttempts = 2
	job := &domain.Job{Name: "probe.mail"}
	jobs.ApplyEnqueueDefaults(cfg, job)
	assert.Equal(t, 2, job.MaxAttempts)
}

func TestApplyEnqueueDefaults_PreservesExplicitOverride(t *testing.T) {
	t.Parallel()
	cfg := jobs.DefaultConfig()
	cfg.MaxAttempts = 2
	job := &domain.Job{Name: "probe.mail", MaxAttempts: 9}
	jobs.ApplyEnqueueDefaults(cfg, job)
	assert.Equal(t, 9, job.MaxAttempts)
}

func TestApplyEnqueueDefaults_DefaultConfigMatchesDomainConstant(t *testing.T) {
	t.Parallel()
	job := &domain.Job{Name: "probe.mail"}
	jobs.ApplyEnqueueDefaults(jobs.DefaultConfig(), job)
	assert.Equal(t, domain.JobDefaultMaxAttempts, job.MaxAttempts)
}
