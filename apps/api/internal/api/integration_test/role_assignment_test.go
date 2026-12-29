//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	api "go.zitadel.com/zitadel/v5/api"
)

func userIDRoleAssignment(userID string, rel api.CreateRoleAssignmentRequestRole) *api.CreateRoleAssignmentRequest {
	return &api.CreateRoleAssignmentRequest{
		Role: rel,
		User: api.NewOptUserLocator(api.UserLocator{
			UserID: api.NewOptUserID(api.UserID(userID)),
		}),
	}
}

func teamIDRoleAssignment(teamID string, rel api.CreateRoleAssignmentRequestRole) *api.CreateRoleAssignmentRequest {
	return &api.CreateRoleAssignmentRequest{
		Role: rel,
		Team: api.NewOptTeamLocator(api.TeamLocator{
			TeamID: api.NewOptTeamID(api.TeamID(teamID)),
		}),
	}
}

func userIdentifierRoleAssignment(identifier string, rel api.CreateRoleAssignmentRequestRole) *api.CreateRoleAssignmentRequest {
	return &api.CreateRoleAssignmentRequest{
		Role: rel,
		User: api.NewOptUserLocator(api.UserLocator{
			Identifier: api.NewOptString(identifier),
		}),
	}
}

func teamNameRoleAssignment(name string, rel api.CreateRoleAssignmentRequestRole) *api.CreateRoleAssignmentRequest {
	return &api.CreateRoleAssignmentRequest{
		Role: rel,
		Team: api.NewOptTeamLocator(api.TeamLocator{
			Name: api.NewOptString(name),
		}),
	}
}

func TestRoleAssignmentCreateGetRevoke(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	claimProject(t, project.ID)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	params := func() api.CreateRoleAssignmentParams {
		return api.CreateRoleAssignmentParams{ProjectID: api.ProjectID(project.ID)}
	}

	t.Run("user role assignment happy path", func(t *testing.T) {
		t.Parallel()

		userID := harness.CreateUserWithTeam(t, platform.ID)
		createResp, err := client.CreateRoleAssignment(t.Context(), userIDRoleAssignment(userID, api.CreateRoleAssignmentRequestRoleViewer), params())
		require.NoError(t, err)
		created, ok := createResp.(*api.RoleAssignment)
		require.True(t, ok, helpers.MustMarshal(t, createResp))
		assert.True(t, strings.HasPrefix(created.ID, "asgn_"), created.ID)
		assert.Equal(t, project.ID, created.ProjectID)
		assert.Equal(t, api.RoleAssignmentRoleViewer, created.Role)
		assert.Equal(t, api.RoleAssignmentObjectTypeProject, created.ObjectType)
		require.True(t, created.User.IsSet())
		assert.Equal(t, api.UserID(userID), created.User.Value.UserID)
		assert.False(t, created.User.Value.Identifier.IsSet())
		assert.False(t, created.User.Value.Display.IsSet())
		assert.False(t, created.Team.IsSet())
		assert.False(t, created.User.Value.Schema.IsSet())

		getResp, err := client.GetRoleAssignment(t.Context(), api.GetRoleAssignmentParams{
			RoleAssignmentID: created.ID,
			ProjectID:        api.ProjectID(project.ID),
		})
		require.NoError(t, err)
		got, ok := getResp.(*api.RoleAssignment)
		require.True(t, ok, helpers.MustMarshal(t, getResp))
		assert.Equal(t, created.ID, got.ID)
		require.True(t, got.User.IsSet())
		assert.True(t, got.User.Value.Identifier.IsSet())

		delResp, err := client.DeleteRoleAssignment(t.Context(), api.DeleteRoleAssignmentParams{
			RoleAssignmentID: created.ID,
			ProjectID:        api.ProjectID(project.ID),
		})
		require.NoError(t, err)
		require.IsType(t, &api.DeleteRoleAssignmentNoContent{}, delResp, helpers.MustMarshal(t, delResp))

		getAgain, err := client.GetRoleAssignment(t.Context(), api.GetRoleAssignmentParams{
			RoleAssignmentID: created.ID,
			ProjectID:        api.ProjectID(project.ID),
		})
		require.NoError(t, err)
		assertRoleAssignmentNotFound(t, getAgain)
	})

	t.Run("team role assignment happy path", func(t *testing.T) {
		t.Parallel()

		team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
			ProjectID: platform.ID,
			Name:      helpers.TeamName(),
		})
		require.NoError(t, err)

		createResp, err := client.CreateRoleAssignment(t.Context(), teamIDRoleAssignment(team.ID, api.CreateRoleAssignmentRequestRoleEditor), params())
		require.NoError(t, err)
		created, ok := createResp.(*api.RoleAssignment)
		require.True(t, ok, helpers.MustMarshal(t, createResp))
		assert.Equal(t, api.RoleAssignmentRoleEditor, created.Role)
		require.True(t, created.Team.IsSet())
		assert.Equal(t, team.ID, created.Team.Value.TeamID)
		assert.False(t, created.Team.Value.Name.IsSet())
		assert.False(t, created.User.IsSet())

		delResp, err := client.DeleteRoleAssignment(t.Context(), api.DeleteRoleAssignmentParams{
			RoleAssignmentID: created.ID,
			ProjectID:        api.ProjectID(project.ID),
		})
		require.NoError(t, err)
		require.IsType(t, &api.DeleteRoleAssignmentNoContent{}, delResp, helpers.MustMarshal(t, delResp))
	})

	t.Run("duplicate post is 409", func(t *testing.T) {
		t.Parallel()

		userID := harness.CreateUserWithTeam(t, platform.ID)
		req := userIDRoleAssignment(userID, api.CreateRoleAssignmentRequestRoleAdmin)
		first, err := client.CreateRoleAssignment(t.Context(), req, params())
		require.NoError(t, err)
		require.IsType(t, &api.RoleAssignment{}, first, helpers.MustMarshal(t, first))

		second, err := client.CreateRoleAssignment(t.Context(), req, params())
		require.NoError(t, err)
		assertRoleAssignmentAlreadyExists(t, second)
	})

	t.Run("foreign project secret is refused before any lookup", func(t *testing.T) {
		t.Parallel()

		other, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
		require.NoError(t, err)
		foreign, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, foreign, other)

		userID := harness.CreateUserWithTeam(t, platform.ID)
		resp, err := foreign.CreateRoleAssignment(t.Context(), userIDRoleAssignment(userID, api.CreateRoleAssignmentRequestRoleViewer), params())
		require.NoError(t, err)
		assertProjectMismatch(t, resp)
	})

	t.Run("revoke then re-create same binding", func(t *testing.T) {
		t.Parallel()

		userID := harness.CreateUserWithTeam(t, platform.ID)
		req := userIDRoleAssignment(userID, api.CreateRoleAssignmentRequestRoleViewer)
		first, err := client.CreateRoleAssignment(t.Context(), req, params())
		require.NoError(t, err)
		created, ok := first.(*api.RoleAssignment)
		require.True(t, ok, helpers.MustMarshal(t, first))

		delResp, err := client.DeleteRoleAssignment(t.Context(), api.DeleteRoleAssignmentParams{
			RoleAssignmentID: created.ID,
			ProjectID:        api.ProjectID(project.ID),
		})
		require.NoError(t, err)
		require.IsType(t, &api.DeleteRoleAssignmentNoContent{}, delResp, helpers.MustMarshal(t, delResp))

		second, err := client.CreateRoleAssignment(t.Context(), req, params())
		require.NoError(t, err)
		recreated, ok := second.(*api.RoleAssignment)
		require.True(t, ok, helpers.MustMarshal(t, second))
		assert.NotEqual(t, created.ID, recreated.ID)
	})

	t.Run("setup assignment get and delete are not found", func(t *testing.T) {
		t.Parallel()

		stmts := harness.EnsureServiceDB(t).Statements()
		asgns, err := stmts.ListAuthzAssignments(t.Context(), project.ID, domain.AuthzPrincipalTypeSKProj, project.ID, false)
		require.NoError(t, err)
		require.NotEmpty(t, asgns, "CreateProject seeds sk_proj setup assignment")
		setupID := asgns[0].ID

		getResp, err := client.GetRoleAssignment(t.Context(), api.GetRoleAssignmentParams{
			RoleAssignmentID: setupID,
			ProjectID:        api.ProjectID(project.ID),
		})
		require.NoError(t, err)
		assertRoleAssignmentNotFound(t, getResp)

		delResp, err := client.DeleteRoleAssignment(t.Context(), api.DeleteRoleAssignmentParams{
			RoleAssignmentID: setupID,
			ProjectID:        api.ProjectID(project.ID),
		})
		require.NoError(t, err)
		assertRoleAssignmentNotFound(t, delResp)

		still, err := stmts.ListAuthzAssignments(t.Context(), project.ID, domain.AuthzPrincipalTypeSKProj, project.ID, false)
		require.NoError(t, err)
		require.NotEmpty(t, still)
		assert.Nil(t, still[0].RevokedAt)
	})

	t.Run("owning-team assignment get and delete are not found", func(t *testing.T) {
		t.Parallel()

		// The project's claim: claimProject wrote it.
		stmts := harness.EnsureServiceDB(t).Statements()
		asgn, err := stmts.GetActiveOwningTeamGrant(t.Context(), project.ID)
		require.NoError(t, err)

		getResp, err := client.GetRoleAssignment(t.Context(), api.GetRoleAssignmentParams{
			RoleAssignmentID: asgn.ID,
			ProjectID:        api.ProjectID(project.ID),
		})
		require.NoError(t, err)
		assertRoleAssignmentNotFound(t, getResp)

		delResp, err := client.DeleteRoleAssignment(t.Context(), api.DeleteRoleAssignmentParams{
			RoleAssignmentID: asgn.ID,
			ProjectID:        api.ProjectID(project.ID),
		})
		require.NoError(t, err)
		assertRoleAssignmentNotFound(t, delResp)

		owning, err := stmts.GetActiveOwningTeamGrant(t.Context(), project.ID)
		require.NoError(t, err)
		assert.Equal(t, asgn.ID, owning.ID)
		assert.Nil(t, owning.RevokedAt)
	})
}

// publishSchemaWithID publishes a schema whose `$id` is id in a project of its
// own.
func publishSchemaWithID(t *testing.T, id string) {
	t.Helper()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	harness.CreateUserSchema(t, project, fmt.Sprintf(`{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"$id": %q,
		"objectType": "customer",
		"metaSchema": "%s/user-schema.json",
		"kind": "user-schema",
		"type": "object",
		"x-auth-methods": { "passkey": { "enabled": true } },
		"properties": { "givenName": { "type": "string" } }
	}`, id, helpers.BuiltinSchemaBaseURL))
}

func TestRoleAssignmentCreateLocators(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	claimProject(t, project.ID)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	platformClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, platformClient, platform)

	params := api.CreateRoleAssignmentParams{ProjectID: api.ProjectID(project.ID)}

	t.Run("create by identifier", func(t *testing.T) {
		t.Parallel()
		userID := harness.CreateUserWithTeam(t, platform.ID)
		userResp, err := platformClient.GetUser(t.Context(), api.GetUserParams{ProjectID: platformClient.ProjectID(t), UserID: api.UserID(userID)})
		require.NoError(t, err)
		user, ok := userResp.(*api.User)
		require.True(t, ok, helpers.MustMarshal(t, userResp))
		require.True(t, user.Identifier.IsSet())

		createResp, err := client.CreateRoleAssignment(t.Context(), userIdentifierRoleAssignment(strings.ToUpper(user.Identifier.Value), api.CreateRoleAssignmentRequestRoleViewer), params)
		require.NoError(t, err)
		require.IsType(t, &api.CreateRoleAssignmentAccepted{}, createResp, helpers.MustMarshal(t, createResp))

		// The 202 says nothing, so the row is proven through the list.
		listed := roleAssignmentsForUser(t, client, project.ID, userID)
		require.Len(t, listed, 1)
		require.True(t, listed[0].User.IsSet())
		assert.Equal(t, api.UserID(userID), listed[0].User.Value.UserID)
		assert.True(t, listed[0].User.Value.Identifier.IsSet())
	})

	t.Run("create by team name", func(t *testing.T) {
		t.Parallel()
		team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
			ProjectID: platform.ID,
			Name:      helpers.TeamName(),
		})
		require.NoError(t, err)

		createResp, err := client.CreateRoleAssignment(t.Context(), teamNameRoleAssignment(strings.ToUpper(team.Name), api.CreateRoleAssignmentRequestRoleAdmin), params)
		require.NoError(t, err)
		created, ok := createResp.(*api.RoleAssignment)
		require.True(t, ok, helpers.MustMarshal(t, createResp))
		require.True(t, created.Team.IsSet())
		assert.Equal(t, team.ID, created.Team.Value.TeamID)
		assert.False(t, created.Team.Value.Name.IsSet())
	})

	t.Run("create by the id of a team that a schema of another project has too", func(t *testing.T) {
		t.Parallel()
		team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
			ProjectID: platform.ID,
			Name:      helpers.TeamName(),
		})
		require.NoError(t, err)
		cleanupPlatformTeam(t, platform.ID, team.ID)
		publishSchemaWithID(t, team.ID)

		createResp, err := client.CreateRoleAssignment(t.Context(), teamIDRoleAssignment(team.ID, api.CreateRoleAssignmentRequestRoleViewer), params)
		require.NoError(t, err)
		require.IsType(t, &api.RoleAssignment{}, createResp, helpers.MustMarshal(t, createResp))
	})

	t.Run("unknown identifier is accepted without a row", func(t *testing.T) {
		t.Parallel()
		// Own project: sibling t.Parallel() creates on the shared project
		// would otherwise make a global QueryRoleAssignments length assertion race.
		isolated, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
		require.NoError(t, err)
		claimProject(t, isolated.ID)
		isolatedClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, isolatedClient, isolated)
		isolatedParams := api.CreateRoleAssignmentParams{ProjectID: api.ProjectID(isolated.ID)}

		before, err := isolatedClient.QueryRoleAssignments(t.Context(), &api.QueryRoleAssignmentsRequest{}, api.QueryRoleAssignmentsParams{ProjectID: api.ProjectID(isolated.ID)})
		require.NoError(t, err)
		listedBefore, ok := before.(*api.QueryRoleAssignmentsResponse)
		require.True(t, ok, helpers.MustMarshal(t, before))

		resp, err := isolatedClient.CreateRoleAssignment(t.Context(), userIdentifierRoleAssignment("nobody@example.com", api.CreateRoleAssignmentRequestRoleViewer), isolatedParams)
		require.NoError(t, err)
		require.IsType(t, &api.CreateRoleAssignmentAccepted{}, resp, helpers.MustMarshal(t, resp))

		after, err := isolatedClient.QueryRoleAssignments(t.Context(), &api.QueryRoleAssignmentsRequest{}, api.QueryRoleAssignmentsParams{ProjectID: api.ProjectID(isolated.ID)})
		require.NoError(t, err)
		listedAfter, ok := after.(*api.QueryRoleAssignmentsResponse)
		require.True(t, ok, helpers.MustMarshal(t, after))
		assert.Len(t, listedAfter.RoleAssignments, len(listedBefore.RoleAssignments))
	})

	t.Run("repeat identifier is accepted and writes nothing new", func(t *testing.T) {
		t.Parallel()
		userID := harness.CreateUserWithTeam(t, platform.ID)
		userResp, err := platformClient.GetUser(t.Context(), api.GetUserParams{ProjectID: api.ProjectID(platform.ID), UserID: api.UserID(userID)})
		require.NoError(t, err)
		user, ok := userResp.(*api.User)
		require.True(t, ok, helpers.MustMarshal(t, userResp))
		require.True(t, user.Identifier.IsSet())

		req := userIdentifierRoleAssignment(user.Identifier.Value, api.CreateRoleAssignmentRequestRoleEditor)
		first, err := client.CreateRoleAssignment(t.Context(), req, params)
		require.NoError(t, err)
		require.IsType(t, &api.CreateRoleAssignmentAccepted{}, first, helpers.MustMarshal(t, first))

		second, err := client.CreateRoleAssignment(t.Context(), req, params)
		require.NoError(t, err)
		require.IsType(t, &api.CreateRoleAssignmentAccepted{}, second, helpers.MustMarshal(t, second))

		assert.Len(t, roleAssignmentsForUser(t, client, project.ID, userID), 1)
	})

	t.Run("own identifier is role_assignment.invalid", func(t *testing.T) {
		t.Parallel()
		userID := harness.CreateUserWithTeam(t, platform.ID)
		// Admin: the write check runs before validation, so a viewer would
		// be refused before the self-assignment rule is ever reached.
		harness.SeedProjectAdmin(t, project.ID, userID)
		userResp, err := platformClient.GetUser(t.Context(), api.GetUserParams{ProjectID: platformClient.ProjectID(t), UserID: api.UserID(userID)})
		require.NoError(t, err)
		user, ok := userResp.(*api.User)
		require.True(t, ok, helpers.MustMarshal(t, userResp))
		require.True(t, user.Identifier.IsSet())

		sessionClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		sessionClient.SetSessionToken(platformSessionCookie(t, userID).Value)

		resp, err := sessionClient.CreateRoleAssignment(t.Context(), userIdentifierRoleAssignment(user.Identifier.Value, api.CreateRoleAssignmentRequestRoleAdmin), params)
		require.NoError(t, err)
		bad, ok := resp.(*api.CreateRoleAssignmentBadRequest)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("role_assignment.invalid"), api.ErrorCode(bad.Type))
		assert.Equal(t, "you cannot assign a role to yourself", bad.RoleAssignmentInvalid.Message)
	})

	// A hit and a miss, each repeated, are the whole existence oracle: the
	// 202 has no body to compare and no id to replay through user_id.
	t.Run("identifier hit and miss are indistinguishable", func(t *testing.T) {
		t.Parallel()
		userID := harness.CreateUserWithTeam(t, platform.ID)
		userResp, err := platformClient.GetUser(t.Context(), api.GetUserParams{ProjectID: platformClient.ProjectID(t), UserID: api.UserID(userID)})
		require.NoError(t, err)
		user, ok := userResp.(*api.User)
		require.True(t, ok, helpers.MustMarshal(t, userResp))
		require.True(t, user.Identifier.IsSet())

		unknown := helpers.RandString(10) + "@example.com"
		for _, identifier := range []string{user.Identifier.Value, unknown, user.Identifier.Value, unknown} {
			resp, err := client.CreateRoleAssignment(t.Context(), userIdentifierRoleAssignment(identifier, api.CreateRoleAssignmentRequestRoleViewer), params)
			require.NoError(t, err)
			require.IsType(t, &api.CreateRoleAssignmentAccepted{}, resp, helpers.MustMarshal(t, resp))
		}
	})

	t.Run("own user_id is role_assignment.invalid", func(t *testing.T) {
		t.Parallel()
		userID := harness.CreateUserWithTeam(t, platform.ID)
		harness.SeedProjectAdmin(t, project.ID, userID)

		sessionClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		sessionClient.SetSessionToken(platformSessionCookie(t, userID).Value)

		resp, err := sessionClient.CreateRoleAssignment(t.Context(), userIDRoleAssignment(userID, api.CreateRoleAssignmentRequestRoleAdmin), params)
		require.NoError(t, err)
		bad, ok := resp.(*api.CreateRoleAssignmentBadRequest)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("role_assignment.invalid"), api.ErrorCode(bad.Type))
		assert.Equal(t, "you cannot assign a role to yourself", bad.RoleAssignmentInvalid.Message)
	})

	t.Run("unknown user_id is principal not found", func(t *testing.T) {
		t.Parallel()
		resp, err := client.CreateRoleAssignment(t.Context(), userIDRoleAssignment("user_01hzzzzzzzzzzzzzzzzzzzzzzz", api.CreateRoleAssignmentRequestRoleViewer), params)
		require.NoError(t, err)
		assertRoleAssignmentPrincipalNotFound(t, resp)
	})

	t.Run("duplicate user_id is already exists", func(t *testing.T) {
		t.Parallel()
		userID := harness.CreateUserWithTeam(t, platform.ID)
		req := userIDRoleAssignment(userID, api.CreateRoleAssignmentRequestRoleViewer)
		first, err := client.CreateRoleAssignment(t.Context(), req, params)
		require.NoError(t, err)
		require.IsType(t, &api.RoleAssignment{}, first, helpers.MustMarshal(t, first))

		second, err := client.CreateRoleAssignment(t.Context(), req, params)
		require.NoError(t, err)
		assertRoleAssignmentAlreadyExists(t, second)
	})

	t.Run("both user and team is invalid", func(t *testing.T) {
		t.Parallel()
		resp, err := client.CreateRoleAssignment(t.Context(), &api.CreateRoleAssignmentRequest{
			Role: api.CreateRoleAssignmentRequestRoleViewer,
			User: api.NewOptUserLocator(api.UserLocator{UserID: api.NewOptUserID("user_1")}),
			Team: api.NewOptTeamLocator(api.TeamLocator{TeamID: api.NewOptTeamID("team_1")}),
		}, params)
		require.NoError(t, err)
		bad, ok := resp.(*api.CreateRoleAssignmentBadRequest)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("role_assignment.invalid"), api.ErrorCode(bad.Type))
	})

	t.Run("extra user locator field is req.invalid", func(t *testing.T) {
		t.Parallel()
		assertCreateRoleAssignmentReqInvalid(t, client.Token(), project.ID,
			`{"role":"viewer","user":{"user_id":"user_1","extra":"nope"}}`)
	})

	t.Run("extra team locator field is req.invalid", func(t *testing.T) {
		t.Parallel()
		assertCreateRoleAssignmentReqInvalid(t, client.Token(), project.ID,
			`{"role":"admin","team":{"team_id":"team_1","extra":"nope"}}`)
	})
}

// roleAssignmentsForUser lists a project's role assignments for one user. The identifier create
// answers 202 with no body, so the written row is only observable here.
func roleAssignmentsForUser(t *testing.T, client *helpers.ApiClient, projectID, userID string) []api.RoleAssignment {
	t.Helper()
	listed, err := client.QueryRoleAssignments(t.Context(), &api.QueryRoleAssignmentsRequest{
		Filter: []api.QueryRoleAssignmentsRequestFilterItem{{
			Field:     api.RoleAssignmentFilterFieldUserID,
			Operation: api.FilterOperationEquals,
			Value:     api.NewOptFilterValue(api.NewStringFilterValue(userID)),
		}},
	}, api.QueryRoleAssignmentsParams{ProjectID: api.ProjectID(projectID)})
	require.NoError(t, err)
	page, ok := listed.(*api.QueryRoleAssignmentsResponse)
	require.True(t, ok, helpers.MustMarshal(t, listed))
	return page.RoleAssignments
}

// claimProject gives the project an owning team from the platform project,
// as claim/complete does: a project needs one before it assigns a role to a platform
// user or team (ADR 054 §4 amendment).
func claimProject(t *testing.T, projectID string) {
	t.Helper()
	ownerID, teamID := harness.CreateUserOwnedByTeam(t, harness.EnsurePlatformProject(t).ID)
	cleanupPlatformUserAndTeam(t, ownerID)
	harness.SeedOwningTeam(t, projectID, teamID)
}

// cleanupPlatformUserAndTeam removes a user the test created in the shared
// platform project, outside the test's own project: the user is deleted and
// the team created with it deactivated, as teams have no delete.
func cleanupPlatformUserAndTeam(t *testing.T, userID string) {
	t.Helper()
	platformID := harness.EnsurePlatformProject(t).ID
	// The teams they are on now: one a test adds them to later is not theirs.
	teams := teamsOf(t, platformID, userID)
	t.Cleanup(func() {
		ctx := context.Background()
		stmts := harness.EnsureServiceDB(t).Statements()
		for _, teamID := range teams {
			_, err := stmts.DeactivateTeam(ctx, platformID, teamID)
			assert.NoError(t, err)
		}
		_ = stmts.DeleteUserByID(ctx, platformID, userID)
	})
}

// teamsOf lists the ids of the teams userID is on.
func teamsOf(t *testing.T, projectID, userID string) []string {
	t.Helper()
	teams, err := harness.EnsureServiceDB(t).Statements().ListUserTeams(t.Context(), &database.ListOptions[domain.UserTeamField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserTeamFieldProjectID), projectID),
			database.Equal(database.Col(domain.UserTeamFieldUserID), userID),
		),
		Pagination: database.Page[domain.UserTeamField]{Limit: 100},
	})
	require.NoError(t, err)
	ids := make([]string, len(teams.Items))
	for i, team := range teams.Items {
		ids[i] = team.TeamID
	}
	return ids
}

// platformReader signs in a platform user who may read the project's role assignments
// and the platform project's users: the caller expand=principal admits.
func platformReader(t *testing.T, projectID string) *helpers.ApiClient {
	t.Helper()
	platform := harness.EnsurePlatformProject(t)
	readerID := harness.CreateUserWithTeam(t, platform.ID)
	cleanupPlatformUserAndTeam(t, readerID)
	harness.SeedProjectViewer(t, projectID, readerID)
	platformViewer := harness.SeedProjectViewer(t, platform.ID, readerID)
	t.Cleanup(func() {
		_ = harness.EnsureServiceDB(t).Statements().RevokeAuthzAssignment(context.Background(), platform.ID, platformViewer.ID)
	})
	return sessionClientForUser(t, readerID)
}

func TestRoleAssignmentQuery(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	// The claim the role assignments below need, and a row the list must not show.
	stmts := harness.EnsureServiceDB(t).Statements()
	owningTeam, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: platform.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := stmts.DeactivateTeam(context.Background(), platform.ID, owningTeam.ID)
		assert.NoError(t, err)
	})
	owning := domain.NewClaimTeamAssignment(project.ID, owningTeam.ID)
	require.NoError(t, stmts.CreateAuthzAssignment(t.Context(), owning))

	params := api.QueryRoleAssignmentsParams{ProjectID: api.ProjectID(project.ID)}
	getParams := func(id string) api.GetRoleAssignmentParams {
		return api.GetRoleAssignmentParams{RoleAssignmentID: id, ProjectID: api.ProjectID(project.ID)}
	}

	userID := harness.CreateUserWithTeam(t, platform.ID)
	userRoleAssignmentResp, err := client.CreateRoleAssignment(t.Context(), userIDRoleAssignment(userID, api.CreateRoleAssignmentRequestRoleViewer), api.CreateRoleAssignmentParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	userRoleAssignment, ok := userRoleAssignmentResp.(*api.RoleAssignment)
	require.True(t, ok, helpers.MustMarshal(t, userRoleAssignmentResp))

	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: platform.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)
	teamRoleAssignmentResp, err := client.CreateRoleAssignment(t.Context(), teamIDRoleAssignment(team.ID, api.CreateRoleAssignmentRequestRoleEditor), api.CreateRoleAssignmentParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	teamRoleAssignment, ok := teamRoleAssignmentResp.(*api.RoleAssignment)
	require.True(t, ok, helpers.MustMarshal(t, teamRoleAssignmentResp))

	revokedUserID := harness.CreateUserWithTeam(t, platform.ID)
	revokedResp, err := client.CreateRoleAssignment(t.Context(), userIDRoleAssignment(revokedUserID, api.CreateRoleAssignmentRequestRoleAdmin), api.CreateRoleAssignmentParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	revokedRoleAssignment, ok := revokedResp.(*api.RoleAssignment)
	require.True(t, ok, helpers.MustMarshal(t, revokedResp))
	delResp, err := client.DeleteRoleAssignment(t.Context(), api.DeleteRoleAssignmentParams{
		RoleAssignmentID: revokedRoleAssignment.ID,
		ProjectID:        api.ProjectID(project.ID),
	})
	require.NoError(t, err)
	require.IsType(t, &api.DeleteRoleAssignmentNoContent{}, delResp, helpers.MustMarshal(t, delResp))

	expiredUserID := harness.CreateUserWithTeam(t, platform.ID)
	expiredAt := time.Now().Add(-time.Hour)
	expiredAsgn := &domain.AuthzAssignment{
		ProjectID:     project.ID,
		CatalogID:     domain.SystemCatalogID,
		PrincipalType: domain.AuthzPrincipalTypeUser,
		PrincipalID:   expiredUserID,
		ObjectType:    "project",
		Relation:      "admin",
		ExpiresAt:     &expiredAt,
	}
	expiredAsgn.ApplyScope(domain.NewProjectAssignmentScope())
	require.NoError(t, stmts.CreateAuthzAssignment(t.Context(), expiredAsgn))

	setupAsgns, err := stmts.ListAuthzAssignments(t.Context(), project.ID, domain.AuthzPrincipalTypeSKProj, project.ID, false)
	require.NoError(t, err)
	require.NotEmpty(t, setupAsgns)

	queryRoleAssignments := func(t *testing.T, req *api.QueryRoleAssignmentsRequest) *api.QueryRoleAssignmentsResponse {
		t.Helper()
		resp, err := client.QueryRoleAssignments(t.Context(), req, params)
		require.NoError(t, err)
		require.IsType(t, &api.QueryRoleAssignmentsResponse{}, resp, helpers.MustMarshal(t, resp))
		return resp.(*api.QueryRoleAssignmentsResponse)
	}
	byID := func(roleAssignments []api.RoleAssignment) map[string]api.RoleAssignment {
		out := make(map[string]api.RoleAssignment, len(roleAssignments))
		for _, g := range roleAssignments {
			out[g.ID] = g
		}
		return out
	}

	page := queryRoleAssignments(t, &api.QueryRoleAssignmentsRequest{})
	got := byID(page.RoleAssignments)
	require.Contains(t, got, userRoleAssignment.ID)
	require.Contains(t, got, teamRoleAssignment.ID)
	require.Contains(t, got, expiredAsgn.ID)
	assert.NotContains(t, got, revokedRoleAssignment.ID)
	assert.NotContains(t, got, setupAsgns[0].ID)
	assert.NotContains(t, got, owning.ID)

	listedUser := got[userRoleAssignment.ID]
	require.True(t, listedUser.User.IsSet())
	assert.Equal(t, api.UserID(userID), listedUser.User.Value.UserID)
	assert.True(t, listedUser.User.Value.Identifier.IsSet())
	assert.Equal(t, "email", listedUser.User.Value.IdentifierProperty.Or(""))
	assert.False(t, listedUser.Team.IsSet())
	assert.False(t, listedUser.User.Value.Schema.IsSet())

	listedTeam := got[teamRoleAssignment.ID]
	require.True(t, listedTeam.Team.IsSet())
	assert.Equal(t, team.ID, listedTeam.Team.Value.TeamID)
	assert.Equal(t, team.Name, listedTeam.Team.Value.Name.Or(""))
	assert.False(t, listedTeam.User.IsSet())
	assert.False(t, listedTeam.Team.Value.Status.IsSet())

	getUser, err := client.GetRoleAssignment(t.Context(), getParams(userRoleAssignment.ID))
	require.NoError(t, err)
	gotUser, ok := getUser.(*api.RoleAssignment)
	require.True(t, ok, helpers.MustMarshal(t, getUser))
	assert.Equal(t, listedUser.ID, gotUser.ID)
	assert.Equal(t, listedUser.User, gotUser.User)
	assert.Equal(t, listedUser.Team, gotUser.Team)
	assert.False(t, gotUser.User.Value.Schema.IsSet())

	getTeam, err := client.GetRoleAssignment(t.Context(), getParams(teamRoleAssignment.ID))
	require.NoError(t, err)
	gotTeam, ok := getTeam.(*api.RoleAssignment)
	require.True(t, ok, helpers.MustMarshal(t, getTeam))
	assert.Equal(t, listedTeam.ID, gotTeam.ID)
	assert.Equal(t, listedTeam.Team, gotTeam.Team)

	getExpired, err := client.GetRoleAssignment(t.Context(), getParams(expiredAsgn.ID))
	require.NoError(t, err)
	gotExpired, ok := getExpired.(*api.RoleAssignment)
	require.True(t, ok, helpers.MustMarshal(t, getExpired))
	assert.Equal(t, expiredAsgn.ID, gotExpired.ID)
	assert.True(t, gotExpired.ExpiresAt.IsSet())

	usersOnly := queryRoleAssignments(t, &api.QueryRoleAssignmentsRequest{
		Filter: []api.QueryRoleAssignmentsRequestFilterItem{{
			Field:     api.RoleAssignmentFilterFieldUserID,
			Operation: api.FilterOperationEquals,
			Value:     api.NewOptFilterValue(api.NewStringFilterValue(userID)),
		}},
	})
	require.Len(t, usersOnly.RoleAssignments, 1)
	require.True(t, usersOnly.RoleAssignments[0].User.IsSet())
	assert.Equal(t, api.UserID(userID), usersOnly.RoleAssignments[0].User.Value.UserID)

	teamsOnly := queryRoleAssignments(t, &api.QueryRoleAssignmentsRequest{
		Filter: []api.QueryRoleAssignmentsRequestFilterItem{{
			Field:     api.RoleAssignmentFilterFieldTeamID,
			Operation: api.FilterOperationEquals,
			Value:     api.NewOptFilterValue(api.NewStringFilterValue(team.ID)),
		}},
	})
	require.Len(t, teamsOnly.RoleAssignments, 1)
	require.True(t, teamsOnly.RoleAssignments[0].Team.IsSet())
	assert.Equal(t, team.ID, teamsOnly.RoleAssignments[0].Team.Value.TeamID)

	t.Run("401 without token", func(t *testing.T) {
		anon, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		resp, err := anon.QueryRoleAssignments(t.Context(), &api.QueryRoleAssignmentsRequest{}, params)
		require.NoError(t, err)
		require.IsType(t, &api.UnauthorizedResponse{}, resp, helpers.MustMarshal(t, resp))
	})

	t.Run("403 without operator project.write", func(t *testing.T) {
		denied, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetScopedTokenOnApiClient(t, denied, project, "project.read")
		resp, err := denied.QueryRoleAssignments(t.Context(), &api.QueryRoleAssignmentsRequest{}, params)
		require.NoError(t, err)
		require.IsType(t, &api.QueryRoleAssignmentsForbidden{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("auth.permission_denied"), api.ErrorCode(resp.(*api.QueryRoleAssignmentsForbidden).Type))
	})
}

func TestRoleAssignmentQueryExpand(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	claimProject(t, project.ID)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	platformClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, platformClient, platform)

	params := api.QueryRoleAssignmentsParams{ProjectID: api.ProjectID(project.ID)}
	createParams := api.CreateRoleAssignmentParams{ProjectID: api.ProjectID(project.ID)}
	expandPrincipal := []api.RoleAssignmentExpand{api.RoleAssignmentExpandPrincipal}

	userID := harness.CreateUserWithTeam(t, platform.ID)
	userRoleAssignmentResp, err := client.CreateRoleAssignment(t.Context(), userIDRoleAssignment(userID, api.CreateRoleAssignmentRequestRoleViewer), createParams)
	require.NoError(t, err)
	userRoleAssignment, ok := userRoleAssignmentResp.(*api.RoleAssignment)
	require.True(t, ok, helpers.MustMarshal(t, userRoleAssignmentResp))

	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: platform.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)
	teamRoleAssignmentResp, err := client.CreateRoleAssignment(t.Context(), teamIDRoleAssignment(team.ID, api.CreateRoleAssignmentRequestRoleEditor), createParams)
	require.NoError(t, err)
	teamRoleAssignment, ok := teamRoleAssignmentResp.(*api.RoleAssignment)
	require.True(t, ok, helpers.MustMarshal(t, teamRoleAssignmentResp))

	deletedUserID := harness.CreateUserWithTeam(t, platform.ID)
	deletedRoleAssignmentResp, err := client.CreateRoleAssignment(t.Context(), userIDRoleAssignment(deletedUserID, api.CreateRoleAssignmentRequestRoleAdmin), createParams)
	require.NoError(t, err)
	deletedRoleAssignment, ok := deletedRoleAssignmentResp.(*api.RoleAssignment)
	require.True(t, ok, helpers.MustMarshal(t, deletedRoleAssignmentResp))
	require.NoError(t, harness.EnsureServiceDB(t).Statements().DeleteUserByID(t.Context(), platform.ID, deletedUserID))

	revokedUserID := harness.CreateUserWithTeam(t, platform.ID)
	revokedRoleAssignmentResp, err := client.CreateRoleAssignment(t.Context(), userIDRoleAssignment(revokedUserID, api.CreateRoleAssignmentRequestRoleAdmin), createParams)
	require.NoError(t, err)
	revokedRoleAssignment, ok := revokedRoleAssignmentResp.(*api.RoleAssignment)
	require.True(t, ok, helpers.MustMarshal(t, revokedRoleAssignmentResp))
	// The user holds admin on the project, which the platform project's own
	// secret does not: an operator deletes them (ADR 094 §4).
	delUser, err := operatorSessionClient(t).DeleteUser(t.Context(), api.DeleteUserParams{ProjectID: api.ProjectID(platform.ID), UserID: api.UserID(revokedUserID)})
	require.NoError(t, err)
	require.IsType(t, &api.DeleteUserNoContent{}, delUser, helpers.MustMarshal(t, delUser))

	// The project's own secret may not expand (ADR 059 amendment); a platform
	// user with read on both projects may.
	reader := platformReader(t, project.ID)
	queryRoleAssignments := func(t *testing.T, req *api.QueryRoleAssignmentsRequest) *api.QueryRoleAssignmentsResponse {
		t.Helper()
		resp, err := reader.QueryRoleAssignments(t.Context(), req, params)
		require.NoError(t, err)
		require.IsType(t, &api.QueryRoleAssignmentsResponse{}, resp, helpers.MustMarshal(t, resp))
		return resp.(*api.QueryRoleAssignmentsResponse)
	}
	byID := func(roleAssignments []api.RoleAssignment) map[string]api.RoleAssignment {
		out := make(map[string]api.RoleAssignment, len(roleAssignments))
		for _, g := range roleAssignments {
			out[g.ID] = g
		}
		return out
	}

	page := queryRoleAssignments(t, &api.QueryRoleAssignmentsRequest{Expand: expandPrincipal})
	got := byID(page.RoleAssignments)
	require.Contains(t, got, userRoleAssignment.ID)
	require.Contains(t, got, teamRoleAssignment.ID)
	require.Contains(t, got, deletedRoleAssignment.ID)
	assert.NotContains(t, got, revokedRoleAssignment.ID, "deleting the user through the API revokes their role assignment")

	listedUser := got[userRoleAssignment.ID]
	require.True(t, listedUser.User.IsSet())
	require.True(t, listedUser.User.Value.Schema.IsSet())
	require.True(t, listedUser.User.Value.Metadata.IsSet())
	getUser, err := platformClient.GetUser(t.Context(), api.GetUserParams{ProjectID: platformClient.ProjectID(t), UserID: api.UserID(userID)})
	require.NoError(t, err)
	wantUser, ok := getUser.(*api.User)
	require.True(t, ok, helpers.MustMarshal(t, getUser))
	assert.Equal(t, wantUser.Schema, listedUser.User.Value.Schema.Value)
	assert.Equal(t, wantUser.Attributes, listedUser.User.Value.Attributes.Value)
	assert.Equal(t, wantUser.Metadata.Status, listedUser.User.Value.Metadata.Value.Status)

	listedTeam := got[teamRoleAssignment.ID]
	require.True(t, listedTeam.Team.IsSet())
	require.True(t, listedTeam.Team.Value.Status.IsSet())
	getTeam, err := platformClient.GetTeam(t.Context(), api.GetTeamParams{ProjectID: platformClient.ProjectID(t), TeamID: api.TeamID(team.ID)})
	require.NoError(t, err)
	wantTeam, ok := getTeam.(*api.TeamResponse)
	require.True(t, ok, helpers.MustMarshal(t, getTeam))
	assert.Equal(t, wantTeam.Status, listedTeam.Team.Value.Status.Value)
	assert.Equal(t, wantTeam.CreatedAt, listedTeam.Team.Value.CreatedAt.Value)
	assert.Equal(t, wantTeam.UpdatedAt, listedTeam.Team.Value.UpdatedAt.Value)

	listedDeleted := got[deletedRoleAssignment.ID]
	require.True(t, listedDeleted.User.IsSet())
	assert.Equal(t, api.UserID(deletedUserID), listedDeleted.User.Value.UserID)
	assert.False(t, listedDeleted.User.Value.Schema.IsSet())

	withoutExpand := queryRoleAssignments(t, &api.QueryRoleAssignmentsRequest{Limit: api.NewOptLimit(1)})
	withExpand := queryRoleAssignments(t, &api.QueryRoleAssignmentsRequest{
		Limit:  api.NewOptLimit(1),
		Expand: expandPrincipal,
	})
	assert.Equal(t, withoutExpand.NextPageToken, withExpand.NextPageToken)
	require.True(t, withoutExpand.NextPageToken.IsSet())
	token := withoutExpand.NextPageToken.Value
	followWithout := queryRoleAssignments(t, &api.QueryRoleAssignmentsRequest{
		Limit:     api.NewOptLimit(1),
		PageToken: api.NewOptNilPageToken(token),
	})
	followWith := queryRoleAssignments(t, &api.QueryRoleAssignmentsRequest{
		Limit:     api.NewOptLimit(1),
		PageToken: api.NewOptNilPageToken(token),
		Expand:    expandPrincipal,
	})
	require.Len(t, followWithout.RoleAssignments, 1)
	require.Len(t, followWith.RoleAssignments, 1)
	assert.Equal(t, followWithout.RoleAssignments[0].ID, followWith.RoleAssignments[0].ID)
	assert.False(t, followWithout.RoleAssignments[0].User.Value.Schema.IsSet() || followWithout.RoleAssignments[0].Team.Value.Status.IsSet())
	assert.True(t, followWith.RoleAssignments[0].User.Value.Schema.IsSet() || followWith.RoleAssignments[0].Team.Value.Status.IsSet())

	t.Run("unknown expand is 400", func(t *testing.T) {
		body := `{"expand":["nope"]}`
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
			harness.APIBaseURL(t)+"/projects/"+url.QueryEscape(project.ID)+"/role_assignments/query",
			strings.NewReader(body),
		)
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+client.Token())
		resp, err := harness.EnsureHttpClient(t).Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))
		details := helpers.MustUnmarshal[api.ErrorDetails](t, raw)
		assert.Equal(t, api.ErrorCode("req.invalid"), details.Code)
	})

	t.Run("403 project.read-only with expand", func(t *testing.T) {
		denied, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetScopedTokenOnApiClient(t, denied, project, "project.read")
		resp, err := denied.QueryRoleAssignments(t.Context(), &api.QueryRoleAssignmentsRequest{Expand: expandPrincipal}, params)
		require.NoError(t, err)
		require.IsType(t, &api.QueryRoleAssignmentsForbidden{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("auth.permission_denied"), api.ErrorCode(resp.(*api.QueryRoleAssignmentsForbidden).Type))
	})

	t.Run("project secret expand is 403", func(t *testing.T) {
		resp, err := client.QueryRoleAssignments(t.Context(), &api.QueryRoleAssignmentsRequest{Expand: expandPrincipal}, params)
		require.NoError(t, err)
		require.IsType(t, &api.QueryRoleAssignmentsForbidden{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("auth.permission_denied"), api.ErrorCode(resp.(*api.QueryRoleAssignmentsForbidden).Type))

		getResp, err := client.GetRoleAssignment(t.Context(), api.GetRoleAssignmentParams{
			RoleAssignmentID: userRoleAssignment.ID,
			ProjectID:        api.ProjectID(project.ID),
			Expand:           expandPrincipal,
		})
		require.NoError(t, err)
		require.IsType(t, &api.GetRoleAssignmentForbidden{}, getResp, helpers.MustMarshal(t, getResp))
		assert.Equal(t, api.ErrorCode("auth.permission_denied"), api.ErrorCode(getResp.(*api.GetRoleAssignmentForbidden).Type))
	})

	t.Run("GET expand inlines extras", func(t *testing.T) {
		getResp, err := reader.GetRoleAssignment(t.Context(), api.GetRoleAssignmentParams{
			RoleAssignmentID: userRoleAssignment.ID,
			ProjectID:        api.ProjectID(project.ID),
			Expand:           expandPrincipal,
		})
		require.NoError(t, err)
		got, ok := getResp.(*api.RoleAssignment)
		require.True(t, ok, helpers.MustMarshal(t, getResp))
		require.True(t, got.User.IsSet())
		assert.True(t, got.User.Value.Schema.IsSet())
		assert.True(t, got.User.Value.Metadata.IsSet())
	})
}

func roleAssignmentByID(t *testing.T, roleAssignments []api.RoleAssignment, id string) api.RoleAssignment {
	t.Helper()
	for _, g := range roleAssignments {
		if g.ID == id {
			return g
		}
	}
	t.Fatalf("role assignment %s not in page %s", id, helpers.MustMarshal(t, roleAssignments))
	return api.RoleAssignment{}
}

func assertRoleAssignmentNotFound(t *testing.T, resp any) {
	t.Helper()
	switch v := resp.(type) {
	case *api.CreateRoleAssignmentNotFound:
		assert.Equal(t, api.ErrorCode("role_assignment.not_found"), api.ErrorCode(v.Type))
	case *api.GetRoleAssignmentNotFound:
		assert.Equal(t, api.ErrorCode("role_assignment.not_found"), api.ErrorCode(v.Type))
	case *api.DeleteRoleAssignmentNotFound:
		assert.Equal(t, api.ErrorCode("role_assignment.not_found"), api.ErrorCode(v.Type))
	case *api.QueryRoleAssignmentsNotFound:
		require.True(t, v.IsRoleAssignmentNotFound(), helpers.MustMarshal(t, resp))
		assert.Equal(t, "role_assignment.not_found", v.RoleAssignmentNotFound.Code)
	default:
		t.Fatalf("want role_assignment.not_found, got %T %s", resp, helpers.MustMarshal(t, resp))
	}
}

func assertCreateRoleAssignmentReqInvalid(t *testing.T, token, projectID, body string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		harness.APIBaseURL(t)+"/projects/"+url.QueryEscape(projectID)+"/role_assignments",
		strings.NewReader(body),
	)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := harness.EnsureHttpClient(t).Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))
	details := helpers.MustUnmarshal[api.ErrorDetails](t, raw)
	assert.Equal(t, api.ErrorCode("req.invalid"), details.Code)
}

func assertRoleAssignmentPrincipalNotFound(t *testing.T, resp any) {
	t.Helper()
	nf, ok := resp.(*api.CreateRoleAssignmentNotFound)
	require.True(t, ok, helpers.MustMarshal(t, resp))
	assert.Equal(t, api.ErrorCode("role_assignment.principal_not_found"), api.ErrorCode(nf.Type))
}

func assertRoleAssignmentAlreadyExists(t *testing.T, resp any) {
	t.Helper()
	conflict, ok := resp.(*api.CreateRoleAssignmentConflict)
	require.True(t, ok, helpers.MustMarshal(t, resp))
	assert.Equal(t, api.ErrorCode("role_assignment.already_exists"), api.ErrorCode(conflict.Type))
}

func TestRoleAssignmentSessionCaller(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	claimProject(t, project.ID)

	operatorID := harness.CreateUserWithTeam(t, platform.ID)
	harness.SeedProjectAdmin(t, project.ID, operatorID)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	client.SetSessionToken(platformSessionCookie(t, operatorID).Value)

	subjectID := harness.CreateUserWithTeam(t, platform.ID)
	params := api.CreateRoleAssignmentParams{ProjectID: api.ProjectID(project.ID)}

	createResp, err := client.CreateRoleAssignment(t.Context(), userIDRoleAssignment(subjectID, api.CreateRoleAssignmentRequestRoleViewer), params)
	require.NoError(t, err)
	created, ok := createResp.(*api.RoleAssignment)
	require.True(t, ok, helpers.MustMarshal(t, createResp))
	assert.Equal(t, project.ID, created.ProjectID)
	require.True(t, created.User.IsSet())
	assert.Equal(t, api.UserID(subjectID), created.User.Value.UserID)

	getResp, err := client.GetRoleAssignment(t.Context(), api.GetRoleAssignmentParams{
		RoleAssignmentID: created.ID,
		ProjectID:        api.ProjectID(project.ID),
	})
	require.NoError(t, err)
	got, ok := getResp.(*api.RoleAssignment)
	require.True(t, ok, helpers.MustMarshal(t, getResp))
	assert.Equal(t, created.ID, got.ID)

	queryParams := api.QueryRoleAssignmentsParams{ProjectID: api.ProjectID(project.ID)}
	listResp, err := client.QueryRoleAssignments(t.Context(), &api.QueryRoleAssignmentsRequest{}, queryParams)
	require.NoError(t, err)
	listed, ok := listResp.(*api.QueryRoleAssignmentsResponse)
	require.True(t, ok, helpers.MustMarshal(t, listResp))
	listedRoleAssignment := roleAssignmentByID(t, listed.RoleAssignments, created.ID)
	assert.False(t, listedRoleAssignment.User.Value.Schema.IsSet())

	// Admin on the project is not read on the platform project, where the
	// subject's profile lives.
	expandResp, err := client.QueryRoleAssignments(t.Context(), &api.QueryRoleAssignmentsRequest{
		Expand: []api.RoleAssignmentExpand{api.RoleAssignmentExpandPrincipal},
	}, queryParams)
	require.NoError(t, err)
	require.IsType(t, &api.QueryRoleAssignmentsForbidden{}, expandResp, helpers.MustMarshal(t, expandResp))
	assert.Equal(t, api.ErrorCode("auth.permission_denied"), api.ErrorCode(expandResp.(*api.QueryRoleAssignmentsForbidden).Type))

	delResp, err := client.DeleteRoleAssignment(t.Context(), api.DeleteRoleAssignmentParams{
		RoleAssignmentID: created.ID,
		ProjectID:        api.ProjectID(project.ID),
	})
	require.NoError(t, err)
	require.IsType(t, &api.DeleteRoleAssignmentNoContent{}, delResp, helpers.MustMarshal(t, delResp))

	t.Run("editor cannot mint role assignments", func(t *testing.T) {
		t.Parallel()
		// Creating a role assignment is an admin check: a role assignment can carry any role up to
		// admin, so an editor minting one could escalate (for instance, admin
		// to a team it belongs to, which the self-assignment rule does not cover).
		editorID := harness.CreateUserWithTeam(t, platform.ID)
		harness.SeedProjectEditor(t, project.ID, editorID)
		editor, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		editor.SetSessionToken(platformSessionCookie(t, editorID).Value)

		// The check runs before the body is read, so the requested relation
		// cannot change the answer; one request proves the gate.
		resp, err := editor.CreateRoleAssignment(t.Context(), userIDRoleAssignment(harness.CreateUserWithTeam(t, platform.ID), api.CreateRoleAssignmentRequestRoleViewer), params)
		require.NoError(t, err)
		forbidden, ok := resp.(*api.CreateRoleAssignmentForbidden)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode(domain.ErrPermissionDenied().Code), api.ErrorCode(forbidden.Type))

		// Reading role assignments stays open to an editor.
		queryResp, err := editor.QueryRoleAssignments(t.Context(), &api.QueryRoleAssignmentsRequest{}, api.QueryRoleAssignmentsParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.QueryRoleAssignmentsResponse{}, queryResp, helpers.MustMarshal(t, queryResp))
	})

	t.Run("no foothold is not found", func(t *testing.T) {
		t.Parallel()
		strangerID := harness.CreateUserWithTeam(t, platform.ID)
		stranger, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		stranger.SetSessionToken(platformSessionCookie(t, strangerID).Value)
		resp, err := stranger.CreateRoleAssignment(t.Context(), userIDRoleAssignment(harness.CreateUserWithTeam(t, platform.ID), api.CreateRoleAssignmentRequestRoleViewer), params)
		require.NoError(t, err)
		assertRoleAssignmentNotFound(t, resp)

		queryResp, err := stranger.QueryRoleAssignments(t.Context(), &api.QueryRoleAssignmentsRequest{
			Expand: []api.RoleAssignmentExpand{api.RoleAssignmentExpandPrincipal},
		}, api.QueryRoleAssignmentsParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		assertRoleAssignmentNotFound(t, queryResp)
	})
}

// TestRoleAssignmentAnonymousProjectCannotReadPlatformUser follows zitadel/nextgen#2653
// step by step: a project created without a credential assigns a role to a platform user
// with the secret the create answered, then reads that user. Granting needs a
// claimed project (ADR 054 §4 amendment), and once claimed the project reads
// the role assignment's label only: the profile needs read on the platform project
// (ADR 059 amendment).
func TestRoleAssignmentAnonymousProjectCannotReadPlatformUser(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	platformClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, platformClient, platform)

	anonymous, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	created, err := anonymous.CreateProject(t.Context(), &api.CreateProjectRequest{Name: helpers.ProjectName()})
	require.NoError(t, err)
	project, ok := created.(*api.CreateProjectResponse)
	require.True(t, ok, helpers.MustMarshal(t, created))
	harness.CleanupProject(t, project.ID)
	// The secret from the response body: what whoever created the project holds.
	attacker, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	attacker.SetToken(project.ProjectSecret)

	// A schema that designates a display, so the label carries one as well as
	// the identifier; the seeded default designates no display properties.
	// It stays in the shared platform project after the test: a release
	// another test deploys there may pin it.
	suffix := strings.ToLower(helpers.RandString(8))
	displaySchema := harness.CreateUserSchema(t, platform, `{
		"title": "GrantLabelSchema",
		"metaSchema": "https://test.example.schemas.com/schemas/user-schema.json",
		"$id": "https://role-assignment-label-`+suffix+`.example.com/schemas/human-user.json",
		"kind": "user-schema",
		"objectType": "role-assignment-label-`+suffix+`",
		"type": "object",
		"x-identifier": "email",
		"x-display": ["givenName", "familyName"],
		"x-auth-methods": {"password": {"enabled": true}},
		"properties": {
			"email": {"type": "string", "format": "email", "x-unique": "project"},
			"givenName": {"type": "string"},
			"familyName": {"type": "string"}
		}
	}`)
	var createUser api.CreateUserRequest
	require.NoError(t, createUser.UnmarshalJSON([]byte(helpers.MustMarshal(t, map[string]any{
		"schema": displaySchema,
		"attributes": map[string]any{
			"email":      helpers.RandString(8) + "@example.com",
			"givenName":  "Ada",
			"familyName": "Lovelace",
		},
	}))))
	createdUser, err := platformClient.CreateUser(t.Context(), &createUser, api.CreateUserParams{ProjectID: api.ProjectID(platform.ID)})
	require.NoError(t, err)
	createdTarget, ok := createdUser.(*api.User)
	require.True(t, ok, helpers.MustMarshal(t, createdUser))
	targetID := string(createdTarget.ID)
	t.Cleanup(func() {
		stmts := harness.EnsureServiceDB(t).Statements()
		_ = stmts.DeleteUserByID(context.Background(), platform.ID, targetID)
	})
	targetResp, err := platformClient.GetUser(t.Context(), api.GetUserParams{ProjectID: api.ProjectID(platform.ID), UserID: api.UserID(targetID)})
	require.NoError(t, err)
	target, ok := targetResp.(*api.User)
	require.True(t, ok, helpers.MustMarshal(t, targetResp))
	require.True(t, target.Identifier.IsSet())
	require.True(t, target.Display.IsSet())
	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: platform.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := harness.EnsureServiceDB(t).Statements().DeactivateTeam(context.Background(), platform.ID, team.ID)
		assert.NoError(t, err)
	})

	createParams := api.CreateRoleAssignmentParams{ProjectID: api.ProjectID(project.ID)}
	getParams := func(id string, expand ...api.RoleAssignmentExpand) api.GetRoleAssignmentParams {
		return api.GetRoleAssignmentParams{RoleAssignmentID: id, ProjectID: api.ProjectID(project.ID), Expand: expand}
	}
	queryParams := api.QueryRoleAssignmentsParams{ProjectID: api.ProjectID(project.ID)}
	expandPrincipal := []api.RoleAssignmentExpand{api.RoleAssignmentExpandPrincipal}

	t.Run("an unclaimed project cannot assign a role to a platform principal", func(t *testing.T) {
		for name, req := range map[string]*api.CreateRoleAssignmentRequest{
			"user_id":    userIDRoleAssignment(targetID, api.CreateRoleAssignmentRequestRoleViewer),
			"identifier": userIdentifierRoleAssignment(target.Identifier.Value, api.CreateRoleAssignmentRequestRoleViewer),
			"team_id":    teamIDRoleAssignment(team.ID, api.CreateRoleAssignmentRequestRoleViewer),
			"team name":  teamNameRoleAssignment(team.Name, api.CreateRoleAssignmentRequestRoleViewer),
		} {
			resp, err := attacker.CreateRoleAssignment(t.Context(), req, createParams)
			require.NoError(t, err)
			forbidden, ok := resp.(*api.CreateRoleAssignmentForbidden)
			if assert.True(t, ok, "%s: %s", name, helpers.MustMarshal(t, resp)) {
				assert.Equal(t, api.ErrorCode("role_assignment.project_unclaimed"), api.ErrorCode(forbidden.Type), name)
			}
		}
	})

	// Claimed the way claim/complete leaves it: an owning team from the
	// platform project.
	claimProject(t, project.ID)

	createResp, err := attacker.CreateRoleAssignment(t.Context(), userIDRoleAssignment(targetID, api.CreateRoleAssignmentRequestRoleEditor), createParams)
	require.NoError(t, err)
	roleAssignment, ok := createResp.(*api.RoleAssignment)
	require.True(t, ok, helpers.MustMarshal(t, createResp))

	assertLabelOnly := func(t *testing.T, got api.RoleAssignment) {
		t.Helper()
		require.True(t, got.User.IsSet(), helpers.MustMarshal(t, got))
		user := got.User.Value
		assert.Equal(t, api.UserID(targetID), user.UserID)
		assert.Equal(t, target.Identifier, user.Identifier)
		assert.Equal(t, target.Display, user.Display)
		assert.False(t, user.Schema.IsSet())
		assert.False(t, user.Attributes.IsSet())
		assert.False(t, user.Metadata.IsSet())
	}

	t.Run("the project secret reads the label only", func(t *testing.T) {
		getResp, err := attacker.GetRoleAssignment(t.Context(), getParams(roleAssignment.ID))
		require.NoError(t, err)
		got, ok := getResp.(*api.RoleAssignment)
		require.True(t, ok, helpers.MustMarshal(t, getResp))
		assertLabelOnly(t, *got)

		listed := roleAssignmentsForUser(t, attacker, project.ID, targetID)
		require.Len(t, listed, 1)
		assertLabelOnly(t, listed[0])
	})

	t.Run("the project secret cannot expand the principal", func(t *testing.T) {
		getResp, err := attacker.GetRoleAssignment(t.Context(), getParams(roleAssignment.ID, expandPrincipal...))
		require.NoError(t, err)
		forbidden, ok := getResp.(*api.GetRoleAssignmentForbidden)
		if assert.True(t, ok, helpers.MustMarshal(t, getResp)) {
			assert.Equal(t, api.ErrorCode("auth.permission_denied"), api.ErrorCode(forbidden.Type))
		}

		queryResp, err := attacker.QueryRoleAssignments(t.Context(), &api.QueryRoleAssignmentsRequest{Expand: expandPrincipal}, queryParams)
		require.NoError(t, err)
		queryForbidden, ok := queryResp.(*api.QueryRoleAssignmentsForbidden)
		if assert.True(t, ok, helpers.MustMarshal(t, queryResp)) {
			assert.Equal(t, api.ErrorCode("auth.permission_denied"), api.ErrorCode(queryForbidden.Type))
		}
	})

	t.Run("the project secret cannot read the user", func(t *testing.T) {
		userResp, err := attacker.GetUser(t.Context(), api.GetUserParams{ProjectID: api.ProjectID(project.ID), UserID: api.UserID(targetID)})
		require.NoError(t, err)
		notFound, ok := userResp.(*api.GetUserNotFound)
		require.True(t, ok, helpers.MustMarshal(t, userResp))
		assert.Equal(t, api.ErrorCode("user.not_found"), api.ErrorCode(notFound.Type))

		queryResp, err := attacker.QueryUsers(t.Context(), &api.QueryUsersRequest{}, api.QueryUsersParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		listed, ok := queryResp.(*api.QueryUsersResponse)
		require.True(t, ok, helpers.MustMarshal(t, queryResp))
		for _, u := range listed.Users {
			assert.NotEqual(t, targetID, userID(t, u))
		}
	})

	t.Run("a session with read on the platform project expands", func(t *testing.T) {
		reader := platformReader(t, project.ID)
		getResp, err := reader.GetRoleAssignment(t.Context(), getParams(roleAssignment.ID, expandPrincipal...))
		require.NoError(t, err)
		got, ok := getResp.(*api.RoleAssignment)
		require.True(t, ok, helpers.MustMarshal(t, getResp))
		require.True(t, got.User.IsSet())
		assert.Equal(t, target.Schema, got.User.Value.Schema.Value)
		assert.Equal(t, target.Attributes, got.User.Value.Attributes.Value)
	})

	t.Run("a session without read on the platform project gets the label only", func(t *testing.T) {
		operatorID := harness.CreateUserWithTeam(t, platform.ID)
		cleanupPlatformUserAndTeam(t, operatorID)
		harness.SeedProjectAdmin(t, project.ID, operatorID)
		operator := sessionClientForUser(t, operatorID)

		getResp, err := operator.GetRoleAssignment(t.Context(), getParams(roleAssignment.ID, expandPrincipal...))
		require.NoError(t, err)
		forbidden, ok := getResp.(*api.GetRoleAssignmentForbidden)
		if assert.True(t, ok, helpers.MustMarshal(t, getResp)) {
			assert.Equal(t, api.ErrorCode("auth.permission_denied"), api.ErrorCode(forbidden.Type))
		}

		listed := roleAssignmentsForUser(t, operator, project.ID, targetID)
		require.Len(t, listed, 1)
		assertLabelOnly(t, listed[0])
	})
}
