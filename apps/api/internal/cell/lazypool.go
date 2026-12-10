package cell

import (
	"context"
	"errors"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// lazyPool opens a database pool on first use. Opening does not connect
// (pgxpool connects when a connection is acquired), so it waits on nothing.
type lazyPool struct {
	mu   sync.Mutex
	pool *pgxpool.Pool
}

func (l *lazyPool) get(ctx context.Context, open func(context.Context) (*pgxpool.Pool, error)) (*pgxpool.Pool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.pool == nil {
		pool, err := open(ctx)
		if err != nil {
			return nil, err
		}
		l.pool = pool
	}
	return l.pool, nil
}

var errNoPool = errors.New("no pool")

// poolConfig parses a pool's DSN: maxConns connections, unless the DSN
// names its own pool_max_conns.
func poolConfig(dsn string, maxConns int32) (*pgxpool.Config, error) {
	if dsn == "" {
		return nil, errNoPool
	}
	conn, err := pgconn.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	if _, own := conn.RuntimeParams["pool_max_conns"]; !own {
		cfg.MaxConns = maxConns
	}
	return cfg, nil
}

func openPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := poolConfig(dsn, 2)
	if err != nil {
		return nil, err
	}
	cfg.MaxConnLifetime = platformConnLifetime
	// Through the transaction pooler: no prepared statements.
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	for key := range cfg.ConnConfig.RuntimeParams {
		if key == "default_query_exec_mode" || len(key) > 5 && key[:5] == "pool_" {
			delete(cfg.ConnConfig.RuntimeParams, key)
		}
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}
