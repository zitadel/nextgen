//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	shopMCPServer = "https://shop.example/mcp"
	shopAdminAPI  = "https://shop.example/admin"
)

// shopDeclaration is the contract's Shop (agent-authority.md §1): an MCP
// server open to third parties, whose tokens live two minutes, and an
// admin API that only Shop's own clients may ask for.
func shopDeclaration(t *testing.T) []byte {
	t.Helper()
	doc, err := json.Marshal(map[string]any{
		"slug": "shop",
		"name": "Shop",
		"clients": []any{map[string]any{
			"slug": "mcp", "client_id": "shop-mcp-" + helpers.RandString(6), "type": "confidential",
			"grant_types": []string{"authorization_code"}, "redirect_uris": []string{"https://shop.example/callback"},
			"secret": "${{ SHOP_MCP_SECRET }}",
		}},
		"apis": []any{
			map[string]any{
				"slug": "support", "identifier": shopMCPServer, "kind": "mcp", "name": "Shop support",
				"third_party": true, "access_token_lifetime": "2m", "clients": []string{"mcp"},
				"scopes": []any{
					map[string]any{"name": "orders.read", "description": "See your orders"},
					map[string]any{"name": "refunds.write", "description": "Refund your orders"},
				},
			},
			map[string]any{
				"slug": "admin", "identifier": shopAdminAPI, "kind": "http", "name": "Shop admin",
				"scopes": []any{map[string]any{"name": "orders.delete", "description": "Delete orders"}},
			},
		},
	})
	require.NoError(t, err)
	return doc
}

// deployShop adds Shop to what the fixture's project serves, with its issuer
// on, as applyLoginConfig would.
func deployShop(t *testing.T, projectID string) {
	t.Helper()
	require.NoError(t, harness.EnsureVariableService(t).SetVariables(t.Context(),
		domain.VariableOwner{ProjectID: projectID}, nil,
		[]service.VariableToSet{{Name: "SHOP_MCP_SECRET", Value: "shop-mcp-secret", IsSecret: true}}))
	built, err := harness.EnsureReleaseService(t).Build(t.Context(), service.BuildReleaseInput{
		ProjectID:    projectID,
		Applications: []service.BuildApplication{{Document: shopDeclaration(t)}},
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

// TestOAuthCustomerAPI is story step 1 of the MVP (agent-authority.md §1),
// over HTTP from end to end: a project whose login config declares an MCP
// server open to third parties admits an MCP client that nobody registered,
// the consent screen shows the API's own words for its scopes, and the
// token is for that API alone, with its scopes and its lifetime. What the
// API does not declare is refused before anyone signs in.
func TestOAuthCustomerAPI(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	host := harness.EnsureClientDocumentHost(t)
	mcpClient := func(t *testing.T) documentClient {
		t.Helper()
		return documentClient{
			f: f,
			clientID: host.Publish(t, "/"+helpers.RandString(10)+"/client-metadata.json", map[string]any{
				"client_name":                "Example Agent",
				"redirect_uris":              []string{"http://127.0.0.1/callback"},
				"grant_types":                []string{"authorization_code", "refresh_token"},
				"token_endpoint_auth_method": "none",
			}),
			redirectURI: "http://127.0.0.1:51007/callback",
			verifier:    helpers.RandString(48),
		}
	}
	metadata := func(t *testing.T) map[string]any {
		t.Helper()
		resp, raw := browser(t, http.MethodGet, "/.well-known/oauth-authorization-server/oauth/"+f.project.ID, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var doc map[string]any
		require.NoError(t, json.Unmarshal(raw, &doc))
		return doc
	}

	// Before Shop declares an API open to third parties, the project's
	// issuer admits no client document.
	assert.NotEqual(t, true, metadata(t)["client_id_metadata_document_supported"])
	deployShop(t, f.project.ID)
	require.Equal(t, true, metadata(t)["client_id_metadata_document_supported"], "a third-party API lets MCP clients in")

	t.Run("an MCP client signs a person in and gets a token for the MCP server", func(t *testing.T) {
		t.Parallel()
		client := mcpClient(t)
		resp, raw := client.authorize(t, map[string]string{"resource": shopMCPServer, "scope": "orders.read refunds.write"})
		require.Equal(t, http.StatusFound, resp.StatusCode, string(raw))
		asked, cookie := client.signInToConsent(t, resp)

		require.NotNil(t, asked.Step.Consent)
		assert.Equal(t, shopMCPServer, asked.Step.Consent.Resource)
		assert.Equal(t, "Shop support", asked.Step.Consent.ResourceName)
		descriptions := map[string]string{}
		for _, scope := range asked.Step.Consent.Scopes {
			descriptions[scope.Name] = scope.Description
		}
		assert.Equal(t, map[string]string{"orders.read": "See your orders", "refunds.write": "Refund your orders"}, descriptions)

		done, _ := client.step(t, "/flows/"+asked.ID+"/submit", map[string]any{
			"action": "accept", "fields": map[string]any{"scopes": []string{"orders.read", "refunds.write"}},
		}, cookie)
		require.Equal(t, "redirect", done.Step.Complete)
		answer, err := url.Parse(done.RedirectURI)
		require.NoError(t, err)
		f.exchange(t, signedIn{flowAnswer: done})

		resp, tokens := client.token(t, url.Values{"grant_type": {"authorization_code"}, "code": {answer.Query().Get("code")},
			"redirect_uri": {client.redirectURI}, "code_verifier": {client.verifier}, "resource": {shopMCPServer}})
		require.Equal(t, http.StatusOK, resp.StatusCode, tokens)
		access := tokens["access_token"].(string)
		parts := strings.Split(access, ".")
		require.Len(t, parts, 3)
		rawHeader, err := base64.RawURLEncoding.DecodeString(parts[0])
		require.NoError(t, err)
		var header struct {
			Type string `json:"typ"`
		}
		require.NoError(t, json.Unmarshal(rawHeader, &header))
		assert.Equal(t, "at+jwt", header.Type)
		payload, err := base64.RawURLEncoding.DecodeString(parts[1])
		require.NoError(t, err)
		var claims struct {
			Issuer   string   `json:"iss"`
			Subject  string   `json:"sub"`
			Audience []string `json:"aud"`
			ClientID string   `json:"client_id"`
			Scope    string   `json:"scope"`
			JWTID    string   `json:"jti"`
			IssuedAt int64    `json:"iat"`
			Expiry   int64    `json:"exp"`
		}
		require.NoError(t, json.Unmarshal(payload, &claims))
		assert.Equal(t, signInIssuerOrigin+"/oauth/"+f.project.ID, claims.Issuer)
		assert.Equal(t, f.userID, claims.Subject)
		assert.Equal(t, []string{shopMCPServer}, claims.Audience)
		assert.Equal(t, client.clientID, claims.ClientID)
		assert.Equal(t, "orders.read refunds.write", claims.Scope)
		assert.NotEmpty(t, claims.JWTID)
		assert.Equal(t, int64(120), claims.Expiry-claims.IssuedAt, "the API's access_token_lifetime")
	})

	refusals := []struct {
		name, resource, scope, want string
	}{
		{name: "a resource no API declares", resource: "https://shop.example/other", scope: "orders.read", want: "invalid_target"},
		{name: "a scope the API does not define", resource: shopMCPServer, scope: "orders.read user.read", want: "invalid_scope"},
		{name: "an API closed to third parties", resource: shopAdminAPI, scope: "orders.delete", want: "invalid_target"},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			resp, raw := mcpClient(t).authorize(t, map[string]string{"resource": tt.resource, "scope": tt.scope})
			require.Equal(t, http.StatusFound, resp.StatusCode, string(raw))
			location, err := resp.Location()
			require.NoError(t, err)
			assert.Equal(t, tt.want, location.Query().Get("error"), location.String())
			assert.Empty(t, location.Query().Get("auth_request"), "nobody is asked to sign in")
		})
	}
}

// signInToConsent follows the authorization endpoint's answer resp through
// the sign-in, up to the consent step.
func (c documentClient) signInToConsent(t *testing.T, resp *http.Response) (flowAnswer, *http.Cookie) {
	t.Helper()
	location, err := resp.Location()
	require.NoError(t, err)
	handle := location.Query().Get("auth_request")
	require.NotEmpty(t, handle, location.String())
	require.Len(t, resp.Cookies(), 1)
	flow, cookie := c.step(t, "/flows", map[string]any{"project_id": c.f.project.ID, "purpose": "login", "auth_request_id": handle}, resp.Cookies()[0])
	submit := "/flows/" + flow.ID + "/submit"
	flow, cookie = c.step(t, submit, map[string]any{"action": "submit", "fields": map[string]string{"email": c.f.email}}, cookie)
	flow, cookie = c.step(t, submit, map[string]any{"action": "submit", "fields": map[string]string{"x-auth-methods#password": c.f.password}}, cookie)
	require.Equal(t, "consent", flow.Step.Name)
	return flow, cookie
}
