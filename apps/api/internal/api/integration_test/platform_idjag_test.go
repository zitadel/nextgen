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

// trustedPlatformMember is a person of the platform project who belongs to
// a team of it, which trusts an issuer that signs identity assertions for
// them.
type trustedPlatformMember struct {
	userID, email, teamID, issuer string
}

// newTrustedPlatformMember makes a person of projectID, the platform
// project, a member of a new team of it whose trusted issuer is a new issuer
// of the harness's assertion issuer.
func newTrustedPlatformMember(t *testing.T, projectID, schemaURL string) trustedPlatformMember {
	t.Helper()
	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: projectID, Name: helpers.TeamName()})
	require.NoError(t, err)
	m := trustedPlatformMember{
		userID: "user_" + helpers.RandString(8),
		email:  strings.ToLower(helpers.RandString(10)) + "@example.com",
		teamID: team.ID,
		issuer: harness.EnsureAssertionIssuer(t).Issuer(strings.ToLower(helpers.RandString(10))),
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
	m.trust(t, projectID, true)
	return m
}

// trust turns the member's team's trusted issuer on or off.
func (m trustedPlatformMember) trust(t *testing.T, projectID string, enabled bool) {
	t.Helper()
	_, err := service.NewTrustedIssuerService(harness.EnsureServiceDB(t)).Set(middleware.WithCorrelation(t.Context()),
		service.SetTeamTrustedIssuerInput{ProjectID: projectID, TeamID: m.teamID, Issuer: m.issuer, Enabled: enabled})
	require.NoError(t, err)
}

// TestPlatformIDJAGOnTheMCPEndpoint pins what a token the platform issuer
// signs on an identity assertion does through Zitadel's MCP endpoint: it
// stands in no session, only while its id_jag delegation, its user and the
// user's membership of the trusting team stand; it reads what the person
// may read, and changes nothing, whatever the person may change.
func TestPlatformIDJAGOnTheMCPEndpoint(t *testing.T) {
	t.Parallel()
	platform := harness.EnsurePlatformProject(t)
	member := newTrustedPlatformMember(t, platform.ID, apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL))
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	harness.SeedProjectViewer(t, project.ID, member.userID)

	grants := service.NewAssertionGrantService(harness.EnsureServiceDB(t), harness.EnsureKeyService(t))
	scopes, err := internalapi.AssertionScopes()
	require.NoError(t, err)
	grant := func(t *testing.T, email, jti string) (service.IssuedTokens, error) {
		t.Helper()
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
	server := newMCPServer(t)
	session, err := sdk.NewClient(&sdk.Implementation{Name: "claude", Version: "0"}, nil).Connect(t.Context(), &sdk.StreamableClientTransport{
		Endpoint:   server.URL,
		HTTPClient: &http.Client{Transport: projectSecret{secret: issued.AccessToken}},
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	call := func(t *testing.T, name string, arguments map[string]any) *sdk.CallToolResult {
		t.Helper()
		result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: arguments})
		require.NoError(t, err)
		return result
	}

	// Sequential: the last steps end the token.
	t.Run("a read the person may make", func(t *testing.T) {
		read := call(t, "queryUsers", map[string]any{"project_id": project.ID})
		require.False(t, read.IsError, mcpText(t, read))
		me := call(t, "getMyUser", nil)
		require.False(t, me.IsError, mcpText(t, me))
		assert.Contains(t, mcpText(t, me), member.userID, "the team's member with the assertion's email")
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

	t.Run("an email no active member has", func(t *testing.T) {
		_, err := grant(t, "nobody-"+helpers.RandString(6)+"@example.com", helpers.RandString(16))
		assert.ErrorIs(t, err, domain.ErrUserNotFound())
	})

	t.Run("turning the issuer off ends the token", func(t *testing.T) {
		require.True(t, takes(t, issued.AccessToken))
		member.trust(t, platform.ID, false)
		assert.False(t, takes(t, issued.AccessToken), "the endpoint takes the token no longer")
		_, err := grant(t, member.email, helpers.RandString(16))
		assert.ErrorIs(t, err, domain.ErrUserNotFound(), "nor trades another assertion")
		member.trust(t, platform.ID, true)
	})

	t.Run("removing the member ends the token", func(t *testing.T) {
		again, err := grant(t, member.email, helpers.RandString(16))
		require.NoError(t, err)
		require.True(t, takes(t, again.AccessToken))
		require.NoError(t, harness.EnsureTeamService(t).RemoveMember(middleware.WithCorrelation(t.Context()), platform.ID, member.teamID, member.userID))
		assert.False(t, takes(t, again.AccessToken))
		_, err = grant(t, member.email, helpers.RandString(16))
		assert.ErrorIs(t, err, domain.ErrUserNotFound(), "a removed member gets no token")
	})
}

// TestOAuthPlatformIDJAG trades an identity assertion of a team's trusted
// issuer at the platform issuer's token endpoint, as Claude does for a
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
		"the API itself":             {form: url.Values{"resource": {helpers.APIAudience}}, error: "invalid_target"},
		"a customer issuer's aud":    {set: map[string]any{"aud": issuer + "/proj_other"}, error: "invalid_grant"},
		"an assertion for 10 min":    {set: map[string]any{"exp": time.Now().Add(10 * time.Minute).Unix()}, error: "invalid_grant"},
		"another client's assertion": {set: map[string]any{"client_id": "https://other.example/client.json"}, error: "invalid_grant"},
		"an email no member has":     {set: map[string]any{"email": "nobody-" + helpers.RandString(6) + "@example.com"}, error: "access_denied"},
		"a scope that writes":        {set: map[string]any{"scope": "user.write"}, error: "invalid_scope"},
		"a scope no API has":         {set: map[string]any{"scope": "no.such"}, error: "invalid_scope"},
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

	t.Run("an issuer the team no longer trusts", func(t *testing.T) {
		member.trust(t, domain.PlatformProjectID, false)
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
