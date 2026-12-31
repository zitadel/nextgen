//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/api/client"
	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/mcp"
)

// projectSecret sends a project's secret with every request, as an MCP
// client configured with a header does.
type projectSecret struct{ secret string }

func (p projectSecret) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+p.secret)
	return http.DefaultTransport.RoundTrip(r)
}

// newMCPServer mounts the MCP endpoint over the API as mcp.enabled does: a
// tool call is the operation's own request to the API's handler, whose every
// answer is checked against the spec.
func newMCPServer(t *testing.T) *httptest.Server {
	t.Helper()
	handler, err := mcp.New(mcp.Config{
		Version:    "0.0.0-test",
		Document:   openapibundled.Reader(),
		PathPrefix: client.PathPrefix,
		API: internalapi.ThroughEndpoint(harness.SpecChecked(t,
			internalapi.WithSessionStateNoStore(internalapi.WithCSRFRequest(harness.EnsureAPIServers(t).API)))),
		Authenticate: func(ctx context.Context, bearer string) (mcp.Credential, bool, error) {
			credential, ok, err := harness.EnsureSecurityHandler(t).CredentialOfBearer(internalapi.ThroughEndpointContext(ctx), bearer)
			return mcp.Credential{ProjectID: credential.ProjectID, Covers: credential.Covers}, ok, err
		},
	})
	require.NoError(t, err)
	server := httptest.NewServer(helpers.WithProofs(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r.WithContext(middleware.WithCorrelation(r.Context())))
	})))
	t.Cleanup(server.Close)
	return server
}

func connectMCP(t *testing.T, server *httptest.Server, project *domain.Project) *sdk.ClientSession {
	t.Helper()
	return connectMCPAt(t, server, "", project)
}

// connectMCPAt connects to a URL below the endpoint, which chooses the tool
// sets it lists.
func connectMCPAt(t *testing.T, server *httptest.Server, below string, project *domain.Project) *sdk.ClientSession {
	t.Helper()
	session, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil).Connect(t.Context(),
		&sdk.StreamableClientTransport{
			Endpoint:   server.URL + below,
			HTTPClient: &http.Client{Transport: projectSecret{secret: harness.ProjectSecret(t, project)}},
		}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// mcpText is a result's answer: its first block, which carries any note the
// endpoint adds under _notes.
func mcpText(t *testing.T, result *sdk.CallToolResult) string {
	t.Helper()
	require.NotEmpty(t, result.Content)
	content, ok := result.Content[0].(*sdk.TextContent)
	require.True(t, ok)
	return content.Text
}

// TestMCPEndpoint calls the API's operations as tools with a project's
// secret: the endpoint takes the credential the API takes, and a call answers
// what the same request answers over HTTP.
func TestMCPEndpoint(t *testing.T) {
	t.Parallel()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	server := newMCPServer(t)
	session := connectMCP(t, server, project)

	t.Run("a call that names no project reads the credential's own", func(t *testing.T) {
		result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "getProject"})
		require.NoError(t, err)
		require.False(t, result.IsError, mcpText(t, result))

		var read struct {
			ID string `json:"id"`
		}
		require.NoError(t, json.Unmarshal([]byte(mcpText(t, result)), &read))
		assert.Equal(t, project.ID, read.ID)
	})

	t.Run("a read the spec marks on a POST is a tool", func(t *testing.T) {
		result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "queryUsers"})
		require.NoError(t, err)
		require.False(t, result.IsError, mcpText(t, result))
		assert.Contains(t, mcpText(t, result), `"users"`)
		assert.Equal(t, project.ID, result.Meta["zitadel.com/project_id"], "a call that names no project says which it read")
	})

	t.Run("a request the API refuses is an error result with the API's error", func(t *testing.T) {
		result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
			Name:      "getUser",
			Arguments: map[string]any{"user_id": "user_01JZ8Y3V4Q0K7N2M5P6R8S9T0W"},
		})
		require.NoError(t, err)
		assert.True(t, result.IsError)
		assert.Contains(t, mcpText(t, result), `"status":404`)
	})

	t.Run("another project is out of the credential's reach", func(t *testing.T) {
		other, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
		require.NoError(t, err)

		result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
			Name:      "getProject",
			Arguments: map[string]any{"project_id": other.ID},
		})
		require.NoError(t, err)
		assert.True(t, result.IsError, mcpText(t, result))
	})

	t.Run("a project secret is no person: it is shown none of a person's own reads, and a call is refused", func(t *testing.T) {
		listed, err := session.ListTools(t.Context(), nil)
		require.NoError(t, err)
		for _, tool := range listed.Tools {
			assert.NotContains(t, []string{"getMyUser", "listMyProjects", "listMyTeams", "getMyUserSchema", "listMyPasskeys", "listMyIdentityLinks", "getMyPasswordState", "listMySessions"}, tool.Name)
		}

		result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "getMyUser"})
		require.NoError(t, err)
		assert.True(t, result.IsError, mcpText(t, result))
		assert.Contains(t, mcpText(t, result), `"status":401`)
	})

	t.Run("an id cannot name another operation's path", func(t *testing.T) {
		result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
			Name:      "getUser",
			Arguments: map[string]any{"user_id": "../projects/" + project.ID},
		})
		require.NoError(t, err)
		assert.True(t, result.IsError, mcpText(t, result))
		assert.NotContains(t, mcpText(t, result), project.Name)
	})

	t.Run("a project secret is shown every tool but a person's own reads, as its scope covers every operation", func(t *testing.T) {
		var names []string
		for tool, err := range session.Tools(t.Context(), nil) {
			require.NoError(t, err)
			names = append(names, tool.Name)
		}
		for _, name := range []string{"getProject", "queryUsers", "createTeam", "deleteUser", "publishApplication", "createInvitation", "createProjectClaim"} {
			assert.Contains(t, names, name)
		}
		assert.NotContains(t, names, "createSession", "an application calls it while a user signs in")
	})

	t.Run("a URL that chooses tool sets lists theirs, and refuses a write when it reads only", func(t *testing.T) {
		narrowed := connectMCPAt(t, server, "/x/projects,teams/readonly", project)
		var names []string
		for tool, err := range narrowed.Tools(t.Context(), nil) {
			require.NoError(t, err)
			names = append(names, tool.Name)
		}
		assert.ElementsMatch(t, []string{"queryProjects", "getProject", "listProjectMembers", "getProjectClaimStatus", "listProjectDomains", "getProjectDomain", "queryTeams", "getTeam"}, names)

		read, err := narrowed.CallTool(t.Context(), &sdk.CallToolParams{Name: "getProject"})
		require.NoError(t, err)
		require.False(t, read.IsError, mcpText(t, read))
		assert.Contains(t, mcpText(t, read), project.ID)

		write, err := narrowed.CallTool(t.Context(), &sdk.CallToolParams{
			Name:      "createTeam",
			Arguments: map[string]any{"body": map[string]any{"name": "refused-" + helpers.ProjectName()}},
		})
		require.NoError(t, err)
		require.True(t, write.IsError)
		assert.Contains(t, mcpText(t, write), "reads only")

		teams, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "queryTeams"})
		require.NoError(t, err)
		require.False(t, teams.IsError, mcpText(t, teams))
		assert.NotContains(t, mcpText(t, teams), "refused-", "nothing was created")
	})

	t.Run("an operation that answers with a credential answers the tool with it", func(t *testing.T) {
		result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
			Name: "publishApplication",
			Arguments: map[string]any{"body": map[string]any{"application": map[string]any{
				"slug": "shop",
				"name": "Shop",
				"clients": []any{map[string]any{
					"slug":          "web",
					"type":          "confidential",
					"grant_types":   []any{"authorization_code"},
					"redirect_uris": []any{"https://web.example.com/callback"},
				}},
			}}},
		})
		require.NoError(t, err)
		require.False(t, result.IsError, mcpText(t, result))
		var published struct {
			ClientSecrets []struct {
				Client string `json:"client"`
				Secret string `json:"secret"`
			} `json:"client_secrets"`
		}
		require.NoError(t, json.Unmarshal([]byte(mcpText(t, result)), &published))
		require.Len(t, published.ClientSecrets, 1)
		assert.Equal(t, "web", published.ClientSecrets[0].Client)
		assert.NotEmpty(t, published.ClientSecrets[0].Secret)
	})

	t.Run("a project's claim is started through its tool, which answers with the link", func(t *testing.T) {
		result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "createProjectClaim"})
		require.NoError(t, err)
		require.False(t, result.IsError, mcpText(t, result))
		var claim struct {
			ClaimURL string `json:"claim_url"`
		}
		require.NoError(t, json.Unmarshal([]byte(mcpText(t, result)), &claim))
		assert.NotEmpty(t, claim.ClaimURL)
	})

	t.Run("an invitation is created through its tool, which answers with the link", func(t *testing.T) {
		claimed, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
		require.NoError(t, err)
		claimProject(t, claimed.ID)
		result, err := connectMCP(t, server, claimed).CallTool(t.Context(), &sdk.CallToolParams{
			Name: "createInvitation",
			Arguments: map[string]any{"body": map[string]any{
				"type":           "project_member",
				"project_member": map[string]any{"role": "viewer"},
			}},
		})
		require.NoError(t, err)
		require.False(t, result.IsError, mcpText(t, result))
		var invitation struct {
			Link string `json:"link"`
		}
		require.NoError(t, json.Unmarshal([]byte(mcpText(t, result)), &invitation))
		assert.NotEmpty(t, invitation.Link)
	})

	t.Run("a write is the operation's own request, and the API records it", func(t *testing.T) {
		name := helpers.TeamName()
		result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
			Name:      "createTeam",
			Arguments: map[string]any{"body": map[string]any{"name": name}},
		})
		require.NoError(t, err)
		require.False(t, result.IsError, mcpText(t, result))

		listed, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "queryTeams"})
		require.NoError(t, err)
		require.False(t, listed.IsError, mcpText(t, listed))
		assert.Contains(t, mcpText(t, listed), name)
	})

	t.Run("a delete is not sent when nobody at the client can be asked", func(t *testing.T) {
		created, err := session.CallTool(t.Context(), &sdk.CallToolParams{
			Name:      "createTeam",
			Arguments: map[string]any{"body": map[string]any{"name": helpers.TeamName()}},
		})
		require.NoError(t, err)
		require.False(t, created.IsError, mcpText(t, created))
		var team struct {
			ID string `json:"id"`
		}
		require.NoError(t, json.Unmarshal([]byte(mcpText(t, created)), &team))

		// This client declares that it asks nobody, so the endpoint refuses
		// the call and says why, and nothing was sent.
		refused, err := session.CallTool(t.Context(), &sdk.CallToolParams{
			Name:      "deactivateTeam",
			Arguments: map[string]any{"team_id": team.ID},
		})
		require.NoError(t, err)
		require.True(t, refused.IsError)
		assert.Contains(t, mcpText(t, refused), "cannot ask its user")

		read, err := session.CallTool(t.Context(), &sdk.CallToolParams{
			Name:      "getTeam",
			Arguments: map[string]any{"team_id": team.ID},
		})
		require.NoError(t, err)
		require.False(t, read.IsError, mcpText(t, read))
		assert.Contains(t, mcpText(t, read), `"active"`)
	})

	t.Run("a credential the API refuses is refused with 401", func(t *testing.T) {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL,
			strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer not-a-secret")

		res, err := harness.EnsureHttpClient(t).Do(req)
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()
		assert.Equal(t, http.StatusUnauthorized, res.StatusCode)
	})
}
