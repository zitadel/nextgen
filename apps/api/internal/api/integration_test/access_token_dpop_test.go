//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/dpop/dpoptest"
)

// TestBoundAccessTokenOnTheAPI pins what a token bound to a client's key does
// on the management API (ADR 082, amendment of 2026-12-22): it works beside a
// proof of its key for that very request, and is refused any other way with
// the reason in the challenge.
func TestBoundAccessTokenOnTheAPI(t *testing.T) {
	t.Parallel()
	project, session := personOn(t, harness.SeedProjectAdmin)
	path := "/projects/" + project.ID + "/users/query"
	key := dpoptest.NewKey(t)
	bound := harness.BoundAccessToken(t, key, session, helpers.APIAudience, "user.read")
	unbound := harness.AccessToken(t, session, helpers.APIAudience, "user.read")

	call := func(t *testing.T, authorize func(r *http.Request)) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.APIBaseURL(t)+path, strings.NewReader(`{}`))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		authorize(req)
		resp, err := harness.EnsureHttpClient(t).Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return resp, string(body)
	}
	bearer := func(token string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }
	}
	proven := func(key dpoptest.Key, url, token string) func(*http.Request) {
		return func(r *http.Request) { key.Send(t, r, url, token) }
	}

	resp, body := call(t, proven(key, helpers.APIAudience+path, bound))
	require.Equal(t, http.StatusOK, resp.StatusCode, body)
	resp, body = call(t, bearer(unbound))
	require.Equal(t, http.StatusOK, resp.StatusCode, body)

	for name, tt := range map[string]struct {
		authorize   func(r *http.Request)
		code        string
		description string
	}{
		"bound, sent as a bearer token":      {bearer(bound), "invalid_token", "must be sent with the DPoP scheme"},
		"bound, with a proof of another key": {proven(dpoptest.NewKey(t), helpers.APIAudience+path, bound), "invalid_token", "another key"},
		"bound, with a proof for another URL": {
			proven(key, helpers.APIAudience+"/projects/"+project.ID, bound), "invalid_dpop_proof", helpers.APIAudience + path,
		},
		"bound, with a proof for the address the server listens on": {
			proven(key, harness.APIBaseURL(t)+path, bound), "invalid_dpop_proof", helpers.APIAudience + path,
		},
		"unbound, with a proof":          {proven(key, helpers.APIAudience+path, unbound), "invalid_token", "must be sent with the Bearer scheme"},
		"a project secret, with a proof": {proven(key, helpers.APIAudience+path, harness.ProjectSecret(t, project)), "invalid_token", "must be sent with the Bearer scheme"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			resp, body := call(t, tt.authorize)
			require.Equal(t, http.StatusUnauthorized, resp.StatusCode, body)
			assert.Equal(t, "auth.unauthorized", errorCode([]byte(body)))
			assert.Contains(t, errorMessage(t, body), tt.description)
			challenges := resp.Header.Values("WWW-Authenticate")
			require.Len(t, challenges, 2)
			assert.Equal(t, "Bearer", challenges[0])
			assert.Contains(t, challenges[1], `DPoP error="`+tt.code+`"`)
			assert.Contains(t, challenges[1], tt.description)
		})
	}
}

// boundToken sends a token with a proof of its key for each request.
type boundToken struct {
	t     *testing.T
	key   dpoptest.Key
	token string
}

func (b boundToken) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	b.key.Send(b.t, r, helpers.PublicBase+r.URL.Path, b.token)
	return http.DefaultTransport.RoundTrip(r)
}

// Through the MCP endpoint a bound token works for the tool call too: the
// operation's own request carries no proof, and goes by the one the endpoint
// checked.
func TestBoundAccessTokenThroughTheMCPEndpoint(t *testing.T) {
	t.Parallel()
	project, session := personOn(t, harness.SeedProjectAdmin)
	server := newMCPServer(t)
	key := dpoptest.NewKey(t)
	token := harness.BoundAccessToken(t, key, session, helpers.EndpointAudience, "user.read")

	connect := func(t *testing.T, transport http.RoundTripper) (*sdk.ClientSession, error) {
		return sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil).Connect(t.Context(), &sdk.StreamableClientTransport{
			Endpoint:   server.URL,
			HTTPClient: &http.Client{Transport: transport},
		}, nil)
	}

	mcpSession, err := connect(t, boundToken{t: t, key: key, token: token})
	require.NoError(t, err)
	t.Cleanup(func() { _ = mcpSession.Close() })
	read, err := mcpSession.CallTool(t.Context(), &sdk.CallToolParams{Name: "queryUsers", Arguments: map[string]any{"project_id": project.ID}})
	require.NoError(t, err)
	require.False(t, read.IsError, mcpText(t, read))

	_, err = connect(t, projectSecret{secret: token})
	require.Error(t, err, "sent as a bearer token")
	_, err = connect(t, boundToken{t: t, key: dpoptest.NewKey(t), token: token})
	require.Error(t, err, "with a proof of another key")
}
