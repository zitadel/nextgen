//go:build sqlite_integration

package sqlite

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Deleting a person's auth attempts must seek their user checks by user and the
// attempts by key, not walk the project's rows.
func TestAuthAttemptStatements_DeleteUserAuthAttempts_Plan(t *testing.T) {
	rec := &queryRecorder{queryExecutor: db{sqlDB: testPool.sqlDB}}
	require.NoError(t, newAuthAttemptStatements(rec).DeleteUserAuthAttempts(t.Context(), "proj-plan", "user-plan"))
	assert.Equal(t, []string{
		"SEARCH auth_attempts USING COVERING INDEX sqlite_autoindex_auth_attempts_1 (project_id=? AND id=?)",
		"LIST SUBQUERY 1",
		"SEARCH checks USING INDEX idx_checks_user (project_id=? AND type=? AND <expr>=?)",
		"SEARCH checks USING COVERING INDEX idx_checks_auth_attempt_type (project_id=? AND auth_attempt_id=?)",
	}, explainQueryPlan(t, rec.last(t)))
}
