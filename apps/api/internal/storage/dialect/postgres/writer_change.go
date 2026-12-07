package postgres

import (
	"context"
	"errors"
	"io"
	"net"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A writer change is the database's writer moving: a failover, or a global
// database's switchover to another region. For some seconds the old writer
// refuses writes (it is read-only now) or drops its connections, and the
// endpoint's name points at the new writer only for connections opened after
// the move. Each statement outside a transaction, and each transaction, is
// run once more after such an error, on a connection opened afresh: most
// requests then succeed instead of failing for the whole move.
//
// Only what cannot have taken effect is run again: a statement the server
// refused or aborted (read-only, shut down), or one pgx never sent. A
// connection that broke after a statement was sent is not repeated outside a
// transaction (the statement may have committed); a transaction that broke
// before its COMMIT was sent did not commit, and is.

// writerChangeRetryDelay is the wait before the second run: the endpoint's
// name may need a moment to point at the new writer.
const writerChangeRetryDelay = 250 * time.Millisecond

// writerChangeResetEvery bounds how often a pool drops its connections after
// a writer-change error: once is enough for one move.
const writerChangeResetEvery = 2 * time.Second

// isWriterChange says err is the database's writer moving or a connection
// failing, not an answer about the data: the caller may retry.
func isWriterChange(err error) bool {
	if err == nil {
		return false
	}
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return writerChangeCode(pgErr.Code)
	}
	if _, ok := errors.AsType[*pgconn.ConnectError](err); ok {
		return true
	}
	// The caller's own deadline or cancellation is not the database's.
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if pgconn.SafeToRetry(err) {
		return true
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	if _, ok := errors.AsType[net.Error](err); ok {
		return true
	}
	return false
}

// writerChangeCode is a server error that means the connection's server is
// no longer the writer or is going away.
func writerChangeCode(code string) bool {
	switch code {
	case "25006", // read_only_sql_transaction: the old writer is a reader now
		"57P01", // admin_shutdown
		"57P02", // crash_shutdown
		"57P03": // cannot_connect_now
		return true
	}
	// Class 08: connection exception.
	return len(code) == 5 && code[:2] == "08"
}

// safeToRepeat says the statement that failed with err cannot have taken
// effect: the server refused or aborted it, or pgx never sent it.
func safeToRepeat(err error) bool {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return writerChangeCode(pgErr.Code)
	}
	if _, ok := errors.AsType[*pgconn.ConnectError](err); ok {
		return true
	}
	return pgconn.SafeToRetry(err)
}

// writerChangeExecutor runs a statement on the pool once more after a
// writer-change error that left it without effect.
type writerChangeExecutor struct {
	pool  *pgxpool.Pool
	reset func()
}

func (e writerChangeExecutor) again(ctx context.Context, err error) bool {
	if ctx.Err() != nil || !isWriterChange(err) || !safeToRepeat(err) {
		return false
	}
	e.reset()
	t := time.NewTimer(writerChangeRetryDelay)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// Exec implements [queryExecutor].
func (e writerChangeExecutor) Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error) {
	tag, err := e.pool.Exec(ctx, sql, arguments...)
	if err != nil && e.again(ctx, err) {
		return e.pool.Exec(ctx, sql, arguments...)
	}
	return tag, err
}

// Query implements [queryExecutor]. Only a failure before the first row is
// run again; one while reading the rows is the caller's.
func (e writerChangeExecutor) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	rows, err := e.pool.Query(ctx, sql, args...)
	if err != nil && e.again(ctx, err) {
		return e.pool.Query(ctx, sql, args...)
	}
	return rows, err
}

// QueryRow implements [queryExecutor]. pgx reports the error on Scan, so the
// second run happens there.
func (e writerChangeExecutor) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return writerChangeRow{e: e, ctx: ctx, sql: sql, args: args, row: e.pool.QueryRow(ctx, sql, args...)}
}

// Begin keeps the pool a beginner for withTransaction. A transaction that
// could not begin had no effect, so its Begin is run once more too.
func (e writerChangeExecutor) Begin(ctx context.Context) (pgx.Tx, error) {
	tx, err := e.pool.Begin(ctx)
	if err != nil && e.again(ctx, err) {
		return e.pool.Begin(ctx)
	}
	return tx, err
}

type writerChangeRow struct {
	e    writerChangeExecutor
	ctx  context.Context
	sql  string
	args []any
	row  pgx.Row
}

// Scan implements [pgx.Row].
func (r writerChangeRow) Scan(dest ...any) error {
	err := r.row.Scan(dest...)
	if err != nil && r.e.again(r.ctx, err) {
		return r.e.pool.QueryRow(r.ctx, r.sql, r.args...).Scan(dest...)
	}
	return err
}

// writerChangeReset drops a pool's connections after a writer-change error,
// at most once per writerChangeResetEvery: new ones resolve the endpoint's
// name again and reach the new writer.
type writerChangeReset struct {
	pool *pgxpool.Pool
	last atomic.Int64
}

func (w *writerChangeReset) reset() {
	now := time.Now().UnixNano()
	last := w.last.Load()
	if now-last < int64(writerChangeResetEvery) || !w.last.CompareAndSwap(last, now) {
		return
	}
	w.pool.Reset()
}

// transactionAgain says a transaction that failed with err may run once
// more: its error is a writer change, and it did not reach COMMIT, or the
// server refused the COMMIT.
func transactionAgain(ctx context.Context, err error, committing bool) bool {
	if ctx.Err() != nil || !isWriterChange(err) {
		return false
	}
	return !committing || safeToRepeat(err)
}
