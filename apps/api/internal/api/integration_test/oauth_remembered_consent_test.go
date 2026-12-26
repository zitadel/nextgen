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

// ticked says of each scope the page asks for whether it starts ticked.
func ticked(asked requestPage) map[string]bool {
	lines := map[string]bool{}
	for _, scope := range asked.Actions[0].Scopes {
		lines[scope.Name] = scope.Selected
	}
	return lines
}

// TestOAuthRemembersConsent is remembered consent over HTTP from end to end
// (ADR 082, amendment of 2026-12-02): a client on the web is asked once for
// what it asks, a client on the person's device is asked each time with the
// person's last answer ticked, and a scope the person never answered for is
// asked, unticked.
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
		client.allowed(t, client.consent(t), []string{"offline_access"})

		done := client.signIn(t, nil)
		require.Equal(t, api.SignInResponseStateDone, done.State, "nothing is asked: the person answered for every scope")
		f.exchange(t, done)
		resp, tokens := client.token(t, client.codeForm(t, done))
		require.Equal(t, http.StatusOK, resp.StatusCode, tokens)
		assert.Equal(t, "offline_access", tokens["scope"], "the code is issued for what the person granted")
		refreshTokenOf(t, tokens)

		// prompt=consent asks again, with the person's answer ticked.
		asked := client.signIn(t, map[string]string{"prompt": "consent"})
		asked.asksConsent(t)
		assert.Equal(t, map[string]bool{"offline_access": true}, ticked(asked))
	})

	t.Run("a declined scope is not issued when nothing is asked", func(t *testing.T) {
		t.Parallel()
		client := publish(t, webRedirect)
		client.allowed(t, client.consent(t), []string{})

		done := client.signIn(t, nil)
		require.Equal(t, api.SignInResponseStateDone, done.State, "unticking staying connected was an answer")
		f.exchange(t, done)
		resp, tokens := client.token(t, client.codeForm(t, done))
		require.Equal(t, http.StatusOK, resp.StatusCode, tokens)
		assert.NotContains(t, tokens, "refresh_token", "the person declined offline_access")
	})

	t.Run("a client on the person's device is asked each time, with the last answer ticked", func(t *testing.T) {
		t.Parallel()
		client := publish(t, deviceRedirect)
		asked := client.consent(t)
		require.True(t, asked.RequestedBy.Value.Loopback.Value)
		assert.Equal(t, map[string]bool{"offline_access": true}, ticked(asked), "staying connected starts ticked")
		client.allowed(t, asked, []string{})

		asked = client.consent(t) // any program on the device could be the one asking
		assert.Equal(t, map[string]bool{"offline_access": false}, ticked(asked), "as the person left it")
	})

	t.Run("a scope the person never answered for is asked, unticked", func(t *testing.T) {
		t.Parallel()
		client := publish(t, webRedirect)
		asked := client.signIn(t, map[string]string{"scope": ""})
		asked.asksConsent(t)
		require.Empty(t, asked.Actions[0].Scopes)
		client.allowed(t, asked, []string{})

		assert.Equal(t, map[string]bool{"offline_access": false}, ticked(client.consent(t)), "a new scope takes a deliberate tick")
	})
}

// signedInAs is an API client that holds the session the login page signs the
// browser in to.
func (f signInFixture) signedInAs(t *testing.T, done requestPage) *helpers.ApiClient {
	t.Helper()
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	client.SetSessionToken(f.exchange(t, done).Value)
	return client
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
	project := api.ProjectID(f.project.ID)

	done := client.consent(t).allow(t, []string{"offline_access"})
	person := f.signedInAs(t, done)
	resp, tokens := client.token(t, client.codeForm(t, done))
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
	assert.Equal(t, []string{"offline_access"}, consent.Scopes)
	assert.Empty(t, consent.DeclinedScopes)
	assert.True(t, consent.ExpiresAt.After(consent.UpdatedAt))

	unknown, err := person.RevokeMyConsent(t.Context(), api.RevokeMyConsentParams{ConsentID: "consent_unknown", ProjectID: project})
	require.NoError(t, err)
	assert.IsType(t, &api.ConsentNotFound{}, unknown, "%+v", unknown)

	// A code the client holds and has not redeemed yet.
	pending := client.allowed(t, client.signIn(t, map[string]string{"prompt": "consent"}), []string{"offline_access"})

	revoked, err := person.RevokeMyConsent(t.Context(), api.RevokeMyConsentParams{ConsentID: consent.ID, ProjectID: project})
	require.NoError(t, err)
	require.IsType(t, &api.RevokeMyConsentNoContent{}, revoked)

	resp, body := client.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}})
	requireInvalidGrant(t, resp, body)

	resp, body = client.token(t, pending)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
	assert.Equal(t, "invalid_grant", body["error"], "a code issued before the revoke buys nothing after it")

	listed, err = person.ListMyConsents(t.Context(), api.ListMyConsentsParams{ProjectID: project})
	require.NoError(t, err)
	assert.Empty(t, listed.(*api.ListMyConsentsResponseHeaders).Response.Consents)

	assert.Equal(t, map[string]bool{"offline_access": true}, ticked(client.consent(t)), "it asks again, as if nothing was ever answered")
}

// TestOAuthDecliningAScopeEndsTheOlderGrant is a person unticking, on a later
// consent step, a permission they gave the client before (ADR 082, amendment
// of 2026-12-02): the refresh token the client got with it stops working,
// and the client goes on with what the new answer grants.
func TestOAuthDecliningAScopeEndsTheOlderGrant(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	harness.AdmitClientDocuments(t, f.project.ID)
	client := documentClient{
		f: f,
		clientID: harness.EnsureClientDocumentHost(t).Publish(t, "/"+helpers.RandString(10)+"/client-metadata.json", map[string]any{
			"client_name":                "Example Agent",
			"redirect_uris":              []string{"https://agent.example.com/callback"},
			"grant_types":                []string{"authorization_code", "refresh_token"},
			"token_endpoint_auth_method": "none",
		}),
		redirectURI: "https://agent.example.com/callback",
	}
	// answer accepts the step with scopes ticked and redeems the code.
	answer := func(t *testing.T, scopes ...string) map[string]any {
		t.Helper()
		asked := client.signIn(t, map[string]string{"prompt": "consent"})
		asked.asksConsent(t)
		// Not nil without scopes: that leaves them as the step ticked them.
		resp, tokens := client.token(t, client.allowed(t, asked, append([]string{}, scopes...)))
		require.Equal(t, http.StatusOK, resp.StatusCode, tokens)
		return tokens
	}

	older := refreshTokenOf(t, answer(t, "offline_access"))
	refreshTokenOf(t, answer(t, "offline_access"))
	resp, renewed := client.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {older}})
	require.Equal(t, http.StatusOK, resp.StatusCode, "the same answer again ends nothing: %v", renewed)

	tokens := answer(t)
	assert.NotEmpty(t, tokens["access_token"], "the client goes on with what it was granted now")
	assert.NotContains(t, tokens, "refresh_token")

	resp, body := client.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshTokenOf(t, renewed)}})
	requireInvalidGrant(t, resp, body)
	assert.Equal(t, []string{domain.AuthTokenRevokedReasonScopesDeclined}, revokedReasons(t, f), "one event for both grants")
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
	project := api.ProjectID(f.project.ID)

	done := client.consent(t).allow(t, []string{"offline_access"})
	person := f.signedInAs(t, done)
	resp, tokens := client.token(t, client.codeForm(t, done))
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

	client.consent(t) // the person is asked again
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
	resp, tokens := client.token(t, client.allowed(t, client.consent(t), []string{"offline_access"}))
	require.Equal(t, http.StatusOK, resp.StatusCode, tokens)
	refreshToken := refreshTokenOf(t, tokens)
	// The project's own client ends too (ADR 082, amendment of 2026-12-03).
	keeper := refreshRun{f: f, clientID: signInOwnClient}
	kept, _ := keeper.grant(t, "offline_access")
	keeperToken := refreshTokenOf(t, kept)

	f.password = "another-correct-horse-battery"
	set, err := f.client.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: f.password},
		api.SetUserPasswordParams{ProjectID: api.ProjectID(f.project.ID), UserID: api.UserID(f.userID)})
	require.NoError(t, err)
	require.IsType(t, &api.SetUserPasswordNoContent{}, set, "%v", set)

	resp, body := client.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}})
	requireInvalidGrant(t, resp, body)
	resp, body = keeper.refresh(t, keeperToken)
	requireInvalidGrant(t, resp, body)
	client.f = f
	client.consent(t) // the person is asked again
}
