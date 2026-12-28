//go:build sqlite_integration

package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/oauth"
)

// A project's own MCP endpoint sends a client to sign in only for a resource
// the issuer signs tokens for. On an upgraded server a project from before
// cells is served too, but its id names no cell, so the issuer refuses its
// endpoint: it has no metadata, and its challenge names none.
func TestAProjectsMCPEndpointAdvertisesOnlyWhatTheIssuerSigns(t *testing.T) {
	const origin = "https://api.example.com"
	t.Setenv("NEXTGEN_OAUTH_ENABLED", "true")
	t.Setenv("NEXTGEN_SERVER_PUBLIC_BASE", origin)
	_, server := startRole(t, map[string]string{"NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT": "true"})
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	send := func(t *testing.T, method, path string) *http.Response {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, server.URL+path, nil)
		require.NoError(t, err)
		req.Host = "api.example.com"
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("Accept", "text/html")
		resp, err := client.Do(req)
		require.NoError(t, err)
		t.Cleanup(func() { _ = resp.Body.Close() })
		return resp
	}
	base, err := url.Parse(origin)
	require.NoError(t, err)

	for _, tt := range []struct {
		name, project string
		signed        bool
	}{
		{name: "a project of the server's cell", project: "proj_local_01KWH1P4MYS7F0N9WD3P2E4YM5", signed: true},
		{name: "a project from before cells", project: "proj_01KWH1P4MYS7F0N9WD3P2E4YM5"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			endpoint := "/api/v1/projects/" + tt.project + "/mcp"
			metadataPath := "/.well-known/oauth-protected-resource" + endpoint
			resource := origin + endpoint

			metadata := send(t, http.MethodGet, metadataPath)
			challenge := send(t, http.MethodPost, endpoint)
			require.Equal(t, http.StatusUnauthorized, challenge.StatusCode, "the endpoint itself is served")
			if tt.signed {
				require.Equal(t, http.StatusOK, metadata.StatusCode)
				var document struct {
					Resource string `json:"resource"`
				}
				require.NoError(t, json.NewDecoder(metadata.Body).Decode(&document))
				assert.Equal(t, resource, document.Resource)
				assert.Equal(t, `Bearer resource_metadata="`+origin+metadataPath+`"`, challenge.Header.Get("WWW-Authenticate"))
			} else {
				assert.Equal(t, http.StatusNotFound, metadata.StatusCode)
				assert.Equal(t, "Bearer", challenge.Header.Get("WWW-Authenticate"))
			}

			// The issuer agrees.
			answer := send(t, http.MethodGet, "/oauth/authorize?"+url.Values{
				"client_id": {oauth.CLIClientID(base)}, "redirect_uri": {"http://127.0.0.1:4711/callback"},
				"response_type": {"code"}, "state": {"xyz"},
				"code_challenge": {strings.Repeat("A", 43)}, "code_challenge_method": {"S256"},
				"resource": {resource}, "scope": {"user.read"},
			}.Encode())
			page, _ := io.ReadAll(answer.Body)
			require.Equal(t, http.StatusFound, answer.StatusCode, string(page))
			location, err := url.Parse(answer.Header.Get("Location"))
			require.NoError(t, err)
			if tt.signed {
				assert.Empty(t, location.Query().Get("error"), location)
			} else {
				assert.Equal(t, "invalid_target", location.Query().Get("error"), location)
			}
		})
	}
}

// An `all` server without the platform project runs its projects' issuers but
// not the platform's, so nothing signs a token for a project's own endpoint:
// it sends no client to sign in there.
func TestAProjectsMCPEndpointAdvertisesNoSignInWithoutThePlatform(t *testing.T) {
	t.Setenv("NEXTGEN_OAUTH_ENABLED", "true")
	t.Setenv("NEXTGEN_SERVER_PUBLIC_BASE", "https://api.example.com")
	_, server := startRole(t, map[string]string{"NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT": "false"})
	send := func(method, path string) *http.Response {
		req, err := http.NewRequestWithContext(t.Context(), method, server.URL+path, nil)
		require.NoError(t, err)
		resp, err := server.Client().Do(req)
		require.NoError(t, err)
		t.Cleanup(func() { _ = resp.Body.Close() })
		return resp
	}

	endpoint := "/api/v1/projects/proj_local_01KWH1P4MYS7F0N9WD3P2E4YM5/mcp"
	challenge := send(http.MethodPost, endpoint)
	assert.Equal(t, http.StatusUnauthorized, challenge.StatusCode, "the endpoint itself is served")
	assert.Equal(t, "Bearer", challenge.Header.Get("WWW-Authenticate"))
	assert.Equal(t, http.StatusNotFound, send(http.MethodGet, "/.well-known/oauth-protected-resource"+endpoint).StatusCode)
	assert.Equal(t, http.StatusNotFound, send(http.MethodGet, "/.well-known/oauth-authorization-server/oauth").StatusCode, "the issuer it would name")
}
