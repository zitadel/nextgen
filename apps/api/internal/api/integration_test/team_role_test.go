//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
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
	params := func(userID string) api.SetPlatformTeamRoleParams {
		return api.SetPlatformTeamRoleParams{TeamID: api.TeamID(team.ID), UserID: api.UserID(userID)}
	}
	set := func(t *testing.T, client *helpers.ApiClient, userID string, role api.TeamRoleName) api.SetPlatformTeamRoleRes {
		t.Helper()
		resp, err := client.SetPlatformTeamRole(t.Context(), &api.SetTeamRoleRequest{Role: role}, params(userID))
		require.NoError(t, err)
		return resp
	}
	get := func(t *testing.T, client *helpers.ApiClient, userID string) api.GetPlatformTeamRoleRes {
		t.Helper()
		resp, err := client.GetPlatformTeamRole(t.Context(), api.GetPlatformTeamRoleParams{TeamID: api.TeamID(team.ID), UserID: api.UserID(userID)})
		require.NoError(t, err)
		return resp
	}
	remove := func(t *testing.T, client *helpers.ApiClient, userID string) api.DeletePlatformTeamRoleRes {
		t.Helper()
		resp, err := client.DeletePlatformTeamRole(t.Context(), api.DeletePlatformTeamRoleParams{TeamID: api.TeamID(team.ID), UserID: api.UserID(userID)})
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
		assert.Contains(t, string(helpers.MustMarshal(t, get(t, admin, memberID))), "team.member_not_found",
			"no member reads apart from a member who holds no role")
		assert.Contains(t, string(helpers.MustMarshal(t, get(t, admin, "user_"+helpers.RandString(8)))), "team.member_not_found")
	})

	addTeamMember(t, admin, f.platform.ID, team.ID, memberID)
	assert.False(t, readsProject(t), "membership alone gives nothing")
	assert.Contains(t, string(helpers.MustMarshal(t, get(t, admin, memberID))), "team.role_not_found")

	t.Run("a member who holds no role reads the roles of the team they read", func(t *testing.T) {
		resp, err := member.GetTeam(t.Context(), api.GetTeamParams{ProjectID: api.ProjectID(f.platform.ID), TeamID: api.TeamID(team.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.TeamResponse{}, resp, string(helpers.MustMarshal(t, resp)))

		read, ok := get(t, member, adminID).(*api.TeamRole)
		require.True(t, ok, string(helpers.MustMarshal(t, get(t, member, adminID))))
		assert.Equal(t, api.TeamRoleNameAdmin, read.Role)
		assert.Contains(t, string(helpers.MustMarshal(t, get(t, member, memberID))), "team.role_not_found")
	})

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
		assert.IsType(t, &api.SetPlatformTeamRoleForbidden{}, resp, string(helpers.MustMarshal(t, resp)))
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
		assert.IsType(t, &api.DeletePlatformTeamRoleNoContent{}, remove(t, member, adminID))
		assert.IsType(t, &api.DeletePlatformTeamRoleNoContent{}, remove(t, member, adminID), "taking no role away is a no-op")
		assert.Contains(t, string(helpers.MustMarshal(t, get(t, member, adminID))), "team.role_not_found")
	})

	t.Run("the platform path serves the same operation", func(t *testing.T) {
		status, body := consoleCall(t, platformSessionCookie(t, memberID), "PUT", "/platform/teams/"+team.ID+"/memberships/"+adminID+"/role", `{"role":"viewer"}`)
		assert.Equal(t, 200, status, body)
		assert.Contains(t, body, `"role":"viewer"`)
	})
}

// TestTeamRoleIsThePlatforms pins that team roles are the platform's (ADR 099
// §1): a team of a customer project is one of that project's tenants, so the
// platform's role path does not find it, even for a platform admin, and no
// project path serves team roles.
func TestTeamRoleIsThePlatforms(t *testing.T) {
	t.Parallel()
	f := newLastOwnerFixture(t)
	userID, teamID := harness.CreateUserOwnedByTeam(t, f.customer.ID)
	adminID := platformMember(t, f.platform.ID)
	grantPlatformAdmin(t, adminID)
	cookie := platformSessionCookie(t, adminID)

	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		body := ""
		if method == http.MethodPut {
			body = `{"role":"viewer"}`
		}
		status, answer := consoleCall(t, cookie, method, "/platform/teams/"+teamID+"/memberships/"+userID+"/role", body)
		assert.Equal(t, http.StatusNotFound, status, "%s on the platform: %s", method, answer)
		assert.Contains(t, answer, domain.ErrTeamNotFound().Code, "%s on the platform", method)

		status, answer = consoleCall(t, cookie, method, "/projects/"+f.customer.ID+"/teams/"+teamID+"/memberships/"+userID+"/role", body)
		assert.Equal(t, http.StatusNotFound, status, "%s on the customer's project: %s", method, answer)
	}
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
	set := func(t *testing.T, client *helpers.ApiClient, teamID, userID string, role api.TeamRoleName) api.SetPlatformTeamRoleRes {
		t.Helper()
		resp, err := client.SetPlatformTeamRole(t.Context(), &api.SetTeamRoleRequest{Role: role},
			api.SetPlatformTeamRoleParams{TeamID: api.TeamID(teamID), UserID: api.UserID(userID)})
		require.NoError(t, err)
		return resp
	}
	rolesIn := func(t *testing.T, projectID, teamID, userID string) []string {
		t.Helper()
		held, err := stmts.ListAuthzAssignments(t.Context(), projectID, domain.AuthzPrincipalTypeUser, userID, false)
		require.NoError(t, err)
		var roles []string
		for _, a := range held {
			if a.RevokedAt == nil && a.ObjectType == "team" && a.ScopeTeamID != nil && *a.ScopeTeamID == teamID {
				roles = append(roles, a.Relation)
			}
		}
		return roles
	}
	rolesOn := func(t *testing.T, teamID, userID string) []string {
		t.Helper()
		return rolesIn(t, f.platform.ID, teamID, userID)
	}

	t.Run("an admin of another team gives no role", func(t *testing.T) {
		t.Parallel()
		team, _, admin := newTeam(t)
		_, _, otherAdmin := newTeam(t)
		memberID := platformMember(t, f.platform.ID)
		addTeamMember(t, admin, f.platform.ID, team.ID, memberID)
		resp := set(t, otherAdmin, team.ID, memberID, api.TeamRoleNameAdmin)
		assert.IsType(t, &api.SetPlatformTeamRoleNotFound{}, resp, "a team the caller cannot read answers as an unknown one: %s", string(helpers.MustMarshal(t, resp)))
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
		assert.IsType(t, &api.SetPlatformTeamRoleForbidden{}, resp, string(helpers.MustMarshal(t, resp)))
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

	t.Run("a team that holds no project keeps its last admin", func(t *testing.T) {
		t.Parallel()
		team, adminID, admin := newTeam(t)
		memberID := platformMember(t, f.platform.ID)
		addTeamMember(t, admin, f.platform.ID, team.ID, memberID)

		resp := set(t, admin, team.ID, adminID, api.TeamRoleNameEditor)
		assert.Contains(t, string(helpers.MustMarshal(t, resp)), "team.last_admin")
		taken, err := admin.DeletePlatformTeamRole(t.Context(), api.DeletePlatformTeamRoleParams{TeamID: api.TeamID(team.ID), UserID: api.UserID(adminID)})
		require.NoError(t, err)
		assert.Contains(t, string(helpers.MustMarshal(t, taken)), "team.last_admin")
		left, err := admin.DeleteTeamMembership(t.Context(), api.DeleteTeamMembershipParams{ProjectID: api.ProjectID(f.platform.ID), TeamID: api.TeamID(team.ID), UserID: api.UserID(adminID)})
		require.NoError(t, err)
		assert.Contains(t, string(helpers.MustMarshal(t, left)), "team.last_admin")
		assert.Equal(t, []string{domain.ProjectRoleAdmin}, rolesOn(t, team.ID, adminID))

		removeTeamMember(t, admin, f.platform.ID, team.ID, memberID)
		removeTeamMember(t, admin, f.platform.ID, team.ID, adminID)
		assert.Empty(t, rolesOn(t, team.ID, adminID), "the last member may leave")
	})

	t.Run("two admins taking each other's admin leave one", func(t *testing.T) {
		t.Parallel()
		team, adminID, admin := newTeam(t)
		otherID := platformMember(t, f.platform.ID)
		addTeamMember(t, admin, f.platform.ID, team.ID, otherID)
		_, ok := set(t, admin, team.ID, otherID, api.TeamRoleNameAdmin).(*api.TeamRole)
		require.True(t, ok)
		other := sessionClient(t, otherID)

		answers := make([]api.SetPlatformTeamRoleRes, 2)
		var wg sync.WaitGroup
		wg.Go(func() { answers[0] = set(t, admin, team.ID, otherID, api.TeamRoleNameEditor) })
		wg.Go(func() { answers[1] = set(t, other, team.ID, adminID, api.TeamRoleNameEditor) })
		wg.Wait()

		admins := 0
		for _, userID := range []string{adminID, otherID} {
			if slices.Contains(rolesOn(t, team.ID, userID), domain.ProjectRoleAdmin) {
				admins++
			}
		}
		assert.Equal(t, 1, admins, "%s / %s", helpers.MustMarshal(t, answers[0]), helpers.MustMarshal(t, answers[1]))
	})

	t.Run("concurrent changes leave one role", func(t *testing.T) {
		t.Parallel()
		team, _, admin := newTeam(t)
		memberID := platformMember(t, f.platform.ID)
		addTeamMember(t, admin, f.platform.ID, team.ID, memberID)
		roles := []api.TeamRoleName{api.TeamRoleNameViewer, api.TeamRoleNameEditor, api.TeamRoleNameViewer, api.TeamRoleNameEditor, api.TeamRoleNameViewer, api.TeamRoleNameViewer}
		answers := make([]api.SetPlatformTeamRoleRes, len(roles))
		var wg sync.WaitGroup
		for i, role := range roles {
			wg.Go(func() {
				resp, err := admin.SetPlatformTeamRole(t.Context(), &api.SetTeamRoleRequest{Role: role},
					api.SetPlatformTeamRoleParams{TeamID: api.TeamID(team.ID), UserID: api.UserID(memberID)})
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

	t.Run("the only member keeps admin on the team", func(t *testing.T) {
		t.Parallel()
		team, adminID, admin := newTeam(t)

		taken, err := admin.DeletePlatformTeamRole(t.Context(), api.DeletePlatformTeamRoleParams{TeamID: api.TeamID(team.ID), UserID: api.UserID(adminID)})
		require.NoError(t, err)
		assert.Contains(t, string(helpers.MustMarshal(t, taken)), "team.last_admin")
		assert.Equal(t, []string{domain.ProjectRoleAdmin}, rolesOn(t, team.ID, adminID))
	})

	t.Run("two admins removing each other leave one", func(t *testing.T) {
		t.Parallel()
		team, adminID, admin := newTeam(t)
		otherID := platformMember(t, f.platform.ID)
		addTeamMember(t, admin, f.platform.ID, team.ID, otherID)
		_, ok := set(t, admin, team.ID, otherID, api.TeamRoleNameAdmin).(*api.TeamRole)
		require.True(t, ok)
		stayID := platformMember(t, f.platform.ID)
		addTeamMember(t, admin, f.platform.ID, team.ID, stayID)
		other := sessionClient(t, otherID)

		answers := make([]api.DeleteTeamMembershipRes, 2)
		var wg sync.WaitGroup
		remove := func(i int, client *helpers.ApiClient, userID string) {
			resp, err := client.DeleteTeamMembership(t.Context(), api.DeleteTeamMembershipParams{ProjectID: api.ProjectID(f.platform.ID), TeamID: api.TeamID(team.ID), UserID: api.UserID(userID)})
			assert.NoError(t, err)
			answers[i] = resp
		}
		wg.Go(func() { remove(0, admin, otherID) })
		wg.Go(func() { remove(1, other, adminID) })
		wg.Wait()

		admins := 0
		for _, userID := range []string{adminID, otherID} {
			if slices.Contains(rolesOn(t, team.ID, userID), domain.ProjectRoleAdmin) {
				admins++
			}
		}
		assert.Equal(t, 1, admins, "%s / %s", helpers.MustMarshal(t, answers[0]), helpers.MustMarshal(t, answers[1]))
	})

	// Deactivating a team deactivates the users whose lifecycle it owns and
	// ends their memberships elsewhere: when that takes another team's last
	// admin while its other members stay, it is refused as removing or
	// deleting that admin is, and nothing changes.
	t.Run("deactivating the team that owns the last admin is refused while members stay", func(t *testing.T) {
		t.Parallel()
		project := f.customer.ID
		adminID, ownerTeamID := harness.CreateUserOwnedByTeam(t, project)
		team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: project, Name: helpers.TeamName()})
		require.NoError(t, err)
		join := func(userID string) {
			t.Helper()
			require.NoError(t, stmts.CreateTeamMembership(t.Context(), &domain.TeamMembership{
				ProjectID: project, TeamID: team.ID, UserID: userID, Status: domain.MembershipStatusActive,
			}))
		}
		join(adminID)
		harness.SeedTeamRole(t, project, team.ID, adminID, domain.ProjectRoleAdmin)
		memberID := harness.CreateUserWithTeam(t, project)
		join(memberID)
		deactivate := func(t *testing.T) api.DeactivateTeamRes {
			t.Helper()
			resp, err := f.customerClient.DeactivateTeam(t.Context(), api.DeactivateTeamParams{ProjectID: api.ProjectID(project), TeamID: api.TeamID(ownerTeamID)})
			require.NoError(t, err)
			return resp
		}

		resp := deactivate(t)
		require.IsType(t, &api.DeactivateTeamConflict{}, resp, helpers.MustMarshal(t, resp))
		assert.Contains(t, string(helpers.MustMarshal(t, resp)), "team.last_admin")
		owner, err := stmts.GetTeam(t.Context(), database.And(
			database.Equal(database.Col(domain.TeamFieldProjectID), project),
			database.Equal(database.Col(domain.TeamFieldID), ownerTeamID),
		))
		require.NoError(t, err)
		assert.Equal(t, domain.TeamStatusActive, owner.Status, "the refused deactivation changes nothing")
		membership, err := stmts.GetTeamMembership(t.Context(), project, team.ID, adminID)
		require.NoError(t, err)
		assert.Equal(t, domain.MembershipStatusActive, membership.Status)
		assert.Equal(t, []string{domain.ProjectRoleAdmin}, rolesIn(t, project, team.ID, adminID))

		t.Run("another admin lets it through", func(t *testing.T) {
			harness.SeedTeamRole(t, project, team.ID, memberID, domain.ProjectRoleAdmin)
			resp := deactivate(t)
			require.IsType(t, &api.DeactivateTeamNoContent{}, resp, helpers.MustMarshal(t, resp))
			membership, err := stmts.GetTeamMembership(t.Context(), project, team.ID, adminID)
			require.NoError(t, err)
			assert.Equal(t, domain.MembershipStatusRemoved, membership.Status, "the owned admin left the team")
		})
	})

	t.Run("deactivating the team that owns a team's only member leaves that team to go", func(t *testing.T) {
		t.Parallel()
		project := f.customer.ID
		adminID, ownerTeamID := harness.CreateUserOwnedByTeam(t, project)
		team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: project, Name: helpers.TeamName()})
		require.NoError(t, err)
		require.NoError(t, stmts.CreateTeamMembership(t.Context(), &domain.TeamMembership{
			ProjectID: project, TeamID: team.ID, UserID: adminID, Status: domain.MembershipStatusActive,
		}))
		harness.SeedTeamRole(t, project, team.ID, adminID, domain.ProjectRoleAdmin)

		resp, err := f.customerClient.DeactivateTeam(t.Context(), api.DeactivateTeamParams{ProjectID: api.ProjectID(project), TeamID: api.TeamID(ownerTeamID)})
		require.NoError(t, err)
		require.IsType(t, &api.DeactivateTeamNoContent{}, resp, helpers.MustMarshal(t, resp))
	})

	t.Run("deleting the last admin is refused while members stay", func(t *testing.T) {
		t.Parallel()
		team, adminID, admin := newTeam(t)
		memberID := platformMember(t, f.platform.ID)
		addTeamMember(t, admin, f.platform.ID, team.ID, memberID)

		resp, err := f.operatorClient.DeleteUser(t.Context(), api.DeleteUserParams{ProjectID: api.ProjectID(f.platform.ID), UserID: api.UserID(adminID)})
		require.NoError(t, err)
		require.IsType(t, &api.DeleteUserConflict{}, resp, helpers.MustMarshal(t, resp))
		assert.Contains(t, string(helpers.MustMarshal(t, resp)), "team.last_admin")
		assert.Equal(t, []string{domain.ProjectRoleAdmin}, rolesOn(t, team.ID, adminID))

		removeTeamMember(t, admin, f.platform.ID, team.ID, memberID)
		resp, err = f.operatorClient.DeleteUser(t.Context(), api.DeleteUserParams{ProjectID: api.ProjectID(f.platform.ID), UserID: api.UserID(adminID)})
		require.NoError(t, err)
		require.IsType(t, &api.DeleteUserNoContent{}, resp, helpers.MustMarshal(t, resp))
	})
}
