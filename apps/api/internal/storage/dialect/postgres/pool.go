package postgres

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/postgres/migration"
)

type Pool struct {
	pool       *pgxpool.Pool
	isMigrated bool
	// writerChange drops the pool's connections after a writer-change error
	// (writer_change.go).
	writerChange *writerChangeReset
	// replay runs a transaction a writer change broke once more
	// (TransactionReplayEnv).
	replay bool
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
	p := &Pool{
		pool:         pool,
		stopMetrics:  stopMetrics,
		writerChange: &writerChangeReset{pool: pool},
		replay:       transactionReplayOn(),
	}
	p.statements = newStatements(p.client())
	return p
}

// client is the pool as statements run on it: a statement the database's
// writer moving refused runs once more on a fresh connection.
func (p *Pool) client() queryExecutor {
	return writerChangeExecutor{pool: p.pool, reset: p.writerChange.reset}
}

// TransactionReplayEnv turns on running a transaction once more after the
// database's writer moved ("on"). Off by default: a transaction callback may
// act outside the database (a message sent, memory changed), and only a
// deployment whose callbacks were checked for that turns it on. The cloud
// launcher does for cell deployments, whose databases switch writers across
// regions.
const TransactionReplayEnv = "NEXTGEN_POSTGRES_TRANSACTION_REPLAY"

func transactionReplayOn() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv(TransactionReplayEnv)), "on")
}

// Transaction implements [database.Pool].
// With TransactionReplayEnv on, a transaction the database's writer moving
// broke before it committed runs once more, on a fresh connection
// (writer_change.go). Off, the pool still drops its connections, so the
// caller's next try reaches the new writer.
func (p *Pool) Transaction(ctx context.Context, fn func(ctx context.Context, tx service.Statementer[service.AllStatements]) error) error {
	var committing bool
	err := executeTransaction(ctx, p.pool, &committing, fn)
	if err != nil && !p.replay && ctx.Err() == nil && isWriterChange(err) {
		p.writerChange.reset()
		return err
	}
	if err != nil && transactionAgain(ctx, err, committing) {
		p.writerChange.reset()
		t := time.NewTimer(writerChangeRetryDelay)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return err
		case <-t.C:
		}
		committing = false
		return executeTransaction(ctx, p.pool, &committing, fn)
	}
	return err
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

func (p *Pool) Statements() service.AllStatements {
	return newStatements(p.client())
}

var (
	_ database.Pool         = (*Pool)(nil)
	_ service.Pool          = (*Pool)(nil)
	_ service.AllStatements = (*Pool)(nil)
	_ service.AllStatements = (*transaction)(nil)
)
