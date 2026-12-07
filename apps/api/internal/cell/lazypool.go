package cell

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// lazyPool opens a database pool on first use. The open runs detached from
// the request that triggered it (a cancelled first request must not decide
// for the instance), and a failed open is retried after lazyRetry instead of
// sticking for the instance's life; meanwhile callers get the last error
// without waiting.
type lazyPool struct {
	mu      sync.Mutex
	pool    *pgxpool.Pool
	err     error
	retryAt time.Time
}

const (
	lazyRetry       = 5 * time.Second
	lazyOpenTimeout = 10 * time.Second
)

func (l *lazyPool) get(ctx context.Context, open func(context.Context) (*pgxpool.Pool, error)) (*pgxpool.Pool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.pool != nil {
		return l.pool, nil
	}
	if l.err != nil && time.Now().Before(l.retryAt) {
		return nil, l.err
	}
	octx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lazyOpenTimeout)
	defer cancel()
	pool, err := open(octx)
	if err != nil {
		l.err, l.retryAt = err, time.Now().Add(lazyRetry)
		return nil, err
	}
	l.pool, l.err = pool, nil
	return pool, nil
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
