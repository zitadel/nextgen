package cell

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// The global control plane mode (NEXTGEN_CELL_PLATFORM_LOCAL=on): the control
// plane's database is replicated to every region (an Aurora Global Database:
// the writer next to the control plane, a read-only secondary next to each
// cell), and a cell reads platform data from its region's copy instead of
// asking the control plane. Platform data is the platform project's people,
// sessions, tokens, teams and grants, and the directory of which cell holds
// which project.
//
// A copy lags the writer (typically well under a second). That lag is
// accepted, not handled in product code: there is no revision to wait for.
// Two things are not lag and are handled here, in one reader of the two
// databases (Platform):
//
//   - A copy cannot tell "not arrived yet" from "does not exist". A negative
//     answer about a credential, a grant or a placement is read once more on
//     the primary (ConfirmAllowed), behind a short negative cache and a rate
//     limit. A false 401 would make the console drop every cookie of ours.
//   - The staleness fuse. The control plane writes a heartbeat row every
//     second; a background probe on each cell compares the copy's heartbeat
//     with the primary's. More than staleSwitch behind, the reader uses the
//     primary. With the primary unreachable and the copy more than
//     staleFailClosed old, requests a platform credential authenticates fail
//     closed (503); everything else, customer sign-ins included, goes on.
//
// The control plane's own writes stay where they are: a platform write that
// enters a cell is relayed to the control plane, as before.

const (
	heartbeatEvery  = time.Second
	probeEvery      = time.Second
	probeTimeout    = 1500 * time.Millisecond
	probeFresh      = 3 * time.Second
	staleSwitch     = 5 * time.Second
	staleFailClosed = 45 * time.Second
	// platformConnLifetime is how long a connection to either database
	// lives: a new one resolves the endpoint's name again, so a writer that
	// moved region (a global database switchover) is found within it.
	platformConnLifetime = 30 * time.Second
	// confirmNegativeTTL is how long a negative the primary confirmed stays
	// confirmed: a made-up credential or project id costs the primary one
	// read per this, not one per request.
	confirmNegativeTTL = 2 * time.Second
	confirmNegativeMax = 10000
	// confirmRate and confirmBurst bound the primary reads negatives cost an
	// instance, whatever the callers send.
	confirmRate  = 20.0
	confirmBurst = 40.0
	// placementTTL is how long a cell keeps a project's cell from the copy.
	placementTTL = 30 * time.Second
	placementMax = 50000
)

// PlatformRouteCookie tells the edge that the console's project calls go to
// a cell directly (vercel.json): the control plane sets it in the global
// control plane mode and clears it otherwise. It says nothing about the
// person; a cell authenticates the session cookie beside it.
const PlatformRouteCookie = "zitadel_cells"

// heartbeatDDL is the control plane's heartbeat and platform epoch. The epoch
// is raised by an operator after an unplanned promotion of a copy (writes the
// old writer took may be lost, revocations among them): every platform
// credential issued before it is refused, so the console signs in again.
const heartbeatDDL = `CREATE TABLE IF NOT EXISTS zitadel_nextgen.cell_platform_heartbeat (
	id BOOLEAN PRIMARY KEY DEFAULT true CHECK (id),
	at TIMESTAMPTZ NOT NULL
);
CREATE TABLE IF NOT EXISTS zitadel_nextgen.cell_platform_epoch (
	id BOOLEAN PRIMARY KEY DEFAULT true CHECK (id),
	epoch BIGINT NOT NULL DEFAULT 0,
	at TIMESTAMPTZ NOT NULL DEFAULT 'epoch'
);
INSERT INTO zitadel_nextgen.cell_platform_epoch (id) VALUES (true) ON CONFLICT (id) DO NOTHING`

// readViewsDDL is the read contract cells hold the control plane to: one view
// per control-plane table in cp_read_v1, so the control plane can change a
// table (expand, then contract) while cells of the previous version read the
// view. v1 covers every table, since a cell runs the control plane's own
// read code; the cells' reader still reads the tables themselves. A cell's
// own tables (cache, placement copy) are left out, and BeforeMigrate drops
// the views before the server's migrations so they never block one.
const readViewsDDL = `CREATE SCHEMA IF NOT EXISTS cp_read_v1;
DO $$
DECLARE t text;
BEGIN
	FOR t IN SELECT tablename FROM pg_tables WHERE schemaname = 'zitadel_nextgen'
		AND tablename NOT IN ('cell_cache', 'cell_placements', 'cell_placements_epoch') LOOP
		EXECUTE format('DROP VIEW IF EXISTS cp_read_v1.%I', t);
		EXECUTE format('CREATE VIEW cp_read_v1.%I AS SELECT * FROM zitadel_nextgen.%I', t, t);
	END LOOP;
END $$`

// Platform is a cell's reader of the control plane's database in the global
// control plane mode: its region's copy, and the primary for what the copy
// does not have or when it falls behind.
type Platform struct {
	cfg              Config
	replica, primary lazyPool

	probeMu   sync.Mutex
	probeLoop sync.Once
	state     atomic.Pointer[platformState]

	confirm confirmer

	plMu sync.RWMutex
	pl   map[string]placementEntry
}

type platformState struct {
	probedAt  time.Time
	replicaOK bool
	primaryOK bool
	// staleMs is how far the copy is behind the primary; with the primary
	// unreachable, how old the copy's heartbeat is.
	staleMs int64
	// epochAt is when the platform epoch was last raised.
	epochAt time.Time
}

type placementEntry struct {
	pl    Placement
	until time.Time
}

var (
	platformOnce sync.Once
	platform     *Platform
)

// DefaultPlatform is the cell's platform reader in the global control plane
// mode, nil otherwise.
func DefaultPlatform() *Platform {
	platformOnce.Do(func() {
		cfg := Load()
		if cfg.IsCell() && cfg.PlatformLocal && !cfg.ReadsPlatformLocally() {
			slog.Error("cell: NEXTGEN_CELL_PLATFORM_LOCAL is on, but NEXTGEN_CELL_PLATFORM_DSN or NEXTGEN_CELL_PLATFORM_PRIMARY_DSN is missing; asking the control plane instead")
		}
		if cfg.ReadsPlatformLocally() {
			platform = newPlatform(cfg)
			slog.Info("cell: reading platform data from the local copy of the control plane's database", slog.String("cell", cfg.Self))
		}
	})
	return platform
}

// LogPlatformMode says at start whether this server runs the global control
// plane mode and with which databases (hosts only), so a deployment shows
// whether the flag took.
func LogPlatformMode() {
	cfg := Load()
	if !cfg.PlatformLocal {
		return
	}
	role := "control plane"
	if cfg.IsCell() {
		role = "cell " + cfg.Self
	}
	slog.Info("cell: global control plane mode",
		slog.String("role", role),
		slog.Bool("platform_local", true),
		slog.Bool("reads_locally", cfg.ReadsPlatformLocally()),
		slog.String("replica_host", dsnHost(cfg.PlatformDSN)),
		slog.String("primary_host", dsnHost(cfg.PlatformPrimaryDSN)),
	)
	if cfg.IsCell() {
		DefaultPlatform()
	}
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
// the global control plane mode: few connections, each living
// platformConnLifetime, so a moved writer is found by name again.
func OpenPlatformPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := PlatformPoolConfig(dsn, 2)
	if err != nil {
		return nil, err
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}

// PlatformPoolConfig is the pool configuration of OpenPlatformPool with
// maxConns connections, for a caller that opens the pool itself.
func PlatformPoolConfig(dsn string, maxConns int32) (*pgxpool.Config, error) {
	if dsn == "" {
		return nil, errNoPool
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = maxConns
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
	// StaleMs is how far the copy is behind, as the last probe measured.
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
	src := PlatformSource{StaleMs: st.staleMs}
	if st.primaryOK && (!st.replicaOK || st.staleMs > staleSwitch.Milliseconds()) {
		src.Primary = true
	}
	if !st.primaryOK && (!st.replicaOK || st.staleMs > staleFailClosed.Milliseconds()) {
		src.FailClosed = true
	}
	return src
}

// The span attributes of the global control plane mode. They are not under
// zitadel.cell: that is a string attribute itself, and Datadog drops a key
// nested under one.
const (
	AttrPlatformSource      = "zitadel.platform.source"
	AttrPlatformStalenessMs = "zitadel.platform.staleness_ms"
	AttrPlatformFailClosed  = "zitadel.platform.fail_closed"
	AttrPlatformConfirmed   = "zitadel.platform.confirmed"
)

// RequestSpan is the span a request's attributes go on: its server span
// where the API sets this (only server spans are indexed), else the span of
// ctx.
var RequestSpan = trace.SpanFromContext

// Annotate puts src on span, the request's server span.
func (src PlatformSource) Annotate(span trace.Span) {
	span.SetAttributes(
		attribute.String(AttrPlatformSource, src.Name()),
		attribute.Int64(AttrPlatformStalenessMs, src.StaleMs),
		attribute.Bool(AttrPlatformFailClosed, src.FailClosed),
	)
}

// EpochAt is when the platform epoch was last raised: a platform credential
// issued before it is refused.
func (p *Platform) EpochAt(ctx context.Context) time.Time {
	return p.current(ctx).epochAt
}

func (p *Platform) current(ctx context.Context) platformState {
	p.probeLoop.Do(func() { go p.loop() })
	if st := p.state.Load(); st != nil && time.Since(st.probedAt) < probeFresh {
		return *st
	}
	// Stale or never probed: one caller probes, the others wait for it.
	p.probeMu.Lock()
	defer p.probeMu.Unlock()
	if st := p.state.Load(); st != nil && time.Since(st.probedAt) < probeFresh {
		return *st
	}
	st := p.probe(context.WithoutCancel(ctx))
	return st
}

func (p *Platform) loop() {
	t := time.NewTicker(probeEvery)
	defer t.Stop()
	for range t.C {
		if p.probeMu.TryLock() {
			p.probe(context.Background())
			p.probeMu.Unlock()
		}
	}
}

// probe reads the heartbeat on both databases and the epoch on the copy.
// Called with probeMu held.
func (p *Platform) probe(ctx context.Context) platformState {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	type beat struct {
		at, epochAt time.Time
		ageMs       int64
		err         error
	}
	read := func(open func(context.Context) (*pgxpool.Pool, error), out *beat) {
		pool, err := open(ctx)
		if err != nil {
			out.err = err
			return
		}
		var at, epochAt *time.Time
		var age *int64
		out.err = pool.QueryRow(ctx, `SELECT
			(SELECT at FROM zitadel_nextgen.cell_platform_heartbeat WHERE id),
			(SELECT (extract(epoch FROM clock_timestamp() - at) * 1000)::bigint FROM zitadel_nextgen.cell_platform_heartbeat WHERE id),
			(SELECT at FROM zitadel_nextgen.cell_platform_epoch WHERE id)`).Scan(&at, &age, &epochAt)
		if at != nil {
			out.at = *at
		}
		if age != nil {
			out.ageMs = *age
		}
		if epochAt != nil {
			out.epochAt = *epochAt
		}
	}
	var replica, primary beat
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); read(p.replicaPool, &replica) }()
	go func() { defer wg.Done(); read(p.primaryPool, &primary) }()
	wg.Wait()

	st := platformState{probedAt: time.Now(), replicaOK: replica.err == nil, primaryOK: primary.err == nil}
	switch {
	case st.replicaOK && st.primaryOK:
		if d := primary.at.Sub(replica.at).Milliseconds(); d > 0 {
			st.staleMs = d
		}
	case st.replicaOK:
		st.staleMs = max(replica.ageMs, 0)
	default:
		st.staleMs = staleFailClosed.Milliseconds() + 1
	}
	st.epochAt = replica.epochAt
	if primary.epochAt.After(st.epochAt) {
		st.epochAt = primary.epochAt
	}
	if prev := p.state.Load(); prev == nil || prev.replicaOK != st.replicaOK || prev.primaryOK != st.primaryOK {
		slog.Info("cell: platform databases", slog.Bool("copy_ok", st.replicaOK), slog.Bool("primary_ok", st.primaryOK),
			slog.Int64("stale_ms", st.staleMs), slog.Any("copy_err", replica.err), slog.Any("primary_err", primary.err))
	}
	p.state.Store(&st)
	return st
}

// ConfirmAllowed says whether a negative answer about key (a hash of the
// credential, a grant question, a project id) may be read again on the
// primary: not when the primary confirmed it a moment ago, and not past the
// instance's rate.
func (p *Platform) ConfirmAllowed(key string) bool {
	return p.confirm.allow(key, time.Now())
}

// ConfirmedNegative records that the primary said no to key too.
func (p *Platform) ConfirmedNegative(key string) {
	p.confirm.negative(key, time.Now())
}

type confirmer struct {
	mu     sync.Mutex
	tokens float64
	last   time.Time
	neg    map[string]time.Time
}

func (c *confirmer) allow(key string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if until, ok := c.neg[key]; ok {
		if now.Before(until) {
			return false
		}
		delete(c.neg, key)
	}
	if c.last.IsZero() {
		c.tokens = confirmBurst
	} else {
		c.tokens = min(confirmBurst, c.tokens+now.Sub(c.last).Seconds()*confirmRate)
	}
	c.last = now
	if c.tokens < 1 {
		return false
	}
	c.tokens--
	return true
}

func (c *confirmer) negative(key string, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.neg == nil || len(c.neg) >= confirmNegativeMax {
		c.neg = map[string]time.Time{}
	}
	c.neg[key] = now.Add(confirmNegativeTTL)
}

// Placement is the cell of projectID from the copy of the directory, read
// once more on the primary when the copy does not have it (a project created
// a moment ago).
func (p *Platform) Placement(ctx context.Context, projectID string) (Placement, bool) {
	now := time.Now()
	p.plMu.RLock()
	e, ok := p.pl[projectID]
	p.plMu.RUnlock()
	if ok && now.Before(e.until) {
		return e.pl, true
	}
	src := p.Source(ctx)
	open := p.replicaPool
	if src.Primary {
		open = p.primaryPool
	}
	pl, found, err := p.readPlacement(ctx, open, projectID)
	if err != nil {
		slog.ErrorContext(ctx, "cell: placement read failed", slog.String("source", src.Name()), slog.Any("err", err))
	}
	if !found && !src.Primary && p.ConfirmAllowed("placement:"+projectID) {
		pl, found, err = p.readPlacement(ctx, p.primaryPool, projectID)
		if err != nil {
			slog.ErrorContext(ctx, "cell: placement read on the primary failed", slog.Any("err", err))
		}
		RequestSpan(ctx).SetAttributes(attribute.Bool(AttrPlatformConfirmed, true))
		if !found && err == nil {
			p.ConfirmedNegative("placement:" + projectID)
		}
	}
	if !found {
		return Placement{}, false
	}
	p.plMu.Lock()
	if len(p.pl) >= placementMax {
		p.pl = map[string]placementEntry{}
	}
	p.pl[projectID] = placementEntry{pl: pl, until: now.Add(placementTTL)}
	p.plMu.Unlock()
	return pl, true
}

func (p *Platform) readPlacement(ctx context.Context, open func(context.Context) (*pgxpool.Pool, error), projectID string) (Placement, bool, error) {
	pool, err := open(ctx)
	if err != nil {
		return Placement{}, false, err
	}
	pl := Placement{ProjectID: projectID}
	err = pool.QueryRow(ctx,
		`SELECT cell, jurisdiction, edge_cache, seq FROM zitadel_nextgen.cell_directory WHERE project_id = $1`, projectID).
		Scan(&pl.Cell, &pl.Jurisdiction, &pl.EdgeCache, &pl.Seq)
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

// StartHeartbeat makes a control plane in the global control plane mode
// write its heartbeat every second, until ctx ends. Cells compare the copy's
// heartbeat with the primary's to know how far behind their copy is.
func StartHeartbeat(ctx context.Context) {
	cfg := Load()
	d := DefaultDirectory()
	if !cfg.IsControlPlane() || !cfg.PlatformLocal || d == nil {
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
	_, err = pool.Exec(ctx, `INSERT INTO zitadel_nextgen.cell_platform_heartbeat (id, at) VALUES (true, clock_timestamp())
		ON CONFLICT (id) DO UPDATE SET at = EXCLUDED.at`)
	return err
}

// setPlatformRouteCookie keeps the edge's routing cookie in step with the
// control plane's mode: set while the mode is on, cleared once it is off.
func setPlatformRouteCookie(w http.ResponseWriter, r *http.Request, on bool) {
	c, err := r.Cookie(PlatformRouteCookie)
	has := err == nil && c.Value == "local"
	switch {
	case on && !has:
		http.SetCookie(w, &http.Cookie{Name: PlatformRouteCookie, Value: "local", Path: "/", MaxAge: 3600,
			Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	case !on && err == nil:
		http.SetCookie(w, &http.Cookie{Name: PlatformRouteCookie, Value: "", Path: "/", MaxAge: -1,
			Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
}
