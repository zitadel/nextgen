//go:build postgres_integration

package postgres

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// The default order of the users list must come from an index, not from a sort
// of every user of the project.
func TestUserStatements_ListUsers_DefaultOrderPlan(t *testing.T) {
	recorder := &queryRecorder{queryExecutor: testPool.pool}
	_, err := newUserStatements(recorder).ListUsers(service.WithAuthzListUnrestricted(t.Context()), &database.ListOptions[domain.UserField]{
		Filter: database.Equal(database.Col(domain.UserFieldProjectID), "proj-plan"),
		Pagination: database.Page[domain.UserField]{
			Limit: 20,
			OrderBy: database.OrderBy[domain.UserField]{
				Columns:   []database.Column[domain.UserField]{database.Col(domain.UserFieldCreatedAt), database.Col(domain.UserFieldID)},
				Direction: database.OrderDesc,
			},
		},
	}, service.UserQueryOptions{})
	require.NoError(t, err)

	// Sorting the few users of a test database costs nothing, so sorts are
	// off: the plan then shows whether an index gives the order.
	tx, err := testPool.pool.Begin(t.Context())
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(context.Background()) }()
	_, err = tx.Exec(t.Context(), "SET LOCAL enable_seqscan = off; SET LOCAL enable_sort = off")
	require.NoError(t, err)
	statement := recorder.last(t)
	rows, err := tx.Query(t.Context(), "EXPLAIN (COSTS OFF) "+statement.query, statement.args...)
	require.NoError(t, err)
	plan, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	assert.Contains(t, strings.Join(plan, "\n"), "Index Scan Backward using idx_users_created_at on users")
}
