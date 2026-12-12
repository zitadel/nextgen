//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/events"
	api "go.zitadel.com/zitadel/v5/api"
)

// Deleting a user is refused only when they are the last active admin of the
// team that holds a project (ADR 099 §2), and the refused call leaves the user
// in place. Admin grants stay freely revocable. People and teams live in the platform project;
// the owning team and the grants sit on the customer project, which is the one
// the refusal names.
func TestLastProjectOwner(t *testing.T) {
	t.Parallel()

	t.Run("deleting the last admin of an owning team is refused", func(t *testing.T) {
		t.Parallel()
		f := newLastOwnerFixture(t)
		userID := harness.CreateUserWithTeam(t, f.platform.ID)
		team := createLastOwnerTeam(t, f.platform.ID, userID)
		harness.SeedOwningTeam(t, f.customer.ID, team.ID)

		resp, err := f.operatorClient.DeleteUser(t.Context(), api.DeleteUserParams{ProjectID: api.ProjectID(f.platform.ID), UserID: api.UserID(userID)})
		require.NoError(t, err)
		conflict, ok := resp.(*api.DeleteUserConflict)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assertLastOwner(t, api.ErrorCode(conflict.Type), conflict.ProjLastOwner.Message, conflict.ProjLastOwner.Details, f.customer.ID)

		got, err := f.platformClient.GetUser(t.Context(), api.GetUserParams{ProjectID: api.ProjectID(f.platform.ID), UserID: api.UserID(userID)})
		require.NoError(t, err)
		require.IsType(t, &api.User{}, got, helpers.MustMarshal(t, got))

		// A plain member is no admin, so the refusal stands.
		member := harness.CreateUserWithTeam(t, f.platform.ID)
		require.NoError(t, harness.EnsureServiceDB(t).Statements().UpsertAuthzMembershipEdge(
			t.Context(), domain.NewUserTeamMembershipEdge(f.platform.ID, team.ID, member)))
		resp, err = f.operatorClient.DeleteUser(t.Context(), api.DeleteUserParams{ProjectID: api.ProjectID(f.platform.ID), UserID: api.UserID(userID)})
		require.NoError(t, err)
		require.IsType(t, &api.DeleteUserConflict{}, resp, helpers.MustMarshal(t, resp))

		harness.SeedTeamRole(t, f.platform.ID, team.ID, member, domain.ProjectRoleAdmin)
		resp, err = f.operatorClient.DeleteUser(t.Context(), api.DeleteUserParams{ProjectID: api.ProjectID(f.platform.ID), UserID: api.UserID(userID)})
		require.NoError(t, err)
		require.IsType(t, &api.DeleteUserNoContent{}, resp, helpers.MustMarshal(t, resp))
	})

	t.Run("an admin grant does not stand in for an owner", func(t *testing.T) {
		t.Parallel()
		f := newLastOwnerFixture(t)
		userID := harness.CreateUserWithTeam(t, f.platform.ID)
		team := createLastOwnerTeam(t, f.platform.ID, userID)
		harness.SeedOwningTeam(t, f.customer.ID, team.ID)
		createLastOwnerGrant(t, f.customerClient, f.customer.ID, userIDRoleAssignment(harness.CreateUserWithTeam(t, f.platform.ID), api.CreateRoleAssignmentRequestRoleAdmin))

		resp, err := f.operatorClient.DeleteUser(t.Context(), api.DeleteUserParams{ProjectID: api.ProjectID(f.platform.ID), UserID: api.UserID(userID)})
		require.NoError(t, err)
		conflict, ok := resp.(*api.DeleteUserConflict)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assertLastOwner(t, api.ErrorCode(conflict.Type), conflict.ProjLastOwner.Message, conflict.ProjLastOwner.Details, f.customer.ID)
	})

	t.Run("the last admin grant stays revocable", func(t *testing.T) {
		t.Parallel()
		f := newLastOwnerFixture(t)
		// Owned by another team, so the grantee below is no owner.
		claimProject(t, f.customer.ID)
		userID := harness.CreateUserWithTeam(t, f.platform.ID)
		grantID := createLastOwnerGrant(t, f.customerClient, f.customer.ID, userIDRoleAssignment(userID, api.CreateRoleAssignmentRequestRoleAdmin))

		resp, err := f.customerClient.DeleteRoleAssignment(t.Context(), api.DeleteRoleAssignmentParams{
			RoleAssignmentID: grantID,
			ProjectID:        api.ProjectID(f.customer.ID),
		})
		require.NoError(t, err)
		require.IsType(t, &api.DeleteRoleAssignmentNoContent{}, resp, helpers.MustMarshal(t, resp))
	})

	t.Run("deleting the only admin grantee succeeds", func(t *testing.T) {
		t.Parallel()
		f := newLastOwnerFixture(t)
		// Owned by another team, so the grantee below is no owner.
		claimProject(t, f.customer.ID)
		userID := harness.CreateUserWithTeam(t, f.platform.ID)
		createLastOwnerGrant(t, f.customerClient, f.customer.ID, userIDRoleAssignment(userID, api.CreateRoleAssignmentRequestRoleAdmin))

		resp, err := f.operatorClient.DeleteUser(t.Context(), api.DeleteUserParams{ProjectID: api.ProjectID(f.platform.ID), UserID: api.UserID(userID)})
		require.NoError(t, err)
		require.IsType(t, &api.DeleteUserNoContent{}, resp, helpers.MustMarshal(t, resp))
	})

	t.Run("removing the last admin of an owning team is refused", func(t *testing.T) {
		t.Parallel()
		f := newLastOwnerFixture(t)
		team := createLastOwnerTeam(t, f.platform.ID)
		cleanupPlatformTeam(t, f.platform.ID, team.ID)
		userID := platformMember(t, f.platform.ID)
		addTeamMember(t, f.platformClient, f.platform.ID, team.ID, userID)
		harness.SeedTeamRole(t, f.platform.ID, team.ID, userID, domain.ProjectRoleAdmin)
		harness.SeedOwningTeam(t, f.customer.ID, team.ID)

		resp, err := f.operatorClient.DeleteTeamMembership(t.Context(), api.DeleteTeamMembershipParams{ProjectID: api.ProjectID(f.platform.ID), TeamID: api.TeamID(team.ID), UserID: api.UserID(userID)})
		require.NoError(t, err)
		conflict, ok := resp.(*api.DeleteTeamMembershipConflict)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assertLastOwner(t, api.ErrorCode(conflict.Type), conflict.ProjLastOwner.Message, conflict.ProjLastOwner.Details, f.customer.ID)

		membership, err := harness.EnsureServiceDB(t).Statements().GetTeamMembership(t.Context(), f.platform.ID, team.ID, userID)
		require.NoError(t, err)
		assert.Equal(t, domain.MembershipStatusActive, membership.Status)
	})

	t.Run("two removals at once leave one active admin", func(t *testing.T) {
		t.Parallel()
		f := newLastOwnerFixture(t)
		team := createLastOwnerTeam(t, f.platform.ID)
		cleanupPlatformTeam(t, f.platform.ID, team.ID)
		members := []string{platformMember(t, f.platform.ID), platformMember(t, f.platform.ID)}
		for _, userID := range members {
			addTeamMember(t, f.platformClient, f.platform.ID, team.ID, userID)
			harness.SeedTeamRole(t, f.platform.ID, team.ID, userID, domain.ProjectRoleAdmin)
		}
		harness.SeedOwningTeam(t, f.customer.ID, team.ID)

		var wg sync.WaitGroup
		responses := make([]api.DeleteTeamMembershipRes, len(members))
		for i, userID := range members {
			wg.Go(func() {
				resp, err := f.operatorClient.DeleteTeamMembership(t.Context(), api.DeleteTeamMembershipParams{ProjectID: api.ProjectID(f.platform.ID), TeamID: api.TeamID(team.ID), UserID: api.UserID(userID)})
				assert.NoError(t, err)
				responses[i] = resp
			})
		}
		wg.Wait()

		var removed, refused, active int
		for i, resp := range responses {
			switch resp.(type) {
			case *api.DeleteTeamMembershipNoContent:
				removed++
			case *api.DeleteTeamMembershipConflict:
				refused++
			default:
				t.Errorf("unexpected answer: %s", helpers.MustMarshal(t, resp))
			}
			membership, err := harness.EnsureServiceDB(t).Statements().GetTeamMembership(t.Context(), f.platform.ID, team.ID, members[i])
			require.NoError(t, err)
			if membership.Status == domain.MembershipStatusActive {
				active++
			}
		}
		assert.Equal(t, 1, removed)
		assert.Equal(t, 1, refused)
		assert.Equal(t, 1, active)
	})

	t.Run("identical removals at once write one event", func(t *testing.T) {
		t.Parallel()
		f := newLastOwnerFixture(t)
		team := createLastOwnerTeam(t, f.platform.ID)
		cleanupPlatformTeam(t, f.platform.ID, team.ID)
		userID := platformMember(t, f.platform.ID)
		for _, member := range []string{userID, platformMember(t, f.platform.ID)} {
			addTeamMember(t, f.platformClient, f.platform.ID, team.ID, member)
			harness.SeedTeamRole(t, f.platform.ID, team.ID, member, domain.ProjectRoleAdmin)
		}
		// Each removal locks the owned project after reading the membership, so the requests overlap there.
		harness.SeedOwningTeam(t, f.customer.ID, team.ID)

		var wg sync.WaitGroup
		responses := make([]api.DeleteTeamMembershipRes, 8)
		for i := range responses {
			wg.Go(func() {
				resp, err := f.operatorClient.DeleteTeamMembership(t.Context(), api.DeleteTeamMembershipParams{ProjectID: api.ProjectID(f.platform.ID), TeamID: api.TeamID(team.ID), UserID: api.UserID(userID)})
				assert.NoError(t, err)
				responses[i] = resp
			})
		}
		wg.Wait()
		for _, resp := range responses {
			assert.IsType(t, &api.DeleteTeamMembershipNoContent{}, resp, helpers.MustMarshal(t, resp))
		}

		opts := events.ListOptions(f.platform.ID, 100)
		opts.Filter = database.And(opts.Filter,
			database.Equal(database.Col(domain.EventFieldEventType), string(domain.EventTypeTeamMembershipUpdated)),
			database.Equal(database.Col(domain.EventFieldEntityID), team.ID),
			database.Equal(database.Col(domain.EventFieldUserID), userID),
		)
		page, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), opts)
		require.NoError(t, err)
		var removedEvents int
		for _, ev := range page.Items {
			var payload domain.TeamMembershipUpdatedPayload
			require.NoError(t, json.Unmarshal(ev.Payload, &payload))
			if payload.Status == domain.MembershipStatusRemoved.String() {
				removedEvents++
			}
		}
		assert.Equal(t, 1, removedEvents)
	})

	t.Run("deleting an owning team stays team.owns_project", func(t *testing.T) {
		t.Parallel()
		f := newLastOwnerFixture(t)
		userID := harness.CreateUserWithTeam(t, f.platform.ID)
		team := createLastOwnerTeam(t, f.platform.ID, userID)
		harness.SeedOwningTeam(t, f.customer.ID, team.ID)

		resp, err := f.platformClient.DeactivateTeam(t.Context(), api.DeactivateTeamParams{ProjectID: api.ProjectID(f.platform.ID), TeamID: api.TeamID(team.ID)})
		require.NoError(t, err)
		conflict, ok := resp.(*api.DeactivateTeamConflict)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode("team.owns_project"), api.ErrorCode(conflict.Type))
	})
}

type lastOwnerFixture struct {
	platform       *domain.Project
	customer       *domain.Project
	platformClient *helpers.ApiClient
	customerClient *helpers.ApiClient
	// operatorClient is a platform operator's Console session: the one who
	// deletes a customer's account or adds to a customer's owning team, since
	// the platform project's own admins do not cover what those accounts hold
	// (ADR 094 §4, §7).
	operatorClient *helpers.ApiClient
}

func newLastOwnerFixture(t *testing.T) lastOwnerFixture {
	t.Helper()
	platform := harness.EnsurePlatformProject(t)
	platformClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, platformClient, platform)

	customer, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	customerClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, customerClient, customer)
	return lastOwnerFixture{
		platform:       platform,
		customer:       customer,
		platformClient: platformClient,
		customerClient: customerClient,
		operatorClient: operatorSessionClient(t),
	}
}

// operatorSessionClient is a client with the Console session of a new
// platform operator, whose grant ends with the test.
func operatorSessionClient(t *testing.T) *helpers.ApiClient {
	t.Helper()
	operatorID := platformUser(t)
	grantPlatformOperator(t, operatorID)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	client.SetSessionToken(platformSessionCookie(t, operatorID).Value)
	return client
}

// createLastOwnerTeam creates a team of projectID whose admins are the given
// users: each is a member and holds team.admin (ADR 099 §2).
func createLastOwnerTeam(t *testing.T, projectID string, admins ...string) *domain.Team {
	t.Helper()
	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: projectID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)
	for _, admin := range admins {
		require.NoError(t, harness.EnsureServiceDB(t).Statements().UpsertAuthzMembershipEdge(
			t.Context(), domain.NewUserTeamMembershipEdge(projectID, team.ID, admin)))
		harness.SeedTeamRole(t, projectID, team.ID, admin, domain.ProjectRoleAdmin)
	}
	return team
}

func createLastOwnerGrant(t *testing.T, client *helpers.ApiClient, projectID string, req *api.CreateRoleAssignmentRequest) string {
	t.Helper()
	resp, err := client.CreateRoleAssignment(t.Context(), req, api.CreateRoleAssignmentParams{ProjectID: api.ProjectID(projectID)})
	require.NoError(t, err)
	grant, ok := resp.(*api.RoleAssignment)
	require.True(t, ok, helpers.MustMarshal(t, resp))
	return grant.ID
}

func assertLastOwner(t *testing.T, code api.ErrorCode, message string, details api.OptProjLastOwnerDetails, projectIDs ...string) {
	t.Helper()
	assert.Equal(t, api.ErrorCode("proj.last_owner"), code)
	assert.Contains(t, message, "Make another member the team's admin")
	for _, id := range projectIDs {
		assert.Contains(t, message, id)
	}
	require.True(t, details.IsSet())
	var body struct {
		ProjectIDs []string `json:"project_ids"`
	}
	require.NoError(t, json.Unmarshal(details.Value["details"], &body))
	assert.Equal(t, projectIDs, body.ProjectIDs)
}
