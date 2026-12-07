package cell

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Directory maps a project to the cell that holds it. It lives in the control
// plane's own database, in a table Migrate creates (it only exists where a
// control plane runs).
type Directory struct {
	dsn   string
	db    lazyPool
	cache sync.Map // project id -> dirEntry

	// missing holds project ids the directory did not have, briefly: a
	// public path names any proj_ id a caller makes up, and each must not
	// cost a query. Bounded; it starts over when full.
	missMu  sync.Mutex
	missing map[string]time.Time
}

const (
	// dirMissTTL is how long an unknown project stays unknown. Ids are
	// minted, not chosen, so nobody asks for one before it exists; a project
	// created on another instance is found once this passes.
	dirMissTTL = 10 * time.Second
	dirMissMax = 10000
)

// dirTTL bounds how long a server keeps a project's cell: a project moved to
// another cell is found within it.
const dirTTL = time.Minute

type dirEntry struct {
	cell  string
	until time.Time
}

// directoryDDL creates the directory: a project's cell and the policy for its
// data. Cells read it from their copy of the control plane's database.
const directoryDDL = `CREATE TABLE IF NOT EXISTS zitadel_nextgen.cell_directory (
	project_id TEXT PRIMARY KEY,
	cell TEXT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE zitadel_nextgen.cell_directory
	ADD COLUMN IF NOT EXISTS jurisdiction TEXT NOT NULL DEFAULT '',
	ADD COLUMN IF NOT EXISTS edge_cache TEXT NOT NULL DEFAULT 'jurisdiction'`

var (
	dirOnce sync.Once
	dir     *Directory
)

// DefaultDirectory is the control plane's directory, nil elsewhere.
func DefaultDirectory() *Directory {
	dirOnce.Do(func() {
		cfg := Load()
		if cfg.IsControlPlane() && cfg.Directory != "" {
			dir = &Directory{dsn: cfg.Directory}
		}
	})
	return dir
}

func (d *Directory) open(ctx context.Context) (*pgxpool.Pool, error) {
	return d.db.get(ctx, func(ctx context.Context) (*pgxpool.Pool, error) {
		pool, err := openPool(ctx, d.dsn)
		if err != nil {
			return nil, fmt.Errorf("cell directory: %w", err)
		}
		return pool, nil
	})
}

// Put records that projectID lives in cell.
func (d *Directory) Put(ctx context.Context, projectID, cell string) error {
	pool, err := d.open(ctx)
	if err != nil {
		return err
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO zitadel_nextgen.cell_directory (project_id, cell, jurisdiction) VALUES ($1, $2, $3)
		 ON CONFLICT (project_id) DO UPDATE SET cell = EXCLUDED.cell, jurisdiction = EXCLUDED.jurisdiction`,
		projectID, cell, Jurisdiction(cell)); err != nil {
		return fmt.Errorf("cell directory: put: %w", err)
	}
	d.cache.Store(projectID, dirEntry{cell: cell, until: time.Now().Add(dirTTL)})
	d.missMu.Lock()
	delete(d.missing, projectID)
	d.missMu.Unlock()
	return nil
}

// Get returns the cell of projectID, "" for a project the control plane
// holds itself (or does not know).
func (d *Directory) Get(ctx context.Context, projectID string) (string, error) {
	if v, ok := d.cache.Load(projectID); ok {
		if e := v.(dirEntry); time.Now().Before(e.until) {
			return e.cell, nil
		}
		d.cache.Delete(projectID)
	}
	d.missMu.Lock()
	until, miss := d.missing[projectID]
	d.missMu.Unlock()
	if miss && time.Now().Before(until) {
		return "", nil
	}
	pool, err := d.open(ctx)
	if err != nil {
		return "", err
	}
	var cell string
	err = pool.QueryRow(ctx, `SELECT cell FROM zitadel_nextgen.cell_directory WHERE project_id = $1`, projectID).Scan(&cell)
	if errors.Is(err, pgx.ErrNoRows) {
		d.missMu.Lock()
		if d.missing == nil || len(d.missing) >= dirMissMax {
			d.missing = map[string]time.Time{}
		}
		d.missing[projectID] = time.Now().Add(dirMissTTL)
		d.missMu.Unlock()
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("cell directory: get: %w", err)
	}
	d.cache.Store(projectID, dirEntry{cell: cell, until: time.Now().Add(dirTTL)})
	return cell, nil
}

// Placement is one project's cell, with the policy every cell applies to the
// project's data.
type Placement struct {
	ProjectID string `json:"project_id"`
	Cell      string `json:"cell"`
	// Jurisdiction is the legal area the project's cell is in ("EU", "US").
	Jurisdiction string `json:"jurisdiction"`
	// EdgeCache is where the project's answers may be cached:
	// "none", "jurisdiction" (only by cells and edges in its jurisdiction,
	// the default) or "global". A cell outside the jurisdiction of a
	// "jurisdiction" project relays and keeps nothing.
	EdgeCache string `json:"edge_cache"`
}

// Jurisdiction is the legal area a cell is in, by its code's letters
// ("eu1" -> "EU"). There is no registry of cells beyond their codes.
func Jurisdiction(cell string) string {
	return strings.ToUpper(strings.TrimRight(cell, "0123456789"))
}
