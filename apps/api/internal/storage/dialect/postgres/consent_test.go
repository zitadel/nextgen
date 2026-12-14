//go:build postgres_integration

package postgres

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Naming a page's clients must seek each client by the unique (project_id,
// client_id) index, then the newest revision of its application through the
// unique index on (project_id, application_id, created_at), never a scan of
// the project's clients or revisions.
func TestListStoredClients_Plan(t *testing.T) {
	rec := &queryRecorder{queryExecutor: testPool.pool}
	_, err := newConsentStatements(rec).ListStoredClients(t.Context(), "proj-plan", []string{"client-plan"})
	require.NoError(t, err)
	plan := strings.Join(explainPlan(t, rec.last(t)), "\n")

	assert.Contains(t, plan, "Index Scan using uq_application_clients_project_client_id on application_clients c")
	assert.Contains(t, plan, "Index Scan using uq_application_revisions_application_created_at on application_revisions r")
	assert.Contains(t, plan, "Index Only Scan using uq_application_revisions_application_created_at on application_revisions newer")
	assert.NotContains(t, plan, "Seq Scan")
}
