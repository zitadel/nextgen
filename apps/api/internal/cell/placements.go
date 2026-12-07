package cell

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/propagation"
)

// FeedPath is where the control plane publishes which cell holds each
// project, for cells only (a cell's signed bearer, FeedPrefix).
const FeedPath = "/.well-known/zitadel/placements"

const (
	feedPage = 1000
	// placementsFresh is how old a cell's copy may get before a request
	// starts a refresh in the background.
	placementsFresh = 30 * time.Second
	// missRefresh is how often an unknown project may make a request wait
	// for a refresh: a project created a moment ago in another cell must be
	// found, and a flood of made-up ids must not reach the control plane.
	missRefresh = 5 * time.Second
	// fullResync is how often a cell reads the whole directory again, a few
	// pages per refresh. The feed's seq order is commit order (the
	// directory's head row), so the incremental feed skips nothing; the full
	// pass is a safety net for rows a control plane of an older version
	// wrote with a plain sequence.
	fullResync  = time.Hour
	fullPages   = 5
	syncTimeout = 3 * time.Second
)

// Placements is a cell's own copy of the control plane's directory: every
// project's cell, kept in the cell's database (so it survives a cold start and
// a control-plane outage) and in memory. A cell reads it to send a request for
// a project another cell holds there, once.
type Placements struct {
	cfg Config
	dsn string
	db  lazyPool

	mu       sync.RWMutex
	cells    map[string]Placement
	seq      int64
	synced   time.Time
	missSync time.Time
	fullAt   time.Time
	fullSeq  int64
	// epoch is the directory copy the cursor belongs to ("" before the
	// first answer that names one).
	epoch string

	syncing sync.Mutex

	// platform answers every lookup in the global control plane mode, from
	// the copy of the control plane's directory; the feed is not used.
	platform *Platform
}

const placementsDDL = `CREATE TABLE IF NOT EXISTS zitadel_nextgen.cell_placements (
	project_id TEXT PRIMARY KEY,
	cell TEXT NOT NULL,
	seq BIGINT NOT NULL
);
ALTER TABLE zitadel_nextgen.cell_placements
	ADD COLUMN IF NOT EXISTS jurisdiction TEXT NOT NULL DEFAULT '',
	ADD COLUMN IF NOT EXISTS edge_cache TEXT NOT NULL DEFAULT 'jurisdiction';
CREATE TABLE IF NOT EXISTS zitadel_nextgen.cell_placements_epoch (
	id BOOLEAN PRIMARY KEY DEFAULT true CHECK (id),
	epoch TEXT NOT NULL
)`

var (
	placementsOnce sync.Once
	placements     *Placements
)

// DefaultPlacements is a cell's placement copy, nil on anything else.
func DefaultPlacements() *Placements {
	placementsOnce.Do(func() {
		cfg := Load()
		if pf := DefaultPlatform(); pf != nil {
			// The global control plane mode: the copy of the control
			// plane's database is the placement copy.
			placements = &Placements{cfg: cfg, platform: pf, cells: map[string]Placement{}}
		} else if cfg.IsCell() && cfg.Directory != "" && (len(cfg.Secret) > 0 || len(cfg.HopKey) > 0) {
			placements = &Placements{cfg: cfg, dsn: cfg.Directory, cells: map[string]Placement{}}
		}
	})
	return placements
}

func (p *Placements) open(ctx context.Context) (*pgxpool.Pool, error) {
	return p.db.get(ctx, func(ctx context.Context) (*pgxpool.Pool, error) {
		pool, err := openPool(ctx, p.dsn)
		if err != nil {
			return nil, fmt.Errorf("cell placements: %w", err)
		}
		fail := func(what string, err error) (*pgxpool.Pool, error) {
			pool.Close()
			return nil, fmt.Errorf("cell placements: %s: %w", what, err)
		}
		rows, err := pool.Query(ctx, `SELECT project_id, cell, jurisdiction, edge_cache, seq FROM zitadel_nextgen.cell_placements`)
		if err != nil {
			return fail("load", err)
		}
		all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Placement, error) {
			var pl Placement
			err := row.Scan(&pl.ProjectID, &pl.Cell, &pl.Jurisdiction, &pl.EdgeCache, &pl.Seq)
			return pl, err
		})
		if err != nil {
			return fail("load", err)
		}
		var epoch string
		if err := pool.QueryRow(ctx, `SELECT epoch FROM zitadel_nextgen.cell_placements_epoch WHERE id`).Scan(&epoch); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fail("load epoch", err)
		}
		p.mu.Lock()
		p.epoch = epoch
		p.mu.Unlock()
		p.apply(all)
		return pool, nil
	})
}

func (p *Placements) apply(batch []Placement) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, pl := range batch {
		// A full pass can bring an older row than an incremental one did.
		if old, ok := p.cells[pl.ProjectID]; ok && old.Seq > pl.Seq {
			continue
		}
		p.cells[pl.ProjectID] = pl
		if pl.Seq > p.seq {
			p.seq = pl.Seq
		}
	}
}

// Lookup returns the placement of projectID, if the copy knows it. A stale
// copy is refreshed in the background; an unknown project waits for one
// refresh at most every missRefresh.
func (p *Placements) Lookup(ctx context.Context, projectID string) (Placement, bool) {
	if p.platform != nil {
		return p.platform.Placement(ctx, projectID)
	}
	if _, err := p.open(ctx); err != nil {
		slog.ErrorContext(ctx, "cell: placements unavailable", slog.Any("err", err))
		return Placement{}, false
	}
	p.mu.RLock()
	pl, ok := p.cells[projectID]
	synced, missSync := p.synced, p.missSync
	p.mu.RUnlock()
	now := time.Now()
	if ok {
		if now.Sub(synced) > placementsFresh {
			go p.refresh(context.WithoutCancel(ctx))
		}
		return pl, true
	}
	if now.Sub(missSync) < missRefresh {
		return Placement{}, false
	}
	p.mu.Lock()
	p.missSync = now
	p.mu.Unlock()
	p.refresh(ctx)
	p.mu.RLock()
	pl, ok = p.cells[projectID]
	p.mu.RUnlock()
	return pl, ok
}

// refresh pulls what changed since the copy's seq from the control plane's
// feed into the cell's database and memory. One runs at a time; a caller that
// finds one running does not wait.
func (p *Placements) refresh(ctx context.Context) {
	if !p.syncing.TryLock() {
		return
	}
	defer p.syncing.Unlock()
	ctx, cancel := context.WithTimeout(ctx, syncTimeout)
	defer cancel()
	for {
		p.mu.RLock()
		since, known := p.seq, p.epoch
		p.mu.RUnlock()
		batch, epoch, err := p.fetch(ctx, since)
		if err != nil {
			slog.WarnContext(ctx, "cell: placement feed unavailable", slog.Any("err", err))
			return
		}
		if epoch != "" && epoch != known {
			// Another directory (or the first one this copy hears of): the
			// cursor means nothing there. Start over from the beginning.
			if err := p.reset(ctx, epoch); err != nil {
				slog.WarnContext(ctx, "cell: placements not reset", slog.Any("err", err))
				return
			}
			slog.InfoContext(ctx, "cell: placement directory epoch changed, reading all", slog.String("epoch", epoch))
			continue
		}
		if err := p.store(ctx, batch); err != nil {
			slog.WarnContext(ctx, "cell: placements not stored", slog.Any("err", err))
			return
		}
		p.apply(batch)
		if len(batch) < feedPage {
			p.mu.Lock()
			p.synced = time.Now()
			p.mu.Unlock()
			break
		}
	}
	p.fullPass(ctx)
}

// fullPass reads up to fullPages pages of the whole directory, from where the
// last pass stopped, once fullResync has passed since the last complete one.
func (p *Placements) fullPass(ctx context.Context) {
	p.mu.RLock()
	due := time.Since(p.fullAt) > fullResync
	cursor := p.fullSeq
	p.mu.RUnlock()
	if !due {
		return
	}
	for range fullPages {
		batch, epoch, err := p.fetch(ctx, cursor)
		if err != nil {
			slog.WarnContext(ctx, "cell: placement full pass stopped", slog.Any("err", err))
			return
		}
		p.mu.RLock()
		known := p.epoch
		p.mu.RUnlock()
		if epoch != "" && epoch != known {
			// The incremental refresh resets the copy on its next run.
			return
		}
		if err := p.store(ctx, batch); err != nil {
			slog.WarnContext(ctx, "cell: placements not stored", slog.Any("err", err))
			return
		}
		p.apply(batch)
		for _, pl := range batch {
			cursor = max(cursor, pl.Seq)
		}
		p.mu.Lock()
		if len(batch) < feedPage {
			p.fullAt, p.fullSeq = time.Now(), 0
			p.mu.Unlock()
			return
		}
		p.fullSeq = cursor
		p.mu.Unlock()
	}
}

// reset empties the copy for a new directory epoch, in the cell's database
// and memory. Until the feed is read again a lookup misses, and the request
// goes to the control plane, which knows every project.
func (p *Placements) reset(ctx context.Context, epoch string) error {
	pool, err := p.open(ctx)
	if err != nil {
		return err
	}
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM zitadel_nextgen.cell_placements`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO zitadel_nextgen.cell_placements_epoch (id, epoch) VALUES (true, $1)
			ON CONFLICT (id) DO UPDATE SET epoch = EXCLUDED.epoch`, epoch)
		return err
	}); err != nil {
		return err
	}
	p.mu.Lock()
	p.cells = map[string]Placement{}
	p.seq, p.epoch = 0, epoch
	p.fullAt, p.fullSeq = time.Now(), 0
	p.mu.Unlock()
	return nil
}

func (p *Placements) fetch(ctx context.Context, since int64) ([]Placement, string, error) {
	bearer, err := p.cfg.SignFeed(time.Now())
	if err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s%s?since=%d", p.cfg.ControlPlaneBase(), FeedPath, since), nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Accept", "application/json")
	if p.cfg.Bypass != "" {
		req.Header.Set(bypassHeader, p.cfg.Bypass)
	}
	propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("placement feed answered %d", resp.StatusCode)
	}
	var page struct {
		Epoch      string      `json:"epoch"`
		Placements []Placement `json:"placements"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&page); err != nil {
		return nil, "", fmt.Errorf("placement feed: %w", err)
	}
	return page.Placements, page.Epoch, nil
}

func (p *Placements) store(ctx context.Context, batch []Placement) error {
	if len(batch) == 0 {
		return nil
	}
	pool, err := p.open(ctx)
	if err != nil {
		return err
	}
	ids := make([]string, len(batch))
	cells := make([]string, len(batch))
	jurisdictions := make([]string, len(batch))
	edgeCaches := make([]string, len(batch))
	seqs := make([]int64, len(batch))
	for i, pl := range batch {
		ids[i], cells[i], jurisdictions[i], edgeCaches[i], seqs[i] = pl.ProjectID, pl.Cell, pl.Jurisdiction, pl.EdgeCache, pl.Seq
	}
	_, err = pool.Exec(ctx, `INSERT INTO zitadel_nextgen.cell_placements (project_id, cell, jurisdiction, edge_cache, seq)
		SELECT * FROM unnest($1::text[], $2::text[], $3::text[], $4::text[], $5::bigint[])
		ON CONFLICT (project_id) DO UPDATE
		SET cell = EXCLUDED.cell, jurisdiction = EXCLUDED.jurisdiction, edge_cache = EXCLUDED.edge_cache, seq = EXCLUDED.seq
		WHERE cell_placements.seq < EXCLUDED.seq`, ids, cells, jurisdictions, edgeCaches, seqs)
	return err
}

// serveFeed answers a cell's feed request on the control plane: the
// placements written after ?since, oldest first, a page at a time, with the
// directory's epoch (a cell holding another epoch starts over).
func (c *controlPlane) serveFeed(w http.ResponseWriter, r *http.Request) {
	bearer, _ := cutBearer(r.Header.Get("Authorization"))
	cellID, err := c.cfg.VerifyFeed(bearer, time.Now())
	if err != nil {
		writeError(w, http.StatusUnauthorized, "cell.feed_unauthorized", "the placement feed is for cells only")
		return
	}
	if c.dir == nil {
		writeError(w, http.StatusServiceUnavailable, "cell.directory_unavailable", "the cell directory could not be read")
		return
	}
	var since int64
	if v := r.URL.Query().Get("since"); v != "" {
		if _, err := fmt.Sscan(v, &since); err != nil || since < 0 {
			writeError(w, http.StatusBadRequest, "cell.feed_since", "since must be a non-negative integer")
			return
		}
	}
	batch, epoch, err := c.dir.Since(r.Context(), since, feedPage)
	if err != nil {
		slog.ErrorContext(r.Context(), "cell: placement feed failed", slog.Any("err", err))
		writeError(w, http.StatusServiceUnavailable, "cell.directory_unavailable", "the cell directory could not be read")
		return
	}
	if batch == nil {
		batch = []Placement{}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{"cell": cellID, "epoch": epoch, "placements": batch})
}

func cutBearer(h string) (string, bool) {
	if len(h) > 7 && (h[:7] == "Bearer " || h[:7] == "bearer ") {
		return h[7:], true
	}
	return "", false
}

var errNoPool = errors.New("no pool")

func openPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	if dsn == "" {
		return nil, errNoPool
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 2
	// Through the transaction pooler: no prepared statements.
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	for key := range cfg.ConnConfig.RuntimeParams {
		if key == "default_query_exec_mode" || len(key) > 5 && key[:5] == "pool_" {
			delete(cfg.ConnConfig.RuntimeParams, key)
		}
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}
