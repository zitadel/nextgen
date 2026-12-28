//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/dpop/dpoptest"
)

// TestOAuthTokensBoundToAKey runs the grants of a client that proves a key
// with DPoP (RFC 9449), over HTTP and against a database: what it gets works
// with that key alone (ADR 082, amendment of 2026-12-22).
func TestOAuthTokensBoundToAKey(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	harness.AdmitClientDocuments(t, f.project.ID)
	// The endpoint as the metadata names it, on the server's public base.
	endpoint := helpers.ConsoleOrigin + "/oauth/" + f.project.ID + "/token"
	proof := func(t *testing.T, key dpoptest.Key) string {
		return key.Proof(t, http.MethodPost, endpoint, "")
	}
	requireBound := func(t *testing.T, key dpoptest.Key, resp *http.Response, tokens map[string]any) {
		t.Helper()
		require.Equal(t, http.StatusOK, resp.StatusCode, tokens)
		assert.Equal(t, "DPoP", tokens["token_type"])
		assert.Equal(t, map[string]any{"jkt": key.Thumbprint}, accessTokenClaimsOf(t, tokens["access_token"].(string))["cnf"])
	}

	// publicClient is a new public client with a code to redeem.
	publicClient := func(t *testing.T) (documentClient, url.Values) {
		t.Helper()
		client := documentClient{
			f: f,
			clientID: harness.EnsureClientDocumentHost(t).Publish(t, "/"+helpers.RandString(10)+"/client-metadata.json", map[string]any{
				"client_name":                "Example Code",
				"redirect_uris":              []string{"http://127.0.0.1/callback"},
				"grant_types":                []string{"authorization_code", "refresh_token"},
				"token_endpoint_auth_method": "none",
			}),
			redirectURI: "http://127.0.0.1:51004/callback",
			verifier:    helpers.RandString(48),
		}
		asked, cookie := client.consent(t)
		done, _ := client.step(t, "/flows/"+asked.ID+"/submit", map[string]any{"action": "accept"}, cookie)
		answer, err := url.Parse(done.RedirectURI)
		require.NoError(t, err)
		f.exchange(t, signedIn{flowAnswer: done})
		code := url.Values{"grant_type": {"authorization_code"}, "code": {answer.Query().Get("code")}, "redirect_uri": {client.redirectURI}, "code_verifier": {client.verifier}}
		return client, code
	}
	refresh := func(t *testing.T, client documentClient, refreshToken string, proofs ...string) (*http.Response, map[string]any) {
		t.Helper()
		return client.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}}, proofs...)
	}

	t.Run("a public client's tokens stay with its key", func(t *testing.T) {
		t.Parallel()
		client, code := publicClient(t)
		key, thief := dpoptest.NewKey(t), dpoptest.NewKey(t)

		// A broken proof buys nothing and spends nothing: the same code is
		// redeemed with a good one.
		resp, body := client.token(t, code, key.Proof(t, http.MethodPost, endpoint+"/other", ""))
		require.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
		assert.Equal(t, "invalid_dpop_proof", body["error"])
		first := proof(t, key)
		resp, tokens := client.token(t, code, first)
		requireBound(t, key, resp, tokens)

		refreshToken := refreshTokenOf(t, tokens)
		resp, body = refresh(t, client, refreshToken, first)
		require.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
		assert.Equal(t, "invalid_dpop_proof", body["error"], "a proof is used once")

		// Whoever copied the refresh token cannot use it, nor end the grant
		// of the client that holds the key.
		for name, proofs := range map[string][]string{"no key": nil, "another key": {proof(t, thief)}} {
			resp, body = refresh(t, client, refreshToken, proofs...)
			require.Equal(t, http.StatusBadRequest, resp.StatusCode, "%s: %v", name, body)
			assert.Equal(t, "invalid_grant", body["error"], name)
		}

		resp, renewed := refresh(t, client, refreshToken, proof(t, key))
		requireBound(t, key, resp, renewed)
		resp, body = refresh(t, client, refreshTokenOf(t, renewed), proof(t, thief))
		require.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
		assert.Equal(t, "invalid_grant", body["error"], "the next refresh token is bound too")
		resp, renewed = refresh(t, client, refreshTokenOf(t, renewed), proof(t, key))
		requireBound(t, key, resp, renewed)
	})

	// The token a rotation replaced is answered once more for a moment. One
	// from before the client proved its key must not be a way around it.
	t.Run("a client that starts to prove its key leaves no unbound token behind", func(t *testing.T) {
		t.Parallel()
		client, code := publicClient(t)
		resp, tokens := client.token(t, code)
		require.Equal(t, http.StatusOK, resp.StatusCode, tokens)
		assert.Equal(t, "Bearer", tokens["token_type"])
		unbound, key := refreshTokenOf(t, tokens), dpoptest.NewKey(t)
		resp, renewed := refresh(t, client, unbound, proof(t, key))
		requireBound(t, key, resp, renewed)

		for name, proofs := range map[string][]string{"no key": nil, "another key": {proof(t, dpoptest.NewKey(t))}} {
			resp, body := refresh(t, client, unbound, proofs...)
			require.Equal(t, http.StatusBadRequest, resp.StatusCode, "%s: %v", name, body)
			assert.Equal(t, "invalid_grant", body["error"], name)
		}

		resp, again := refresh(t, client, unbound, proof(t, key))
		requireBound(t, key, resp, again)
		resp, renewed = refresh(t, client, refreshTokenOf(t, renewed), proof(t, key))
		requireBound(t, key, resp, renewed)
	})

	t.Run("a confidential client may change its key", func(t *testing.T) {
		t.Parallel()
		keeper := refreshRun{f: f, clientID: signInKeeperClient}
		tokens, _ := keeper.grant(t, "offline_access")
		for range 2 {
			key := dpoptest.NewKey(t)
			resp, renewed := keeper.refresh(t, refreshTokenOf(t, tokens), proof(t, key))
			requireBound(t, key, resp, renewed)
			tokens = renewed
		}
		resp, renewed := keeper.refresh(t, refreshTokenOf(t, tokens))
		require.Equal(t, http.StatusOK, resp.StatusCode, renewed)
		assert.Equal(t, "Bearer", renewed["token_type"], "its secret is what its refresh token is safe with")
		assert.NotContains(t, accessTokenClaimsOf(t, renewed["access_token"].(string)), "cnf")
	})
}
