package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// disabledDescriptionCacheMessage is pgx's unexported error for
// QueryExecModeCacheDescribe when description_cache_capacity is 0. pgx
// returns that error before it sends the query. The text is compared in
// full, and a database error is never a match: a scan or server error that
// only contains the sentence can arrive after the statement has run.
const disabledDescriptionCacheMessage = "cannot use QueryExecModeCacheDescribe with disabled description cache"

func disabledDescriptionCache(err error) bool {
	if err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return false
	}
	return err.Error() == disabledDescriptionCacheMessage
}

const dbSystem = metrics.DBSystemPostgreSQL

// tracedExecutor traces and times every statement call under the name of the
// statement method, through [database.StartStatement]. It hides the Begin of
// the wrapped executor, so code that type-asserts an executor must look at
// [untraced] instead.
type tracedExecutor struct {
	next queryExecutor
}

// traced wraps e, unless it is already wrapped.
func traced(e queryExecutor) queryExecutor {
	if _, ok := e.(tracedExecutor); ok {
		return e
	}
	return tracedExecutor{next: e}
}

// untraced returns the executor that e wraps, or e itself.
func untraced(e queryExecutor) queryExecutor {
	if t, ok := e.(tracedExecutor); ok {
		return t.next
	}
	return e
}

// Exec implements [queryExecutor].
func (t tracedExecutor) Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error) {
	ctx, end := database.StartStatement(ctx, dbSystem)
	commented, commentedArgs := withTraceComment(ctx, sql, arguments)
	tag, err := t.next.Exec(ctx, commented, commentedArgs...)
	if commented != sql && disabledDescriptionCache(err) {
		tag, err = t.next.Exec(ctx, sql, arguments...)
	}
	end(err)
	return tag, err
}

// Query implements [queryExecutor]. The span and the timing end when Query
// returns, before the rows are read; the pgx query span covers the wire time.
func (t tracedExecutor) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	ctx, end := database.StartStatement(ctx, dbSystem)
	commented, commentedArgs := withTraceComment(ctx, sql, args)
	rows, err := t.next.Query(ctx, commented, commentedArgs...)
	if commented != sql && disabledDescriptionCache(err) {
		rows, err = t.next.Query(ctx, sql, args...)
	}
	end(err)
	return rows, err
}

// QueryRow implements [queryExecutor]. pgx reports the error on Scan, so the
// span and the timing end there.
func (t tracedExecutor) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	ctx, end := database.StartStatement(ctx, dbSystem)
	commented, commentedArgs := withTraceComment(ctx, sql, args)
	return &tracedRow{
		row:   t.next.QueryRow(ctx, commented, commentedArgs...),
		end:   end,
		retry: commented != sql,
		ctx:   ctx,
		next:  t.next,
		sql:   sql,
		args:  args,
	}
}

type tracedRow struct {
	row   pgx.Row
	end   func(error)
	retry bool
	ctx   context.Context
	next  queryExecutor
	sql   string
	args  []any
}

// Scan implements [pgx.Row]. A disabled description cache fails before pgx
// writes dest, so the retry scans into the same destinations. The retry flag
// is consumed first: pgx keeps the first attempt's error, and a second Scan
// would otherwise send the original SQL again.
func (r *tracedRow) Scan(dest ...any) error {
	err := r.row.Scan(dest...)
	if r.retry && disabledDescriptionCache(err) {
		r.retry = false
		fallback := r.next.QueryRow(r.ctx, r.sql, r.args...)
		r.row = fallback
		err = fallback.Scan(dest...)
	}
	r.end(err)
	return err
}
