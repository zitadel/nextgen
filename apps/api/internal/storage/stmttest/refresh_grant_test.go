//go:build postgres_integration || sqlite_integration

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

func TestRefreshGrantStatements_CreateAndGet(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		grant := createRefreshGrant(t, d, "sess_1")

		assert.True(t, domain.PrefixRefreshGrant.Matches(grant.ID), "id %q is not refresh_-prefixed", grant.ID)
		assert.WithinDuration(t, time.Now(), grant.CreatedAt, 5*time.Second)

		got, err := d.stmts.GetRefreshGrant(t.Context(), grant.ProjectID, grant.ID)
		require.NoError(t, err)
		assert.Equal(t, &grant, got, "no previous token before the first rotation")

		bound := grant
		bound.ID, bound.TokenID, bound.KeyThumbprint = "", "tkn_bound", "key_1"
		require.NoError(t, d.stmts.CreateRefreshGrant(t.Context(), &bound))
		got, err = d.stmts.GetRefreshGrant(t.Context(), bound.ProjectID, bound.ID)
		require.NoError(t, err)
		assert.Equal(t, &bound, got)
		read, err := d.stmts.GetRefreshGrantForVerification(t.Context(), bound.ProjectID, bound.ID)
		require.NoError(t, err)
		assert.Equal(t, &bound, read.Grant)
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

		require.NoError(t, d.stmts.RotateRefreshGrant(t.Context(), grant.ProjectID, grant.ID, "tkn_first", "tkn_second", "key_1", rotatedAt, expiresAt))

		want := grant
		want.TokenID, want.PreviousTokenID, want.RotatedAt, want.ExpiresAt = "tkn_second", "tkn_first", &rotatedAt, expiresAt
		want.KeyThumbprint = "key_1"
		got, err := d.stmts.GetRefreshGrant(t.Context(), grant.ProjectID, grant.ID)
		require.NoError(t, err)
		assert.Equal(t, &want, got)

		later := rotatedAt.Add(time.Minute)
		for name, rotate := range map[string]func() error{
			"the token that was replaced": func() error {
				return d.stmts.RotateRefreshGrant(t.Context(), grant.ProjectID, grant.ID, "tkn_first", "tkn_other", "key_2", later, later.Add(time.Hour))
			},
			"a token the grant never had": func() error {
				return d.stmts.RotateRefreshGrant(t.Context(), grant.ProjectID, grant.ID, "tkn_never", "tkn_other", "key_2", later, later.Add(time.Hour))
			},
			"an unknown grant": func() error {
				return d.stmts.RotateRefreshGrant(t.Context(), grant.ProjectID, "refresh_unknown", "tkn_second", "tkn_other", "key_2", later, later.Add(time.Hour))
			},
			"another project": func() error {
				return d.stmts.RotateRefreshGrant(t.Context(), ensureProject(t, d.stmts), grant.ID, "tkn_second", "tkn_other", "key_2", later, later.Add(time.Hour))
			},
		} {
			assert.ErrorIs(t, rotate(), new(database.NoRowFoundError), name)
		}
		got, err = d.stmts.GetRefreshGrant(t.Context(), grant.ProjectID, grant.ID)
		require.NoError(t, err)
		assert.Equal(t, &want, got, "a refused rotation changes nothing")

		// The next rotation forgets the token before the previous one.
		require.NoError(t, d.stmts.RotateRefreshGrant(t.Context(), grant.ProjectID, grant.ID, "tkn_second", "tkn_third", "", later, later.Add(time.Hour)))
		got, err = d.stmts.GetRefreshGrant(t.Context(), grant.ProjectID, grant.ID)
		require.NoError(t, err)
		assert.Equal(t, "tkn_third", got.TokenID)
		assert.Equal(t, "tkn_second", got.PreviousTokenID)
		assert.Equal(t, &later, got.RotatedAt)
		assert.Empty(t, got.KeyThumbprint, "and the key, when the new token is bound to none")
	})
}

func TestRefreshGrantStatements_Delete(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		grant := createRefreshGrant(t, d, "sess_1")
		kept := createRefreshGrantIn(t, d, grant.ProjectID, "sess_1", "tkn_kept")

		deleted, err := d.stmts.DeleteRefreshGrant(t.Context(), grant.ProjectID, grant.ID)
		require.NoError(t, err)
		assert.True(t, deleted, "the first delete removes the grant")
		deleted, err = d.stmts.DeleteRefreshGrant(t.Context(), grant.ProjectID, grant.ID)
		require.NoError(t, err, "an unknown grant is no error")
		assert.False(t, deleted, "a repeat deletes nothing")

		_, err = d.stmts.GetRefreshGrant(t.Context(), grant.ProjectID, grant.ID)
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
		_, err = d.stmts.GetRefreshGrant(t.Context(), kept.ProjectID, kept.ID)
		assert.NoError(t, err)
	})
}

// Ending a session ends the grants given in it, and no other.
func TestRefreshGrantStatements_DeleteBySessionID(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		first := createRefreshGrant(t, d, "sess_ended")
		second := createRefreshGrantIn(t, d, first.ProjectID, "sess_ended", "tkn_second")
		other := createRefreshGrantIn(t, d, first.ProjectID, "sess_other", "tkn_other")

		require.NoError(t, d.stmts.DeleteRefreshGrantsBySessionID(t.Context(), first.ProjectID, "sess_ended"))

		for _, ended := range []domain.RefreshGrant{first, second} {
			_, err := d.stmts.GetRefreshGrant(t.Context(), ended.ProjectID, ended.ID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		}
		_, err := d.stmts.GetRefreshGrant(t.Context(), other.ProjectID, other.ID)
		assert.NoError(t, err)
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
