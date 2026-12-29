//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// TestQueryTeamsSessionAuthorization pins what an omitted project_id adds for a
// Console session, against the real resolver and list predicate: the default
// follows the session's grants as they change, and a grant on another project
// does not widen it, nor reach that project: the session of a customer
// project's user is refused on another project's path before it is read
// (ADR 104 §5). That the default and an explicit home ID check and list
// the same project is TestQueryTeams_ProjectScope's.
func TestQueryTeamsSessionAuthorization(t *testing.T) {
	t.Parallel()

	home, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	userID, ownTeamID := harness.CreateUserOwnedByTeam(t, home.ID)
	hiddenTeam, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: home.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)
	foreign, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	foreignTeam, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: foreign.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	client.SetSessionToken(sessionCookieIn(t, home, userID).Value)
	stmts := harness.EnsureServiceDB(t).Statements()

	listTeams := func(t *testing.T, req *api.QueryTeamsRequest, params api.QueryTeamsParams) []string {
		t.Helper()
		resp, err := client.QueryTeams(t.Context(), req, params)
		require.NoError(t, err)
		require.IsType(t, &api.QueryTeamsResponse{}, resp, helpers.MustMarshal(t, resp))
		ids := []string{}
		for _, team := range resp.(*api.QueryTeamsResponse).Teams {
			ids = append(ids, team.ID)
		}
		return ids
	}

	t.Run("a foreign grant neither reaches the other project nor widens the default", func(t *testing.T) {
		grant := harness.SeedProjectViewer(t, foreign.ID, userID)
		t.Cleanup(func() {
			require.NoError(t, stmts.RevokeAuthzAssignment(context.Background(), grant.ProjectID, grant.ID))
		})
		resp, err := client.QueryTeams(t.Context(), &api.QueryTeamsRequest{}, api.QueryTeamsParams{ProjectID: api.ProjectID(foreign.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.QueryTeamsForbidden{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ErrorCode(domain.ErrAuthProjectMismatch().Code), api.ErrorCode(resp.(*api.QueryTeamsForbidden).Type))
		assert.NotContains(t, helpers.MustMarshal(t, resp), foreignTeam.ID)
		assert.Empty(t, listTeams(t, &api.QueryTeamsRequest{}, api.QueryTeamsParams{ProjectID: api.ProjectID(home.ID)}))
	})

	t.Run("a resource grant exposes only the granted team until revoked", func(t *testing.T) {
		grant := &domain.AuthzAssignment{
			ProjectID: home.ID, CatalogID: domain.SystemCatalogID,
			PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: userID,
			ObjectType: "project", Relation: "viewer",
		}
		grant.ApplyScope(domain.NewResourceAssignmentScope(ownTeamID))
		require.NoError(t, stmts.CreateAuthzAssignment(t.Context(), grant))

		assert.Equal(t, []string{ownTeamID}, listTeams(t, &api.QueryTeamsRequest{}, api.QueryTeamsParams{ProjectID: api.ProjectID(home.ID)}))
		assert.Empty(t, listTeams(t, &api.QueryTeamsRequest{Filter: []api.QueryTeamsRequestFilterItem{{
			Field: api.TeamFilterFieldName, Operation: api.FilterOperationEquals,
			Value: api.NewOptFilterValue(api.NewStringFilterValue(hiddenTeam.Name)),
		}}}, api.QueryTeamsParams{ProjectID: api.ProjectID(home.ID)}), "a name filter must not reach a team outside the grant")

		require.NoError(t, stmts.RevokeAuthzAssignment(t.Context(), grant.ProjectID, grant.ID))
		assert.Empty(t, listTeams(t, &api.QueryTeamsRequest{}, api.QueryTeamsParams{ProjectID: api.ProjectID(home.ID)}),
			"the same session must stop seeing the team once the grant is revoked")
	})
}

// TestTeamReadsAcceptSession pins #1227: after a claim the Console lands on
// /teams holding only its session cookie, so queryTeams and getTeam must accept
// that cookie as a user principal. createTeam and updateTeam joined them with
// #1300 (TestConsoleManagementAcceptsSession); deactivateTeam stays secret-only --
// this is not a blanket "sessions may call everything".
//
// The caller is seeded in the post-claim shape (personal team owning the
// project) rather than with a direct user grant, because that is what the
// claim flow actually leaves behind: authority arrives through the team's
// `member from team` rewrite, not a row naming the user.
func TestTeamReadsAcceptSession(t *testing.T) {
	t.Parallel()

	console := harness.EnsurePlatformProject(t)
	claimerID, claimerTeamID := harness.CreateUserOwnedByTeam(t, console.ID)
	// The platform project outlives the test and holds one active owning
	// team, so a rerun (-count) could not seed its own without this revoke.
	owning := harness.SeedOwningTeam(t, console.ID, claimerTeamID)
	t.Cleanup(func() {
		require.NoError(t, harness.EnsureServiceDB(t).Statements().RevokeAuthzAssignment(context.Background(), owning.ProjectID, owning.ID))
	})

	session := sessionClientForUser(t, claimerID)

	// The platform project is shared by parallel tests that each add teams,
	// so an unfiltered list can page the claimer's team past the default
	// limit. Filter by its (random) name to keep the assertion about access,
	// not about page position.
	claimerTeam, err := harness.EnsureTeamService(t).Get(t.Context(), console.ID, claimerTeamID)
	require.NoError(t, err)
	claimerTeamOnly := &api.QueryTeamsRequest{Filter: []api.QueryTeamsRequestFilterItem{{
		Field:     api.TeamFilterFieldName,
		Operation: api.FilterOperationEquals,
		Value:     api.NewOptFilterValue(api.NewStringFilterValue(claimerTeam.Name)),
	}}}

	t.Run("queryTeams returns the claimer's team", func(t *testing.T) {
		resp, err := session.QueryTeams(t.Context(), claimerTeamOnly,
			api.QueryTeamsParams{ProjectID: api.ProjectID(console.ID)})
		require.NoError(t, err)
		listed, ok := resp.(*api.QueryTeamsResponse)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assert.True(t, slices.ContainsFunc(listed.Teams, func(team api.TeamResponse) bool {
			return team.ID == claimerTeamID
		}), "the team that owns the project must be in the session-authenticated list")
	})

	t.Run("getTeam returns the claimer's team", func(t *testing.T) {
		resp, err := session.GetTeam(t.Context(), api.GetTeamParams{ProjectID: api.ProjectID(console.ID), TeamID: api.TeamID(claimerTeamID)})
		require.NoError(t, err)
		got, ok := resp.(*api.TeamResponse)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assert.Equal(t, claimerTeamID, got.ID)
	})

	t.Run("secret caller is unchanged", func(t *testing.T) {
		secret, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, secret, console)

		resp, err := secret.QueryTeams(t.Context(), claimerTeamOnly,
			api.QueryTeamsParams{ProjectID: api.ProjectID(console.ID)})
		require.NoError(t, err)
		listed, ok := resp.(*api.QueryTeamsResponse)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assert.True(t, slices.ContainsFunc(listed.Teams, func(team api.TeamResponse) bool {
			return team.ID == claimerTeamID
		}))

		getResp, err := secret.GetTeam(t.Context(), api.GetTeamParams{ProjectID: api.ProjectID(console.ID), TeamID: api.TeamID(claimerTeamID)})
		require.NoError(t, err)
		require.IsType(t, &api.TeamResponse{}, getResp, helpers.MustMarshal(t, getResp))
	})

	// The allowlist is per-operation: deactivateTeam declares oauth2 only, so the
	// generated client cannot even offer the cookie and fails before sending.
	// That pins the spec half -- adding sessionCookie to its security block
	// breaks it.
	t.Run("team delete does not offer the session scheme", func(t *testing.T) {
		_, err := session.DeactivateTeam(t.Context(), api.DeactivateTeamParams{ProjectID: api.ProjectID(console.ID), TeamID: api.TeamID(claimerTeamID)})
		require.Error(t, err, "deactivateTeam must not accept the session cookie")
	})

	// ...and the server half, which the generated client cannot reach: a raw
	// request carrying only the cookie must be refused at the security layer,
	// before any handler runs.
	t.Run("team delete refuses a raw session cookie", func(t *testing.T) {
		cookie := platformSessionCookie(t, claimerID).Value
		base := harness.APIBaseURL(t)

		req, err := http.NewRequestWithContext(t.Context(), http.MethodDelete, base+"/platform/teams/"+claimerTeamID, nil)
		require.NoError(t, err)
		req.AddCookie(&http.Cookie{Name: "__Host-zitadel_session", Value: cookie})

		resp, err := harness.EnsureHttpClient(t).Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, "a cookie-only DELETE must be refused")
	})
}

// TestTeamReadsSessionWithoutAccess pins the other half: accepting the cookie
// is not authorizing it. Being signed in is not a grant, so a user whose only
// fact is a personal team lists nothing and reads no other team; the team they
// are a member of is theirs to read.
func TestTeamReadsSessionWithoutAccess(t *testing.T) {
	t.Parallel()

	console := harness.EnsurePlatformProject(t)
	strangerID, strangerTeamID := harness.CreateUserOwnedByTeam(t, console.ID)

	session := sessionClientForUser(t, strangerID)

	otherProject, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	_, foreignTeamID := harness.CreateUserOwnedByTeam(t, otherProject.ID)

	// Membership in a team of the console project is a foothold, so this list
	// is an authorized 200 rather than a 403. The rows a caller sees come from
	// roles: this caller administers their own team (ADR 099 §1) and holds
	// nothing else there.
	t.Run("sees only the team it administers in the console project", func(t *testing.T) {
		resp, err := session.QueryTeams(t.Context(), &api.QueryTeamsRequest{},
			api.QueryTeamsParams{ProjectID: api.ProjectID(console.ID)})
		require.NoError(t, err)
		listed, ok := resp.(*api.QueryTeamsResponse)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		ids := []string{}
		for _, team := range listed.Teams {
			ids = append(ids, team.ID)
		}
		assert.Equal(t, []string{strangerTeamID}, ids,
			"a signed-in user with no grant sees the team it administers and no other")
	})

	// A member of a team of the platform project reads it without a grant
	// (ADR 101, decided after review): the team is theirs to manage.
	t.Run("reads its own team as its member", func(t *testing.T) {
		resp, err := session.GetTeam(t.Context(), api.GetTeamParams{ProjectID: api.ProjectID(console.ID), TeamID: api.TeamID(strangerTeamID)})
		require.NoError(t, err)
		team, ok := resp.(*api.TeamResponse)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assert.Equal(t, strangerTeamID, team.ID)
	})

	t.Run("cannot read a team in a project it has no foothold in", func(t *testing.T) {
		resp, err := session.GetTeam(t.Context(), api.GetTeamParams{ProjectID: api.ProjectID(console.ID), TeamID: api.TeamID(foreignTeamID)})
		require.NoError(t, err)
		require.IsType(t, &api.GetTeamNotFound{}, resp, helpers.MustMarshal(t, resp))
	})

	// Unlike the console project above, this caller has no foothold here at
	// all, so the list gate takes its not-found branch instead of attaching a
	// filter: a 404, not an empty 200. Required as a type -- a conditional
	// assertion on QueryTeamsResponse never runs, so the subtest would stay
	// green even if a stranger could list a foreign project's teams.
	t.Run("cannot list teams of a project it has no foothold in", func(t *testing.T) {
		resp, err := session.QueryTeams(t.Context(), &api.QueryTeamsRequest{},
			api.QueryTeamsParams{ProjectID: api.ProjectID(otherProject.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.QueryTeamsNotFound{}, resp, helpers.MustMarshal(t, resp))
	})
}
