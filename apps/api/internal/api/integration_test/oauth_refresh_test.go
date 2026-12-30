//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// refreshRun is a client's backend and a browser, over HTTP: the browser
// asks the authorization endpoint for a grant, the person signs in and
// consents, and the backend talks to the token endpoint.
type refreshRun struct {
	f        signInFixture
	clientID string
	// hosted serves the project's custom domain hostname, where the browser
	// and the backend then are. Nil, the browser is on the project's own
	// origin and the backend at the server's address.
	hosted   http.Handler
	hostname string
}

// endpoint is the path of the issuer's endpoint name.
func (r refreshRun) endpoint(name string) string {
	if r.hosted != nil {
		return "/oauth/" + name
	}
	return "/oauth/" + r.f.project.ID + "/" + name
}

func (r refreshRun) browse(t *testing.T, method, path string, body []byte, cookies ...*http.Cookie) (*http.Response, []byte) {
	t.Helper()
	if r.hosted == nil {
		return browser(t, method, path, body, cookies...)
	}
	resp := onHostname(r.hosted, r.hostname, method, path, string(body), cookies...)
	return resp, readAll(t, resp)
}

// post sends form to an endpoint as the client's backend, with the DPoP
// proofs given. The answer's body is nil when it is empty.
func (r refreshRun) post(t *testing.T, endpoint string, form url.Values, proofs ...string) (*http.Response, map[string]any) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, harness.EnsureTestServer(t).URL+r.endpoint(endpoint), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(r.clientID), url.QueryEscape(r.f.secrets[r.clientID]))
	req.Header["Dpop"] = proofs
	var resp *http.Response
	if r.hosted != nil {
		req.Host = r.hostname
		req.Header.Set("X-Forwarded-Proto", "https")
		w := httptest.NewRecorder()
		r.hosted.ServeHTTP(w, req)
		resp = w.Result()
	} else {
		req.RequestURI = "" // a client may not set it
		var err error
		//egress:allow integration-test harness talking to the server under test
		resp, err = http.DefaultClient.Do(req)
		require.NoError(t, err)
	}
	defer resp.Body.Close()
	var body map[string]any
	if raw := readAll(t, resp); len(raw) > 0 {
		require.NoError(t, json.Unmarshal(raw, &body), string(raw))
	}
	return resp, body
}

// tokenRequest posts form to the token endpoint.
func (r refreshRun) tokenRequest(t *testing.T, form url.Values, proofs ...string) (*http.Response, map[string]any) {
	t.Helper()
	return r.post(t, "token", form, proofs...)
}

// refresh presents a refresh token.
func (r refreshRun) refresh(t *testing.T, refreshToken string, proofs ...string) (*http.Response, map[string]any) {
	t.Helper()
	return r.tokenRequest(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}}, proofs...)
}

// grant runs the authorization code flow for scope, with the person
// accepting the consent, and returns the token endpoint's answer to the
// code, with the scopes the consent screen showed. It asks with
// prompt=consent, so the step shows in every run, which a consent an
// earlier run remembered would skip.
func (r refreshRun) grant(t *testing.T, scope string) (tokens map[string]any, consented []string) {
	t.Helper()
	query := url.Values{
		"client_id":     {r.clientID},
		"redirect_uri":  {redirectOf(r.clientID)},
		"response_type": {"code"},
		"state":         {"state-of-the-client"},
		"prompt":        {"consent"},
	}
	if scope != "" {
		query.Set("scope", scope)
	}
	resp, raw := r.browse(t, http.MethodGet, r.endpoint("authorize")+"?"+query.Encode(), nil)
	require.Equal(t, http.StatusFound, resp.StatusCode, string(raw))
	location, err := resp.Location()
	require.NoError(t, err)
	handle := location.Query().Get("auth_request")
	require.NotEmpty(t, handle, location.String())
	require.Len(t, resp.Cookies(), 1)

	step := func(path string, body map[string]any, cookie *http.Cookie) (flowAnswer, *http.Cookie) {
		t.Helper()
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		resp, answered := r.browse(t, http.MethodPost, "/api/v1/projects/"+r.f.project.ID+path, raw, cookie)
		require.Contains(t, []int{http.StatusOK, http.StatusCreated}, resp.StatusCode, string(answered))
		var answer flowAnswer
		require.NoError(t, json.Unmarshal(answered, &answer))
		if answer.Step.Complete != "" {
			return answer, nil
		}
		return answer, flowCookieFrom(t, resp)
	}
	flow, cookie := step("/flows", map[string]any{"purpose": "login", "auth_request_id": handle}, resp.Cookies()[0])
	submit := "/flows/" + flow.ID + "/submit"
	flow, cookie = step(submit, map[string]any{"action": "submit", "fields": map[string]string{"email": r.f.email}}, cookie)
	flow, cookie = step(submit, map[string]any{"action": "submit", "fields": map[string]string{"x-auth-methods#password": r.f.password}}, cookie)
	require.Equal(t, "consent", flow.Step.Name)
	require.NotNil(t, flow.Step.Consent)
	for _, scope := range flow.Step.Consent.Scopes {
		consented = append(consented, scope.Name)
	}
	done, _ := step(submit, map[string]any{"action": "accept"}, cookie)
	require.Equal(t, "redirect", done.Step.Complete)
	r.f.exchange(t, signedIn{flowAnswer: done})
	answer, err := url.Parse(done.RedirectURI)
	require.NoError(t, err)
	code := answer.Query().Get("code")
	require.NotEmpty(t, code)

	exchanged, tokens := r.tokenRequest(t, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectOf(r.clientID)}})
	require.Equal(t, http.StatusOK, exchanged.StatusCode, tokens)
	return tokens, consented
}

func refreshTokenOf(t *testing.T, tokens map[string]any) string {
	t.Helper()
	token, ok := tokens["refresh_token"].(string)
	require.True(t, ok, "no refresh token in %v", tokens)
	require.NotEmpty(t, token)
	return token
}

func requireInvalidGrant(t *testing.T, resp *http.Response, body map[string]any) {
	t.Helper()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
	assert.Equal(t, "invalid_grant", body["error"])
	assert.Equal(t, "the refresh token is invalid, expired or already used", body["error_description"], "whatever ended the grant, the client learns one thing")
}

// TestOAuthRefreshKeepsAGrantAlive is the refresh token grant as a client
// runs it, over HTTP: a request that asks for offline_access shows it on the
// consent screen and is answered with a refresh token, which buys a new
// access token and its own replacement, time after time, until the grant
// ends (ADR 037, ADR 082 §2 and §9).
func TestOAuthRefreshKeepsAGrantAlive(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	keeper := refreshRun{f: f, clientID: signInKeeperClient}
	refreshes := service.NewRefreshService(harness.EnsureServiceDB(t), harness.EnsureKeyService(t))
	opened := func(t *testing.T, refreshToken string) *domain.RefreshToken {
		t.Helper()
		token, err := refreshes.Open(t.Context(), f.project.ID, refreshToken)
		require.NoError(t, err)
		return token
	}

	t.Run("a refresh token is rotated on every use", func(t *testing.T) {
		t.Parallel()
		tokens, consented := keeper.grant(t, "offline_access")
		assert.Equal(t, []string{"offline_access"}, consented, "the person sees that the client asks to stay connected")
		assert.Equal(t, "offline_access", tokens["scope"])
		first := refreshTokenOf(t, tokens)

		resp, renewed := keeper.refresh(t, first)
		require.Equal(t, http.StatusOK, resp.StatusCode, renewed)
		assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
		assert.Equal(t, "Bearer", renewed["token_type"])
		assert.Equal(t, "offline_access", renewed["scope"])
		second := refreshTokenOf(t, renewed)
		assert.NotEqual(t, first, second)
		access, ok := renewed["access_token"].(string)
		require.True(t, ok, renewed)
		assert.NotEqual(t, tokens["access_token"], access)
		payload, err := base64.RawURLEncoding.DecodeString(strings.Split(access, ".")[1])
		require.NoError(t, err)
		var claims struct {
			Issuer   string   `json:"iss"`
			Subject  string   `json:"sub"`
			Audience []string `json:"aud"`
			ClientID string   `json:"client_id"`
			Scope    string   `json:"scope"`
		}
		require.NoError(t, json.Unmarshal(payload, &claims))
		assert.Equal(t, signInIssuerOrigin+"/oauth/"+f.project.ID, claims.Issuer, "a refresh keeps the issuer of its grant")
		assert.Equal(t, f.userID, claims.Subject)
		assert.Equal(t, []string{signInKeeperClient}, claims.Audience)
		assert.Equal(t, signInKeeperClient, claims.ClientID)
		assert.Empty(t, claims.Scope, "offline_access is no scope of an access token")

		// The response to the first refresh was lost, or another process of
		// the client refreshed at the same moment: the token that was just
		// replaced gets the current one again, and nothing is rotated.
		resp, repeated := keeper.refresh(t, first)
		require.Equal(t, http.StatusOK, resp.StatusCode, repeated)
		assert.Equal(t, opened(t, second).TokenID, opened(t, refreshTokenOf(t, repeated)).TokenID, "both callers hold the grant's one current token")

		resp, renewed = keeper.refresh(t, second)
		require.Equal(t, http.StatusOK, resp.StatusCode, renewed)
		third := refreshTokenOf(t, renewed)

		// The first token was replaced two rotations ago. Whoever presents
		// it now holds a copy they should not have, so the grant ends for
		// everyone who holds a token of it.
		resp, body := keeper.refresh(t, first)
		requireInvalidGrant(t, resp, body)
		resp, body = keeper.refresh(t, third)
		requireInvalidGrant(t, resp, body)
	})

	t.Run("a token replaced longer ago than a moment ends the grant", func(t *testing.T) {
		t.Parallel()
		tokens, _ := keeper.grant(t, "offline_access")
		first := refreshTokenOf(t, tokens)
		resp, renewed := keeper.refresh(t, first)
		require.Equal(t, http.StatusOK, resp.StatusCode, renewed)
		second := opened(t, refreshTokenOf(t, renewed))

		// The rotation happened two minutes ago, as far as the grant knows.
		stmts := harness.EnsureServiceDB(t).Statements()
		grant, err := stmts.GetRefreshGrant(t.Context(), f.project.ID, second.GrantID)
		require.NoError(t, err)
		_, err = stmts.DeleteRefreshGrant(t.Context(), f.project.ID, grant.ID)
		require.NoError(t, err)
		aged := &domain.RefreshGrant{ProjectID: grant.ProjectID, ID: grant.ID, TokenID: grant.PreviousTokenID, ClientID: grant.ClientID, UserID: grant.UserID, SessionID: grant.SessionID, ExpiresAt: grant.ExpiresAt}
		require.NoError(t, stmts.CreateRefreshGrant(t.Context(), aged))
		require.NoError(t, stmts.RotateRefreshGrant(t.Context(), grant.ProjectID, grant.ID, grant.PreviousTokenID, grant.TokenID, "",
			time.Now().Add(-2*domain.RefreshTokenReuseGrace), grant.ExpiresAt))

		resp, body := keeper.refresh(t, first)
		requireInvalidGrant(t, resp, body)
		_, err = stmts.GetRefreshGrant(t.Context(), f.project.ID, grant.ID)
		assert.Error(t, err, "the grant is gone")
	})

	t.Run("the grant outlives the session it was given in", func(t *testing.T) {
		t.Parallel()
		tokens, _ := keeper.grant(t, "offline_access")
		refreshToken := refreshTokenOf(t, tokens)
		grant := opened(t, refreshToken)

		// The person signs out: an agent they connected keeps working
		// (ADR 082, amendment of 2026-12-03).
		require.NoError(t, harness.EnsureSessionService(t).Delete(t.Context(), service.DeleteSessionInput{ProjectID: f.project.ID, SessionID: grant.SessionID}))

		resp, renewed := keeper.refresh(t, refreshToken)
		require.Equal(t, http.StatusOK, resp.StatusCode, renewed)
		next := opened(t, refreshTokenOf(t, renewed))
		assert.Equal(t, grant.GrantID, next.GrantID)
		assert.Equal(t, grant.SessionID, next.SessionID, "the grant still names where the person consented")
	})

	t.Run("a refresh token is the client's it was issued to", func(t *testing.T) {
		t.Parallel()
		tokens, _ := keeper.grant(t, "offline_access")
		refreshToken := refreshTokenOf(t, tokens)

		// The token without the client's secret.
		wrong := url.QueryEscape(f.secrets[signInKeeperClient]) + "x"
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.EnsureTestServer(t).URL+"/oauth/"+f.project.ID+"/token",
			strings.NewReader(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}}.Encode()))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetBasicAuth(signInKeeperClient, wrong)
		//egress:allow integration-test harness talking to the server under test
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, "a refresh token alone buys nothing from a confidential client's grant")

		// A client whose document does not list the grant may not use it.
		partner := refreshRun{f: f, clientID: signInPartnerClient}
		refused, body := partner.refresh(t, refreshToken)
		require.Equal(t, http.StatusBadRequest, refused.StatusCode, body)
		assert.Equal(t, "unauthorized_client", body["error"])

		// Neither attempt touched the grant.
		ok, renewed := keeper.refresh(t, refreshToken)
		require.Equal(t, http.StatusOK, ok.StatusCode, renewed)
	})

	t.Run("no refresh token without offline_access, or for a client that may not refresh", func(t *testing.T) {
		t.Parallel()
		tokens, consented := keeper.grant(t, "")
		assert.Empty(t, consented)
		assert.NotContains(t, tokens, "refresh_token")
		assert.NotContains(t, tokens, "scope")

		partner := refreshRun{f: f, clientID: signInPartnerClient}
		tokens, consented = partner.grant(t, "offline_access")
		assert.Empty(t, consented, "the person is not asked for what the client cannot get")
		assert.NotContains(t, tokens, "refresh_token")
	})

	t.Run("a refresh token opens no door but the token endpoint's", func(t *testing.T) {
		t.Parallel()
		tokens, _ := keeper.grant(t, "offline_access")
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, harness.APIBaseURL(t)+"/projects/"+f.project.ID, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+refreshTokenOf(t, tokens))
		//egress:allow integration-test harness talking to the server under test
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("text that is no refresh token", func(t *testing.T) {
		t.Parallel()
		for _, text := range []string{"not-a-token", "a.b.c.d.e", strings.Repeat("x", 4096)} {
			resp, body := keeper.refresh(t, text)
			requireInvalidGrant(t, resp, body)
		}
	})
}
