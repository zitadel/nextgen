package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/postgres/migration"
)

type Pool struct {
	pool       *pgxpool.Pool
	isMigrated bool
	// cell is the server's cell, bound by BindCell: the cell the ids of new
	// projects name.
	cell string
	// stopMetrics stops reporting the pool's connections.
	stopMetrics func() error
	statements
}

func newPool(pool *pgxpool.Pool) *Pool {
	stopMetrics := metrics.RegisterPool(metrics.PoolPostgres, func() metrics.PoolStats {
		stat := pool.Stat()
		return metrics.PoolStats{
			Used: int(stat.AcquiredConns()),
			Idle: int(stat.IdleConns()),
			Max:  int(stat.MaxConns()),
		}
	})
	return &Pool{
		pool:        pool,
		stopMetrics: stopMetrics,
		statements:  newStatements(pool, ""),
	}
}

// Transaction implements [database.Pool].
func (p *Pool) Transaction(ctx context.Context, fn func(ctx context.Context, tx service.Statementer[service.AllStatements]) error) error {
	return executeTransaction(ctx, p.pool, p.cell, fn)
}

// Close implements [database.Pool].
func (p *Pool) Close(ctx context.Context) error {
	// Stop reporting first, so a collection during Close does not read a
	// closed pool.
	err := p.stopMetrics()
	p.pool.Close()
	return err
}

// Ping implements [database.Pool].
func (p *Pool) Ping(ctx context.Context) error {
	return p.pool.Ping(ctx)
}

// Migrate implements [database.Pool].
func (p *Pool) Migrate(ctx context.Context) error {
	if p.isMigrated {
		return nil
	}
	db := stdlib.OpenDBFromPool(p.pool)
	defer db.Close()
	err := migration.Migrate(ctx, db)
	p.isMigrated = err == nil
	return wrapError(err)
}

// CheckSchema implements [database.Pool].
func (p *Pool) CheckSchema(ctx context.Context) error {
	db := stdlib.OpenDBFromPool(p.pool)
	defer db.Close()
	return wrapError(migration.CheckCurrent(ctx, db))
}

func (p *Pool) Statements() service.AllStatements {
	return newStatements(p.pool, p.cell)
}

const (
	insertCellIdentityStmt = `INSERT INTO zitadel_nextgen.cell_identity (cell_id) VALUES ($1) ON CONFLICT (singleton) DO NOTHING`
	cellIdentityStmt       = `SELECT cell_id FROM zitadel_nextgen.cell_identity`
)

// BindCell implements [database.Pool].
func (p *Pool) BindCell(ctx context.Context, cellID string) error {
	if !domain.ValidCellID(cellID) {
		return fmt.Errorf("bind cell: %q is not a cell id", cellID)
	}
	client := traced(p.pool)
	// Two statements, each committed on its own: when two servers start on a
	// new database at once, the second one's insert waits for the first and
	// does nothing, and its read then sees the row the first one wrote.
	if _, err := client.Exec(ctx, insertCellIdentityStmt, cellID); err != nil {
		return fmt.Errorf("bind cell: %w", wrapError(err))
	}
	var stored string
	if err := client.QueryRow(ctx, cellIdentityStmt).Scan(&stored); err != nil {
		return fmt.Errorf("bind cell: %w", wrapError(err))
	}
	if stored != cellID {
		return domain.ErrCellIDMismatch(cellID, stored)
	}
	p.cell = cellID
	p.statements = newStatements(p.pool, cellID)
	return nil
}

var (
	_ database.Pool         = (*Pool)(nil)
	_ service.Pool          = (*Pool)(nil)
	_ service.AllStatements = (*Pool)(nil)
	_ service.AllStatements = (*transaction)(nil)
)
