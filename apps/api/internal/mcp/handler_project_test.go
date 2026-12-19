package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
)

const scopedProject = "proj_us1_01J"

// newProjectEndpoint serves a project's own endpoint (ADR 103 §8) over a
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
			return strings.HasPrefix(path, "/projects/{project_id}/") && !strings.Contains(path, "/members")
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
	assert.Contains(t, session.InitializeResult().Instructions, "serves the project "+scopedProject+" alone")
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

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "getUser", Arguments: map[string]any{"project_id": scopedProject, "user_id": "user_1"}})
	require.NoError(t, err)
	assert.True(t, result.IsError)
	var notes []string
	for _, content := range result.Content {
		if text, ok := content.(*sdk.TextContent); ok {
			notes = append(notes, text.Text)
		}
	}
	assert.Contains(t, strings.Join(notes, "\n"), apiPrefix+"/projects/"+scopedProject+"/mcp")
}
