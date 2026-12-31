//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/events"
)

// projectDeletedEvents lists the project's project.deleted events, from the
// database: only a platform admin can list a deleted project's in the API.
func projectDeletedEvents(t *testing.T, projectID string) []*domain.Event {
	t.Helper()
	opts := events.ListOptions(projectID, 10)
	opts.Filter = database.And(opts.Filter,
		database.Equal(database.Col(domain.EventFieldEventType), string(domain.EventTypeProjectDeleted)),
	)
	listed, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), opts)
	require.NoError(t, err)
	return listed.Items
}

func clientWithToken(t *testing.T, token string) *helpers.ApiClient {
	t.Helper()
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	client.SetToken(token)
	return client
}

func clientWithPlatformSession(t *testing.T, userID string) *helpers.ApiClient {
	t.Helper()
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	client.SetSessionToken(platformSessionCookie(t, userID).Value)
	return client
}

// The project secret is the only credential of a project nobody has claimed.
// It deletes the project once, and stops working with it, as every other
// credential issued in the project does.
func TestDeleteProjectWithItsSecret(t *testing.T) {
	t.Parallel()

	anonymous, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	resp, err := anonymous.CreateProject(t.Context(), &api.CreateProjectRequest{Name: helpers.ProjectName()})
	require.NoError(t, err)
	require.IsType(t, &api.CreateProjectResponse{}, resp, helpers.MustMarshal(t, resp))
	created := resp.(*api.CreateProjectResponse)
	harness.CleanupProject(t, created.ID)

	userID, _ := harness.CreateUserOwnedByTeam(t, created.ID)
	endUserSession := sessionCookieIn(t, &domain.Project{ID: created.ID}, userID).Value
	status, _ := getMyUserStatus(t, created.ID, endUserSession)
	require.Equal(t, http.StatusOK, status)

	params := api.DeleteProjectParams{ProjectID: api.ProjectID(created.ID)}

	refused, err := clientWithToken(t, created.PreviewSecret).DeleteProject(t.Context(), params)
	require.NoError(t, err)
	require.IsType(t, &api.DeleteProjectForbidden{}, refused, helpers.MustMarshal(t, refused))
	require.Empty(t, projectDeletedEvents(t, created.ID))

	owner := clientWithToken(t, created.ProjectSecret)
	deleted, err := owner.DeleteProject(t.Context(), params)
	require.NoError(t, err)
	require.IsType(t, &api.DeleteProjectAccepted{}, deleted, helpers.MustMarshal(t, deleted))

	for name, secret := range map[string]string{"project secret": created.ProjectSecret, "preview secret": created.PreviewSecret} {
		got, err := clientWithToken(t, secret).GetProject(t.Context(), api.GetProjectParams{ProjectID: params.ProjectID})
		require.NoError(t, err, name)
		assert.IsType(t, &api.UnauthorizedResponse{}, got, "%s: %s", name, helpers.MustMarshal(t, got))
	}
	status, _ = getMyUserStatus(t, created.ID, endUserSession)
	assert.Equal(t, http.StatusUnauthorized, status)

	again, err := owner.DeleteProject(t.Context(), params)
	require.NoError(t, err)
	assert.IsType(t, &api.UnauthorizedResponse{}, again, helpers.MustMarshal(t, again))
	assert.Len(t, projectDeletedEvents(t, created.ID), 1)
}

func TestDeleteProjectAsAPerson(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	other, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	params := api.DeleteProjectParams{ProjectID: api.ProjectID(project.ID)}
	adminID := platformUser(t)
	harness.SeedProjectAdmin(t, project.ID, adminID)
	admin := clientWithPlatformSession(t, adminID)

	// Sequential: the last subtest deletes the project the others keep.
	t.Run("an editor is refused", func(t *testing.T) {
		editorID := platformUser(t)
		harness.SeedProjectEditor(t, project.ID, editorID)
		resp, err := clientWithPlatformSession(t, editorID).DeleteProject(t.Context(), params)
		require.NoError(t, err)
		assert.IsType(t, &api.DeleteProjectForbidden{}, resp, helpers.MustMarshal(t, resp))
	})

	t.Run("a stranger does not find it", func(t *testing.T) {
		resp, err := clientWithPlatformSession(t, platformUser(t)).DeleteProject(t.Context(), params)
		require.NoError(t, err)
		assert.IsType(t, &api.DeleteProjectNotFound{}, resp, helpers.MustMarshal(t, resp))
	})

	t.Run("another project's secret is refused", func(t *testing.T) {
		client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, client, other)
		resp, err := client.DeleteProject(t.Context(), params)
		require.NoError(t, err)
		assertProjectMismatch(t, resp)
	})

	t.Run("an admin deletes it once", func(t *testing.T) {
		require.Empty(t, projectDeletedEvents(t, project.ID))
		got, err := admin.GetProject(t.Context(), api.GetProjectParams{ProjectID: params.ProjectID})
		require.NoError(t, err)
		require.IsType(t, &api.ProjectDetailResponse{}, got, "the refusals above changed nothing: %s", helpers.MustMarshal(t, got))

		resp, err := admin.DeleteProject(t.Context(), params)
		require.NoError(t, err)
		require.IsType(t, &api.DeleteProjectAccepted{}, resp, helpers.MustMarshal(t, resp))

		got, err = admin.GetProject(t.Context(), api.GetProjectParams{ProjectID: params.ProjectID})
		require.NoError(t, err)
		assert.IsType(t, &api.GetProjectNotFound{}, got, helpers.MustMarshal(t, got))

		resp, err = admin.DeleteProject(t.Context(), params)
		require.NoError(t, err)
		assert.IsType(t, &api.DeleteProjectNotFound{}, resp, helpers.MustMarshal(t, resp))

		deleted := projectDeletedEvents(t, project.ID)
		require.Len(t, deleted, 1)
		require.NotNil(t, deleted[0].ActorID)
		assert.Equal(t, adminID, *deleted[0].ActorID)
	})

	// A platform admin's access needs no role on the project, so it outlives
	// the project's roles: the answer then comes from the delete itself.
	t.Run("a platform admin does not find it either", func(t *testing.T) {
		resp, err := operatorSessionClient(t).DeleteProject(t.Context(), params)
		require.NoError(t, err)
		assert.IsType(t, &api.DeleteProjectNotFound{}, resp, helpers.MustMarshal(t, resp))
		assert.Len(t, projectDeletedEvents(t, project.ID), 1)
	})
}

// A platform admin reaches a project through no role on it, a person who signs
// in and an OAuth client's backend through no credential of it. None of them
// finds a deleted project, whose rows are still there until the purge.
func TestDeleteProjectClosesEveryWayIn(t *testing.T) {
	t.Parallel()

	f := newSignInFixture(t)
	keeper := refreshRun{f: f, clientID: signInKeeperClient}
	tokens, _ := keeper.grant(t, "offline_access")
	resp, tokens := keeper.refresh(t, refreshTokenOf(t, tokens))
	require.Equal(t, http.StatusOK, resp.StatusCode, tokens)

	path := "/api/v1/projects/" + f.project.ID
	resp, opened := browser(t, http.MethodPost, path+"/flows", []byte(`{"purpose":"login"}`))
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(opened))
	var flow flowAnswer
	require.NoError(t, json.Unmarshal(opened, &flow))
	cookie := flowCookieFrom(t, resp)
	resp, shown := browser(t, http.MethodGet, path+"/flows/"+flow.ID, nil, cookie)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(shown))

	projectID := api.ProjectID(f.project.ID)
	operator := operatorSessionClient(t)
	teams, err := operator.QueryTeams(t.Context(), &api.QueryTeamsRequest{}, api.QueryTeamsParams{ProjectID: projectID})
	require.NoError(t, err)
	require.IsType(t, &api.QueryTeamsResponse{}, teams, helpers.MustMarshal(t, teams))
	deleted, err := operator.DeleteProject(t.Context(), api.DeleteProjectParams{ProjectID: projectID})
	require.NoError(t, err)
	require.IsType(t, &api.DeleteProjectAccepted{}, deleted, helpers.MustMarshal(t, deleted))

	refused := func(t *testing.T) {
		t.Helper()
		got, err := operator.GetProject(t.Context(), api.GetProjectParams{ProjectID: projectID})
		require.NoError(t, err)
		assert.IsType(t, &api.GetProjectNotFound{}, got, helpers.MustMarshal(t, got))
		resp, body := browser(t, http.MethodPost, path+"/flows", []byte(`{"purpose":"login"}`))
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, string(body))
		resp, body = browser(t, http.MethodGet, path+"/flows/"+flow.ID, nil, cookie)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, string(body))
		resp, body = browser(t, http.MethodPost, path+"/flows/"+flow.ID+"/submit", []byte(`{"action":"submit","fields":{"email":"nobody@example.test"}}`), cookie)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, string(body))
		tokenResp, answer := keeper.refresh(t, refreshTokenOf(t, tokens))
		assert.Equal(t, http.StatusUnauthorized, tokenResp.StatusCode, answer)
	}
	refused(t)
	teams, err = operator.QueryTeams(t.Context(), &api.QueryTeamsRequest{}, api.QueryTeamsParams{ProjectID: projectID})
	require.NoError(t, err)
	assert.IsType(t, &api.QueryTeamsNotFound{}, teams, helpers.MustMarshal(t, teams))
	assertOnlyPlatformAdminReadsDeletion(t, operator, f.project.ID)

	require.NoError(t, service.NewProjectsPurge(harness.EnsureServiceDB(t)).Perform(t.Context()))
	waiting, err := harness.EnsureServiceDB(t).Statements().ListDeletedProjectIDs(t.Context())
	require.NoError(t, err)
	assert.NotContains(t, waiting, f.project.ID)
	refused(t)
	assertOnlyPlatformAdminReadsDeletion(t, operator, f.project.ID)
	assert.Len(t, projectDeletedEvents(t, f.project.ID), 1)
}

// assertOnlyPlatformAdminReadsDeletion reads the project.deleted event of a
// deleted project as a platform admin, who sees it in the list and by id, and
// as a stranger, who does not.
func assertOnlyPlatformAdminReadsDeletion(t *testing.T, operator *helpers.ApiClient, projectID string) {
	t.Helper()
	stored := projectDeletedEvents(t, projectID)
	require.Len(t, stored, 1)
	list := api.ListEventsParams{ProjectID: api.ProjectID(projectID)}
	get := api.GetEventParams{ProjectID: list.ProjectID, EventID: stored[0].ID}

	listed, err := operator.ListEvents(t.Context(), list)
	require.NoError(t, err)
	assert.Contains(t, string(helpers.MustMarshal(t, listed)), stored[0].ID)
	got, err := operator.GetEvent(t.Context(), get)
	require.NoError(t, err)
	assert.Contains(t, string(helpers.MustMarshal(t, got)), string(domain.EventTypeProjectDeleted))

	stranger := clientWithPlatformSession(t, platformUser(t))
	listed, err = stranger.ListEvents(t.Context(), list)
	require.NoError(t, err)
	assert.NotContains(t, string(helpers.MustMarshal(t, listed)), stored[0].ID)
	got, err = stranger.GetEvent(t.Context(), get)
	require.NoError(t, err)
	assert.IsType(t, &api.GetEventNotFound{}, got, helpers.MustMarshal(t, got))
}

// A delete ends every role on the project. A claim that began before the
// delete committed waits for it, and must not add an owning team after it.
func TestDeleteProjectRefusesAWaitingClaim(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	harness.CleanupProject(t, project.ID)
	owner, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, owner, project)
	challenge := mustInitClaim(t, owner, project.ID).ChallengeID
	claimer := clientWithPlatformSession(t, harness.CreateUserWithTeam(t, harness.EnsurePlatformProject(t).ID))

	var claimed api.CompleteProjectClaimRes
	var claimErr error
	answered := make(chan struct{})
	db := harness.EnsureServiceDB(t)
	require.NoError(t, db.Transaction(t.Context(), func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
		marked, err := tx.Statements().MarkProjectDeleted(ctx, project.ID)
		if err != nil {
			return err
		}
		assert.True(t, marked)
		if err := tx.Statements().DeleteAuthzAssignmentsOfProject(ctx, project.ID); err != nil {
			return err
		}
		go func() {
			defer close(answered)
			claimed, claimErr = claimer.CompleteProjectClaim(t.Context(),
				&api.CompleteClaimRequest{ChallengeID: challenge},
				api.CompleteProjectClaimParams{ProjectID: api.ProjectID(project.ID)})
		}()
		select {
		case <-answered:
			assert.Fail(t, "the claim did not wait for the delete")
		case <-time.After(500 * time.Millisecond):
		}
		return nil
	}))
	<-answered
	require.NoError(t, claimErr)
	assert.IsType(t, &api.CompleteProjectClaimNotFound{}, claimed, helpers.MustMarshal(t, claimed))
	_, err = db.Statements().GetActiveOwningTeamGrant(t.Context(), project.ID)
	require.ErrorAs(t, err, new(*database.NoRowFoundError))
}

func TestDeleteProjectEndsItsInvitations(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	harness.CleanupProject(t, project.ID)
	projectID := api.ProjectID(project.ID)
	ownerID, owningTeamID := harness.CreateUserOwnedByTeam(t, harness.EnsurePlatformProject(t).ID)
	cleanupPlatformUserAndTeam(t, ownerID)
	harness.SeedOwningTeam(t, project.ID, owningTeamID)
	owner := clientWithPlatformSession(t, ownerID)

	invited, err := owner.CreateInvitation(t.Context(),
		api.NewCreateInvitationProjectMemberRequestCreateInvitationRequest(projectMemberInvitation(api.InvitationProjectMemberPayloadRoleEditor, "Jane Doe")),
		api.CreateInvitationParams{ProjectID: projectID})
	require.NoError(t, err)
	require.IsType(t, &api.CreateInvitationResponse{}, invited, helpers.MustMarshal(t, invited))
	member, ok := invited.(*api.CreateInvitationResponse).GetCreateInvitationProjectMemberResponse()
	require.True(t, ok)
	_, token, ok := strings.Cut(member.Link, "#token=")
	require.True(t, ok, member.Link)

	deleted, err := owner.DeleteProject(t.Context(), api.DeleteProjectParams{ProjectID: projectID})
	require.NoError(t, err)
	require.IsType(t, &api.DeleteProjectAccepted{}, deleted, helpers.MustMarshal(t, deleted))

	colleague := clientWithPlatformSession(t, platformUser(t))
	request := &api.InvitationTokenRequest{Token: token}
	lookedUp, err := colleague.LookupInvitation(t.Context(), request)
	require.NoError(t, err)
	assert.IsType(t, &api.LookupInvitationNotFound{}, lookedUp, helpers.MustMarshal(t, lookedUp))
	accepted, err := colleague.AcceptInvitation(t.Context(), request)
	require.NoError(t, err)
	assert.IsType(t, &api.AcceptInvitationNotFound{}, accepted, helpers.MustMarshal(t, accepted))
	rejected, err := colleague.RejectInvitation(t.Context(), request)
	require.NoError(t, err)
	assert.IsType(t, &api.RejectInvitationNotFound{}, rejected, helpers.MustMarshal(t, rejected))
}

// A role sits on the project it was given on, so the delete of the project its
// holder lives in does not cascade to it. Ownership cannot be revoked without
// leaving the owned project stuck, so it refuses the delete instead.
func TestDeleteProjectEndsRolesOnOtherProjects(t *testing.T) {
	t.Parallel()

	home, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	granted, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	harness.CleanupProject(t, home.ID)
	harness.CleanupProject(t, granted.ID)

	userID, teamID := harness.CreateUserOwnedByTeam(t, home.ID)
	role := harness.SeedProjectEditor(t, granted.ID, userID)
	stmts := harness.EnsureServiceDB(t).Statements()
	ownership := domain.NewClaimTeamAssignment(granted.ID, teamID)
	require.NoError(t, stmts.CreateAuthzAssignment(t.Context(), ownership))

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, home)
	params := api.DeleteProjectParams{ProjectID: api.ProjectID(home.ID)}

	refused, err := client.DeleteProject(t.Context(), params)
	require.NoError(t, err)
	require.IsType(t, &api.DeleteProjectConflict{}, refused, helpers.MustMarshal(t, refused))
	assert.Contains(t, string(helpers.MustMarshal(t, refused)), granted.ID, "the refusal names the owned project")
	kept, err := stmts.GetAuthzAssignment(t.Context(), granted.ID, role.ID)
	require.NoError(t, err)
	assert.Nil(t, kept.RevokedAt, "a refused delete revokes nothing")

	require.NoError(t, stmts.RevokeAuthzAssignment(t.Context(), granted.ID, ownership.ID))
	deleted, err := client.DeleteProject(t.Context(), params)
	require.NoError(t, err)
	require.IsType(t, &api.DeleteProjectAccepted{}, deleted, helpers.MustMarshal(t, deleted))

	ended, err := stmts.GetAuthzAssignment(t.Context(), granted.ID, role.ID)
	require.NoError(t, err)
	assert.NotNil(t, ended.RevokedAt)
	opts := events.ListOptions(granted.ID, 10)
	opts.Filter = database.And(opts.Filter,
		database.Equal(database.Col(domain.EventFieldEventType), string(domain.EventTypeRoleAssignmentDeleted)),
		database.Equal(database.Col(domain.EventFieldEntityID), role.ID),
	)
	recorded, err := stmts.ListEvents(t.Context(), opts)
	require.NoError(t, err)
	assert.Len(t, recorded.Items, 1)
}

// Without a platform project, a user of any project can be given a role on any
// other. A deleted project keeps its users until its purge, so a role given to
// one of them around the delete must not outlive the project.
func TestDeleteProjectLeavesNoRoleGivenMeanwhile(t *testing.T) {
	t.Parallel()

	db := harness.EnsureServiceDB(t)
	roles := service.NewRoleAssignmentService(db, service.StatementsUserRefResolver{Pool: db}, "")
	projects := harness.EnsureProjectService(t)
	setup := func(t *testing.T) (homeID, otherID, userID, teamID string) {
		t.Helper()
		home, err := projects.Create(t.Context(), helpers.ProjectName(), nil, true, nil)
		require.NoError(t, err)
		other, err := projects.Create(t.Context(), helpers.ProjectName(), nil, true, nil)
		require.NoError(t, err)
		harness.CleanupProject(t, home.ID)
		harness.CleanupProject(t, other.ID)
		userID, teamID = harness.CreateUserOwnedByTeam(t, home.ID)
		return home.ID, other.ID, userID, teamID
	}
	// during runs contender while hold's transaction is open, and returns the
	// contender's error once both are done.
	during := func(t *testing.T, hold func(context.Context, service.AllStatements) error, contender func(context.Context) error) error {
		t.Helper()
		var once sync.Once
		done := make(chan error, 1)
		err := db.Transaction(t.Context(), func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
			if err := hold(ctx, tx.Statements()); err != nil {
				return err
			}
			once.Do(func() { go func() { done <- contender(context.WithoutCancel(t.Context())) }() })
			// Time for the contender to reach its wait.
			time.Sleep(200 * time.Millisecond)
			return nil
		})
		require.NoError(t, err)
		return <-done
	}

	t.Run("given after the delete", func(t *testing.T) {
		t.Parallel()
		homeID, otherID, userID, teamID := setup(t)
		require.NoError(t, projects.Delete(t.Context(), homeID))

		_, err := roles.Create(t.Context(), service.CreateRoleAssignmentInput{ProjectID: otherID, UserID: userID, Relation: "viewer"})
		require.ErrorIs(t, err, domain.ErrRoleAssignmentPrincipalNotFound())
		_, err = roles.Create(t.Context(), service.CreateRoleAssignmentInput{ProjectID: otherID, TeamID: teamID, Relation: "viewer"})
		require.ErrorIs(t, err, domain.ErrRoleAssignmentPrincipalNotFound())
	})

	t.Run("given while the delete commits", func(t *testing.T) {
		t.Parallel()
		homeID, otherID, userID, _ := setup(t)

		err := during(t, func(ctx context.Context, stmts service.AllStatements) error {
			_, err := stmts.MarkProjectDeleted(ctx, homeID)
			return err
		}, func(ctx context.Context) error {
			_, err := roles.Create(ctx, service.CreateRoleAssignmentInput{ProjectID: otherID, UserID: userID, Relation: "viewer"})
			return err
		})
		require.ErrorIs(t, err, domain.ErrRoleAssignmentPrincipalNotFound())
	})

	t.Run("committed while the delete waits", func(t *testing.T) {
		t.Parallel()
		homeID, otherID, userID, _ := setup(t)

		role := &domain.AuthzAssignment{
			ProjectID:     otherID,
			CatalogID:     domain.SystemCatalogID,
			PrincipalType: domain.AuthzPrincipalTypeUser,
			PrincipalID:   userID,
			ObjectType:    "project",
			Relation:      "viewer",
		}
		role.ApplyScope(domain.NewProjectAssignmentScope())
		err := during(t, func(ctx context.Context, stmts service.AllStatements) error {
			if err := stmts.LockProject(ctx, homeID); err != nil {
				return err
			}
			return stmts.CreateAuthzAssignment(ctx, role)
		}, func(ctx context.Context) error { return projects.Delete(ctx, homeID) })
		require.NoError(t, err)
		ended, err := db.Statements().GetAuthzAssignment(t.Context(), otherID, role.ID)
		require.NoError(t, err)
		assert.NotNil(t, ended.RevokedAt)
	})
}
