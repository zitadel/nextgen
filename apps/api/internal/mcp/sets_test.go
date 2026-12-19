package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadSelection(t *testing.T) {
	t.Parallel()
	known := []string{"publish_configuration", "teams", "users"}
	for below, want := range map[string]selection{
		"":                             {},
		"/":                            {},
		"/readonly":                    {readOnly: true},
		"/readonly/":                   {readOnly: true},
		"/x/users":                     {sets: []string{"users"}},
		"/x/users,teams/":              {sets: []string{"users", "teams"}},
		"/x/users,users":               {sets: []string{"users"}},
		"/x/users/readonly":            {sets: []string{"users"}, readOnly: true},
		"/x/all,publish_configuration": {sets: []string{"all", "publish_configuration"}},
		"/x/all/readonly":              {sets: []string{"all"}, readOnly: true},
	} {
		got, err := readSelection(below, known)
		require.NoError(t, err, below)
		assert.Equal(t, want, got, below)
	}
	for _, below := range []string{
		"/x/", "/x", "/x/nope", "/x/users,", "/x/Users", "/readonly/x/users", "/x/users/teams",
		"/x/users/readonly/readonly", "/other", "/x/users/write",
	} {
		_, err := readSelection(below, known)
		assert.Error(t, err, below)
	}

	_, err := readSelection("/x/nope", known)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "publish_configuration, teams, users", "a refusal names the sets there are")

	grammar, err := readSelection("/x/nope", nil)
	require.NoError(t, err, "without the sets only the grammar is checked")
	assert.Equal(t, []string{"nope"}, grammar.sets)
	_, err = readSelection("/x/No-pe", nil)
	assert.Error(t, err)
}

// A URL that names tool sets lists their tools and no other, and a URL that
// reads only lists the tools that read. A plain URL lists every set but the
// heavy tools', which a URL lists only by name.
func TestURLChoosesTheToolSets(t *testing.T) {
	t.Parallel()
	e := newEndpoint(t, everyScope, &fakeAPI{status: http.StatusOK})
	names := func(t *testing.T, below string) []string {
		t.Helper()
		return toolNames(t, e.connectTo(t, below, &person{}, testSecret))
	}

	t.Run("a plain URL lists every set but a heavy tool's", func(t *testing.T) {
		t.Parallel()
		all := names(t, "")
		assert.Contains(t, all, "createUser")
		assert.Contains(t, all, "publishBranding")
		assert.NotContains(t, all, "publishConfiguration")
	})
	t.Run("a URL that names sets lists theirs", func(t *testing.T) {
		t.Parallel()
		assert.ElementsMatch(t, []string{
			"createUser", "queryUsers", "getUser", "updateUser", "deleteUser", "listUserIdentityLinks",
			"listUserPasskeys", "deleteUserPasskey", "getUserPasswordState", "setUserPassword", "revokeUserConsents", "listUserTeams", "search",
			"getMyUser", "updateMyUser", "getMyUserSchema", "listMyTeams", "listMyPasskeys", "listMyIdentityLinks", "getMyPasswordState",
			"createMyPersonalAccessToken", "listMyPersonalAccessTokens", "revokeMyPersonalAccessToken",
			"listMySessions", "listMyConsents",
		}, names(t, "/x/users,search"))
	})
	t.Run("a URL that reads only lists the tools that read", func(t *testing.T) {
		t.Parallel()
		assert.ElementsMatch(t, []string{
			"queryUsers", "getUser", "listUserIdentityLinks", "listUserPasskeys", "getUserPasswordState", "listUserTeams",
			"getMyUser", "getMyUserSchema", "listMyTeams", "listMyPasskeys", "listMyIdentityLinks", "getMyPasswordState",
			"listMyPersonalAccessTokens",
			"listMySessions", "listMyConsents",
		}, names(t, "/x/users/readonly"))
		reads := names(t, "/readonly")
		assert.Contains(t, reads, "evaluatePolicy", "a POST the spec marks read-only")
		assert.NotContains(t, reads, "createUser")
		assert.NotContains(t, reads, "deleteUser")
	})
	t.Run("a heavy tool is listed where the URL names its set", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, []string{"publishConfiguration"}, names(t, "/x/publish_configuration"))
		both := names(t, "/x/all,publish_configuration")
		assert.Contains(t, both, "publishConfiguration")
		assert.Contains(t, both, "createUser")
	})
	t.Run("the scopes still narrow what the URL chooses", func(t *testing.T) {
		t.Parallel()
		assert.ElementsMatch(t, []string{
			"getUser", "queryUsers", "getUserPasswordState", "listUserIdentityLinks", "listUserPasskeys",
			"getMyUser", "getMyPasswordState", "listMyIdentityLinks", "listMyPasskeys", "listMyConsents",
		}, toolNames(t, e.connectTo(t, "/x/users,teams", &person{}, userReader)), "user.read covers no team's tool")
	})
}

// What a URL does not list is not sent: a write on a URL that reads only, and
// a tool of a set the URL does not name, are refused before any request is
// made, saying how the person lists the tool.
func TestURLRefusesACallOutsideWhatItChooses(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{}`}
	e := newEndpoint(t, everyScope, api)
	refused := func(t *testing.T, below, name string, arguments map[string]any) string {
		t.Helper()
		result, err := e.connectTo(t, below, &person{}, testSecret).CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: arguments})
		require.NoError(t, err)
		require.True(t, result.IsError, textOf(t, result))
		return textOf(t, result)
	}

	t.Run("a write on a URL that reads only", func(t *testing.T) {
		t.Parallel()
		said := refused(t, "/readonly", "createTeam", map[string]any{"body": map[string]any{"name": "a"}})
		assert.Contains(t, said, "reads only")
		said = refused(t, "/x/users/readonly", "deleteUser", map[string]any{"user_id": "user_1"})
		assert.Contains(t, said, "reads only")
	})
	t.Run("a tool of a set the URL does not name", func(t *testing.T) {
		t.Parallel()
		said := refused(t, "/x/users", "getTeam", map[string]any{"team_id": "team_1"})
		assert.Contains(t, said, "teams")
		assert.Contains(t, said, "/x/users,teams")
	})
	t.Run("a heavy tool on a URL that does not name it", func(t *testing.T) {
		t.Parallel()
		said := refused(t, "", "publishConfiguration", map[string]any{"body": map[string]any{}})
		assert.Contains(t, said, "/x/all,publish_configuration")
	})
	t.Run("and none of them reached the API", func(t *testing.T) {
		t.Parallel()
		ok, err := e.connectTo(t, "/x/teams/readonly", &person{}, testSecret).CallTool(t.Context(),
			&sdk.CallToolParams{Name: "getTeam", Arguments: map[string]any{"team_id": "team_1"}})
		require.NoError(t, err)
		require.False(t, ok.IsError, textOf(t, ok), "a read of a set the URL names is sent")
	})
	t.Cleanup(func() {
		for _, sent := range api.requests() {
			assert.Equal(t, apiPrefix+"/projects/proj_1/teams/team_1", sent.Target, "only the read the URL lists was sent")
		}
	})
}

// A URL that names a set the endpoint does not have is refused with the sets
// it does have, never ignored: a client whose person misspelt a set would
// otherwise be shown a list they did not ask for.
func TestURLThatNamesNoSetIsRefused(t *testing.T) {
	t.Parallel()
	e := newEndpoint(t, everyScope, &fakeAPI{status: http.StatusOK})
	send := func(below, token string) *http.Response {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, e.url+below, strings.NewReader(listTools))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		t.Cleanup(func() { _ = res.Body.Close() })
		return res
	}

	res := send("/x/user", testSecret)
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, res.StatusCode)
	assert.Contains(t, string(body), `no tool set "user"`)
	assert.Contains(t, string(body), "users")

	assert.Equal(t, http.StatusNotFound, send("/tools", testSecret).StatusCode, "a path the grammar has no place for")
	assert.Equal(t, http.StatusNotFound, send("/x/Users", "").StatusCode, "is refused before the credential is read")
	assert.Equal(t, http.StatusUnauthorized, send("/x/user", "").StatusCode,
		"which sets exist is not read for a caller the server does not accept")
}

// The server's instructions say which sets a connection lists, which there
// are, and how the person chooses them, so an agent that misses a tool can
// tell them. A heavy tool the credential's scopes cover and the URL does not
// list is named with the URL that lists it, so an agent learns it exists.
func TestInstructionsSayWhichSetsAConnectionLists(t *testing.T) {
	t.Parallel()
	e := newEndpoint(t, everyScope, &fakeAPI{status: http.StatusOK})
	instructionsOf := func(below, token string) string {
		return e.connectTo(t, below, &person{}, token).InitializeResult().Instructions
	}

	plain := instructionsOf("", testSecret)
	assert.True(t, strings.HasPrefix(plain, instructions), "the endpoint's own instructions come first")
	assert.Contains(t, plain, "This connection lists every tool set.")
	assert.Contains(t, plain, "publishConfiguration is too large for every session to carry, so it is listed only where the URL names its set, publish_configuration: /x/all,publish_configuration.")
	assert.Contains(t, plain, "/x/{set,...}")

	narrowed := instructionsOf("/x/users,teams", testSecret)
	assert.Contains(t, narrowed, "the tool sets users, teams.")
	assert.Contains(t, narrowed, "connections", "it names the sets it does not list")
	assert.Contains(t, narrowed, ": /x/users,teams,publish_configuration.", "the URL that lists the heavy tool beside these sets")

	assert.NotContains(t, instructionsOf("/x/users/readonly", testSecret), "publishConfiguration", "a URL that reads only never lists a write")
	assert.NotContains(t, instructionsOf("/x/all,publish_configuration", testSecret), "publishConfiguration is too large", "a URL that lists it")
	assert.NotContains(t, instructionsOf("", userReader), "publishConfiguration", "a credential whose scopes do not cover it")
}

// A URL below the endpoint is a resource of its own, as RFC 9728 §3.3 has a
// client check: the challenge names its metadata, which names it.
func TestMetadataOfAURLBelowTheEndpointNamesThatURL(t *testing.T) {
	t.Parallel()
	discovery := *testDiscovery
	discovery.Sets = func() ([]string, error) { return []string{"teams", "users"}, nil }
	handler, err := New(Config{
		Document: strings.NewReader("never read: no caller is accepted"),
		API:      &fakeAPI{status: http.StatusOK},
		Authenticate: func(context.Context, string) (Credential, bool, error) {
			return Credential{}, false, nil
		},
		MountPath: Path,
		Discovery: &discovery,
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, Path+"/x/users/readonly", strings.NewReader(`{}`)))
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Equal(t, `Bearer resource_metadata="https://zitadel.example/.well-known/oauth-protected-resource/api/v1/mcp/x/users/readonly"`,
		rec.Header().Get("WWW-Authenticate"))

	metadata := MetadataHandler(discovery)
	rec = httptest.NewRecorder()
	metadata.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, MetadataPath+"/x/users/readonly", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var document map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &document))
	assert.Equal(t, "https://zitadel.example/api/v1/mcp/x/users/readonly", document["resource"])

	rec = httptest.NewRecorder()
	metadata.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, MetadataPath+"/x/user", nil))
	assert.Equal(t, http.StatusNotFound, rec.Code, "a URL that names no set has no metadata")
	assert.Contains(t, rec.Body.String(), "teams, users")
}
