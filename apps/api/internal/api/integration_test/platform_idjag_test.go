//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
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

// trustedPlatformMember is a person of the platform project who belongs to a team
// of it, which trusts an issuer that signs identity assertions for them.
type trustedPlatformMember struct {
	userID, email, teamID, issuer string
}

// newTrustedPlatformMember makes a person of projectID, the platform project, a
// member of a new team of it whose trusted issuer is a new issuer of the
// harness's assertion issuer.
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

func assertionGrants(t *testing.T) *service.AssertionGrantService {
	t.Helper()
	return service.NewAssertionGrantService(harness.EnsureServiceDB(t), harness.EnsureKeyService(t), harness.EnsureTeamConnectionService(t),
		service.NewTrustedIssuerService(harness.EnsureServiceDB(t)), harness.TeamSubjectService(t))
}

// TestPlatformIDJAGOnTheAPI pins what a token the platform issuer signs on
// an identity assertion does through Zitadel's MCP endpoint
// (agent-authority.md §2, "ID-JAG on the platform issuer"): it stands in no
// session, only while its id_jag delegation stands; its scopes are a
// ceiling over the person's own grants; and it lets nobody in or out.
func TestPlatformIDJAGOnTheAPI(t *testing.T) {
	t.Parallel()
	platform := harness.EnsurePlatformProject(t)
	member := newTrustedPlatformMember(t, platform.ID, apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL))
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	harness.SeedProjectViewer(t, project.ID, member.userID)

	grants := assertionGrants(t)
	trusted, err := grants.Trusted(t.Context(), platform.ID, member.issuer)
	require.NoError(t, err)
	require.NotNil(t, trusted, "the team's trusted issuer")
	assert.False(t, trusted.Connection())
	scopes, err := internalapi.PersonScopes()
	require.NoError(t, err)
	issued, err := grants.Grant(middleware.WithCorrelation(t.Context()), service.AssertionGrantInput{
		ProjectID: platform.ID,
		Issuer:    helpers.AccessTokenIssuer,
		Trusted:   trusted,
		Subject:   "claude-user-" + helpers.RandString(6),
		Email:     strings.ToUpper(member.email),
		JTI:       helpers.RandString(16),
		ExpiresAt: time.Now().Add(4 * time.Minute),
		ClientID:  claudeClient,
		Resource:  helpers.EndpointAudience,
		Scopes:    scopes,
	})
	require.NoError(t, err)
	assert.Empty(t, issued.RefreshToken)

	server := newMCPServer(t)
	client := sdk.NewClient(&sdk.Implementation{Name: "claude", Version: "0"}, nil)
	session, err := client.Connect(t.Context(), &sdk.StreamableClientTransport{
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

	// Sequential: the last step turns the issuer off.
	t.Run("a read the person may make", func(t *testing.T) {
		read := call(t, "queryUsers", map[string]any{"project_id": project.ID})
		require.False(t, read.IsError, mcpText(t, read))
		me := call(t, "getMyUser", nil)
		require.False(t, me.IsError, mcpText(t, me))
		assert.Contains(t, mcpText(t, me), member.userID, "the team's member with the assertion's email")
	})

	t.Run("a scope the token holds and the person does not", func(t *testing.T) {
		require.Contains(t, scopes, "user.write")
		write := call(t, "deleteUser", map[string]any{"project_id": project.ID, "user_id": member.userID})
		require.True(t, write.IsError, mcpText(t, write))
		assert.NotContains(t, mcpText(t, write), "auth.scope_insufficient", "the token holds the scope; the person's grants refuse it")
	})

	t.Run("letting someone in asks a person", func(t *testing.T) {
		joined := call(t, "createTeamMembership", map[string]any{
			"team_id": member.teamID,
			"body":    map[string]any{"user_id": platformUser(t)},
		})
		require.True(t, joined.IsError, mcpText(t, joined))
		assert.Contains(t, mcpText(t, joined), "auth.approval_required")
	})

	t.Run("the platform's own sign-in asks a person", func(t *testing.T) {
		applied := call(t, "applyLoginConfig", map[string]any{"project_id": platform.ID, "body": map[string]any{}})
		require.True(t, applied.IsError, mcpText(t, applied))
		assert.Contains(t, mcpText(t, applied), "auth.approval_required")
	})

	t.Run("turning the issuer off ends the token", func(t *testing.T) {
		member.trust(t, platform.ID, false)
		_, ok, _ := harness.EnsureSecurityHandler(t).CredentialOfBearer(internalapi.ThroughEndpointContext(t.Context()), issued.AccessToken)
		assert.False(t, ok, "the endpoint takes the token no longer")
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
	token := func(t *testing.T, set map[string]any, form url.Values) (*http.Response, map[string]any) {
		t.Helper()
		values := url.Values{
			"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
			"assertion":  {idp.Sign(t, "oauth-id-jag+jwt", claims(set))},
			"client_id":  {clientID},
		}
		for k, v := range form {
			values[k] = v
		}
		return platformToken(t, values)
	}

	resp, body := token(t, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, body)
	got := claimsOf(t, body["access_token"].(string))
	assert.Equal(t, issuer, got.Issuer)
	assert.Equal(t, member.userID, got.Subject)
	assert.Equal(t, []string{helpers.EndpointAudience}, got.Audience, "Zitadel's MCP endpoint, the only resource")
	assert.Empty(t, got.SessionID)
	require.True(t, strings.HasPrefix(got.DelegationID, "dlg_"), got.DelegationID)
	offered, err := internalapi.PersonScopes()
	require.NoError(t, err)
	assert.ElementsMatch(t, offered, strings.Fields(got.Scope), "what the endpoint offers a person, as neither names scopes")
	assert.NotContains(t, body, "refresh_token")

	t.Run("a URL below the endpoint is the endpoint", func(t *testing.T) {
		resp, body := token(t, map[string]any{"scope": "user.read"}, url.Values{"resource": {helpers.EndpointAudience + "/x/users/readonly"}})
		require.Equal(t, http.StatusOK, resp.StatusCode, body)
		got := claimsOf(t, body["access_token"].(string))
		assert.Equal(t, []string{helpers.EndpointAudience}, got.Audience)
		assert.Equal(t, "user.read", got.Scope)
	})

	for name, tc := range map[string]struct {
		set   map[string]any
		form  url.Values
		error string
	}{
		"the API itself":          {form: url.Values{"resource": {helpers.APIAudience}}, error: "invalid_target"},
		"a customer issuer's aud": {set: map[string]any{"aud": issuer + "/proj_other"}, error: "invalid_grant"},
		"an email no member has":  {set: map[string]any{"email": "nobody-" + helpers.RandString(6) + "@example.com"}, error: "access_denied"},
		"a scope no person's has": {set: map[string]any{"scope": "no.such"}, error: "invalid_scope"},
	} {
		t.Run(name, func(t *testing.T) {
			resp, body := token(t, tc.set, tc.form)
			assert.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
			assert.Equal(t, tc.error, body["error"], body)
		})
	}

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
