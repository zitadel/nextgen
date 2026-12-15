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
func TestUserActivationCreateRequiresCredentialTier(t *testing.T) {
	t.Parallel()
	platform := harness.EnsurePlatformProject(t)

	activation := func(userID string) string {
		return `{"type":"user_activation","user_activation":{"user_id":"` + userID + `"}}`
	}
	post := func(t *testing.T, token, projectID, userID string) (int, string) {
		t.Helper()
		return bearerCall(t, token, http.MethodPost, "/invitations?project_id="+projectID, activation(userID))
	}

	t.Run("a grant.create token without admin on the user's project is refused", func(t *testing.T) {
		t.Parallel()
		// Admin of the invitation's project, viewer of the user's: the
		// invitation gate allows them, the credential tier does not.
		home, session := personOn(t, harness.SeedProjectAdmin)
		harness.SeedProjectViewer(t, platform.ID, *session.UserID)
		target := platformUser(t)
		token := harness.AccessToken(t, session, helpers.APIAudience, "grant.create")

		status, body := post(t, token, home.ID, target)
		code, _ := coverRefusal(t, status, body)
		assert.Equal(t, "user.permission_denied", code)
	})

	t.Run("the cover check refuses a target who holds more than the caller", func(t *testing.T) {
		t.Parallel()
		adminID := platformUser(t)
		harness.SeedProjectAdmin(t, platform.ID, adminID)
		admin := harness.CreateActiveSession(t, platform.ID, adminID)
		token := harness.AccessToken(t, admin, helpers.APIAudience, "grant.create")

		elsewhere, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		target := platformUser(t)
		harness.SeedProjectViewer(t, elsewhere.ID, target)

		status, body := post(t, token, platform.ID, target)
		code, reason := coverRefusal(t, status, body)
		assert.Equal(t, "user.permission_denied", code)
		assert.Equal(t, domain.AuthzRefusalTargetHoldsMore, reason)
	})

	t.Run("an admin passes the gate for a user who holds nothing elsewhere", func(t *testing.T) {
		t.Parallel()
		adminID := platformUser(t)
		harness.SeedProjectAdmin(t, platform.ID, adminID)
		admin := harness.CreateActiveSession(t, platform.ID, adminID)
		token := harness.AccessToken(t, admin, helpers.APIAudience, "grant.create")

		status, body := post(t, token, platform.ID, platformUser(t))
		require.NotEqual(t, http.StatusForbidden, status, "the credential tier let an admin by: %s", body)
		assert.NotEqual(t, http.StatusCreated, status, body)
		assert.Contains(t, []string{"inv.project_unclaimed", "inv.login_url_required"}, errorCode([]byte(body)))
	})
}
