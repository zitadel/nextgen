//go:build sqlite_integration

package sqlite

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// queryRecorder keeps the statements a method sends, or only those whose text
// starts with one of prefixes, so a plan test explains the statement the code
// really runs rather than a copy of it. It embeds queryExecutor, not db, so
// BeginTx is hidden and withTransaction runs the statements on the recorder
// itself, where they are recorded.
type queryRecorder struct {
	queryExecutor
	prefixes   []string
	statements []recordedStatement
}

type recordedStatement struct {
	query string
	args  []any
}

func (r *queryRecorder) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	r.record(query, args)
	return r.queryExecutor.Exec(ctx, query, args...)
}

func (r *queryRecorder) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	r.record(query, args)
	return r.queryExecutor.Query(ctx, query, args...)
}

func (r *queryRecorder) record(query string, args []any) {
	if len(r.prefixes) == 0 {
		r.statements = append(r.statements, recordedStatement{query: query, args: args})
		return
	}
	for _, prefix := range r.prefixes {
		if strings.HasPrefix(query, prefix) {
			r.statements = append(r.statements, recordedStatement{query: query, args: args})
			return
		}
	}
}

// last is the statement recorded last, which a method sends once.
func (r *queryRecorder) last(t *testing.T) recordedStatement {
	t.Helper()
	require.NotEmpty(t, r.statements)
	return r.statements[len(r.statements)-1]
}

// explainQueryPlan is SQLite's plan for the statement, a line per step.
func explainQueryPlan(t *testing.T, statement recordedStatement) []string {
	t.Helper()
	rows, err := testPool.sqlDB.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+statement.query, statement.args...)
	require.NoError(t, err)
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		require.NoError(t, rows.Scan(&id, &parent, &unused, &detail))
		plan = append(plan, detail)
	}
	require.NoError(t, rows.Err())
	return plan
}
