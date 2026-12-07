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
// plane's own database, in a table the POC creates itself (no migration: the
// table only exists where a control plane runs).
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

// directoryDDL creates the table and its feed head. Every placement written
// takes the next seq from the head row, in the transaction that writes it: the
// row lock makes writers take turns, so seq order is commit order and a cell
// reading "seq > its cursor" never skips a row that commits late (a Postgres
// sequence hands out numbers before commit, out of commit order). The head's
// epoch names this copy of the directory: a directory created anew (or
// restored with lower seqs) gets another epoch, and a cell seeing it change
// reads everything again instead of waiting for seqs it already passed.
const directoryDDL = `CREATE TABLE IF NOT EXISTS zitadel_nextgen.cell_directory (
	project_id TEXT PRIMARY KEY,
	cell TEXT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE SEQUENCE IF NOT EXISTS zitadel_nextgen.cell_directory_seq;
ALTER TABLE zitadel_nextgen.cell_directory
	ADD COLUMN IF NOT EXISTS seq BIGINT NOT NULL DEFAULT nextval('zitadel_nextgen.cell_directory_seq');
CREATE INDEX IF NOT EXISTS cell_directory_seq_idx ON zitadel_nextgen.cell_directory (seq);
ALTER TABLE zitadel_nextgen.cell_directory
	ADD COLUMN IF NOT EXISTS jurisdiction TEXT NOT NULL DEFAULT '',
	ADD COLUMN IF NOT EXISTS edge_cache TEXT NOT NULL DEFAULT 'jurisdiction';
CREATE TABLE IF NOT EXISTS zitadel_nextgen.cell_directory_head (
	id BOOLEAN PRIMARY KEY DEFAULT true CHECK (id),
	seq BIGINT NOT NULL,
	epoch TEXT NOT NULL
);
INSERT INTO zitadel_nextgen.cell_directory_head (id, seq, epoch)
	SELECT true,
		GREATEST((SELECT COALESCE(max(seq), 0) FROM zitadel_nextgen.cell_directory),
			(SELECT last_value FROM zitadel_nextgen.cell_directory_seq)),
		md5(random()::text || clock_timestamp()::text)
	ON CONFLICT (id) DO NOTHING`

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
		if _, err := pool.Exec(ctx, directoryDDL); err != nil {
			pool.Close()
			return nil, fmt.Errorf("cell directory: create table: %w", err)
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
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// The head row stays locked until commit: the next writer waits, so
		// a higher seq is never visible before a lower one.
		var seq int64
		if err := tx.QueryRow(ctx,
			`UPDATE zitadel_nextgen.cell_directory_head SET seq = seq + 1 WHERE id RETURNING seq`).Scan(&seq); err != nil {
			return err
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO zitadel_nextgen.cell_directory (project_id, cell, jurisdiction, seq) VALUES ($1, $2, $3, $4)
			 ON CONFLICT (project_id) DO UPDATE
			 SET cell = EXCLUDED.cell, jurisdiction = EXCLUDED.jurisdiction, seq = EXCLUDED.seq`,
			projectID, cell, Jurisdiction(cell), seq)
		return err
	}); err != nil {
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

// Placement is one project's cell, as the feed hands it out, with the policy
// every cell applies to the project's data.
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
	Seq       int64  `json:"seq"`
}

// Jurisdiction is the legal area a cell is in, by its code's letters
// ("eu1" -> "EU"). The POC has no registry of cells beyond their codes.
func Jurisdiction(cell string) string {
	return strings.ToUpper(strings.TrimRight(cell, "0123456789"))
}

// Since returns up to limit placements written after seq, oldest first, and
// the directory's epoch: a cursor is only meaningful within one epoch.
func (d *Directory) Since(ctx context.Context, seq int64, limit int) ([]Placement, string, error) {
	pool, err := d.open(ctx)
	if err != nil {
		return nil, "", err
	}
	var (
		out   []Placement
		epoch string
	)
	// One snapshot for the epoch and the rows.
	err = pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT epoch FROM zitadel_nextgen.cell_directory_head WHERE id`).Scan(&epoch); err != nil {
			return err
		}
		rows, err := tx.Query(ctx,
			`SELECT project_id, cell, jurisdiction, edge_cache, seq FROM zitadel_nextgen.cell_directory
			 WHERE seq > $1 ORDER BY seq LIMIT $2`, seq, limit)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Placement, error) {
			var p Placement
			err := row.Scan(&p.ProjectID, &p.Cell, &p.Jurisdiction, &p.EdgeCache, &p.Seq)
			if p.Jurisdiction == "" {
				p.Jurisdiction = Jurisdiction(p.Cell)
			}
			return p, err
		})
		return err
	})
	if err != nil {
		return nil, "", fmt.Errorf("cell directory: since: %w", err)
	}
	return out, epoch, nil
}

// Revision is the authz revision a control-plane answer or write is stamped
// with: the control plane database's clock in milliseconds, one clock for
// every control-plane instance (each instance's own clock may run apart, and
// a cell compares revisions from any of them). The local clock stands in
// when the database cannot be read.
func (d *Directory) Revision(ctx context.Context) int64 {
	if d != nil {
		if pool, err := d.open(ctx); err == nil {
			var v int64
			if err := pool.QueryRow(ctx, `SELECT (extract(epoch FROM clock_timestamp()) * 1000)::bigint`).Scan(&v); err == nil {
				return v
			}
		}
	}
	return time.Now().UnixMilli()
}

// Revision is DefaultDirectory's Revision.
func Revision(ctx context.Context) int64 {
	return DefaultDirectory().Revision(ctx)
}
