//go:build postgres_integration || spanner_integration || sqlite_integration

package integration_test

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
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
	// sessionTTL is how long the session the person signs in to lives, the
	// server's default when 0.
	sessionTTL time.Duration
}

// tokenRequest posts form to the project's token endpoint as the client.
func (r refreshRun) tokenRequest(t *testing.T, form url.Values) (*http.Response, map[string]any) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.EnsureTestServer(t).URL+"/oauth/"+r.f.project.ID+"/token", strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(r.clientID), url.QueryEscape(r.f.secrets[r.clientID]))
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

// refresh presents a refresh token.
func (r refreshRun) refresh(t *testing.T, refreshToken string) (*http.Response, map[string]any) {
	t.Helper()
	return r.tokenRequest(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}})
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
	resp, raw := browser(t, http.MethodGet, "/oauth/"+r.f.project.ID+"/authorize?"+query.Encode(), nil)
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
		resp, answered := browser(t, http.MethodPost, "/api/v1"+path, raw, cookie)
		require.Contains(t, []int{http.StatusOK, http.StatusCreated}, resp.StatusCode, string(answered))
		var answer flowAnswer
		require.NoError(t, json.Unmarshal(answered, &answer))
		if answer.Step.Complete != "" {
			return answer, nil
		}
		return answer, flowCookieFrom(t, resp)
	}
	flow, cookie := step("/flows", map[string]any{"project_id": r.f.project.ID, "purpose": "login", "auth_request_id": handle}, resp.Cookies()[0])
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
	r.f.exchangeFor(t, signedIn{flowAnswer: done}, r.sessionTTL)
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
		require.NoError(t, stmts.DeleteRefreshGrant(t.Context(), f.project.ID, grant.ID))
		aged := &domain.RefreshGrant{ProjectID: grant.ProjectID, ID: grant.ID, TokenID: grant.PreviousTokenID, ClientID: grant.ClientID, UserID: grant.UserID, SessionID: grant.SessionID, Lasting: grant.Lasting, ExpiresAt: grant.ExpiresAt}
		require.NoError(t, stmts.CreateRefreshGrant(t.Context(), aged))
		require.NoError(t, stmts.RotateRefreshGrant(t.Context(), grant.ProjectID, grant.ID, grant.PreviousTokenID, grant.TokenID,
			time.Now().Add(-2*domain.RefreshTokenReuseGrace), grant.ExpiresAt))

		resp, body := keeper.refresh(t, first)
		requireInvalidGrant(t, resp, body)
		_, err = stmts.GetRefreshGrant(t.Context(), f.project.ID, grant.ID)
		assert.Error(t, err, "the grant is gone")
	})

	stored := func(t *testing.T, token *domain.RefreshToken) *domain.RefreshGrant {
		t.Helper()
		grant, err := harness.EnsureServiceDB(t).Statements().GetRefreshGrant(t.Context(), f.project.ID, token.GrantID)
		require.NoError(t, err)
		return grant
	}

	// A grant the person consented to stands on its own, as a person's grant
	// to a third-party app does: they see it among their consents and revoke
	// it there, and signing out ends the browser's session and leaves the
	// client connected (ADR 082, amendment of 2026-12-03).
	t.Run("a consented client's grant outlives a sign-out of the session it was given in", func(t *testing.T) {
		t.Parallel()
		tokens, _ := keeper.grant(t, "offline_access")
		refreshToken := refreshTokenOf(t, tokens)
		grant := opened(t, refreshToken)
		assert.True(t, stored(t, grant).Lasting, "the person's consent stood when the grant started")

		require.NoError(t, harness.EnsureSessionService(t).Delete(t.Context(), service.DeleteSessionInput{ProjectID: f.project.ID, SessionID: grant.SessionID}))

		resp, renewed := keeper.refresh(t, refreshToken)
		require.Equal(t, http.StatusOK, resp.StatusCode, renewed)
		resp, renewed = keeper.refresh(t, refreshTokenOf(t, renewed))
		require.Equal(t, http.StatusOK, resp.StatusCode, renewed)
	})

	t.Run("a consented client's grant outlives the session it was given in expiring", func(t *testing.T) {
		t.Parallel()
		brief := refreshRun{f: f, clientID: signInKeeperClient, sessionTTL: 3 * time.Second}
		tokens, _ := brief.grant(t, "offline_access")
		refreshToken := refreshTokenOf(t, tokens)
		grant := opened(t, refreshToken)
		require.Eventually(t, func() bool {
			session, err := harness.EnsureServiceDB(t).Statements().GetSessionByID(t.Context(), f.project.ID, grant.SessionID)
			return err == nil && session.State() == domain.SessionStateExpired
		}, 15*time.Second, 200*time.Millisecond, "the session expires")

		resp, renewed := brief.refresh(t, refreshToken)
		require.Equal(t, http.StatusOK, resp.StatusCode, renewed)
	})

	// A client the person was never asked about leaves no consent to list
	// or revoke: the project's own, which the consent step does not
	// remember. Its grant ends with the session it was given in, as the
	// person's other ways of ending it are signing out and the session
	// running out (ADR 082 §9, amendment of 2026-12-03).
	t.Run("a first-party client's grant ends with a sign-out of the session it was given in", func(t *testing.T) {
		t.Parallel()
		own := refreshRun{f: f, clientID: signInOwnKeeperClient}
		tokens, _ := own.grant(t, "offline_access")
		refreshToken := refreshTokenOf(t, tokens)
		grant := opened(t, refreshToken)
		assert.False(t, stored(t, grant).Lasting, "no consent of the person stood when the grant started")
		resp, renewed := own.refresh(t, refreshToken)
		require.Equal(t, http.StatusOK, resp.StatusCode, renewed)
		refreshToken = refreshTokenOf(t, renewed)

		require.NoError(t, harness.EnsureSessionService(t).Delete(t.Context(), service.DeleteSessionInput{ProjectID: f.project.ID, SessionID: grant.SessionID}))

		resp, body := own.refresh(t, refreshToken)
		requireInvalidGrant(t, resp, body)
		_, err := harness.EnsureServiceDB(t).Statements().GetRefreshGrant(t.Context(), f.project.ID, grant.GrantID)
		assert.Error(t, err, "the sign-out deleted the grant")
	})

	t.Run("a first-party client's grant ends with the session it was given in expiring", func(t *testing.T) {
		t.Parallel()
		brief := refreshRun{f: f, clientID: signInOwnKeeperClient, sessionTTL: 3 * time.Second}
		tokens, _ := brief.grant(t, "offline_access")
		refreshToken := refreshTokenOf(t, tokens)
		grant := opened(t, refreshToken)
		assert.False(t, stored(t, grant).Lasting)
		require.Eventually(t, func() bool {
			session, err := harness.EnsureServiceDB(t).Statements().GetSessionByID(t.Context(), f.project.ID, grant.SessionID)
			return err == nil && session.State() == domain.SessionStateExpired
		}, 15*time.Second, 200*time.Millisecond, "the session expires")

		resp, body := brief.refresh(t, refreshToken)
		requireInvalidGrant(t, resp, body)
	})

	// A new password is what a person sets when they fear someone else got
	// in: it ends every grant of theirs, lasting or session-bound.
	t.Run("a password set ends both kinds of grant", func(t *testing.T) {
		t.Parallel()
		// A person of their own: the fixture's is shared with the other runs.
		own := newSignInFixture(t)
		consented := refreshRun{f: own, clientID: signInKeeperClient}
		firstParty := refreshRun{f: own, clientID: signInOwnKeeperClient}
		consentedTokens, _ := consented.grant(t, "offline_access")
		firstPartyTokens, _ := firstParty.grant(t, "offline_access")

		require.NoError(t, harness.EnsureUserService(t).SetPassword(releaseContext(t), service.SetPasswordInput{
			ProjectID: own.project.ID,
			UserID:    own.userID,
			Password:  "A new passw0rd, after a scare!",
		}))

		resp, body := consented.refresh(t, refreshTokenOf(t, consentedTokens))
		requireInvalidGrant(t, resp, body)
		resp, body = firstParty.refresh(t, refreshTokenOf(t, firstPartyTokens))
		requireInvalidGrant(t, resp, body)
	})

	t.Run("the grant ends when its person is deactivated", func(t *testing.T) {
		t.Parallel()
		// A person of their own: the fixture's is shared with the other runs.
		own := newSignInFixture(t)
		run := refreshRun{f: own, clientID: signInKeeperClient}
		tokens, _ := run.grant(t, "offline_access")
		refreshToken := refreshTokenOf(t, tokens)

		require.NoError(t, harness.EnsureServiceDB(t).Statements().DeactivateUser(t.Context(), own.project.ID, own.userID))

		resp, body := run.refresh(t, refreshToken)
		requireInvalidGrant(t, resp, body)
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
