package cell

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/zitadel/nextgen/internal/domain"
)

// A cell reads platform data (the platform project's people, sessions,
// tokens, teams and grants, and the directory) from its region's read-only
// copy of the control plane's database, through one reader of the copy and
// the writer (Platform). The copy's lag is accepted; what is not lag is
// handled here (ADR 098): a negative the copy gives is confirmed on the
// writer (ReadConfirmed), and the staleness fuse moves reads to the writer,
// or fails a platform credential closed, when the copy falls behind.

const (
	heartbeatEvery = time.Second
	probeEvery     = time.Second
	probeTimeout   = 1500 * time.Millisecond
	probeFresh     = time.Second
	// primaryProbeTimeout allows a new connection across regions (TLS from
	// Singapore to Virginia takes several round trips).
	primaryProbeTimeout = 5 * time.Second
	// primaryProbeEvery is how often an instance reads the primary's beat in
	// the background: one cross-region read per instance every few seconds.
	primaryProbeEvery = 5 * time.Second
	// primaryFresh is how long a primary probe counts: an instance frozen
	// longer knows nothing about the primary until the next one.
	primaryFresh = 10 * time.Second
	staleSwitch  = 5 * time.Second
	// platformConnLifetime is how long a connection to the control plane's
	// databases lives, a cell's and the control plane's own: a new one
	// resolves the endpoint's name again, so a writer that moved region (a
	// global database switchover) is found within it.
	platformConnLifetime = 30 * time.Second
	// confirmNegativeTTL is how long a negative the primary confirmed stays
	// confirmed: a made-up credential or project id costs the primary one
	// read per this, not one per request.
	confirmNegativeTTL = 2 * time.Second
	confirmNegativeMax = 10000
	// confirmRate and confirmBurst bound the primary reads negatives cost an
	// instance, whatever the callers send; confirmClientRate and
	// confirmClientBurst what one client's credentials cost it, so a client
	// that sends made-up ones does not spend the others' looks.
	confirmRate        = 20.0
	confirmBurst       = 40.0
	confirmClientRate  = 2.0
	confirmClientBurst = 10.0
	confirmClientsMax  = 10000
	// placementTTL is how long a cell keeps a project's cell from the copy.
	placementTTL = 30 * time.Second
	// placementMissTTL is how long a project no cell holds stays so: a
	// platform project, or one created a moment ago, which the control plane
	// relays on if its directory names a cell by now.
	placementMissTTL = 10 * time.Second
	// placementRetry is how long a placement neither database could read is
	// not read again: the requests meanwhile get the placement read before,
	// or none, at once.
	placementRetry = 5 * time.Second
	// placementMax bounds the misses and errors kept, which made-up ids
	// fill. A found placement is never dropped: it keeps the cell serving
	// while no database can be read.
	placementMax = 50000
)

// PlatformReadTimeout bounds what a request waits for the control plane's
// databases to place its project or to confirm a refusal on the primary: a
// database that does not answer within it is one that cannot be read.
const PlatformReadTimeout = 800 * time.Millisecond

// heartbeatDDL is the control plane's heartbeat and platform epoch. The epoch
// is raised by an operator after an unplanned promotion of a copy (writes the
// old writer took may be lost, revocations among them): every platform
// credential issued before it is refused, so the console signs in again.
//
// The heartbeat is written by the database where it has pg_cron in this
// database (cron.database_name), as source 'db': it then beats while the
// control plane sleeps (Vercel freezes idle instances). Otherwise the control
// plane writes it (source 'app'), and its writer leaves a 'db' row alone.
const heartbeatDDL = `CREATE TABLE IF NOT EXISTS zitadel_nextgen.cell_platform_heartbeat (
	id BOOLEAN PRIMARY KEY DEFAULT true CHECK (id),
	at TIMESTAMPTZ NOT NULL
);
ALTER TABLE zitadel_nextgen.cell_platform_heartbeat ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'app';
DO $hb$
BEGIN
	IF EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'pg_cron') THEN
		-- In pg_cron's own database cron.schedule (RDS/Aurora grant only
		-- that to rds_superuser); elsewhere cron.schedule_in_database.
		BEGIN
			IF current_database() = current_setting('cron.database_name', true) THEN
				PERFORM cron.schedule('zitadel-cell-heartbeat', '1 seconds', $job$INSERT INTO zitadel_nextgen.cell_platform_heartbeat (id, at, source) VALUES (true, clock_timestamp(), 'db') ON CONFLICT (id) DO UPDATE SET at = EXCLUDED.at, source = 'db'$job$);
			ELSE
				PERFORM cron.schedule_in_database('zitadel-cell-heartbeat', '1 seconds', $job$INSERT INTO zitadel_nextgen.cell_platform_heartbeat (id, at, source) VALUES (true, clock_timestamp(), 'db') ON CONFLICT (id) DO UPDATE SET at = EXCLUDED.at, source = 'db'$job$, current_database());
			END IF;
			RETURN;
		EXCEPTION WHEN OTHERS THEN
			RAISE NOTICE 'cell heartbeat: pg_cron job not scheduled: %', SQLERRM;
		END;
		-- A job an operator scheduled keeps the beat.
		BEGIN
			IF EXISTS (SELECT 1 FROM cron.job WHERE jobname = 'zitadel-cell-heartbeat' AND active) THEN
				RETURN;
			END IF;
		EXCEPTION WHEN OTHERS THEN
			RAISE NOTICE 'cell heartbeat: cron.job not readable: %', SQLERRM;
		END;
	END IF;
	UPDATE zitadel_nextgen.cell_platform_heartbeat SET source = 'app';
END $hb$;
CREATE TABLE IF NOT EXISTS zitadel_nextgen.cell_platform_epoch (
	id BOOLEAN PRIMARY KEY DEFAULT true CHECK (id),
	epoch BIGINT NOT NULL DEFAULT 0,
	at TIMESTAMPTZ NOT NULL DEFAULT 'epoch'
);
INSERT INTO zitadel_nextgen.cell_platform_epoch (id) VALUES (true) ON CONFLICT (id) DO NOTHING`

// Platform is a cell's reader of the control plane's database: its region's
// copy, and the primary for what the copy
// does not have or when it falls behind.
type Platform struct {
	cfg              Config
	replica, primary lazyPool

	probeMu   sync.Mutex
	probeLoop sync.Once
	state     atomic.Pointer[platformState]
	// primaryState is the last probe of the primary, taken in the
	// background: a request never waits for a read across regions.
	primaryState   atomic.Pointer[primaryProbe]
	primaryProbing atomic.Bool
	// epoch is the highest platform epoch a read of either database gave: it
	// is only ever raised, so a read that fails later does not lose it.
	epoch   atomic.Pointer[time.Time]
	epochMu sync.Mutex

	confirm confirmer
	// own is the cell's own database (the outbox's pool), nil without one.
	own func(context.Context) (*pgxpool.Pool, error)

	plMu sync.RWMutex
	pl   map[string]placementEntry
}

type platformState struct {
	probedAt  time.Time
	replicaOK bool
	primaryOK bool
	// primaryKnown says a primary probe within primaryFresh says whether
	// the primary answers: not so on a cold or thawed instance.
	primaryKnown bool
	// staleMs is how far the copy is behind: the copy's own heartbeat age
	// where the database writes it, else the primary's row minus the copy's;
	// -1 when that cannot be told (copy unreachable, app heartbeat with the
	// primary not known).
	staleMs int64
	// dbBeat says the database writes the heartbeat (pg_cron).
	dbBeat bool
	// primaryDownFor is how long the primary's probes have failed in a row,
	// zero while it answers or is not known.
	primaryDownFor time.Duration
}

type placementEntry struct {
	pl    Placement
	found bool
	until time.Time
	// err is why neither database could place the project, which nothing
	// placed before; stale marks a placement kept past its time for that.
	err   error
	stale bool
}

// LogPlatformMode says at start which of the control plane's databases this
// server reads (hosts only), so a deployment shows whether its settings took.
func (rt *Runtime) LogPlatformMode() {
	cfg := rt.Config()
	if !cfg.IsCell() && !cfg.IsControlPlane() {
		return
	}
	role := "control plane"
	if cfg.IsCell() {
		role = "cell " + cfg.Self
	}
	slog.Info("cell: global control plane",
		slog.String("role", role),
		slog.Bool("reads_platform", cfg.ReadsPlatform()),
		slog.String("replica_host", dsnHost(cfg.PlatformDSN)),
		slog.String("primary_host", dsnHost(cfg.PlatformPrimaryDSN)),
	)
}

// dsnHost is the host:port of a Postgres URL or keyword DSN, never its
// credentials; "" when unset or unreadable.
func dsnHost(dsn string) string {
	if dsn == "" {
		return ""
	}
	pc, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return "(unparsable)"
	}
	return fmt.Sprintf("%s:%d", pc.ConnConfig.Host, pc.ConnConfig.Port)
}

func newPlatform(cfg Config) *Platform {
	return &Platform{cfg: cfg, pl: map[string]placementEntry{}}
}

// OpenPlatformPool opens a pool on one of the control plane's databases for
// a cell's probes and placements: one connection unless the DSN names
// pool_max_conns, each living platformConnLifetime, so a moved writer is
// found by name again.
func OpenPlatformPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := PlatformPoolConfig(dsn, 1)
	if err != nil {
		return nil, err
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}

// PlatformPoolConfig is the pool configuration of OpenPlatformPool with
// maxConns connections, or the DSN's pool_max_conns, for a caller that opens
// the pool itself.
func PlatformPoolConfig(dsn string, maxConns int32) (*pgxpool.Config, error) {
	cfg, err := poolConfig(dsn, maxConns)
	if err != nil {
		return nil, err
	}
	if cfg.ConnConfig.ConnectTimeout == 0 {
		cfg.ConnConfig.ConnectTimeout = primaryProbeTimeout
	}
	cfg.MaxConnLifetime = platformConnLifetime
	cfg.MaxConnLifetimeJitter = 5 * time.Second
	cfg.MaxConnIdleTime = platformConnLifetime
	return cfg, nil
}

func (p *Platform) replicaPool(ctx context.Context) (*pgxpool.Pool, error) {
	return p.replica.get(ctx, func(ctx context.Context) (*pgxpool.Pool, error) {
		pool, err := OpenPlatformPool(ctx, p.cfg.PlatformDSN)
		if err != nil {
			return nil, fmt.Errorf("cell platform copy: %w", err)
		}
		return pool, nil
	})
}

func (p *Platform) primaryPool(ctx context.Context) (*pgxpool.Pool, error) {
	return p.primary.get(ctx, func(ctx context.Context) (*pgxpool.Pool, error) {
		pool, err := OpenPlatformPool(ctx, p.cfg.PlatformPrimaryDSN)
		if err != nil {
			return nil, fmt.Errorf("cell platform primary: %w", err)
		}
		return pool, nil
	})
}

// PlatformSource is where the reader reads now, and why.
type PlatformSource struct {
	// Primary says the reader reads the control plane's primary: the copy
	// is unreachable or more than staleSwitch behind.
	Primary bool
	// FailClosed says the copy cannot be trusted and the primary cannot be
	// reached: a request a platform credential authenticates is refused
	// (503) rather than answered from data that old.
	FailClosed bool
	// CopyOK says the copy answered the last probe; PrimaryOK the same of
	// the primary's last probe (in the background, within primaryFresh).
	CopyOK, PrimaryOK bool
	// PrimaryDown says the primary's last probe, within primaryFresh,
	// failed: it is not asked in the request path.
	PrimaryDown bool
	// StaleMs is how far the copy is behind, as the last probe measured; -1
	// when unknown (the copy unreachable included).
	StaleMs int64
}

// Name is the source's name on a span: "replica" or "primary".
func (s PlatformSource) Name() string {
	if s.Primary {
		return "primary"
	}
	return "replica"
}

// Source is where platform reads go now. The probe runs in the background;
// a state older than probeFresh (an instance that was frozen) is probed
// again before answering.
func (p *Platform) Source(ctx context.Context) PlatformSource {
	st := p.current(ctx)
	return st.source(p.cfg.PlatformFailClosedAfter)
}

// source decides where to read from a probed state. While the primary is
// not known to be down (it answered its last probe, or nothing says yet,
// on a cold or thawed instance), the primary is read when the copy is
// unreachable or more than staleSwitch behind. With the primary down, an
// unreachable copy fails closed, and a copy that answers but is behind is
// used up to failClosedAfter. An unknown lag (-1) is not a lag: without a
// database heartbeat, the copy is used; with the primary unreachable for
// longer than failClosedAfter, though, nothing bounds how old the copy is,
// and the reader fails closed.
func (st platformState) source(failClosedAfter time.Duration) PlatformSource {
	if failClosedAfter <= 0 {
		failClosedAfter = DefaultPlatformFailClosedAfter
	}
	src := PlatformSource{StaleMs: st.staleMs, CopyOK: st.replicaOK, PrimaryOK: st.primaryOK, PrimaryDown: st.primaryKnown && !st.primaryOK}
	switch {
	case !src.PrimaryDown:
		src.Primary = !st.replicaOK || st.staleMs > staleSwitch.Milliseconds()
	case !st.replicaOK:
		src.FailClosed = true
	case st.staleMs < 0:
		src.FailClosed = st.primaryDownFor > failClosedAfter
	default:
		src.FailClosed = st.staleMs > failClosedAfter.Milliseconds()
	}
	return src
}

// The span attributes of a cell's platform reads. They are not under
// zitadel.cell: that is a string attribute itself, and Datadog drops a key
// nested under one.
const (
	AttrPlatformSource      = "zitadel.platform.source"
	AttrPlatformStalenessMs = "zitadel.platform.staleness_ms"
	AttrPlatformFailClosed  = "zitadel.platform.fail_closed"
	AttrPlatformConfirmed   = "zitadel.platform.confirmed"
	AttrPlatformCopyOK      = "zitadel.platform.copy_ok"
	AttrPlatformPrimaryOK   = "zitadel.platform.primary_ok"
	// AttrPlatformUnconfirmed marks a refusal the primary could not confirm,
	// answered 503 instead.
	AttrPlatformUnconfirmed = "zitadel.platform.unconfirmed"
	// AttrPlatformStalePlacement marks a placement served from an expired
	// entry because neither database could be read.
	AttrPlatformStalePlacement = "zitadel.platform.stale_placement"
)

// RequestSpan is the span a request's attributes go on: its server span
// where the API sets this (only server spans are indexed), else the span of
// ctx.
var RequestSpan = trace.SpanFromContext

// lastSource is where platform reads went at the last probe, without
// probing: what a request that must not wait on the control plane's
// databases goes by. Before the first probe it is the copy.
func (p *Platform) lastSource() PlatformSource {
	p.probeLoop.Do(func() { go p.loop() })
	st := p.state.Load()
	if st == nil {
		return PlatformSource{StaleMs: -1}
	}
	return st.source(p.cfg.PlatformFailClosedAfter)
}

// Annotate puts src on span, the request's server span.
func (src PlatformSource) Annotate(span trace.Span) {
	span.SetAttributes(
		attribute.String(AttrPlatformSource, src.Name()),
		attribute.Int64(AttrPlatformStalenessMs, src.StaleMs),
		attribute.Bool(AttrPlatformFailClosed, src.FailClosed),
		attribute.Bool(AttrPlatformCopyOK, src.CopyOK),
		attribute.Bool(AttrPlatformPrimaryOK, src.PrimaryOK),
	)
}

// EpochAt is when the platform epoch was last raised, the highest either
// database gave this instance: a platform credential issued before it is
// refused. While none gave one (a cold instance whose copy cannot be read),
// the primary is read for it, as the credential is; an error means no epoch
// could be read, and the credential is answered 503.
func (p *Platform) EpochAt(ctx context.Context) (time.Time, error) {
	p.current(ctx)
	if e := p.epoch.Load(); e != nil {
		return *e, nil
	}
	p.epochMu.Lock()
	defer p.epochMu.Unlock()
	if e := p.epoch.Load(); e != nil {
		return *e, nil
	}
	b := p.readBeat(context.WithoutCancel(ctx), p.primaryPool, PlatformReadTimeout)
	p.storePrimary(b)
	if b.err != nil {
		return time.Time{}, ErrPlatformUnavailable()
	}
	return *p.epoch.Load(), nil
}

// seeEpoch keeps at if it is the highest epoch read yet.
func (p *Platform) seeEpoch(at time.Time) {
	for {
		seen := p.epoch.Load()
		if seen != nil && !at.After(*seen) {
			return
		}
		if p.epoch.CompareAndSwap(seen, &at) {
			return
		}
	}
}

func (p *Platform) current(ctx context.Context) platformState {
	p.probeLoop.Do(func() { go p.loop() })
	p.refreshPrimary()
	if st := p.state.Load(); st != nil && time.Since(st.probedAt) < probeFresh {
		return *st
	}
	// Stale or never probed (an instance that was frozen): one caller reads
	// the copy, the others wait for it. The copy is near; the primary is
	// read in the background.
	p.probeMu.Lock()
	defer p.probeMu.Unlock()
	if st := p.state.Load(); st != nil && time.Since(st.probedAt) < probeFresh {
		return *st
	}
	return p.probeReplica(context.WithoutCancel(ctx))
}

func (p *Platform) loop() {
	t := time.NewTicker(probeEvery)
	defer t.Stop()
	for range t.C {
		p.refreshPrimary()
		if p.probeMu.TryLock() {
			p.probeReplica(context.Background())
			p.probeMu.Unlock()
		}
	}
}

// refreshPrimary starts a read of the primary when the last is older than
// primaryProbeEvery and none runs.
func (p *Platform) refreshPrimary() {
	if pr := p.primaryState.Load(); pr != nil && time.Since(pr.probedAt) < primaryProbeEvery {
		return
	}
	if !p.primaryProbing.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer p.primaryProbing.Store(false)
		p.storePrimary(p.readBeat(context.Background(), p.primaryPool, primaryProbeTimeout))
	}()
}

func (p *Platform) storePrimary(b heartbeatRead) {
	pr := &primaryProbe{probedAt: time.Now(), heartbeatRead: b}
	prev := p.primaryState.Load()
	if b.err != nil {
		// Down since the first of an unbroken run of failed probes.
		pr.downSince = pr.probedAt
		if prev != nil && prev.err != nil && !prev.downSince.IsZero() {
			pr.downSince = prev.downSince
		}
	}
	if prev == nil || (prev.err == nil) != (b.err == nil) {
		slog.Info("cell: platform primary", slog.Bool("primary_ok", b.err == nil), slog.Any("primary_err", b.err))
	}
	p.primaryState.Store(pr)
}

// heartbeatRead is one database's heartbeat row.
type heartbeatRead struct {
	at time.Time
	// ageMs is the row's age by that database's own clock.
	ageMs  int64
	dbBeat bool
	err    error
}

type primaryProbe struct {
	probedAt time.Time
	// downSince is when the primary's probes started to fail, zero while
	// they succeed.
	downSince time.Time
	heartbeatRead
}

func (p *Platform) readBeat(ctx context.Context, open func(context.Context) (*pgxpool.Pool, error), timeout time.Duration) heartbeatRead {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var out heartbeatRead
	pool, err := open(ctx)
	if err != nil {
		out.err = err
		return out
	}
	var at, epochAt *time.Time
	var age *int64
	var source *string
	out.err = pool.QueryRow(ctx, `SELECT h.at, (extract(epoch FROM clock_timestamp() - h.at) * 1000)::bigint, h.source,
			(SELECT at FROM zitadel_nextgen.cell_platform_epoch WHERE id)
		FROM (SELECT true AS id) one LEFT JOIN zitadel_nextgen.cell_platform_heartbeat h ON h.id`).Scan(&at, &age, &source, &epochAt)
	if at != nil {
		out.at = *at
	}
	if age != nil {
		out.ageMs = *age
	}
	if source != nil {
		out.dbBeat = *source == "db"
	}
	if out.err == nil {
		seen := time.Unix(0, 0) // no epoch row: never raised
		if epochAt != nil {
			seen = *epochAt
		}
		p.seeEpoch(seen)
	}
	return out
}

// probeReplica reads the copy and stores the state it and the last primary
// probe give. Called with probeMu held.
func (p *Platform) probeReplica(ctx context.Context) platformState {
	replica := p.readBeat(ctx, p.replicaPool, probeTimeout)
	st := platformState{probedAt: time.Now()}
	st.fold(replica, p.primaryState.Load())
	if prev := p.state.Load(); prev == nil || prev.replicaOK != st.replicaOK || prev.dbBeat != st.dbBeat {
		slog.Info("cell: platform copy", slog.Bool("copy_ok", st.replicaOK), slog.Bool("db_heartbeat", st.dbBeat),
			slog.Int64("stale_ms", st.staleMs), slog.Any("copy_err", replica.err))
	}
	p.state.Store(&st)
	return st
}

// fold sets the state from the copy's read and the last primary probe.
func (st *platformState) fold(replica heartbeatRead, primary *primaryProbe) {
	st.replicaOK = replica.err == nil
	st.dbBeat = replica.dbBeat
	st.primaryKnown = primary != nil && time.Since(primary.probedAt) < primaryFresh
	st.primaryOK = st.primaryKnown && primary.err == nil
	if st.primaryKnown && primary.err != nil && !primary.downSince.IsZero() {
		st.primaryDownFor = time.Since(primary.downSince)
	}
	switch {
	case !st.replicaOK:
		st.staleMs = -1
	case replica.dbBeat:
		// The database beats every second: the copy's age of its row is
		// its lag (plus up to a second), by its own clock.
		st.staleMs = max(replica.ageMs, 0)
	case st.primaryOK && !primary.at.IsZero():
		st.staleMs = max(primary.at.Sub(replica.at).Milliseconds(), 0)
	default:
		st.staleMs = -1
	}
}

// ConfirmKind names a budget of second looks at the primary. Each kind has
// its own, so a flood of made-up project ids cannot spend the looks a
// signed-in person's credential needs.
type ConfirmKind int

const (
	ConfirmCredential ConfirmKind = iota
	ConfirmCheck
	confirmPlacement
	confirmKinds
)

// ConfirmVerdict says whether a negative answer may be read again on the
// primary.
type ConfirmVerdict int

const (
	// ConfirmAsk: read it on the primary.
	ConfirmAsk ConfirmVerdict = iota
	// ConfirmKnownNegative: the primary said no a moment ago; the copy's
	// answer stands.
	ConfirmKnownNegative
	// ConfirmOverBudget: the instance's rate of second looks for the kind is
	// spent; nobody can tell, so the caller answers 503, never a refusal.
	ConfirmOverBudget
)

// Confirm says whether a negative answer about key (a hash of the
// credential, a grant question, a project id) may be read again on the
// primary. A client (the caller's address) has a budget of its own as well;
// "" is none.
func (p *Platform) Confirm(kind ConfirmKind, client, key string) ConfirmVerdict {
	return p.confirm.decide(kind, client, key, time.Now())
}

// ConfirmedNegative records that the primary said no to key too.
func (p *Platform) ConfirmedNegative(key string) {
	p.confirm.negative(key, time.Now())
}

// Confirmer is what ReadConfirmed asks of the platform reader.
type Confirmer interface {
	Source(ctx context.Context) PlatformSource
	Confirm(kind ConfirmKind, client, key string) ConfirmVerdict
	ConfirmedNegative(key string)
}

// Final marks err, a refusal read on the copy, as one the primary would
// repeat (a signature that does not hold on a key the copy has):
// ReadConfirmed returns it without a second look.
func Final(err error) error { return finalError{err} }

type finalError struct{ error }

func (e finalError) Unwrap() error { return e.error }

// ReadConfirmed reads on the source the platform picks. What the copy
// refuses (refused) or could not say is read once more on the primary,
// within the budget of second looks for kind, the instance's and client's,
// and not while the primary is down; a refusal the primary repeats is
// remembered under key. Only an answer refuses: when nobody can tell, the
// answer is 503, which clients retry, never a 401 or 403, which would sign
// the console out.
func ReadConfirmed[T any](ctx context.Context, pf Confirmer, kind ConfirmKind, client, key string,
	read func(ctx context.Context, primary bool) (T, error), refused func(T, error) bool) (T, error) {
	var zero T
	src := pf.Source(ctx)
	span := RequestSpan(ctx)
	src.Annotate(span)
	if src.FailClosed {
		return zero, ErrPlatformUnavailable()
	}
	if src.Primary {
		pctx, cancel := context.WithTimeout(ctx, PlatformReadTimeout)
		defer cancel()
		return read(pctx, true)
	}
	got, err := read(ctx, false)
	if err == nil && !refused(got, err) {
		return got, nil
	}
	if final, ok := errors.AsType[finalError](err); ok {
		return got, final.error
	}
	verdict := pf.Confirm(kind, client, key)
	if verdict == ConfirmKnownNegative && refused(got, err) {
		return got, err
	}
	if verdict != ConfirmAsk || src.PrimaryDown {
		span.SetAttributes(attribute.Bool(AttrPlatformUnconfirmed, true))
		return zero, ErrPlatformUnavailable()
	}
	span.SetAttributes(attribute.Bool(AttrPlatformConfirmed, true))
	pctx, cancel := context.WithTimeout(ctx, PlatformReadTimeout)
	defer cancel()
	got, err = read(pctx, true)
	if refused(got, err) {
		pf.ConfirmedNegative(key)
		return got, err
	}
	if err != nil {
		span.SetAttributes(attribute.Bool(AttrPlatformUnconfirmed, true))
		slog.WarnContext(ctx, "cell: the primary could not confirm what the copy refused or could not read", slog.Any("err", err))
		return zero, ErrPlatformUnavailable()
	}
	return got, nil
}

type confirmer struct {
	mu      sync.Mutex
	buckets [confirmKinds]bucket
	clients map[string]*bucket
	neg     map[string]time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

// fill refills b for now and says whether it holds a look.
func (b *bucket) fill(now time.Time, rate, burst float64) bool {
	if b.last.IsZero() {
		b.tokens = burst
	} else {
		b.tokens = min(burst, b.tokens+now.Sub(b.last).Seconds()*rate)
	}
	b.last = now
	return b.tokens >= 1
}

func (c *confirmer) decide(kind ConfirmKind, client, key string, now time.Time) ConfirmVerdict {
	c.mu.Lock()
	defer c.mu.Unlock()
	if until, ok := c.neg[key]; ok {
		if now.Before(until) {
			return ConfirmKnownNegative
		}
		delete(c.neg, key)
	}
	b := &c.buckets[kind]
	if !b.fill(now, confirmRate, confirmBurst) {
		return ConfirmOverBudget
	}
	if client != "" {
		cb := c.clients[client]
		if cb == nil {
			if c.clients == nil || len(c.clients) >= confirmClientsMax {
				c.clients = map[string]*bucket{}
			}
			cb = &bucket{}
			c.clients[client] = cb
		}
		if !cb.fill(now, confirmClientRate, confirmClientBurst) {
			return ConfirmOverBudget
		}
		cb.tokens--
	}
	b.tokens--
	return ConfirmAsk
}

func (c *confirmer) negative(key string, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.neg == nil || len(c.neg) >= confirmNegativeMax {
		c.neg = map[string]time.Time{}
	}
	c.neg[key] = now.Add(confirmNegativeTTL)
}

var errNoPlatform = errors.New("cell: no platform databases")

// Placement is the cell of projectID from the copy of the directory, read
// once more on the primary when the copy does not have it (a project created
// a moment ago). found=false with err=nil means no cell holds the project;
// err means neither database could say, and then a placement this instance
// read before is served however old it is, or this cell when its own
// database holds the project: a project's cell changes only by a move, and a
// control plane database that cannot be read must not stop a cell from
// serving its own projects. Both reads together take at most
// PlatformReadTimeout, and a placement that could not be read is not read
// again for placementRetry: an end user's request never waits on the
// control plane's databases for longer. A nil Platform (a cell that reads
// no copy) can never say.
func (p *Platform) Placement(ctx context.Context, projectID string) (Placement, bool, error) {
	if p == nil {
		return Placement{}, false, errNoPlatform
	}
	if projectID == domain.PlatformProjectID {
		// The control plane's own project: no cell holds it and no
		// directory names it, so neither database is asked.
		return Placement{}, false, nil
	}
	p.plMu.RLock()
	e, cached := p.pl[projectID]
	p.plMu.RUnlock()
	if cached && time.Now().Before(e.until) {
		if e.stale {
			RequestSpan(ctx).SetAttributes(attribute.Bool(AttrPlatformStalePlacement, true))
		}
		return e.pl, e.found, e.err
	}
	src := p.lastSource()
	// Not cancelled with the request: its answer is kept for the others, so
	// a caller that went away must not leave its cancellation there.
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), PlatformReadTimeout)
	defer cancel()
	open := p.replicaPool
	if src.Primary {
		open = p.primaryPool
	}
	pl, found, cerr := p.readPlacement(rctx, open, projectID)
	err := cerr
	var perr error
	if !found && !src.Primary && !src.PrimaryDown && p.Confirm(confirmPlacement, "", "placement:"+projectID) == ConfirmAsk {
		pl, found, perr = p.readPlacement(rctx, p.primaryPool, projectID)
		RequestSpan(ctx).SetAttributes(attribute.Bool(AttrPlatformConfirmed, true))
		switch {
		case perr == nil:
			err = nil
			if !found {
				p.ConfirmedNegative("placement:" + projectID)
			}
		case err == nil:
			// The copy said "not here", the primary could not confirm it:
			// the copy's answer stands.
		default:
			err = perr
		}
	}
	// Kept from now, after the reads: a read that took long does not shorten
	// how long its answer is kept.
	entry := placementEntry{pl: pl, found: found, until: time.Now().Add(placementTTL)}
	switch {
	case err != nil && cached && e.err == nil:
		RequestSpan(ctx).SetAttributes(attribute.Bool(AttrPlatformStalePlacement, true))
		entry = placementEntry{pl: e.pl, found: e.found, stale: true, until: time.Now().Add(placementRetry)}
	case err != nil && p.holds(ctx, projectID):
		RequestSpan(ctx).SetAttributes(attribute.Bool(AttrPlatformStalePlacement, true))
		entry = placementEntry{pl: Placement{ProjectID: projectID, Cell: p.cfg.Self, Jurisdiction: Jurisdiction(p.cfg.Self), EdgeCache: EdgeCacheNone},
			found: true, stale: true, until: time.Now().Add(placementRetry)}
	case err != nil:
		entry = placementEntry{err: err, until: time.Now().Add(placementRetry)}
	case !found:
		entry.until = time.Now().Add(placementMissTTL)
	}
	p.plMu.Lock()
	if len(p.pl) >= placementMax {
		for id, e := range p.pl {
			if !e.found {
				delete(p.pl, id)
			}
		}
	}
	prev, ok := p.pl[projectID]
	// Requests that read at once log one failure, not one each.
	first := !ok || !time.Now().Before(prev.until)
	p.pl[projectID] = entry
	p.plMu.Unlock()
	if first && (cerr != nil || perr != nil) {
		slog.ErrorContext(ctx, "cell: placement read failed", slog.String("source", src.Name()), slog.Any("err", cerr), slog.Any("primary_err", perr))
	}
	return entry.pl, entry.found, entry.err
}

// holds says whether the cell's own database holds projectID, which then is
// the cell's to serve when the directory cannot be read (ADR 097 §5). It
// waits at most PlatformReadTimeout.
func (p *Platform) holds(ctx context.Context, projectID string) bool {
	if p.own == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), PlatformReadTimeout)
	defer cancel()
	pool, err := p.own(ctx)
	if err != nil {
		return false
	}
	var held bool
	err = pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM zitadel_nextgen.projects WHERE id = $1)`, projectID).Scan(&held)
	return err == nil && held
}

func (p *Platform) readPlacement(ctx context.Context, open func(context.Context) (*pgxpool.Pool, error), projectID string) (Placement, bool, error) {
	pool, err := open(ctx)
	if err != nil {
		return Placement{}, false, err
	}
	pl := Placement{ProjectID: projectID}
	err = pool.QueryRow(ctx,
		`SELECT cell, jurisdiction, edge_cache FROM zitadel_nextgen.project_registry WHERE project_id = $1 AND state = 'active' AND cell <> ''`, projectID).
		Scan(&pl.Cell, &pl.Jurisdiction, &pl.EdgeCache)
	if errors.Is(err, pgx.ErrNoRows) {
		return Placement{}, false, nil
	}
	if err != nil {
		return Placement{}, false, err
	}
	if pl.Jurisdiction == "" {
		pl.Jurisdiction = Jurisdiction(pl.Cell)
	}
	return pl, true, nil
}

// StartHeartbeat makes a control plane write its heartbeat every second,
// until ctx ends. Cells compare the copy's heartbeat with the primary's to
// know how far behind their copy is.
func (rt *Runtime) StartHeartbeat(ctx context.Context) {
	cfg := rt.Config()
	d := cfg.directory()
	if !cfg.IsControlPlane() || d == nil {
		return
	}
	go func() {
		t := time.NewTicker(heartbeatEvery)
		defer t.Stop()
		var lastErr time.Time
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			if err := d.beat(ctx); err != nil && time.Since(lastErr) > time.Minute {
				lastErr = time.Now()
				slog.ErrorContext(ctx, "cell: heartbeat failed", slog.Any("err", err))
			}
		}
	}()
}

func (d *Directory) beat(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, heartbeatEvery)
	defer cancel()
	pool, err := d.open(ctx)
	if err != nil {
		return err
	}
	// A row the database beats (pg_cron, source 'db') is left alone while
	// that beat runs; one it stopped beating (a job that failed, a writer
	// in a region without pg_cron) is kept fresh here, so cells do not read
	// a stopped job as a lagging copy. Taken over at 2 s, the row is never
	// staleSwitch old.
	_, err = pool.Exec(ctx, `INSERT INTO zitadel_nextgen.cell_platform_heartbeat (id, at, source) VALUES (true, clock_timestamp(), 'app')
		ON CONFLICT (id) DO UPDATE SET at = EXCLUDED.at
		WHERE cell_platform_heartbeat.source = 'app' OR cell_platform_heartbeat.at < clock_timestamp() - interval '2 seconds'`)
	return err
}
