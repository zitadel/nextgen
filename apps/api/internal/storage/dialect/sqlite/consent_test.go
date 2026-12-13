//go:build sqlite_integration

package sqlite

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// storedClientsRecordingExecutor keeps the statement ListStoredClients runs,
// so the test explains the real statement. It embeds db for the same reason
// the other recorders do: the statement runs on the pool.
type storedClientsRecordingExecutor struct {
	db
	query string
	args  []any
}

func (r *storedClientsRecordingExecutor) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if strings.HasPrefix(query, listStoredClientsStmt) {
		r.query, r.args = query, args
	}
	return r.db.Query(ctx, query, args...)
}

// Naming a page's clients must seek each client by the unique (project_id,
// client_id) index, then the newest revision of its application through the
// unique index on (project_id, application_id, created_at). A scan of the
// project's clients or revisions would make a page quadratic in its size.
func TestListStoredClients_Plan(t *testing.T) {
	rec := &storedClientsRecordingExecutor{db: db{sqlDB: testPool.sqlDB}}
	_, err := newConsentStatements(rec).ListStoredClients(t.Context(), "proj-plan", []string{"client-plan"})
	require.NoError(t, err)
	require.NotEmpty(t, rec.query)

	rows, err := testPool.sqlDB.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+rec.query, rec.args...)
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

	assert.Contains(t, plan, "SEARCH c USING INDEX uq_application_clients_project_client_id (project_id=? AND client_id=?)")
	assert.Contains(t, plan, "SEARCH r USING INDEX uq_application_revisions_application_created_at (project_id=? AND application_id=?)")
}
