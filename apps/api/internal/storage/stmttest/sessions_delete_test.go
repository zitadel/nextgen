//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// TestSessionStatements_DeleteSessions_FilterLimit deletes expired sessions by
// filter (not list-then-DeleteByID) and respects Limit.
func TestSessionStatements_DeleteSessions_FilterLimit(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		projectID := uniqueProjectID(t)
		require.NoError(t, d.stmts.CreateProject(t.Context(), newTestProject(projectID)))
		t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), projectID) })

		expired := make([]*domain.Session, 0, 3)
		for i := 0; i < 3; i++ {
			session, err := domain.NewSession(projectID, nil)
			require.NoError(t, err)
			session.TimeToLive = time.Nanosecond
			require.NoError(t, d.stmts.CreateSession(t.Context(), session))
			expired = append(expired, session)
		}
		live, err := domain.NewSession(projectID, nil)
		require.NoError(t, err)
		live.TimeToLive = time.Hour
		require.NoError(t, d.stmts.CreateSession(t.Context(), live))

		time.Sleep(5 * time.Millisecond)

		deleted, err := d.stmts.DeleteSessions(t.Context(), &database.ListOptions[domain.SessionField]{
			Filter: database.LessThan(database.Col(domain.SessionFieldExpiresAt), time.Now().UTC()),
			Pagination: database.Page[domain.SessionField]{
				Limit: 2,
				OrderBy: database.OrderBy[domain.SessionField]{
					Columns: []database.Column[domain.SessionField]{
						database.Col(domain.SessionFieldExpiresAt),
						database.Col(domain.SessionFieldID),
					},
				},
			},
		})
		require.NoError(t, err)
		require.Len(t, deleted, 2)

		_, err = d.stmts.GetSessionByID(t.Context(), projectID, live.ID)
		require.NoError(t, err, "unexpired session must remain")

		remainingExpired := 0
		for _, s := range expired {
			_, err := d.stmts.GetSessionByID(t.Context(), projectID, s.ID)
			if err != nil {
				require.ErrorIs(t, err, domain.ErrSessionNotFound())
				continue
			}
			remainingExpired++
		}
		assert.Equal(t, 1, remainingExpired, "limit 2 of 3 expired should leave one")
	})
}

// A person's password change ends their other sessions in one call: with their
// tokens and resource scope, and naming only the ones it deleted.
func TestSessionStatements_DeleteOtherUserSessions(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		userID := createLinkUser(t, d.stmts, projectID, schemaURL, "owner")
		kept := createUserBoundSession(t, d.stmts, projectID, userID)
		first := createUserBoundSession(t, d.stmts, projectID, userID)
		second := createUserBoundSession(t, d.stmts, projectID, userID)
		stranger := createUserBoundSession(t, d.stmts, projectID, createLinkUser(t, d.stmts, projectID, schemaURL, "stranger"))

		ended, err := d.stmts.DeleteOtherUserSessions(t.Context(), projectID, userID, kept.ID)
		require.NoError(t, err)
		want := []string{first.ID, second.ID}
		slices.Sort(want)
		assert.Equal(t, want, ended)

		for _, session := range []*domain.Session{first, second} {
			_, err := d.stmts.GetSessionByID(t.Context(), projectID, session.ID)
			assert.ErrorIs(t, err, domain.ErrSessionNotFound())
			_, err = d.stmts.GetTokenByID(t.Context(), projectID, session.TokenID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
			_, err = d.stmts.GetResourceScopeInProject(t.Context(), domain.ResourceKindSession, projectID, session.ID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		}
		for _, session := range []*domain.Session{kept, stranger} {
			_, err := d.stmts.GetSessionByID(t.Context(), projectID, session.ID)
			assert.NoError(t, err)
			_, err = d.stmts.GetTokenByID(t.Context(), projectID, session.TokenID)
			assert.NoError(t, err)
			_, err = d.stmts.GetResourceScopeInProject(t.Context(), domain.ResourceKindSession, projectID, session.ID)
			assert.NoError(t, err)
		}

		again, err := d.stmts.DeleteOtherUserSessions(t.Context(), projectID, userID, kept.ID)
		require.NoError(t, err)
		assert.Empty(t, again, "a session already gone is not named")

		// An empty keep id keeps none.
		ended, err = d.stmts.DeleteOtherUserSessions(t.Context(), projectID, userID, "")
		require.NoError(t, err)
		assert.Equal(t, []string{kept.ID}, ended)
	})
}
