package jobs_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/jobs"
)

// fakeStore is an in-memory JobExec + Transactor for Engine unit tests.
type fakeStore struct {
	mu sync.Mutex

	jobs      map[string]*domain.Job
	schedules map[string]*domain.JobSchedule

	takes      []takeCall
	heartbeats []hbCall
	completes  []tokenCall
	fails      []failCall

	takeHook         func(names []string)            // optional; called under lock before claiming
	takeDBNow        *time.Time                      // optional override for Take's returned DB clock
	heartbeatHook    func(ctx context.Context) error // optional; runs before recording Heartbeat
	heartbeatApplied bool                            // when false after hook, Heartbeat returns applied=false
	completeHook     func()                          // optional; runs under lock before Complete body
	completeErr      error                           // optional; returned from Complete when set
}

type takeCall struct {
	Limit   int
	LeaseBy string
	Names   []string
}

type hbCall struct {
	ID, Token string
}

type tokenCall struct {
	ID, Token string
}

type failCall struct {
	ID, Token string
	Cause     error
	Backoff   time.Duration
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		jobs:             make(map[string]*domain.Job),
		schedules:        make(map[string]*domain.JobSchedule),
		heartbeatApplied: true,
	}
}

func (f *fakeStore) Transaction(ctx context.Context, fn func(context.Context, jobs.JobExec) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return fn(ctx, f)
}

func (f *fakeStore) enqueue(job *domain.Job) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := *job
	if cp.Status == "" {
		cp.Status = domain.JobStatusPending
	}
	f.jobs[cp.ID] = &cp
}

func (f *fakeStore) Take(ctx context.Context, limit int, leaseBy string, leaseFor time.Duration, names []string) ([]domain.TakeResult, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.takes = append(f.takes, takeCall{Limit: limit, LeaseBy: leaseBy, Names: append([]string(nil), names...)})
	if f.takeHook != nil {
		f.takeHook(names)
	}
	allow := map[string]struct{}{}
	for _, n := range names {
		allow[n] = struct{}{}
	}
	now := time.Now().UTC()
	var out []domain.TakeResult
	for _, job := range f.jobs {
		if len(out) >= limit {
			break
		}
		if job.Status == domain.JobStatusDone || job.Status == domain.JobStatusDead {
			continue
		}
		// Match production: skip live leases before past-not_after expiry.
		if job.Status == domain.JobStatusLeased && job.LeaseUntil != nil && job.LeaseUntil.After(now) {
			continue
		}
		if job.NotAfter != nil && !job.NotAfter.After(now) {
			job.Status = domain.JobStatusDead
			completed := now
			job.CompletedAt = &completed
			job.LeaseToken = nil
			job.LeaseUntil = nil
			job.LeaseBy = nil
			out = append(out, domain.TakeResult{
				Job:        cloneJob(job),
				DeadOnTake: true,
			})
			continue
		}
		if len(allow) == 0 {
			continue
		}
		if _, ok := allow[job.Name]; !ok {
			continue
		}
		if job.RunAt.After(now) {
			continue
		}
		token := "tok-" + job.ID + "-" + now.Format("150405.000")
		until := now.Add(leaseFor)
		by := leaseBy
		job.Status = domain.JobStatusLeased
		job.LeaseToken = &token
		job.LeaseUntil = &until
		job.LeaseBy = &by
		out = append(out, domain.TakeResult{
			Job:        cloneJob(job),
			LeaseToken: token,
		})
	}
	dbNow := now
	if f.takeDBNow != nil {
		dbNow = *f.takeDBNow
	}
	return out, dbNow, nil
}

func (f *fakeStore) Heartbeat(ctx context.Context, id, leaseToken string, leaseFor time.Duration) (bool, error) {
	if f.heartbeatHook != nil {
		if err := f.heartbeatHook(ctx); err != nil {
			return false, err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.heartbeats = append(f.heartbeats, hbCall{ID: id, Token: leaseToken})
	if !f.heartbeatApplied {
		return false, nil
	}
	job, ok := f.jobs[id]
	if !ok || job.LeaseToken == nil || *job.LeaseToken != leaseToken {
		return false, nil
	}
	if job.LeaseUntil != nil && !job.LeaseUntil.After(time.Now().UTC()) {
		return false, nil
	}
	until := time.Now().UTC().Add(leaseFor)
	job.LeaseUntil = &until
	return true, nil
}

func (f *fakeStore) Complete(ctx context.Context, id, leaseToken string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.completeHook != nil {
		f.completeHook()
	}
	f.completes = append(f.completes, tokenCall{ID: id, Token: leaseToken})
	if f.completeErr != nil {
		return false, f.completeErr
	}
	job, ok := f.jobs[id]
	if !ok || job.LeaseToken == nil || *job.LeaseToken != leaseToken {
		return false, nil
	}
	job.Status = domain.JobStatusDone
	now := time.Now().UTC()
	job.CompletedAt = &now
	job.Attempt = 0
	job.LeaseToken = nil
	job.LeaseUntil = nil
	job.LeaseBy = nil
	return true, nil
}

func (f *fakeStore) Fail(ctx context.Context, id, leaseToken string, cause error, backoff time.Duration) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fails = append(f.fails, failCall{ID: id, Token: leaseToken, Cause: cause, Backoff: backoff})
	job, ok := f.jobs[id]
	if !ok || job.LeaseToken == nil || *job.LeaseToken != leaseToken {
		return false, nil
	}
	job.Attempt++
	msg := ""
	if cause != nil {
		msg = cause.Error()
	}
	job.LastError = &msg
	job.LeaseToken = nil
	job.LeaseUntil = nil
	job.LeaseBy = nil
	if job.MaxAttempts > 0 && job.Attempt >= job.MaxAttempts {
		job.Status = domain.JobStatusDead
		now := time.Now().UTC()
		job.CompletedAt = &now
		return true, nil
	}
	job.Status = domain.JobStatusPending
	job.RunAt = time.Now().UTC().Add(backoff)
	return true, nil
}

func (f *fakeStore) DeleteCompleted(ctx context.Context, completedBefore time.Time) (int64, error) {
	return 0, nil
}

func cloneJob(j *domain.Job) *domain.Job {
	cp := *j
	if j.Payload != nil {
		cp.Payload = append([]byte(nil), j.Payload...)
	}
	return &cp
}

func (f *fakeStore) snapshotTakes() []takeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]takeCall, len(f.takes))
	copy(out, f.takes)
	return out
}

func (f *fakeStore) snapshotCompletes() []tokenCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]tokenCall, len(f.completes))
	copy(out, f.completes)
	return out
}

func (f *fakeStore) snapshotFails() []failCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]failCall, len(f.fails))
	copy(out, f.fails)
	return out
}

func (f *fakeStore) snapshotHeartbeats() []hbCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]hbCall, len(f.heartbeats))
	copy(out, f.heartbeats)
	return out
}

func (f *fakeStore) jobStatus(id string) domain.JobStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.jobs[id].Status
}

func (f *fakeStore) pendingDueCount(name string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now().UTC()
	n := 0
	for _, j := range f.jobs {
		if j.Name == name && j.Status == domain.JobStatusPending && !j.RunAt.After(now) {
			n++
		}
	}
	return n
}

func testConfig(overrides ...func(*jobs.Config)) jobs.Config {
	cfg := jobs.DefaultConfig()
	cfg.PollInterval = 20 * time.Millisecond
	cfg.HeartbeatInterval = 15 * time.Millisecond
	// lease >= heartbeat + 1s (Engine floor).
	cfg.LeaseDuration = time.Second + 50*time.Millisecond
	for _, o := range overrides {
		o(&cfg)
	}
	return cfg
}

func TestRegisterWorker_NoStorage(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	eng := jobs.New(store, testConfig())
	require.NoError(t, eng.RegisterWorker("w1", "sessions.gc", func(context.Context, jobs.Work) error {
		return nil
	}, jobs.WorkerOpts{}))
	assert.True(t, eng.HasHandler("sessions.gc"))
	assert.Empty(t, store.snapshotTakes())
	assert.Empty(t, store.snapshotCompletes())
	assert.Empty(t, store.snapshotFails())
}

func TestRunDueOnce_CompleteWriteErrorStillCounts(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	store.enqueue(&domain.Job{
		ID: "job_complete_err", Name: "probe.ok",
		RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
	})
	store.completeErr = errors.New("complete write failed")
	var calls atomic.Int32
	eng := jobs.New(store, testConfig())
	require.NoError(t, eng.RegisterWorker("w", "probe.ok", func(context.Context, jobs.Work) error {
		calls.Add(1)
		return nil
	}, jobs.WorkerOpts{}))

	ran, err := eng.RunDueOnce(t.Context(), 1)
	assert.Equal(t, 1, ran, "finished Perform must count even when Complete write fails")
	assert.Equal(t, int32(1), calls.Load())
	require.Error(t, err)
	assert.ErrorContains(t, err, "complete write failed")
}

func TestWakeInterrupted_JoinWithFailureStillFails(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	store.enqueue(&domain.Job{
		ID: "job_join_wake", Name: "probe.join",
		RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
	})
	writeErr := errors.New("handler write failed")
	started := make(chan struct{})
	eng := jobs.New(store, testConfig())
	require.NoError(t, eng.RegisterWorker("w", "probe.join", func(ctx context.Context, _ jobs.Work) error {
		close(started)
		<-ctx.Done()
		return errors.Join(writeErr, ctx.Err())
	}, jobs.WorkerOpts{}))

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	var ran int
	var runErr error
	go func() {
		defer close(done)
		ran, runErr = eng.RunDueOnce(ctx, 1)
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("handler did not start")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RunDueOnce hung after cancel")
	}
	require.NoError(t, runErr)
	assert.Equal(t, 1, ran)
	require.Len(t, store.snapshotFails(), 1, "Join(writeErr, wakeErr) must Fail")
	assert.ErrorIs(t, store.snapshotFails()[0].Cause, writeErr)
}

func TestRunDueOnce_CompleteSuccess(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	store.enqueue(&domain.Job{
		ID: "job_ok", Name: "probe.ok",
		RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
	})
	var calls atomic.Int32
	eng := jobs.New(store, testConfig())
	require.NoError(t, eng.RegisterWorker("w", "probe.ok", func(context.Context, jobs.Work) error {
		calls.Add(1)
		return nil
	}, jobs.WorkerOpts{}))

	ran, err := eng.RunDueOnce(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, 1, ran)
	assert.Equal(t, int32(1), calls.Load())
	completes := store.snapshotCompletes()
	require.Len(t, completes, 1)
	assert.Equal(t, "job_ok", completes[0].ID)
	assert.NotEmpty(t, completes[0].Token)
	takes := store.snapshotTakes()
	require.NotEmpty(t, takes)
	assert.Equal(t, []string{"probe.ok"}, takes[0].Names)
	assert.Equal(t, domain.JobStatusDone, store.jobStatus("job_ok"))
}

func TestRunDueOnce_HandlerErrorFails(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	store.enqueue(&domain.Job{
		ID: "job_fail", Name: "probe.fail",
		RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
	})
	eng := jobs.New(store, testConfig())
	require.NoError(t, eng.RegisterWorker("w", "probe.fail", func(context.Context, jobs.Work) error {
		return errors.New("boom")
	}, jobs.WorkerOpts{}))

	ran, err := eng.RunDueOnce(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, 1, ran)
	fails := store.snapshotFails()
	require.Len(t, fails, 1)
	assert.Equal(t, "job_fail", fails[0].ID)
	assert.NotEmpty(t, fails[0].Token)
	assert.EqualError(t, fails[0].Cause, "boom")
	assert.Equal(t, domain.JobStatusPending, store.jobStatus("job_fail"))
	store.mu.Lock()
	assert.True(t, store.jobs["job_fail"].RunAt.After(time.Now().UTC().Add(-time.Second)))
	store.mu.Unlock()
}

func TestRunDueOnce_HeartbeatDuringSlowPerform(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	store.enqueue(&domain.Job{
		ID: "job_slow", Name: "probe.slow",
		RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
	})
	entered := make(chan struct{})
	store.heartbeatHook = func(ctx context.Context) error {
		select {
		case <-entered:
		default:
			close(entered)
		}
		return nil
	}
	eng := jobs.New(store, testConfig(func(c *jobs.Config) {
		c.HeartbeatInterval = 10 * time.Millisecond
	}))
	require.NoError(t, eng.RegisterWorker("w", "probe.slow", func(ctx context.Context, _ jobs.Work) error {
		select {
		case <-entered:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
			return errors.New("heartbeat never entered")
		}
	}, jobs.WorkerOpts{}))

	ran, err := eng.RunDueOnce(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, 1, ran)
	hbs := store.snapshotHeartbeats()
	require.NotEmpty(t, hbs, "expected at least one Heartbeat during slow Perform")
	completes := store.snapshotCompletes()
	require.Len(t, completes, 1)
	assert.Equal(t, completes[0].Token, hbs[0].Token)
}

func TestRunDueOnce_HeartbeatStopCancelsBeforeComplete(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	store.enqueue(&domain.Job{
		ID: "job_hb_cancel", Name: "probe.hb",
		RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
	})

	var inFlight atomic.Int32
	entered := make(chan struct{})
	hbDone := make(chan error, 1)
	store.heartbeatHook = func(ctx context.Context) error {
		inFlight.Add(1)
		defer inFlight.Add(-1)
		select {
		case <-entered:
		default:
			close(entered)
		}
		<-ctx.Done()
		err := ctx.Err()
		select {
		case hbDone <- err:
		default:
		}
		return err
	}
	store.completeHook = func() {
		assert.Equal(t, int32(0), inFlight.Load(), "Complete must not run while Heartbeat is still in flight")
	}

	eng := jobs.New(store, testConfig(func(c *jobs.Config) {
		c.HeartbeatInterval = 5 * time.Millisecond
	}))
	require.NoError(t, eng.RegisterWorker("w", "probe.hb", func(ctx context.Context, _ jobs.Work) error {
		select {
		case <-entered:
		case <-time.After(time.Second):
			return errors.New("heartbeat never entered")
		case <-ctx.Done():
			return ctx.Err()
		}
		return nil
	}, jobs.WorkerOpts{}))

	ran, err := eng.RunDueOnce(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, 1, ran)
	require.Len(t, store.snapshotCompletes(), 1)
	assert.Equal(t, int32(0), inFlight.Load())
	select {
	case got := <-hbDone:
		assert.ErrorIs(t, got, context.Canceled, "hbStop must cancel the heartbeat, not only wait out its tick deadline")
	case <-time.After(time.Second):
		t.Fatal("heartbeat hook did not finish")
	}
}

func TestRunDueOnce_EmptyAllowlistDoesNotSteal(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	store.enqueue(&domain.Job{
		ID: "job_future", Name: "future.job",
		RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5, Attempt: 0,
	})
	eng := jobs.New(store, testConfig())
	// No RegisterWorker — allowlist empty.

	ran, err := eng.RunDueOnce(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, 0, ran)
	takes := store.snapshotTakes()
	require.Len(t, takes, 1)
	assert.Nil(t, takes[0].Names)
	assert.Empty(t, store.snapshotFails())
	assert.Empty(t, store.snapshotCompletes())
	assert.Equal(t, domain.JobStatusPending, store.jobStatus("job_future"))
}

func TestRunDueOnce_UnknownNameNotInAllowlist(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	store.enqueue(&domain.Job{
		ID: "job_future", Name: "future.job",
		RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
	})
	store.enqueue(&domain.Job{
		ID: "job_ok", Name: "probe.ok",
		RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
	})
	eng := jobs.New(store, testConfig())
	require.NoError(t, eng.RegisterWorker("w", "probe.ok", func(context.Context, jobs.Work) error {
		return nil
	}, jobs.WorkerOpts{}))

	ran, err := eng.RunDueOnce(t.Context(), 5)
	require.NoError(t, err)
	assert.Equal(t, 1, ran)
	takes := store.snapshotTakes()
	require.NotEmpty(t, takes)
	assert.Equal(t, []string{"probe.ok"}, takes[0].Names)
	assert.Equal(t, domain.JobStatusPending, store.jobStatus("job_future"))
	assert.Equal(t, domain.JobStatusDone, store.jobStatus("job_ok"))
}

func TestRunDueOnce_PostTakeNotAfterSkipsPerform(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	// DB clock at Take is still before NotAfter; elapsed since Take crosses it.
	// Without the elapsed term, performOne would start the handler.
	soon := time.Now().UTC().Add(time.Hour)
	store.enqueue(&domain.Job{
		ID: "job_dispatch_expire", Name: "probe.ok",
		RunAt: time.Now().UTC().Add(-time.Second), NotAfter: &soon, MaxAttempts: 5,
	})
	beforeNotAfter := soon.Add(-time.Minute)
	store.takeDBNow = &beforeNotAfter
	restore := jobs.SwapSinceForTest(func(time.Time) time.Duration {
		return 2 * time.Hour
	})
	t.Cleanup(restore)

	var calls atomic.Int32
	eng := jobs.New(store, testConfig())
	require.NoError(t, eng.RegisterWorker("w", "probe.ok", func(context.Context, jobs.Work) error {
		calls.Add(1)
		return nil
	}, jobs.WorkerOpts{}))

	ran, err := eng.RunDueOnce(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, 0, ran, "post-take not_after must not count as Perform")
	assert.Equal(t, int32(0), calls.Load())
	assert.Equal(t, domain.JobStatusLeased, store.jobStatus("job_dispatch_expire"), "skip leaves lease for reclaim/Take expire")
	assert.Empty(t, store.snapshotCompletes())
	assert.Empty(t, store.snapshotFails())
}

func TestRunDueOnce_HeartbeatMissCancelsPerform(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	store.enqueue(&domain.Job{
		ID: "job_hb_miss", Name: "probe.hbmiss",
		RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
	})
	store.heartbeatApplied = false

	canceled := make(chan struct{})
	eng := jobs.New(store, testConfig(func(c *jobs.Config) {
		c.HeartbeatInterval = 10 * time.Millisecond
	}))
	require.NoError(t, eng.RegisterWorker("w", "probe.hbmiss", func(ctx context.Context, _ jobs.Work) error {
		select {
		case <-ctx.Done():
			close(canceled)
			return ctx.Err()
		case <-time.After(2 * time.Second):
			return errors.New("handler was not canceled on heartbeat miss")
		}
	}, jobs.WorkerOpts{}))

	ran, err := eng.RunDueOnce(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, 1, ran)
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("expected Perform ctx cancel after Heartbeat applied=false")
	}
	assert.Empty(t, store.snapshotFails(), "lease loss must not Fail")
	assert.Empty(t, store.snapshotCompletes())
	assert.Equal(t, domain.JobStatusLeased, store.jobStatus("job_hb_miss"), "leave lease for reclaim")
}

func TestRunDueOnce_LeaseLostWinsOverStickyTimeoutCause(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	store.enqueue(&domain.Job{
		ID: "job_hb_after_timeout", Name: "probe.timeout_hb",
		RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
	})
	// Keep Perform alive until Heartbeat enters; then wait until the handler
	// observes WorkerOpts.Timeout so WithTimeoutCause sticks before applied=false.
	hbEntered := make(chan struct{})
	timeoutSeen := make(chan struct{})
	store.heartbeatHook = func(context.Context) error {
		select {
		case <-hbEntered:
		default:
			close(hbEntered)
		}
		select {
		case <-timeoutSeen:
		case <-time.After(2 * time.Second):
			return errors.New("handler did not observe timeout before heartbeat miss")
		}
		return nil
	}
	store.heartbeatApplied = false

	eng := jobs.New(store, testConfig(func(c *jobs.Config) {
		c.HeartbeatInterval = 5 * time.Millisecond
	}))
	require.NoError(t, eng.RegisterWorker("w", "probe.timeout_hb", func(ctx context.Context, _ jobs.Work) error {
		select {
		case <-hbEntered:
		case <-time.After(2 * time.Second):
			return errors.New("heartbeat hook did not enter before handler waited")
		}
		<-ctx.Done()
		select {
		case <-timeoutSeen:
		default:
			close(timeoutSeen)
		}
		return ctx.Err()
	}, jobs.WorkerOpts{Timeout: 15 * time.Millisecond}))

	ran, err := eng.RunDueOnce(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, 1, ran)
	assert.Empty(t, store.snapshotFails(), "lease-lost after sticky timeout must not Fail")
	assert.Empty(t, store.snapshotCompletes())
	assert.Equal(t, domain.JobStatusLeased, store.jobStatus("job_hb_after_timeout"))
}

func TestRunDueOnce_DeadOnTakeSkipsPerform(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	past := time.Now().UTC().Add(-time.Minute)
	store.enqueue(&domain.Job{
		ID: "job_expired", Name: "probe.ok",
		RunAt: time.Now().UTC().Add(-time.Hour), NotAfter: &past, MaxAttempts: 5,
	})
	var calls atomic.Int32
	eng := jobs.New(store, testConfig())
	require.NoError(t, eng.RegisterWorker("w", "probe.ok", func(context.Context, jobs.Work) error {
		calls.Add(1)
		return nil
	}, jobs.WorkerOpts{}))

	ran, err := eng.RunDueOnce(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, 0, ran)
	assert.Equal(t, int32(0), calls.Load())
	assert.Empty(t, store.snapshotCompletes())
	assert.Empty(t, store.snapshotFails())
	assert.Equal(t, domain.JobStatusDead, store.jobStatus("job_expired"))
}

func TestRunDueOnce_BudgetStop(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	for i := range 5 {
		store.enqueue(&domain.Job{
			ID: fmt.Sprintf("job_%d", i), Name: "probe.ok",
			RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
		})
	}
	var calls atomic.Int32
	eng := jobs.New(store, testConfig(func(c *jobs.Config) {
		c.TakeBatchSize = 1
	}))
	require.NoError(t, eng.RegisterWorker("w", "probe.ok", func(context.Context, jobs.Work) error {
		calls.Add(1)
		return nil
	}, jobs.WorkerOpts{}))

	ran, err := eng.RunDueOnce(t.Context(), 2)
	require.NoError(t, err)
	assert.Equal(t, 2, ran)
	assert.Equal(t, int32(2), calls.Load())
	assert.Equal(t, 3, store.pendingDueCount("probe.ok"))
}

func TestRunDueOnce_ContextCancel(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	for i := range 10 {
		store.enqueue(&domain.Job{
			ID: fmt.Sprintf("job_%d", i), Name: "probe.slow",
			RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
		})
	}
	started := make(chan struct{})
	eng := jobs.New(store, testConfig(func(c *jobs.Config) {
		c.TakeBatchSize = 1
	}))
	require.NoError(t, eng.RegisterWorker("w", "probe.slow", func(ctx context.Context, _ jobs.Work) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}, jobs.WorkerOpts{}))

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	var ran int
	var runErr error
	go func() {
		defer close(done)
		ran, runErr = eng.RunDueOnce(ctx, 100)
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("handler did not start")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RunDueOnce hung after cancel")
	}
	assert.ErrorIs(t, runErr, context.Canceled)
	assert.Equal(t, 0, ran, "interrupted Perform must not count as ran")
	assert.Empty(t, store.snapshotFails(), "wake cancel must not Fail / burn attempts")
	var leased int
	for i := range 10 {
		if store.jobStatus(fmt.Sprintf("job_%d", i)) == domain.JobStatusLeased {
			leased++
		}
	}
	assert.Equal(t, 1, leased, "interrupted Perform must leave its lease for reclaim after expiry")
	takesAfter := len(store.snapshotTakes())
	time.Sleep(30 * time.Millisecond)
	assert.Equal(t, takesAfter, len(store.snapshotTakes()), "no new Take after cancel returned")
}

func TestRunDueOnce_WorkerTimeoutStillFails(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	store.enqueue(&domain.Job{
		ID: "job_timeout", Name: "probe.timeout",
		RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
	})
	eng := jobs.New(store, testConfig())
	require.NoError(t, eng.RegisterWorker("w", "probe.timeout", func(ctx context.Context, _ jobs.Work) error {
		<-ctx.Done()
		return ctx.Err()
	}, jobs.WorkerOpts{Timeout: 20 * time.Millisecond}))

	ran, err := eng.RunDueOnce(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, 1, ran)
	require.Len(t, store.snapshotFails(), 1, "handler deadline with live wake must Fail")
}

func TestRunDueOnce_WorkerTimeoutFailsDespiteLateParentCancel(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	store.enqueue(&domain.Job{
		ID: "job_timeout_race", Name: "probe.timeout",
		RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
	})
	parent, cancelParent := context.WithCancel(t.Context())
	defer cancelParent()

	timedOut := make(chan struct{})
	eng := jobs.New(store, testConfig())
	require.NoError(t, eng.RegisterWorker("w", "probe.timeout", func(ctx context.Context, _ jobs.Work) error {
		<-ctx.Done()
		close(timedOut)
		// Parent cancels after worker timeout fired; cause must still be timeout → Fail.
		cancelParent()
		time.Sleep(5 * time.Millisecond)
		return ctx.Err()
	}, jobs.WorkerOpts{Timeout: 20 * time.Millisecond}))

	ran, err := eng.RunDueOnce(parent, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, ran)
	select {
	case <-timedOut:
	default:
		t.Fatal("handler did not observe timeout")
	}
	require.Len(t, store.snapshotFails(), 1, "worker timeout cause must Fail even if parent cancels afterward")
}

func TestRunDueOnce_ConcurrencySerializesTakes(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	for i := range 2 {
		store.enqueue(&domain.Job{
			ID: fmt.Sprintf("job_conc_%d", i), Name: "probe.slow",
			RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
		})
	}
	var concurrent atomic.Int32
	var maxConcurrent atomic.Int32
	started := make(chan struct{}, 2)
	release := make(chan struct{})

	eng := jobs.New(store, testConfig(func(c *jobs.Config) {
		c.Concurrency = 1
	}))
	require.NoError(t, eng.RegisterWorker("w", "probe.slow", func(ctx context.Context, _ jobs.Work) error {
		n := concurrent.Add(1)
		for {
			old := maxConcurrent.Load()
			if n <= old || maxConcurrent.CompareAndSwap(old, n) {
				break
			}
		}
		started <- struct{}{}
		<-release
		concurrent.Add(-1)
		return nil
	}, jobs.WorkerOpts{}))

	var wg sync.WaitGroup
	wg.Add(2)
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			defer wg.Done()
			_, err := eng.RunDueOnce(t.Context(), 1)
			errs <- err
		}()
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first Perform did not start")
	}
	time.Sleep(30 * time.Millisecond)
	assert.Equal(t, 1, len(store.snapshotTakes()), "second drain must not Take while first holds the slot")
	assert.Equal(t, int32(1), maxConcurrent.Load(), "Concurrency=1 must not run two Performs at once")
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	assert.Equal(t, int32(1), maxConcurrent.Load())
	assert.Equal(t, 2, len(store.snapshotTakes()), "second Take proceeds after the first Perform releases the slot")
}

func TestClose_WaitsAdmittedDrainInTake(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	store.enqueue(&domain.Job{
		ID: "job_close_take", Name: "probe.slow",
		RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
	})

	inTake := make(chan struct{})
	unblockTake := make(chan struct{})
	store.takeHook = func([]string) {
		select {
		case <-inTake:
		default:
			close(inTake)
		}
		<-unblockTake
	}

	eng := jobs.New(store, testConfig(func(c *jobs.Config) {
		c.TriggerSecret = "secret" // no poll; Close waits drains only
	}))
	require.NoError(t, eng.RegisterWorker("w", "probe.slow", func(context.Context, jobs.Work) error {
		return nil
	}, jobs.WorkerOpts{}))
	require.NoError(t, eng.Start(t.Context()))

	done := make(chan error, 1)
	go func() {
		_, err := eng.RunDueOnce(t.Context(), 1)
		done <- err
	}()
	select {
	case <-inTake:
	case <-time.After(2 * time.Second):
		t.Fatal("Take did not start")
	}

	closeFinished := make(chan error, 1)
	go func() {
		closeCtx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		closeFinished <- eng.Close(closeCtx)
	}()
	require.Eventually(t, func() bool {
		// budget 0: closed check without acquiring a concurrency slot (first drain holds it).
		_, err := eng.RunDueOnce(t.Context(), 0)
		return errors.Is(err, jobs.ErrEngineClosed)
	}, time.Second, 5*time.Millisecond, "Close must refuse new admits before Take unblocks")
	select {
	case err := <-closeFinished:
		t.Fatalf("Close returned while drain still in Take: %v", err)
	default:
	}
	close(unblockTake)
	require.NoError(t, <-done)
	require.NoError(t, <-closeFinished)
	require.Len(t, store.snapshotCompletes(), 1)
}

func TestStartClose_ProcessesAndStops(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	var calls atomic.Int32
	eng := jobs.New(store, testConfig(func(c *jobs.Config) {
		c.PollInterval = 15 * time.Millisecond
	}))
	require.NoError(t, eng.RegisterWorker("w", "probe.ok", func(context.Context, jobs.Work) error {
		calls.Add(1)
		return nil
	}, jobs.WorkerOpts{}))

	require.NoError(t, eng.Start(t.Context()))
	t.Cleanup(func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = eng.Close(closeCtx)
	})
	store.enqueue(&domain.Job{
		ID: "job_poll", Name: "probe.ok",
		RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
	})

	require.Eventually(t, func() bool {
		return calls.Load() >= 1 && store.jobStatus("job_poll") == domain.JobStatusDone
	}, 2*time.Second, 10*time.Millisecond)

	closeCtx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	require.NoError(t, eng.Close(closeCtx))

	takesAtClose := len(store.snapshotTakes())
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, takesAtClose, len(store.snapshotTakes()), "poll loop stopped after Close")
}

func TestStart_SkippedWhenTriggerSecretSet(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	eng := jobs.New(store, testConfig(func(c *jobs.Config) {
		c.TriggerSecret = "super-secret-trigger"
		c.PollInterval = 5 * time.Millisecond
	}))
	require.NoError(t, eng.RegisterWorker("w", "probe.ok", func(context.Context, jobs.Work) error {
		return nil
	}, jobs.WorkerOpts{}))
	store.enqueue(&domain.Job{
		ID: "job_cron", Name: "probe.ok",
		RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
	})
	require.NoError(t, eng.Start(t.Context()))
	t.Cleanup(func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = eng.Close(closeCtx)
	})
	time.Sleep(40 * time.Millisecond)
	assert.Empty(t, store.snapshotTakes(), "poll must not run when trigger_secret is set")
	closeCtx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	require.NoError(t, eng.Close(closeCtx))
}

func TestDefaultConfig(t *testing.T) {
	t.Parallel()
	cfg := jobs.DefaultConfig()
	assert.Equal(t, 1, cfg.Concurrency)
	assert.Equal(t, time.Second, cfg.PollInterval)
	assert.Equal(t, 1, cfg.TakeBatchSize)
	assert.Equal(t, 30*time.Second, cfg.LeaseDuration)
	assert.Equal(t, 10*time.Second, cfg.HeartbeatInterval)
	assert.Equal(t, 5, cfg.MaxAttempts)
	assert.Equal(t, time.Hour, cfg.BackoffCap)
	assert.Equal(t, 7*24*time.Hour, cfg.Retain)
}

func TestStart_RejectsHeartbeatNotLessThanLease(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	eng := jobs.New(store, testConfig(func(c *jobs.Config) {
		c.HeartbeatInterval = 200 * time.Millisecond
		c.LeaseDuration = 200 * time.Millisecond
	}))
	err := eng.Start(t.Context())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "lease_duration")
	assert.Contains(t, err.Error(), "heartbeat_interval")
}

func TestStart_RejectsLeaseWithoutOneSecondMargin(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	// HB < lease, but lease < HB+1s — must still reject.
	eng := jobs.New(store, testConfig(func(c *jobs.Config) {
		c.HeartbeatInterval = 500 * time.Millisecond
		c.LeaseDuration = time.Second
	}))
	err := eng.Start(t.Context())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "lease_duration")
}

func TestStart_RejectsHeartbeatOverflowMargin(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	// Addition of margin would wrap; subtraction form must still reject.
	eng := jobs.New(store, testConfig(func(c *jobs.Config) {
		c.LeaseDuration = 30 * time.Second
		c.HeartbeatInterval = time.Duration(1<<63 - 1)
	}))
	err := eng.Start(t.Context())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "lease_duration")
}

func TestRunDueOnce_HandlerOwnDeadlineStillFails(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	store.enqueue(&domain.Job{
		ID: "job_own_deadline", Name: "probe.deadline",
		RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
	})
	eng := jobs.New(store, testConfig())
	require.NoError(t, eng.RegisterWorker("w", "probe.deadline", func(ctx context.Context, _ jobs.Work) error {
		dctx, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
		defer cancel()
		<-dctx.Done()
		return dctx.Err() // DeadlineExceeded while wake parent is still live
	}, jobs.WorkerOpts{}))

	ran, err := eng.RunDueOnce(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, 1, ran)
	require.Len(t, store.snapshotFails(), 1, "handler-local deadline must Fail when wake is live")
}

func TestClose_Idempotent(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	eng := jobs.New(store, testConfig(func(c *jobs.Config) {
		c.TriggerSecret = "secret"
	}))
	require.NoError(t, eng.Start(t.Context()))
	closeCtx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	require.NoError(t, eng.Close(closeCtx))
	require.NoError(t, eng.Close(closeCtx))
}

func TestRunDueOnce_PanicFailsAndFreesTheSlot(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	for _, name := range []string{"probe.panic", "probe.ok"} {
		store.enqueue(&domain.Job{
			ID: "job_" + name, Name: name,
			RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
		})
	}
	eng := jobs.New(store, testConfig())
	require.NoError(t, eng.RegisterWorker("w", "probe.panic", func(context.Context, jobs.Work) error {
		panic("boom")
	}, jobs.WorkerOpts{}))
	require.NoError(t, eng.RegisterWorker("w", "probe.ok", func(context.Context, jobs.Work) error {
		return nil
	}, jobs.WorkerOpts{}))

	var logs bytes.Buffer
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ctx = zlog.WithLoggingContext(ctx, slog.New(slog.NewJSONHandler(&logs, nil)))
	for range 2 {
		ran, err := eng.RunDueOnce(ctx, 1)
		require.NoError(t, err, "a panic gives the concurrency slot back")
		assert.Equal(t, 1, ran)
	}

	fails := store.snapshotFails()
	require.Len(t, fails, 1)
	assert.ErrorContains(t, fails[0].Cause, "panic: boom")
	assert.Equal(t, domain.JobStatusPending, store.jobStatus("job_probe.panic"), "a panic is one failed attempt")
	assert.Equal(t, domain.JobStatusDone, store.jobStatus("job_probe.ok"))
	assert.Equal(t, 1, strings.Count(logs.String(), `"level":"ERROR"`), logs.String())
	assert.Contains(t, logs.String(), "panic: boom")
}

func TestRunDueOnce_DefaultTimeoutEndsAStuckJob(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := newFakeStore()
		store.enqueue(&domain.Job{
			ID: "job_stuck", Name: "probe.stuck",
			RunAt: time.Now().UTC().Add(-time.Second), MaxAttempts: 5,
		})
		eng := jobs.New(store, testConfig())
		require.NoError(t, eng.RegisterWorker("w", "probe.stuck", func(ctx context.Context, _ jobs.Work) error {
			<-ctx.Done()
			return ctx.Err()
		}, jobs.WorkerOpts{}))

		start := time.Now()
		ran, err := eng.RunDueOnce(t.Context(), 1)
		require.NoError(t, err)
		assert.Equal(t, 1, ran)
		assert.Equal(t, 4*time.Minute, time.Since(start))
		fails := store.snapshotFails()
		require.Len(t, fails, 1)
		assert.ErrorContains(t, fails[0].Cause, "worker timeout after 4m0s")
	})
}
