//go:build sqlite_integration

package sqlite

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Naming a page of consents seeks the stored clients by project and client id
// through the unique index, not by walking the project's clients.
func TestConsentStatements_ListStoredClients_Plan(t *testing.T) {
	rec := &queryRecorder{queryExecutor: db{sqlDB: testPool.sqlDB}, prefixes: []string{listStoredClientsStmt}}
	_, err := newConsentStatements(rec).ListStoredClients(t.Context(), "proj-plan", []string{"client-plan"})
	require.NoError(t, err)

	assert.Equal(t, []string{
		"SEARCH c USING INDEX uq_application_clients_project_client_id (project_id=? AND client_id=?)",
		"LIST SUBQUERY 1",
		"SCAN json_each VIRTUAL TABLE INDEX 1:",
		"SEARCH r USING INDEX uq_application_revisions_application_created_at (project_id=? AND application_id=?)",
		"CORRELATED SCALAR SUBQUERY 2",
		"SEARCH newer USING COVERING INDEX uq_application_revisions_application_created_at (project_id=? AND application_id=? AND created_at>?)",
	}, explainQueryPlan(t, rec.last(t)))
}
