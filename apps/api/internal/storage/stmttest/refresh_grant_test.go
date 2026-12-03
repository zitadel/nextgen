//go:build postgres_integration || spanner_integration || sqlite_integration

package stmttest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const refreshGrantUser = "user_refresh_grant"

// createRefreshGrant stores a grant of a new user in a new project, given in
// sessionID.
func createRefreshGrant(t *testing.T, d dialect, sessionID string) domain.RefreshGrant {
	t.Helper()
	projectID := ensureUserPasskeyTestUser(t, d.stmts, refreshGrantUser, "refresh-grant@example.com")
	return createRefreshGrantIn(t, d, projectID, sessionID, "tkn_first")
}

func createRefreshGrantIn(t *testing.T, d dialect, projectID, sessionID, tokenID string) domain.RefreshGrant {
	t.Helper()
	grant := domain.RefreshGrant{
		ProjectID: projectID,
		TokenID:   tokenID,
		ClientID:  "client_1",
		UserID:    refreshGrantUser,
		SessionID: sessionID,
		ExpiresAt: authRequestNow().Add(time.Hour),
	}
	require.NoError(t, d.stmts.CreateRefreshGrant(t.Context(), &grant))
	return grant
}

// createLastingRefreshGrantIn stores a lasting grant, one that outlives the
// session it was given in (ADR 082, amendment of 2026-12-03).
func createLastingRefreshGrantIn(t *testing.T, d dialect, projectID, sessionID, tokenID string) domain.RefreshGrant {
	t.Helper()
	grant := domain.RefreshGrant{
		ProjectID: projectID,
		TokenID:   tokenID,
		ClientID:  "client_1",
		UserID:    refreshGrantUser,
		SessionID: sessionID,
		Lasting:   true,
		ExpiresAt: authRequestNow().Add(time.Hour),
	}
	require.NoError(t, d.stmts.CreateRefreshGrant(t.Context(), &grant))
	return grant
}

// A grant reads back as it was stored, its kind included.
func TestRefreshGrantStatements_CreateAndGet(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		grant := createRefreshGrant(t, d, "sess_1")
		lasting := createLastingRefreshGrantIn(t, d, grant.ProjectID, "sess_1", "tkn_lasting")

		assert.True(t, domain.PrefixRefreshGrant.Matches(grant.ID), "id %q is not refresh_-prefixed", grant.ID)
		assert.WithinDuration(t, time.Now(), grant.CreatedAt, 5*time.Second)

		got, err := d.stmts.GetRefreshGrant(t.Context(), grant.ProjectID, grant.ID)
		require.NoError(t, err)
		assert.Equal(t, &grant, got, "no previous token before the first rotation")
		assert.False(t, got.Lasting)

		got, err = d.stmts.GetRefreshGrant(t.Context(), lasting.ProjectID, lasting.ID)
		require.NoError(t, err)
		assert.Equal(t, &lasting, got)
		assert.True(t, got.Lasting)
	})
}

func TestRefreshGrantStatements_GetUnknownIsNoRowFound(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		grant := createRefreshGrant(t, d, "sess_1")

		_, err := d.stmts.GetRefreshGrant(t.Context(), grant.ProjectID, "refresh_unknown")
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
		// A grant is read in its own project only.
		_, err = d.stmts.GetRefreshGrant(t.Context(), ensureProject(t, d.stmts), grant.ID)
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
	})
}

// A grant is given to a user of its project.
func TestRefreshGrantStatements_CreateNeedsTheUser(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		grant := &domain.RefreshGrant{
			ProjectID: ensureProject(t, d.stmts),
			TokenID:   "tkn_first",
			ClientID:  "client_1",
			UserID:    "user_unknown",
			SessionID: "sess_1",
			ExpiresAt: authRequestNow().Add(time.Hour),
		}
		assert.Error(t, d.stmts.CreateRefreshGrant(t.Context(), grant))
	})
}

// A rotation replaces the current token and remembers the one it replaced,
// only while that token is still current: of two requests that present the
// same token, one rotates and the other changes nothing.
func TestRefreshGrantStatements_Rotate(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		grant := createRefreshGrant(t, d, "sess_1")
		rotatedAt := authRequestNow()
		expiresAt := rotatedAt.Add(2 * time.Hour)

		require.NoError(t, d.stmts.RotateRefreshGrant(t.Context(), grant.ProjectID, grant.ID, "tkn_first", "tkn_second", rotatedAt, expiresAt))

		want := grant
		want.TokenID, want.PreviousTokenID, want.RotatedAt, want.ExpiresAt = "tkn_second", "tkn_first", &rotatedAt, expiresAt
		got, err := d.stmts.GetRefreshGrant(t.Context(), grant.ProjectID, grant.ID)
		require.NoError(t, err)
		assert.Equal(t, &want, got)

		later := rotatedAt.Add(time.Minute)
		for name, rotate := range map[string]func() error{
			"the token that was replaced": func() error {
				return d.stmts.RotateRefreshGrant(t.Context(), grant.ProjectID, grant.ID, "tkn_first", "tkn_other", later, later.Add(time.Hour))
			},
			"a token the grant never had": func() error {
				return d.stmts.RotateRefreshGrant(t.Context(), grant.ProjectID, grant.ID, "tkn_never", "tkn_other", later, later.Add(time.Hour))
			},
			"an unknown grant": func() error {
				return d.stmts.RotateRefreshGrant(t.Context(), grant.ProjectID, "refresh_unknown", "tkn_second", "tkn_other", later, later.Add(time.Hour))
			},
			"another project": func() error {
				return d.stmts.RotateRefreshGrant(t.Context(), ensureProject(t, d.stmts), grant.ID, "tkn_second", "tkn_other", later, later.Add(time.Hour))
			},
		} {
			assert.ErrorIs(t, rotate(), new(database.NoRowFoundError), name)
		}
		got, err = d.stmts.GetRefreshGrant(t.Context(), grant.ProjectID, grant.ID)
		require.NoError(t, err)
		assert.Equal(t, &want, got, "a refused rotation changes nothing")

		// The next rotation forgets the token before the previous one.
		require.NoError(t, d.stmts.RotateRefreshGrant(t.Context(), grant.ProjectID, grant.ID, "tkn_second", "tkn_third", later, later.Add(time.Hour)))
		got, err = d.stmts.GetRefreshGrant(t.Context(), grant.ProjectID, grant.ID)
		require.NoError(t, err)
		assert.Equal(t, "tkn_third", got.TokenID)
		assert.Equal(t, "tkn_second", got.PreviousTokenID)
		assert.Equal(t, &later, got.RotatedAt)
	})
}

func TestRefreshGrantStatements_Delete(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		grant := createRefreshGrant(t, d, "sess_1")
		kept := createRefreshGrantIn(t, d, grant.ProjectID, "sess_1", "tkn_kept")

		require.NoError(t, d.stmts.DeleteRefreshGrant(t.Context(), grant.ProjectID, grant.ID))
		require.NoError(t, d.stmts.DeleteRefreshGrant(t.Context(), grant.ProjectID, grant.ID), "an unknown grant is no error")

		_, err := d.stmts.GetRefreshGrant(t.Context(), grant.ProjectID, grant.ID)
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
		_, err = d.stmts.GetRefreshGrant(t.Context(), kept.ProjectID, kept.ID)
		assert.NoError(t, err)
	})
}

// Ending a session ends the session-bound grants given in it, and no other:
// a lasting grant outlives it (ADR 082, amendment of 2026-12-03).
func TestRefreshGrantStatements_DeleteBySessionID(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		first := createRefreshGrant(t, d, "sess_ended")
		second := createRefreshGrantIn(t, d, first.ProjectID, "sess_ended", "tkn_second")
		lasting := createLastingRefreshGrantIn(t, d, first.ProjectID, "sess_ended", "tkn_lasting")
		other := createRefreshGrantIn(t, d, first.ProjectID, "sess_other", "tkn_other")

		require.NoError(t, d.stmts.DeleteRefreshGrantsBySessionID(t.Context(), first.ProjectID, "sess_ended"))

		for _, ended := range []domain.RefreshGrant{first, second} {
			_, err := d.stmts.GetRefreshGrant(t.Context(), ended.ProjectID, ended.ID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		}
		for name, kept := range map[string]domain.RefreshGrant{"lasting": lasting, "other session": other} {
			_, err := d.stmts.GetRefreshGrant(t.Context(), kept.ProjectID, kept.ID)
			assert.NoError(t, err, name)
		}
		require.NoError(t, d.stmts.DeleteRefreshGrantsBySessionID(t.Context(), first.ProjectID, "sess_unknown"), "a session without grants is no error")
	})
}

// A password set ends every grant of the person, lasting or session-bound,
// whatever its client or session, and no other person's; the count is what
// it ended.
func TestRefreshGrantStatements_DeleteByUserID(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		first := createRefreshGrant(t, d, "sess_1")
		second := createLastingRefreshGrantIn(t, d, first.ProjectID, "sess_2", "tkn_second")

		const otherUser = "user_refresh_grant_other"
		schemaURL := "https://example.com/schemas/test-user"
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, first.ProjectID, schemaURL, otherUser, "refresh-grant-other@example.com", "Other User")))
		other := domain.RefreshGrant{
			ProjectID: first.ProjectID,
			TokenID:   "tkn_other",
			ClientID:  "client_1",
			UserID:    otherUser,
			SessionID: "sess_1",
			ExpiresAt: authRequestNow().Add(time.Hour),
		}
		require.NoError(t, d.stmts.CreateRefreshGrant(t.Context(), &other))

		ended, err := d.stmts.DeleteRefreshGrantsByUserID(t.Context(), first.ProjectID, refreshGrantUser)
		require.NoError(t, err)
		assert.Equal(t, int64(2), ended)

		for _, grant := range []domain.RefreshGrant{first, second} {
			_, err := d.stmts.GetRefreshGrant(t.Context(), grant.ProjectID, grant.ID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		}
		_, err = d.stmts.GetRefreshGrant(t.Context(), other.ProjectID, other.ID)
		assert.NoError(t, err, "another person's grant stays")

		ended, err = d.stmts.DeleteRefreshGrantsByUserID(t.Context(), first.ProjectID, refreshGrantUser)
		require.NoError(t, err, "a person without grants is no error")
		assert.Zero(t, ended)
	})
}

// The user and project FKs cascade, so a grant never outlives either.
func TestRefreshGrantStatements_Cascades(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("user", func(t *testing.T) {
			grant := createRefreshGrant(t, d, "sess_1")
			require.NoError(t, d.stmts.DeleteUserByID(t.Context(), grant.ProjectID, refreshGrantUser))
			_, err := d.stmts.GetRefreshGrant(t.Context(), grant.ProjectID, grant.ID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})
		t.Run("project", func(t *testing.T) {
			grant := createRefreshGrant(t, d, "sess_1")
			_, err := d.stmts.DeleteProjectByID(t.Context(), grant.ProjectID)
			require.NoError(t, err)
			_, err = d.stmts.GetRefreshGrant(t.Context(), grant.ProjectID, grant.ID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})
	})
}
