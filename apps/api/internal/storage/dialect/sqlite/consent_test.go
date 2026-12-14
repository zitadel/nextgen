//go:build sqlite_integration

package sqlite

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Naming a page's clients must seek each client by the unique (project_id,
// client_id) index, then the newest revision of its application through the
// unique index on (project_id, application_id, created_at). A scan of the
// project's clients or revisions would make a page quadratic in its size.
func TestListStoredClients_Plan(t *testing.T) {
	rec := &queryRecorder{queryExecutor: db{sqlDB: testPool.sqlDB}, prefixes: []string{listStoredClientsStmt}}
	_, err := newConsentStatements(rec).ListStoredClients(t.Context(), "proj-plan", []string{"client-plan"})
	require.NoError(t, err)
	plan := explainQueryPlan(t, rec.last(t))

	assert.Contains(t, plan, "SEARCH c USING INDEX uq_application_clients_project_client_id (project_id=? AND client_id=?)")
	assert.Contains(t, plan, "SEARCH r USING INDEX uq_application_revisions_application_created_at (project_id=? AND application_id=?)")
}
