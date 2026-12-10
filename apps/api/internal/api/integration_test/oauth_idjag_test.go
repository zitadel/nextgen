//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/service"
)

// TestOAuthIDJAG is the jwt-bearer grant with an identity assertion
// (agent-authority contracts §2, §10), as Claude sends one: an issuer the
// project's team trusts signs an assertion for a person, addressed to the
// project's issuer and issued to the client; the client trades it at the
// back channel for a token for the person, under an id_jag delegation that
// ends when the team stops trusting the issuer.
func TestOAuthIDJAG(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	deployAgentShop(t, f.project.ID)
	idp := harness.EnsureAssertionIssuer(t)
	issuer := idp.Issuer(strings.ToLower(helpers.RandString(10)))
	audience := signInIssuerOrigin + "/oauth/" + f.project.ID
	verifier := service.NewProjectTokenVerifier(harness.EnsureKeyService(t), harness.EnsureServiceDB(t))

	trust := func(t *testing.T, teamID, issuer string, enabled bool) api.SetTeamTrustedIssuerRes {
		t.Helper()
		res, err := f.client.SetTeamTrustedIssuer(t.Context(),
			&api.SetTeamTrustedIssuerRequest{Issuer: issuer, Enabled: api.NewOptBool(enabled)},
			api.SetTeamTrustedIssuerParams{TeamID: api.TeamID(teamID)})
		require.NoError(t, err)
		return res
	}
	set, ok := trust(t, f.teamID, issuer, true).(*api.TeamTrustedIssuer)
	require.True(t, ok, "%#v", set)
	assert.Equal(t, f.teamID, set.TenantID)

	// claims are a valid assertion's, with set applied; a nil value drops
	// the claim.
	claims := func(set map[string]any) map[string]any {
		now := time.Now()
		c := map[string]any{
			"iss":       issuer,
			"sub":       "claude-user-" + helpers.RandString(6),
			"aud":       audience,
			"client_id": agentShopAgent,
			"jti":       helpers.RandString(16),
			"iat":       now.Unix(),
			"exp":       now.Add(4 * time.Minute).Unix(),
			"email":     strings.ToUpper(f.email[:1]) + f.email[1:],
			"resource":  agentShopAPI,
			"scope":     "orders.read",
		}
		for k, v := range set {
			if v == nil {
				delete(c, k)
				continue
			}
			c[k] = v
		}
		return c
	}
	grant := func(assertion string, set url.Values) url.Values {
		form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
		for k, v := range set {
			form[k] = v
		}
		return form
	}

	assertion := idp.Sign(t, "oauth-id-jag+jwt", claims(nil))
	resp, body := agentToken(t, f, agentShopAgent, grant(assertion, nil))
	require.Equal(t, http.StatusOK, resp.StatusCode, body)
	token := body["access_token"].(string)
	assert.NotContains(t, body, "refresh_token", "the client asks for another assertion instead")
	assert.NotZero(t, body["expires_in"])
	got := claimsOf(t, token)
	assert.Equal(t, audience, got.Issuer, "the issuer the assertion was for")
	assert.Equal(t, f.userID, got.Subject, "the team's member with the assertion's email")
	assert.Equal(t, []string{agentShopAPI}, got.Audience)
	assert.Equal(t, agentShopAgent, got.ClientID)
	assert.Equal(t, "orders.read", got.Scope)
	assert.Empty(t, got.SessionID, "no session: the delegation ends the token")
	require.True(t, strings.HasPrefix(got.DelegationID, "dlg_"), got.DelegationID)

	verified, err := verifier.Verify(t.Context(), f.project.ID, token)
	require.NoError(t, err)
	assert.Equal(t, f.userID, verified.UserID)
	assert.Equal(t, f.userID, verified.Grantor)
	assert.True(t, verified.Delegated())
	delegation, err := f.client.GetDelegation(t.Context(), api.GetDelegationParams{DelegationID: api.DelegationID(got.DelegationID), ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.Delegation{}, delegation, "%#v", delegation)
	assert.Equal(t, "id_jag", string(delegation.(*api.Delegation).Type))
	assert.Equal(t, issuer, delegation.(*api.Delegation).Issuer.Or(""))
	stored, err := harness.DB.Statements().GetDelegation(t.Context(), f.project.ID, got.DelegationID)
	require.NoError(t, err)
	live := service.NewLiveConfigService(harness.EnsureReleaseService(t), harness.EnsureDeploymentService(t), helpers.BuiltinSchemaBaseURL, service.NewUndoneVersionEnder(harness.DB))
	assert.Equal(t, liveNow(t, live, f.project.ID).Release.ID, stored.LoginConfigVersion, "undoing the version it was granted under ends it")

	t.Run("through the app's proxy, where Claude finds the token endpoint", func(t *testing.T) {
		proxied := signInIssuerOrigin + httputil.ProxyPrefix + "/oauth/" + f.project.ID
		through := forwarded(t, signInIssuerOrigin, httputil.ProxyPrefix)
		resp, body := agentToken(t, f, agentShopAgent, grant(idp.Sign(t, "oauth-id-jag+jwt", claims(map[string]any{"aud": proxied})), nil), through)
		require.Equal(t, http.StatusOK, resp.StatusCode, body)
		assert.Equal(t, proxied, claimsOf(t, body["access_token"].(string)).Issuer, "the issuer the request came through")

		resp, body = agentToken(t, f, agentShopAgent, grant(idp.Sign(t, "oauth-id-jag+jwt", claims(nil)), nil), through)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
		assert.Equal(t, "invalid_grant", body["error"], "an assertion for another issuer of the project")
	})

	t.Run("an assertion is used once", func(t *testing.T) {
		resp, body := agentToken(t, f, agentShopAgent, grant(assertion, nil))
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		assert.Equal(t, "invalid_grant", body["error"])
	})

	t.Run("refused assertions", func(t *testing.T) {
		other := idp.Issuer("untrusted-" + strings.ToLower(helpers.RandString(6)))
		for name, tc := range map[string]struct {
			typ   string
			set   map[string]any
			form  url.Values
			error string
		}{
			"an issuer nobody trusts":        {set: map[string]any{"iss": other}, error: "invalid_grant"},
			"another typ":                    {typ: "JWT", error: "invalid_grant"},
			"another audience":               {set: map[string]any{"aud": signInOtherOrigin + "/oauth/proj_other"}, error: "invalid_grant"},
			"two audiences":                  {set: map[string]any{"aud": []string{audience, agentShopAPI}}, error: "invalid_grant"},
			"issued to another client":       {set: map[string]any{"client_id": agentOutsider}, error: "invalid_grant"},
			"expired":                        {set: map[string]any{"iat": time.Now().Add(-10 * time.Minute).Unix(), "exp": time.Now().Add(-5 * time.Minute).Unix()}, error: "invalid_grant"},
			"lasting longer than 5 minutes":  {set: map[string]any{"exp": time.Now().Add(10 * time.Minute).Unix()}, error: "invalid_grant"},
			"issued in the future":           {set: map[string]any{"iat": time.Now().Add(5 * time.Minute).Unix(), "exp": time.Now().Add(6 * time.Minute).Unix()}, error: "invalid_grant"},
			"no jti":                         {set: map[string]any{"jti": nil}, error: "invalid_grant"},
			"no email":                       {set: map[string]any{"email": nil}, error: "invalid_grant"},
			"another team's tenant":          {set: map[string]any{"aud_tenant": "team_other"}, error: "invalid_grant"},
			"an email no member has":         {set: map[string]any{"email": "nobody-" + helpers.RandString(6) + "@example.com"}, error: "access_denied"},
			"a resource the claim does not":  {form: url.Values{"resource": {agentShopMCP}}, error: "invalid_target"},
			"a scope the API does not have":  {set: map[string]any{"scope": "refunds.write"}, error: "invalid_scope"},
			"a scope the assertion does not": {form: url.Values{"scope": {"user.read"}}, error: "invalid_scope"},
		} {
			t.Run(name, func(t *testing.T) {
				typ := tc.typ
				if typ == "" {
					typ = "oauth-id-jag+jwt"
				}
				resp, body := agentToken(t, f, agentShopAgent, grant(idp.Sign(t, typ, claims(tc.set)), tc.form))
				assert.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
				assert.Equal(t, tc.error, body["error"], body)
			})
		}
	})

	t.Run("a client without the grant", func(t *testing.T) {
		resp, body := agentToken(t, f, agentOutsider, grant(idp.Sign(t, "oauth-id-jag+jwt", claims(map[string]any{"client_id": agentOutsider})), nil))
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
		assert.Equal(t, "unauthorized_client", body["error"], "the outsider's agent may not use the grant")
	})

	t.Run("a client with a metadata document, as Claude is", func(t *testing.T) {
		harness.AdmitClientDocuments(t, f.project.ID)
		clientID := harness.EnsureClientDocumentHost(t).Publish(t, "/"+helpers.RandString(10)+"/client-metadata.json", map[string]any{
			"client_name":                "Claude",
			"redirect_uris":              []string{"https://claude.example/callback"},
			"grant_types":                []string{"authorization_code", "refresh_token"},
			"token_endpoint_auth_method": "none",
		})
		post := func(t *testing.T, set map[string]any) (*http.Response, map[string]any) {
			t.Helper()
			form := grant(idp.Sign(t, "oauth-id-jag+jwt", claims(set)), url.Values{"client_id": {clientID}})
			return publicToken(t, f, form)
		}
		resp, body := post(t, map[string]any{"client_id": clientID, "resource": agentShopMCP, "scope": "user.read"})
		require.Equal(t, http.StatusOK, resp.StatusCode, body)
		assert.Equal(t, []string{agentShopMCP}, claimsOf(t, body["access_token"].(string)).Audience)

		resp, body = post(t, map[string]any{"client_id": clientID})
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
		assert.Equal(t, "invalid_target", body["error"], "an API only Shop's own clients may ask for")
	})

	t.Run("an issuer is trusted once per project", func(t *testing.T) {
		team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: f.project.ID, Name: helpers.TeamName()})
		require.NoError(t, err)
		_, ok := trust(t, team.ID, issuer, true).(*api.SetTeamTrustedIssuerConflict)
		assert.True(t, ok)
	})

	t.Run("turning the issuer off revokes what it granted", func(t *testing.T) {
		_, ok := trust(t, f.teamID, issuer, false).(*api.TeamTrustedIssuer)
		require.True(t, ok)
		_, err := verifier.Verify(t.Context(), f.project.ID, token)
		require.Error(t, err)
		assert.True(t, errors.Is(err, domain.ErrTokenRevoked()), err)
		delegation, err := f.client.GetDelegation(t.Context(), api.GetDelegationParams{DelegationID: api.DelegationID(got.DelegationID), ProjectID: api.ProjectID(f.project.ID)})
		require.NoError(t, err)
		revoked := delegation.(*api.Delegation)
		assert.False(t, revoked.Active)
		assert.Equal(t, "issuer_disabled", revoked.RevokedReason.Or(""))

		resp, body := agentToken(t, f, agentShopAgent, grant(idp.Sign(t, "oauth-id-jag+jwt", claims(nil)), nil))
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		assert.Equal(t, "invalid_grant", body["error"])
	})
}

// publicToken posts form to the project's token endpoint as a client that
// authenticates with nothing.
func publicToken(t *testing.T, f signInFixture, form url.Values) (*http.Response, map[string]any) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.EnsureTestServer(t).URL+"/oauth/"+f.project.ID+"/token", strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	//egress:allow integration-test harness talking to the server under test
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	return resp, body
}
