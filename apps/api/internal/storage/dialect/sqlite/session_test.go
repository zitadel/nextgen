//go:build sqlite_integration

package sqlite

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	v2session "github.com/zitadel/nextgen/internal/storage/session"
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
	exchanged, _, err := testPool.ExchangeSession(t.Context(), projectID, plain, nil, 0, nil)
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
	exchanged, _, err := testPool.ExchangeSession(t.Context(), projectID, plain, nil, ttl, nil)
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
			exchanged, _, err := testPool.ExchangeSession(context.Background(), projectID, plains[i], nil, 24*time.Hour, nil)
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

// FinalizeExchange refuses an attempt that is already consumed and a session
// whose token is not the one the exchange read, and mints nothing.
func TestSessionStatements_FinalizeExchange_guards(t *testing.T) {
	projectID := "proj-sess-fin-" + uniqueSuffix(t)
	require.NoError(t, testPool.CreateProject(t.Context(), &domain.Project{ID: projectID, Name: "s"}))
	t.Cleanup(func() { _, _ = testPool.DeleteProjectByID(context.Background(), projectID) })

	anonymous, err := domain.NewSession(projectID, nil)
	require.NoError(t, err)
	require.NoError(t, testPool.CreateSession(t.Context(), anonymous))
	t.Cleanup(func() { _ = testPool.DeleteSessionByID(context.Background(), projectID, anonymous.ID) })
	_, attempt := handoffCompletedAttempt(t, projectID, func(a *domain.AuthAttempt) { a.SessionID = &anonymous.ID })

	finalize := func(attemptID, previousTokenID string) error {
		return withTransaction(t.Context(), testPool.sessionStatements.client, func(ctx context.Context, tx queryExecutor) error {
			_, err := sessionStatements{client: tx}.FinalizeExchange(ctx, v2session.FinalizeExchangeInput{
				ProjectID:       projectID,
				SessionID:       anonymous.ID,
				AttemptID:       attemptID,
				TTL:             time.Hour,
				PreviousTokenID: previousTokenID,
			})
			return err
		})
	}

	t.Run("consumed attempt", func(t *testing.T) {
		require.ErrorIs(t, finalize("missing-attempt", anonymous.TokenID), domain.ErrSessionExchangeConflict())
	})
	t.Run("token changed since the read", func(t *testing.T) {
		require.ErrorIs(t, finalize(attempt.ID, "tok_other"), domain.ErrSessionExchangeConflict())
		_, err := testPool.GetAuthAttemptByID(t.Context(), projectID, attempt.ID)
		require.NoError(t, err, "the attempt delete rolls back")
	})
	t.Run("no token read but one is set", func(t *testing.T) {
		require.ErrorIs(t, finalize(attempt.ID, ""), domain.ErrSessionExchangeConflict())
	})

	got, err := testPool.GetSessionByID(t.Context(), projectID, anonymous.ID)
	require.NoError(t, err)
	assert.Equal(t, anonymous.TokenID, got.TokenID)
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
	_, _, err := testPool.ExchangeSession(t.Context(), projectID, plain, nil, time.Hour, nil)
	require.NoError(t, err)

	rec := &queryRecorder{queryExecutor: db{sqlDB: testPool.sqlDB}}
	ended, err := newSessionStatements(rec).DeleteOtherUserSessions(t.Context(), projectID, "user_plan", "")
	require.NoError(t, err)
	require.Len(t, ended, 1)

	var plans [][]string
	for _, statement := range rec.statements {
		plans = append(plans, explainQueryPlan(t, statement))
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
