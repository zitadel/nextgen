//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "go.zitadel.com/zitadel/v5/api"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
)

// documentClient is a client nobody registered: a document on its vendor's
// host, a program on the person's device that listens on a loopback port,
// and no secret.
type documentClient struct {
	f        signInFixture
	clientID string
	// redirectURI is where the program listens: the document's loopback
	// URI, on the port that happened to be free.
	redirectURI string
	// verifier is the PKCE verifier of the sign-in under way.
	verifier string
}

func (c documentClient) challenge() string {
	sum := sha256.Sum256([]byte(c.verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// authorize sends the browser to the authorization endpoint, with change
// applied to the request; an empty value removes the parameter.
func (c documentClient) authorize(t *testing.T, change map[string]string) (*http.Response, []byte) {
	t.Helper()
	query := url.Values{
		"client_id":             {c.clientID},
		"redirect_uri":          {c.redirectURI},
		"response_type":         {"code"},
		"state":                 {"state-of-the-client"},
		"scope":                 {"offline_access"},
		"code_challenge":        {c.challenge()},
		"code_challenge_method": {"S256"},
	}
	for name, value := range change {
		if value == "" {
			query.Del(name)
			continue
		}
		query.Set(name, value)
	}
	return browser(t, http.MethodGet, "/oauth/"+c.f.project.ID+"/authorize?"+query.Encode(), nil)
}

// token posts form to the token endpoint with the client's ID, the DPoP proofs
// given, and nothing that authenticates it.
func (c documentClient) token(t *testing.T, form url.Values, proofs ...string) (*http.Response, map[string]any) {
	t.Helper()
	form.Set("client_id", c.clientID)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.EnsureTestServer(t).URL+"/oauth/"+c.f.project.ID+"/token", strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header["Dpop"] = proofs
	//egress:allow integration-test harness talking to the server under test
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	var body map[string]any
	require.NoError(t, json.Unmarshal(raw, &body), string(raw))
	return resp, body
}

// signIn runs a sign-in the authorization endpoint started, with change applied
// to the request, up to the question whether the client may, or to the way
// back when nothing is asked.
func (c *documentClient) signIn(t *testing.T, change map[string]string) requestPage {
	t.Helper()
	c.verifier = helpers.RandString(48)
	resp, raw := c.authorize(t, change)
	require.Equal(t, http.StatusFound, resp.StatusCode, string(raw))
	location, err := resp.Location()
	require.NoError(t, err)
	handle := location.Query().Get("auth_request")
	require.NotEmpty(t, handle, location.String())
	require.Len(t, resp.Cookies(), 1)
	return c.f.open(t, handle, resp.Cookies()[0]).signIn(t, c.f)
}

// consent runs a sign-in up to the question whether the client may.
func (c *documentClient) consent(t *testing.T) requestPage {
	t.Helper()
	asked := c.signIn(t, nil)
	asked.asksConsent(t)
	return asked
}

// allowed is the code the person let the client have, with scopes ticked, in
// the form that buys its token. The browser has its session.
func (c *documentClient) allowed(t *testing.T, asked requestPage, scopes []string) url.Values {
	t.Helper()
	done := asked.allow(t, scopes)
	c.f.exchange(t, done)
	return c.codeForm(t, done)
}

func (c *documentClient) codeForm(t *testing.T, done requestPage) url.Values {
	t.Helper()
	code := done.backTo(t, c.redirectURI).Get("code")
	require.NotEmpty(t, code)
	return url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {c.redirectURI}, "code_verifier": {c.verifier}}
}

// TestOAuthClientWithADocument is the sign-in of a client that presents the
// URL of its metadata document as its client ID (ADR 082 §9), over HTTP from
// end to end: the server reads the document, shows the person who vouches
// for the client's name and where the answer goes, and serves the client
// without a secret, with PKCE and rotating refresh tokens.
func TestOAuthClientWithADocument(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	harness.AdmitClientDocuments(t, f.project.ID)
	host := harness.EnsureClientDocumentHost(t)
	issuer := signInIssuerOrigin + "/oauth/" + f.project.ID
	publish := func(t *testing.T, document map[string]any) documentClient {
		t.Helper()
		return documentClient{
			f:           f,
			clientID:    host.Publish(t, "/"+helpers.RandString(10)+"/client-metadata.json", document),
			redirectURI: "http://127.0.0.1:51004/callback",
			verifier:    helpers.RandString(48),
		}
	}
	// A command-line client's document: loopback redirects without a port,
	// since it listens on whichever is free.
	document := func() map[string]any {
		return map[string]any{
			"client_name":                "Example Code",
			"redirect_uris":              []string{"http://localhost/callback", "http://127.0.0.1/callback"},
			"grant_types":                []string{"authorization_code", "refresh_token"},
			"token_endpoint_auth_method": "none",
		}
	}
	codeClient := func(t *testing.T) documentClient {
		t.Helper()
		return publish(t, document())
	}

	t.Run("the issuer says that it reads client documents", func(t *testing.T) {
		t.Parallel()
		resp, raw := browser(t, http.MethodGet, "/.well-known/oauth-authorization-server/oauth/"+f.project.ID, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var metadata map[string]any
		require.NoError(t, json.Unmarshal(raw, &metadata))
		assert.Equal(t, true, metadata["client_id_metadata_document_supported"])
		assert.Equal(t, true, metadata["authorization_response_iss_parameter_supported"])
		assert.Contains(t, metadata["token_endpoint_auth_methods_supported"], "none", "a client presents its document only when both are listed")
	})

	t.Run("the person allows it", func(t *testing.T) {
		t.Parallel()
		client := codeClient(t)
		asked := client.consent(t)
		assert.Equal(t, api.SignInRequester{
			ClientID: client.clientID,
			Name:     "Example Code",
			// Who vouches for the name, and where the answer goes.
			DocumentHost: api.NewOptString(host.Host()),
			RedirectHost: "127.0.0.1:51004",
			// Any program on the device could be the one asking.
			Loopback: api.NewOptBool(true),
		}, asked.RequestedBy.Value)
		require.Len(t, asked.Actions[0].Scopes, 1)
		assert.Equal(t, "offline_access", asked.Actions[0].Scopes[0].Name)

		// PKCE is what the client proves itself with: a code without its
		// verifier buys nothing, and is spent.
		resp, tokens := client.token(t, client.allowed(t, asked, nil))
		require.Equal(t, http.StatusOK, resp.StatusCode, tokens)
		access, ok := tokens["access_token"].(string)
		require.True(t, ok, tokens)
		payload, err := base64.RawURLEncoding.DecodeString(strings.Split(access, ".")[1])
		require.NoError(t, err)
		var claims struct {
			Subject  string `json:"sub"`
			ClientID string `json:"client_id"`
		}
		require.NoError(t, json.Unmarshal(payload, &claims))
		assert.Equal(t, f.userID, claims.Subject)
		assert.Equal(t, client.clientID, claims.ClientID)

		// Its refresh tokens rotate, and its client ID is all it sends.
		refreshToken := refreshTokenOf(t, tokens)
		resp, renewed := client.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}})
		require.Equal(t, http.StatusOK, resp.StatusCode, renewed)
		assert.NotEqual(t, refreshToken, refreshTokenOf(t, renewed))

		// A document that its host withdrew describes no client any more:
		// the grant is not renewed, and the client is told no more than that.
		path := strings.TrimPrefix(client.clientID, "https://"+host.Host())
		host.Withdraw(path)
		resp, body := client.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshTokenOf(t, renewed)}})
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode, body)
		assert.Equal(t, "invalid_client", body["error"])

		// Its host may have lost the document for a moment only: the grant
		// is renewed once it is back.
		require.Equal(t, client.clientID, host.Publish(t, path, document()))
		resp, body = client.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshTokenOf(t, renewed)}})
		require.Equal(t, http.StatusOK, resp.StatusCode, body)
	})

	// The person unticks staying connected: the allow names the scopes it
	// grants, the code is issued for those alone, and the token endpoint
	// answers with no refresh token and says what was granted.
	t.Run("the person grants less than the client asked for", func(t *testing.T) {
		t.Parallel()
		client := codeClient(t)
		asked := client.consent(t)
		require.Len(t, asked.Actions[0].Scopes, 1)
		assert.Equal(t, api.SignInScopeAccessOffline, asked.Actions[0].Scopes[0].Access)
		assert.True(t, asked.Actions[0].Scopes[0].Selected, "staying connected starts ticked")

		resp, tokens := client.token(t, client.allowed(t, asked, []string{}))
		require.Equal(t, http.StatusOK, resp.StatusCode, tokens)
		assert.NotEmpty(t, tokens["access_token"])
		assert.NotContains(t, tokens, "refresh_token", "the person did not grant offline_access")
		assert.NotContains(t, fmt.Sprint(tokens["scope"]), "offline_access")
	})

	t.Run("an allow that grants what nobody asked for is refused, and the page still asks", func(t *testing.T) {
		t.Parallel()
		client := codeClient(t)
		asked := client.consent(t)
		resp, body := asked.post(t, asked.verifyPath(asked.attempt), map[string]any{"consent": allowing([]string{"offline_access", "user.delete"})})
		require.Equal(t, http.StatusBadRequest, resp.StatusCode, string(body))
		assert.Equal(t, "sign_in.consent_scopes_invalid", errorCode(body))
		asked.next(t, map[string]any{}).asksConsent(t)
	})

	t.Run("a code without its verifier buys nothing", func(t *testing.T) {
		t.Parallel()
		client := codeClient(t)
		form := client.allowed(t, client.consent(t), nil)
		form.Del("code_verifier")
		resp, body := client.token(t, form)
		require.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
		assert.Equal(t, "invalid_grant", body["error"])
	})

	t.Run("a request without PKCE is refused, and the refusal names the issuer", func(t *testing.T) {
		t.Parallel()
		client := codeClient(t)
		resp, raw := client.authorize(t, map[string]string{"code_challenge": "", "code_challenge_method": ""})
		require.Equal(t, http.StatusFound, resp.StatusCode, string(raw))
		location, err := resp.Location()
		require.NoError(t, err)
		assert.Equal(t, client.redirectURI, location.Scheme+"://"+location.Host+location.Path)
		assert.Equal(t, "invalid_request", location.Query().Get("error"))
		assert.Equal(t, issuer, location.Query().Get("iss"))
	})

	t.Run("the answer goes nowhere the document does not list", func(t *testing.T) {
		t.Parallel()
		client := codeClient(t)
		for _, redirectURI := range []string{"https://evil.example.com/callback", "http://127.0.0.1:51004/other"} {
			resp, raw := client.authorize(t, map[string]string{"redirect_uri": redirectURI})
			assert.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))
			assert.Empty(t, resp.Header.Get("Location"))
		}
	})

	t.Run("a document that cannot be used is refused with the reason", func(t *testing.T) {
		t.Parallel()
		for name, tc := range map[string]struct {
			document map[string]any
			withdraw bool
			want     string
		}{
			"nothing at the URL": {document: map[string]any{"redirect_uris": []string{"http://127.0.0.1/callback"}}, withdraw: true, want: "the document's host answered 404, not 200"},
			// The server reads no key of a client yet.
			"a client that authenticates with a key": {
				document: map[string]any{"redirect_uris": []string{"https://client.example.com/callback"}, "token_endpoint_auth_method": "private_key_jwt"},
				want:     "token_endpoint_auth_method is not supported: the server serves none",
			},
			"no redirect URI the server returns to": {
				document: map[string]any{"redirect_uris": []string{"example-ide://callback"}},
				want:     "redirect_uris lists no https URL and no http URL on a loopback host",
			},
		} {
			client := publish(t, tc.document)
			if tc.withdraw {
				host.Withdraw(strings.TrimPrefix(client.clientID, "https://"+host.Host()))
			}
			resp, raw := client.authorize(t, nil)
			require.Equal(t, http.StatusBadRequest, resp.StatusCode, "%s: %s", name, raw)
			assert.Empty(t, resp.Header.Get("Location"), name)
			var body map[string]any
			require.NoError(t, json.Unmarshal(raw, &body), "%s: %s", name, raw)
			assert.Equal(t, "invalid_client", body["error"], name)
			assert.Equal(t, "client metadata document: "+tc.want, body["error_description"], name)
		}
	})

	t.Run("an issuer that does not admit documents has no such client", func(t *testing.T) {
		t.Parallel()
		other := newSignInFixture(t)
		client := codeClient(t)
		client.f = other

		resp, raw := client.authorize(t, nil)
		require.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))
		var body map[string]any
		require.NoError(t, json.Unmarshal(raw, &body), string(raw))
		assert.Equal(t, "unknown client", body["error_description"])

		resp, raw = browser(t, http.MethodGet, "/.well-known/oauth-authorization-server/oauth/"+other.project.ID, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var metadata map[string]any
		require.NoError(t, json.Unmarshal(raw, &metadata))
		assert.NotContains(t, metadata, "client_id_metadata_document_supported")
	})
}
