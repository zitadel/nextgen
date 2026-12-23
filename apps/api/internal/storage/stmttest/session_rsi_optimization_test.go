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

func TestTokenStatements_GetTokenWithSession(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		user := newTestUser(t, projectID, schemaURL, "user-tok-sess-"+uniqueSuffix(t), "toksess@example.com", "Tok Sess")
		require.NoError(t, d.stmts.CreateUser(ctx, user))

		plain, _ := handoffCompletedAttemptWithUser(t, d.stmts, projectID, user.ID)
		exchanged, _, err := d.stmts.ExchangeSession(ctx, projectID, plain, nil, time.Hour, nil)
		require.NoError(t, err)

		tok, status, err := d.stmts.GetTokenWithSession(ctx, projectID, exchanged.TokenID)
		require.NoError(t, err)
		assert.Equal(t, exchanged.TokenID, tok.TokenID)
		assert.True(t, status.Exists)
		assert.True(t, status.UserActive)
		assert.Equal(t, exchanged.TokenID, status.CurrentTokenID)
		assert.WithinDuration(t, exchanged.ExpiresAt, status.ExpiresAt, time.Second)

		// Deactivating the user flips UserActive to false on the same session token.
		require.NoError(t, d.stmts.DeactivateUser(ctx, projectID, user.ID))
		_, inactiveStatus, err := d.stmts.GetTokenWithSession(ctx, projectID, exchanged.TokenID)
		require.NoError(t, err)
		assert.True(t, inactiveStatus.Exists)
		assert.False(t, inactiveStatus.UserActive)

		// UserActive is the token's user, not the session's: a token naming
		// another, active user reads active although the session's user (now
		// deactivated) is not, and inactive once that user is deactivated.
		other := newTestUser(t, projectID, schemaURL, "user-tok-other-"+uniqueSuffix(t), "tokother@example.com", "Tok Other")
		require.NoError(t, d.stmts.CreateUser(ctx, other))
		sessionID := exchanged.ID
		otherTok := &domain.Token{
			ProjectID: projectID,
			UserID:    other.ID,
			SessionID: &sessionID,
			Type:      domain.TokenTypeSessionToken,
		}
		require.NoError(t, d.stmts.CreateToken(ctx, otherTok))
		_, otherStatus, err := d.stmts.GetTokenWithSession(ctx, projectID, otherTok.TokenID)
		require.NoError(t, err)
		assert.True(t, otherStatus.Exists)
		assert.True(t, otherStatus.UserActive)
		require.NoError(t, d.stmts.DeactivateUser(ctx, projectID, other.ID))
		_, otherStatus, err = d.stmts.GetTokenWithSession(ctx, projectID, otherTok.TokenID)
		require.NoError(t, err)
		assert.False(t, otherStatus.UserActive)

		// A project token has no linked session -> Exists and UserActive are false.
		projectTok := &domain.Token{
			ProjectID: projectID,
			Type:      domain.TokenTypeProjectToken,
			Scope:     []string{"project.write"},
		}
		require.NoError(t, d.stmts.CreateToken(ctx, projectTok))
		gotProjTok, projStatus, err := d.stmts.GetTokenWithSession(ctx, projectID, projectTok.TokenID)
		require.NoError(t, err)
		assert.Equal(t, projectTok.TokenID, gotProjTok.TokenID)
		assert.False(t, projStatus.Exists)
		assert.False(t, projStatus.UserActive)

		// Missing token returns NoRowFoundError.
		_, _, err = d.stmts.GetTokenWithSession(ctx, projectID, "tkn_missing")
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
	})
}

func TestResourceScopeStatements_LookupResourceScopeInProject(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		projectID := ensureProject(t, d.stmts)
		sharedID := "shared_id_" + uniqueSuffix(t)

		// Missing returns NoRowFoundError.
		_, err := d.stmts.LookupResourceScopeInProject(ctx, domain.ResourceKindUser, projectID, sharedID)
		assert.ErrorIs(t, err, new(database.NoRowFoundError))

		// Single row of a different kind is still returned (e.g. schema id on a user route).
		schemaScope := domain.NewResourceScope(domain.ResourceKindSchema, projectID, sharedID)
		require.NoError(t, d.stmts.UpsertResourceScope(ctx, schemaScope))

		got, err := d.stmts.LookupResourceScopeInProject(ctx, domain.ResourceKindUser, projectID, sharedID)
		require.NoError(t, err)
		assert.Equal(t, domain.ResourceKindSchema, got.ResourceKind)

		// Adding a second row of another kind prefers the matching kind.
		userScope := domain.NewResourceScope(domain.ResourceKindUser, projectID, sharedID)
		require.NoError(t, d.stmts.UpsertResourceScope(ctx, userScope))

		got, err = d.stmts.LookupResourceScopeInProject(ctx, domain.ResourceKindUser, projectID, sharedID)
		require.NoError(t, err)
		assert.Equal(t, domain.ResourceKindUser, got.ResourceKind)

		got, err = d.stmts.LookupResourceScopeInProject(ctx, domain.ResourceKindSchema, projectID, sharedID)
		require.NoError(t, err)
		assert.Equal(t, domain.ResourceKindSchema, got.ResourceKind)

		// Asking for an unrelated third kind when two rows exist returns MultipleRowsFoundError.
		_, err = d.stmts.LookupResourceScopeInProject(ctx, domain.ResourceKindTeam, projectID, sharedID)
		assert.ErrorIs(t, err, new(database.MultipleRowsFoundError))
	})
}
