//go:build sqlite_integration

package sqlite

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Naming the applications of a release seeks the revisions by id, not by
// walking the project's revisions.
func TestApplicationStatements_ListApplicationRevisionsByID_Plan(t *testing.T) {
	rec := &queryRecorder{queryExecutor: db{sqlDB: testPool.sqlDB}, prefixes: []string{listApplicationRevisionsByIDStmt}}
	_, err := newApplicationStatements(rec).ListApplicationRevisionsByID(t.Context(), "proj-plan", []string{"apprev-plan"})
	require.NoError(t, err)

	assert.Equal(t, []string{
		"SEARCH r USING INDEX sqlite_autoindex_application_revisions_1 (project_id=? AND id=?)",
		"LIST SUBQUERY 1",
		"SCAN json_each VIRTUAL TABLE INDEX 1:",
		"SEARCH a USING INDEX sqlite_autoindex_applications_1 (project_id=? AND id=?)",
	}, explainQueryPlan(t, rec.last(t)))
}
