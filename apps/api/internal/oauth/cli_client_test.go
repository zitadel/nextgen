package oauth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// The CLI's client ID is a URL under the platform issuer, which keeps the
// public base's path, and the platform issuer serves the CLI's document
// there, so the ID reads back as what it names (ADR 095 §5).
func TestCLIClientDocumentIsServedAtItsClientID(t *testing.T) {
	t.Parallel()
	for base, want := range map[string]string{
		"https://api.example.com":       "https://api.example.com/oauth/cli-client.json",
		"https://example.com/zitadel/":  "https://example.com/zitadel/oauth/cli-client.json",
		"http://localhost:8080":         "http://localhost:8080/oauth/cli-client.json",
		"http://127.0.0.1:8080/zitadel": "http://127.0.0.1:8080/zitadel/oauth/cli-client.json",
	} {
		assert.Equal(t, want, CLIClientID(mustParseURL(t, base)), base)
	}

	mux := newMux(t, Config{PlatformEnabled: true})
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, "/oauth/cli-client.json", nil))
		require.Equal(t, http.StatusOK, rec.Code, method)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"), method)
		assert.Empty(t, rec.Header().Get("X-Test-Handler"), method)
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/oauth/cli-client.json", nil))
	var document map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &document))
	assert.Equal(t, "https://api.example.com/oauth/cli-client.json", document["client_id"])
	assert.Equal(t, "none", document["token_endpoint_auth_method"])

	// Read as any client's document is, it describes a public client that
	// is never first-party, so its sign-in always asks for consent.
	client, err := domain.ParseClientDocument("https://api.example.com/oauth/cli-client.json", rec.Body.Bytes())
	require.NoError(t, err)
	assert.True(t, client.IsPublic())
	assert.False(t, client.IsFirstParty)
	assert.Equal(t, domain.CLIClientName, client.Name)
	assert.Equal(t, []string{"http://127.0.0.1/callback"}, client.RedirectURIs)
	assert.Equal(t, []string{"authorization_code", "refresh_token"}, client.GrantTypes)
}

// A server without a platform project has no platform issuer, and no CLI
// document: the path is the OAuth server's, which knows no such endpoint.
func TestCLIClientDocumentNeedsThePlatform(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	newMux(t, Config{}).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/oauth/cli-client.json", nil))
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.NotContains(t, rec.Body.String(), "client_id")
}
