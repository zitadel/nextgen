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

const directoryDDL = `CREATE TABLE IF NOT EXISTS zitadel_nextgen.cell_directory (
	project_id TEXT PRIMARY KEY,
	cell TEXT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
)`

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
		cfg, err := pgxpool.ParseConfig(d.dsn)
		if err != nil {
			d.err = fmt.Errorf("cell directory: %w", err)
			return
		}
		cfg.MaxConns = 2
		// Through the transaction pooler: no prepared statements.
		cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
		for key := range cfg.ConnConfig.RuntimeParams {
			if key == "default_query_exec_mode" || len(key) > 5 && key[:5] == "pool_" {
				delete(cfg.ConnConfig.RuntimeParams, key)
			}
		}
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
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
		 ON CONFLICT (project_id) DO UPDATE SET cell = EXCLUDED.cell`, projectID, cell); err != nil {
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
