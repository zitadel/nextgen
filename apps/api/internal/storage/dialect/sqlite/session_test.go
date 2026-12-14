//go:build sqlite_integration

package sqlite

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func uniqueSuffix(t *testing.T) string {
	t.Helper()
	return strings.ReplaceAll(t.Name(), "/", "_") + "-" + rand.Text()
}

func handoffCompletedAttempt(t *testing.T, projectID string, mutate func(*domain.AuthAttempt)) (plainToken string, attempt *domain.AuthAttempt) {
	t.Helper()
	plainToken = "handoff_" + uniqueSuffix(t)
	attempt = &domain.AuthAttempt{
		ProjectID:      projectID,
		RequiredChecks: []domain.AuthCheckType{domain.AuthCheckTypePassword},
		Checks:         []domain.AuthCheck{&domain.AuthFactorPassword{}},
	}
	if mutate != nil {
		mutate(attempt)
	}
	require.NoError(t, testPool.CreateAuthAttempt(t.Context(), attempt))
	sum := sha256.Sum256([]byte(plainToken))
	attempt.HandoffToken = &domain.HandoffToken{TokenHash: sum[:]}
	require.NoError(t, testPool.HandoffAuthAttempt(t.Context(), attempt))
	t.Cleanup(func() {
		_ = testPool.DeleteAuthAttemptByID(context.Background(), projectID, attempt.ID)
	})
	return plainToken, attempt
}

func ensureTestUser(t *testing.T, projectID, userID string) {
	t.Helper()
	schemaURL := "https://example.com/schemas/session-test-" + uniqueSuffix(t)
	require.NoError(t, testPool.CreateJSONSchema(t.Context(), &domain.JSONSchema{
		ProjectID: projectID,
		URL:       schemaURL,
		Schema:    []byte(`{"type":"object"}`),
	}))
	emailAttr, err := domain.NewCreateAttribute("email", userID+"@example.com", domain.AttributeUniquenessProject)
	require.NoError(t, err)
	nameAttr, err := domain.NewCreateAttribute("name", userID, domain.AttributeUniquenessUnspecified)
	require.NoError(t, err)
	require.NoError(t, testPool.CreateUser(t.Context(), &domain.CreateUser{
		ProjectID:  projectID,
		SchemaURL:  schemaURL,
		ID:         userID,
		Attributes: domain.CreateAttributes{*emailAttr, *nameAttr},
	}))
}

func TestSessionStatements_Exchange_basic(t *testing.T) {
	projectID := "proj-sess-ex-" + t.Name()
	require.NoError(t, testPool.CreateProject(t.Context(), &domain.Project{ID: projectID, Name: "s"}))
	t.Cleanup(func() { _, _ = testPool.DeleteProjectByID(context.Background(), projectID) })

	plain, attempt := handoffCompletedAttempt(t, projectID, nil)
	exchanged, _, err := testPool.ExchangeSession(t.Context(), projectID, plain, nil, 0)
	require.NoError(t, err)
	require.NotEmpty(t, exchanged.ID)
	require.NotEmpty(t, exchanged.TokenID)
	t.Cleanup(func() {
		_ = testPool.DeleteSessionByID(context.Background(), projectID, exchanged.ID)
	})

	_, err = testPool.GetAuthAttemptByID(t.Context(), projectID, attempt.ID)
	require.ErrorIs(t, err, domain.ErrAuthAttemptNotFound())
}

func TestSessionStatements_Exchange_withUserAndPassword(t *testing.T) {
	projectID := "proj-sess-up-" + t.Name()
	require.NoError(t, testPool.CreateProject(t.Context(), &domain.Project{ID: projectID, Name: "s"}))
	t.Cleanup(func() { _, _ = testPool.DeleteProjectByID(context.Background(), projectID) })

	userID := "user_1"
	ensureTestUser(t, projectID, userID)
	plain, _ := handoffCompletedAttempt(t, projectID, func(a *domain.AuthAttempt) {
		a.RequiredChecks = []domain.AuthCheckType{domain.AuthCheckTypeUser, domain.AuthCheckTypePassword}
		userFactor := domain.SetAuthFactorUser(time.Now().UTC())
		userFactor.UserID = userID
		a.Checks = []domain.AuthCheck{userFactor, domain.SetAuthFactorPassword(time.Now().UTC())}
	})

	ttl := 24 * time.Hour
	exchanged, _, err := testPool.ExchangeSession(t.Context(), projectID, plain, nil, ttl)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = testPool.DeleteSessionByID(context.Background(), projectID, exchanged.ID)
	})
	require.NotNil(t, exchanged.UserID)
	assert.Equal(t, userID, *exchanged.UserID)
	assert.Equal(t, ttl, exchanged.TimeToLive)
}

func TestSessionStatements_Exchange_concurrent(t *testing.T) {
	projectID := "proj-sess-conc-" + t.Name()
	require.NoError(t, testPool.CreateProject(t.Context(), &domain.Project{ID: projectID, Name: "s"}))
	t.Cleanup(func() { _, _ = testPool.DeleteProjectByID(context.Background(), projectID) })

	const n = 8
	plains := make([]string, n)
	for i := 0; i < n; i++ {
		userID := fmt.Sprintf("user_%d", i)
		ensureTestUser(t, projectID, userID)
		plain, _ := handoffCompletedAttempt(t, projectID, func(a *domain.AuthAttempt) {
			a.RequiredChecks = []domain.AuthCheckType{domain.AuthCheckTypeUser, domain.AuthCheckTypePassword}
			uf := domain.SetAuthFactorUser(time.Now().UTC())
			uf.UserID = userID
			a.Checks = []domain.AuthCheck{uf, domain.SetAuthFactorPassword(time.Now().UTC())}
		})
		plains[i] = plain
	}

	type result struct {
		err error
		id  string
	}
	results := make([]result, n)
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(i int) {
			defer wg.Done()
			exchanged, _, err := testPool.ExchangeSession(context.Background(), projectID, plains[i], nil, 24*time.Hour)
			results[i].err = err
			if exchanged != nil {
				results[i].id = exchanged.ID
			}
		}(i)
	}
	wg.Wait()

	for i, r := range results {
		require.NoError(t, r.err, "worker %d: %v", i, r.err)
		require.NotEmpty(t, r.id, "worker %d", i)
		id := r.id
		t.Cleanup(func() {
			_ = testPool.DeleteSessionByID(context.Background(), projectID, id)
		})
	}
}

// statementRecorder keeps every statement a method sends, so a test explains
// the real ones. It embeds queryExecutor, not db, so BeginTx is hidden and
// withTransaction runs the statements on the recorder itself.
type statementRecorder struct {
	queryExecutor
	statements []recordedStatement
}

type recordedStatement struct {
	query string
	args  []any
}

func (r *statementRecorder) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	r.statements = append(r.statements, recordedStatement{query: query, args: args})
	return r.queryExecutor.Exec(ctx, query, args...)
}

func (r *statementRecorder) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	r.statements = append(r.statements, recordedStatement{query: query, args: args})
	return r.queryExecutor.Query(ctx, query, args...)
}

// Ending a person's other sessions must seek the sessions by user, their
// tokens by session and their scope rows by key, never walk a table.
func TestSessionStatements_DeleteOtherUserSessions_Plan(t *testing.T) {
	projectID := "proj-sess-plan"
	require.NoError(t, testPool.CreateProject(t.Context(), &domain.Project{ID: projectID, Name: "s"}))
	t.Cleanup(func() { _, _ = testPool.DeleteProjectByID(context.Background(), projectID) })
	ensureTestUser(t, projectID, "user_plan")
	plain, _ := handoffCompletedAttempt(t, projectID, func(a *domain.AuthAttempt) {
		a.RequiredChecks = []domain.AuthCheckType{domain.AuthCheckTypeUser, domain.AuthCheckTypePassword}
		userFactor := domain.SetAuthFactorUser(time.Now().UTC())
		userFactor.UserID = "user_plan"
		a.Checks = []domain.AuthCheck{userFactor, domain.SetAuthFactorPassword(time.Now().UTC())}
	})
	_, _, err := testPool.ExchangeSession(t.Context(), projectID, plain, nil, time.Hour)
	require.NoError(t, err)

	rec := &statementRecorder{queryExecutor: db{sqlDB: testPool.sqlDB}}
	ended, err := newSessionStatements(rec).DeleteOtherUserSessions(t.Context(), projectID, "user_plan", "")
	require.NoError(t, err)
	require.Len(t, ended, 1)

	var plans [][]string
	for _, statement := range rec.statements {
		rows, err := testPool.sqlDB.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+statement.query, statement.args...)
		require.NoError(t, err)
		var plan []string
		for rows.Next() {
			var id, parent, unused int
			var detail string
			require.NoError(t, rows.Scan(&id, &parent, &unused, &detail))
			plan = append(plan, detail)
		}
		require.NoError(t, rows.Err())
		require.NoError(t, rows.Close())
		plans = append(plans, plan)
	}
	keys := "LIST SUBQUERY 1"
	list := "SCAN json_each VIRTUAL TABLE INDEX 1:"
	assert.Equal(t, [][]string{
		{
			"SEARCH sessions USING INDEX idx_sessions_user (project_id=? AND user_id=?)",
			"SEARCH checks USING COVERING INDEX idx_checks_session (project_id=? AND session_id=?)",
		},
		{"SEARCH tokens USING COVERING INDEX idx_tokens_session (project_id=? AND session_id=?)", keys, list},
		{"SEARCH resource_scope_index USING COVERING INDEX sqlite_autoindex_resource_scope_index_1 (resource_kind=? AND project_id=? AND resource_id=?)", keys, list},
	}, plans)
}
