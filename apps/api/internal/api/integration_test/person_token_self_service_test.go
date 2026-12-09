//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	api "go.zitadel.com/zitadel/v5/api"
)

// TestSelfServiceThroughAPersonsToken pins ADR 094 §5 for the operations a
// person runs on their own behalf: updating their profile and answering an
// invitation take their token, so an agent acting for them reaches them as
// MCP tools. A project secret names no person and is shown none of them.
func TestSelfServiceThroughAPersonsToken(t *testing.T) {
	t.Parallel()
	server := newMCPServer(t)

	platform := harness.EnsurePlatformProject(t)
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	ownerID, owningTeamID := harness.CreateUserOwnedByTeam(t, platform.ID)
	cleanupPlatformUserAndTeam(t, ownerID)
	harness.SeedOwningTeam(t, project.ID, owningTeamID)
	owner, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	owner.SetSessionToken(platformSessionCookie(t, ownerID).Value)
	owner.SetProject(harness.EnsurePlatformProject(t).ID)

	// invite has the owner invite a project member and returns the token
	// the invitation's link carries.
	invite := func(t *testing.T) string {
		t.Helper()
		resp, err := owner.CreateInvitation(t.Context(),
			api.NewCreateInvitationProjectMemberRequestCreateInvitationRequest(projectMemberInvitation(api.InvitationProjectMemberPayloadRoleAdmin, "Jane Doe")),
			api.CreateInvitationParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		created, ok := resp.(*api.CreateInvitationResponse)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		member, ok := created.GetCreateInvitationProjectMemberResponse()
		require.True(t, ok)
		link, err := url.Parse(member.Link)
		require.NoError(t, err)
		token, ok := strings.CutPrefix(link.Fragment, "token=")
		require.True(t, ok, link.Fragment)
		return token
	}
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
	listed := func(t *testing.T, session *sdk.ClientSession) map[string]bool {
		t.Helper()
		tools, err := session.ListTools(t.Context(), nil)
		require.NoError(t, err)
		names := map[string]bool{}
		for _, tool := range tools.Tools {
			names[tool.Name] = true
		}
		return names
	}
	call := func(t *testing.T, session *sdk.ClientSession, name string, arguments map[string]any) string {
		t.Helper()
		result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: arguments})
		require.NoError(t, err)
		require.False(t, result.IsError, mcpText(t, result))
		return mcpText(t, result)
	}
	selfService := []string{"updateMyUser", "lookupInvitation", "acceptInvitation", "rejectInvitation"}

	t.Run("a person's token looks up, accepts and rejects invitations", func(t *testing.T) {
		t.Parallel()
		person, _ := personWithPersonalTeam(t)
		session := connect(t, harness.AccessToken(t, person, helpers.EndpointAudience, "role_assignment.read", "role_assignment.create", "project.write"))
		tools := listed(t, session)
		for _, name := range []string{"lookupInvitation", "acceptInvitation", "rejectInvitation"} {
			assert.True(t, tools[name], name)
		}
		assert.False(t, tools["updateMyUser"], "user.write was not granted")

		// Rejected first: once they are a member, a further invitation to the
		// project is refused as already answered.
		rejected := invite(t)
		assert.Contains(t, call(t, session, "rejectInvitation", map[string]any{"body": map[string]any{"token": rejected}}), `"status":"rejected"`)

		accepted := invite(t)
		assert.Contains(t, call(t, session, "lookupInvitation", map[string]any{"body": map[string]any{"token": accepted}}), `"status":"pending"`)
		assert.Contains(t, call(t, session, "acceptInvitation", map[string]any{"body": map[string]any{"token": accepted}}), `"status":"accepted"`)
		assert.Contains(t, call(t, session, "getProject", map[string]any{"project_id": project.ID}), project.ID,
			"accepted, the person's own token reads the project")
	})

	t.Run("a person's token updates their profile", func(t *testing.T) {
		t.Parallel()
		person, _ := personWithPersonalTeam(t)
		session := connect(t, harness.AccessToken(t, person, helpers.EndpointAudience, "user.write"))
		require.True(t, listed(t, session)["updateMyUser"])

		answer := call(t, session, "updateMyUser", map[string]any{"body": map[string]any{"attributes": map[string]any{"nickname": "Agent-made"}}})
		assert.Contains(t, answer, `"nickname":"Agent-made"`)
	})

	t.Run("a project secret is shown none of them", func(t *testing.T) {
		t.Parallel()
		tools := listed(t, connect(t, harness.ProjectSecret(t, project)))
		require.True(t, tools["getProject"], "the secret is shown the project's tools")
		for _, name := range selfService {
			assert.False(t, tools[name], name)
		}
	})
}
