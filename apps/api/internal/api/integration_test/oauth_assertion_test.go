//go:build postgres_integration || spanner_integration || sqlite_integration

package integration_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/api/client"
	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/api/middleware"
	platformbootstrap "github.com/zitadel/nextgen/internal/bootstrap/platform"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/mcp"
	"github.com/zitadel/nextgen/internal/oauth"
	"github.com/zitadel/nextgen/internal/service"
)

// fakeAssertionIssuer is a trusted issuer of identity assertions the test
// serves itself: its discovery document and its key set, over TLS, at a
// made-up issuer path.
type fakeAssertionIssuer struct {
	server *httptest.Server
	issuer string
	key    *ecdsa.PrivateKey
}

func newFakeAssertionIssuer(t *testing.T) *fakeAssertionIssuer {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	f := &fakeAssertionIssuer{key: key}
	path := "/issuers/test-" + helpers.RandString(8)
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+path+"/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"issuer": f.issuer, "jwks_uri": f.server.URL + "/jwks"})
	})
	mux.HandleFunc("GET /jwks", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
			{Key: &key.PublicKey, KeyID: "key-1", Algorithm: string(jose.ES256), Use: "sig"},
		}})
	})
	f.server = httptest.NewTLSServer(mux)
	t.Cleanup(f.server.Close)
	f.issuer = f.server.URL + path
	return f
}

// assertion is an ID-JAG this issuer signs for email, to clientID.
func (f *fakeAssertionIssuer) assertion(t *testing.T, email, clientID string) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: f.key},
		(&jose.SignerOptions{}).WithType(oauth.AssertionType).WithHeader("kid", "key-1"))
	require.NoError(t, err)
	now := time.Now()
	payload, err := json.Marshal(map[string]any{
		"iss":       f.issuer,
		"sub":       "subject-" + helpers.RandString(6),
		"email":     email,
		"aud":       helpers.AccessTokenIssuer,
		"client_id": clientID,
		"iat":       now.Unix(),
		"exp":       now.Add(45 * time.Second).Unix(),
		"jti":       "jti-" + helpers.RandString(12),
	})
	require.NoError(t, err)
	signed, err := signer.Sign(payload)
	require.NoError(t, err)
	compact, err := signed.CompactSerialize()
	require.NoError(t, err)
	return compact
}

// reservedMCPServer mounts the MCP endpoint over the reserved harness's API,
// as newMCPServer does over the package's.
func reservedMCPServer(t *testing.T, h *helpers.Harness) *httptest.Server {
	t.Helper()
	handler, err := mcp.New(mcp.Config{
		Version:    "0.0.0-test",
		Document:   openapibundled.Reader(),
		PathPrefix: client.PathPrefix,
		API: internalapi.ThroughEndpoint(h.SpecChecked(t,
			internalapi.WithSessionStateNoStore(internalapi.WithCSRFRequest(h.EnsureAPIServers(t).API)))),
		Authenticate: func(ctx context.Context, bearer string) (mcp.Credential, bool, error) {
			credential, ok, err := h.EnsureSecurityHandler(t).CredentialOfBearer(internalapi.ThroughEndpointContext(ctx), bearer)
			return mcp.Credential{ProjectID: credential.ProjectID, Covers: credential.Covers}, ok, err
		},
	})
	require.NoError(t, err)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r.WithContext(middleware.WithCorrelation(r.Context())))
	}))
	t.Cleanup(server.Close)
	return server
}

// An identity assertion of a trusted issuer, for an active member of the
// issuer's team, buys an access token for the MCP endpoint with read scopes
// and no refresh token (ADR 082, amendment of 2026-12-04). The token reads
// and does not write; the assertion is used once; and the token ends when
// its person is deactivated.
func TestOAuthAssertionGrant(t *testing.T) {
	// Not parallel, and on a harness of its own: the test deploys the
	// reserved platform project, which the parallel tests of the shared
	// reserved harness expect without a deployment, so it removes the
	// project when it ends, as TestOAuthPlatformIssuerMetadata does.
	h := &helpers.Harness{DB: harness.DB, ReservedPlatformProject: true, NoOperatorsNamed: true}
	platform := h.EnsurePlatformProject(t)
	t.Cleanup(func() {
		_, _ = h.EnsureServiceDB(t).Statements().DeleteProjectByID(context.Background(), domain.PlatformProjectID)
	})
	team, err := h.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: platform.ID, Name: helpers.TeamName()})
	require.NoError(t, err)
	issuer := newFakeAssertionIssuer(t)
	// The platform release is the server's own, as a start deploys it: it
	// admits the client's document, and pins the connection that maps the
	// issuer's people into the team.
	require.NoError(t, platformbootstrap.EnsureDeployed(t.Context(), helpers.BuiltinSchemaBaseURL, time.Now(),
		helpers.ConsoleOrigin, platformbootstrap.OAuth{
			Enabled:          true,
			AssertionIssuers: []platformbootstrap.AssertionIssuer{{Issuer: issuer.issuer, TeamIDs: []string{team.ID}}},
		}, h.EnsureProjectService(t), h.EnsureReleaseService(t), h.EnsureDeploymentService(t)))
	local := strings.ToLower(helpers.RandString(10))
	userID := "user_" + helpers.RandString(8)
	email, err := domain.NewCreateAttribute("email", local+"@example.com", domain.AttributeUniquenessProject)
	require.NoError(t, err)
	require.NoError(t, h.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
		ProjectID:               platform.ID,
		SchemaURL:               apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL),
		ID:                      userID,
		InitialMembershipTeamID: &team.ID,
		Attributes:              domain.CreateAttributes{*email},
	}))
	t.Cleanup(func() {
		_ = h.EnsureServiceDB(t).Statements().DeleteUserByID(context.Background(), platform.ID, userID)
	})

	clientID := h.EnsureClientDocumentHost(t).Publish(t, "/"+helpers.RandString(10)+"/mcp-oauth-client-metadata", map[string]any{
		"client_name":                "Example Agent",
		"redirect_uris":              []string{"https://agent.example.com/callback"},
		"grant_types":                []string{"authorization_code"},
		"token_endpoint_auth_method": "none",
	})

	publicBase, err := url.Parse("https://zitadel.test")
	require.NoError(t, err)
	// Trust is read from the release, as the server reads it.
	released := oauth.NewReleaseSettings(h.EnsureRuntimeResolver(t), h.EnsureOAuthSettingsService(t)).
		WithConnections(h.EnsureIDPConnectionService(t))
	handlers := oauth.New(oauth.Config{
		PublicBase:      publicBase,
		PlatformEnabled: true,
		Admission:       oauth.NewProjectAdmission(h.EnsureProjectService(t), []string{"https://zitadel.test"}),
		Settings:        released,
		Clients:         h.EnsureClientDirectory(t),
		ClientDocuments: h.EnsureClientDirectory(t),
		AuthRequests:    service.NewAuthRequestService(h.EnsureServiceDB(t), h.EnsureKeyService(t)),
		SigningKeys:     h.EnsureKeyService(t),
		PlatformAPI: &oauth.ProtectedAPI{
			Identifiers: []string{helpers.APIAudience, helpers.EndpointAudience},
			Narrowed:    []string{helpers.EndpointAudience},
			Scopes:      internalapi.DeclaredScopes,
		},
		AssertionConnections: released,
		AssertionGrants:      service.NewAssertionGrantService(h.EnsureServiceDB(t), h.EnsureKeyService(t)),
		IssuerKeys:           oauth.NewIssuerKeys(issuer.server.Client()),
	})
	mux := http.NewServeMux()
	handlers.Mount(mux, func(next http.Handler) http.Handler { return next })

	// The issuer says it takes assertions, because its release pins the
	// connection.
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "https://zitadel.test/.well-known/oauth-authorization-server/oauth", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var metadata struct {
		GrantTypes []string `json:"grant_types_supported"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &metadata))
	assert.Contains(t, metadata.GrantTypes, "urn:ietf:params:oauth:grant-type:jwt-bearer")

	exchange := func(t *testing.T, assertion string) (int, map[string]any) {
		t.Helper()
		form := url.Values{
			"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
			"assertion":  {assertion},
			"client_id":  {clientID},
			"resource":   {helpers.EndpointAudience},
		}
		r := httptest.NewRequest(http.MethodPost, "https://zitadel.test/oauth/token", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		var body map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), rec.Body.String())
		return rec.Code, body
	}

	// The email is matched whole, whatever its case.
	assertion := issuer.assertion(t, strings.ToUpper(local)+"@Example.COM", clientID)
	status, body := exchange(t, assertion)
	require.Equal(t, http.StatusOK, status, body)
	assert.NotContains(t, body, "refresh_token")
	assert.EqualValues(t, 1800, body["expires_in"])
	token, _ := body["access_token"].(string)
	require.NotEmpty(t, token)
	for _, scope := range strings.Fields(body["scope"].(string)) {
		assert.True(t, strings.HasSuffix(scope, ".read"), "only read scopes, got %q", scope)
	}

	// The token reads through the MCP endpoint, and does not write.
	server := reservedMCPServer(t, h)
	mcpSession, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil).Connect(t.Context(), &sdk.StreamableClientTransport{
		Endpoint:   server.URL,
		HTTPClient: &http.Client{Transport: projectSecret{secret: token}},
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = mcpSession.Close() })
	read, err := mcpSession.CallTool(t.Context(), &sdk.CallToolParams{Name: "getMyUser", Arguments: map[string]any{}})
	require.NoError(t, err)
	require.False(t, read.IsError, mcpText(t, read))
	assert.Contains(t, mcpText(t, read), userID)
	write, err := mcpSession.CallTool(t.Context(), &sdk.CallToolParams{
		Name:      "createTeam",
		Arguments: map[string]any{"project_id": platform.ID, "body": map[string]any{"name": helpers.RandString(8)}},
	})
	require.NoError(t, err)
	require.True(t, write.IsError, "a token issued on an assertion does not write")
	assert.Contains(t, mcpText(t, write), "auth.scope_insufficient")

	// The same assertion is refused the second time.
	status, body = exchange(t, assertion)
	require.Equal(t, http.StatusBadRequest, status, body)
	assert.Equal(t, "invalid_grant", body["error"])

	// A person who is deactivated loses the token at its next use, and is
	// refused a new one with the cause.
	ctx := internalapi.ThroughEndpointContext(t.Context())
	_, ok, err := h.EnsureSecurityHandler(t).CredentialOfBearer(ctx, token)
	require.NoError(t, err)
	require.True(t, ok, "the token stands while its person is active")
	require.NoError(t, h.EnsureServiceDB(t).Statements().DeactivateUser(t.Context(), platform.ID, userID))
	_, ok, err = h.EnsureSecurityHandler(t).CredentialOfBearer(ctx, token)
	require.NoError(t, err)
	assert.False(t, ok, "the token ends with its person")

	status, body = exchange(t, issuer.assertion(t, local+"@example.com", clientID))
	require.Equal(t, http.StatusBadRequest, status, body)
	assert.Equal(t, "access_denied", body["error"])
	assert.Equal(t, "the account is not active", body["error_description"])
}
