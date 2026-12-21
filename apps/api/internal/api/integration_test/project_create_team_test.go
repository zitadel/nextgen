//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// sharedTeam is an active team of the platform project, such as a company
// team, that the person userID holds role on as a member (none for ""), deactivated when
// the test ends. It is never their personal team.
func sharedTeam(t *testing.T, userID, role string) *domain.Team {
	t.Helper()
	platform := harness.EnsurePlatformProject(t)
	team := createLastOwnerTeam(t, platform.ID)
	cleanupPlatformTeam(t, platform.ID, team.ID)
	if role != "" {
		require.NoError(t, harness.EnsureServiceDB(t).Statements().UpsertAuthzMembershipEdge(
			t.Context(), domain.NewUserTeamMembershipEdge(platform.ID, team.ID, userID)))
		harness.SeedTeamRole(t, platform.ID, team.ID, userID, role)
	}
	return team
}

// personsToken is a person of the platform, their personal team, and their
// token with project.write.
func personsToken(t *testing.T) (userID, personalTeamID, token string) {
	t.Helper()
	session, personalTeamID := personWithPersonalTeam(t)
	return *session.UserID, personalTeamID, harness.AccessToken(t, session, helpers.APIAudience, "project.write")
}

// TestCreateProjectForANamedTeam pins ADR 054 §7: a person's create names the
// team of the platform that owns the project from the start, one they admin,
// written as the single active owning-team grant a claim writes (ADR 054 §2).
// A team they cannot see is refused alike whatever the reason, one they see
// without admin with its own code, and only a person names a team. Nothing
// is created when the team is refused.
func TestCreateProjectForANamedTeam(t *testing.T) {
	t.Parallel()
	body := func(teamID string) string {
		return `{"name":"` + helpers.ProjectName() + `","seed_defaults":false,"team_id":"` + teamID + `"}`
	}

	t.Run("a team the person admins owns it, not their personal team", func(t *testing.T) {
		t.Parallel()
		userID, personalTeamID, token := personsToken(t)
		team := sharedTeam(t, userID, domain.ProjectRoleAdmin)

		status, answer := bearerCall(t, token, http.MethodPost, "/projects", body(team.ID))
		require.Equal(t, http.StatusCreated, status, answer)
		created := decodeCreatedProject(t, answer)
		require.NotNil(t, created.TeamID, answer)
		assert.Equal(t, team.ID, *created.TeamID, "the answer names the team")
		assert.Equal(t, team.ID, owningTeam(t, created.ID), "the team holds the single owning-team grant")
		assert.NotEqual(t, personalTeamID, owningTeam(t, created.ID))
		entry, err := harness.EnsureServiceDB(t).Statements().GetProjectRegistryEntry(t.Context(), created.ID)
		require.NoError(t, err)
		assert.Equal(t, team.ID, entry.HoldingTeamID, "the registry records the team as holding it")
	})

	for _, refused := range []struct {
		name   string
		team   func(t *testing.T, userID string) string
		status int
		code   string
	}{
		{
			name:   "a team the person belongs to without admin",
			team:   func(t *testing.T, userID string) string { return sharedTeam(t, userID, domain.ProjectRoleViewer).ID },
			status: http.StatusForbidden,
			code:   "team.admin_required",
		},
		{
			name:   "a team the person does not belong to",
			team:   func(t *testing.T, _ string) string { return sharedTeam(t, "", "").ID },
			status: http.StatusNotFound,
			code:   "team.team_not_found",
		},
		{
			name: "a deactivated team the person admined",
			team: func(t *testing.T, userID string) string {
				team := sharedTeam(t, userID, domain.ProjectRoleAdmin)
				_, err := harness.EnsureServiceDB(t).Statements().DeactivateTeam(t.Context(), team.ProjectID, team.ID)
				require.NoError(t, err)
				return team.ID
			},
			status: http.StatusNotFound,
			code:   "team.team_not_found",
		},
		{
			name: "a team of another project",
			team: func(t *testing.T, userID string) string {
				project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, false)
				require.NoError(t, err)
				team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
					ProjectID: project.ID,
					Name:      helpers.TeamName(),
				})
				require.NoError(t, err)
				return team.ID
			},
			status: http.StatusNotFound,
			code:   "team.team_not_found",
		},
		{
			name:   "a team that does not exist",
			team:   func(*testing.T, string) string { return "team_" + helpers.RandString(12) },
			status: http.StatusNotFound,
			code:   "team.team_not_found",
		},
	} {
		t.Run(refused.name+" is refused, and nothing is created", func(t *testing.T) {
			t.Parallel()
			userID, personalTeamID, token := personsToken(t)
			teamID := refused.team(t, userID)

			status, answer := bearerCall(t, token, http.MethodPost, "/projects", body(teamID))
			require.Equal(t, refused.status, status, answer)
			assert.Equal(t, refused.code, errorCode([]byte(answer)))
			held, err := harness.EnsureServiceDB(t).Statements().HasActiveOwningTeamGrant(t.Context(), personalTeamID)
			require.NoError(t, err)
			assert.False(t, held, "no project fell back to the personal team")
		})
	}

	t.Run("no credential names no team", func(t *testing.T) {
		t.Parallel()
		status, answer := anonymousCreateProject(t, "", body("team_"+helpers.RandString(12)))
		require.Equal(t, http.StatusBadRequest, status, answer)
		assert.Equal(t, "proj.team_anonymous", errorCode([]byte(answer)))
	})

	t.Run("a project secret names no team", func(t *testing.T) {
		t.Parallel()
		project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, false)
		require.NoError(t, err)

		status, answer := anonymousCreateProject(t, harness.ProjectSecret(t, project), body("team_"+helpers.RandString(12)))
		require.Equal(t, http.StatusBadRequest, status, answer)
		assert.Equal(t, "proj.team_anonymous", errorCode([]byte(answer)))
	})
}

// TestThePlatformAnswersWhereANamedTeamsProjectsGo pins ADR 103 §11 for ADR
// 054 §7: asked about a person with no project, as a cell asks before a
// create, the platform names the teams the person sees with whether they
// admin each and the cell its projects go to (its default residency, else
// the built-in cell), so a cell creates a named team's project in that
// team's residency. A team they do not see is not named.
func TestThePlatformAnswersWhereANamedTeamsProjectsGo(t *testing.T) {
	t.Parallel()
	userID, cookie := platformSessionUser(t)
	inUS := sharedTeam(t, userID, domain.ProjectRoleAdmin)
	inUS.DefaultResidency = "us1"
	require.NoError(t, harness.EnsureServiceDB(t).Statements().SetTeamDefaultResidency(t.Context(), inUS))
	plain := sharedTeam(t, userID, domain.ProjectRoleViewer)
	unseen := sharedTeam(t, "", "")
	authority := internalapi.NewLocalPlatformAuthority(
		harness.NewSecurityHandler(t, helpers.PlatformAuthorityLegacy), harness.EnsureServiceDB(t)).WithPlacement("eu1")

	answer, err := authority.Authorize(t.Context(), cell.AuthorizeRequest{Credential: cookie.Value, Endpoint: cell.EndpointAPI})
	require.NoError(t, err)

	teams := map[string]cell.Team{}
	for _, team := range answer.Principal.Teams {
		teams[team.ID] = team
	}
	assert.Equal(t, cell.Team{ID: inUS.ID, Admin: true, DefaultResidency: "us1"}, teams[inUS.ID])
	assert.Equal(t, cell.Team{ID: plain.ID, Admin: false, DefaultResidency: "eu1"}, teams[plain.ID])
	assert.NotContains(t, teams, unseen.ID, "a team the person does not see is not named")
}
