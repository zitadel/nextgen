//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// createPlatformTeam creates a team of the platform project as the person the
// cookie signs in, and deactivates it when the test ends.
func createPlatformTeam(t *testing.T, cookie *http.Cookie) string {
	t.Helper()
	status, body := consoleCall(t, cookie, http.MethodPost, "/platform/teams", `{"name":"`+helpers.TeamName()+`"}`)
	require.Equal(t, http.StatusCreated, status, body)
	var team struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &team), body)
	cleanupPlatformTeam(t, harness.EnsurePlatformProject(t).ID, team.ID)
	return team.ID
}

// seedTeamRole gives a team a role on a project, as a project admin's role
// assignment to the team does.
func seedTeamRole(t *testing.T, projectID, teamID, relation string) {
	t.Helper()
	asgn := &domain.AuthzAssignment{
		ProjectID:     projectID,
		CatalogID:     domain.SystemCatalogID,
		PrincipalType: domain.AuthzPrincipalTypeTeam,
		PrincipalID:   teamID,
		ObjectType:    "project",
		Relation:      relation,
	}
	asgn.ApplyScope(domain.NewProjectAssignmentScope())
	require.NoError(t, harness.EnsureServiceDB(t).Statements().CreateAuthzAssignment(t.Context(), asgn))
}

// memberToken signs userID in to the platform with team.delete: deactivateTeam
// takes a token, not the Console's cookie.
func memberToken(t *testing.T, userID string) string {
	t.Helper()
	platform := harness.EnsurePlatformProject(t)
	return harness.AccessToken(t, harness.CreateActiveSession(t, platform.ID, userID), helpers.APIAudience, "team.delete")
}

// TestPlatformTeamsOfTheirAdmins pins ADR 101's decision that a customer may
// create teams in the platform project: a person signed in to the platform
// creates one without a role there and becomes its first member and its team
// admin, who renames it, changes its members and deactivates it. A member who
// is no team admin reads it and nothing more; anyone else is answered as
// before.
func TestPlatformTeamsOfTheirAdmins(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	creatorID := platformMember(t, platform.ID)
	creator := platformSessionCookie(t, creatorID)
	colleagueID := platformMember(t, platform.ID)
	colleague := platformSessionCookie(t, colleagueID)
	outsiderID := platformMember(t, platform.ID)
	outsider := platformSessionCookie(t, outsiderID)

	teamID := createPlatformTeam(t, creator)
	teamPath := "/platform/teams/" + teamID

	t.Run("the creator is its first member", func(t *testing.T) {
		status, body := consoleCall(t, creator, http.MethodGet, "/platform/users/me/teams", "")
		require.Equal(t, http.StatusOK, status, body)
		assert.Contains(t, body, teamID)
	})

	t.Run("the creator reads and renames it", func(t *testing.T) {
		status, body := consoleCall(t, creator, http.MethodGet, teamPath, "")
		require.Equal(t, http.StatusOK, status, body)
		status, body = consoleCall(t, creator, http.MethodPatch, teamPath, `{"name":"`+helpers.TeamName()+`"}`)
		require.Equal(t, http.StatusOK, status, body)
	})

	t.Run("the creator finds it in the team list, and only theirs", func(t *testing.T) {
		status, body := consoleCall(t, creator, http.MethodPost, "/platform/teams/query", `{}`)
		require.Equal(t, http.StatusOK, status, body)
		assert.Contains(t, body, teamID, "a team's own roles open it in the list as by id (ADR 099 §1)")
		outsiderTeam, err := harness.EnsureServiceDB(t).Statements().GetPersonalTeamMembership(t.Context(), platform.ID, outsiderID)
		require.NoError(t, err)
		assert.NotContains(t, body, outsiderTeam.TeamID)
	})

	t.Run("a team editor changes no member", func(t *testing.T) {
		editorID := platformMember(t, platform.ID)
		status, body := consoleCall(t, creator, http.MethodPost, teamPath+"/memberships", `{"user_id":"`+editorID+`"}`)
		require.Equal(t, http.StatusCreated, status, body)
		harness.SeedTeamRole(t, platform.ID, teamID, editorID, domain.ProjectRoleEditor)
		editor := platformSessionCookie(t, editorID)

		status, body = consoleCall(t, editor, http.MethodPost, teamPath+"/memberships", `{"user_id":"`+platformMember(t, platform.ID)+`"}`)
		assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, body)
		status, body = consoleCall(t, editor, http.MethodDelete, teamPath+"/memberships/"+creatorID, "")
		assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, body)

		status, body = consoleCall(t, creator, http.MethodDelete, teamPath+"/memberships/"+editorID, "")
		require.Equal(t, http.StatusNoContent, status, body)
	})

	t.Run("a personal team's name is the server's", func(t *testing.T) {
		reserved := domain.PersonalTeamNamePrefix + strings.Repeat("ab", 32)
		status, body := consoleCall(t, creator, http.MethodPatch, teamPath, `{"name":"`+reserved+`"}`)
		assert.Equal(t, http.StatusBadRequest, status, body)
		assert.Contains(t, body, "team.name_invalid")
		status, body = consoleCall(t, creator, http.MethodPost, "/platform/teams", `{"name":"`+strings.ToUpper(reserved)+`"}`)
		assert.Equal(t, http.StatusBadRequest, status, body)
		assert.Contains(t, body, "team.name_invalid")
	})

	t.Run("the team admin reaches nothing else of the platform project", func(t *testing.T) {
		status, body := consoleCall(t, creator, http.MethodGet, "/platform/users/"+outsiderID, "")
		assert.NotEqual(t, http.StatusOK, status, body)
		outsiderTeam, err := harness.EnsureServiceDB(t).Statements().GetPersonalTeamMembership(t.Context(), platform.ID, outsiderID)
		require.NoError(t, err)
		status, body = consoleCall(t, creator, http.MethodPatch, "/platform/teams/"+outsiderTeam.TeamID, `{"name":"`+helpers.TeamName()+`"}`)
		assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, body)
		status, body = consoleCall(t, creator, http.MethodPost, "/platform/role_assignments",
			`{"principal_type":"user","principal_id":"`+creatorID+`","role":"admin"}`)
		assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, body)
	})

	t.Run("a person who is no member is answered as for a team that does not exist", func(t *testing.T) {
		missStatus, missBody := consoleCall(t, outsider, http.MethodGet, "/platform/teams/"+unknownLike(teamID), "")
		status, body := consoleCall(t, outsider, http.MethodGet, teamPath, "")
		assert.NotEqual(t, http.StatusOK, status, body)
		assert.Equal(t, missStatus, status, body)
		assert.JSONEq(t, missBody, body)

		status, body = consoleCall(t, outsider, http.MethodPatch, teamPath, `{"name":"`+helpers.TeamName()+`"}`)
		assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, body)
		status, body = consoleCall(t, outsider, http.MethodPost, teamPath+"/memberships", `{"user_id":"`+outsiderID+`"}`)
		assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, body)
		status, body = bearerCall(t, memberToken(t, outsiderID), http.MethodDelete, teamPath, "")
		assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, body)
	})

	t.Run("the team admin adds a colleague, who reads it and changes nothing", func(t *testing.T) {
		status, body := consoleCall(t, creator, http.MethodPost, teamPath+"/memberships", `{"user_id":"`+colleagueID+`"}`)
		require.Equal(t, http.StatusCreated, status, body)

		status, body = consoleCall(t, colleague, http.MethodGet, teamPath, "")
		require.Equal(t, http.StatusOK, status, body)

		status, body = consoleCall(t, colleague, http.MethodPatch, teamPath, `{"name":"`+helpers.TeamName()+`"}`)
		assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, body)
		status, body = consoleCall(t, colleague, http.MethodPost, teamPath+"/memberships", `{"user_id":"`+platformMember(t, platform.ID)+`"}`)
		assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, body)
		status, body = consoleCall(t, colleague, http.MethodDelete, teamPath+"/memberships/"+creatorID, "")
		assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, body)
		status, body = bearerCall(t, memberToken(t, colleagueID), http.MethodDelete, teamPath, "")
		assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, body)
	})

	t.Run("a member reaches the team on the platform's path only", func(t *testing.T) {
		customer, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
		require.NoError(t, err)
		status, body := consoleCall(t, creator, http.MethodGet, "/projects/"+customer.ID+"/teams/"+teamID, "")
		assert.Equal(t, http.StatusNotFound, status, body)
	})

	t.Run("a removed member no longer reads it", func(t *testing.T) {
		status, body := consoleCall(t, creator, http.MethodDelete, teamPath+"/memberships/"+colleagueID, "")
		require.Equal(t, http.StatusNoContent, status, body)
		status, body = consoleCall(t, colleague, http.MethodGet, teamPath, "")
		assert.NotEqual(t, http.StatusOK, status, body)
	})

	t.Run("the team admin deactivates it, which ends the roles held on it", func(t *testing.T) {
		status, body := bearerCall(t, memberToken(t, creatorID), http.MethodDelete, teamPath, "")
		require.Equal(t, http.StatusNoContent, status, body)
		team, err := harness.EnsureTeamService(t).Get(t.Context(), platform.ID, teamID)
		require.NoError(t, err)
		assert.Equal(t, domain.TeamStatusDeactivated, team.Status)
		status, body = consoleCall(t, creator, http.MethodGet, teamPath, "")
		assert.Equal(t, http.StatusNotFound, status, "the former admin holds nothing on it: %s", body)
	})
}

// TestPlatformTeamAdminOfATeamHoldingRoles pins ADR 099 §2: a role a
// project's admin gives a team's members is the team admins' to pass on, so
// the team admin changes the members of a team that holds a role on a
// customer project they are no admin of.
func TestPlatformTeamAdminOfATeamHoldingRoles(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	adminID := platformMember(t, platform.ID)
	admin := platformSessionCookie(t, adminID)

	teamID := createPlatformTeam(t, admin)
	teamPath := "/platform/teams/" + teamID
	customer, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	seedTeamRole(t, customer.ID, teamID, domain.ProjectRoleViewer)

	other := platformMember(t, platform.ID)
	status, body := consoleCall(t, admin, http.MethodPost, teamPath+"/memberships", `{"user_id":"`+other+`"}`)
	require.Equal(t, http.StatusCreated, status, body)
	status, body = consoleCall(t, admin, http.MethodDelete, teamPath+"/memberships/"+other, "")
	require.Equal(t, http.StatusNoContent, status, body)
	status, body = bearerCall(t, memberToken(t, adminID), http.MethodDelete, teamPath, "")
	require.Equal(t, http.StatusNoContent, status, body)
}

// TestPlatformTeamPersonalTeamStays pins that on the platform project nobody
// but a platform admin takes a user out of the personal team sign-up gave
// them (which owns what they create and claim), takes admin on it from them,
// or deactivates it, not even an admin of the platform project or another
// admin of the team.
func TestPlatformTeamPersonalTeamStays(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	ownerID := platformUser(t)
	ensurer := service.NewPersonalTeamService(harness.EnsureServiceDB(t), platform.ID)
	require.NoError(t, ensurer.EnsurePersonalTeam(t.Context(), platform.ID, ownerID))
	colleagueID := platformMember(t, platform.ID)
	platformAdminID := platformMember(t, platform.ID)
	harness.SeedProjectAdmin(t, platform.ID, platformAdminID)
	platformAdmin := platformSessionCookie(t, platformAdminID)

	personal, err := harness.EnsureServiceDB(t).Statements().GetPersonalTeamMembership(t.Context(), platform.ID, ownerID)
	require.NoError(t, err)
	cleanupPlatformTeam(t, platform.ID, personal.TeamID)
	teamPath := "/platform/teams/" + personal.TeamID

	// Only a platform admin adds members to a personal team; a project admin
	// does not.
	status, body := consoleCall(t, platformAdmin, http.MethodPost, teamPath+"/memberships", `{"user_id":"`+colleagueID+`"}`)
	code, reason := coverRefusal(t, status, body)
	require.Equal(t, "team.permission_denied", code)
	require.Equal(t, domain.AuthzRefusalPersonalTeam, reason)
	operatorID := platformMember(t, platform.ID)
	grantPlatformAdmin(t, operatorID)
	status, body = consoleCall(t, platformSessionCookie(t, operatorID), http.MethodPost, teamPath+"/memberships", `{"user_id":"`+colleagueID+`"}`)
	require.Equal(t, http.StatusCreated, status, body)

	t.Run("its owner is not removed", func(t *testing.T) {
		status, body := consoleCall(t, platformAdmin, http.MethodDelete, teamPath+"/memberships/"+ownerID, "")
		code, reason := coverRefusal(t, status, body)
		assert.Equal(t, "team.permission_denied", code)
		assert.Equal(t, domain.AuthzRefusalPersonalTeam, reason)
	})

	t.Run("its owner adds nobody to it", func(t *testing.T) {
		owner := platformSessionCookie(t, ownerID)
		status, body := consoleCall(t, owner, http.MethodPost, teamPath+"/memberships", `{"user_id":"`+platformMember(t, platform.ID)+`"}`)
		code, reason := coverRefusal(t, status, body)
		assert.Equal(t, "team.permission_denied", code)
		assert.Equal(t, domain.AuthzRefusalPersonalTeam, reason)

		status, body = consoleCall(t, owner, http.MethodPost, teamPath+"/memberships", `{"user_id":"`+ownerID+`"}`)
		assert.Equal(t, http.StatusCreated, status, body)
	})

	t.Run("nobody creates a user into it", func(t *testing.T) {
		status, body := consoleCall(t, platformAdmin, http.MethodPost, "/platform/users?team_id="+personal.TeamID,
			`{"schema":"`+defaultSchemaURL()+`","attributes":{"email":"smuggled-`+helpers.RandString(6)+`@example.com"}}`)
		code, reason := coverRefusal(t, status, body)
		assert.Equal(t, "user.permission_denied", code)
		assert.Equal(t, domain.AuthzRefusalPersonalTeam, reason)
	})

	t.Run("it is not deactivated", func(t *testing.T) {
		status, body := bearerCall(t, memberToken(t, platformAdminID), http.MethodDelete, teamPath, "")
		code, reason := coverRefusal(t, status, body)
		assert.Equal(t, "team.permission_denied", code)
		assert.Equal(t, domain.AuthzRefusalPersonalTeam, reason)
	})

	harness.SeedTeamRole(t, platform.ID, personal.TeamID, colleagueID, domain.ProjectRoleAdmin)
	colleague := platformSessionCookie(t, colleagueID)
	owner := platformSessionCookie(t, ownerID)
	refusedPersonal := func(t *testing.T, status int, body string) {
		t.Helper()
		code, reason := coverRefusal(t, status, body)
		assert.Equal(t, "team.permission_denied", code)
		assert.Equal(t, domain.AuthzRefusalPersonalTeam, reason)
	}

	t.Run("its owner does not step down from admin", func(t *testing.T) {
		status, body := consoleCall(t, owner, http.MethodPut, teamPath+"/memberships/"+ownerID+"/role", `{"role":"viewer"}`)
		refusedPersonal(t, status, body)
	})

	t.Run("another team admin does not demote its owner", func(t *testing.T) {
		status, body := consoleCall(t, colleague, http.MethodPut, teamPath+"/memberships/"+ownerID+"/role", `{"role":"editor"}`)
		refusedPersonal(t, status, body)
	})

	t.Run("another team admin does not take its owner's role", func(t *testing.T) {
		status, body := consoleCall(t, colleague, http.MethodDelete, teamPath+"/memberships/"+ownerID+"/role", "")
		refusedPersonal(t, status, body)
	})

	t.Run("its owner keeps admin when given admin again", func(t *testing.T) {
		status, body := consoleCall(t, colleague, http.MethodPut, teamPath+"/memberships/"+ownerID+"/role", `{"role":"admin"}`)
		require.Equal(t, http.StatusOK, status, body)
	})

	t.Run("a platform admin demotes its owner", func(t *testing.T) {
		operatorID := platformMember(t, platform.ID)
		grantPlatformAdmin(t, operatorID)
		operator := platformSessionCookie(t, operatorID)
		status, body := consoleCall(t, operator, http.MethodPut, teamPath+"/memberships/"+ownerID+"/role", `{"role":"viewer"}`)
		require.Equal(t, http.StatusOK, status, body)
		status, body = consoleCall(t, operator, http.MethodPut, teamPath+"/memberships/"+ownerID+"/role", `{"role":"admin"}`)
		require.Equal(t, http.StatusOK, status, body)
	})

	t.Run("another member is removed", func(t *testing.T) {
		status, body := consoleCall(t, platformAdmin, http.MethodDelete, teamPath+"/memberships/"+colleagueID, "")
		require.Equal(t, http.StatusNoContent, status, body)
	})

}

// TestPlatformTeamCreateStaysOnThePlatform pins that the foothold is the
// platform project's alone: a person with no role in a customer project
// creates no team there.
func TestPlatformTeamCreateStaysOnThePlatform(t *testing.T) {
	t.Parallel()

	customer, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	person := platformSessionCookie(t, platformMember(t, harness.EnsurePlatformProject(t).ID))
	status, body := consoleCall(t, person, http.MethodPost, "/projects/"+customer.ID+"/teams", `{"name":"`+helpers.TeamName()+`"}`)
	assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, body)
}

// TestPlatformTeamPersonalTeamStaysWithoutItsOwner pins that a personal team
// is kept whatever the state of its owner: deactivating them takes them out
// of it, and still nobody but a platform admin deactivates it.
func TestPlatformTeamPersonalTeamStaysWithoutItsOwner(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	ownerID := platformUser(t)
	team := harness.CreatePersonalTeam(t, platform.ID, ownerID)
	cleanupPlatformTeam(t, platform.ID, team.ID)
	require.NoError(t, harness.EnsureServiceDB(t).Statements().DeactivateUser(t.Context(), platform.ID, ownerID))
	platformAdminID := platformMember(t, platform.ID)
	harness.SeedProjectAdmin(t, platform.ID, platformAdminID)

	status, body := bearerCall(t, memberToken(t, platformAdminID), http.MethodDelete, "/platform/teams/"+team.ID, "")
	code, reason := coverRefusal(t, status, body)
	assert.Equal(t, "team.permission_denied", code)
	assert.Equal(t, domain.AuthzRefusalPersonalTeam, reason)
}

// Deleting the owner of a personal team makes it an ordinary team: nothing
// stays guarded for a person who is gone.
func TestPlatformTeamPersonalTeamOfADeletedUserIsOrdinary(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	ownerID := platformUser(t)
	team := harness.CreatePersonalTeam(t, platform.ID, ownerID)
	cleanupPlatformTeam(t, platform.ID, team.ID)
	platformAdminID := platformMember(t, platform.ID)
	grantPlatformAdmin(t, platformAdminID)

	status, body := consoleCall(t, platformSessionCookie(t, platformAdminID), http.MethodDelete, "/platform/users/"+ownerID, "")
	require.Equal(t, http.StatusNoContent, status, body)

	got, err := harness.EnsureServiceDB(t).Statements().GetTeamByID(t.Context(), platform.ID, team.ID)
	require.NoError(t, err)
	assert.Empty(t, got.PersonalOwnerUserID)
}

// TestPlatformMyTeamsNameThePersonalTeamAndRole pins what the team list tells
// a person about each team: whether it is their personal team, which only its
// owner reads, and the role they hold on it, absent while they hold none.
func TestPlatformMyTeamsNameThePersonalTeamAndRole(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	ownerID := platformUser(t)
	ensurer := service.NewPersonalTeamService(harness.EnsureServiceDB(t), platform.ID)
	require.NoError(t, ensurer.EnsurePersonalTeam(t.Context(), platform.ID, ownerID))
	personal, err := harness.EnsureServiceDB(t).Statements().GetPersonalTeamMembership(t.Context(), platform.ID, ownerID)
	require.NoError(t, err)
	cleanupPlatformTeam(t, platform.ID, personal.TeamID)

	colleagueID := platformMember(t, platform.ID)
	operatorID := platformMember(t, platform.ID)
	grantPlatformAdmin(t, operatorID)
	status, body := consoleCall(t, platformSessionCookie(t, operatorID), http.MethodPost,
		"/platform/teams/"+personal.TeamID+"/memberships", `{"user_id":"`+colleagueID+`"}`)
	require.Equal(t, http.StatusCreated, status, body)

	entryOf := func(t *testing.T, userID string) map[string]any {
		t.Helper()
		status, body := consoleCall(t, platformSessionCookie(t, userID), http.MethodGet, "/platform/users/me/teams?limit=100", "")
		require.Equal(t, http.StatusOK, status, body)
		var page struct {
			Teams []map[string]any `json:"teams"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &page))
		for _, team := range page.Teams {
			if team["id"] == personal.TeamID {
				return team
			}
		}
		require.FailNow(t, "the team is not listed", body)
		return nil
	}

	owner := entryOf(t, ownerID)
	assert.Equal(t, true, owner["personal"])
	assert.Equal(t, "admin", owner["role"])

	colleague := entryOf(t, colleagueID)
	assert.Equal(t, false, colleague["personal"], "the team is its owner's personal team, not the colleague's")
	assert.NotContains(t, colleague, "role", "a member who holds no role reads none")

	harness.SeedTeamRole(t, platform.ID, personal.TeamID, colleagueID, domain.ProjectRoleViewer)
	assert.Equal(t, "viewer", entryOf(t, colleagueID)["role"])

	operator := platformSessionCookie(t, operatorID)
	findTeam := func(t *testing.T, teams []map[string]any) map[string]any {
		t.Helper()
		for _, team := range teams {
			if team["id"] == personal.TeamID {
				return team
			}
		}
		require.FailNow(t, "the team is not listed")
		return nil
	}

	t.Run("another user's team list names both", func(t *testing.T) {
		status, body := consoleCall(t, operator, http.MethodGet, "/platform/users/"+ownerID+"/teams?limit=100", "")
		require.Equal(t, http.StatusOK, status, body)
		var page struct {
			Teams []map[string]any `json:"teams"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &page))
		team := findTeam(t, page.Teams)
		assert.Equal(t, true, team["personal"])
		assert.Equal(t, "admin", team["role"])
	})

	t.Run("a user read with its teams embedded names the personal team and no role", func(t *testing.T) {
		status, body := consoleCall(t, operator, http.MethodPost, "/platform/users/query",
			`{"filter":[{"field":"id","operation":"equals","value":"`+ownerID+`"}],"expand":["teams"]}`)
		require.Equal(t, http.StatusOK, status, body)
		var page struct {
			Users []struct {
				Teams []map[string]any `json:"teams"`
			} `json:"users"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &page))
		require.Len(t, page.Users, 1, body)
		team := findTeam(t, page.Users[0].Teams)
		assert.Equal(t, true, team["personal"])
		assert.NotContains(t, team, "role")
	})
}

// TestPlatformTeamLimitHoldsUnderConcurrentCreates pins that a person who
// creates teams of the platform without a role there stops at
// the admin role on domain.PlatformTeamsPerPerson teams even when the creates
// race: one below the limit, of several concurrent creates exactly one
// succeeds and the others are refused team_limit. The teams they are a member
// of without being an admin don't count.
func TestPlatformTeamLimitHoldsUnderConcurrentCreates(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	person := platformMember(t, platform.ID)
	stmts := harness.EnsureServiceDB(t).Statements()
	administered := func() int {
		t.Helper()
		held, err := stmts.ListAuthzAssignments(t.Context(), platform.ID, domain.AuthzPrincipalTypeUser, person, false)
		require.NoError(t, err)
		admins := 0
		for _, asgn := range held {
			if asgn.ObjectType == domain.AuthzObjectTypeTeam && asgn.Relation == domain.ProjectRoleAdmin {
				admins++
			}
		}
		return admins
	}
	addToTeam := func(admin bool) {
		t.Helper()
		team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: platform.ID, Name: helpers.TeamName()})
		require.NoError(t, err)
		cleanupPlatformTeam(t, platform.ID, team.ID)
		require.NoError(t, stmts.CreateTeamMembership(t.Context(), &domain.TeamMembership{
			ProjectID: platform.ID,
			TeamID:    team.ID,
			UserID:    person,
			Status:    domain.MembershipStatusActive,
		}))
		if admin {
			require.NoError(t, stmts.CreateAuthzAssignment(t.Context(), domain.NewTeamAdminAssignment(platform.ID, team.ID, person)))
		} else {
			harness.SeedTeamRole(t, platform.ID, team.ID, person, domain.ProjectRoleEditor)
		}
	}
	for administered() < domain.PlatformTeamsPerPerson-1 {
		addToTeam(true)
	}
	for range 3 {
		addToTeam(false)
	}
	require.Equal(t, domain.PlatformTeamsPerPerson-1, administered())

	// The creates race on their own goroutines, so nothing in them may stop
	// the test: each reports its status and body.
	cookie := platformSessionCookie(t, person)
	url := harness.APIBaseURL(t) + "/platform/teams"
	client := harness.EnsureHttpClient(t)
	const racers = 5
	type answer struct {
		status int
		body   string
		err    error
	}
	answers := make([]answer, racers)
	var wg sync.WaitGroup
	for i := range racers {
		body := `{"name":"` + helpers.TeamName() + `"}`
		wg.Go(func() {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, strings.NewReader(body))
			if err != nil {
				answers[i].err = err
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set(internalapi.CSRFHeader, internalapi.CSRFToken(cookie.Value))
			req.AddCookie(cookie)
			resp, err := client.Do(req)
			if err != nil {
				answers[i].err = err
				return
			}
			defer resp.Body.Close()
			payload, err := io.ReadAll(resp.Body)
			answers[i] = answer{status: resp.StatusCode, body: string(payload), err: err}
		})
	}
	wg.Wait()

	created, refused := 0, 0
	for _, a := range answers {
		require.NoError(t, a.err)
		switch a.status {
		case http.StatusCreated:
			created++
			var team struct {
				ID string `json:"id"`
			}
			require.NoError(t, json.Unmarshal([]byte(a.body), &team), a.body)
			cleanupPlatformTeam(t, platform.ID, team.ID)
		case http.StatusForbidden:
			refused++
			assert.Contains(t, a.body, domain.AuthzRefusalTeamLimit, a.body)
		default:
			t.Errorf("unexpected answer %d: %s", a.status, a.body)
		}
	}
	assert.Equal(t, 1, created, "exactly one create fits under the limit")
	assert.Equal(t, racers-1, refused)
	assert.Equal(t, domain.PlatformTeamsPerPerson, administered())
}
