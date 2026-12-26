//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	api "go.zitadel.com/zitadel/v5/api"

	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
)

// TestSSOCallback drives the route a provider returns the browser to, mounted
// on the harness server, against a fake provider on a local listener.
func TestSSOCallback(t *testing.T) {
	t.Parallel()
	left := func(t *testing.T) (*providerApp, api.AttemptID, providerTrip) {
		t.Helper()
		app := newProviderApp(t, api.UserCreateConfig{Open: api.NewOptBool(true)}, nil)
		app.provider.claims = map[string]any{"email": "ada@example.com", "email_verified": true}
		attempt := app.start(t, everyAction).AttemptID.Value
		return app, attempt, app.leave(t, attempt)
	}

	t.Run("a state is good for one answer", func(t *testing.T) {
		t.Parallel()
		app, attempt, trip := left(t)
		app.comeBack(t, trip, "code=the-code")
		replay := ssoCallback(t, trip.path, trip.query("code=the-code"), trip.cookie)
		assert.Equal(t, http.StatusBadRequest, replay.StatusCode)
		assert.Equal(t, 1, app.provider.tokenCalls, "the provider is not asked again")
		app.done(t, app.verify(t, attempt, ""))
	})

	// A scaffolded app's SDK middleware forwards the callback without the
	// /__nextgen prefix.
	t.Run("on the path a proxy stripped", func(t *testing.T) {
		t.Parallel()
		app, attempt, trip := left(t)
		stripped := strings.TrimPrefix(trip.path, "/__nextgen")
		require.NotEqual(t, trip.path, stripped)
		trip.path = stripped
		app.comeBack(t, trip, "code=the-code")
		app.done(t, app.verify(t, attempt, ""))
	})

	// The mix-up attack (RFC 9700 §4.4): a malicious provider sends the browser
	// on to an honest one, which returns to its own connection's callback with
	// the state the malicious connection pinned.
	t.Run("on another connection's path", func(t *testing.T) {
		t.Parallel()
		app, attempt, trip := left(t)
		trip.path = internalapi.IDPCallbackPath("other")
		app.comeBack(t, trip, "code=the-code")
		assert.Zero(t, app.provider.tokenCalls, "the code must not reach the pinned connection's token endpoint")
		app.refused(t, app.verify(t, attempt, ""), "sign_in.provider_failed")
		assert.Empty(t, app.users(t, "ada@example.com"))
	})

	// RFC 9207: a provider registered with a wildcard redirect URI can answer on
	// the pinned connection's own path, so the path check passes.
	t.Run("from another issuer", func(t *testing.T) {
		t.Parallel()
		app, attempt, trip := left(t)
		app.comeBack(t, trip, "code=the-code&iss="+url.QueryEscape("https://evil.example.test"))
		assert.Zero(t, app.provider.tokenCalls, "a foreign iss must not reach the token endpoint")
		app.refused(t, app.verify(t, attempt, ""), "sign_in.provider_failed")

		app.comeBack(t, app.leave(t, attempt), "code=the-code&iss="+url.QueryEscape(app.provider.srv.URL))
		app.done(t, app.verify(t, attempt, ""))
	})

	// The callback all connections shared before each got its own is not served,
	// so the state stays usable on the connection's own route.
	t.Run("on the path all connections once shared", func(t *testing.T) {
		t.Parallel()
		app, attempt, trip := left(t)
		// Not the code the provider accepts: the API's catch-all does not redact
		// the query, and the leak test scans the shared server log for it.
		for _, path := range []string{"/__nextgen/idp/callback", "/idp/callback"} {
			res := ssoCallback(t, path, trip.query("code=code-on-the-shared-path"), trip.cookie)
			assert.NotEqual(t, http.StatusSeeOther, res.StatusCode, path)
		}
		assert.Zero(t, app.provider.tokenCalls)
		app.comeBack(t, trip, "code=the-code")
		app.done(t, app.verify(t, attempt, ""))
	})

	t.Run("a second trip replaces the first", func(t *testing.T) {
		t.Parallel()
		app, attempt, first := left(t)
		second := app.leave(t, attempt)
		stale := ssoCallback(t, first.path, first.query("code=the-code"), first.cookie)
		assert.Equal(t, http.StatusBadRequest, stale.StatusCode)
		assert.Zero(t, app.provider.tokenCalls)
		app.comeBack(t, second, "code=the-code")
		app.done(t, app.verify(t, attempt, ""))
	})

	// None of them confirms what exists.
	t.Run("every invalid state answers the same page", func(t *testing.T) {
		t.Parallel()
		app, _, trip := left(t)
		app.comeBack(t, trip, "error=access_denied")
		_, nonce, _ := strings.Cut(trip.state, ".")
		var pages []string
		for name, state := range map[string]string{
			"no project prefix": "no-separator",
			"unknown state":     app.project.ID + ".unknown",
			"consumed state":    trip.state,
			"foreign project":   "proj_other." + nonce,
		} {
			res := ssoCallback(t, trip.path, "state="+url.QueryEscape(state)+"&code=the-code", trip.cookie)
			body, err := io.ReadAll(res.Body)
			require.NoError(t, err)
			assert.Equal(t, http.StatusBadRequest, res.StatusCode, name)
			pages = append(pages, string(body))
		}
		for _, page := range pages[1:] {
			assert.Equal(t, pages[0], page, "every invalid state answers the same bytes")
		}
	})

	// The provider returns the browser without the sign-in's cookie, so the
	// event takes its chain from the attempt.
	t.Run("its event is one of the sign-in's", func(t *testing.T) {
		t.Parallel()
		app, attempt, trip := left(t)
		app.comeBack(t, trip, "code=the-code")
		res := app.verify(t, attempt, "")
		app.done(t, res)
		session := res.(*api.SignInResponse).Session.Value
		assert.Contains(t, chainOf(t, app.project.ID, string(session.SessionID)), domain.EventTypeAuthSSOExchangeSucceeded)
	})

	// The secret leaves the server only toward the token endpoint, and neither
	// it nor the single-use request values reach the log.
	t.Run("no secret in an answer, the database or the log", func(t *testing.T) {
		t.Parallel()
		app, attempt, trip := left(t)
		res := ssoCallback(t, trip.path, trip.query("code=the-code"), trip.cookie)
		body, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		require.Equal(t, http.StatusSeeOther, res.StatusCode)
		require.Equal(t, 1, app.provider.tokenCalls, "the secret reached the token endpoint")
		assert.NotContains(t, string(body), ssoTestClientSecret)
		assert.NotContains(t, fmt.Sprint(res.Header), ssoTestClientSecret)

		stored, err := harness.EnsureServiceDB(t).Statements().GetAuthAttemptByID(t.Context(), app.project.ID, string(attempt))
		require.NoError(t, err)
		check, ok := stored.SSOCallback()
		require.True(t, ok)
		parked, err := json.Marshal(check)
		require.NoError(t, err)
		assert.NotContains(t, string(parked), ssoTestClientSecret)
		assert.NotContains(t, string(parked), "the-access-token", "provider tokens are not stored")

		logged := harness.ServerLog()
		// Without the callback's own line an empty log would pass the scans
		// below.
		assert.Contains(t, logged, trip.path)
		assert.NotContains(t, logged, ssoTestClientSecret, "the client secret must never be logged")
		assert.NotContains(t, logged, trip.state, "the single-use state must never be logged")
		assert.NotContains(t, logged, "the-code", "the authorization code must never be logged")
	})
}

// ssoTestClientSecret is a canary: it exists to be searched for. It must reach
// the fake provider's token endpoint and nothing else — not the browser, not
// the server log.
const ssoTestClientSecret = "canary-7f3a1b-secret"

// ssoProviderStub answers the two provider endpoints the exchange needs. The
// fields the authorize redirect pins are filled by the test between the redirect
// and the callback.
type ssoProviderStub struct {
	srv *httptest.Server
	key *rsa.PrivateKey

	subject string
	// claims are what userinfo says beside the subject, and down makes the
	// token endpoint fail.
	claims map[string]any
	down   bool
	// signedInAt is the auth_time the provider sends, zero for one that sends
	// none. A provider that asksAgain takes max_age=0 for a new sign-in there.
	signedInAt time.Time
	asksAgain  bool

	maxAge      string
	nonce       string
	challenge   string
	redirectURI string
	tokenCalls  int
}

func newSSOProviderStub(t *testing.T) *ssoProviderStub {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	stub := &ssoProviderStub{key: key, subject: "sub-1", claims: map[string]any{"email": "alice@example.com"}}
	stub.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/keys":
			_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
				{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"},
			}})
		case "/token":
			stub.tokenCalls++
			if stub.down {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			user, pass, ok := r.BasicAuth()
			assert.True(t, ok, "the exchange must authenticate")
			assert.Equal(t, "client-1", user)
			assert.Equal(t, ssoTestClientSecret, pass, "the secret must come from the project variable")
			require.NoError(t, r.ParseForm())
			assert.Equal(t, "the-code", r.PostForm.Get("code"))
			assert.Equal(t, stub.redirectURI, r.PostForm.Get("redirect_uri"), "the exchange repeats the pinned redirect_uri")
			assert.Equal(t, stub.challenge, oidc.NewSHACodeChallenge(r.PostForm.Get("code_verifier")),
				"the verifier must be the one the challenge was derived from")

			now := time.Now()
			said := map[string]any{
				"iss": stub.srv.URL, "aud": "client-1", "sub": stub.subject,
				"exp": now.Add(time.Hour).Unix(), "iat": now.Unix(), "nonce": stub.nonce,
			}
			if stub.asksAgain && stub.maxAge == "0" {
				stub.signedInAt = now
			}
			if !stub.signedInAt.IsZero() {
				said["auth_time"] = stub.signedInAt.Unix()
			}
			payload, err := json.Marshal(said)
			require.NoError(t, err)
			signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "k1"))
			require.NoError(t, err)
			jws, err := signer.Sign(payload)
			require.NoError(t, err)
			token, err := jws.CompactSerialize()
			require.NoError(t, err)
			_, _ = fmt.Fprintf(w, `{"access_token":"the-access-token","token_type":"bearer","id_token":%q}`, token)
		case "/userinfo":
			assert.Contains(t, r.Header.Get("Authorization"), "the-access-token", "userinfo is read with the exchanged token")
			said := map[string]any{"sub": stub.subject}
			maps.Copy(said, stub.claims)
			_ = json.NewEncoder(w).Encode(said)
		default:
			t.Errorf("unexpected provider request %s %s", r.Method, r.URL.Path)
		}
	}))
	t.Cleanup(stub.srv.Close)
	return stub
}

// connection is the stub's connection document: static endpoints, both client
// values resolved from project variables.
func (s *ssoProviderStub) connection() api.Connection {
	conn := helpers.OIDCConnection("google")
	oidcConn := conn.Oidc.Value
	oidcConn.Issuer = s.srv.URL
	oidcConn.ClientID = "${{ GOOGLE_CLIENT_ID }}"
	oidcConn.ClientSecret = "${{ GOOGLE_SECRET }}"
	oidcConn.AuthorizationEndpoint = api.NewOptString(s.srv.URL + "/authorize")
	oidcConn.TokenEndpoint = api.NewOptString(s.srv.URL + "/token")
	oidcConn.UserinfoEndpoint = api.NewOptString(s.srv.URL + "/userinfo")
	oidcConn.JwksURI = api.NewOptString(s.srv.URL + "/keys")
	conn.Oidc = api.NewOptConnectionOidc(oidcConn)
	return conn
}

// pin holds the exchange to the values of this redirect.
func (s *ssoProviderStub) pin(authorize url.URL) {
	query := authorize.Query()
	s.maxAge = query.Get("max_age")
	s.nonce = query.Get("nonce")
	s.challenge = query.Get("code_challenge")
	s.redirectURI = query.Get("redirect_uri")
}

// ssoCallback performs the provider's redirect against the harness server: a GET
// on path with the given query and cookies, redirects not followed.
func ssoCallback(t *testing.T, path, query string, cookies ...*http.Cookie) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		harness.EnsureTestServer(t).URL+path+"?"+query, nil)
	require.NoError(t, err)
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}
