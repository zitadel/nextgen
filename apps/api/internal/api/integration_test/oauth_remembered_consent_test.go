//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	api "go.zitadel.com/zitadel/v5/api"
)

// signIn runs a sign-in the authorization endpoint started, with change
// applied to the request, up to the consent step or to the end of the flow
// when no step asks.
func (c *documentClient) signIn(t *testing.T, change map[string]string) (flowAnswer, *http.Cookie) {
	t.Helper()
	c.verifier = helpers.RandString(48)
	resp, raw := c.authorize(t, change)
	require.Equal(t, http.StatusFound, resp.StatusCode, string(raw))
	location, err := resp.Location()
	require.NoError(t, err)
	handle := location.Query().Get("auth_request")
	require.NotEmpty(t, handle, location.String())
	require.Len(t, resp.Cookies(), 1)

	flow, cookie := c.step(t, "/flows", map[string]any{"project_id": c.f.project.ID, "purpose": "login", "auth_request_id": handle}, resp.Cookies()[0])
	submit := "/flows/" + flow.ID + "/submit"
	flow, cookie = c.step(t, submit, map[string]any{"action": "submit", "fields": map[string]string{"email": c.f.email}}, cookie)
	return c.step(t, submit, map[string]any{"action": "submit", "fields": map[string]string{"x-auth-methods#password": c.f.password}}, cookie)
}

// accept answers the consent step with scopes ticked.
func (c documentClient) accept(t *testing.T, asked flowAnswer, cookie *http.Cookie, scopes ...string) flowAnswer {
	t.Helper()
	require.Equal(t, "consent", asked.Step.Name)
	done, _ := c.step(t, "/flows/"+asked.ID+"/submit", map[string]any{
		"action": "accept",
		"fields": map[string]any{"scopes": append([]string{}, scopes...)},
	}, cookie)
	require.Equal(t, "redirect", done.Step.Complete)
	return done
}

// ticked are the scopes the consent step starts ticked.
func ticked(asked flowAnswer) map[string]bool {
	lines := map[string]bool{}
	for _, scope := range asked.Step.Consent.Scopes {
		lines[scope.Name] = scope.Selected
	}
	return lines
}

// TestOAuthRemembersConsent is remembered consent over HTTP from end to end
// (ADR 082, amendment of 2026-12-02): a client on the web is asked once for
// what it asks, a client on the person's device is asked each time with the
// person's last answer ticked, and a scope the person never answered for
// shows the step, unticked.
func TestOAuthRemembersConsent(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	harness.AdmitClientDocuments(t, f.project.ID)
	host := harness.EnsureClientDocumentHost(t)
	publish := func(t *testing.T, redirectURI string) documentClient {
		t.Helper()
		return documentClient{
			f: f,
			clientID: host.Publish(t, "/"+helpers.RandString(10)+"/client-metadata.json", map[string]any{
				"client_name":                "Example Agent",
				"redirect_uris":              []string{redirectURI},
				"grant_types":                []string{"authorization_code", "refresh_token"},
				"token_endpoint_auth_method": "none",
			}),
			redirectURI: redirectURI,
		}
	}
	const webRedirect, deviceRedirect = "https://agent.example.com/callback", "http://127.0.0.1:51004/callback"

	t.Run("a client on the web is asked once", func(t *testing.T) {
		t.Parallel()
		client := publish(t, webRedirect)
		asked, cookie := client.signIn(t, nil)
		f.exchange(t, signedIn{flowAnswer: client.accept(t, asked, cookie, "offline_access")})

		done, _ := client.signIn(t, nil)
		require.Equal(t, "redirect", done.Step.Complete, "no consent step: the person answered for every scope asked")
		answer, err := url.Parse(done.RedirectURI)
		require.NoError(t, err)
		assert.Equal(t, webRedirect, answer.Scheme+"://"+answer.Host+answer.Path)
		code := answer.Query().Get("code")
		require.NotEmpty(t, code)
		f.exchange(t, signedIn{flowAnswer: done})

		resp, tokens := client.token(t, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {client.redirectURI}, "code_verifier": {client.verifier}})
		require.Equal(t, http.StatusOK, resp.StatusCode, tokens)
		assert.Equal(t, "offline_access", tokens["scope"], "the code is issued for what the person granted")
		refreshTokenOf(t, tokens)

		// prompt=consent shows the step again, as the person answered.
		asked, _ = client.signIn(t, map[string]string{"prompt": "consent"})
		require.Equal(t, "consent", asked.Step.Name)
		assert.Equal(t, map[string]bool{"offline_access": true}, ticked(asked))
	})

	t.Run("a declined scope is not issued when the step is skipped", func(t *testing.T) {
		t.Parallel()
		client := publish(t, webRedirect)
		asked, cookie := client.signIn(t, nil)
		f.exchange(t, signedIn{flowAnswer: client.accept(t, asked, cookie)})

		done, _ := client.signIn(t, nil)
		require.Equal(t, "redirect", done.Step.Complete, "unticking staying connected was an answer")
		answer, err := url.Parse(done.RedirectURI)
		require.NoError(t, err)
		f.exchange(t, signedIn{flowAnswer: done})
		resp, tokens := client.token(t, url.Values{"grant_type": {"authorization_code"}, "code": {answer.Query().Get("code")}, "redirect_uri": {client.redirectURI}, "code_verifier": {client.verifier}})
		require.Equal(t, http.StatusOK, resp.StatusCode, tokens)
		assert.NotContains(t, tokens, "refresh_token", "the person declined offline_access")
	})

	t.Run("a client on the person's device is asked each time, with the last answer ticked", func(t *testing.T) {
		t.Parallel()
		client := publish(t, deviceRedirect)
		asked, cookie := client.signIn(t, nil)
		require.True(t, asked.Step.Consent.Client.Loopback)
		assert.Equal(t, map[string]bool{"offline_access": true}, ticked(asked), "staying connected starts ticked")
		f.exchange(t, signedIn{flowAnswer: client.accept(t, asked, cookie)})

		asked, _ = client.signIn(t, nil)
		require.Equal(t, "consent", asked.Step.Name, "any program on the device could be the one asking")
		assert.Equal(t, map[string]bool{"offline_access": false}, ticked(asked), "as the person left it")
	})

	t.Run("a scope the person never answered for shows the step, unticked", func(t *testing.T) {
		t.Parallel()
		client := publish(t, webRedirect)
		asked, cookie := client.signIn(t, map[string]string{"scope": ""})
		require.Empty(t, asked.Step.Consent.Scopes)
		f.exchange(t, signedIn{flowAnswer: client.accept(t, asked, cookie)})

		asked, _ = client.signIn(t, nil)
		require.Equal(t, "consent", asked.Step.Name)
		assert.Equal(t, map[string]bool{"offline_access": false}, ticked(asked), "a new scope takes a deliberate tick")
	})
}

// signedInAs exchanges the flow's handoff, as the login component does, and
// returns an API client that holds the session it signs the browser in to.
func (f signInFixture) signedInAs(t *testing.T, done flowAnswer) *helpers.ApiClient {
	t.Helper()
	require.NotEmpty(t, done.HandoffToken)
	exchanged, err := f.client.ExchangeHandoff(t.Context(), &api.ExchangeRequest{HandoffToken: done.HandoffToken},
		api.ExchangeHandoffParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	session, ok := exchanged.(*api.SessionWithTokenResponseHeaders)
	require.True(t, ok, "the exchange was refused: %v", exchanged)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	client.SetSessionToken(session.Response.SessionToken)
	return client
}

// TestOAuthListsTheNameOfAConsentedApp is a person's list of consents naming
// a registered client the way the application shows it, by the client's name
// and, when the client has none, the application's.
func TestOAuthListsTheNameOfAConsentedApp(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	request, cookie := authRequestFor(t, f, signInPartnerClient)
	asked := signIn(t, f, request, cookie)
	done := asked.next(t, "accept", map[string]any{"scopes": []string{"user.read", "project.read"}})
	person := f.signedInAs(t, done.flowAnswer)

	listed, err := person.ListMyConsents(t.Context(), api.ListMyConsentsParams{ProjectID: api.NewOptProjectID(api.ProjectID(f.project.ID))})
	require.NoError(t, err)
	page, ok := listed.(*api.ListMyConsentsResponseHeaders)
	require.True(t, ok, "%v", listed)
	require.Len(t, page.Response.Consents, 1)
	assert.Equal(t, signInPartnerClient, page.Response.Consents[0].ClientID)
	assert.Equal(t, api.NewOptString("Acme Reports"), page.Response.Consents[0].ClientName)
}

// TestOAuthRevokingAConsent is a person ending a client's access from their
// list of consents (ADR 082, amendment of 2026-12-02): the client's refresh
// token stops working, and its next sign-in asks again.
func TestOAuthRevokingAConsent(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	harness.AdmitClientDocuments(t, f.project.ID)
	host := harness.EnsureClientDocumentHost(t)
	client := documentClient{
		f: f,
		clientID: host.Publish(t, "/"+helpers.RandString(10)+"/client-metadata.json", map[string]any{
			"client_name":                "Example Agent",
			"redirect_uris":              []string{"https://agent.example.com/callback"},
			"grant_types":                []string{"authorization_code", "refresh_token"},
			"token_endpoint_auth_method": "none",
		}),
		redirectURI: "https://agent.example.com/callback",
	}
	project := api.NewOptProjectID(api.ProjectID(f.project.ID))

	asked, cookie := client.signIn(t, nil)
	done := client.accept(t, asked, cookie, "offline_access")
	person := f.signedInAs(t, done)
	answer, err := url.Parse(done.RedirectURI)
	require.NoError(t, err)
	resp, tokens := client.token(t, url.Values{"grant_type": {"authorization_code"}, "code": {answer.Query().Get("code")}, "redirect_uri": {client.redirectURI}, "code_verifier": {client.verifier}})
	require.Equal(t, http.StatusOK, resp.StatusCode, tokens)
	refreshToken := refreshTokenOf(t, tokens)

	listed, err := person.ListMyConsents(t.Context(), api.ListMyConsentsParams{ProjectID: project})
	require.NoError(t, err)
	page, ok := listed.(*api.ListMyConsentsResponseHeaders)
	require.True(t, ok, "%v", listed)
	require.Len(t, page.Response.Consents, 1)
	consent := page.Response.Consents[0]
	assert.Equal(t, client.clientID, consent.ClientID)
	assert.False(t, consent.Resource.Set, "the request named no API")
	assert.False(t, consent.ClientName.Set, "a client that identifies itself by its metadata document has no stored name")
	assert.Equal(t, []string{"offline_access"}, consent.Scopes)
	assert.Empty(t, consent.DeclinedScopes)
	assert.True(t, consent.ExpiresAt.After(consent.UpdatedAt))

	unknown, err := person.RevokeMyConsent(t.Context(), api.RevokeMyConsentParams{ConsentID: "consent_unknown", ProjectID: project})
	require.NoError(t, err)
	assert.IsType(t, &api.ConsentNotFound{}, unknown, "%+v", unknown)

	// A code the client holds and has not redeemed yet.
	asked, cookie = client.signIn(t, map[string]string{"prompt": "consent"})
	pending := client.accept(t, asked, cookie, "offline_access")
	f.exchange(t, signedIn{flowAnswer: pending})
	pendingAnswer, err := url.Parse(pending.RedirectURI)
	require.NoError(t, err)
	pendingVerifier := client.verifier

	revoked, err := person.RevokeMyConsent(t.Context(), api.RevokeMyConsentParams{ConsentID: consent.ID, ProjectID: project})
	require.NoError(t, err)
	require.IsType(t, &api.RevokeMyConsentNoContent{}, revoked)

	resp, body := client.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}})
	requireInvalidGrant(t, resp, body)

	resp, body = client.token(t, url.Values{"grant_type": {"authorization_code"}, "code": {pendingAnswer.Query().Get("code")}, "redirect_uri": {client.redirectURI}, "code_verifier": {pendingVerifier}})
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
	assert.Equal(t, "invalid_grant", body["error"], "a code issued before the revoke buys nothing after it")

	listed, err = person.ListMyConsents(t.Context(), api.ListMyConsentsParams{ProjectID: project})
	require.NoError(t, err)
	assert.Empty(t, listed.(*api.ListMyConsentsResponseHeaders).Response.Consents)

	asked, _ = client.signIn(t, nil)
	require.Equal(t, "consent", asked.Step.Name, "a revoked consent asks again")
	assert.Equal(t, map[string]bool{"offline_access": true}, ticked(asked), "as if nothing was ever answered")
}

// TestOAuthRevokingEveryApp is a person disconnecting every app at once
// (ADR 082, amendment of 2026-12-03): signing out no longer stops one, so
// this does, for every client that holds a grant of theirs, the project's
// own included, and each asks again.
func TestOAuthRevokingEveryApp(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	harness.AdmitClientDocuments(t, f.project.ID)
	host := harness.EnsureClientDocumentHost(t)
	client := documentClient{
		f: f,
		clientID: host.Publish(t, "/"+helpers.RandString(10)+"/client-metadata.json", map[string]any{
			"client_name":                "Example Agent",
			"redirect_uris":              []string{"https://agent.example.com/callback"},
			"grant_types":                []string{"authorization_code", "refresh_token"},
			"token_endpoint_auth_method": "none",
		}),
		redirectURI: "https://agent.example.com/callback",
	}
	project := api.NewOptProjectID(api.ProjectID(f.project.ID))

	asked, cookie := client.signIn(t, nil)
	done := client.accept(t, asked, cookie, "offline_access")
	person := f.signedInAs(t, done)
	answer, err := url.Parse(done.RedirectURI)
	require.NoError(t, err)
	resp, tokens := client.token(t, url.Values{"grant_type": {"authorization_code"}, "code": {answer.Query().Get("code")}, "redirect_uri": {client.redirectURI}, "code_verifier": {client.verifier}})
	require.Equal(t, http.StatusOK, resp.StatusCode, tokens)
	agentToken := refreshTokenOf(t, tokens)

	// The project's own client, in a sign-in of its own. It is asked with
	// prompt=consent, but its answer is not remembered: its grant has no
	// consent row, so only the agent is listed.
	keeper := refreshRun{f: f, clientID: signInOwnClient}
	kept, _ := keeper.grant(t, "offline_access")
	keeperToken := refreshTokenOf(t, kept)
	before, err := person.ListMyConsents(t.Context(), api.ListMyConsentsParams{ProjectID: project})
	require.NoError(t, err)
	require.Len(t, before.(*api.ListMyConsentsResponseHeaders).Response.Consents, 1, "the project's own client has no consent to list")

	revoked, err := person.RevokeMyConsents(t.Context(), api.RevokeMyConsentsParams{ProjectID: project})
	require.NoError(t, err)
	require.IsType(t, &api.RevokeMyConsentsNoContent{}, revoked, "%v", revoked)

	resp, body := client.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {agentToken}})
	requireInvalidGrant(t, resp, body)
	resp, body = keeper.refresh(t, keeperToken)
	requireInvalidGrant(t, resp, body)

	listed, err := person.ListMyConsents(t.Context(), api.ListMyConsentsParams{ProjectID: project})
	require.NoError(t, err)
	assert.Empty(t, listed.(*api.ListMyConsentsResponseHeaders).Response.Consents)

	again, err := person.RevokeMyConsents(t.Context(), api.RevokeMyConsentsParams{ProjectID: project})
	require.NoError(t, err)
	assert.IsType(t, &api.RevokeMyConsentsNoContent{}, again, "nothing left to revoke is no error")

	asked, _ = client.signIn(t, nil)
	require.Equal(t, "consent", asked.Step.Name, "the agent is asked again")
}

// A password set for the person by someone else is how they get back an
// account they lost: every consent and grant ends with it, the project's own
// client's too, and the client is asked again (ADR 082, amendments of
// 2026-12-02 and 2026-12-03).
func TestOAuthAPasswordResetEndsTheConsents(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	harness.AdmitClientDocuments(t, f.project.ID)
	host := harness.EnsureClientDocumentHost(t)
	client := documentClient{
		f: f,
		clientID: host.Publish(t, "/"+helpers.RandString(10)+"/client-metadata.json", map[string]any{
			"client_name":                "Example Agent",
			"redirect_uris":              []string{"https://agent.example.com/callback"},
			"grant_types":                []string{"authorization_code", "refresh_token"},
			"token_endpoint_auth_method": "none",
		}),
		redirectURI: "https://agent.example.com/callback",
	}
	asked, cookie := client.signIn(t, nil)
	done := client.accept(t, asked, cookie, "offline_access")
	f.exchange(t, signedIn{flowAnswer: done})
	answer, err := url.Parse(done.RedirectURI)
	require.NoError(t, err)
	resp, tokens := client.token(t, url.Values{"grant_type": {"authorization_code"}, "code": {answer.Query().Get("code")}, "redirect_uri": {client.redirectURI}, "code_verifier": {client.verifier}})
	require.Equal(t, http.StatusOK, resp.StatusCode, tokens)
	refreshToken := refreshTokenOf(t, tokens)
	// The project's own client ends too (ADR 082, amendment of 2026-12-03).
	keeper := refreshRun{f: f, clientID: signInOwnClient}
	kept, _ := keeper.grant(t, "offline_access")
	keeperToken := refreshTokenOf(t, kept)

	f.password = "another-correct-horse-battery"
	set, err := f.client.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: f.password},
		api.SetUserPasswordParams{UserID: api.UserID(f.userID)})
	require.NoError(t, err)
	require.IsType(t, &api.SetUserPasswordNoContent{}, set, "%v", set)

	resp, body := client.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}})
	requireInvalidGrant(t, resp, body)
	resp, body = keeper.refresh(t, keeperToken)
	requireInvalidGrant(t, resp, body)
	client.f = f
	asked, _ = client.signIn(t, nil)
	require.Equal(t, "consent", asked.Step.Name, "the client is asked again")
}

// A person's own password change ends no grant: the refresh grants of the apps
// they connected survive it, the project's own client's too (ADR 082, amendment
// of 2026-12-03).
func TestOAuthAPersonsOwnPasswordChangeKeepsTheConsents(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	harness.AdmitClientDocuments(t, f.project.ID)
	host := harness.EnsureClientDocumentHost(t)
	client := documentClient{
		f: f,
		clientID: host.Publish(t, "/"+helpers.RandString(10)+"/client-metadata.json", map[string]any{
			"client_name":                "Example Agent",
			"redirect_uris":              []string{"https://agent.example.com/callback"},
			"grant_types":                []string{"authorization_code", "refresh_token"},
			"token_endpoint_auth_method": "none",
		}),
		redirectURI: "https://agent.example.com/callback",
	}
	asked, cookie := client.signIn(t, nil)
	done := client.accept(t, asked, cookie, "offline_access")
	f.exchange(t, signedIn{flowAnswer: done})
	answer, err := url.Parse(done.RedirectURI)
	require.NoError(t, err)
	resp, tokens := client.token(t, url.Values{"grant_type": {"authorization_code"}, "code": {answer.Query().Get("code")}, "redirect_uri": {client.redirectURI}, "code_verifier": {client.verifier}})
	require.Equal(t, http.StatusOK, resp.StatusCode, tokens)
	refreshToken := refreshTokenOf(t, tokens)
	keeper := refreshRun{f: f, clientID: signInOwnClient}
	kept, _ := keeper.grant(t, "offline_access")
	keeperToken := refreshTokenOf(t, kept)

	tokenCrypter, err := harness.EnsureKeyService(t).GetProjectCrypter(t.Context(), f.project.ID, domain.EncryptionKeyPurposeToken)
	require.NoError(t, err)
	session, err := helpers.CreateSessionUsingPassword(t,
		harness.EnsureAuthAttemptService(t),
		harness.EnsureSessionService(t),
		f.project.ID,
		f.email,
		f.password,
	)
	require.NoError(t, err)
	sessionToken, err := session.Token(tokenCrypter)
	require.NoError(t, err)
	own, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	own.SetSessionToken(sessionToken)
	changed, err := own.UpdateMyPassword(t.Context(),
		&api.UpdateMyPasswordRequest{CurrentPassword: api.NewOptString(f.password), NewPassword: "another-correct-horse-battery"},
		api.UpdateMyPasswordParams{},
	)
	require.NoError(t, err)
	require.IsType(t, &api.UpdateMyPasswordNoContent{}, changed, "%v", changed)

	resp, body := client.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}})
	require.Equal(t, http.StatusOK, resp.StatusCode, body)
	resp, body = keeper.refresh(t, keeperToken)
	require.Equal(t, http.StatusOK, resp.StatusCode, body)
}
