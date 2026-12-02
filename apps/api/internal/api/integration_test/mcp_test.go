//go:build postgres_integration || spanner_integration || sqlite_integration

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
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r.WithContext(middleware.WithCorrelation(r.Context())))
	}))
	t.Cleanup(server.Close)
	return server
}

func connectMCP(t *testing.T, server *httptest.Server, project *domain.Project) *sdk.ClientSession {
	t.Helper()
	session, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil).Connect(t.Context(),
		&sdk.StreamableClientTransport{
			Endpoint:   server.URL,
			HTTPClient: &http.Client{Transport: projectSecret{secret: harness.ProjectSecret(t, project)}},
		}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func mcpText(t *testing.T, result *sdk.CallToolResult) string {
	t.Helper()
	require.Len(t, result.Content, 1)
	content, ok := result.Content[0].(*sdk.TextContent)
	require.True(t, ok)
	return content.Text
}

// TestMCPEndpoint calls the API's operations as tools with a project's
// secret: the endpoint takes the credential the API takes, and a call answers
// what the same request answers over HTTP.
func TestMCPEndpoint(t *testing.T) {
	t.Parallel()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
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
		other, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)

		result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
			Name:      "getProject",
			Arguments: map[string]any{"project_id": other.ID},
		})
		require.NoError(t, err)
		assert.True(t, result.IsError, mcpText(t, result))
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

	t.Run("a project secret is shown every tool, as its scope covers every operation", func(t *testing.T) {
		var names []string
		for tool, err := range session.Tools(t.Context(), nil) {
			require.NoError(t, err)
			names = append(names, tool.Name)
		}
		for _, name := range []string{"getProject", "queryUsers", "createTeam", "deleteUser", "publishApplication", "createInvitation", "createProjectClaim", "buildRelease", "getToolSchema"} {
			assert.Contains(t, names, name)
		}
		assert.NotContains(t, names, "createSession", "an application calls it while a user signs in")
	})

	t.Run("a body too long to list is read with getToolSchema, and a wrong one is refused naming the field", func(t *testing.T) {
		var listed *sdk.Tool
		for tool, err := range session.Tools(t.Context(), nil) {
			require.NoError(t, err)
			if tool.Name == "publishBranding" {
				listed = tool
			}
		}
		require.NotNil(t, listed)
		encoded, err := json.Marshal(listed.InputSchema)
		require.NoError(t, err)
		assert.Contains(t, string(encoded), "getToolSchema", "the listed body says where its schema is")
		assert.NotContains(t, string(encoded), "branding-theme-side")

		schema, err := session.CallTool(t.Context(), &sdk.CallToolParams{
			Name:      "getToolSchema",
			Arguments: map[string]any{"tool": "publishBranding"},
		})
		require.NoError(t, err)
		require.False(t, schema.IsError, mcpText(t, schema))
		assert.Contains(t, mcpText(t, schema), `"branding-theme-side"`)
		assert.Contains(t, mcpText(t, schema), `"centered"`, "the layouts the body takes")

		refused, err := session.CallTool(t.Context(), &sdk.CallToolParams{
			Name:      "publishBranding",
			Arguments: map[string]any{"body": map[string]any{"layout": "diagonal"}},
		})
		require.NoError(t, err)
		require.True(t, refused.IsError)
		var answer struct {
			Status int `json:"status"`
			Error  struct {
				Code    string `json:"code"`
				Details struct {
					Details struct {
						Fields []string `json:"fields"`
					} `json:"details"`
				} `json:"details"`
			} `json:"error"`
		}
		require.NoError(t, json.Unmarshal([]byte(mcpText(t, refused)), &answer), mcpText(t, refused))
		assert.Equal(t, http.StatusBadRequest, answer.Status)
		assert.Equal(t, "req.invalid", answer.Error.Code)
		assert.Equal(t, []string{"layout"}, answer.Error.Details.Details.Fields)

		// Whatever the body got wrong, the refusal names where: a value of
		// the wrong type, a field the body has no property for, and a field
		// missing below the top.
		for body, fields := range map[string][]string{
			`{"theme":"dark"}`:                 {"theme"},
			`{"layuot":"split"}`:               {"layuot"},
			`{"typography":{"font_family":5}}`: {"typography.font_family"},
		} {
			var arguments map[string]any
			require.NoError(t, json.Unmarshal([]byte(`{"body":`+body+`}`), &arguments))
			refused, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "publishBranding", Arguments: arguments})
			require.NoError(t, err)
			require.True(t, refused.IsError, body)
			require.NoError(t, json.Unmarshal([]byte(mcpText(t, refused)), &answer), mcpText(t, refused))
			assert.Equal(t, "req.invalid", answer.Error.Code, body)
			assert.Equal(t, fields, answer.Error.Details.Details.Fields, body)
		}
		missing, err := session.CallTool(t.Context(), &sdk.CallToolParams{
			Name:      "publishApplication",
			Arguments: map[string]any{"body": map[string]any{"application": map[string]any{"slug": "shop"}}},
		})
		require.NoError(t, err)
		require.True(t, missing.IsError)
		require.NoError(t, json.Unmarshal([]byte(mcpText(t, missing)), &answer), mcpText(t, missing))
		assert.Equal(t, []string{"application.name", "application.clients"}, answer.Error.Details.Details.Fields)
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
		claimed, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		claimProject(t, claimed.ID)
		result, err := connectMCP(t, server, claimed).CallTool(t.Context(), &sdk.CallToolParams{
			Name: "createInvitation",
			Arguments: map[string]any{"body": map[string]any{
				"type":           "project_member",
				"project_member": map[string]any{"relation": "viewer"},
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

		// The endpoint answers the call with its question. This client has
		// nobody to put it to, so the call ends there and nothing was sent.
		_, err = session.CallTool(t.Context(), &sdk.CallToolParams{
			Name:      "deactivateTeam",
			Arguments: map[string]any{"team_id": team.ID},
		})
		require.ErrorContains(t, err, "confirm")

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
