//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// An undo ends what the version it takes back issued, and nothing else.
func TestLoginConfigVersionStatements_EndOnlyTheVersion(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureUserPasskeyTestUser(t, d.stmts, refreshGrantUser, "refresh-grant@example.com")
		session := func(version string) *domain.Session {
			s := &domain.Session{ProjectID: projectID, LoginConfigVersion: version}
			require.NoError(t, d.stmts.InsertSession(t.Context(), s))
			return s
		}
		grant := func(version, sessionID string) *domain.RefreshGrant {
			g := &domain.RefreshGrant{
				ProjectID:          projectID,
				TokenID:            "tkn_" + sessionID,
				ClientID:           "client_1",
				UserID:             refreshGrantUser,
				SessionID:          sessionID,
				ExpiresAt:          time.Now().Add(time.Hour),
				LoginConfigVersion: version,
			}
			require.NoError(t, d.stmts.CreateRefreshGrant(t.Context(), g))
			return g
		}
		undone1, undone2 := session("rel_undone"), session("rel_undone")
		kept, none := session("rel_kept"), session("")
		undoneGrant := grant("rel_undone", undone1.ID)
		keptGrant := grant("rel_kept", kept.ID)
		grant("", none.ID)

		got, err := d.stmts.GetRefreshGrant(t.Context(), projectID, undoneGrant.ID)
		require.NoError(t, err)
		assert.Equal(t, "rel_undone", got.LoginConfigVersion)

		grants, err := d.stmts.ListRefreshGrantsByLoginConfigVersion(t.Context(), projectID, "rel_undone")
		require.NoError(t, err)
		require.Len(t, grants, 1)
		assert.Equal(t, undoneGrant.ID, grants[0].ID)

		deleted, err := d.stmts.DeleteSessionsByLoginConfigVersion(t.Context(), projectID, "rel_undone")
		require.NoError(t, err)
		ids := make([]string, 0, len(deleted))
		for _, s := range deleted {
			ids = append(ids, s.ID)
		}
		assert.ElementsMatch(t, []string{undone1.ID, undone2.ID}, ids)

		for _, gone := range []string{undone1.ID, undone2.ID} {
			_, err := d.stmts.GetSessionByID(t.Context(), projectID, gone)
			assert.ErrorIs(t, err, domain.ErrSessionNotFound())
		}
		for _, stays := range []string{kept.ID, none.ID} {
			_, err := d.stmts.GetSessionByID(t.Context(), projectID, stays)
			assert.NoError(t, err)
		}
		_, err = d.stmts.GetRefreshGrant(t.Context(), projectID, keptGrant.ID)
		assert.NoError(t, err)

		// Another project's sessions of the same version stay.
		other := ensureProject(t, d.stmts)
		elsewhere := &domain.Session{ProjectID: other, LoginConfigVersion: "rel_undone"}
		require.NoError(t, d.stmts.InsertSession(t.Context(), elsewhere))
		deleted, err = d.stmts.DeleteSessionsByLoginConfigVersion(t.Context(), projectID, "rel_undone")
		require.NoError(t, err)
		assert.Empty(t, deleted)
		_, err = d.stmts.GetSessionByID(t.Context(), other, elsewhere.ID)
		assert.NoError(t, err)

		// Sign-ins sealed to the version: none left to delete is no error.
		require.NoError(t, d.stmts.DeleteAuthAttemptsByRelease(t.Context(), projectID, "rel_undone"))
		require.NoError(t, d.stmts.DeleteAuthRequestsByRelease(t.Context(), projectID, "rel_undone"))
	})
}
