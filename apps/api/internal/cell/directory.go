package cell

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Directory maps a project to the cell that holds it. It lives in the control
// plane's own database, in a table the POC creates itself (no migration: the
// table only exists where a control plane runs).
type Directory struct {
	dsn   string
	once  sync.Once
	pool  *pgxpool.Pool
	err   error
	cache sync.Map // project id -> dirEntry
}

// dirTTL bounds how long a server keeps a project's cell: a project moved to
// another cell is found within it.
const dirTTL = time.Minute

type dirEntry struct {
	cell  string
	until time.Time
}

// directoryDDL creates the table and its change sequence: every placement
// written takes the next seq, so a cell asks for what changed since the last
// seq it saw (the placement feed).
const directoryDDL = `CREATE TABLE IF NOT EXISTS zitadel_nextgen.cell_directory (
	project_id TEXT PRIMARY KEY,
	cell TEXT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE SEQUENCE IF NOT EXISTS zitadel_nextgen.cell_directory_seq;
ALTER TABLE zitadel_nextgen.cell_directory
	ADD COLUMN IF NOT EXISTS seq BIGINT NOT NULL DEFAULT nextval('zitadel_nextgen.cell_directory_seq');
CREATE INDEX IF NOT EXISTS cell_directory_seq_idx ON zitadel_nextgen.cell_directory (seq)`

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
	d.once.Do(func() {
		pool, err := openPool(ctx, d.dsn)
		if err != nil {
			d.err = fmt.Errorf("cell directory: %w", err)
			return
		}
		if _, err := pool.Exec(ctx, directoryDDL); err != nil {
			pool.Close()
			d.err = fmt.Errorf("cell directory: create table: %w", err)
			return
		}
		d.pool = pool
	})
	return d.pool, d.err
}

// Put records that projectID lives in cell.
func (d *Directory) Put(ctx context.Context, projectID, cell string) error {
	pool, err := d.open(ctx)
	if err != nil {
		return err
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO zitadel_nextgen.cell_directory (project_id, cell) VALUES ($1, $2)
		 ON CONFLICT (project_id) DO UPDATE
		 SET cell = EXCLUDED.cell, seq = nextval('zitadel_nextgen.cell_directory_seq')`, projectID, cell); err != nil {
		return fmt.Errorf("cell directory: put: %w", err)
	}
	d.cache.Store(projectID, dirEntry{cell: cell, until: time.Now().Add(dirTTL)})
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
	pool, err := d.open(ctx)
	if err != nil {
		return "", err
	}
	var cell string
	err = pool.QueryRow(ctx, `SELECT cell FROM zitadel_nextgen.cell_directory WHERE project_id = $1`, projectID).Scan(&cell)
	if errors.Is(err, pgx.ErrNoRows) {
		// Not cached: a project created a moment ago on another instance
		// must still be found.
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("cell directory: get: %w", err)
	}
	d.cache.Store(projectID, dirEntry{cell: cell, until: time.Now().Add(dirTTL)})
	return cell, nil
}

// Placement is one project's cell, as the feed hands it out.
type Placement struct {
	ProjectID string `json:"project_id"`
	Cell      string `json:"cell"`
	Seq       int64  `json:"seq"`
}

// Since returns up to limit placements written after seq, oldest first.
func (d *Directory) Since(ctx context.Context, seq int64, limit int) ([]Placement, error) {
	pool, err := d.open(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx,
		`SELECT project_id, cell, seq FROM zitadel_nextgen.cell_directory WHERE seq > $1 ORDER BY seq LIMIT $2`, seq, limit)
	if err != nil {
		return nil, fmt.Errorf("cell directory: since: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Placement, error) {
		var p Placement
		err := row.Scan(&p.ProjectID, &p.Cell, &p.Seq)
		return p, err
	})
	if err != nil {
		return nil, fmt.Errorf("cell directory: since: %w", err)
	}
	return out, nil
}
