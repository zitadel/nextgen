package cell

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// warmTimeout bounds Warm: a database that does not answer at start is the
// first request's to find, as it would be without Warm.
const warmTimeout = 5 * time.Second

// Warm opens, while the server starts, the database connections the cell
// layer would otherwise open on the first request that needs each: the
// control plane's directory, a cell's copy of the control plane's database
// (with its first probe) and the cell's outbox. Each pool opens lazily, so a
// first request on a fresh function paid a connection (TCP, TLS and the
// sign-in, tens of milliseconds) for every one of them it touched. Warm runs
// them at once, beside the rest of the server's start, and returns when all
// are open or have failed; a failure is left to the request that needs the
// pool, which retries it. It reports whether there was anything to open: a
// server without cells has none.
func (rt *Runtime) Warm(ctx context.Context) bool {
	cfg := rt.Config()
	if cfg.s == nil || cfg.s.dir == nil && cfg.s.outbox == nil && cfg.s.platform == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), warmTimeout)
	defer cancel()

	var warm []func(context.Context) (*pgxpool.Pool, error)
	if d := cfg.s.dir; d != nil {
		warm = append(warm, d.open)
	}
	if o := cfg.s.outbox; o != nil {
		warm = append(warm, o.db)
	}
	var wg sync.WaitGroup
	if p := cfg.s.platform; p != nil {
		// The first probe opens the copy's pool and reads its heartbeat, and
		// starts the primary's probe and the loop that keeps both current.
		wg.Go(func() { p.current(ctx) })
	}
	for _, open := range warm {
		wg.Go(func() {
			pool, err := open(ctx)
			if err != nil {
				slog.Debug("cell: could not open a database connection ahead of requests", slog.Any("error", err))
				return
			}
			if err := pool.Ping(ctx); err != nil {
				slog.Debug("cell: could not open a database connection ahead of requests", slog.Any("error", err))
			}
		})
	}
	wg.Wait()
	return true
}
