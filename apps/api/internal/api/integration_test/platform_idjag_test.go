//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/api/middleware"
	platformbootstrap "github.com/zitadel/nextgen/internal/bootstrap/platform"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// claudeClient stands in for the client ID metadata document Claude signs
// in with.
const claudeClient = "https://claude.example/oauth/client-metadata.json"

// trustedPlatformMember is a person of the platform project whose email
// is at the domain of an id_jag connection of it, which trusts an issuer
// that signs identity assertions for them. They also belong to a team.
type trustedPlatformMember struct {
	userID, email, teamID, issuer, slug string
	connectionID                        string
}

// newTrustedPlatformMember makes a person of projectID, the platform
// project, with an email at a new domain, a member of a new team of it, and
// trusts a new issuer of the harness's assertion issuer for that domain with
// a new id_jag connection.
func newTrustedPlatformMember(t *testing.T, projectID, schemaURL string) trustedPlatformMember {
	t.Helper()
	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: projectID, Name: helpers.TeamName()})
	require.NoError(t, err)
	m := trustedPlatformMember{
		userID: "user_" + helpers.RandString(8),
		email:  strings.ToLower(helpers.RandString(10)) + "@" + strings.ToLower(helpers.RandString(8)) + ".example.com",
		teamID: team.ID,
		issuer: harness.EnsureAssertionIssuer(t).Issuer(strings.ToLower(helpers.RandString(10))),
		slug:   "claude-" + strings.ToLower(helpers.RandString(8)),
	}
	email, err := domain.NewCreateAttribute("email", m.email, domain.AttributeUniquenessProject)
	require.NoError(t, err)
	require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
		ProjectID:               projectID,
		SchemaURL:               schemaURL,
		ID:                      m.userID,
		InitialMembershipTeamID: &team.ID,
		Attributes:              domain.CreateAttributes{*email},
	}))
	t.Cleanup(func() {
		_ = harness.EnsureServiceDB(t).Statements().DeleteUserByID(context.Background(), projectID, m.userID)
	})
	m.connectionID = m.trust(t, projectID, true, m.domain())
	return m
}

// domain is the part of the member's email after the @.
func (m trustedPlatformMember) domain() string {
	return m.email[strings.LastIndexByte(m.email, '@')+1:]
}

// trust publishes the member's id_jag connection, turned on or off, for
// domains, and returns its id.
func (m trustedPlatformMember) trust(t *testing.T, projectID string, enabled bool, domains ...string) string {
	t.Helper()
	return m.publish(t, projectID, map[string]any{"issuer": m.issuer, "domains": domains, "enabled": enabled})
}

// publish publishes the member's id_jag connection with block as its
// id_jag block, and returns its id.
func (m trustedPlatformMember) publish(t *testing.T, projectID string, block map[string]any) string {
	t.Helper()
	document, err := json.Marshal(map[string]any{
		"slug":         m.slug,
		"protocol":     "id_jag",
		"display_name": "Claude",
		"id_jag":       block,
	})
	require.NoError(t, err)
	out, err := harness.EnsureIDPConnectionService(t).CreateOrRevise(middleware.WithCorrelation(t.Context()), projectID, document)
	require.NoError(t, err)
	return out.Connection.ID
}

// TestPlatformIDJAGOnTheMCPEndpoint pins what a token the platform issuer
// signs on an identity assertion does through Zitadel's MCP endpoint: it
// stands in no session, only while its id_jag delegation and its user
// stand; it reads what the person may read, and changes nothing, whatever
// the person may change.
func TestPlatformIDJAGOnTheMCPEndpoint(t *testing.T) {
	t.Parallel()
	platform := harness.EnsurePlatformProject(t)
	member := newTrustedPlatformMember(t, platform.ID, apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL))
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	harness.SeedProjectViewer(t, project.ID, member.userID)

	scopes, err := internalapi.AssertionScopes()
	require.NoError(t, err)
	grant := func(t *testing.T, email, jti string) (service.IssuedTokens, error) {
		t.Helper()
		return grantPlatformAssertion(t, member, email, jti)
	}
	jti := helpers.RandString(16)
	issued, err := grant(t, strings.ToUpper(member.email), jti)
	require.NoError(t, err, "the email is matched as the user's attribute is")
	assert.Empty(t, issued.RefreshToken)

	takes := func(t *testing.T, token string) bool {
		t.Helper()
		_, ok, err := harness.EnsureSecurityHandler(t).CredentialOfBearer(internalapi.ThroughEndpointContext(t.Context()), token)
		require.NoError(t, err)
		return ok
	}
	call := claudeMCPSession(t, issued.AccessToken)

	// Sequential: the last steps end the token.
	t.Run("a read the person may make", func(t *testing.T) {
		read := call(t, "queryUsers", map[string]any{"project_id": project.ID})
		require.False(t, read.IsError, mcpText(t, read))
		me := call(t, "getMyUser", nil)
		require.False(t, me.IsError, mcpText(t, me))
		assert.Contains(t, mcpText(t, me), member.userID, "the user with the assertion's email")
	})

	t.Run("no change, whatever the person may change", func(t *testing.T) {
		require.NotContains(t, scopes, "team.write")
		renamed := call(t, "updateTeam", map[string]any{"team_id": member.teamID, "body": map[string]any{"name": helpers.TeamName()}})
		require.True(t, renamed.IsError, mcpText(t, renamed))
		assert.Contains(t, mcpText(t, renamed), "auth.scope_insufficient")
	})

	t.Run("an assertion is used once", func(t *testing.T) {
		_, err := grant(t, member.email, jti)
		assert.ErrorIs(t, err, service.ErrAssertionReplayed)
	})

	t.Run("an email no active user has", func(t *testing.T) {
		_, err := grant(t, "nobody-"+helpers.RandString(6)+"@"+member.domain(), helpers.RandString(16))
		assert.ErrorIs(t, err, domain.ErrUserNotFound())
	})

	t.Run("an email outside the connection's domains", func(t *testing.T) {
		outside := "outside-" + helpers.RandString(6) + "@other.example.com"
		other, err := domain.NewCreateAttribute("email", outside, domain.AttributeUniquenessProject)
		require.NoError(t, err)
		otherID := "user_" + helpers.RandString(8)
		require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
			ProjectID:  platform.ID,
			SchemaURL:  apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL),
			ID:         otherID,
			Attributes: domain.CreateAttributes{*other},
		}))
		t.Cleanup(func() {
			_ = harness.EnsureServiceDB(t).Statements().DeleteUserByID(context.Background(), platform.ID, otherID)
		})
		_, err = grant(t, outside, helpers.RandString(16))
		assert.ErrorIs(t, err, domain.ErrUserNotFound(), "a user at another domain is not the issuer's to name")
	})

	t.Run("turning the connection off ends the token", func(t *testing.T) {
		require.True(t, takes(t, issued.AccessToken))
		member.trust(t, platform.ID, false, member.domain())
		assert.False(t, takes(t, issued.AccessToken), "the endpoint takes the token no longer")
		_, err := grant(t, member.email, helpers.RandString(16))
		assert.ErrorIs(t, err, domain.ErrUserNotFound(), "nor trades another assertion")
		member.trust(t, platform.ID, true, member.domain())
	})

	t.Run("dropping the user's domain ends the token", func(t *testing.T) {
		again, err := grant(t, member.email, helpers.RandString(16))
		require.NoError(t, err)
		require.True(t, takes(t, again.AccessToken))
		member.trust(t, platform.ID, true, "elsewhere.example.com")
		assert.False(t, takes(t, again.AccessToken), "the new revision revoked its delegation")
		_, err = grant(t, member.email, helpers.RandString(16))
		assert.ErrorIs(t, err, domain.ErrUserNotFound(), "a user outside the domains gets no token")
	})
}

// grantPlatformAssertion trades an assertion of the member's issuer for
// email at the platform issuer, as the token endpoint does after checking
// the assertion, with every scope an assertion may get.
func grantPlatformAssertion(t *testing.T, member trustedPlatformMember, email, jti string) (service.IssuedTokens, error) {
	t.Helper()
	platform := harness.EnsurePlatformProject(t)
	scopes, err := internalapi.AssertionScopes()
	require.NoError(t, err)
	grants := service.NewAssertionGrantService(harness.EnsureServiceDB(t), harness.EnsureKeyService(t))
	trusted, err := grants.Trusted(t.Context(), platform.ID, member.issuer)
	require.NoError(t, err)
	if trusted == nil {
		return service.IssuedTokens{}, domain.ErrUserNotFound()
	}
	return grants.Grant(middleware.WithCorrelation(t.Context()), service.AssertionGrantInput{
		ProjectID: platform.ID,
		Issuer:    helpers.AccessTokenIssuer,
		Trusted:   trusted,
		Email:     email,
		JTI:       jti,
		ExpiresAt: time.Now().Add(4 * time.Minute),
		ClientID:  claudeClient,
		Resource:  helpers.EndpointAudience,
		Scopes:    scopes,
	})
}

// claudeMCPSession connects to Zitadel's MCP endpoint with token, as Claude
// does, and returns a function that calls a tool there.
func claudeMCPSession(t *testing.T, token string) func(t *testing.T, name string, arguments map[string]any) *sdk.CallToolResult {
	t.Helper()
	server := newMCPServer(t)
	session, err := sdk.NewClient(&sdk.Implementation{Name: "claude", Version: "0"}, nil).Connect(t.Context(), &sdk.StreamableClientTransport{
		Endpoint:   server.URL,
		HTTPClient: &http.Client{Transport: projectSecret{secret: token}},
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return func(t *testing.T, name string, arguments map[string]any) *sdk.CallToolResult {
		t.Helper()
		result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: arguments})
		require.NoError(t, err)
		return result
	}
}

// TestPlatformIDJAGPlatformAdminReach pins ADR 098 §5: a token issued on an
// assertion for a platform admin reaches only what its user holds on each
// project, unless the connection's platform_admin_reach says otherwise.
// Turning it on is a new revision, which ends the tokens issued before.
func TestPlatformIDJAGPlatformAdminReach(t *testing.T) {
	t.Parallel()
	platform := harness.EnsurePlatformProject(t)
	member := newTrustedPlatformMember(t, platform.ID, apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL))
	grantPlatformOperator(t, member.userID)
	customer, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)

	reads := func(t *testing.T, token string) bool {
		t.Helper()
		result := claudeMCPSession(t, token)(t, "queryUsers", map[string]any{"project_id": customer.ID})
		return !result.IsError
	}

	before, err := grantPlatformAssertion(t, member, member.email, helpers.RandString(16))
	require.NoError(t, err)
	assert.NotContains(t, accessTokenClaimsOf(t, before.AccessToken), service.AccessTokenPlatformAdminReachClaim)
	assert.False(t, reads(t, before.AccessToken), "off by default: the platform admin's token reaches no project its user holds nothing on")

	member.publish(t, platform.ID, map[string]any{"issuer": member.issuer, "domains": []string{member.domain()}, "platform_admin_reach": true})
	after, err := grantPlatformAssertion(t, member, member.email, helpers.RandString(16))
	require.NoError(t, err)
	assert.Equal(t, true, accessTokenClaimsOf(t, after.AccessToken)[service.AccessTokenPlatformAdminReachClaim])
	assert.True(t, reads(t, after.AccessToken), "turned on, it reads as the platform admin would")
	_, takes, err := harness.EnsureSecurityHandler(t).CredentialOfBearer(internalapi.ThroughEndpointContext(t.Context()), before.AccessToken)
	require.NoError(t, err)
	assert.False(t, takes, "the revision ended the token issued before it")

	t.Run("the setting gives nobody else reach", func(t *testing.T) {
		peerID := "user_" + helpers.RandString(8)
		peerEmail := strings.ToLower(helpers.RandString(10)) + "@" + member.domain()
		email, err := domain.NewCreateAttribute("email", peerEmail, domain.AttributeUniquenessProject)
		require.NoError(t, err)
		require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
			ProjectID:  platform.ID,
			SchemaURL:  apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL),
			ID:         peerID,
			Attributes: domain.CreateAttributes{*email},
		}))
		t.Cleanup(func() {
			_ = harness.EnsureServiceDB(t).Statements().DeleteUserByID(context.Background(), platform.ID, peerID)
		})
		issued, err := grantPlatformAssertion(t, member, peerEmail, helpers.RandString(16))
		require.NoError(t, err)
		assert.False(t, reads(t, issued.AccessToken), "a platform user who is no platform admin reaches nothing more")
	})
}

// TestOAuthPlatformIDJAG trades an identity assertion of an id_jag
// connection's issuer at the platform issuer's token endpoint, as Claude does for a
// company whose Claude organization reaches Zitadel itself. The platform
// project is outside any test's own project, so this test removes it; it
// is not parallel because another test bootstraps the same project.
func TestOAuthPlatformIDJAG(t *testing.T) {
	projects := harness.EnsureProjectService(t)
	require.NoError(t, platformbootstrap.Ensure(t.Context(), projects, harness.EnsureServiceDB(t), true))
	t.Cleanup(func() {
		_, _ = harness.EnsureServiceDB(t).Statements().DeleteProjectByID(context.Background(), domain.PlatformProjectID)
	})
	documents := harness.EnsureClientDocumentHost(t)
	require.NoError(t, platformbootstrap.EnsureDeployed(t.Context(), helpers.BuiltinSchemaBaseURL, time.Now(),
		helpers.ConsoleOrigin, platformbootstrap.OAuth{Enabled: true, ClientDocumentHosts: []string{documents.Host()}},
		projects, harness.EnsureReleaseService(t), harness.EnsureDeploymentService(t)))
	schema, err := service.LatestSchemaByObjectType(t.Context(), harness.EnsureServiceDB(t).Statements(), domain.PlatformProjectID, "human-user")
	require.NoError(t, err)
	require.NotNil(t, schema, "the platform user schema the bootstrap deployed")
	member := newTrustedPlatformMember(t, domain.PlatformProjectID, schema.URL)
	idp := harness.EnsureAssertionIssuer(t)
	issuer := helpers.ConsoleOrigin + "/oauth"
	clientID := documents.Publish(t, "/"+helpers.RandString(10)+"/client-metadata.json", map[string]any{
		"client_name":                "Claude",
		"redirect_uris":              []string{"https://claude.example/callback"},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"token_endpoint_auth_method": "none",
	})

	claims := func(set map[string]any) map[string]any {
		now := time.Now()
		c := map[string]any{
			"iss":       member.issuer,
			"sub":       "claude-user-" + helpers.RandString(6),
			"aud":       issuer,
			"client_id": clientID,
			"jti":       helpers.RandString(16),
			"iat":       now.Unix(),
			"exp":       now.Add(4 * time.Minute).Unix(),
			"email":     member.email,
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
	trade := func(t *testing.T, assertion string, form url.Values) (*http.Response, map[string]any) {
		t.Helper()
		values := url.Values{
			"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
			"assertion":  {assertion},
			"client_id":  {clientID},
		}
		for k, v := range form {
			values[k] = v
		}
		return platformToken(t, values)
	}
	token := func(t *testing.T, set map[string]any, form url.Values) (*http.Response, map[string]any) {
		t.Helper()
		return trade(t, idp.Sign(t, "oauth-id-jag+jwt", claims(set)), form)
	}

	assertion := idp.Sign(t, "oauth-id-jag+jwt", claims(nil))
	resp, body := trade(t, assertion, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, body)
	got := accessTokenClaimsOf(t, body["access_token"].(string))
	assert.Equal(t, issuer, got["iss"])
	assert.Equal(t, member.userID, got["sub"])
	assert.Equal(t, []any{helpers.EndpointAudience}, got["aud"], "Zitadel's MCP endpoint, the only resource")
	assert.NotContains(t, got, "sid", "no person signed in for it")
	require.True(t, strings.HasPrefix(got["delegation_id"].(string), "dlg_"), got["delegation_id"])
	offered, err := internalapi.AssertionScopes()
	require.NoError(t, err)
	assert.ElementsMatch(t, offered, strings.Fields(got["scope"].(string)), "every read scope, as neither names scopes")
	assert.NotContains(t, body, "refresh_token")

	t.Run("the same assertion twice", func(t *testing.T) {
		resp, body := trade(t, assertion, nil)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
		assert.Equal(t, "invalid_grant", body["error"], body)
	})

	t.Run("a URL below the endpoint is the endpoint", func(t *testing.T) {
		resp, body := token(t, map[string]any{"scope": "user.read"}, url.Values{"resource": {helpers.EndpointAudience + "/x/users/readonly"}})
		require.Equal(t, http.StatusOK, resp.StatusCode, body)
		got := accessTokenClaimsOf(t, body["access_token"].(string))
		assert.Equal(t, []any{helpers.EndpointAudience}, got["aud"])
		assert.Equal(t, "user.read", got["scope"])
	})

	t.Run("the reads among the scopes the endpoint advertises", func(t *testing.T) {
		resp, body := token(t, nil, url.Values{"scope": {"openid user.read user.write project.read project.write"}})
		require.Equal(t, http.StatusOK, resp.StatusCode, body)
		assert.Equal(t, "user.read project.read", body["scope"], "the response names the scopes granted")
		assert.Equal(t, "user.read project.read", accessTokenClaimsOf(t, body["access_token"].(string))["scope"])
	})

	for name, tc := range map[string]struct {
		set   map[string]any
		form  url.Values
		error string
	}{
		"the API itself":              {form: url.Values{"resource": {helpers.APIAudience}}, error: "invalid_target"},
		"a customer issuer's aud":     {set: map[string]any{"aud": issuer + "/proj_other"}, error: "invalid_grant"},
		"an assertion for 10 min":     {set: map[string]any{"exp": time.Now().Add(10 * time.Minute).Unix()}, error: "invalid_grant"},
		"another client's assertion":  {set: map[string]any{"client_id": "https://other.example/client.json"}, error: "invalid_grant"},
		"an email no user has":        {set: map[string]any{"email": "nobody-" + helpers.RandString(6) + "@" + member.domain()}, error: "access_denied"},
		"an email at another domain":  {set: map[string]any{"email": member.email + ".other"}, error: "access_denied"},
		"another connection's tenant": {set: map[string]any{"aud_tenant": "idp_other"}, error: "invalid_grant"},
		"a scope that writes":         {set: map[string]any{"scope": "user.write"}, error: "invalid_scope"},
		"a scope no API has":          {set: map[string]any{"scope": "no.such"}, error: "invalid_scope"},
	} {
		t.Run(name, func(t *testing.T) {
			resp, body := token(t, tc.set, tc.form)
			assert.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
			assert.Equal(t, tc.error, body["error"], body)
		})
	}

	t.Run("a typ other than an ID-JAG's", func(t *testing.T) {
		resp, body := trade(t, idp.Sign(t, "JWT", claims(nil)), nil)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
		assert.Equal(t, "invalid_grant", body["error"], body)
	})

	t.Run("the connection's own tenant", func(t *testing.T) {
		resp, body := token(t, map[string]any{"aud_tenant": member.connectionID}, nil)
		assert.Equal(t, http.StatusOK, resp.StatusCode, body)
	})

	t.Run("an issuer the connection no longer trusts", func(t *testing.T) {
		member.trust(t, domain.PlatformProjectID, false, member.domain())
		resp, body := token(t, nil, nil)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
		assert.Equal(t, "invalid_grant", body["error"])
	})
}

// platformToken posts form to the platform issuer's token endpoint, at the
// server's public base, as a client that authenticates with nothing.
func platformToken(t *testing.T, form url.Values) (*http.Response, map[string]any) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.EnsureTestServer(t).URL+"/oauth/token", strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for k, v := range forwarded(t, helpers.ConsoleOrigin, "") {
		req.Header.Set(k, v)
	}
	//egress:allow integration-test harness talking to the server under test
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	return resp, body
}

// accessTokenClaimsOf reads the claims of an access token the test was just
// given, without checking its signature, which the API's tests do.
func accessTokenClaimsOf(t *testing.T, token string) map[string]any {
	t.Helper()
	parts := strings.Split(token, ".")
	require.Len(t, parts, 3)
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)
	var claims map[string]any
	require.NoError(t, json.Unmarshal(raw, &claims))
	return claims
}
