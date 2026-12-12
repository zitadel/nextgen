//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	api "go.zitadel.com/zitadel/v5/api"
)

// Membership in the team that holds a project gives nothing on it by itself
// (ADR 099 §2): a role on the team does. Removing the member ends the roles
// they hold on the team, and adding them again does not bring those back.
func TestTeamMembership(t *testing.T) {
	t.Parallel()
	f := newLastOwnerFixture(t)
	team := createLastOwnerTeam(t, f.platform.ID, platformMember(t, f.platform.ID))
	cleanupPlatformTeam(t, f.platform.ID, team.ID)
	harness.SeedOwningTeam(t, f.customer.ID, team.ID)

	userID := platformMember(t, f.platform.ID)
	member, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	member.SetSessionToken(platformSessionCookie(t, userID).Value)
	readsProject := func(t *testing.T) bool {
		t.Helper()
		resp, err := member.GetProject(t.Context(), api.GetProjectParams{ProjectID: api.ProjectID(f.customer.ID)})
		require.NoError(t, err)
		_, ok := resp.(*api.ProjectDetailResponse)
		return ok
	}
	require.False(t, readsProject(t), "not a member yet")

	// The team holds the customer's project now, so a member is added by one
	// of its admins or a platform admin (ADR 099 §2).
	added := addTeamMember(t, f.operatorClient, f.platform.ID, team.ID, userID)
	assert.Equal(t, team.ID, added.TeamID)
	assert.Equal(t, userID, added.UserID)
	assert.Equal(t, api.TeamMembershipStatusActive, added.Status)
	assert.False(t, readsProject(t), "membership alone gives nothing on the team's projects")

	again := addTeamMember(t, f.operatorClient, f.platform.ID, team.ID, userID)
	assert.Equal(t, added, again, "adding an active member changes nothing")

	harness.SeedTeamRole(t, f.platform.ID, team.ID, userID, domain.ProjectRoleViewer)
	assert.True(t, readsProject(t), "a team viewer reads the team's projects")

	removeTeamMember(t, f.operatorClient, f.platform.ID, team.ID, userID)
	assert.False(t, readsProject(t), "removing the member ends their roles on the team")
	removeTeamMember(t, f.operatorClient, f.platform.ID, team.ID, userID)

	readded := addTeamMember(t, f.operatorClient, f.platform.ID, team.ID, userID)
	assert.Equal(t, added.CreatedAt, readded.CreatedAt, "adding the user again keeps created_at")
	assert.False(t, readsProject(t), "adding the user again does not bring their roles back")
}

func TestTeamMembershipRefusals(t *testing.T) {
	t.Parallel()

	t.Run("a deactivated team takes no member and removes as a no-op", func(t *testing.T) {
		t.Parallel()
		f := newLastOwnerFixture(t)
		team := createLastOwnerTeam(t, f.platform.ID)
		cleanupPlatformTeam(t, f.platform.ID, team.ID)
		userID := platformMember(t, f.platform.ID)
		addTeamMember(t, f.platformClient, f.platform.ID, team.ID, userID)
		deactivated, err := f.platformClient.DeactivateTeam(t.Context(), api.DeactivateTeamParams{ProjectID: f.platformClient.ProjectID(t), TeamID: api.TeamID(team.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.DeactivateTeamNoContent{}, deactivated, helpers.MustMarshal(t, deactivated))

		resp, err := f.platformClient.CreateTeamMembership(t.Context(),
			&api.CreateTeamMembershipRequest{UserID: api.UserID(platformMember(t, f.platform.ID))},
			api.CreateTeamMembershipParams{ProjectID: f.platformClient.ProjectID(t), TeamID: api.TeamID(team.ID)})
		require.NoError(t, err)
		notFound, ok := resp.(*api.CreateTeamMembershipNotFound)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("team.team_not_found"), api.ErrorCode(notFound.Type))

		removeTeamMember(t, f.platformClient, f.platform.ID, team.ID, userID)
	})

	t.Run("a user of another project is not found", func(t *testing.T) {
		t.Parallel()
		f := newLastOwnerFixture(t)
		team := createLastOwnerTeam(t, f.platform.ID)
		cleanupPlatformTeam(t, f.platform.ID, team.ID)
		userID := harness.CreateUserWithTeam(t, f.customer.ID)

		added, err := f.platformClient.CreateTeamMembership(t.Context(),
			&api.CreateTeamMembershipRequest{UserID: api.UserID(userID)},
			api.CreateTeamMembershipParams{ProjectID: f.platformClient.ProjectID(t), TeamID: api.TeamID(team.ID)})
		require.NoError(t, err)
		addNotFound, ok := added.(*api.CreateTeamMembershipNotFound)
		require.True(t, ok, helpers.MustMarshal(t, added))
		assert.Equal(t, api.ErrorCode("user.not_found"), api.ErrorCode(addNotFound.Type))

		removed, err := f.platformClient.DeleteTeamMembership(t.Context(), api.DeleteTeamMembershipParams{ProjectID: f.platformClient.ProjectID(t), TeamID: api.TeamID(team.ID), UserID: api.UserID(userID)})
		require.NoError(t, err)
		removeNotFound, ok := removed.(*api.DeleteTeamMembershipNotFound)
		require.True(t, ok, helpers.MustMarshal(t, removed))
		assert.Equal(t, api.ErrorCode("user.not_found"), api.ErrorCode(removeNotFound.Type))
	})

	t.Run("a user who is not active is refused", func(t *testing.T) {
		t.Parallel()
		f := newLastOwnerFixture(t)
		team := createLastOwnerTeam(t, f.platform.ID)
		cleanupPlatformTeam(t, f.platform.ID, team.ID)
		userID := platformMember(t, f.platform.ID)
		require.NoError(t, harness.EnsureServiceDB(t).Statements().DeactivateUser(t.Context(), f.platform.ID, userID))

		resp, err := f.platformClient.CreateTeamMembership(t.Context(),
			&api.CreateTeamMembershipRequest{UserID: api.UserID(userID)},
			api.CreateTeamMembershipParams{ProjectID: f.platformClient.ProjectID(t), TeamID: api.TeamID(team.ID)})
		require.NoError(t, err)
		conflict, ok := resp.(*api.CreateTeamMembershipConflict)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("team.user_not_active"), api.ErrorCode(conflict.Type))
	})
}

func addTeamMember(t *testing.T, client *helpers.ApiClient, projectID, teamID, userID string) *api.TeamMembership {
	t.Helper()
	resp, err := client.CreateTeamMembership(t.Context(),
		&api.CreateTeamMembershipRequest{UserID: api.UserID(userID)},
		api.CreateTeamMembershipParams{ProjectID: api.ProjectID(projectID), TeamID: api.TeamID(teamID)})
	require.NoError(t, err)
	membership, ok := resp.(*api.TeamMembership)
	require.True(t, ok, helpers.MustMarshal(t, resp))
	return membership
}

func removeTeamMember(t *testing.T, client *helpers.ApiClient, projectID, teamID, userID string) {
	t.Helper()
	resp, err := client.DeleteTeamMembership(t.Context(), api.DeleteTeamMembershipParams{ProjectID: api.ProjectID(projectID), TeamID: api.TeamID(teamID), UserID: api.UserID(userID)})
	require.NoError(t, err)
	require.IsType(t, &api.DeleteTeamMembershipNoContent{}, resp, helpers.MustMarshal(t, resp))
}

// platformMember creates a user of the shared platform project and removes
// them at the end of the test.
func platformMember(t *testing.T, platformID string) string {
	t.Helper()
	userID := harness.CreateUserWithTeam(t, platformID)
	cleanupPlatformUserAndTeam(t, userID)
	return userID
}

// cleanupPlatformTeam deactivates a team of the shared platform project at the
// end of the test.
func cleanupPlatformTeam(t *testing.T, platformID, teamID string) {
	t.Helper()
	t.Cleanup(func() {
		_, _ = harness.EnsureServiceDB(t).Statements().DeactivateTeam(context.Background(), platformID, teamID)
	})
}
