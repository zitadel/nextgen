//go:build postgres_integration

package postgres

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

// queryRecorder keeps every statement a method sends, so a plan test explains
// the real ones rather than copies of them.
type queryRecorder struct {
	queryExecutor
	statements []recordedStatement
}

type recordedStatement struct {
	query string
	args  []any
}

func (r *queryRecorder) Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	r.statements = append(r.statements, recordedStatement{query: query, args: args})
	return r.queryExecutor.Exec(ctx, query, args...)
}

func (r *queryRecorder) Query(ctx context.Context, query string, args ...any) (pgx.Rows, error) {
	r.statements = append(r.statements, recordedStatement{query: query, args: args})
	return r.queryExecutor.Query(ctx, query, args...)
}

// last is the statement recorded last, which a method sends once.
func (r *queryRecorder) last(t *testing.T) recordedStatement {
	t.Helper()
	require.NotEmpty(t, r.statements)
	return r.statements[len(r.statements)-1]
}

// explainPlan is the plan Postgres gives the statement with sequential scans
// off, so an index the statement can use shows. It runs in a transaction that
// is rolled back, and EXPLAIN without ANALYZE does not run a DELETE.
func explainPlan(t *testing.T, statement recordedStatement) []string {
	t.Helper()
	tx, err := testPool.pool.Begin(t.Context())
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(context.Background()) }()
	_, err = tx.Exec(t.Context(), "SET LOCAL enable_seqscan = off")
	require.NoError(t, err)
	rows, err := tx.Query(t.Context(), "EXPLAIN (COSTS OFF) "+statement.query, statement.args...)
	require.NoError(t, err)
	plan, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	return plan
}
