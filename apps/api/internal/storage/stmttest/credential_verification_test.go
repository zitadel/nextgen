//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/domain/domaintest"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func TestCredentialVerificationStatements(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		userID := "user_cred_verify"
		projectID := ensureUserPasskeyTestUser(t, d.stmts, userID, "cred-verify@example.com")

		active, err := d.stmts.UserActive(ctx, projectID, userID)
		require.NoError(t, err)
		assert.True(t, active)

		active, err = d.stmts.UserActive(ctx, projectID, "user_missing")
		require.NoError(t, err)
		assert.False(t, active)

		// Create a PAT, delegation, building session (no verified checks), then active session via exchange.
		expiresAt := time.Now().UTC().Add(time.Hour).Truncate(time.Microsecond)
		pat := &domain.Token{
			ProjectID:  projectID,
			UserID:     userID,
			Type:       domain.TokenTypePersonalAccessToken,
			Scope:      []string{"user.read"},
			ExpiresAt:  &expiresAt,
			Name:       "ci",
			SecretHash: domaintest.Hashed(t, "hash_1"),
		}
		require.NoError(t, d.stmts.CreateToken(ctx, pat))

		gotToken, ownerActive, err := d.stmts.GetTokenForVerification(ctx, projectID, pat.TokenID)
		require.NoError(t, err)
		assert.Equal(t, pat.TokenID, gotToken.TokenID)
		assert.True(t, ownerActive)

		_, _, err = d.stmts.GetTokenForVerification(ctx, projectID, "tkn_missing")
		assert.ErrorIs(t, err, new(database.NoRowFoundError))

		conn := createIDPConnection(t, d.stmts, projectID, "idjag-"+uniqueTeamID(t), []byte(`{"id_jag":{"issuer":"https://issuer.example.com","domains":["example.com"]}}`))
		deleg := &domain.Delegation{
			ProjectID:       projectID,
			Type:            domain.DelegationTypeIDJAG,
			UserID:          userID,
			ClientID:        "client_1",
			Grantor:         "https://idp.example.com",
			IDPConnectionID: conn.ID,
			Resource:        "https://api.example.com",
			Scopes:          []string{"user.read"},
			Issuer:          "https://issuer.example.com",
			ExpiresAt:       expiresAt,
		}
		require.NoError(t, d.stmts.CreateDelegation(ctx, deleg))

		gotDeleg, delegUserActive, err := d.stmts.GetDelegationForVerification(ctx, projectID, deleg.ID)
		require.NoError(t, err)
		assert.Equal(t, deleg.ID, gotDeleg.ID)
		assert.True(t, delegUserActive)

		_, _, err = d.stmts.GetDelegationForVerification(ctx, projectID, "deleg_missing")
		assert.ErrorIs(t, err, new(database.NoRowFoundError))

		// Building session without verified checks -> Session present, SessionActive false.
		sess, err := domain.NewSession(projectID, nil)
		require.NoError(t, err)
		require.NoError(t, d.stmts.InsertSession(ctx, sess))

		grant := &domain.RefreshGrant{
			ProjectID: projectID,
			TokenID:   "tkn_refresh_1",
			ClientID:  "client_1",
			UserID:    userID,
			SessionID: sess.ID,
			ExpiresAt: expiresAt,
		}
		require.NoError(t, d.stmts.CreateRefreshGrant(ctx, grant))

		ver, err := d.stmts.GetRefreshGrantForVerification(ctx, projectID, grant.ID)
		require.NoError(t, err)
		assert.Equal(t, grant.ID, ver.Grant.ID)
		assert.True(t, ver.UserActive)
		require.NotNil(t, ver.Session)
		assert.Equal(t, sess.ID, ver.Session.ID)
		assert.False(t, ver.SessionActive, "building session with no verified check must not report active")

		// Exchange upgrades the same session in place with verified checks -> SessionActive becomes true.
		plain, _ := handoffCompletedAttempt(t, d.stmts, projectID, func(a *domain.AuthAttempt) {
			a.SessionID = &sess.ID
			a.RequiredChecks = []domain.AuthCheckType{domain.AuthCheckTypeUser, domain.AuthCheckTypePassword}
			a.Checks = []domain.AuthCheck{
				&domain.AuthFactorUser{UserID: userID},
				&domain.AuthFactorPassword{},
			}
		})
		exchanged, _, err := d.stmts.ExchangeSession(ctx, projectID, plain, nil, time.Hour, nil)
		require.NoError(t, err)

		ver, err = d.stmts.GetRefreshGrantForVerification(ctx, projectID, grant.ID)
		require.NoError(t, err)
		require.NotNil(t, ver.Session)
		assert.Equal(t, exchanged.ID, ver.Session.ID)
		assert.Equal(t, exchanged.TokenID, ver.Session.TokenID)
		require.NotNil(t, ver.Session.UserID)
		assert.Equal(t, userID, *ver.Session.UserID)
		assert.True(t, ver.SessionActive, "exchanged session with verified checks must report active")

		// Deleting the session leaves the grant intact with Session == nil.
		require.NoError(t, d.stmts.DeleteSessionByID(ctx, projectID, sess.ID))
		ver, err = d.stmts.GetRefreshGrantForVerification(ctx, projectID, grant.ID)
		require.NoError(t, err)
		assert.True(t, ver.UserActive)
		assert.Nil(t, ver.Session)
		assert.False(t, ver.SessionActive)

		// Deactivating the user flips UserActive / ownerActive to false across all queries.
		require.NoError(t, d.stmts.DeactivateUser(ctx, projectID, userID))

		active, err = d.stmts.UserActive(ctx, projectID, userID)
		require.NoError(t, err)
		assert.False(t, active)

		_, ownerActive, err = d.stmts.GetTokenForVerification(ctx, projectID, pat.TokenID)
		require.NoError(t, err)
		assert.False(t, ownerActive)

		_, delegUserActive, err = d.stmts.GetDelegationForVerification(ctx, projectID, deleg.ID)
		require.NoError(t, err)
		assert.False(t, delegUserActive)

		ver, err = d.stmts.GetRefreshGrantForVerification(ctx, projectID, grant.ID)
		require.NoError(t, err)
		assert.False(t, ver.UserActive)
	})
}
