package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"

	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
	"github.com/zitadel/nextgen/internal/instrumentation/metrics/metricstest"
)

// metricsReader collects what this package records. The tests that read it
// do not run in parallel, so the parallel tests of the package, which record
// on the same instruments, wait until they are done.
var metricsReader = metricstest.Install()

// annotated is the endpoint over a fake API, with the client of each call it
// sends kept as the server's Annotate hands it on.
type annotated struct {
	endpoint
	mu    sync.Mutex
	calls []Call
}

func newAnnotatedEndpoint(t *testing.T, api *fakeAPI) *annotated {
	t.Helper()
	a := &annotated{}
	handler, err := New(Config{
		Version:    "0.0.0-test",
		Document:   openapibundled.Reader(),
		PathPrefix: apiPrefix,
		API:        api,
		Authenticate: func(_ context.Context, bearer string) (Credential, bool, error) {
			return Credential{ProjectID: testProject, Covers: byScope(everyScope)}, bearer == testSecret, nil
		},
		Annotate: func(ctx context.Context, call Call) context.Context {
			a.mu.Lock()
			defer a.mu.Unlock()
			a.calls = append(a.calls, call)
			return ctx
		},
	})
	require.NoError(t, err)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	a.endpoint = endpoint{url: server.URL, api: api}
	return a
}

func (a *annotated) annotated() []Call {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]Call(nil), a.calls...)
}

func calls(t *testing.T, revision metrics.MCPRevision) func(want metrics.MCPCallResult) {
	t.Helper()
	return metricstest.GrewOnly(t, metricsReader, metrics.MCPToolCalls,
		[]attribute.KeyValue{metrics.RevisionKey.String(string(revision))}, metrics.ResultKey,
		metrics.MCPCallSucceeded, metrics.MCPCallFailed, metrics.MCPCallInvalid, metrics.MCPCallOutside, metrics.MCPCallHeld)
}

// The call's request carries the client that made it, so its request.api
// event can say which client and which revision a call came from, and that
// its user confirmed it.
func TestToolCallNamesItsClient(t *testing.T) {
	api := &fakeAPI{status: http.StatusOK, body: `{}`}
	e := newAnnotatedEndpoint(t, api)
	session := e.connect(t, &person{answer: "accept"})

	_, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "getUser", Arguments: map[string]any{"user_id": "user_1"}})
	require.NoError(t, err)
	_, err = session.CallTool(t.Context(), deleteUser)
	require.NoError(t, err)

	assert.Equal(t, []Call{
		{ClientName: "test", ClientVersion: "0", ProtocolVersion: multiRoundTripVersion},
		{ClientName: "test", ClientVersion: "0", ProtocolVersion: multiRoundTripVersion, Confirmed: true},
	}, e.annotated())
}

// A client on a revision before 2026-07-28 sends its clientInfo only with
// initialize, which the stateless endpoint keeps nowhere: its calls name
// their revision and no client.
func TestToolCallOfAnEarlierRevisionNamesNoClient(t *testing.T) {
	api := &fakeAPI{status: http.StatusOK, body: `{}`}
	e := newAnnotatedEndpoint(t, api)

	e.post(t, testSecret, "2025-06-18", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"old","version":"1"}}}`)
	e.post(t, testSecret, "2025-06-18", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"getUser","arguments":{"user_id":"user_1"}}}`)

	require.Len(t, api.requests(), 1)
	assert.Equal(t, []Call{{ProtocolVersion: "2025-06-18"}}, e.annotated())
}

// What became of each call is counted, by whether its client can ask its
// user: sent and answered, refused before it was sent, and held for a yes.
func TestToolCallsAreCounted(t *testing.T) {
	t.Run("a call the API answers", func(t *testing.T) {
		grew := calls(t, metrics.MCPRevisionCanAsk)
		e := newAnnotatedEndpoint(t, &fakeAPI{status: http.StatusOK, body: `{}`})
		_, err := e.connect(t, &person{}).CallTool(t.Context(), &sdk.CallToolParams{Name: "getUser", Arguments: map[string]any{"user_id": "user_1"}})
		require.NoError(t, err)
		grew(metrics.MCPCallSucceeded)
	})
	t.Run("a call the API refuses", func(t *testing.T) {
		grew := calls(t, metrics.MCPRevisionCanAsk)
		e := newAnnotatedEndpoint(t, &fakeAPI{status: http.StatusNotFound, body: `{"code":"not_found"}`})
		_, err := e.connect(t, &person{}).CallTool(t.Context(), &sdk.CallToolParams{Name: "getUser", Arguments: map[string]any{"user_id": "user_1"}})
		require.NoError(t, err)
		grew(metrics.MCPCallFailed)
	})
	t.Run("arguments that make no request", func(t *testing.T) {
		grew := calls(t, metrics.MCPRevisionCanAsk)
		e := newAnnotatedEndpoint(t, &fakeAPI{status: http.StatusOK})
		_, err := e.connect(t, &person{}).CallTool(t.Context(), &sdk.CallToolParams{Name: "getUser", Arguments: map[string]any{"user_id": ".."}})
		require.NoError(t, err)
		grew(metrics.MCPCallInvalid)
	})
	t.Run("a write on a connection that reads only", func(t *testing.T) {
		grew := calls(t, metrics.MCPRevisionCanAsk)
		e := newAnnotatedEndpoint(t, &fakeAPI{status: http.StatusOK})
		_, err := e.connectTo(t, "/"+readOnlySegment, &person{}, testSecret).CallTool(t.Context(), &sdk.CallToolParams{Name: "createTeam", Arguments: map[string]any{bodyArgument: map[string]any{"name": "a"}}})
		require.NoError(t, err)
		grew(metrics.MCPCallOutside)
	})
	t.Run("a call its user confirms counts the question round and the call", func(t *testing.T) {
		read := func(result metrics.MCPCallResult) int64 {
			return metricsReader.CounterSum(t, metrics.MCPToolCalls,
				metrics.ResultKey.String(string(result)), metrics.RevisionKey.String(string(metrics.MCPRevisionCanAsk)))
		}
		held, succeeded := read(metrics.MCPCallHeld), read(metrics.MCPCallSucceeded)
		e := newAnnotatedEndpoint(t, &fakeAPI{status: http.StatusNoContent})
		_, err := e.connect(t, &person{answer: "accept"}).CallTool(t.Context(), deleteUser)
		require.NoError(t, err)
		assert.Equal(t, held+1, read(metrics.MCPCallHeld), "the question round")
		assert.Equal(t, succeeded+1, read(metrics.MCPCallSucceeded), "the call sent with the yes")
	})
	t.Run("a client that cannot ask", func(t *testing.T) {
		grew := calls(t, metrics.MCPRevisionCannotAsk)
		e := newAnnotatedEndpoint(t, &fakeAPI{status: http.StatusNoContent})
		e.post(t, testSecret, "2025-06-18", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"deleteUser","arguments":{"user_id":"user_1"}}}`)
		grew(metrics.MCPCallHeld)
	})
}

// What became of each question is counted: asked, then accepted or
// declined, and refused where the client cannot ask.
func TestConfirmationsAreCounted(t *testing.T) {
	confirmations := func(t *testing.T) func(want metrics.MCPConfirmation) {
		return metricstest.GrewOnly(t, metricsReader, metrics.MCPConfirmations, nil, metrics.ResultKey,
			metrics.MCPConfirmationAsked, metrics.MCPConfirmationAccepted, metrics.MCPConfirmationDeclined, metrics.MCPConfirmationCannotAsk, metrics.MCPConfirmationUnasked)
	}
	read := func(t *testing.T, result metrics.MCPConfirmation) int64 {
		return metricsReader.CounterSum(t, metrics.MCPConfirmations, metrics.ResultKey.String(string(result)))
	}
	for _, tc := range []struct {
		answer string
		want   metrics.MCPConfirmation
	}{
		{answer: "accept", want: metrics.MCPConfirmationAccepted},
		{answer: "decline", want: metrics.MCPConfirmationDeclined},
	} {
		t.Run(tc.answer, func(t *testing.T) {
			asked, answered := read(t, metrics.MCPConfirmationAsked), read(t, tc.want)
			e := newAnnotatedEndpoint(t, &fakeAPI{status: http.StatusNoContent})
			_, err := e.connect(t, &person{answer: tc.answer}).CallTool(t.Context(), deleteUser)
			require.NoError(t, err)
			assert.Equal(t, asked+1, read(t, metrics.MCPConfirmationAsked), "the call is asked about")
			assert.Equal(t, answered+1, read(t, tc.want), "and answered")
		})
	}
	t.Run("a client that cannot ask", func(t *testing.T) {
		grew := confirmations(t)
		e := newAnnotatedEndpoint(t, &fakeAPI{status: http.StatusNoContent})
		e.post(t, testSecret, "2025-06-18", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"deleteUser","arguments":{"user_id":"user_1"}}}`)
		grew(metrics.MCPConfirmationCannotAsk)
	})
}
