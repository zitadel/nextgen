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

// A team admin gives a member of their team a role on it, which holds on the
// team's projects, and takes it away again; the team's last admin keeps
// admin until another member holds it (ADR 099 §1, §2).
func TestTeamRole(t *testing.T) {
	t.Parallel()
	f := newLastOwnerFixture(t)
	adminID := platformMember(t, f.platform.ID)
	team := createLastOwnerTeam(t, f.platform.ID, adminID)
	cleanupPlatformTeam(t, f.platform.ID, team.ID)
	harness.SeedOwningTeam(t, f.customer.ID, team.ID)

	sessionClient := func(t *testing.T, userID string) *helpers.ApiClient {
		t.Helper()
		client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		client.SetSessionToken(platformSessionCookie(t, userID).Value)
		return client
	}
	admin := sessionClient(t, adminID)
	addTeamMember(t, admin, f.platform.ID, team.ID, adminID)
	params := func(userID string) api.SetTeamRoleParams {
		return api.SetTeamRoleParams{ProjectID: api.ProjectID(f.platform.ID), TeamID: api.TeamID(team.ID), UserID: api.UserID(userID)}
	}
	set := func(t *testing.T, client *helpers.ApiClient, userID string, role api.TeamRoleName) api.SetTeamRoleRes {
		t.Helper()
		resp, err := client.SetTeamRole(t.Context(), &api.SetTeamRoleRequest{Role: role}, params(userID))
		require.NoError(t, err)
		return resp
	}
	get := func(t *testing.T, client *helpers.ApiClient, userID string) api.GetTeamRoleRes {
		t.Helper()
		resp, err := client.GetTeamRole(t.Context(), api.GetTeamRoleParams{ProjectID: api.ProjectID(f.platform.ID), TeamID: api.TeamID(team.ID), UserID: api.UserID(userID)})
		require.NoError(t, err)
		return resp
	}
	remove := func(t *testing.T, client *helpers.ApiClient, userID string) api.DeleteTeamRoleRes {
		t.Helper()
		resp, err := client.DeleteTeamRole(t.Context(), api.DeleteTeamRoleParams{ProjectID: api.ProjectID(f.platform.ID), TeamID: api.TeamID(team.ID), UserID: api.UserID(userID)})
		require.NoError(t, err)
		return resp
	}

	memberID := platformMember(t, f.platform.ID)
	member := sessionClient(t, memberID)
	readsProject := func(t *testing.T) bool {
		t.Helper()
		resp, err := member.GetProject(t.Context(), api.GetProjectParams{ProjectID: api.ProjectID(f.customer.ID)})
		require.NoError(t, err)
		_, ok := resp.(*api.ProjectDetailResponse)
		return ok
	}

	t.Run("a user who is not a member is given no role", func(t *testing.T) {
		resp := set(t, admin, memberID, api.TeamRoleNameViewer)
		assert.Contains(t, string(helpers.MustMarshal(t, resp)), "team.member_not_found")
	})

	addTeamMember(t, admin, f.platform.ID, team.ID, memberID)
	assert.False(t, readsProject(t), "membership alone gives nothing")
	assert.Contains(t, string(helpers.MustMarshal(t, get(t, admin, memberID))), "team.role_not_found")

	t.Run("the admin gives a member a role, which holds on the team's projects", func(t *testing.T) {
		given, ok := set(t, admin, memberID, api.TeamRoleNameViewer).(*api.TeamRole)
		require.True(t, ok)
		assert.Equal(t, api.TeamRoleNameViewer, given.Role)
		assert.Equal(t, team.ID, given.TeamID)
		assert.Equal(t, memberID, given.UserID)
		assert.True(t, readsProject(t))

		again, ok := set(t, admin, memberID, api.TeamRoleNameViewer).(*api.TeamRole)
		require.True(t, ok)
		assert.Equal(t, given.RoleAssignmentID, again.RoleAssignmentID, "setting the role held changes nothing")

		read, ok := get(t, admin, memberID).(*api.TeamRole)
		require.True(t, ok)
		assert.Equal(t, api.TeamRoleNameViewer, read.Role)
	})

	t.Run("a member who is no team admin gives no role", func(t *testing.T) {
		resp := set(t, member, memberID, api.TeamRoleNameAdmin)
		assert.IsType(t, &api.SetTeamRoleForbidden{}, resp, string(helpers.MustMarshal(t, resp)))
	})

	t.Run("the last admin keeps admin until another member holds it", func(t *testing.T) {
		resp := set(t, admin, adminID, api.TeamRoleNameEditor)
		assert.Contains(t, string(helpers.MustMarshal(t, resp)), "proj.last_owner")
		removed := remove(t, admin, adminID)
		assert.Contains(t, string(helpers.MustMarshal(t, removed)), "proj.last_owner")

		promoted, ok := set(t, admin, memberID, api.TeamRoleNameAdmin).(*api.TeamRole)
		require.True(t, ok)
		assert.Equal(t, api.TeamRoleNameAdmin, promoted.Role)

		demoted, ok := set(t, member, adminID, api.TeamRoleNameEditor).(*api.TeamRole)
		require.True(t, ok, "the new admin changes the old one's role")
		assert.Equal(t, api.TeamRoleNameEditor, demoted.Role)
	})

	t.Run("taking the role away leaves the member a member", func(t *testing.T) {
		assert.IsType(t, &api.DeleteTeamRoleNoContent{}, remove(t, member, adminID))
		assert.IsType(t, &api.DeleteTeamRoleNoContent{}, remove(t, member, adminID), "taking no role away is a no-op")
		assert.Contains(t, string(helpers.MustMarshal(t, get(t, member, adminID))), "team.role_not_found")
	})

	t.Run("the platform path serves the same operation", func(t *testing.T) {
		status, body := consoleCall(t, platformSessionCookie(t, memberID), "PUT", "/platform/teams/"+team.ID+"/memberships/"+adminID+"/role", `{"role":"viewer"}`)
		assert.Equal(t, 200, status, body)
		assert.Contains(t, body, `"role":"viewer"`)
	})
}

// Who may change a role, and for whom: only an admin of that team, for an
// active user who is an active member of it, and concurrent changes for one
// member leave them exactly one role.
func TestTeamRoleGuards(t *testing.T) {
	t.Parallel()
	f := newLastOwnerFixture(t)
	stmts := harness.EnsureServiceDB(t).Statements()
	sessionClient := func(t *testing.T, userID string) *helpers.ApiClient {
		t.Helper()
		client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		client.SetSessionToken(platformSessionCookie(t, userID).Value)
		return client
	}
	newTeam := func(t *testing.T) (*domain.Team, string, *helpers.ApiClient) {
		t.Helper()
		adminID := platformMember(t, f.platform.ID)
		team := createLastOwnerTeam(t, f.platform.ID, adminID)
		cleanupPlatformTeam(t, f.platform.ID, team.ID)
		admin := sessionClient(t, adminID)
		addTeamMember(t, admin, f.platform.ID, team.ID, adminID)
		return team, adminID, admin
	}
	set := func(t *testing.T, client *helpers.ApiClient, teamID, userID string, role api.TeamRoleName) api.SetTeamRoleRes {
		t.Helper()
		resp, err := client.SetTeamRole(t.Context(), &api.SetTeamRoleRequest{Role: role},
			api.SetTeamRoleParams{ProjectID: api.ProjectID(f.platform.ID), TeamID: api.TeamID(teamID), UserID: api.UserID(userID)})
		require.NoError(t, err)
		return resp
	}
	rolesOn := func(t *testing.T, teamID, userID string) []string {
		t.Helper()
		held, err := stmts.ListAuthzAssignments(t.Context(), f.platform.ID, domain.AuthzPrincipalTypeUser, userID, false)
		require.NoError(t, err)
		var roles []string
		for _, a := range held {
			if a.RevokedAt == nil && a.ObjectType == "team" && a.ScopeTeamID != nil && *a.ScopeTeamID == teamID {
				roles = append(roles, a.Relation)
			}
		}
		return roles
	}

	t.Run("an admin of another team gives no role", func(t *testing.T) {
		t.Parallel()
		team, _, admin := newTeam(t)
		_, _, otherAdmin := newTeam(t)
		memberID := platformMember(t, f.platform.ID)
		addTeamMember(t, admin, f.platform.ID, team.ID, memberID)
		resp := set(t, otherAdmin, team.ID, memberID, api.TeamRoleNameAdmin)
		assert.IsType(t, &api.SetTeamRoleNotFound{}, resp, "a team the caller cannot read answers as an unknown one: %s", string(helpers.MustMarshal(t, resp)))
		assert.Empty(t, rolesOn(t, team.ID, memberID))
	})

	t.Run("an editor does not raise their own role", func(t *testing.T) {
		t.Parallel()
		team, _, admin := newTeam(t)
		editorID := platformMember(t, f.platform.ID)
		addTeamMember(t, admin, f.platform.ID, team.ID, editorID)
		_, ok := set(t, admin, team.ID, editorID, api.TeamRoleNameEditor).(*api.TeamRole)
		require.True(t, ok)
		resp := set(t, sessionClient(t, editorID), team.ID, editorID, api.TeamRoleNameAdmin)
		assert.IsType(t, &api.SetTeamRoleForbidden{}, resp, string(helpers.MustMarshal(t, resp)))
		assert.Equal(t, []string{domain.ProjectRoleEditor}, rolesOn(t, team.ID, editorID))
	})

	t.Run("a removed member is given no role", func(t *testing.T) {
		t.Parallel()
		team, _, admin := newTeam(t)
		memberID := platformMember(t, f.platform.ID)
		addTeamMember(t, admin, f.platform.ID, team.ID, memberID)
		removed, err := admin.DeleteTeamMembership(t.Context(), api.DeleteTeamMembershipParams{ProjectID: api.ProjectID(f.platform.ID), TeamID: api.TeamID(team.ID), UserID: api.UserID(memberID)})
		require.NoError(t, err)
		require.IsType(t, &api.DeleteTeamMembershipNoContent{}, removed, string(helpers.MustMarshal(t, removed)))
		resp := set(t, admin, team.ID, memberID, api.TeamRoleNameViewer)
		assert.Contains(t, string(helpers.MustMarshal(t, resp)), "team.member_not_found")
		assert.Empty(t, rolesOn(t, team.ID, memberID))
	})

	t.Run("a user who is not active is given no role", func(t *testing.T) {
		t.Parallel()
		team, _, admin := newTeam(t)
		memberID := platformMember(t, f.platform.ID)
		addTeamMember(t, admin, f.platform.ID, team.ID, memberID)
		require.NoError(t, stmts.DeactivateUser(t.Context(), f.platform.ID, memberID))
		resp := set(t, admin, team.ID, memberID, api.TeamRoleNameViewer)
		assert.Contains(t, string(helpers.MustMarshal(t, resp)), "team.user_not_active")
		assert.Empty(t, rolesOn(t, team.ID, memberID))
	})

	t.Run("concurrent changes leave one role", func(t *testing.T) {
		t.Parallel()
		team, _, admin := newTeam(t)
		memberID := platformMember(t, f.platform.ID)
		addTeamMember(t, admin, f.platform.ID, team.ID, memberID)
		roles := []api.TeamRoleName{api.TeamRoleNameViewer, api.TeamRoleNameEditor, api.TeamRoleNameViewer, api.TeamRoleNameEditor, api.TeamRoleNameViewer, api.TeamRoleNameViewer}
		answers := make([]api.SetTeamRoleRes, len(roles))
		var wg sync.WaitGroup
		for i, role := range roles {
			wg.Go(func() {
				resp, err := admin.SetTeamRole(t.Context(), &api.SetTeamRoleRequest{Role: role},
					api.SetTeamRoleParams{ProjectID: api.ProjectID(f.platform.ID), TeamID: api.TeamID(team.ID), UserID: api.UserID(memberID)})
				assert.NoError(t, err)
				answers[i] = resp
			})
		}
		wg.Wait()
		for i, resp := range answers {
			assert.IsType(t, &api.TeamRole{}, resp, "change %d: %s", i, string(helpers.MustMarshal(t, resp)))
		}
		assert.Len(t, rolesOn(t, team.ID, memberID), 1)
	})
}
