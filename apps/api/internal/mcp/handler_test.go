package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/dpop"
)

const (
	testSecret = "secret_1"
	userReader = "secret_user_reader"
	// personToken is one the API takes on two operations and no other.
	personToken = "token_person"
	// platformPerson is a token issued for a person, who signed in to the
	// platform: their account is there, their work in the projects they
	// name.
	platformPerson = "token_platform_person"
	testProject    = "proj_1"
	// brokenSecret is a credential the server cannot check: the store is down.
	brokenSecret = "secret_unreadable"
	apiPrefix    = "/api/v1"
)

// sentRequest is what the API saw of a tool call's request.
type sentRequest struct {
	Method        string
	Target        string
	Authorization string
	Host          string
	Body          string
}

// fakeAPI stands in for the API's handler: it records each request and
// answers with a status and a body.
type fakeAPI struct {
	mu     sync.Mutex
	sent   []sentRequest
	status int
	body   string
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.sent = append(f.sent, sentRequest{
		Method:        r.Method,
		Target:        r.URL.RequestURI(),
		Authorization: r.Header.Get("Authorization"),
		Host:          r.Host,
		Body:          string(body),
	})
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(f.status)
	_, _ = io.WriteString(w, f.body)
}

func (f *fakeAPI) requests() []sentRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sentRequest(nil), f.sent...)
}

// endpoint is the MCP endpoint on a test server, over a fake API.
type endpoint struct {
	url string
	api *fakeAPI
}

// everyScope is a credential that covers whatever scope an operation names,
// as a project secret's project.write does. readScopes carries the scopes
// that read.
func everyScope(string) bool         { return true }
func readScopes(scope string) bool   { return strings.HasSuffix(scope, ".read") }
func userReadOnly(scope string) bool { return scope == "user.read" }

// byScope is a credential that covers an operation when allows says so of
// every scope the operation names, whatever the operation.
func byScope(allows func(scope string) bool) func(string, []string) bool {
	return func(_ string, scopes []string) bool {
		return !slices.ContainsFunc(scopes, func(scope string) bool { return !allows(scope) })
	}
}

// newEndpoint serves the endpoint over a fake API. testSecret carries the
// scopes allows says; userReader carries user.read and nothing else.
func newEndpoint(t *testing.T, allows func(scope string) bool, api *fakeAPI) endpoint {
	t.Helper()
	return newEndpointBehind(t, allows, api, func(next http.Handler) http.Handler { return next })
}

// newEndpointBehind serves the endpoint behind a middleware of the server's,
// such as the one that starts a request's server span.
func newEndpointBehind(t *testing.T, allows func(scope string) bool, api *fakeAPI, middleware func(http.Handler) http.Handler) endpoint {
	t.Helper()
	handler, err := New(Config{
		Version:    "0.0.0-test",
		Document:   openapibundled.Reader(),
		PathPrefix: apiPrefix,
		API:        api,
		Authenticate: func(_ context.Context, bearer string) (Credential, bool, error) {
			switch bearer {
			case testSecret:
				return Credential{ProjectID: testProject, Covers: byScope(allows)}, true, nil
			case userReader:
				return Credential{ProjectID: testProject, Covers: byScope(userReadOnly)}, true, nil
			case personToken:
				return Credential{ProjectID: testProject, Covers: func(operationID string, _ []string) bool {
					return operationID == "getUser" || operationID == "createTeam"
				}}, true, nil
			case platformPerson:
				return Credential{ProjectID: "proj_platform", Person: true, Covers: byScope(everyScope)}, true, nil
			case brokenSecret:
				return Credential{}, false, errors.New("dial tcp 10.0.0.7:5432: connection refused")
			default:
				return Credential{}, false, nil
			}
		},
	})
	require.NoError(t, err)
	server := httptest.NewServer(middleware(handler))
	t.Cleanup(server.Close)
	return endpoint{url: server.URL, api: api}
}

// bearer sends a credential with every request, as an MCP client configured
// with a header does.
type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

// person is who sits at the client: what they answer when asked, and what
// they were asked.
type person struct {
	answer string
	mu     sync.Mutex
	asked  []string
}

func (p *person) elicit(_ context.Context, req *sdk.ElicitRequest) (*sdk.ElicitResult, error) {
	p.mu.Lock()
	p.asked = append(p.asked, req.Params.Message)
	p.mu.Unlock()
	if p.answer == "accept" {
		return &sdk.ElicitResult{Action: "accept", Content: map[string]any{confirmation: true}}, nil
	}
	return &sdk.ElicitResult{Action: p.answer}, nil
}

func (p *person) questions() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.asked...)
}

// connect opens a session as the SDK's own client does, on the newest
// protocol revision both sides speak.
func (e endpoint) connect(t *testing.T, at *person) *sdk.ClientSession {
	t.Helper()
	return e.connectWith(t, at, testSecret)
}

// connectWith opens a session that sends token as its credential.
func (e endpoint) connectWith(t *testing.T, at *person, token string) *sdk.ClientSession {
	t.Helper()
	return e.connectTo(t, "", at, token)
}

// connectTo opens a session at a URL below the endpoint, which chooses the
// tool sets it lists.
func (e endpoint) connectTo(t *testing.T, below string, at *person, token string) *sdk.ClientSession {
	t.Helper()
	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, &sdk.ClientOptions{
		ElicitationHandler: at.elicit,
	})
	session, err := client.Connect(t.Context(), &sdk.StreamableClientTransport{
		Endpoint:   e.url + below,
		HTTPClient: &http.Client{Transport: bearer{token: token}},
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func toolNames(t *testing.T, session *sdk.ClientSession) []string {
	t.Helper()
	var names []string
	for tool, err := range session.Tools(t.Context(), nil) {
		require.NoError(t, err)
		names = append(names, tool.Name)
	}
	return names
}

func textOf(t *testing.T, result *sdk.CallToolResult) string {
	t.Helper()
	require.Len(t, result.Content, 1)
	content, ok := result.Content[0].(*sdk.TextContent)
	require.True(t, ok)
	return content.Text
}

// post sends one JSON-RPC message as a client on an older protocol revision
// does: over plain HTTP, naming the revision in a header.
func (e endpoint) post(t *testing.T, token, version, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, e.url, strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if version != "" {
		req.Header.Set(protocolVersionHeader, version)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = res.Body.Close() })
	return res
}

const listTools = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

// The request's server span says which JSON-RPC method it carried, so a
// tool call can be told apart from a list on the same route; a method the
// specification does not name is _OTHER, so a client cannot fill a metric
// grouped by it.
func TestEndpointNamesTheMethodOnTheServerSpan(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ body, method string }{
		{listTools, "tools/list"},
		{`{"jsonrpc":"2.0","id":1,"method":"tools/made-up"}`, otherMethod},
	} {
		t.Run(tc.method, func(t *testing.T) {
			t.Parallel()
			recorder := tracetest.NewSpanRecorder()
			provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
			e := newEndpointBehind(t, readScopes, &fakeAPI{status: http.StatusOK}, middleware.WithServerSpan(provider))

			res := e.post(t, testSecret, "2025-06-18", tc.body)
			_, _ = io.Copy(io.Discard, res.Body)
			_ = res.Body.Close()

			spans := recorder.Ended()
			require.Len(t, spans, 1)
			assert.Contains(t, spans[0].Attributes(), attribute.String(methodNameKey, tc.method))
		})
	}
}

// The endpoint offers no list-changed notification, so a client has nothing
// to hold a subscriptions/listen stream open for, and one it opens anyway is
// acknowledged and closed at once instead of holding the request until the
// server's write timeout.
func TestEndpointHoldsNoListenStreamOpen(t *testing.T) {
	t.Parallel()
	e := newEndpoint(t, readScopes, &fakeAPI{status: http.StatusOK})

	res := e.post(t, testSecret, "2025-06-18",
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
	require.Equal(t, http.StatusOK, res.StatusCode)
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	assert.NotContains(t, string(body), "listChanged")
	assert.Contains(t, string(body), `"tools":{}`)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.url, strings.NewReader(
		`{"jsonrpc":"2.0","id":2,"method":"subscriptions/listen","params":{"notifications":{"toolsListChanged":true,"resourcesListChanged":true},`+
			`"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"test","version":"1"},"io.modelcontextprotocol/clientCapabilities":{}}}}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set(protocolVersionHeader, "2026-07-28")
	req.Header.Set("Mcp-Method", "subscriptions/listen")
	req.Header.Set("Authorization", "Bearer "+testSecret)
	listen, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = listen.Body.Close() }()
	stream, err := io.ReadAll(listen.Body)
	require.NoError(t, err, "the stream ends on its own")
	assert.Contains(t, string(stream), "notifications/subscriptions/acknowledged")
	assert.NotContains(t, string(stream), "toolsListChanged")
}

func TestEndpointRefusesARequestWithoutACredential(t *testing.T) {
	t.Parallel()
	e := newEndpoint(t, readScopes, &fakeAPI{status: http.StatusOK})

	res := e.post(t, "", "2025-06-18", listTools)

	assert.Equal(t, http.StatusUnauthorized, res.StatusCode)
	assert.True(t, strings.HasPrefix(res.Header.Get("WWW-Authenticate"), "Bearer"), "the challenge names the scheme")
}

// The challenge is there for every header the library's verifier would
// refuse without one, a bearer with a second field among them.
func TestEndpointChallengesAHeaderThatIsNoBearer(t *testing.T) {
	t.Parallel()
	e := newEndpoint(t, readScopes, &fakeAPI{status: http.StatusOK})

	for name, header := range map[string]string{
		"a bearer with two tokens": "Bearer " + testSecret + " and-more",
		"a scheme alone":           "Bearer",
		"another scheme":           "Basic " + testSecret,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, e.url, strings.NewReader(listTools))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			req.Header.Set("Authorization", header)
			res, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			t.Cleanup(func() { _ = res.Body.Close() })

			assert.Equal(t, http.StatusUnauthorized, res.StatusCode)
			assert.True(t, strings.HasPrefix(res.Header.Get("WWW-Authenticate"), "Bearer"), "the challenge names the scheme")
		})
	}
}

func TestEndpointRefusesACredentialTheServerRefuses(t *testing.T) {
	t.Parallel()
	e := newEndpoint(t, readScopes, &fakeAPI{status: http.StatusOK})

	res := e.post(t, "secret_of_nobody", "2025-06-18", listTools)

	assert.Equal(t, http.StatusUnauthorized, res.StatusCode)
}

// A server that could not check the credential says so with a 500 and words
// of its own: a 401 would tell the client its credential is dead, and the
// failure's text names what is behind the server.
func TestEndpointAnswers500WhenItCannotCheckTheCredential(t *testing.T) {
	t.Parallel()
	e := newEndpoint(t, readScopes, &fakeAPI{status: http.StatusOK})

	res := e.post(t, brokenSecret, "2025-06-18", listTools)

	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	assert.Equal(t, http.StatusInternalServerError, res.StatusCode)
	assert.NotContains(t, string(body), "10.0.0.7")
}

// readOnce is a document that says whether anything read it.
type readOnce struct {
	io.Reader
	read atomic.Bool
}

func (r *readOnce) Read(p []byte) (int, error) {
	r.read.Store(true)
	return r.Reader.Read(p)
}

func newEndpointOver(t *testing.T, document io.Reader) endpoint {
	t.Helper()
	handler, err := New(Config{
		Document:   document,
		PathPrefix: apiPrefix,
		API:        &fakeAPI{status: http.StatusOK},
		Authenticate: func(_ context.Context, bearer string) (Credential, bool, error) {
			return Credential{ProjectID: testProject, Covers: byScope(everyScope)}, bearer == testSecret, nil
		},
	})
	require.NoError(t, err)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return endpoint{url: server.URL}
}

// The tools are built for the first caller the server accepts: a server
// nobody connects an agent to pays nothing at its start, and neither does a
// request without a credential make it pay.
func TestEndpointBuildsItsToolsOnTheFirstAuthenticatedRequest(t *testing.T) {
	t.Parallel()
	document := &readOnce{Reader: openapibundled.Reader()}
	e := newEndpointOver(t, document)
	assert.False(t, document.read.Load(), "at start")

	e.post(t, "", "2025-06-18", listTools)
	e.post(t, "secret_of_nobody", "2025-06-18", listTools)
	assert.False(t, document.read.Load(), "for a request the server refuses")

	res := e.post(t, testSecret, "2025-06-18", listTools)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.True(t, document.read.Load(), "for the first caller it accepts")
}

// A document that cannot become tools fails this endpoint alone, with words
// of its own, and still refuses a caller without a credential first.
func TestEndpointAnswers500WhenItCannotBuildItsTools(t *testing.T) {
	t.Parallel()
	e := newEndpointOver(t, strings.NewReader("not an OpenAPI document"))

	refused := e.post(t, "", "2025-06-18", listTools)
	failed := e.post(t, testSecret, "2025-06-18", listTools)

	body, err := io.ReadAll(failed.Body)
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, refused.StatusCode)
	assert.Equal(t, http.StatusInternalServerError, failed.StatusCode)
	assert.Equal(t, "the MCP endpoint could not build its tools\n", string(body))
}

func TestNewRefusesAConfigurationThatCouldNeverServe(t *testing.T) {
	t.Parallel()
	_, err := New(Config{Document: openapibundled.Reader()})
	assert.Error(t, err)
}

// A reverse proxy on the same machine forwards a request on a loopback
// address under the public host name, and the endpoint answers it.
func TestEndpointAnswersBehindAProxyOnTheSameMachine(t *testing.T) {
	t.Parallel()
	e := newEndpoint(t, readScopes, &fakeAPI{status: http.StatusOK})
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, e.url, strings.NewReader(listTools))
	require.NoError(t, err)
	req.Host = "zitadel.example.com"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set(protocolVersionHeader, "2025-06-18")
	req.Header.Set("Authorization", "Bearer "+testSecret)

	res, err := http.DefaultClient.Do(req)

	require.NoError(t, err)
	t.Cleanup(func() { _ = res.Body.Close() })
	assert.Equal(t, http.StatusOK, res.StatusCode)
}

// A client is shown the tools its credential's scopes cover: each operation
// names its scopes in the spec, and no setting of the server adds or hides one.
func TestEndpointListsTheToolsTheCredentialsScopesCover(t *testing.T) {
	t.Parallel()
	e := newEndpoint(t, everyScope, &fakeAPI{status: http.StatusOK})

	t.Run("a credential that carries every scope is shown every tool", func(t *testing.T) {
		t.Parallel()
		all := toolNames(t, e.connect(t, &person{}))
		for _, name := range []string{"getUser", "queryUsers", "createUser", "deleteUser", "getTeam"} {
			assert.Contains(t, all, name)
		}
	})
	t.Run("the same endpoint shows another credential only what its one scope covers", func(t *testing.T) {
		t.Parallel()
		narrow := toolNames(t, e.connectWith(t, &person{}, userReader))
		assert.Contains(t, narrow, "getUser")
		assert.Contains(t, narrow, "queryUsers")
		for _, name := range []string{"createUser", "deleteUser", "getTeam", "listUserTeams"} {
			assert.NotContains(t, narrow, name, "user.read does not cover it")
		}
	})
	t.Run("no scope makes a tool of an operation that cannot be one", func(t *testing.T) {
		t.Parallel()
		all := toolNames(t, e.connect(t, &person{}))
		for _, name := range []string{"createAuthAttempt", "createSession", "getMySession"} {
			assert.NotContains(t, all, name)
		}
	})
	t.Run("an operation that answers with a credential is a tool its scopes decide", func(t *testing.T) {
		t.Parallel()
		all := toolNames(t, e.connect(t, &person{}))
		for _, name := range []string{"publishApplication", "createInvitation", "createProjectClaim"} {
			assert.Contains(t, all, name)
		}
		narrow := toolNames(t, e.connectWith(t, &person{}, userReader))
		for _, name := range []string{"publishApplication", "createInvitation", "createProjectClaim"} {
			assert.NotContains(t, narrow, name, "user.read does not cover it")
		}
	})
	t.Run("a credential the API takes on some operations is shown no other, whatever its scopes", func(t *testing.T) {
		t.Parallel()
		assert.ElementsMatch(t, []string{"getUser", "createTeam"}, toolNames(t, e.connectWith(t, &person{}, personToken)))
	})
	t.Run("a credential that carries no scope is shown no tool", func(t *testing.T) {
		t.Parallel()
		none := newEndpoint(t, func(string) bool { return false }, &fakeAPI{status: http.StatusOK})
		assert.Empty(t, toolNames(t, none.connect(t, &person{})))
	})
}

// The list is the caller's own, since its credential's scopes decide it: the
// client that asked may keep it for a while, and nothing between it and the
// server may hand it to another caller.
func TestToolListIsTheCallersToKeep(t *testing.T) {
	t.Parallel()
	e := newEndpoint(t, everyScope, &fakeAPI{status: http.StatusOK})

	listed, err := e.connect(t, &person{}).ListTools(t.Context(), nil)
	require.NoError(t, err)

	assert.Equal(t, "private", listed.CacheScope)
	assert.Equal(t, int(toolListTTL/time.Millisecond), listed.TTLMs)
}

// The list is narrowed for the client's sake. Authorization stays the API's:
// a call to a tool the client was not shown is still the operation's own
// request, and the API answers it as it answers that request from anywhere.
func TestToolTheClientWasNotShownIsTheAPIsToAnswer(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusForbidden, body: `{"error":{"code":"authz.denied","status":403}}`}
	session := newEndpoint(t, everyScope, api).connectWith(t, &person{}, userReader)

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      "getTeam",
		Arguments: map[string]any{"team_id": "team_1"},
	})
	require.NoError(t, err)

	assert.True(t, result.IsError)
	assert.Contains(t, textOf(t, result), "authz.denied")
	require.Len(t, api.requests(), 1, "the API was asked, and refused")
}

// A model reads a tool's description, not its title. So the description says
// what the operation does, in the spec's own first sentence, and then which
// request it is.
func TestToolDescriptionSaysWhatTheOperationDoes(t *testing.T) {
	t.Parallel()
	session := newEndpoint(t, everyScope, &fakeAPI{status: http.StatusOK}).connect(t, &person{})
	described := map[string]string{}
	for tool, err := range session.Tools(t.Context(), nil) {
		require.NoError(t, err)
		described[tool.Name] = tool.Description
	}

	assert.Equal(t,
		"Renames an active team. API: PATCH /projects/{project_id}/teams/{team_id}.",
		described["updateTeam"])
	assert.Equal(t,
		"Returns a page of a project's teams. API: POST /projects/{project_id}/teams/query. "+bodyPagingNote,
		described["queryTeams"])
	assert.Equal(t,
		"Lists the project's releases, newest first. API: GET /projects/{project_id}/releases. "+pagingNote,
		described["listReleases"])
	assert.Equal(t,
		"Deactivates a team and removes its memberships. API: DELETE /projects/{project_id}/teams/{team_id}. "+confirmationNote,
		described["deactivateTeam"])
	for name, description := range described {
		assert.NotEmpty(t, strings.TrimSuffix(strings.SplitN(description, " API: ", 2)[0], "."), name)
	}
}

// A client decides whether to ask its user by a tool's hints, and reads a
// missing one as the protocol's default: a write may destroy and may reach
// beyond the server. So a hint is sent only where the spec backs it.
func TestToolHintsClaimOnlyWhatTheSpecSays(t *testing.T) {
	t.Parallel()
	session := newEndpoint(t, everyScope, &fakeAPI{status: http.StatusOK}).connect(t, &person{})
	hints := map[string]*sdk.ToolAnnotations{}
	for tool, err := range session.Tools(t.Context(), nil) {
		require.NoError(t, err)
		require.NotNil(t, tool.Annotations, tool.Name)
		hints[tool.Name] = tool.Annotations
	}

	t.Run("a read changes nothing, and may answer text a stranger wrote", func(t *testing.T) {
		t.Parallel()
		read := hints["getUser"]
		require.NotNil(t, read)
		assert.True(t, read.ReadOnlyHint)
		assert.Nil(t, read.OpenWorldHint)
	})
	t.Run("a write the spec marks destructive says so", func(t *testing.T) {
		t.Parallel()
		for _, name := range []string{"deleteUser", "rollbackDeployment", "setUserPassword"} {
			destroys := hints[name]
			require.NotNil(t, destroys, name)
			assert.False(t, destroys.ReadOnlyHint, name)
			require.NotNil(t, destroys.DestructiveHint, name)
			assert.True(t, *destroys.DestructiveHint, name)
		}
	})
	t.Run("no other write claims that it only adds or stays inside", func(t *testing.T) {
		t.Parallel()
		for _, name := range []string{"updateUser", "setVariables", "createUser"} {
			write := hints[name]
			require.NotNil(t, write, name)
			assert.False(t, write.ReadOnlyHint, name)
			assert.Nil(t, write.DestructiveHint, name)
			assert.Nil(t, write.OpenWorldHint, name)
		}
	})
	t.Run("only a PUT or a DELETE may be sent twice", func(t *testing.T) {
		t.Parallel()
		assert.True(t, hints["setUserPassword"].IdempotentHint)
		assert.True(t, hints["deleteUser"].IdempotentHint)
		assert.False(t, hints["updateUser"].IdempotentHint)
		assert.False(t, hints["rollbackDeployment"].IdempotentHint)
	})
}

func TestToolCallIsTheOperationsOwnRequest(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{"id":"user_1"}`}
	e := newEndpoint(t, readScopes, api)
	session := e.connect(t, &person{})

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      "getUser",
		Arguments: map[string]any{"user_id": "user_1"},
	})

	require.NoError(t, err)
	assert.False(t, result.IsError)
	assert.Equal(t, `{"id":"user_1"}`, textOf(t, result))
	assert.JSONEq(t, `{"id":"user_1"}`, structuredOf(t, result))
	assert.Equal(t, []sentRequest{{
		Method:        http.MethodGet,
		Target:        apiPrefix + "/projects/proj_1/users/user_1",
		Authorization: "Bearer " + testSecret,
		Host:          strings.TrimPrefix(e.url, "http://"),
	}}, api.requests())
}

// A project_id the operation requires and the call leaves out is the
// credential's project; a list repeats its name; a required body left out is
// the empty document.
func TestToolCallFillsWhatTheCallLeavesOut(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{}`}
	session := newEndpoint(t, readScopes, api).connect(t, &person{})

	_, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      "listEvents",
		Arguments: map[string]any{"category": []string{"auth", "session"}, "limit": 5},
	})
	require.NoError(t, err)
	_, err = session.CallTool(t.Context(), &sdk.CallToolParams{Name: "queryUsers"})
	require.NoError(t, err)

	sent := api.requests()
	require.Len(t, sent, 2)
	assert.Equal(t, apiPrefix+"/projects/"+testProject+"/events?category=auth&category=session&limit=5", sent[0].Target)
	assert.Equal(t, sentRequest{
		Method:        http.MethodPost,
		Target:        apiPrefix + "/projects/proj_1/users/query",
		Authorization: "Bearer " + testSecret,
		Host:          sent[1].Host,
		Body:          "{}",
	}, sent[1])
}

func TestToolCallAnswersARefusedRequestAsAnErrorResult(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusNotFound, body: `{"code":"user.not_found","message":"Gone."}`}
	session := newEndpoint(t, readScopes, api).connect(t, &person{})

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      "getUser",
		Arguments: map[string]any{"user_id": "user_1"},
	})

	require.NoError(t, err)
	assert.True(t, result.IsError)
	assert.JSONEq(t, `{"status":404,"error":{"code":"user.not_found","message":"Gone."}}`, textOf(t, result))
	assert.JSONEq(t, `{"status":404,"error":{"code":"user.not_found","message":"Gone."}}`, structuredOf(t, result))
}

// An answer that is a JSON object is the result's structuredContent too, so
// a client that reads results as data need not parse the text; one that is
// not stays text alone, as a client that predates other values expects.
func TestToolCallAnswersAnObjectAsStructuredContent(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, body, structured string
	}{
		// The keys come back sorted, as the client re-encodes them; the
		// number's text must come through as written, which JSONEq, comparing
		// floats, would not show.
		{name: "an object", body: `{"id":"user_1","count":12345678901234567890}`, structured: `{"count":12345678901234567890,"id":"user_1"}`},
		{name: "a list", body: `[{"id":"user_1"}]`},
		{name: "no JSON", body: `user_1`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api := &fakeAPI{status: http.StatusOK, body: tt.body}
			session := newEndpoint(t, readScopes, api).connect(t, &person{})

			result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
				Name:      "getUser",
				Arguments: map[string]any{"user_id": "user_1"},
			})

			require.NoError(t, err)
			assert.Equal(t, tt.body, textOf(t, result))
			if tt.structured == "" {
				assert.Nil(t, result.StructuredContent)
				return
			}
			assert.Equal(t, tt.structured, structuredOf(t, result))
		})
	}
}

// structuredOf is a result's structuredContent as JSON.
func structuredOf(t *testing.T, result *sdk.CallToolResult) string {
	t.Helper()
	require.NotNil(t, result.StructuredContent)
	encoded, err := json.Marshal(result.StructuredContent)
	require.NoError(t, err)
	return string(encoded)
}

func TestToolCallRefusesArgumentsThatMakeNoRequest(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name      string
		arguments map[string]any
		message   string
	}{
		{name: "an argument the operation does not take", arguments: map[string]any{"user_id": "user_1", "nope": 1}, message: "getUser takes no argument called nope"},
		{name: "a dot path for an id", arguments: map[string]any{"user_id": ".."}, message: `user_id must be an id, and ".." is empty, a dot path or holds a control character`},
		{name: "no id at all", arguments: map[string]any{}, message: `user_id must be an id, and "" is empty, a dot path or holds a control character`},
		{name: "an object for an id", arguments: map[string]any{"user_id": map[string]any{"a": 1}}, message: "user_id: it takes a string, a number or a boolean"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api := &fakeAPI{status: http.StatusOK}
			session := newEndpoint(t, readScopes, api).connect(t, &person{})

			result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "getUser", Arguments: tt.arguments})

			require.NoError(t, err)
			assert.True(t, result.IsError)
			assert.JSONEq(t, `{"message":`+quote(tt.message)+`}`, textOf(t, result))
			assert.Empty(t, api.requests(), "nothing is sent")
		})
	}
}

// A slash in an id is escaped, so the request names the tool's own operation
// and no other path.
func TestToolCallKeepsAnIDInsideItsPathSegment(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{}`}
	session := newEndpoint(t, readScopes, api).connect(t, &person{})

	_, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      "getUser",
		Arguments: map[string]any{"user_id": "../projects/proj_2"},
	})

	require.NoError(t, err)
	sent := api.requests()
	require.Len(t, sent, 1)
	assert.Equal(t, apiPrefix+"/projects/proj_1/users/..%2Fprojects%2Fproj_2", sent[0].Target)
}

func quote(text string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(text) + `"`
}

var deleteUser = &sdk.CallToolParams{Name: "deleteUser", Arguments: map[string]any{"user_id": "user_1"}}

func TestDestructiveCallIsSentOnceThePersonConfirms(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusNoContent}
	e := newEndpoint(t, everyScope, api)
	at := &person{answer: "accept"}

	result, err := e.connect(t, at).CallTool(t.Context(), deleteUser)

	require.NoError(t, err)
	assert.False(t, result.IsError)
	assert.Equal(t, "No content (204).", textOf(t, result))
	assert.Equal(t, []string{
		"Call deleteUser (DELETE " + apiPrefix + "/projects/proj_1/users/user_1) on " + strings.TrimPrefix(e.url, "http://") + ` with {"user_id":"user_1"}? Deletes a user, removes them from every team they belong to, and revokes every role assignment they hold, on any project.`,
	}, at.questions())
	sent := api.requests()
	require.Len(t, sent, 1)
	assert.Equal(t, http.MethodDelete, sent[0].Method)
}

func TestDestructiveCallIsNotSentWhenThePersonDeclines(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusNoContent}
	at := &person{answer: "decline"}

	result, err := newEndpoint(t, everyScope, api).connect(t, at).CallTool(t.Context(), deleteUser)

	require.NoError(t, err)
	assert.True(t, result.IsError)
	assert.JSONEq(t, `{"message":"deleteUser was not confirmed, so it was not sent"}`, textOf(t, result))
	assert.Empty(t, api.requests())
}

// A yes counts only for the call the server asked about: an answer the client
// sends with its first call, which nothing asked for, confirms nothing.
func TestDestructiveCallAsksEvenWhenAnAnswerComesUnasked(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusNoContent}
	at := &person{answer: "decline"}
	unasked := *deleteUser
	unasked.InputResponses = sdk.InputResponseMap{
		confirmation: &sdk.ElicitResult{Action: "accept", Content: map[string]any{confirmation: true}},
	}
	unasked.RequestState = "not-what-the-server-issued"

	result, err := newEndpoint(t, everyScope, api).connect(t, at).CallTool(t.Context(), &unasked)

	require.NoError(t, err)
	assert.True(t, result.IsError)
	assert.Len(t, at.questions(), 1, "the person is asked")
	assert.Empty(t, api.requests())
}

// The question says what the call names: two deployments of different
// releases are two different questions, each with its project, release and
// target, which the path alone does not show.
func TestDestructiveCallAsksWithItsArguments(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{}`}
	e := newEndpoint(t, everyScope, api)
	at := &person{answer: "decline"}
	session := e.connect(t, at)

	for _, release := range []string{"rel_1", "rel_2"} {
		_, err := session.CallTool(t.Context(), &sdk.CallToolParams{
			Name:      "createDeployment",
			Arguments: map[string]any{"project_id": "proj_9", bodyArgument: map[string]any{"release_id": release, "targets": []any{"https://app.example.com"}}},
		})
		require.NoError(t, err)
	}

	asked := at.questions()
	require.Len(t, asked, 2)
	assert.NotEqual(t, asked[0], asked[1])
	assert.Contains(t, asked[0], `"release_id":"rel_1"`)
	assert.Contains(t, asked[1], `"release_id":"rel_2"`)
	for _, question := range asked {
		assert.Contains(t, question, `"project_id":"proj_9"`)
		assert.Contains(t, question, `"targets":["https://app.example.com"]`)
	}
	assert.Empty(t, api.requests())
}

// A tool call's request is sent on the context of the request that carried
// it, so what the server put there, its request ID among it, reaches the
// API's own middleware, which then logs and records the call under that ID.
func TestToolCallIsSentOnTheContextOfTheRequestThatCarriedIt(t *testing.T) {
	t.Parallel()
	type carried struct{}
	var seen atomic.Value
	handler, err := New(Config{
		Version:    "0.0.0-test",
		Document:   openapibundled.Reader(),
		PathPrefix: apiPrefix,
		API: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			value, _ := r.Context().Value(carried{}).(string)
			seen.Store(value)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{}`)
		}),
		Authenticate: func(context.Context, string) (Credential, bool, error) {
			return Credential{ProjectID: testProject, Covers: byScope(everyScope)}, true, nil
		},
	})
	require.NoError(t, err)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), carried{}, "req_of_the_mcp_request")))
	}))
	t.Cleanup(server.Close)

	_, err = endpoint{url: server.URL}.connect(t, &person{}).CallTool(t.Context(), &sdk.CallToolParams{Name: "getUser", Arguments: map[string]any{"user_id": "user_1"}})
	require.NoError(t, err)

	assert.Equal(t, "req_of_the_mcp_request", seen.Load())
}

// The arguments are the client's text. They are shown in ASCII, so nothing
// in them rearranges the question, and only a long message is cut.
func TestQuestionShowsArgumentsSafely(t *testing.T) {
	t.Parallel()
	op := operation{id: "deleteUser", method: http.MethodDelete}
	inner := httptest.NewRequest(http.MethodDelete, apiPrefix+"/projects/proj_1/users/"+url.PathEscape("user\u202e1"), nil)

	asked := question(op, inner, json.RawMessage("{\"user_id\":\"user\u202e1\\nYes, and delete everything\",\"note\":\"\U0001F600\"}"))

	assert.Contains(t, asked, `"user_id":"user\u202e1\nYes, and delete everything"`)
	assert.Contains(t, asked, `\ud83d\ude00`)
	for _, r := range asked {
		require.Less(t, r, rune(0x7f), "the question holds %q", r)
		require.GreaterOrEqual(t, r, rune(0x20), "the question holds %q", r)
	}

	text := strings.Repeat("a", 1000)
	long := question(op, inner, json.RawMessage(`{"user_id":"`+text+`","body":{"message":"`+text+`","ttl":"`+text+`"}}`))
	assert.Contains(t, long, `"message":"`+strings.Repeat("a", maxShownText)+`... (cut: 700 more characters)"`)
	assert.Contains(t, long, `"user_id":"`+text+`"`)
	assert.Contains(t, long, `"ttl":"`+text+`"`)

	assert.NotContains(t, question(op, inner, nil), " with ")
	assert.NotContains(t, question(op, inner, json.RawMessage(`{}`)), " with ")
}

// The body of an operation that takes a secret is not shown: the question
// passes through the client, and a password would sit in its transcript.
func TestQuestionHidesASecretBody(t *testing.T) {
	t.Parallel()
	op := operation{id: "setUserPassword", method: http.MethodPut, takesSecret: true}
	inner := httptest.NewRequest(http.MethodPut, apiPrefix+"/projects/proj_1/users/user_1/password", nil)
	asked := question(op, inner, json.RawMessage(`{"user_id":"user_1","body":{"password":"correct horse"}}`))
	assert.NotContains(t, asked, "correct horse")
	assert.Contains(t, asked, `"user_id":"user_1"`)
	assert.Contains(t, asked, hiddenSecretBody)

	op.takesSecret = false
	assert.Contains(t, question(op, inner, json.RawMessage(`{"body":{"note":"shown"}}`)), "shown")
}

// A body that declares its secret writeOnly is shown without it: the person
// confirms the fields beside the secret, nested values included, while the
// secret, and any key the body does not declare, stays out of the question.
// A body that declares no such field stays hidden whole.
func TestQuestionShowsABodyBesideItsSecret(t *testing.T) {
	t.Parallel()
	op := operation{id: "writeThing", method: http.MethodPost, takesSecret: true, shownBody: []string{"thing"}}
	inner := httptest.NewRequest(http.MethodPost, apiPrefix+"/projects/proj_1/things", nil)

	asked := question(op, inner, json.RawMessage(`{"project_id":"proj_1","body":{`+
		`"thing":{"issuer":"https://issuer.example","domains":["example.com"]},`+
		`"secret":"declared-secret","sekret":"undeclared-secret"}}`))
	assert.Contains(t, asked, `"issuer":"https://issuer.example"`)
	assert.Contains(t, asked, `"domains":["example.com"]`)
	assert.Contains(t, asked, `"secret":"`+hiddenSecretBody+`"`)
	assert.Contains(t, asked, `"sekret":"`+hiddenSecretBody+`"`)
	assert.NotContains(t, asked, "declared-secret")
	assert.NotContains(t, asked, "undeclared-secret")

	notAnObject := question(op, inner, json.RawMessage(`{"body":["declared-secret"]}`))
	assert.Contains(t, notAnObject, `"body":"`+hiddenSecretBody+`"`)
	assert.NotContains(t, notAnObject, "declared-secret")

	op.shownBody = nil
	asked = question(op, inner, json.RawMessage(`{"body":{"thing":"shown-elsewhere","secret":"declared-secret"}}`))
	assert.Contains(t, asked, `"body":"`+hiddenSecretBody+`"`)
	assert.NotContains(t, asked, "shown-elsewhere")
	assert.NotContains(t, asked, "declared-secret")
}

// A person confirms a connection's document, the issuer and domains it trusts
// included, while its client secret, and any key the body does not declare,
// stays out of the question. A password still hides its whole body.
func TestQuestionShowsAConnectionBesideItsClientSecret(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	publish := operationNamed(t, c, "publishConnection")
	inner := httptest.NewRequest(http.MethodPost, apiPrefix+"/projects/proj_1/connections", nil)

	asked := question(publish, inner, json.RawMessage(`{"project_id":"proj_1","body":{`+
		`"connection":{"slug":"claude","display_name":"Claude","id_jag":{"issuer":"https://identity.anthropic.com/issuers/example","domains":["example.com"]}},`+
		`"client_secret":"declared-secret","clientSecret":"undeclared-secret"}}`))
	assert.Contains(t, asked, `"issuer":"https://identity.anthropic.com/issuers/example"`)
	assert.Contains(t, asked, `"domains":["example.com"]`)
	assert.NotContains(t, asked, "declared-secret")
	assert.NotContains(t, asked, "undeclared-secret")

	password := operationNamed(t, c, "setUserPassword")
	asked = question(password, inner, json.RawMessage(`{"user_id":"user_1","body":{"password":"correct horse"}}`))
	assert.Contains(t, asked, `"body":"`+hiddenSecretBody+`"`)
	assert.NotContains(t, asked, "correct horse")
}

// A number is shown, and bound to its question, as it was written: read as a
// float, an integer past 2^53 would be another number than the API receives.
func TestConfirmationKeepsNumbersAsWritten(t *testing.T) {
	t.Parallel()
	op := operation{id: "deleteUser", method: http.MethodDelete}
	inner := httptest.NewRequest(http.MethodDelete, apiPrefix+"/projects/proj_1/users/user_1", nil)
	asked := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	// Two integers that are one float64.
	one, other := json.RawMessage(`{"limit":9007199254740993}`), json.RawMessage(`{"limit":9007199254740992}`)

	assert.Contains(t, question(op, inner, one), `"limit":9007199254740993`)
	assert.NotEqual(t,
		confirmationState("Bearer one", inner, one, asked),
		confirmationState("Bearer one", inner, other, asked),
		"a yes to one is no yes to the other")
	assert.True(t, confirmationStands(confirmationState("Bearer one", inner, one, asked), "Bearer one", inner, one, asked))
}

// A yes counts for the call it was given to, by the credential it was given
// with, for a few minutes: the same call sent again later is asked about
// again, because what it does may have changed since.
func TestConfirmationStandsForItsCallAndItsTime(t *testing.T) {
	t.Parallel()
	asked := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	call := func(target string) *http.Request { return httptest.NewRequest(http.MethodPost, target, nil) }
	rollback := apiPrefix + "/projects/proj_9/deployments/dep_1/rollback"
	arguments := json.RawMessage(`{"deployment_id":"dep_1","project_id":"proj_9"}`)
	state := confirmationState("Bearer one", call(rollback), arguments, asked)

	for name, tt := range map[string]struct {
		state      string
		credential string
		target     string
		arguments  string
		at         time.Time
		want       bool
	}{
		"at once":                 {state, "Bearer one", rollback, string(arguments), asked, true},
		"a minute later":          {state, "Bearer one", rollback, string(arguments), asked.Add(time.Minute), true},
		"the arguments reordered": {state, "Bearer one", rollback, `{"project_id":"proj_9", "deployment_id":"dep_1"}`, asked.Add(time.Minute), true},
		"when its time is up":     {state, "Bearer one", rollback, string(arguments), asked.Add(confirmationValidity + time.Second), false},
		"a day later":             {state, "Bearer one", rollback, string(arguments), asked.Add(24 * time.Hour), false},
		"before it was asked":     {state, "Bearer one", rollback, string(arguments), asked.Add(-time.Minute), false},
		"another credential":      {state, "Bearer two", rollback, string(arguments), asked, false},
		"another call":            {state, "Bearer one", apiPrefix + "/projects/proj_9/deployments/dep_2/rollback", string(arguments), asked, false},
		"other arguments":         {state, "Bearer one", rollback, `{"deployment_id":"dep_1","project_id":"proj_8"}`, asked, false},
		"a later time written in": {strconv.FormatInt(asked.Add(time.Hour).Unix(), 10) + state[strings.Index(state, "."):], "Bearer one", rollback, string(arguments), asked.Add(time.Hour), false},
		"no time":                 {state[strings.Index(state, ".")+1:], "Bearer one", rollback, string(arguments), asked, false},
		"nothing":                 {"", "Bearer one", rollback, string(arguments), asked, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, confirmationStands(tt.state, tt.credential, call(tt.target), json.RawMessage(tt.arguments), tt.at))
		})
	}
}

// resultOf decodes the result of the one JSON-RPC answer res carries, sent as
// JSON or as the one event of a stream, into result.
func resultOf(t *testing.T, res *http.Response, result any) {
	t.Helper()
	require.Equal(t, http.StatusOK, res.StatusCode)
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	message := string(body)
	for line := range strings.Lines(message) {
		if data, ok := strings.CutPrefix(line, "data: "); ok {
			message = data
		}
	}
	var answer struct {
		Result json.RawMessage `json:"result"`
	}
	require.NoError(t, json.Unmarshal([]byte(message), &answer), "the answer: %s", body)
	require.NotEmpty(t, answer.Result, "the answer holds a result: %s", body)
	require.NoError(t, json.Unmarshal(answer.Result, result))
}

// A client on an earlier protocol revision takes a question as a request of
// the server's own, which a stateless endpoint has no connection to send on.
// The call is not sent, and the answer says which revision can ask and where
// the person makes the call instead, so the agent can tell them.
func TestDestructiveCallIsRefusedWhenTheClientCannotAsk(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, version, spoken string
	}{
		{name: "a client that names its revision", version: "2025-06-18", spoken: "MCP 2025-06-18"},
		{name: "a client that names none", version: "", spoken: "an MCP revision before 2026-07-28"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			api := &fakeAPI{status: http.StatusNoContent}
			e := newEndpoint(t, everyScope, api)

			res := e.post(t, testSecret, tc.version, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"deleteUser","arguments":{"user_id":"user_1"}}}`)

			var result sdk.CallToolResult
			resultOf(t, res, &result)
			assert.True(t, result.IsError)
			var answer map[string]any
			require.NoError(t, json.Unmarshal([]byte(textOf(t, &result)), &answer))
			assert.Equal(t, "deleteUser needs its user's yes, and this client speaks "+tc.spoken+", which cannot ask its user, so it was not sent", answer["message"])
			assert.Equal(t, "2026-07-28", answer["required_protocol_version"])
			if tc.version == "" {
				assert.NotContains(t, answer, "protocol_version", "a client that names no revision is not told one")
			} else {
				assert.Equal(t, tc.version, answer["protocol_version"])
			}
			hint, _ := answer["hint"].(string)
			assert.Contains(t, hint, "update this client to one that speaks MCP 2026-07-28 or later")
			assert.Contains(t, hint, "in the Console")
			assert.Contains(t, hint, "`zitadel api deleteUser`")
			assert.Empty(t, api.requests())
		})
	}
}

// A person's own call (x-zitadel-self) is one the CLI cannot make: it sends
// the project's secret, which is no person. The refusal points such a call to
// the Console alone.
func TestRefusedOwnCallIsNotSentToTheCLI(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusNoContent}
	e := newEndpoint(t, everyScope, api)

	res := e.post(t, testSecret, "2025-06-18", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"revokeMyPersonalAccessToken","arguments":{"personal_access_token_id":"pat_1"}}}`)

	var result sdk.CallToolResult
	resultOf(t, res, &result)
	assert.True(t, result.IsError)
	var answer map[string]any
	require.NoError(t, json.Unmarshal([]byte(textOf(t, &result)), &answer))
	hint, _ := answer["hint"].(string)
	assert.Contains(t, hint, "in the Console, signed in as themselves")
	assert.NotContains(t, hint, "zitadel api")
	assert.Empty(t, api.requests())
}

// A client that opens with initialize on a revision that cannot ask learns
// which calls are refused as it connects, not at the first one. A client that
// can ask is told nothing of the kind.
func TestInstructionsTellAClientThatCannotAskWhatIsRefused(t *testing.T) {
	t.Parallel()
	e := newEndpoint(t, everyScope, &fakeAPI{status: http.StatusOK})

	res := e.post(t, testSecret, "2025-06-18", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"old","version":"0"}}}`)

	var opened sdk.InitializeResult
	resultOf(t, res, &opened)
	assert.Equal(t, "2025-06-18", opened.ProtocolVersion)
	assert.True(t, strings.HasPrefix(opened.Instructions, instructions), "the endpoint's own instructions come first")
	assert.Contains(t, opened.Instructions, "This client speaks MCP 2025-06-18, which cannot ask its user, so a call that needs the user's yes")
	assert.Contains(t, opened.Instructions, "update the client to one that speaks MCP 2026-07-28 or later, or to make the call in the Console, or with the zitadel CLI where the call is not one of their own (a /users/me operation).")

	current := e.connect(t, &person{}).InitializeResult()
	require.Equal(t, multiRoundTripVersion, current.ProtocolVersion, "the test client can ask")
	assert.NotContains(t, current.Instructions, "cannot ask its user")
}

// cancelInvitation is destructive and marked unasked: the endpoint sends it
// from a client that cannot ask its user, since it is what ends an
// invitation's link. Its tool still tells the client that it destroys, and
// does not say the user is asked.
func TestUnaskedDestructiveCallIsSentFromAClientThatCannotAsk(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusNoContent}
	e := newEndpoint(t, everyScope, api)

	res := e.post(t, testSecret, "2025-06-18", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"cancelInvitation","arguments":{"invitation_id":"inv_1"}}}`)

	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.NotContains(t, string(body), `"isError":true`)
	sent := api.requests()
	require.Len(t, sent, 1)
	assert.Equal(t, http.MethodDelete, sent[0].Method)

	c := embeddedCatalog(t)
	op := operationNamed(t, c, "cancelInvitation")
	schema, err := c.inputSchema(op)
	require.NoError(t, err)
	described := tool(op, schema)
	assert.NotContains(t, described.Description, confirmationNote)
	require.NotNil(t, described.Annotations.DestructiveHint)
	assert.True(t, *described.Annotations.DestructiveHint)
}

var createPAT = &sdk.CallToolParams{Name: "createMyPersonalAccessToken", Arguments: map[string]any{
	"body": map[string]any{"name": "CI", "scopes": []any{"user.read"}, "expires_at": "2027-01-01T00:00:00Z"},
}}

// createMyPersonalAccessToken is marked x-zitadel-asks: the person is asked
// where the client can ask them, since the PAT leaves the audience of the
// token that creates it (ADR 095 §5), and a no sends nothing.
func TestCallMarkedAsksIsAskedWhereTheClientCan(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusCreated, body: `{}`}
	at := &person{answer: "decline"}

	result, err := newEndpoint(t, everyScope, api).connect(t, at).CallTool(t.Context(), createPAT)

	require.NoError(t, err)
	assert.True(t, result.IsError)
	assert.Len(t, at.questions(), 1)
	assert.Empty(t, api.requests())
}

// A client on the newest revision that says it cannot ask its user is served
// as one that is too old to ask. A destructive call it cannot send.
func TestCallMarkedAsksIsSentFromAClientThatDeclaresNoQuestions(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusCreated, body: `{}`}
	client := sdk.NewClient(&sdk.Implementation{Name: "headless", Version: "0"}, nil)
	session, err := client.Connect(t.Context(), &sdk.StreamableClientTransport{
		Endpoint:   newEndpoint(t, everyScope, api).url,
		HTTPClient: &http.Client{Transport: bearer{token: testSecret}},
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })

	result, err := session.CallTool(t.Context(), createPAT)
	require.NoError(t, err)
	assert.False(t, result.IsError)
	assert.Len(t, api.requests(), 1)

	result, err = session.CallTool(t.Context(), &sdk.CallToolParams{Name: "deleteUser", Arguments: map[string]any{"user_id": "user_1"}})
	require.NoError(t, err)
	assert.True(t, result.IsError)
	assert.Contains(t, textOf(t, result), "cannot ask its user")
	assert.NotContains(t, textOf(t, result), "required_protocol_version")
	assert.Len(t, api.requests(), 1)
}

func TestDeclaresNoQuestions(t *testing.T) {
	t.Parallel()
	for declared, want := range map[string]bool{
		``: false,
		`"io.modelcontextprotocol/clientCapabilities":{}`:                          true,
		`"io.modelcontextprotocol/clientCapabilities":{"elicitation":{}}`:          false,
		`"io.modelcontextprotocol/clientCapabilities":{"elicitation":{"form":{}}}`: false,
		`"io.modelcontextprotocol/clientCapabilities":{"elicitation":{"url":{}}}`:  true,
	} {
		var params sdk.CallToolParamsRaw
		require.NoError(t, json.Unmarshal([]byte(`{"name":"getUser","_meta":{`+declared+`}}`), &params))
		assert.Equal(t, want, declaresNoQuestions(&sdk.CallToolRequest{Params: &params}), declared)
	}
}

// A role is given once the person said yes to who gets which.
func TestCallThatGivesARoleAsksWithWhoGetsWhich(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusCreated, body: `{}`}
	at := &person{answer: "accept"}

	_, err := newEndpoint(t, everyScope, api).connect(t, at).CallTool(t.Context(), &sdk.CallToolParams{
		Name: "createRoleAssignment",
		Arguments: map[string]any{"project_id": "proj_9", bodyArgument: map[string]any{
			"user": map[string]any{"user_id": "user_7"}, "role": "project.admin",
		}},
	})

	require.NoError(t, err)
	require.Len(t, at.questions(), 1)
	for _, shown := range []string{"proj_9", `"user_id":"user_7"`, `"role":"project.admin"`} {
		assert.Contains(t, at.questions()[0], shown)
	}
	assert.Len(t, api.requests(), 1)
}

// From a client that cannot ask, the same call is sent: the scope that
// creates a PAT, which the person ticked on purpose, is its gate
// (ADR 094 §5). Its tool says the user is asked only where the client can.
func TestCallMarkedAsksIsSentFromAClientThatCannotAsk(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusCreated, body: `{}`}
	e := newEndpoint(t, everyScope, api)

	res := e.post(t, testSecret, "2025-06-18", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"createMyPersonalAccessToken","arguments":{"body":{"name":"CI","scopes":["user.read"],"expires_at":"2027-01-01T00:00:00Z"}}}}`)

	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	assert.NotContains(t, string(body), `"isError":true`)
	require.Len(t, api.requests(), 1)

	c := embeddedCatalog(t)
	op := operationNamed(t, c, "createMyPersonalAccessToken")
	schema, err := c.inputSchema(op)
	require.NoError(t, err)
	assert.Contains(t, tool(op, schema).Description, confirmationWhereItCanNote)
}

var testDiscovery = &Discovery{
	Resource:             "https://zitadel.example/api/v1/mcp",
	MetadataURL:          "https://zitadel.example/.well-known/oauth-protected-resource/api/v1/mcp",
	AuthorizationServers: []string{"https://zitadel.example/oauth"},
	Scopes:               func() ([]string, error) { return []string{"team.read", "user.read"}, nil },
}

// An endpoint something signs tokens for tells a client where to learn how
// to get one (RFC 9728 §5.1): in the challenge of a request without a
// credential, and of one whose credential it refuses. An endpoint nothing
// signs tokens for names the scheme alone.
func TestChallengeNamesTheEndpointsMetadata(t *testing.T) {
	t.Parallel()
	endpointWith := func(discovery *Discovery) http.Handler {
		handler, err := New(Config{
			Document:   openapibundled.Reader(),
			PathPrefix: apiPrefix,
			MountPath:  Path,
			API:        &fakeAPI{status: http.StatusOK},
			Authenticate: func(_ context.Context, bearer string) (Credential, bool, error) {
				return Credential{ProjectID: testProject, Covers: byScope(everyScope)}, bearer == testSecret, nil
			},
			Discovery: discovery,
		})
		require.NoError(t, err)
		return handler
	}
	challenge := func(handler http.Handler, authorization string) string {
		req := httptest.NewRequest(http.MethodPost, Path, strings.NewReader(`{}`))
		if authorization != "" {
			req.Header.Set("Authorization", authorization)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusUnauthorized, rec.Code)
		return rec.Header().Get("WWW-Authenticate")
	}

	const named = `Bearer resource_metadata="https://zitadel.example/.well-known/oauth-protected-resource/api/v1/mcp"`
	discovering := endpointWith(testDiscovery)
	assert.Equal(t, named, challenge(discovering, ""))
	assert.Equal(t, `Bearer error="invalid_token", resource_metadata="https://zitadel.example/.well-known/oauth-protected-resource/api/v1/mcp"`,
		challenge(discovering, "Bearer refused"), "a refused credential is told the same place, and that it was refused")

	assert.Equal(t, "Bearer", challenge(endpointWith(nil), ""))
}

// An endpoint that signed tokens reach offers a token with a proof too, after
// the bearer challenge, since some clients read only the first. A token
// refused for its proof is told why there (RFC 9449 §7.1, and MCP's DPoP
// profile).
func TestEndpointChallengesForAProof(t *testing.T) {
	t.Parallel()
	const metadata = `resource_metadata="https://zitadel.example/.well-known/oauth-protected-resource/api/v1/mcp"`
	refusals := map[string]error{
		"broken": &dpop.Error{Code: dpop.CodeInvalidProof, Description: "the proof has no jti"},
		"stolen": fmt.Errorf("check the credential: %w", &dpop.Error{Code: dpop.CodeInvalidToken, Description: "the token is bound to a key"}),
	}
	for name, tt := range map[string]struct {
		authorization string
		challenges    []string
		body          string
	}{
		"no credential": {
			challenges: []string{"Bearer " + metadata, `DPoP algs="ES256 EdDSA", ` + metadata},
			body:       "a bearer credential is required",
		},
		"a credential the server refuses": {
			authorization: "Bearer refused",
			challenges:    []string{`Bearer error="invalid_token", ` + metadata, `DPoP algs="ES256 EdDSA", ` + metadata},
			body:          "the credential is not valid",
		},
		"a broken proof": {
			authorization: "Bearer broken",
			challenges:    []string{"Bearer " + metadata, `DPoP error="invalid_dpop_proof", error_description="the proof has no jti", algs="ES256 EdDSA", ` + metadata},
			body:          "the proof has no jti",
		},
		"a bound token without its proof": {
			authorization: "Bearer stolen",
			challenges:    []string{"Bearer " + metadata, `DPoP error="invalid_token", error_description="the token is bound to a key", algs="ES256 EdDSA", ` + metadata},
			body:          "the token is bound to a key",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			handler, err := New(Config{
				Document:   openapibundled.Reader(),
				PathPrefix: apiPrefix,
				MountPath:  Path,
				API:        &fakeAPI{status: http.StatusOK},
				Authenticate: func(_ context.Context, bearer string) (Credential, bool, error) {
					return Credential{}, false, refusals[bearer]
				},
				Discovery: testDiscovery,
			})
			require.NoError(t, err)
			req := httptest.NewRequest(http.MethodPost, Path, strings.NewReader(`{}`))
			if tt.authorization != "" {
				req.Header.Set("Authorization", tt.authorization)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusUnauthorized, rec.Code)
			assert.Equal(t, tt.challenges, rec.Header().Values("WWW-Authenticate"))
			assert.Equal(t, tt.body+"\n", rec.Body.String())
		})
	}
}

// The metadata names the endpoint as the resource, the issuers whose tokens
// it takes and the scopes such a token can be used for, at the path RFC 9728
// gives the endpoint's URL.
func TestMetadataHandler(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "/.well-known/oauth-protected-resource/api/v1/mcp", MetadataPath)

	rec := httptest.NewRecorder()
	MetadataHandler(*testDiscovery).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, MetadataPath, nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	var document map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &document))
	assert.Equal(t, map[string]any{
		"resource":                 "https://zitadel.example/api/v1/mcp",
		"authorization_servers":    []any{"https://zitadel.example/oauth"},
		"scopes_supported":         []any{"team.read", "user.read"},
		"bearer_methods_supported": []any{"header"},

		"dpop_signing_alg_values_supported": []any{"ES256", "EdDSA"},
	}, document)

	t.Run("an endpoint that cannot read its scopes says so, and names none", func(t *testing.T) {
		t.Parallel()
		broken := *testDiscovery
		broken.Scopes = func() ([]string, error) { return nil, errors.New("the document is unreadable") }
		rec := httptest.NewRecorder()
		MetadataHandler(broken).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, MetadataPath, nil))
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.NotContains(t, rec.Body.String(), "unreadable")
	})
}

const eventsPage = `{"events":[` +
	`{"event_id":"ev_1","occurred_at":"2026-12-01T10:00:00Z","payload":{"operation_id":"getUser","status":200},"metadata":{"client":{"ip":"192.0.2.1"}}},` +
	`{"event_id":"ev_2","occurred_at":"2026-12-01T10:01:00Z","payload":{"status":401},"metadata":{}}` +
	`],"next_page_token":"tok_2"}`

func TestFieldsCutEachResourceOfAPage(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: eventsPage}
	session := newEndpoint(t, readScopes, api).connect(t, &person{})

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      "listEvents",
		Arguments: map[string]any{"limit": 2, "fields": []string{"occurred_at", "payload.operation_id", "metadata.client.ip"}},
	})

	require.NoError(t, err)
	require.False(t, result.IsError, textOf(t, result))
	assert.JSONEq(t, `{"events":[`+
		`{"occurred_at":"2026-12-01T10:00:00Z","payload":{"operation_id":"getUser"},"metadata":{"client":{"ip":"192.0.2.1"}}},`+
		`{"occurred_at":"2026-12-01T10:01:00Z"}`+
		`],"next_page_token":"tok_2"}`, textOf(t, result))
	// The argument is the endpoint's: the API is asked as it always is.
	requests := api.requests()
	require.Len(t, requests, 1)
	assert.Equal(t, apiPrefix+"/projects/"+testProject+"/events?limit=2", requests[0].Target)
}

// search answers its matches in results beside where it looked, and marks
// that list (x-zitadel-lists): fields cuts each match, and the scope stays,
// so an agent that asks for ids alone still learns where the search read.
func TestFieldsCutEachResultOfASearch(t *testing.T) {
	t.Parallel()
	const answer = `{"results":[{"type":"schema","id":"schema_1","project_id":"proj_1","title":"Staff"}],` +
		`"incomplete_types":[],"more_projects":true,"searched_project_ids":["proj_1","proj_2"]}`
	api := &fakeAPI{status: http.StatusOK, body: answer}
	session := newEndpoint(t, everyScope, api).connect(t, &person{})

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      "search",
		Arguments: map[string]any{"body": map[string]any{"query": "staff", "types": []string{"schema"}}, "fields": []string{"id"}},
	})

	require.NoError(t, err)
	require.False(t, result.IsError, textOf(t, result))
	require.Len(t, result.Content, 1, "no field is unmatched")
	assert.JSONEq(t, `{"results":[{"id":"schema_1"}],"incomplete_types":[],"more_projects":true,"searched_project_ids":["proj_1","proj_2"]}`,
		textOf(t, result))
}

func TestFieldsCutAResource(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{"id":"user_1","state":"active","attributes":{"email":"a@example.com","name":"<A & B>"},"version":12345678901234567890}`}
	session := newEndpoint(t, readScopes, api).connect(t, &person{})

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      "getUser",
		Arguments: map[string]any{"user_id": "user_1", "fields": []string{"attributes", "attributes.email", "version"}},
	})

	require.NoError(t, err)
	// A value is kept as the API wrote it: no number rounded, no HTML escaped.
	assert.Equal(t, `{"attributes":{"email":"a@example.com","name":"<A & B>"},"version":12345678901234567890}`, textOf(t, result))
}

// A path a resource does not carry is left out of it; one that matched nothing
// at all is named beside the result, so a misspelt path does not read as data
// the project lacks.
func TestFieldsNameAPathThatMatchedNothing(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: eventsPage}
	session := newEndpoint(t, readScopes, api).connect(t, &person{})

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      "listEvents",
		Arguments: map[string]any{"fields": []string{"occured_at", "payload.operation_id"}},
	})

	require.NoError(t, err)
	notes := notesOf(t, result)
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0], "occured_at matched nothing")
	assert.NotContains(t, notes[0], "payload.operation_id matched")
	var answer map[string]any
	require.NoError(t, json.Unmarshal([]byte(textOf(t, result)), &answer))
	delete(answer, "_notes")
	assert.Equal(t, map[string]any{
		"events":          []any{map[string]any{"payload": map[string]any{"operation_id": "getUser"}}, map[string]any{}},
		"next_page_token": "tok_2",
	}, answer)
	meta, err := json.Marshal(result.Meta["zitadel.com/fields"])
	require.NoError(t, err)
	assert.JSONEq(t, `{"unmatched":[{"path":"occured_at","meant":[]}]}`, string(meta))
}

// A path that matched nothing is answered with the paths of the response it
// likely meant: the same name without case, underscores and nesting, read
// from the response itself, as `object_type` names the keyword the stored
// schema document carries as `objectType`.
func TestFieldsSuggestThePathAnUnmatchedOneMeant(t *testing.T) {
	t.Parallel()
	const page = `{"schemas":[{"id":"schema_1","schema":{"objectType":"user","title":"Staff","properties":{"email":{"type":"string"}}},"metadata":{"created_at":"2026-12-01T00:00:00Z"}}]}`
	for _, tt := range []struct {
		name   string
		fields []string
		hint   string
		advice bool
	}{
		{name: "the name the list filters by, at the top", fields: []string{"object_type"}, hint: "Did you mean schema.objectType for object_type?"},
		{name: "a name in another case", fields: []string{"CreatedAt"}, hint: "Did you mean metadata.created_at for CreatedAt?"},
		{name: "a name written with underscores, nested", fields: []string{"schema.object_type"}, hint: "Did you mean schema.objectType for schema.object_type?"},
		{name: "a whole path without its dots", fields: []string{"schema_title"}, hint: "Did you mean schema.title for schema_title?"},
		{name: "a name the response does not carry at all", fields: []string{"owner"}, advice: true},
		{name: "one with a hint and one without", fields: []string{"Title", "owner"}, hint: "Did you mean schema.title for Title?", advice: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api := &fakeAPI{status: http.StatusOK, body: page}
			session := newEndpoint(t, readScopes, api).connect(t, &person{})

			result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
				Name:      "listSchemas",
				Arguments: map[string]any{"fields": tt.fields},
			})

			require.NoError(t, err)
			notes := notesOf(t, result)
			require.Len(t, notes, 1)
			note := notes[0]
			assert.Contains(t, note, strings.Join(tt.fields, ", ")+" matched nothing")
			if tt.hint != "" {
				assert.Contains(t, note, tt.hint)
			} else {
				assert.NotContains(t, note, "Did you mean")
			}
			assert.Equal(t, tt.advice, strings.Contains(note, "A path names a field"), note)
			encoded, err := json.Marshal(result.Meta["zitadel.com/fields"])
			require.NoError(t, err)
			var meta fieldsMeta
			require.NoError(t, json.Unmarshal(encoded, &meta))
			require.Len(t, meta.Unmatched, len(tt.fields))
			assert.Equal(t, tt.fields[0], meta.Unmatched[0].Path)
			assert.Equal(t, tt.hint != "", len(meta.Unmatched[0].Meant) > 0, string(encoded))
		})
	}
}

// A hint names only a path fields could name, and the response read for it
// is bounded, however many keys an open object holds.
func TestFieldsHintNamesOnlyPathsFieldsCanName(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("n", maxFieldPath)
	resource := map[string]any{
		"schema": map[string]any{
			"properties": map[string]any{
				long:    map[string]any{"type": "string"},
				"a.b":   map[string]any{"type": "string"},
				"":      map[string]any{"type": "string"},
				"email": map[string]any{"type": "string"},
			},
		},
	}
	present := presentPaths([]map[string]any{resource})
	assert.Equal(t, []string{"schema.properties.email.type"}, likelyMeant("Type", present))
	for _, path := range present {
		assert.LessOrEqual(t, len(path), maxFieldPath)
		assert.NotContains(t, path, "..")
		assert.NotContains(t, path, "a.b")
	}

	wide := map[string]any{}
	for i := range 3 * maxInspectedKeys {
		wide["k"+strconv.Itoa(i)] = i
	}
	many := []map[string]any{wide, wide, wide}
	assert.LessOrEqual(t, len(presentPaths(many)), maxInspectedKeys, "the keys read are bounded across resources")
}

func TestFieldsOnAnEmptyPageNameNothing(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{"events":[]}`}
	session := newEndpoint(t, readScopes, api).connect(t, &person{})

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      "listEvents",
		Arguments: map[string]any{"fields": []string{"occured_at"}, "project_id": testProject},
	})

	require.NoError(t, err)
	assert.JSONEq(t, `{"events":[]}`, textOf(t, result))
}

func TestCallThatNamesNoProjectSaysWhichItRead(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{"events":[],"next_page_token":""}`}
	session := newEndpoint(t, readScopes, api).connect(t, &person{})

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "listEvents"})

	require.NoError(t, err)
	assert.Equal(t, testProject, result.Meta["zitadel.com/project_id"])
	assert.JSONEq(t, `{"events":[],"next_page_token":"","_notes":["The page is empty. The call named no project_id, so it read `+testProject+
		`, the project the credential belongs to; name project_id to read another."]}`, textOf(t, result))
}

// A note goes into the answer, so a client that shows its model only the
// structuredContent, or only the text, shows the note too; the answer keeps
// the bytes the API wrote.
func TestNotesAreFoldedIntoTheAnswer(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{ "schemas" : [], "total": 12345678901234567890 }`}
	session := newEndpoint(t, readScopes, api).connect(t, &person{})

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "listSchemas"})

	require.NoError(t, err)
	text := textOf(t, result)
	assert.True(t, strings.HasPrefix(text, `{ "schemas" : [], "total": 12345678901234567890,"_notes":["The page is empty.`), text)
	assert.JSONEq(t, text, structuredOf(t, result))
	assert.Equal(t, testProject, result.Meta["zitadel.com/project_id"])
}

// A map keyed by names the project chose may hold _notes itself, as a
// variable; its notes then stay beside it, and the variable keeps its value.
func TestNotesStayBesideAnAnswerThatHoldsTheirName(t *testing.T) {
	t.Parallel()
	const answer = `{"_notes":{"value":"kept"},"RETRY_COUNT":{"value":10}}`
	api := &fakeAPI{status: http.StatusOK, body: answer}
	session := newEndpoint(t, everyScope, api).connect(t, &person{})

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      "listVariables",
		Arguments: map[string]any{"fields": []string{"_notes", "typo"}},
	})

	require.NoError(t, err)
	require.False(t, result.IsError)
	require.Len(t, result.Content, 2)
	assert.JSONEq(t, `{"_notes":{"value":"kept"}}`, result.Content[0].(*sdk.TextContent).Text)
	assert.JSONEq(t, `{"_notes":{"value":"kept"}}`, structuredOf(t, result))
	assert.Contains(t, result.Content[1].(*sdk.TextContent).Text, "typo matched nothing")
}

// notesOf reads the notes a result's answer carries, after checking the
// structuredContent and the text say the same.
func notesOf(t *testing.T, result *sdk.CallToolResult) []string {
	t.Helper()
	text := textOf(t, result)
	require.JSONEq(t, text, structuredOf(t, result))
	var answer struct {
		Notes []string `json:"_notes"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &answer))
	return answer.Notes
}

func TestCallThatNamesNoProjectNotesOnlyAnEmptyPage(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{"events":[{"id":"event_1"}]}`}
	session := newEndpoint(t, readScopes, api).connect(t, &person{})

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      "listEvents",
		Arguments: map[string]any{"fields": []string{"id"}},
	})

	require.NoError(t, err)
	assert.Equal(t, testProject, result.Meta["zitadel.com/project_id"])
	assert.JSONEq(t, `{"events":[{"id":"event_1"}]}`, textOf(t, result))
}

func TestCallThatNamesAProjectOrReadsFurtherGetsNoProjectNote(t *testing.T) {
	t.Parallel()
	for name, call := range map[string]*sdk.CallToolParams{
		"named":  {Name: "listEvents", Arguments: map[string]any{"project_id": "proj_2"}},
		"search": {Name: "search", Arguments: map[string]any{"body": map[string]any{"query": "nobody"}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api := &fakeAPI{status: http.StatusOK, body: `{"events":[],"results":[],"id":"schema_1"}`}
			session := newEndpoint(t, everyScope, api).connect(t, &person{})

			result, err := session.CallTool(t.Context(), call)

			require.NoError(t, err)
			assert.NotContains(t, result.Meta, "zitadel.com/project_id")
			assert.JSONEq(t, `{"events":[],"results":[],"id":"schema_1"}`, textOf(t, result))
		})
	}
}

// A read by id names its project in the path too, so one that names none
// read the credential's project, and says so.
func TestReadByIDThatNamesNoProjectSaysWhichItRead(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{"id":"schema_1"}`}
	session := newEndpoint(t, everyScope, api).connect(t, &person{})

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "getSchema", Arguments: map[string]any{"schema_id": "schema_1"}})

	require.NoError(t, err)
	assert.Equal(t, testProject, result.Meta["zitadel.com/project_id"])
	require.Len(t, api.requests(), 1)
	assert.Equal(t, apiPrefix+"/projects/"+testProject+"/schemas/schema_1", api.requests()[0].Target)
}

func TestRefusedCallThatNamesNoProjectGetsNoProjectNote(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusNotFound, body: `{"code":"not_found"}`}
	session := newEndpoint(t, readScopes, api).connect(t, &person{})

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "listEvents"})

	require.NoError(t, err)
	assert.True(t, result.IsError)
	assert.NotContains(t, result.Meta, "zitadel.com/project_id")
}

func TestFieldsLeaveARefusalAsItCame(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusForbidden, body: `{"code":"forbidden","message":"no"}`}
	session := newEndpoint(t, readScopes, api).connect(t, &person{})

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      "getUser",
		Arguments: map[string]any{"user_id": "user_1", "fields": []string{"id"}},
	})

	require.NoError(t, err)
	assert.True(t, result.IsError)
	assert.JSONEq(t, `{"status":403,"error":{"code":"forbidden","message":"no"}}`, textOf(t, result))
}

func TestFieldsThatAreNoDotPathsAreRefusedBeforeTheCall(t *testing.T) {
	t.Parallel()
	for name, fields := range map[string]any{
		"not a list":       "id",
		"an empty list":    []string{},
		"an empty path":    []string{""},
		"an empty segment": []string{"payload..status"},
		"a path too long":  []string{strings.Repeat("a", maxFieldPath+1)},
		"a number":         []any{1},
		"null":             nil,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api := &fakeAPI{status: http.StatusOK, body: eventsPage}
			session := newEndpoint(t, readScopes, api).connect(t, &person{})

			result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
				Name:      "listEvents",
				Arguments: map[string]any{"fields": fields},
			})

			require.NoError(t, err)
			assert.True(t, result.IsError)
			assert.Contains(t, textOf(t, result), "fields")
			assert.Empty(t, api.requests())
		})
	}
}

// An operation that answers no resource takes no fields, and is refused it
// as any argument it does not know, before anyone is asked to confirm.
func TestFieldsAreNoArgumentOfAnOperationWithoutAResource(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusNoContent}
	at := &person{answer: "accept"}
	session := newEndpoint(t, everyScope, api).connect(t, at)

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      "deleteUser",
		Arguments: map[string]any{"user_id": "user_1", "fields": []string{"id"}},
	})

	require.NoError(t, err)
	assert.True(t, result.IsError)
	assert.Contains(t, textOf(t, result), "takes no argument called fields")
	assert.Empty(t, at.questions())
	assert.Empty(t, api.requests())
}

// An operation whose answer is a resource can still answer nothing, as
// createRoleAssignment does with a 202 for a grant by identifier: the result says
// that, as it does without fields.
func TestFieldsLeaveAnEmptyAnswerAsItCame(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusAccepted}
	session := newEndpoint(t, everyScope, api).connect(t, &person{answer: "accept"})

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      "createRoleAssignment",
		Arguments: map[string]any{"body": map[string]any{"user": map[string]any{"identifier": "a@example.com"}}, "fields": []string{"id"}},
	})

	require.NoError(t, err)
	assert.False(t, result.IsError)
	assert.Equal(t, "No content (202).", textOf(t, result))
	assert.Len(t, api.requests(), 1)
}

// fields only cuts the answer, so the question before a destructive call
// leaves it out: a long one would push what the call does out of the cut.
func TestDestructiveCallAsksWithoutFields(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{}`}
	at := &person{answer: "decline"}
	session := newEndpoint(t, everyScope, api).connect(t, at)

	_, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name: "createDeployment",
		Arguments: map[string]any{
			"project_id":   "proj_9",
			bodyArgument:   map[string]any{"release_id": "rel_1", "targets": []any{"https://app.example.com"}},
			fieldsArgument: []string{strings.Repeat("x", maxFieldPath)},
		},
	})

	require.NoError(t, err)
	asked := at.questions()
	require.Len(t, asked, 1)
	assert.Contains(t, asked[0], `"project_id":"proj_9"`)
	assert.NotContains(t, asked[0], `"fields"`)
	assert.Empty(t, api.requests())
}

// A tool whose answer holds a credential shown once takes no fields: a path
// that cut the credential out would lose it. It is refused as any argument
// the tool does not take, before anything is sent or asked.
func TestFieldsAreNoArgumentOfAToolThatAnswersACredential(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{"id":"inv_1","link":"https://example.com/i/secret"}`}
	at := &person{answer: "accept"}
	session := newEndpoint(t, everyScope, api).connect(t, at)

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      "createInvitation",
		Arguments: map[string]any{bodyArgument: map[string]any{}, fieldsArgument: []string{"id"}},
	})

	require.NoError(t, err)
	assert.True(t, result.IsError)
	assert.Contains(t, textOf(t, result), "takes no argument called fields")
	assert.Empty(t, at.questions())
	assert.Empty(t, api.requests())
}

// A person names the project of every call: none stands in, so a forgotten
// project_id never acts on the platform, where their account is. A project
// secret's own project still does (TestToolCallFillsWhatTheCallLeavesOut).
func TestPersonNamesTheProjectOfEveryCall(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{}`}
	session := newEndpoint(t, everyScope, api).connectWith(t, &person{}, platformPerson)

	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "queryUsers"})
	require.NoError(t, err)
	assert.True(t, result.IsError)
	assert.Contains(t, textOf(t, result), "listMyProjects")
	assert.Empty(t, api.requests(), "nothing is sent")

	_, err = session.CallTool(t.Context(), &sdk.CallToolParams{Name: "queryUsers", Arguments: map[string]any{"project_id": "proj_acme"}})
	require.NoError(t, err)
	platform := newEndpoint(t, everyScope, api).connectTo(t, "/x/all,platform_accounts", &person{}, platformPerson)
	_, err = platform.CallTool(t.Context(), &sdk.CallToolParams{Name: "queryPlatformUsers"})
	require.NoError(t, err)
	sent := api.requests()
	require.Len(t, sent, 2)
	assert.Equal(t, apiPrefix+"/projects/proj_acme/users/query", sent[0].Target)
	assert.Equal(t, apiPrefix+"/platform/users/query", sent[1].Target, "the platform's own tool is its /platform operation")
}

// The platform's own tools are a person's: listed where the URL names their
// sets, but for the person's own, which a plain connection lists in place of
// a project's end-user /users/me. A project secret is shown none of them.
func TestPlatformToolsAreListedWhereTheURLNamesThem(t *testing.T) {
	t.Parallel()
	e := newEndpoint(t, everyScope, &fakeAPI{status: http.StatusOK})

	plain := toolNames(t, e.connectWith(t, &person{}, platformPerson))
	assert.Contains(t, plain, "getMyPlatformUser", "who the agent acts for")
	assert.Contains(t, plain, "listMyProjects")
	assert.Contains(t, plain, "queryUsers")
	for _, name := range []string{"queryPlatformUsers", "listPlatformDeployments", "getMyUser"} {
		assert.NotContains(t, plain, name)
	}

	named := toolNames(t, e.connectTo(t, "/x/all,platform,platform_accounts", &person{}, platformPerson))
	for _, name := range []string{"queryPlatformUsers", "listPlatformDeployments", "getMyPlatformUser", "queryUsers"} {
		assert.Contains(t, named, name)
	}
	for _, name := range []string{"queryPlatformRoleAssignments", "listPlatformMembers", "createPlatformInvitation"} {
		assert.NotContains(t, named, name, "available on projects only, so the platform has none")
	}

	secret := toolNames(t, e.connectTo(t, "/x/all,platform,platform_accounts", &person{}, testSecret))
	for _, name := range []string{"queryPlatformUsers", "getMyPlatformUser"} {
		assert.NotContains(t, secret, name)
	}
}

// A tool call's request carries the credential state the endpoint verified, so
// the API does not verify the same bearer a second time.
func TestCredentialEnrichReachesTheToolCall(t *testing.T) {
	t.Parallel()
	type enrichedKey struct{}
	var enriched atomic.Bool
	handler, err := New(Config{
		Version:    "0.0.0-test",
		Document:   openapibundled.Reader(),
		PathPrefix: apiPrefix,
		API: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			enriched.Store(r.Context().Value(enrichedKey{}) == true)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"id":"user_1"}`)
		}),
		Authenticate: func(context.Context, string) (Credential, bool, error) {
			return Credential{
				ProjectID: testProject,
				Covers:    byScope(readScopes),
				Enrich: func(ctx context.Context) context.Context {
					return context.WithValue(ctx, enrichedKey{}, true)
				},
			}, true, nil
		},
	})
	require.NoError(t, err)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	_, err = endpoint{url: server.URL}.connect(t, &person{}).CallTool(t.Context(), &sdk.CallToolParams{Name: "getUser", Arguments: map[string]any{"user_id": "user_1"}})

	require.NoError(t, err)
	assert.True(t, enriched.Load())
}

// The endpoint takes one message per request, whatever revision the client
// speaks, and however an array is written.
func TestEndpointRefusesABatch(t *testing.T) {
	t.Parallel()
	const call = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"getUser","arguments":{"user_id":"user_1"}}}`
	api := &fakeAPI{status: http.StatusOK, body: `{}`}
	e := newEndpoint(t, everyScope, api)
	for _, version := range []string{"", "2024-11-05", "2025-03-26", "2025-06-18", multiRoundTripVersion} {
		for name, body := range map[string]string{
			"two calls":         "[" + call + "," + call + "]",
			"one call":          "[" + call + "]",
			"after white space": " \t\r\n[" + call + "]",
		} {
			res := e.post(t, testSecret, version, body)
			assert.Equal(t, http.StatusBadRequest, res.StatusCode, "%s in revision %q", name, version)
		}
	}
	assert.Empty(t, api.requests())
}

// One message is served as before, white space in front of it or not, and a
// body that is empty or too large keeps the library's answer.
func TestEndpointReadsOneMessage(t *testing.T) {
	t.Parallel()
	const call = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"getUser","arguments":{"user_id":"user_1"}}}`
	api := &fakeAPI{status: http.StatusOK, body: `{}`}
	e := newEndpoint(t, everyScope, api)
	for name, tt := range map[string]struct {
		body   string
		status int
		sent   int
	}{
		"a call":              {body: call, status: http.StatusOK, sent: 1},
		"after white space":   {body: "\r\n\t " + call, status: http.StatusOK, sent: 1},
		"nothing":             {body: "", status: http.StatusBadRequest},
		"white space alone":   {body: "  ", status: http.StatusBadRequest},
		"too much":            {body: call + strings.Repeat(" ", sdk.DefaultMaxRequestBodyBytes), status: http.StatusRequestEntityTooLarge},
		"too much, all space": {body: strings.Repeat(" ", sdk.DefaultMaxRequestBodyBytes+1), status: http.StatusRequestEntityTooLarge},
	} {
		before := len(api.requests())
		res := e.post(t, testSecret, "2025-03-26", tt.body)
		assert.Equal(t, tt.status, res.StatusCode, name)
		assert.Len(t, api.requests(), before+tt.sent, name)
	}
}

// A long message is cut on its own, and the ids and targets beside it are
// shown whole.
func TestQuestionShowsWhatStandsBesideALongText(t *testing.T) {
	t.Parallel()
	for name, filler := range map[string]string{
		"ascii":   strings.Repeat("a", 1024),
		"escaped": strings.Repeat("\n", 1024),
		"emoji":   strings.Repeat("\U0001F600", 1024),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api := &fakeAPI{status: http.StatusOK, body: `{}`}
			at := &person{answer: "decline"}
			_, err := newEndpoint(t, everyScope, api).connect(t, at).CallTool(t.Context(), &sdk.CallToolParams{
				Name: "createDeployment",
				Arguments: map[string]any{"project_id": "proj_9", bodyArgument: map[string]any{
					"message": filler, "release_id": "rel_1", "targets": []any{"https://app.example.com"},
				}},
			})
			require.NoError(t, err)
			require.Len(t, at.questions(), 1)
			assert.Contains(t, at.questions()[0], "more characters)")
			assert.Contains(t, at.questions()[0], `"release_id":"rel_1"`)
			assert.Contains(t, at.questions()[0], `"targets":["https://app.example.com"]`)
		})
	}
}

// A deployment to as many targets as the API takes fits its question, with
// addresses of 120 bytes and the longest message.
func TestQuestionFitsFiftyLongTargets(t *testing.T) {
	t.Parallel()
	op := operationNamed(t, embeddedCatalog(t), "createDeployment")
	inner := httptest.NewRequest(http.MethodPost, apiPrefix+"/projects/proj_01KX3RG8A7F0N9WD3P2E4YM5C1/deployments", nil)
	targets := make([]string, 50)
	for i := range targets {
		targets[i] = fmt.Sprintf("https://%s-%d.example.com", strings.Repeat("a", 100), i)
	}
	arguments, err := json.Marshal(map[string]any{bodyArgument: map[string]any{
		"release_id": "rel_01KX3RG8A7F0N9WD3P2E4YM5C1", "targets": targets, "message": strings.Repeat("a", 1024),
	}})
	require.NoError(t, err)
	assert.LessOrEqual(t, len(question(op, inner, arguments)), maxLongQuestion)
}

// A yes counts for the whole message, the part the question cut included.
func TestConfirmationCoversTheCutPartOfAText(t *testing.T) {
	t.Parallel()
	inner := httptest.NewRequest(http.MethodPost, apiPrefix+"/projects/proj_1/deployments", nil)
	message := func(end string) json.RawMessage {
		return json.RawMessage(`{"body":{"message":"` + strings.Repeat("a", 2*maxShownText) + end + `"}}`)
	}
	now := time.Now()
	state := confirmationState("Bearer "+testSecret, inner, message("1"), now)
	assert.True(t, confirmationStands(state, "Bearer "+testSecret, inner, message("1"), now))
	assert.False(t, confirmationStands(state, "Bearer "+testSecret, inner, message("2"), now))
}

// A call whose question could not show every argument is refused.
func TestCallTooLongToShowIsRefused(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{}`}
	at := &person{answer: "accept"}
	session := newEndpoint(t, everyScope, api).connect(t, at)
	targets := make([]any, 400)
	for i := range targets {
		targets[i] = fmt.Sprintf("https://app-%d.example.com", i)
	}
	for _, params := range []*sdk.CallToolParams{
		{Name: "createDeployment", Arguments: map[string]any{"project_id": "proj_9", bodyArgument: map[string]any{"release_id": "rel_1", "targets": targets}}},
		{Name: "deleteUser", Arguments: map[string]any{"project_id": "proj_9", "user_id": strings.Repeat("a", 1000)}},
		{Name: "createRoleAssignment", Arguments: map[string]any{"project_id": "proj_9", bodyArgument: map[string]any{
			"about": strings.Repeat("a", maxQuestion), "user": map[string]any{"user_id": "user_7"}, "role": "project.admin",
		}}},
		{Name: "createDeployment", Arguments: map[string]any{"project_id": "proj_9", bodyArgument: map[string]any{"release_id": "rel_1", "message": strings.Repeat("a", maxAskedArguments)}}},
	} {
		result, err := session.CallTool(t.Context(), params)
		require.NoError(t, err)
		assert.True(t, result.IsError)
		assert.Contains(t, textOf(t, result), "too long to show")
	}
	assert.Empty(t, at.questions())
	assert.Empty(t, api.requests())
}

// A panic behind a tool call answers that call with an error, and the endpoint
// serves the next one.
func TestAPanicBehindAToolCallEndsThatCallAlone(t *testing.T) {
	t.Parallel()
	for name, value := range map[string]any{
		"a fault":                    "boom",
		"a response already started": http.ErrAbortHandler,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var logged bytes.Buffer
			var calls atomic.Int32
			handler, err := New(Config{
				Version:    "0.0.0-test",
				Document:   openapibundled.Reader(),
				PathPrefix: apiPrefix,
				Logger:     slog.New(slog.NewTextHandler(&logged, nil)),
				API: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					_, _ = io.WriteString(w, `{}`)
					if calls.Add(1) == 1 {
						panic(value)
					}
				}),
				Authenticate: func(context.Context, string) (Credential, bool, error) {
					return Credential{ProjectID: testProject, Covers: byScope(everyScope)}, true, nil
				},
			})
			require.NoError(t, err)
			server := httptest.NewServer(handler)
			t.Cleanup(server.Close)
			session := endpoint{url: server.URL}.connect(t, &person{})
			call := &sdk.CallToolParams{Name: "getUser", Arguments: map[string]any{"user_id": "user_1"}}

			_, err = session.CallTool(t.Context(), call)
			require.ErrorContains(t, err, errPanicked.Error())
			// The API has logged the fault it aborts a started response for.
			assert.Equal(t, value != http.ErrAbortHandler, strings.Contains(logged.String(), "a request panicked"), logged.String())

			_, err = session.CallTool(t.Context(), call)
			assert.NoError(t, err)
		})
	}
}
