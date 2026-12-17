//go:build sqlite_integration

package sqlite

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Naming the connections of a release seeks the revisions by id, not by
// walking the project's revisions.
func TestIDPConnectionStatements_ListIDPConnectionRevisionsByID_Plan(t *testing.T) {
	rec := &queryRecorder{queryExecutor: db{sqlDB: testPool.sqlDB}, prefixes: []string{listIDPConnectionRevisionsByIDStmt}}
	_, err := newIDPConnectionStatements(rec).ListIDPConnectionRevisionsByID(t.Context(), "proj-plan", []string{"idprev-plan"})
	require.NoError(t, err)

	assert.Equal(t, []string{
		"SEARCH r USING INDEX sqlite_autoindex_idp_connection_revisions_1 (project_id=? AND id=?)",
		"LIST SUBQUERY 1",
		"SCAN json_each VIRTUAL TABLE INDEX 1:",
		"SEARCH c USING INDEX sqlite_autoindex_idp_connections_1 (project_id=? AND id=?)",
	}, explainQueryPlan(t, rec.last(t)))
}
