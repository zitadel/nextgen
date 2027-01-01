//go:build postgres_integration

package postgres

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// A read that fails while its rows are fetched has no rows either, and must not
// pass for an attempt that does not exist: callers treat that one as dead.
func TestAuthAttemptStatements_GetReportsAFailedRead(t *testing.T) {
	statements := authAttemptStatements{client: testPool.pool}
	_, err := statements.get(t.Context(), `SELECT 1 / (n - n) FROM generate_series(1, 1) AS n`)
	require.Error(t, err)
	assert.NotErrorIs(t, err, domain.ErrAuthAttemptNotFound())
}

// Deleting a person's auth attempts must seek their user checks by user and the
// attempts by key, not walk the project's rows.
func TestAuthAttemptStatements_DeleteUserAuthAttempts_Plan(t *testing.T) {
	rec := &queryRecorder{queryExecutor: testPool.pool}
	require.NoError(t, newAuthAttemptStatements(rec).DeleteUserAuthAttempts(t.Context(), "proj-plan", "user-plan"))
	plan := explainPlan(t, rec.last(t))
	assert.Equal(t, []string{
		`Delete on auth_attempts`,
		`  InitPlan 1`,
		`    ->  Index Scan using checks_user on checks`,
		`          Index Cond: ((project_id = 'proj-plan'::text) AND (type = '1'::smallint) AND ((factor_payload ->> 'UserID'::text) = 'user-plan'::text))`,
		`  ->  Index Scan using auth_attempts_pkey on auth_attempts`,
		`        Index Cond: ((project_id = 'proj-plan'::text) AND (id = ANY ((InitPlan 1).col1)))`,
	}, plan)
}

// The sweep of old attempts runs every minute over all projects, so it must not
// walk the table.
func TestAuthAttemptStatements_DeleteAuthAttemptsCreatedBefore_Plan(t *testing.T) {
	rec := &queryRecorder{queryExecutor: testPool.pool}
	_, err := newAuthAttemptStatements(rec).DeleteAuthAttemptsCreatedBefore(t.Context(), time.Unix(0, 0), 100)
	require.NoError(t, err)
	plan := strings.Join(explainPlan(t, rec.last(t)), "\n")
	assert.Contains(t, plan, "Tid Scan on auth_attempts")
	assert.Contains(t, plan, "idx_auth_attempts_created_at")
	assert.NotContains(t, plan, "Seq Scan")
}
