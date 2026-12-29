package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
)

const scopedProject = "proj_us1_01J"

// projectAccess are the paths of a project's access, the platform's.
var projectAccess = regexp.MustCompile(`/(members|role_assignments|invitations)\b`)

// newProjectEndpoint serves a project's own endpoint (ADR 104 §8) over a
// fake API, mounted as the server mounts it: the project is the URL's.
// serves offers the operations a cell serves: a project's, but not its
// access.
func newProjectEndpoint(t *testing.T, api *fakeAPI) endpoint {
	t.Helper()
	const mount = apiPrefix + "/projects/{project_id}/mcp"
	handler, err := New(Config{
		Version:    "0.0.0-test",
		Document:   openapibundled.Reader(),
		PathPrefix: apiPrefix,
		MountPath:  mount,
		ProjectOf:  func(r *http.Request) string { return r.PathValue("project_id") },
		Serves: func(path string) bool {
			return strings.HasPrefix(path, "/projects/{project_id}") && !projectAccess.MatchString(path)
		},
		API: api,
		Authenticate: func(_ context.Context, bearer string) (Credential, bool, error) {
			if bearer != platformPerson {
				return Credential{}, false, nil
			}
			return Credential{ProjectID: "proj_platform", Person: true, Covers: byScope(everyScope)}, true, nil
		},
	})
	require.NoError(t, err)
	mux := http.NewServeMux()
	mux.Handle(mount, handler)
	mux.Handle(mount+"/", handler)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return endpoint{url: server.URL + apiPrefix + "/projects/" + scopedProject + "/mcp", api: api}
}

// A project's own endpoint lists only what its cell serves, and its tools act
// on its project: a call that names none means it, also a person's, and one
// that names another is refused without a request.
func TestProjectEndpointActsOnItsProjectAlone(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{"id":"user_1"}`}
	session := newProjectEndpoint(t, api).connectWith(t, &person{}, platformPerson)

	names := toolNames(t, session)
	assert.Contains(t, names, "getUser")
	assert.NotContains(t, names, "listProjectMembers", "a project's access is the platform's")
	assert.False(t, slices.Contains(names, "getMyPlatformUser"), "the platform's own tools are the platform's")

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "getUser", Arguments: map[string]any{"user_id": "user_1"}})
	require.NoError(t, err)
	assert.False(t, result.IsError, textOf(t, result))
	result, err = session.CallTool(t.Context(), &sdk.CallToolParams{Name: "getUser", Arguments: map[string]any{"project_id": scopedProject, "user_id": "user_2"}})
	require.NoError(t, err)
	assert.False(t, result.IsError, textOf(t, result))
	result, err = session.CallTool(t.Context(), &sdk.CallToolParams{Name: "getUser", Arguments: map[string]any{"project_id": "proj_eu1_01J", "user_id": "user_3"}})
	require.NoError(t, err)
	assert.True(t, result.IsError)
	assert.Contains(t, textOf(t, result), "serves the project "+scopedProject+" alone")

	sent := api.requests()
	require.Len(t, sent, 2)
	assert.Equal(t, apiPrefix+"/projects/"+scopedProject+"/users/user_1", sent[0].Target)
	assert.Equal(t, apiPrefix+"/projects/"+scopedProject+"/users/user_2", sent[1].Target)
}

func TestProjectEndpointSaysWhichProjectItServes(t *testing.T) {
	t.Parallel()
	session := newProjectEndpoint(t, &fakeAPI{status: http.StatusOK, body: `{}`}).connectWith(t, &person{}, platformPerson)
	said := session.InitializeResult().Instructions
	assert.Contains(t, said, "serves the project "+scopedProject+" alone")
	assert.NotContains(t, said, platformAccountsSet, "its URL refuses the platform's sets")
}

// The instructions of a project's endpoint, in both ways a client opens a
// connection, send it to no tool the endpoint does not list, and ask for no
// project_id.
func TestProjectEndpointsInstructionsNameOnlyItsTools(t *testing.T) {
	t.Parallel()
	e := newProjectEndpoint(t, &fakeAPI{status: http.StatusOK, body: `{}`})
	res := e.post(t, platformPerson, "2025-06-18", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"old","version":"0"}}}`)
	var opened sdk.InitializeResult
	resultOf(t, res, &opened)
	for revision, said := range map[string]string{
		"initialize":      opened.Instructions,
		"server/discover": e.connectWith(t, &person{}, platformPerson).InitializeResult().Instructions,
	} {
		assert.True(t, strings.HasPrefix(said, projectInstructions), revision)
		assert.Contains(t, said, "project_id may be left out", revision)
		for _, elsewhere := range []string{"getMyPlatformUser", "listMyProjects", "queryPlatformUsers", "name it on every call", "zitadel-add-login"} {
			assert.NotContains(t, said, elsewhere, revision)
		}
	}
}

// The tools of a project's endpoint, as a client lists them, name no
// operation the endpoint does not offer, and say of project_id what it means
// there.
func TestProjectEndpointsToolsNameOnlyItsTools(t *testing.T) {
	t.Parallel()
	session := newProjectEndpoint(t, &fakeAPI{status: http.StatusOK, body: `{}`}).connectWith(t, &person{}, platformPerson)
	listed, err := session.ListTools(t.Context(), nil)
	require.NoError(t, err)
	require.NotEmpty(t, listed.Tools)
	require.Empty(t, listed.NextCursor)

	c, err := readCatalog(openapibundled.Reader())
	require.NoError(t, err)
	elsewhere := map[string]bool{}
	for _, op := range c.operations {
		// An id such as search is a word like any other.
		if op.id != strings.ToLower(op.id) && (!strings.HasPrefix(op.path, "/projects/{project_id}") || projectAccess.MatchString(op.path)) {
			elsewhere[op.id] = true
		}
	}
	require.True(t, elsewhere["listMyProjects"])

	words := regexp.MustCompile(`[A-Za-z]+`)
	for _, tool := range listed.Tools {
		encoded, err := json.Marshal(tool)
		require.NoError(t, err)
		for _, word := range words.FindAllString(string(encoded), -1) {
			assert.False(t, elsewhere[word], "%s names %s, which the endpoint does not list", tool.Name, word)
		}
		schema, ok := tool.InputSchema.(map[string]any)
		require.True(t, ok, tool.Name)
		if project, ok := schema["properties"].(map[string]any)[projectArgument].(map[string]any); ok {
			assert.Equal(t, projectScopedDefault, project["description"], tool.Name)
		}
	}
}

// A project's own endpoint has metadata only for the sets it serves, as it
// refuses a URL that names another.
func TestProjectEndpointsToolSetsAreTheOnesItServes(t *testing.T) {
	t.Parallel()
	sets, err := ToolSets(openapibundled.Reader(), func(path string) bool {
		return strings.HasPrefix(path, "/projects/{project_id}/")
	})
	require.NoError(t, err)
	assert.Contains(t, sets, "users")
	assert.NotContains(t, sets, platformSet)
	assert.NotContains(t, sets, platformAccountsSet)
}

// The platform's endpoint does not reach into another cell's project: the
// API answers 421, and the result names the project's own endpoint.
func TestPlatformEndpointNamesTheProjectEndpointOfAMisdirectedCall(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusMisdirectedRequest, body: `{"code":"cell.misdirected","message":"another cell"}`}
	handler, err := New(Config{
		Version:         "0.0.0-test",
		Document:        openapibundled.Reader(),
		PathPrefix:      apiPrefix,
		API:             api,
		ProjectEndpoint: apiPrefix + "/projects/{project_id}/mcp",
		Authenticate: func(context.Context, string) (Credential, bool, error) {
			return Credential{ProjectID: "proj_platform", Person: true, Covers: byScope(everyScope)}, true, nil
		},
	})
	require.NoError(t, err)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	session := endpoint{url: server.URL, api: api}.connectWith(t, &person{}, platformPerson)

	for _, call := range []*sdk.CallToolParams{
		{Name: "getUser", Arguments: map[string]any{"project_id": scopedProject, "user_id": "user_1"}},
		// The project is in the query, not in the path.
		{Name: "search", Arguments: map[string]any{"project_id": scopedProject, "body": map[string]any{"query": "acme"}}},
	} {
		result, err := session.CallTool(t.Context(), call)
		require.NoError(t, err, call.Name)
		assert.True(t, result.IsError, call.Name)
		var notes []string
		for _, content := range result.Content {
			if text, ok := content.(*sdk.TextContent); ok {
				notes = append(notes, text.Text)
			}
		}
		assert.Contains(t, strings.Join(notes, "\n"), apiPrefix+"/projects/"+scopedProject+"/mcp", call.Name)
	}
}

// projectDiscovery is the discovery of a project's own endpoint, as the
// server builds it: its project stands in its URLs as {project_id}.
var projectDiscovery = Discovery{
	Resource:             "https://zitadel.example/api/v1/projects/{project_id}/mcp",
	MetadataURL:          "https://zitadel.example/.well-known/oauth-protected-resource/api/v1/projects/{project_id}/mcp",
	Path:                 "/.well-known/oauth-protected-resource/api/v1/projects/{project_id}/mcp",
	ProjectOf:            func(r *http.Request) string { return r.PathValue("project_id") },
	AuthorizationServers: []string{"https://zitadel.example/oauth"},
	Scopes:               func() ([]string, error) { return []string{"user.read"}, nil },
}

// A project's own endpoint is a resource of its own (ADR 104 §12): its
// metadata names its URL and the platform's issuer, so a client signs in at
// the platform for a token issued for that URL.
func TestProjectEndpointPublishesItsOwnMetadata(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.Handle(projectDiscovery.Path, MetadataHandler(projectDiscovery))
	mux.Handle(projectDiscovery.Path+"/", MetadataHandler(projectDiscovery))

	resourceAt := func(path string) (int, string) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		var document struct {
			Resource string   `json:"resource"`
			Servers  []string `json:"authorization_servers"`
		}
		if rec.Code == http.StatusOK {
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &document))
			assert.Equal(t, []string{"https://zitadel.example/oauth"}, document.Servers)
		}
		return rec.Code, document.Resource
	}

	code, resource := resourceAt("/.well-known/oauth-protected-resource/api/v1/projects/" + scopedProject + "/mcp")
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, "https://zitadel.example/api/v1/projects/"+scopedProject+"/mcp", resource)
	code, resource = resourceAt("/.well-known/oauth-protected-resource/api/v1/projects/" + scopedProject + "/mcp/x/users")
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, "https://zitadel.example/api/v1/projects/"+scopedProject+"/mcp/x/users", resource, "a URL below names that URL")
}

// A project's own endpoint challenges a client with its own metadata, not
// the platform's endpoint's.
func TestProjectEndpointChallengeNamesItsOwnMetadata(t *testing.T) {
	t.Parallel()
	const mount = apiPrefix + "/projects/{project_id}/mcp"
	discovery := projectDiscovery
	handler, err := New(Config{
		Document:   openapibundled.Reader(),
		PathPrefix: apiPrefix,
		MountPath:  mount,
		ProjectOf:  func(r *http.Request) string { return r.PathValue("project_id") },
		API:        &fakeAPI{status: http.StatusOK},
		Authenticate: func(context.Context, string) (Credential, bool, error) {
			return Credential{}, false, nil
		},
		Discovery: &discovery,
	})
	require.NoError(t, err)
	mux := http.NewServeMux()
	mux.Handle(mount, handler)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, apiPrefix+"/projects/"+scopedProject+"/mcp", strings.NewReader(`{}`)))
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Equal(t,
		`Bearer resource_metadata="https://zitadel.example/.well-known/oauth-protected-resource/api/v1/projects/`+scopedProject+`/mcp"`,
		rec.Header().Get("WWW-Authenticate"))
}
