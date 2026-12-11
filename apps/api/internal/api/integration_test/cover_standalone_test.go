//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	api "go.zitadel.com/zitadel/v5/api"
)

var (
	standaloneOnce sync.Once
	standalone     helpers.Harness
)

// standaloneHarness is a deployment without a platform project, as a server
// runs with platform.project_id and platform.bootstrap_project unset: any
// project's secret may grant a role to a user of any other project (ADR 053).
// It shares the package's database.
func standaloneHarness(t *testing.T) *helpers.Harness {
	t.Helper()
	standaloneOnce.Do(func() {
		standalone = helpers.Harness{DB: harness.DB, NoPlatformProject: true}
	})
	return &standalone
}

// TestCoverCheckLeavesAProjectItsOwnUsers holds that nothing a party outside a
// project does stops the project's secret from deleting, resetting or
// re-identifying a user homed there. A project that grants a role to another
// project's user trusts that project with the user's identity, as it already
// does with the user's status (ADR 053 §4); the cover check counts what the
// user holds elsewhere only for a user of the platform project (ADR 094 §4).
func TestCoverCheckLeavesAProjectItsOwnUsers(t *testing.T) {
	t.Parallel()
	h := standaloneHarness(t)
	projects := h.EnsureProjectService(t)
	home, err := projects.Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	outsider, err := projects.Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)

	clientOf := func(project *domain.Project) *helpers.ApiClient {
		client, err := helpers.NewApiClient(h.EnsureTestServer(t).URL)
		require.NoError(t, err)
		h.SetProjectSecretOnApiClient(t, client, project)
		return client
	}
	homeClient, outsiderClient := clientOf(home), clientOf(outsider)

	userID := h.CreateUserWithTeam(t, home.ID)
	granted, err := outsiderClient.CreateRoleAssignment(t.Context(), userIDRoleAssignment(userID, api.CreateRoleAssignmentRequestRoleAdmin),
		api.CreateRoleAssignmentParams{ProjectID: api.ProjectID(outsider.ID)})
	require.NoError(t, err)
	_, ok := granted.(*api.RoleAssignment)
	require.True(t, ok, "the outsider grants its own project's admin to the home project's user: %s", helpers.MustMarshal(t, granted))

	patch := &api.PatchUserRequest{}
	require.NoError(t, patch.UnmarshalJSON([]byte(helpers.MustMarshal(t, map[string]any{
		"attributes": map[string]any{"email": "re-identified-" + helpers.RandString(6) + "@example.com"},
	}))))
	patched, err := homeClient.UpdateUser(t.Context(), patch, api.UpdateUserParams{ProjectID: api.ProjectID(outsider.ID), UserID: api.UserID(userID)})
	require.NoError(t, err)
	_, ok = patched.(*api.User)
	assert.True(t, ok, "the home project re-identifies its user: %s", helpers.MustMarshal(t, patched))

	set, err := homeClient.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: "a long enough password 1!"},
		api.SetUserPasswordParams{ProjectID: api.ProjectID(outsider.ID), UserID: api.UserID(userID)})
	require.NoError(t, err)
	if _, forbidden := set.(*api.SetUserPasswordForbidden); forbidden {
		// The project has no deployment, so the password policy is not
		// found: what this pins is that no permission check refused it.
		assert.Fail(t, "the home project resets its user's password", helpers.MustMarshal(t, set))
	}

	deleted, err := homeClient.DeleteUser(t.Context(), api.DeleteUserParams{ProjectID: api.ProjectID(outsider.ID), UserID: api.UserID(userID)})
	require.NoError(t, err)
	_, ok = deleted.(*api.DeleteUserNoContent)
	assert.True(t, ok, "the home project deletes its user: %s", helpers.MustMarshal(t, deleted))
}
