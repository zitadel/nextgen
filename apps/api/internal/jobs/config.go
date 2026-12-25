package jobs

import (
	"fmt"
	"time"
)

// Config holds process-local Engine knobs (ADR 065 §9).
type Config struct {
	// Concurrency is the per-process bound on simultaneous Takes/Performs
	// (shared by poll loops and direct RunDueOnce drains).
	Concurrency  int           `mapstructure:"concurrency"`
	PollInterval time.Duration `mapstructure:"poll_interval"`
	// TakeBatchSize is the Perform budget the poll loop passes to RunDueOnce.
	// Direct RunDueOnce callers supply their own budget argument. Each Take
	// still claims at most one row so a leased job never waits without a
	// Heartbeat.
	TakeBatchSize     int           `mapstructure:"take_batch_size"`
	LeaseDuration     time.Duration `mapstructure:"lease_duration"`
	HeartbeatInterval time.Duration `mapstructure:"heartbeat_interval"`
	// MaxAttempts is the process default Fail ceiling stamped by
	// ApplyEnqueueDefaults when Enqueue omits max_attempts. Raw
	// JobStatements.Enqueue is config-blind and falls back to
	// domain.JobDefaultMaxAttempts (5) when still unset.
	MaxAttempts int           `mapstructure:"max_attempts"`
	BackoffCap  time.Duration `mapstructure:"backoff_cap"`
	Retain      time.Duration `mapstructure:"retain"`
	// TriggerSecret, when set, means Cron drain owns the wake: Start does not
	// run the poll loop (same idea as events.retention.trigger_secret).
	TriggerSecret string `mapstructure:"trigger_secret"`
	// LeaseBy is written on Take as lease_by. Empty defaults to "engine".
	LeaseBy string `mapstructure:"lease_by"`
}

// leaseHeartbeatMargin is the minimum slack of lease_duration over
// heartbeat_interval so claim + dispatch + first ticker fire can still renew
// before lease_until (Silvan: lease >= heartbeat + 1s).
const leaseHeartbeatMargin = time.Second

// DefaultConfig returns ADR 065 defaults.
func DefaultConfig() Config {
	return Config{
		Concurrency:       1,
		PollInterval:      time.Second,
		TakeBatchSize:     1,
		LeaseDuration:     30 * time.Second,
		HeartbeatInterval: 10 * time.Second,
		MaxAttempts:       5,
		BackoffCap:        time.Hour,
		Retain:            7 * 24 * time.Hour,
		LeaseBy:           "engine",
	}
}

func applyDefaults(cfg Config) Config {
	def := DefaultConfig()
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = def.Concurrency
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = def.PollInterval
	}
	if cfg.TakeBatchSize <= 0 {
		cfg.TakeBatchSize = def.TakeBatchSize
	}
	if cfg.LeaseDuration <= 0 {
		cfg.LeaseDuration = def.LeaseDuration
	}
	if cfg.HeartbeatInterval <= 0 {
		cfg.HeartbeatInterval = def.HeartbeatInterval
	}
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = def.MaxAttempts
	}
	if cfg.BackoffCap <= 0 {
		cfg.BackoffCap = def.BackoffCap
	}
	if cfg.Retain <= 0 {
		cfg.Retain = def.Retain
	}
	if cfg.LeaseBy == "" {
		cfg.LeaseBy = def.LeaseBy
	}
	return cfg
}

// validateLeaseHeartbeat requires lease_duration - heartbeat_interval >= 1s so
// the first renewal (after NewTicker) still lands before lease_until under
// claim/dispatch latency. Prefer ~3× heartbeat (ADR); this is the Engine floor.
// Subtraction form rejects HeartbeatInterval values that would overflow when
// added to the margin.
func validateLeaseHeartbeat(cfg Config) error {
	if cfg.LeaseDuration-cfg.HeartbeatInterval < leaseHeartbeatMargin {
		return fmt.Errorf("jobs: lease_duration (%s) must be at least heartbeat_interval (%s) + %s",
			cfg.LeaseDuration, cfg.HeartbeatInterval, leaseHeartbeatMargin)
	}
	return nil
}

// WorkerOpts tunes one registered handler. Zero values mean Engine defaults.
type WorkerOpts struct {
	// Timeout bounds one Perform: its context ends then, and the job fails.
	// Zero means defaultWorkerTimeout.
	Timeout time.Duration
}

// defaultWorkerTimeout keeps a stuck job from holding its lease and the
// process's concurrency slot forever. It ends before triggerTimeout, so a job
// that hangs under a Cron drain fails rather than looks interrupted.
const defaultWorkerTimeout = 4 * time.Minute
