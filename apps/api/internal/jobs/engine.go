package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/errreport"
	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/service"
)

// JobExec is the Engine-facing subset of service.JobStatements. Engine opens
// the transaction; statements stay tx-passive.
type JobExec interface {
	Take(ctx context.Context, limit int, leaseBy string, leaseFor time.Duration, names []string) (results []domain.TakeResult, now time.Time, err error)
	Heartbeat(ctx context.Context, id, leaseToken string, leaseFor time.Duration) (applied bool, err error)
	Complete(ctx context.Context, id, leaseToken string) (applied bool, err error)
	Fail(ctx context.Context, id, leaseToken string, cause error, backoff time.Duration) (applied bool, err error)
	DeleteCompleted(ctx context.Context, completedBefore time.Time) (int64, error)
}

// Transactor opens read/write transactions for Engine-owned JobExec calls.
type Transactor interface {
	Transaction(ctx context.Context, fn func(ctx context.Context, stmts JobExec) error) error
}

// directExec lets PoolTransactor expose non-transactional statements to Engine
// for calls that are already a single atomic SQL statement (or manage their
// own transaction). Exported Transactor stays unchanged for test doubles.
type directExec interface {
	Direct() JobExec
}

// PoolTransactor adapts service.Pool to Transactor.
func PoolTransactor(pool service.Pool) Transactor {
	return poolTx{pool: pool}
}

type poolTx struct {
	pool service.Pool
}

func (p poolTx) Transaction(ctx context.Context, fn func(ctx context.Context, stmts JobExec) error) error {
	return p.pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
		return fn(ctx, tx.Statements())
	})
}

func (p poolTx) Direct() JobExec {
	return p.pool.Statements()
}

type registered struct {
	workerID string
	fn       Handler
	opts     WorkerOpts
}

// perform runs the handler and returns its panic as an error, so a job that
// panics fails like one that returns an error: the process, its other jobs and
// the requests it serves go on.
func (r registered) perform(ctx context.Context, work Work) (err error) {
	defer func() {
		if p := recover(); p != nil {
			pe := errreport.NewPanic(p)
			err = domain.ErrInternal(pe).WithMessage(pe.Error())
		}
	}()
	return r.fn(ctx, work)
}

// errWorkerTimeout is the context cause for WorkerOpts.Timeout so a timeout
// that fires before parent cancel still reaches Fail (wakeInterrupted).
var errWorkerTimeout = errors.New("jobs: worker timeout")

// errLeaseLost is the context cause when Heartbeat returns applied=false so
// Perform stops cooperatively without Fail (Complete/Fail stay token-fenced).
var errLeaseLost = errors.New("jobs: lease lost")

// ErrEngineClosed is returned when RunDueOnce is refused after Close.
var ErrEngineClosed = errors.New("jobs: engine closed")

// Engine is the shared jobs runtime: RegisterWorker, Start/Close poll, and
// RunDueOnce drain (ADR 065).
// Review: zlog + lease_token debug tracing.
type Engine struct {
	db  Transactor
	cfg Config

	mu       sync.RWMutex
	handlers map[string]registered

	startOnce sync.Once
	closeOnce sync.Once
	stop      chan struct{}
	done      chan struct{}

	runMu     sync.Mutex
	runCancel context.CancelFunc
	inflight  sync.WaitGroup

	// slots bounds simultaneous Takes/Performs process-wide (poll + drain).
	slots chan struct{}

	// admitMu + closed + drains: Close refuses new drains and waits admitted ones
	// through their final outcome write (covers Take before inflight.Add).
	admitMu sync.Mutex
	closed  bool
	drains  sync.WaitGroup
}

// New builds an Engine. db is typically PoolTransactor(pool).
func New(db Transactor, cfg Config) *Engine {
	cfg = applyDefaults(cfg)
	return &Engine{
		db:       db,
		cfg:      cfg,
		handlers: make(map[string]registered),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
		slots:    make(chan struct{}, cfg.Concurrency),
	}
}

// RegisterWorker binds an in-process handler for jobName. It does not touch
// storage; call SetPeriodic separately for periodic sweeps.
func (e *Engine) RegisterWorker(workerID, jobName string, fn Handler, opts WorkerOpts) error {
	if jobName == "" {
		return errors.New("jobs: job name is required")
	}
	if fn == nil {
		return errors.New("jobs: handler is required")
	}
	if opts.Timeout <= 0 {
		opts.Timeout = defaultWorkerTimeout
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, exists := e.handlers[jobName]; exists {
		return fmt.Errorf("jobs: handler already registered for %q", jobName)
	}
	e.handlers[jobName] = registered{workerID: workerID, fn: fn, opts: opts}
	return nil
}

// HasHandler reports whether RegisterWorker bound jobName.
func (e *Engine) HasHandler(jobName string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	_, ok := e.handlers[jobName]
	return ok
}

// Start launches the poll loop(s) unless a trigger secret hands wake to Cron.
// It returns once the loops are running (or immediately when they will not).
func (e *Engine) Start(ctx context.Context) error {
	if err := validateLeaseHeartbeat(e.cfg); err != nil {
		return err
	}
	var startErr error
	e.startOnce.Do(func() {
		if e.cfg.TriggerSecret != "" {
			close(e.done)
			return
		}
		loopCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		e.runMu.Lock()
		e.runCancel = cancel
		e.runMu.Unlock()
		go func() {
			<-e.stop
			cancel()
		}()
		var wg sync.WaitGroup
		n := e.cfg.Concurrency
		wg.Add(n)
		for range n {
			go func() {
				defer wg.Done()
				e.poll(loopCtx)
			}()
		}
		go func() {
			wg.Wait()
			close(e.done)
		}()
	})
	return startErr
}

func (e *Engine) poll(ctx context.Context) {
	ticker := time.NewTicker(e.cfg.PollInterval)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		zlog.Debug(ctx, "jobs: poll tick")
		// Poll passes TakeBatchSize as RunDueOnce budget; each Take still claims 1.
		_, err := e.RunDueOnce(ctx, e.cfg.TakeBatchSize)
		if err != nil {
			// Soft-swallow cancel/deadline only when the poll context itself ended.
			// An outcome-write DeadlineExceeded while poll is live stays an error.
			soft := ctx.Err() != nil &&
				(errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded))
			if !soft {
				zlog.Error(ctx, "jobs: poll Take/Perform failed", slog.Any("error", err))
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Close stops the poll loop, refuses new RunDueOnce admits, and waits for
// admitted drains and in-flight Performs. The wait is bounded by ctx; a
// cancelled ctx still signals stop and returns ctx.Err() if the wait does
// not finish.
func (e *Engine) Close(ctx context.Context) error {
	e.closeOnce.Do(func() {
		close(e.stop)
		e.admitMu.Lock()
		e.closed = true
		e.admitMu.Unlock()
	})
	e.runMu.Lock()
	if e.runCancel != nil {
		e.runCancel()
	}
	e.runMu.Unlock()

	// Ensure Start was invoked so e.done will close; otherwise wait on drains/inflight only.
	e.startOnce.Do(func() { close(e.done) })

	waitDone := make(chan struct{})
	go func() {
		e.drains.Wait()
		e.inflight.Wait()
		<-e.done
		close(waitDone)
	}()
	select {
	case <-waitDone:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// RunDueOnce Takes due work whose name is registered, Performs each, and
// Completes or Fails until budget Performs finish, the context cancels, or
// Take returns nothing runnable. DeadOnTake results skip Perform and do not
// count toward budget.
//
// Each Take claims at most one runnable job so a leased sibling never sits
// without a Heartbeat while another Perform runs. A shared concurrency slot
// is acquired before each Take so poll and direct drains together stay within
// jobs.concurrency simultaneous Performs (ADR 065).
func (e *Engine) RunDueOnce(ctx context.Context, budget int) (ran int, err error) {
	if err := validateLeaseHeartbeat(e.cfg); err != nil {
		return 0, err
	}

	e.admitMu.Lock()
	if e.closed {
		e.admitMu.Unlock()
		return 0, ErrEngineClosed
	}
	if budget <= 0 {
		e.admitMu.Unlock()
		return 0, nil
	}
	e.drains.Add(1)
	e.admitMu.Unlock()
	defer e.drains.Done()

	for ran < budget {
		if err := ctx.Err(); err != nil {
			return ran, err
		}
		n, takeErr := e.takeAndPerformOne(ctx, budget-ran)
		ran += n
		if takeErr != nil {
			return ran, takeErr
		}
		if n == 0 {
			return ran, nil
		}
	}
	return ran, nil
}

// takeAndPerformOne claims at most one due job and Performs it. Returns 0 when
// Take found nothing runnable, 1 when a Perform finished. DeadOnTake rows are
// skipped and Take is retried while the concurrency slot is held.
func (e *Engine) takeAndPerformOne(ctx context.Context, budgetRemaining int) (int, error) {
	if err := e.acquireSlot(ctx); err != nil {
		return 0, err
	}
	defer e.releaseSlot()
	for {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		names := e.registeredNames()
		var results []domain.TakeResult
		var dbNow time.Time
		takeErr := e.withJob(ctx, func(ctx context.Context, stmts JobExec) error {
			var err error
			results, dbNow, err = stmts.Take(ctx, 1, e.cfg.LeaseBy, e.cfg.LeaseDuration, names)
			return err
		})
		if takeErr != nil {
			return 0, takeErr
		}
		// Host clock after Take returns; dbNow+Since(start) tracks DB time past
		// the Take tx without caring about host/DB skew beyond query RTT.
		hostAfterTake := time.Now()
		if len(results) == 0 {
			return 0, nil
		}
		zlog.Debug(ctx, "jobs: take claimed work",
			slog.Int("count", len(results)),
			slog.Int("limit", 1),
			slog.Int("budget_remaining", budgetRemaining))
		for _, result := range results {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
			if result.DeadOnTake {
				zlog.Debug(ctx, "jobs: dead on take",
					slog.String("name", takeName(result)),
					slog.String("lease_token", result.LeaseToken))
				metrics.RecordJobExpired(ctx, takeName(result))
				continue
			}
			recordTakeLag(ctx, result, hostAfterTake)
			performed, err := e.performOne(ctx, result, dbNow, hostAfterTake)
			if err != nil {
				if performed {
					return 1, err
				}
				return 0, err
			}
			if performed {
				return 1, nil
			}
			// Post-take not_after skip or unregistered name — like DeadOnTake.
			continue
		}
		// Only DeadOnTake — claim the next due row without releasing the slot.
	}
}

func (e *Engine) acquireSlot(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case e.slots <- struct{}{}:
		return nil
	}
}

func (e *Engine) releaseSlot() {
	<-e.slots
}

func recordTakeLag(ctx context.Context, result domain.TakeResult, takenAt time.Time) {
	runAt, ok := takeRunAt(result)
	if !ok || runAt.IsZero() {
		return
	}
	lag := max(takenAt.Sub(runAt), 0)
	metrics.RecordJobTakeLag(ctx, takeName(result), lag)
}

func (e *Engine) registeredNames() []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if len(e.handlers) == 0 {
		return nil
	}
	names := make([]string, 0, len(e.handlers))
	for name := range e.handlers {
		names = append(names, name)
	}
	return names
}

func (e *Engine) lookup(name string) (registered, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	r, ok := e.handlers[name]
	return r, ok
}

// performOne runs one leased result. performed is false when the handler was
// not started (unregistered name or post-take not_after skip).
func (e *Engine) performOne(ctx context.Context, result domain.TakeResult, dbNow, hostAfterTake time.Time) (performed bool, err error) {
	work, token, ok := workFromTake(result)
	if !ok {
		return false, nil
	}
	reg, ok := e.lookup(work.Name)
	if !ok {
		// Allowlist should have prevented this; leave the lease to expire.
		zlog.Warn(ctx, "jobs: took unregistered name; leaving lease",
			slog.String("name", work.Name),
			slog.String("id", work.ID),
			slog.String("lease_token", token))
		return false, nil
	}

	// Ownership is Take + Heartbeat + fencing only. Skip Perform when the
	// Take-tx DB clock plus host elapsed since Take returned is at/past
	// not_after; leave the lease for reclaim / Take expiry (do not fence here).
	// Do not RecordJobExpired: the row is still leased; DeadOnTake meters the
	// durable expiry when a later Take marks it dead.
	if result.Job != nil && result.Job.NotAfter != nil {
		clock := dbNow.Add(since(hostAfterTake))
		if !result.Job.NotAfter.After(clock) {
			zlog.Debug(ctx, "jobs: skip perform; not_after passed since take",
				slog.String("name", work.Name),
				slog.String("id", work.ID),
				slog.String("lease_token", token))
			return false, nil
		}
	}

	metrics.RecordJobTaken(ctx, work.Name)

	e.inflight.Add(1)
	defer e.inflight.Done()

	performCtx, span := startJobSpan(ctx, "jobs.Perform", attribute.String("name", work.Name))
	defer span.End()

	performCtx, cancelPerform := context.WithCancelCause(performCtx)
	defer cancelPerform(nil)

	performCtx, cancelTimeout := context.WithTimeoutCause(performCtx, reg.opts.Timeout, errWorkerTimeout)
	defer cancelTimeout()

	zlog.Debug(performCtx, "jobs: perform start",
		slog.String("name", work.Name),
		slog.String("id", work.ID),
		slog.String("lease_token", token),
		slog.Bool("periodic", work.Periodic),
		slog.Int("attempt", work.Attempt))

	// leaseLost is independent of context.Cause: WithTimeoutCause sticks the
	// timeout cause so a later cancelPerform(errLeaseLost) would not be visible.
	var leaseLost atomic.Bool
	hbStop := e.startHeartbeat(performCtx, cancelPerform, &leaseLost, work.ID, token)
	defer hbStop()

	start := time.Now()
	herr := reg.perform(performCtx, work)
	metrics.RecordJobPerformDuration(performCtx, work.Name, time.Since(start))
	// Snapshot wake state before joining heartbeat so a wake deadline that
	// fires during hbStop cannot reclassify a handler-local DeadlineExceeded.
	wakeErr := ctx.Err()
	hbStop()

	// Lease lost mid-Perform (Heartbeat applied=false): do not Fail; leave the
	// row for reclaim. Complete/Fail stay token-fenced no-ops if another replica Took.
	if leaseLost.Load() || errors.Is(context.Cause(performCtx), errLeaseLost) {
		failJobSpan(performCtx, herr)
		zlog.Debug(ctx, "jobs: perform canceled; lease lost",
			slog.String("name", work.Name),
			slog.String("id", work.ID),
			slog.String("lease_token", token),
			slog.Any("error", herr))
		return true, nil
	}

	// Wake/poll cancel or deadline interrupted Perform: do not Fail (that would
	// burn queued attempts or reschedule periodic as if the handler failed).
	// Leave the lease; reclaim after lease_until. WorkerOpts.Timeout still Fails
	// via errWorkerTimeout cause even if the parent cancels afterward.
	// performed=false so the interrupted work does not count toward RunDueOnce budget.
	if wakeInterrupted(wakeErr, performCtx, herr) {
		failJobSpan(performCtx, herr)
		zlog.Debug(ctx, "jobs: perform interrupted by wake",
			slog.String("name", work.Name),
			slog.String("id", work.ID),
			slog.String("lease_token", token),
			slog.Any("error", herr))
		return false, herr
	}

	// Outcome writes use a context that outlives a cancelled drain so we do
	// not strand a live lease when a real handler error coincides with wake end.
	outCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()

	if herr != nil {
		if errors.Is(context.Cause(performCtx), errWorkerTimeout) {
			herr = fmt.Errorf("%w after %s: %w", errWorkerTimeout, reg.opts.Timeout, herr)
		}
		failJobSpan(performCtx, herr)
		backoff := backoffFor(work.Attempt, e.cfg.BackoffCap)
		zlog.Error(outCtx, "jobs: perform failed",
			slog.String("name", work.Name),
			slog.String("id", work.ID),
			slog.String("lease_token", token),
			slog.Int("attempt", work.Attempt),
			slog.Duration("backoff", backoff),
			slog.Any(zlog.ErrorAttributeKey, herr))
		var applied bool
		if err := e.withJob(outCtx, func(ctx context.Context, stmts JobExec) error {
			var err error
			applied, err = stmts.Fail(ctx, work.ID, token, herr, backoff)
			return err
		}); err != nil {
			return true, err
		}
		if applied {
			metrics.RecordJobFailed(outCtx, work.Name)
			if !work.Periodic {
				maxAttempts := takeMaxAttempts(result)
				if maxAttempts <= 0 {
					maxAttempts = e.cfg.MaxAttempts
				}
				// Fail increments attempt; dead when the new count reaches max.
				if work.Attempt+1 >= maxAttempts {
					metrics.RecordJobDead(outCtx, work.Name)
				}
			}
		}
		return true, nil
	}

	var applied bool
	if err := e.withJob(outCtx, func(ctx context.Context, stmts JobExec) error {
		var err error
		applied, err = stmts.Complete(ctx, work.ID, token)
		return err
	}); err != nil {
		return true, err
	}
	zlog.Debug(outCtx, "jobs: perform complete",
		slog.String("name", work.Name),
		slog.String("id", work.ID),
		slog.String("lease_token", token),
		slog.Bool("periodic", work.Periodic),
		slog.Bool("applied", applied))
	if applied {
		metrics.RecordJobCompleted(outCtx, work.Name)
	}
	return true, nil
}

func (e *Engine) withJob(ctx context.Context, fn func(ctx context.Context, stmts JobExec) error) error {
	if d, ok := e.db.(directExec); ok {
		return fn(ctx, d.Direct())
	}
	return e.db.Transaction(ctx, fn)
}

// since is time.Since; tests may override to exercise the post-Take not_after
// elapsed term without injecting a full Engine clock.
var since = time.Since

// wakeInterrupted is true when the handler returned the same cancel/deadline
// the RunDueOnce/drain parent had when Perform returned — not a WorkerOpts.Timeout
// and not a handler-local deadline while the wake was still live. wakeErr must be
// captured before hbStop so a wake deadline during join cannot reclassify a
// handler-local DeadlineExceeded. Timeout is identified by performCtx's cause so
// a late parent cancel after the timeout fired does not skip Fail.
// A Join that bundles a separate failure with the wake error is not a wake
// interrupt: Fail so the non-wake cause keeps retry backoff.
func wakeInterrupted(wakeErr error, performCtx context.Context, herr error) bool {
	if herr == nil {
		return false
	}
	if errors.Is(context.Cause(performCtx), errWorkerTimeout) {
		return false
	}
	if wakeErr == nil {
		return false
	}
	if !errors.Is(herr, wakeErr) {
		return false
	}
	type multiUnwrapper interface{ Unwrap() []error }
	if u, ok := herr.(multiUnwrapper); ok {
		for _, e := range u.Unwrap() {
			if e != nil && !errors.Is(e, wakeErr) {
				return false
			}
		}
	}
	return true
}

func (e *Engine) startHeartbeat(ctx context.Context, cancelPerform context.CancelCauseFunc, leaseLost *atomic.Bool, id, token string) (stop func()) {
	// Dedicated cancel so stop aborts an in-flight Heartbeat; parent cancel alone
	// must not leave a tick writing after Perform/Close.
	hbLife, cancel := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan struct{})
	var once sync.Once
	stop = func() {
		once.Do(func() {
			cancel()
			<-done
		})
	}
	go func() {
		defer close(done)
		ticker := time.NewTicker(e.cfg.HeartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-hbLife.Done():
				return
			case <-ticker.C:
				hbCtx, tickCancel := context.WithTimeout(hbLife, e.cfg.LeaseDuration)
				var applied bool
				err := e.withJob(hbCtx, func(ctx context.Context, stmts JobExec) error {
					var err error
					applied, err = stmts.Heartbeat(ctx, id, token, e.cfg.LeaseDuration)
					return err
				})
				tickCancel()
				if err != nil {
					// Soft-swallow cancel/deadline only when heartbeat shutdown
					// ended the tick. A tick DeadlineExceeded while hbLife is
					// live is logged (lease may expire without a visible fail).
					shutdown := hbLife.Err() != nil
					soft := shutdown &&
						(errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded))
					if !soft {
						zlog.Warn(hbCtx, "jobs: heartbeat failed",
							slog.String("id", id),
							slog.String("lease_token", token),
							slog.Any("error", err))
					}
					continue
				}
				if !applied {
					zlog.Warn(hbCtx, "jobs: heartbeat not applied; canceling perform",
						slog.String("id", id),
						slog.String("lease_token", token))
					if leaseLost != nil {
						leaseLost.Store(true)
					}
					if cancelPerform != nil {
						cancelPerform(errLeaseLost)
					}
					return
				}
				zlog.Debug(hbCtx, "jobs: heartbeat",
					slog.String("id", id),
					slog.String("lease_token", token))
			}
		}
	}()
	return stop
}
