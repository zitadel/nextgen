//go:build postgres_integration || spanner_integration || sqlite_integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// lastingGrant writes the grant a client the person consented to holds for
// the person signed in to session, as a code redeemed with offline_access
// writes it, and ends it when the test does.
func lastingGrant(t *testing.T, session *domain.Session) *domain.RefreshGrant {
	t.Helper()
	return storedGrant(t, session, true)
}

func storedGrant(t *testing.T, session *domain.Session, lasting bool) *domain.RefreshGrant {
	t.Helper()
	require.NotNil(t, session.UserID)
	stmts := harness.EnsureServiceDB(t).Statements()
	grant := &domain.RefreshGrant{
		ProjectID: session.ProjectID,
		TokenID:   "token_" + helpers.RandString(12),
		ClientID:  "client_test_agent",
		UserID:    *session.UserID,
		SessionID: session.ID,
		Lasting:   lasting,
		ExpiresAt: time.Now().Add(domain.RefreshTokenTTL),
	}
	require.NoError(t, stmts.CreateRefreshGrant(t.Context(), grant))
	// The platform project outlives the test (internal/AGENTS.md).
	t.Cleanup(func() { _ = stmts.DeleteRefreshGrant(context.Background(), grant.ProjectID, grant.ID) })
	return grant
}

// An access token a lasting grant's refresh issued stands on the client's
// grant, not on the session the grant was given in (ADR 082, amendment of
// 2026-12-03): it reaches what the person's token reaches after they signed
// out, ends when the grant does, and is no sign-in for what needs one. A
// session-bound grant's refresh issues tokens that name their session, as a
// code exchange does (TestAccessTokenEndsWithItsSession).
func TestAccessTokenStandsOnItsGrant(t *testing.T) {
	t.Parallel()

	t.Run("it outlives a sign-out, on an operation and on the person's own read", func(t *testing.T) {
		t.Parallel()
		project, session := personOn(t, harness.SeedProjectAdmin)
		grant := lastingGrant(t, session)
		require.NoError(t, harness.EnsureSessionService(t).Delete(t.Context(), service.DeleteSessionInput{ProjectID: session.ProjectID, SessionID: session.ID}))

		status, body := bearerCall(t, harness.GrantAccessToken(t, grant, helpers.APIAudience, "user.read"), http.MethodPost, "/users/query?project_id="+project.ID, `{}`)
		require.Equal(t, http.StatusOK, status, body)

		status, body = bearerCall(t, harness.GrantAccessToken(t, grant, helpers.APIAudience, "user.read"), http.MethodGet, "/users/me", "")
		require.Equal(t, http.StatusOK, status, body)
		var me struct {
			ID string `json:"id"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &me))
		assert.Equal(t, *session.UserID, me.ID)
	})

	t.Run("it outlives the session expiring", func(t *testing.T) {
		t.Parallel()
		platform := harness.EnsurePlatformProject(t)
		session := harness.CreateActiveSessionFor(t, platform.ID, platformUser(t), 2*time.Second)
		grant := lastingGrant(t, session)
		require.Eventually(t, func() bool {
			stored, err := harness.EnsureServiceDB(t).Statements().GetSessionByID(t.Context(), platform.ID, session.ID)
			return err == nil && stored.State() == domain.SessionStateExpired
		}, 15*time.Second, 200*time.Millisecond, "the session expires")

		status, body := bearerCall(t, harness.GrantAccessToken(t, grant, helpers.APIAudience, "user.read"), http.MethodGet, "/users/me", "")
		require.Equal(t, http.StatusOK, status, body)
	})

	ends := map[string]func(t *testing.T, grant *domain.RefreshGrant){
		"its grant is revoked": func(t *testing.T, grant *domain.RefreshGrant) {
			require.NoError(t, harness.EnsureServiceDB(t).Statements().DeleteRefreshGrant(t.Context(), grant.ProjectID, grant.ID))
		},
		"its person is deactivated": func(t *testing.T, grant *domain.RefreshGrant) {
			require.NoError(t, harness.EnsureServiceDB(t).Statements().DeactivateUser(t.Context(), grant.ProjectID, grant.UserID))
		},
		// Revoking the consent would end it too; a password set ends it
		// whatever the consent.
		"its person's password is set": func(t *testing.T, grant *domain.RefreshGrant) {
			require.NoError(t, harness.EnsureUserService(t).SetPassword(releaseContext(t), service.SetPasswordInput{
				ProjectID: grant.ProjectID,
				UserID:    grant.UserID,
				Password:  "A new passw0rd, after a scare!",
			}))
			_, err := harness.EnsureServiceDB(t).Statements().GetRefreshGrant(t.Context(), grant.ProjectID, grant.ID)
			assert.Error(t, err, "the set deleted the grant")
		},
	}
	for name, end := range ends {
		t.Run("it ends when "+name, func(t *testing.T) {
			t.Parallel()
			_, session := personOn(t, harness.SeedProjectAdmin)
			grant := lastingGrant(t, session)
			token := harness.GrantAccessToken(t, grant, helpers.APIAudience, "user.read")
			status, body := bearerCall(t, token, http.MethodGet, "/users/me", "")
			require.Equal(t, http.StatusOK, status, body)

			end(t, grant)

			status, body = bearerCall(t, token, http.MethodGet, "/users/me", "")
			require.Equal(t, http.StatusUnauthorized, status, body)
		})
	}

	// Only a lasting grant stands in for its session: a token that names a
	// session-bound grant is refused, whatever the grant.
	t.Run("a session-bound grant stands for no token", func(t *testing.T) {
		t.Parallel()
		_, session := personOn(t, harness.SeedProjectAdmin)
		grant := storedGrant(t, session, false)

		status, body := bearerCall(t, harness.GrantAccessToken(t, grant, helpers.APIAudience, "user.read"), http.MethodGet, "/users/me", "")
		require.Equal(t, http.StatusUnauthorized, status, body)
	})

	// A personal access token outlives what created it, so it needs a
	// sign-in in a session (ADR 095 §3, §5). A grant's token carries none,
	// whatever its scopes: a client the person approved once does not mint
	// itself credentials of its own.
	t.Run("it creates no personal access token", func(t *testing.T) {
		t.Parallel()
		session := signedInAt(t, platformUser(t), time.Now())
		grant := lastingGrant(t, session)

		status, body := bearerCall(t, harness.GrantAccessToken(t, grant, helpers.APIAudience, "user.read", "personal_access_token.create"),
			http.MethodPost, personalAccessTokens, patBody("from a grant", "user.read"))
		require.Equal(t, http.StatusForbidden, status, body)
		assert.Equal(t, "tkn.pat_sign_in_required", errorCode([]byte(body)))

		status, body = bearerCall(t, harness.AccessToken(t, session, helpers.APIAudience, "user.read", "personal_access_token.create"),
			http.MethodPost, personalAccessTokens, patBody("from the session", "user.read"))
		require.Equal(t, http.StatusCreated, status, body, "a token of the session the grant was given in does")
	})
}
