//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// createdProject is what createProject answers, as far as these tests read it.
type createdProject struct {
	ID            string  `json:"id"`
	ProjectSecret string  `json:"project_secret"`
	TeamID        *string `json:"team_id"`
}

// personWithTeam is a person of the platform project who is the admin of
// teamID, the only team they are on. Both are removed when the test ends.
func personWithTeam(t *testing.T) (session *domain.Session, teamID string) {
	t.Helper()
	platform := harness.EnsurePlatformProject(t)
	userID := "user_" + helpers.RandString(8)
	email, err := domain.NewCreateAttribute("email", helpers.RandString(8)+"@example.com", domain.AttributeUniquenessProject)
	require.NoError(t, err)
	require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
		ProjectID:  platform.ID,
		SchemaURL:  apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL),
		ID:         userID,
		Attributes: domain.CreateAttributes{*email},
	}))
	team := harness.CreateTeamOf(t, platform.ID, userID)
	cleanupPlatformUserAndTeam(t, userID)
	return harness.CreateActiveSession(t, platform.ID, userID), team.ID
}

func decodeCreatedProject(t *testing.T, body string) createdProject {
	t.Helper()
	var created createdProject
	require.NoError(t, json.Unmarshal([]byte(body), &created))
	require.NotEmpty(t, created.ID)
	// Created through the API, whose handler holds the unwrapped service:
	// the project is the test's to remove.
	harness.CleanupProject(t, created.ID)
	return created
}

// owningTeam is the team that owns projectID, empty when none does.
func owningTeam(t *testing.T, projectID string) string {
	t.Helper()
	grant, err := harness.EnsureServiceDB(t).Statements().GetActiveOwningTeamGrant(t.Context(), projectID)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return ""
	}
	require.NoError(t, err)
	return grant.PrincipalID
}

// TestCreateProjectForAPerson pins ADR 094 §5: createProject takes a person's
// credential and makes the project theirs from the start, owned by the team
// they name as a claim would attach it. Without a credential it stays an
// unowned project, and a project secret counts as no credential.
func TestCreateProjectForAPerson(t *testing.T) {
	t.Parallel()
	body := func() string { return `{"name":"` + helpers.ProjectName() + `","seed_defaults":false}` }
	bodyFor := func(teamID string) string {
		return `{"name":"` + helpers.ProjectName() + `","seed_defaults":false,"team_id":"` + teamID + `"}`
	}

	t.Run("a person's token: the team they name owns it", func(t *testing.T) {
		t.Parallel()
		session, teamID := personWithTeam(t)
		token := harness.AccessToken(t, session, helpers.APIAudience, "project.write")

		status, answer := bearerCall(t, token, http.MethodPost, "/projects", `{"name":"`+helpers.ProjectName()+
			`","origins":[{"pattern":"https://app.example.com","kind":"primary"}],"link_target":"https://app.example.com/sign-in","seed_defaults":false,"team_id":"`+teamID+`"}`)
		require.Equal(t, http.StatusCreated, status, answer)
		created := decodeCreatedProject(t, answer)
		require.NotNil(t, created.TeamID, answer)
		assert.Equal(t, teamID, *created.TeamID)
		assert.NotEmpty(t, created.ProjectSecret, "the answer still holds the project secret")
		assert.Equal(t, teamID, owningTeam(t, created.ID))

		// Their own token acts on it from here: no secret and no claim needed.
		status, answer = bearerCall(t, token, http.MethodGet, "/projects/"+created.ID, "")
		require.Equal(t, http.StatusOK, status, answer)
		assert.Contains(t, answer, `"owning_team_id":"`+teamID+`"`)
		assert.Contains(t, answer, `"link_target":"https://app.example.com/sign-in"`)
	})

	t.Run("a person's token: a link target on another origin is refused", func(t *testing.T) {
		t.Parallel()
		session, teamID := personWithTeam(t)
		token := harness.AccessToken(t, session, helpers.APIAudience, "project.write")

		status, answer := bearerCall(t, token, http.MethodPost, "/projects", `{"name":"`+helpers.ProjectName()+
			`","origins":[{"pattern":"https://app.example.com","kind":"primary"}],"link_target":"https://other.example.com/sign-in","seed_defaults":false,"team_id":"`+teamID+`"}`)
		require.Equal(t, http.StatusBadRequest, status, answer)
		assert.Equal(t, "proj.link_target_invalid", errorCode([]byte(answer)))
	})

	t.Run("a person's token without project.write is refused, not taken as no credential", func(t *testing.T) {
		t.Parallel()
		session, teamID := personWithTeam(t)
		token := harness.AccessToken(t, session, helpers.APIAudience, "user.read")

		status, answer := bearerCall(t, token, http.MethodPost, "/projects", bodyFor(teamID))
		require.Equal(t, http.StatusForbidden, status, answer)
		assert.Equal(t, "auth.scope_insufficient", errorCode([]byte(answer)))
	})

	t.Run("a person's session creates it as their token does", func(t *testing.T) {
		t.Parallel()
		platform := harness.EnsurePlatformProject(t)
		userID := platformMember(t, platform.ID)
		teamID := teamsOf(t, platform.ID, userID)[0]

		status, answer := consoleCall(t, platformSessionCookie(t, userID), http.MethodPost, "/projects", bodyFor(teamID))
		require.Equal(t, http.StatusCreated, status, answer)
		assert.Equal(t, teamID, owningTeam(t, decodeCreatedProject(t, answer).ID))
	})

	t.Run("a person who names no team is told to", func(t *testing.T) {
		t.Parallel()
		session, _ := personWithTeam(t)
		token := harness.AccessToken(t, session, helpers.APIAudience, "project.write")

		status, answer := bearerCall(t, token, http.MethodPost, "/projects", body())
		require.Equal(t, http.StatusBadRequest, status, answer)
		assert.Equal(t, "proj.team_required", errorCode([]byte(answer)))
	})

	// ADR 099 §2: a member holds no role on a team they were only added to,
	// so a project they put there would not be theirs to give.
	t.Run("a team they are only a member of is refused", func(t *testing.T) {
		t.Parallel()
		platform := harness.EnsurePlatformProject(t)
		session, _ := personWithTeam(t)
		_, teamID := personWithTeam(t)
		require.NoError(t, harness.EnsureServiceDB(t).Statements().CreateTeamMembership(t.Context(), &domain.TeamMembership{
			ProjectID: platform.ID,
			TeamID:    teamID,
			UserID:    *session.UserID,
			Status:    domain.MembershipStatusActive,
		}))
		token := harness.AccessToken(t, session, helpers.APIAudience, "project.write")

		status, answer := bearerCall(t, token, http.MethodPost, "/projects", bodyFor(teamID))
		require.Equal(t, http.StatusForbidden, status, answer)
		assert.Equal(t, "auth.permission_denied", errorCode([]byte(answer)))
	})

	t.Run("without a credential nobody names a team", func(t *testing.T) {
		t.Parallel()
		_, teamID := personWithTeam(t)
		status, answer := anonymousCreateProject(t, "", bodyFor(teamID))
		require.Equal(t, http.StatusForbidden, status, answer)
		assert.Equal(t, "auth.permission_denied", errorCode([]byte(answer)))
	})

	t.Run("no credential: unowned until claimed", func(t *testing.T) {
		t.Parallel()
		status, answer := anonymousCreateProject(t, "", body())
		require.Equal(t, http.StatusCreated, status, answer)
		created := decodeCreatedProject(t, answer)
		assert.Nil(t, created.TeamID, answer)
		assert.Empty(t, owningTeam(t, created.ID))
	})

	t.Run("a project secret counts as no credential", func(t *testing.T) {
		t.Parallel()
		project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, false, nil)
		require.NoError(t, err)

		status, answer := anonymousCreateProject(t, harness.ProjectSecret(t, project), body())
		require.Equal(t, http.StatusCreated, status, answer)
		created := decodeCreatedProject(t, answer)
		assert.Nil(t, created.TeamID, answer)
		assert.Empty(t, owningTeam(t, created.ID))
	})
}

// Through the MCP endpoint createProject is a tool for a person's token with
// project.write, and its call makes the project theirs as over HTTP. A
// project secret is shown no such tool: it names no person whose team could
// own the project.
func TestCreateProjectThroughTheMCPEndpoint(t *testing.T) {
	t.Parallel()
	server := newMCPServer(t)
	connect := func(t *testing.T, bearer string) *sdk.ClientSession {
		t.Helper()
		session, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil).Connect(t.Context(),
			&sdk.StreamableClientTransport{
				Endpoint:   server.URL,
				HTTPClient: &http.Client{Transport: projectSecret{secret: bearer}},
			}, nil)
		require.NoError(t, err)
		t.Cleanup(func() { _ = session.Close() })
		return session
	}
	lists := func(t *testing.T, session *sdk.ClientSession, name string) bool {
		t.Helper()
		listed, err := session.ListTools(t.Context(), nil)
		require.NoError(t, err)
		for _, tool := range listed.Tools {
			if tool.Name == name {
				return true
			}
		}
		return false
	}

	t.Run("a person's token with project.write creates a project their team owns", func(t *testing.T) {
		t.Parallel()
		person, teamID := personWithTeam(t)
		session := connect(t, harness.AccessToken(t, person, helpers.EndpointAudience, "project.write"))
		require.True(t, lists(t, session, "createProject"))

		result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
			Name:      "createProject",
			Arguments: map[string]any{"body": map[string]any{"name": helpers.ProjectName(), "seed_defaults": false, "team_id": teamID}},
		})
		require.NoError(t, err)
		require.False(t, result.IsError, mcpText(t, result))
		created := decodeCreatedProject(t, mcpText(t, result))
		require.NotNil(t, created.TeamID)
		assert.Equal(t, teamID, *created.TeamID)
		assert.Equal(t, teamID, owningTeam(t, created.ID))
	})

	t.Run("a person's token without project.write is not shown it", func(t *testing.T) {
		t.Parallel()
		person, _ := personWithTeam(t)
		assert.False(t, lists(t, connect(t, harness.AccessToken(t, person, helpers.EndpointAudience, "user.read")), "createProject"))
	})

	t.Run("a project secret is not shown it", func(t *testing.T) {
		t.Parallel()
		project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, false, nil)
		require.NoError(t, err)
		session := connect(t, harness.ProjectSecret(t, project))
		assert.True(t, lists(t, session, "getProject"), "the secret is shown the project's tools")
		assert.False(t, lists(t, session, "createProject"))
	})
}

// anonymousCreateProject sends createProject with bearer, or with no
// Authorization header when bearer is empty.
func anonymousCreateProject(t *testing.T, bearer, body string) (int, string) {
	t.Helper()
	if bearer != "" {
		return bearerCall(t, bearer, http.MethodPost, "/projects", body)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.APIBaseURL(t)+"/projects", strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := harness.EnsureHttpClient(t).Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(raw)
}
