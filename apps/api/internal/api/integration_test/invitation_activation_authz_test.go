//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
)

// TestUserActivationCreateRequiresCredentialTier pins that creating a
// user_activation invitation is a credential-tier write, not only the
// project-admin check createInvitation shares with project_member.
// credentialTierOperations classifies by operation, so it cannot see a gate
// that applies to one request type.
//
// The platform project secret can make that write, and the cover check still
// holds it to what the target holds elsewhere.
func TestUserActivationCreateRequiresCredentialTier(t *testing.T) {
	t.Parallel()
	platform := harness.EnsurePlatformProject(t)
	secret := harness.ProjectSecret(t, platform)
	path := helpers.ProjectPath(platform.ID, "/invitations")

	activation := func(userID string) string {
		return `{"type":"user_activation","user_activation":{"user_id":"` + userID + `"}}`
	}
	post := func(t *testing.T, token, userID string) (int, string) {
		t.Helper()
		return bearerCall(t, token, http.MethodPost, path, activation(userID))
	}

	t.Run("a role_assignment.create token without admin on the platform is refused", func(t *testing.T) {
		t.Parallel()
		_, session := personOn(t, harness.SeedProjectAdmin)
		token := harness.AccessToken(t, session, helpers.APIAudience, "role_assignment.create")

		status, body := post(t, token, platformUser(t))
		require.Equal(t, http.StatusNotFound, status, body)
		assert.Equal(t, "inv.not_found", errorCode([]byte(body)), body)
	})

	t.Run("the cover check refuses a target who holds more than the caller", func(t *testing.T) {
		t.Parallel()
		elsewhere, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		target := platformUser(t)
		harness.SeedProjectViewer(t, elsewhere.ID, target)

		status, body := post(t, secret, target)
		code, reason := coverRefusal(t, status, body)
		assert.Equal(t, "user.permission_denied", code)
		assert.Equal(t, domain.AuthzRefusalTargetHoldsMore, reason)
	})

	t.Run("the platform secret passes the gate for a user who holds nothing elsewhere", func(t *testing.T) {
		t.Parallel()
		status, body := post(t, secret, platformUser(t))
		require.NotEqual(t, http.StatusForbidden, status, "the credential tier let the platform secret by: %s", body)
		assert.NotEqual(t, http.StatusCreated, status, body)
		assert.Equal(t, "inv.login_url_required", errorCode([]byte(body)), body)
	})

	t.Run("a project_member invitation is still refused on the platform", func(t *testing.T) {
		t.Parallel()
		status, body := bearerCall(t, secret, http.MethodPost, path, `{"type":"project_member","project_member":{"role":"viewer"}}`)
		require.Equal(t, http.StatusBadRequest, status, body)
		assert.Equal(t, "inv.invalid", errorCode([]byte(body)), body)
		assert.Contains(t, body, "no roles of its own")
	})
}
