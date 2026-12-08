//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	api "go.zitadel.com/zitadel/v5/api"
)

// coverRefusal is a 403's code and its details.details.reason.
func coverRefusal(t *testing.T, status int, body string) (code, reason string) {
	t.Helper()
	require.Equal(t, http.StatusForbidden, status, body)
	var refusal struct {
		Code    string `json:"code"`
		Details struct {
			Details struct {
				Reason string `json:"reason"`
			} `json:"details"`
		} `json:"details"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &refusal), body)
	return refusal.Code, refusal.Details.Details.Reason
}

// TestCoverCheck closes ADR 094's escalation paths 2 to 5 end to end: a write
// that can take over or lock out a user, or a membership that confers a
// project role, needs the caller to hold at least what the target holds or
// would gain. Customer accounts live in the platform project and own customer
// projects through their teams; an admin of the platform project is not an
// operator and holds none of those projects.
func TestCoverCheck(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	customer, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)

	ownerID := platformMember(t, platform.ID)
	owningTeam := createLastOwnerTeam(t, platform.ID, ownerID)
	cleanupPlatformTeam(t, platform.ID, owningTeam.ID)
	harness.SeedOwningTeam(t, customer.ID, owningTeam.ID)

	adminID := platformUser(t)
	harness.SeedProjectAdmin(t, platform.ID, adminID)
	platformAdmin := platformSessionCookie(t, adminID)

	operatorID := platformUser(t)
	grantPlatformOperator(t, operatorID)
	operator := platformSessionCookie(t, operatorID)

	owner := platformSessionCookie(t, ownerID)

	t.Run("an admin of the platform project does not delete a customer's account", func(t *testing.T) {
		status, body := consoleCall(t, platformAdmin, http.MethodDelete, "/projects/"+platform.ID+"/users/"+ownerID, "")
		code, reason := coverRefusal(t, status, body)
		assert.Equal(t, "user.permission_denied", code)
		assert.Equal(t, domain.AuthzRefusalTargetHoldsMore, reason)
		assert.NotContains(t, body, customer.ID, "the refusal does not say what the target holds")

		got, err := harness.EnsureServiceDB(t).Statements().UserExists(t.Context(), platform.ID, ownerID)
		require.NoError(t, err)
		assert.True(t, got, "the refused delete left the account")
	})

	t.Run("an admin of the platform project does not change a customer's identifier", func(t *testing.T) {
		status, body := consoleCall(t, platformAdmin, http.MethodPatch, "/projects/"+platform.ID+"/users/"+ownerID,
			`{"attributes":{"email":"taken-over-`+helpers.RandString(6)+`@example.com"}}`)
		code, reason := coverRefusal(t, status, body)
		assert.Equal(t, "user.permission_denied", code)
		assert.Equal(t, domain.AuthzRefusalTargetHoldsMore, reason)
	})

	t.Run("an editor of the platform project changes no identifier at all", func(t *testing.T) {
		editorID := platformUser(t)
		harness.SeedProjectEditor(t, platform.ID, editorID)
		editor := platformSessionCookie(t, editorID)
		plainID := platformUser(t)

		status, body := consoleCall(t, editor, http.MethodPatch, "/projects/"+platform.ID+"/users/"+plainID,
			`{"attributes":{"email":"renamed-`+helpers.RandString(6)+`@example.com"}}`)
		assert.Equal(t, http.StatusForbidden, status, "an identifier change asks admin: %s", body)

		status, body = consoleCall(t, editor, http.MethodPatch, "/projects/"+platform.ID+"/users/"+plainID, `{"dry_run":true,"attributes":{"email":"renamed@example.com"}}`)
		assert.Equal(t, http.StatusForbidden, status, "a dry run answers what the write would: %s", body)
	})

	t.Run("an admin changes the identifier of a user who holds nothing elsewhere", func(t *testing.T) {
		plainID := platformUser(t)
		status, body := consoleCall(t, platformAdmin, http.MethodPatch, "/projects/"+platform.ID+"/users/"+plainID,
			`{"attributes":{"email":"renamed-`+helpers.RandString(6)+`@example.com"}}`)
		assert.Equal(t, http.StatusOK, status, body)
	})

	t.Run("an admin of the platform project does not add to a customer's owning team", func(t *testing.T) {
		status, body := consoleCall(t, platformAdmin, http.MethodPost, "/projects/"+platform.ID+"/teams/"+owningTeam.ID+"/memberships",
			`{"user_id":"`+platformUser(t)+`"}`)
		code, reason := coverRefusal(t, status, body)
		assert.Equal(t, "team.permission_denied", code)
		assert.Equal(t, domain.AuthzRefusalOwningTeamMembersOnly, reason)
	})

	t.Run("an admin of the platform project does not create a user into a customer's owning team", func(t *testing.T) {
		status, body := consoleCall(t, platformAdmin, http.MethodPost, "/projects/"+platform.ID+"/users?team_id="+owningTeam.ID,
			`{"schema":"`+defaultSchemaURL()+`","attributes":{"email":"smuggled-`+helpers.RandString(6)+`@example.com"}}`)
		code, reason := coverRefusal(t, status, body)
		assert.Equal(t, "user.permission_denied", code)
		assert.Equal(t, domain.AuthzRefusalOwningTeamMembersOnly, reason)
	})

	// The cover check counts teams of the platform project only, so it must
	// hold that a user of another project never joins one: the team_id of a
	// create names a team of the user's own project.
	t.Run("an admin of another project does not create a user into a platform team", func(t *testing.T) {
		outsiderID := platformUser(t)
		harness.SeedProjectAdmin(t, customer.ID, outsiderID)
		outsider := platformSessionCookie(t, outsiderID)

		status, body := consoleCall(t, outsider, http.MethodPost, "/projects/"+customer.ID+"/users?team_id="+owningTeam.ID,
			`{"schema":"`+defaultSchemaURL()+`","attributes":{"email":"smuggled-`+helpers.RandString(6)+`@example.com"}}`)
		require.Equal(t, http.StatusBadRequest, status, body)
		assert.Contains(t, body, `"code":"user.invalid"`)
	})

	t.Run("a member of the owning team adds a co-owner", func(t *testing.T) {
		coOwnerID := platformUser(t)
		status, body := consoleCall(t, owner, http.MethodPost, "/projects/"+platform.ID+"/teams/"+owningTeam.ID+"/memberships", `{"user_id":"`+coOwnerID+`"}`)
		assert.Equal(t, http.StatusCreated, status, body)
	})

	t.Run("an admin of the platform project does not remove a customer's co-owner, a member does", func(t *testing.T) {
		coOwnerID := platformUser(t)
		status, body := consoleCall(t, owner, http.MethodPost, "/projects/"+platform.ID+"/teams/"+owningTeam.ID+"/memberships", `{"user_id":"`+coOwnerID+`"}`)
		require.Equal(t, http.StatusCreated, status, body)

		status, body = consoleCall(t, platformAdmin, http.MethodDelete, "/projects/"+platform.ID+"/teams/"+owningTeam.ID+"/memberships/"+coOwnerID, "")
		code, reason := coverRefusal(t, status, body)
		assert.Equal(t, "team.permission_denied", code)
		assert.Equal(t, domain.AuthzRefusalOwningTeamMembersOnly, reason, "removing a co-owner locks them out of the customer's projects")

		status, body = consoleCall(t, owner, http.MethodDelete, "/projects/"+platform.ID+"/teams/"+owningTeam.ID+"/memberships/"+coOwnerID, "")
		assert.Equal(t, http.StatusNoContent, status, body)
	})

	t.Run("an operator adds to an owning team and deletes a customer's account", func(t *testing.T) {
		status, body := consoleCall(t, operator, http.MethodPost, "/projects/"+platform.ID+"/teams/"+owningTeam.ID+"/memberships", `{"user_id":"`+platformUser(t)+`"}`)
		assert.Equal(t, http.StatusCreated, status, body)

		otherOwnerID := platformMember(t, platform.ID)
		otherTeam := createLastOwnerTeam(t, platform.ID, otherOwnerID, platformUser(t))
		cleanupPlatformTeam(t, platform.ID, otherTeam.ID)
		other, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		harness.SeedOwningTeam(t, other.ID, otherTeam.ID)
		status, body = consoleCall(t, operator, http.MethodDelete, "/projects/"+platform.ID+"/users/"+otherOwnerID, "")
		assert.Equal(t, http.StatusNoContent, status, body)
	})

	// Until #1261 brings ADR 054 §8's recovery path, an owning team left with
	// no active member takes one from an operator alone. platform.operators
	// names one on any deployment that has owning teams, since both need its
	// platform project.
	t.Run("an owning team with no active member takes a member from an operator only", func(t *testing.T) {
		ownerless := createLastOwnerTeam(t, platform.ID)
		cleanupPlatformTeam(t, platform.ID, ownerless.ID)
		owned, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		harness.SeedOwningTeam(t, owned.ID, ownerless.ID)

		status, body := consoleCall(t, platformAdmin, http.MethodPost, "/projects/"+platform.ID+"/teams/"+ownerless.ID+"/memberships", `{"user_id":"`+platformUser(t)+`"}`)
		_, reason := coverRefusal(t, status, body)
		assert.Equal(t, domain.AuthzRefusalOwningTeamMembersOnly, reason)

		status, body = consoleCall(t, operator, http.MethodPost, "/projects/"+platform.ID+"/teams/"+ownerless.ID+"/memberships", `{"user_id":"`+platformUser(t)+`"}`)
		assert.Equal(t, http.StatusCreated, status, body)
	})

	t.Run("an operator's account is an operator's to touch", func(t *testing.T) {
		status, body := consoleCall(t, platformAdmin, http.MethodDelete, "/projects/"+platform.ID+"/users/"+operatorID, "")
		_, reason := coverRefusal(t, status, body)
		assert.Equal(t, domain.AuthzRefusalTargetHoldsMore, reason, "the target's operator is a role the caller must hold")
	})
}

// TestCredentialTierCoversTheTarget closes escalation path 2 for a project
// secret of the platform project, where a deployment pins a project that
// mints one: it sets the password of a platform user who holds nothing
// elsewhere, and not of one who holds a role on a project the secret does not
// administer. A user of any other project is its own project's
// (TestCoverCheckLeavesAProjectItsOwnUsers).
func TestCredentialTierCoversTheTarget(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, platform)
	elsewhere, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)

	setPassword := func(t *testing.T, userID string) api.SetUserPasswordRes {
		t.Helper()
		resp, err := client.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: "a long enough password 1!"},
			api.SetUserPasswordParams{UserID: api.UserID(userID)})
		require.NoError(t, err)
		return resp
	}

	// What this pins for the plain user is that the cover check let the
	// write by, whatever the password policy then answers.
	if answered, ok := setPassword(t, platformUser(t)).(*api.SetUserPasswordErrorResponseStatusCode); ok {
		assert.NotEqual(t, http.StatusForbidden, answered.StatusCode, helpers.MustMarshal(t, answered))
	}

	grantee := platformUser(t)
	harness.SeedProjectViewer(t, elsewhere.ID, grantee)
	resp := setPassword(t, grantee)
	denied, ok := resp.(*api.SetUserPasswordErrorResponseStatusCode)
	require.True(t, ok, helpers.MustMarshal(t, resp))
	code, reason := coverRefusal(t, denied.StatusCode, string(helpers.MustMarshal(t, denied.Response)))
	assert.Equal(t, "user.permission_denied", code)
	assert.Equal(t, domain.AuthzRefusalTargetHoldsMore, reason)
}

// TestCoverCheckCountsAnInactiveTargetAsAdmin holds ADR 094 §4's rule for a
// project the target is listed on but holds no role on now: a deactivated
// user keeps their direct grants, which come back when they are reactivated,
// so the project counts as admin, and a caller who holds less there is
// refused.
func TestCoverCheckCountsAnInactiveTargetAsAdmin(t *testing.T) {
	t.Parallel()
	platform := harness.EnsurePlatformProject(t)
	customer, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)

	adminID := platformUser(t)
	harness.SeedProjectAdmin(t, platform.ID, adminID)
	harness.SeedProjectViewer(t, customer.ID, adminID)
	admin := platformSessionCookie(t, adminID)

	inactiveID, lifecycleTeamID := harness.CreateUserOwnedByTeam(t, platform.ID)
	t.Cleanup(func() {
		_ = harness.EnsureServiceDB(t).Statements().DeleteUserByID(context.Background(), platform.ID, inactiveID)
	})
	harness.SeedProjectAdmin(t, customer.ID, inactiveID)
	// Deactivating the team that owns the user's lifecycle deactivates the
	// user (ADR 024); the admin grant on the customer's project stays.
	_, err = harness.EnsureServiceDB(t).Statements().DeactivateTeam(t.Context(), platform.ID, lifecycleTeamID)
	require.NoError(t, err)

	status, body := consoleCall(t, admin, http.MethodPatch, "/projects/"+platform.ID+"/users/"+inactiveID,
		`{"attributes":{"email":"inactive-`+helpers.RandString(6)+`@example.com"}}`)
	_, reason := coverRefusal(t, status, body)
	assert.Equal(t, domain.AuthzRefusalTargetHoldsMore, reason, "a viewer does not re-identify a user who comes back as admin")

	status, body = consoleCall(t, admin, http.MethodDelete, "/projects/"+platform.ID+"/users/"+inactiveID, "")
	_, reason = coverRefusal(t, status, body)
	assert.Equal(t, domain.AuthzRefusalTargetHoldsMore, reason, "nor delete them")
}
