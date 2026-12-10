//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// The agent story's clients (agent-authority.md §2): Shop's web app signs
// its users in, Shop's support agent acts for them, and another
// application's agent may not.
const (
	agentShopWeb   = "shop-web"
	agentShopAgent = "shop-agent"
	agentOutsider  = "outsider-agent"
	agentShopAPI   = "https://shop.example/agent-api"
	// agentShopMCP is open to third parties, so any client may ask for it.
	agentShopMCP = "https://shop.example/agent-mcp"
)

var agentSecrets = map[string]string{
	agentShopWeb:   "shop-web-secret",
	agentShopAgent: "shop-agent-secret",
	agentOutsider:  "outsider-agent-secret",
}

// deployAgentShop adds Shop, with its web app, its agent and an API only
// Shop's own clients may ask for, and another application with an agent of
// its own, to what the project serves.
func deployAgentShop(t *testing.T, projectID string) {
	t.Helper()
	agentGrants := []string{"client_credentials", "urn:ietf:params:oauth:grant-type:token-exchange"}
	shop, err := json.Marshal(map[string]any{
		"slug": "shop", "name": "Shop",
		"clients": []any{
			map[string]any{
				"slug": "web", "client_id": agentShopWeb, "type": "confidential", "first_party": true,
				"grant_types": []string{"authorization_code"}, "redirect_uris": []string{redirectOf(agentShopWeb)},
				"secret": "${{ SHOP_WEB_SECRET }}",
			},
			map[string]any{
				"slug": "agent", "client_id": agentShopAgent, "type": "confidential", "first_party": true,
				"grant_types": append(agentGrants, "urn:ietf:params:oauth:grant-type:jwt-bearer"), "secret": "${{ SHOP_AGENT_SECRET }}",
			},
		},
		"apis": []any{
			map[string]any{
				"slug": "support", "identifier": agentShopAPI, "kind": "http", "name": "Shop support",
				"scopes": []any{
					map[string]any{"name": "user.read", "description": "See who you are"},
					map[string]any{"name": "orders.read", "description": "See your orders"},
				},
			},
			map[string]any{
				"slug": "mcp", "identifier": agentShopMCP, "kind": "mcp", "name": "Shop MCP", "third_party": true,
				"scopes": []any{map[string]any{"name": "user.read", "description": "See who you are"}},
			},
		},
	})
	require.NoError(t, err)
	outsider, err := json.Marshal(map[string]any{
		"slug": "outsider", "name": "Outsider",
		"clients": []any{map[string]any{
			"slug": "agent", "client_id": agentOutsider, "type": "confidential", "first_party": true,
			"grant_types": agentGrants, "secret": "${{ OUTSIDER_AGENT_SECRET }}",
		}},
	})
	require.NoError(t, err)
	require.NoError(t, harness.EnsureVariableService(t).SetVariables(t.Context(),
		domain.VariableOwner{ProjectID: projectID}, nil,
		[]service.VariableToSet{
			{Name: "SHOP_WEB_SECRET", Value: agentSecrets[agentShopWeb], IsSecret: true},
			{Name: "SHOP_AGENT_SECRET", Value: agentSecrets[agentShopAgent], IsSecret: true},
			{Name: "OUTSIDER_AGENT_SECRET", Value: agentSecrets[agentOutsider], IsSecret: true},
		}))
	built, err := harness.EnsureReleaseService(t).Build(t.Context(), service.BuildReleaseInput{
		ProjectID:    projectID,
		Applications: []service.BuildApplication{{Document: shop}, {Document: outsider}},
		OAuth:        &service.CreateOAuthSettingsInput{ProjectID: projectID, Enabled: true},
	})
	require.NoError(t, err)
	pointers, err := projectContent(t, service.WithAuthzListUnrestricted(t.Context()), projectID).Pointers()
	require.NoError(t, err)
	for _, pointer := range built.Release.Pointers {
		if pointer.Kind == domain.ReleasePointerKindOauth || pointer.Kind == domain.ReleasePointerKindApplication {
			pointers = append(pointers, pointer)
		}
	}
	created, err := harness.EnsureReleaseService(t).Create(t.Context(), service.CreateReleaseInput{ProjectID: projectID, Pointers: releasePointers(pointers)})
	require.NoError(t, err)
	_, err = harness.EnsureDeploymentService(t).Deploy(t.Context(), service.DeployInput{
		ProjectID: projectID, ReleaseID: created.Release.ID, To: domain.DeployToPrimary(), Reason: domain.DeploymentReasonDeploy,
	})
	require.NoError(t, err)
}

// webSignIn signs the fixture's person in to Shop's web app and returns the
// access token its backend keeps: the subject of an exchange.
func webSignIn(t *testing.T, f signInFixture) string {
	t.Helper()
	request := &domain.AuthRequest{
		ProjectID:   f.project.ID,
		ClientID:    agentShopWeb,
		RedirectURI: redirectOf(agentShopWeb),
		State:       "state-of-the-client",
		Scopes:      []string{"user.read", "project.read"},
		Resource:    "https://api.acme.test/api/v1",
		Issuer:      signInIssuerOrigin + "/oauth/" + f.project.ID,
	}
	nonce, err := service.NewAuthRequestService(harness.EnsureServiceDB(t), harness.EnsureKeyService(t)).
		Create(middleware.WithCorrelation(t.Context()), request)
	require.NoError(t, err)
	resp, opened := startSignIn(t, f, request.ID, signInIssuerOrigin, &http.Cookie{Name: "_zauth_" + request.ID, Value: nonce})
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(opened))
	flow := signedIn{cookie: flowCookieFrom(t, resp)}
	require.NoError(t, json.Unmarshal(opened, &flow.flowAnswer))
	flow = flow.next(t, "submit", map[string]any{"email": f.email})
	done := flow.next(t, "submit", map[string]any{"x-auth-methods#password": f.password})
	if done.Step.Name == "consent" {
		done = done.next(t, "accept", map[string]any{"scopes": []string{"user.read", "project.read"}})
	}
	query := redirected(t, done, request)
	f.exchange(t, done)
	token, err := f.redeem(t, request, query.Get("code"))
	require.NoError(t, err)
	return token
}

// agentToken posts form to the project's token endpoint as clientID.
func agentToken(t *testing.T, f signInFixture, clientID string, form url.Values, headers ...map[string]string) (*http.Response, map[string]any) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.EnsureTestServer(t).URL+"/oauth/"+f.project.ID+"/token", strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, set := range headers {
		for k, v := range set {
			req.Header.Set(k, v)
		}
	}
	req.SetBasicAuth(url.QueryEscape(clientID), url.QueryEscape(agentSecrets[clientID]))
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

// exchangeForm is a token exchange of subject for the agent API.
func exchangeForm(subject string, set url.Values) url.Values {
	form := url.Values{
		"grant_type":         {"urn:ietf:params:oauth:grant-type:token-exchange"},
		"subject_token":      {subject},
		"subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"},
		"resource":           {agentShopAPI},
	}
	for k, v := range set {
		form[k] = v
	}
	return form
}

// agentClaims are the claims of an agent's token the tests read.
type agentClaims struct {
	Issuer       string         `json:"iss"`
	Subject      string         `json:"sub"`
	Audience     []string       `json:"aud"`
	ClientID     string         `json:"client_id"`
	Scope        string         `json:"scope"`
	SessionID    string         `json:"sid"`
	DelegationID string         `json:"delegation_id"`
	Actor        map[string]any `json:"act"`
}

func claimsOf(t *testing.T, token string) agentClaims {
	t.Helper()
	parts := strings.Split(token, ".")
	require.Len(t, parts, 3)
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)
	var claims agentClaims
	require.NoError(t, json.Unmarshal(payload, &claims))
	return claims
}

// TestOAuthAgentTokens is story step 3 of the MVP (agent-authority.md §2):
// Shop's support agent gets a token in its own name, and one that acts for
// the person signed in to Shop's web app, under a delegation that ends with
// everything exchanged from it.
func TestOAuthAgentTokens(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	deployAgentShop(t, f.project.ID)
	subject := webSignIn(t, f)
	verifier := service.NewProjectTokenVerifier(harness.EnsureKeyService(t), harness.EnsureServiceDB(t))

	t.Run("the agent gets a token in its own name", func(t *testing.T) {
		t.Parallel()
		resp, body := agentToken(t, f, agentShopAgent, url.Values{"grant_type": {"client_credentials"}, "resource": {agentShopAPI}, "scope": {"orders.read"}})
		require.Equal(t, http.StatusOK, resp.StatusCode, body)
		claims := claimsOf(t, body["access_token"].(string))
		assert.Equal(t, helpers.ConsoleOrigin+"/oauth/"+f.project.ID, claims.Issuer, "the back channel's issuer")
		assert.Equal(t, agentShopAgent, claims.Subject)
		assert.Equal(t, agentShopAgent, claims.ClientID)
		assert.Equal(t, []string{agentShopAPI}, claims.Audience)
		assert.Equal(t, "orders.read", claims.Scope)
		assert.Empty(t, claims.SessionID, "it acts for nobody")
		assert.Nil(t, claims.Actor)

		verified, err := verifier.Verify(t.Context(), f.project.ID, body["access_token"].(string))
		require.NoError(t, err)
		assert.Empty(t, verified.UserID)
		assert.False(t, verified.Delegated())
	})

	t.Run("client_credentials needs one resource the agent may ask for", func(t *testing.T) {
		t.Parallel()
		resp, body := agentToken(t, f, agentShopAgent, url.Values{"grant_type": {"client_credentials"}})
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		assert.Equal(t, "invalid_request", body["error"])
		resp, body = agentToken(t, f, agentOutsider, url.Values{"grant_type": {"client_credentials"}, "resource": {agentShopAPI}})
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		assert.Equal(t, "invalid_target", body["error"], "the API is Shop's own")
	})

	t.Run("the agent acts for the person, and a revoked delegation ends the chain", func(t *testing.T) {
		t.Parallel()
		resp, body := agentToken(t, f, agentShopAgent, exchangeForm(subject, url.Values{"scope": {"user.read"}}))
		require.Equal(t, http.StatusOK, resp.StatusCode, body)
		assert.Equal(t, "urn:ietf:params:oauth:token-type:access_token", body["issued_token_type"])
		assert.Equal(t, "Bearer", body["token_type"])
		acting := body["access_token"].(string)
		claims := claimsOf(t, acting)
		web := claimsOf(t, subject)
		assert.Equal(t, web.Issuer, claims.Issuer, "copied from the subject token")
		assert.Equal(t, f.userID, claims.Subject)
		assert.Equal(t, agentShopAgent, claims.ClientID)
		assert.Equal(t, []string{agentShopAPI}, claims.Audience)
		assert.Equal(t, "user.read", claims.Scope)
		assert.Equal(t, web.SessionID, claims.SessionID)
		assert.Equal(t, map[string]any{"sub": agentShopAgent}, claims.Actor)
		require.True(t, strings.HasPrefix(claims.DelegationID, "dlg_"), claims.DelegationID)

		delegations := service.NewDelegationService(harness.EnsureServiceDB(t))
		root, err := delegations.Get(t.Context(), f.project.ID, claims.DelegationID)
		require.NoError(t, err)
		assert.Equal(t, domain.DelegationTypeExchange, root.Type)
		assert.Equal(t, f.userID, root.Grantor)
		assert.Equal(t, agentShopAgent, root.ClientID)

		// The agent hands the person on to a sub-task: the chain nests.
		resp, body = agentToken(t, f, agentShopAgent, exchangeForm(acting, nil))
		require.Equal(t, http.StatusOK, resp.StatusCode, body)
		nested := body["access_token"].(string)
		nestedClaims := claimsOf(t, nested)
		assert.Equal(t, map[string]any{"sub": agentShopAgent, "act": map[string]any{"sub": agentShopAgent}}, nestedClaims.Actor)
		child, err := delegations.Get(t.Context(), f.project.ID, nestedClaims.DelegationID)
		require.NoError(t, err)
		assert.Equal(t, root.ID, child.ParentID)

		verified, err := verifier.Verify(t.Context(), f.project.ID, nested)
		require.NoError(t, err)
		assert.True(t, verified.Delegated())
		assert.Equal(t, f.userID, verified.Grantor)

		_, err = delegations.Revoke(middleware.WithCorrelation(t.Context()), f.project.ID, root.ID)
		require.NoError(t, err)
		for _, token := range []string{acting, nested} {
			_, err = verifier.Verify(t.Context(), f.project.ID, token)
			assert.True(t, errors.Is(err, domain.ErrDelegationNotActive()), "%v", err)
			assert.True(t, errors.Is(err, domain.ErrTokenRevoked()), "%v", err)
		}
		resp, body = agentToken(t, f, agentShopAgent, exchangeForm(nested, nil))
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		assert.Equal(t, "invalid_grant", body["error"], "a revoked chain exchanges nothing")

		// The person's own token stands: revoking the agent's delegation
		// does not sign them out.
		_, err = verifier.Verify(t.Context(), f.project.ID, subject)
		require.NoError(t, err)
	})

	refusals := []struct {
		name     string
		clientID string
		subject  func(t *testing.T) string
		set      url.Values
		want     string
	}{
		{
			name: "an agent of another application", clientID: agentOutsider,
			subject: func(*testing.T) string { return subject }, want: "invalid_target",
		},
		{
			name: "a scope the person's token does not hold", clientID: agentShopAgent,
			subject: func(*testing.T) string { return subject }, set: url.Values{"scope": {"orders.read"}}, want: "invalid_scope",
		},
		{
			name: "a client's own token as the subject", clientID: agentShopAgent,
			subject: func(t *testing.T) string {
				_, body := agentToken(t, f, agentShopAgent, url.Values{"grant_type": {"client_credentials"}, "resource": {agentShopAPI}})
				return body["access_token"].(string)
			},
			want: "invalid_grant",
		},
		{
			name: "text that is no token", clientID: agentShopAgent,
			subject: func(*testing.T) string { return "not-a-token" }, want: "invalid_grant",
		},
		{
			name: "an actor token", clientID: agentShopAgent,
			subject: func(*testing.T) string { return subject },
			set:     url.Values{"actor_token": {"x"}, "actor_token_type": {"urn:ietf:params:oauth:token-type:access_token"}}, want: "invalid_request",
		},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			resp, body := agentToken(t, f, tt.clientID, exchangeForm(tt.subject(t), tt.set))
			assert.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
			assert.Equal(t, tt.want, body["error"], body)
		})
	}

	t.Run("an agent of another application may not act for Shop's users", func(t *testing.T) {
		t.Parallel()
		// The API is open to the outsider, so the refusal is the
		// same-application rule, not the API's.
		resp, body := agentToken(t, f, agentOutsider, url.Values{"grant_type": {"client_credentials"}, "resource": {agentShopMCP}})
		require.Equal(t, http.StatusOK, resp.StatusCode, body)
		resp, body = agentToken(t, f, agentOutsider, exchangeForm(subject, url.Values{"resource": {agentShopMCP}}))
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		assert.Equal(t, "invalid_grant", body["error"], body)
	})
}
