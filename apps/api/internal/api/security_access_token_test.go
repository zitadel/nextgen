package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ogen-go/ogen/ogenerrors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/dpop"
	"github.com/zitadel/nextgen/internal/dpop/dpoptest"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/service/mocks"
)

const (
	testAPIAudience      = "https://zitadel.example/api/v1"
	testEndpointAudience = "https://zitadel.example/api/v1/mcp"
)

// testAccessToken has the shape of a signed token of the platform's issuer:
// three parts, the claims naming testPlatformIssuer.
var testAccessToken = signedFixture(testPlatformIssuer)

// stubAccessTokens is a verifier that answers with what a case gives it.
type stubAccessTokens struct {
	token *service.AccessToken
	err   error
	calls int
}

func (s *stubAccessTokens) Verify(context.Context, string) (*service.AccessToken, error) {
	s.calls++
	return s.token, s.err
}

func (s *stubAccessTokens) Issuer() string { return testPlatformIssuer }

func personToken(audience string, scopes ...string) *service.AccessToken {
	user := "user_1"
	return &service.AccessToken{
		ProjectID: domain.PlatformProjectID,
		TokenID:   "token_1",
		UserID:    user,
		ClientID:  "client_1",
		Audience:  []string{audience},
		Scopes:    scopes,
		Session: &domain.Session{
			ProjectID: domain.PlatformProjectID,
			ID:        "session_1",
			TokenID:   "token_session_1",
			UserID:    &user,
			ExpiresAt: time.Now().Add(time.Hour),
		},
	}
}

func accessTokenHandler(verifier service.AccessTokenVerifier) *SecurityHandler {
	return NewSecurityHandler(nil).
		WithPlatformProject(domain.PlatformProjectID).
		WithAccessTokens(verifier, testAPIAudience, testEndpointAudience)
}

// A token issued for a person makes that person the principal, as their
// Console session does, and holds them to its scopes.
func TestHandleOAuth2TakesAPersonsToken(t *testing.T) {
	t.Parallel()
	verifier := &stubAccessTokens{token: personToken(testAPIAudience, "user.read", "team.read")}
	ctx, err := accessTokenHandler(verifier).HandleOAuth2(t.Context(), api.QueryUsersOperation,
		api.OAuth2{Token: testAccessToken, Scopes: []string{"user.read"}})
	require.NoError(t, err)

	scope, ok := GetScopeContext(ctx)
	require.True(t, ok)
	assert.Equal(t, domain.AuthzPrincipalTypeUser, scope.PrincipalType)
	assert.Equal(t, "user_1", scope.PrincipalID)
	assert.Equal(t, domain.PlatformProjectID, scope.ProjectID)
	assert.Equal(t, domain.PlatformProjectID, scope.PlatformProjectID, "a person of the platform project may be an operator, as in the Console")
	assert.Empty(t, scope.Scope, "a person's scopes grant nothing")
	assert.True(t, scope.Limited)
	assert.Equal(t, []string{"user.read", "team.read"}, scope.Ceiling)

	session, ok := sessionTokenFromContext(ctx)
	require.True(t, ok, "handlers read the person as they read a session's")
	assert.Equal(t, "user_1", session.UserID)

	actor, ok := audit.ActorFromContext(ctx)
	require.True(t, ok)
	require.NotNil(t, actor.ActorID)
	assert.Equal(t, "user_1", *actor.ActorID)
	assert.Equal(t, domain.EventActorTypeHuman, *actor.ActorType)
	assert.Equal(t, "client_1", actor.ClientID, "the event names the client that acted for the person")
	assert.Equal(t, "token_1", actor.TokenID)
}

// The token is a ceiling: an operation that names a scope the token was not
// issued with is refused with its own code, which the API answers with 403.
func TestHandleOAuth2RefusesAScopeTheTokenLacks(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		granted   []string
		needed    []string
		wantScope string
	}{
		{name: "the one scope", granted: []string{"user.read"}, needed: []string{"user.write"}, wantScope: "user.write"},
		{name: "one of two", granted: []string{"release.write"}, needed: []string{"release.write", "deployment.write"}, wantScope: "deployment.write"},
		{name: "no scope at all", needed: []string{"user.read"}, wantScope: "user.read"},
		// For a project secret project.write stands for every scope. For a
		// person it is one scope among the others.
		{name: "project.write is no umbrella", granted: []string{"project.write", "project.read"}, needed: []string{"user.delete"}, wantScope: "user.delete"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			verifier := &stubAccessTokens{token: personToken(testAPIAudience, tt.granted...)}
			_, err := accessTokenHandler(verifier).HandleOAuth2(t.Context(), api.QueryUsersOperation,
				api.OAuth2{Token: testAccessToken, Scopes: tt.needed})
			require.ErrorIs(t, err, domain.ErrAuthScopeInsufficient())
			var refused domain.Error
			require.ErrorAs(t, err, &refused)
			assert.Contains(t, refused.Message, tt.wantScope)

			status, _, details := apiError(&ogenerrors.SecurityError{Err: err})
			assert.Equal(t, http.StatusForbidden, status)
			assert.Equal(t, api.ErrorCode("auth.scope_insufficient"), details.Code)
		})
	}
}

// A person's token is taken where a Console session is, and nowhere else: an
// operation only a project secret may call refuses it as it refuses a missing
// credential, whatever scopes it carries.
func TestHandleOAuth2TakesAPersonsTokenOnlyWhereASessionIsTaken(t *testing.T) {
	t.Parallel()
	everyScope := personToken(testAPIAudience, "application.write", "project.write", "user.write")
	for _, operation := range []api.OperationName{
		api.QueryProjectsOperation,
		api.CreateProjectClaimOperation,
		api.CreateUserPasskeyRegistrationOperation,
	} {
		require.False(t, userBoundSessionOperations[operation], operation)
		_, err := accessTokenHandler(&stubAccessTokens{token: everyScope}).HandleOAuth2(t.Context(), operation,
			api.OAuth2{Token: testAccessToken})
		require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied, operation)
	}
}

// A token is taken for the API when it was issued for the API. One issued for
// the MCP endpoint is taken only on a call the endpoint makes, so a client
// holding it cannot call an operation the endpoint offers no tool for.
func TestHandleOAuth2HoldsATokenToItsAudience(t *testing.T) {
	t.Parallel()
	throughEndpointCtx := func(t *testing.T) context.Context {
		var marked context.Context
		ThroughEndpoint(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { marked = r.Context() })).
			ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
		return marked
	}
	tests := []struct {
		name     string
		audience string
		through  bool
		wantErr  bool
	}{
		{name: "for the API, called directly", audience: testAPIAudience},
		{name: "for the API, through the endpoint", audience: testAPIAudience, through: true},
		{name: "for the endpoint, through the endpoint", audience: testEndpointAudience, through: true},
		{name: "for the endpoint, called directly", audience: testEndpointAudience, wantErr: true},
		{name: "for a client", audience: "client_1", wantErr: true},
		{name: "for a client, through the endpoint", audience: "client_1", through: true, wantErr: true},
		{name: "for another server's API", audience: "https://other.example/api/v1", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			if tt.through {
				ctx = throughEndpointCtx(t)
			}
			verifier := &stubAccessTokens{token: personToken(tt.audience, "user.read")}
			_, err := accessTokenHandler(verifier).HandleOAuth2(ctx, api.QueryUsersOperation,
				api.OAuth2{Token: testAccessToken, Scopes: []string{"user.read"}})
			if tt.wantErr {
				require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)
				return
			}
			require.NoError(t, err)
		})
	}
}

// What the verifier refuses is a refused credential, and what it could not
// decide stays a server fault, as for a secret.
func TestHandleOAuth2PassesOnWhatTheVerifierAnswers(t *testing.T) {
	t.Parallel()
	for _, tt := range rejectedCredentialErrors {
		_, err := accessTokenHandler(&stubAccessTokens{err: tt.err}).HandleOAuth2(t.Context(), api.QueryUsersOperation, api.OAuth2{Token: testAccessToken})
		require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied, tt.name)
	}
	for _, fault := range []error{domain.ErrUnavailable(), domain.ErrInternal(errors.New("boom"))} {
		_, err := accessTokenHandler(&stubAccessTokens{err: fault}).HandleOAuth2(t.Context(), api.QueryUsersOperation, api.OAuth2{Token: testAccessToken})
		require.ErrorIs(t, err, fault)
		require.True(t, domain.IsServerFault(err))
	}
}

// A server without its own issuer takes no such token and asks no verifier.
func TestHandleOAuth2WithoutAnIssuerTakesNoAccessToken(t *testing.T) {
	t.Parallel()
	_, err := NewSecurityHandler(nil).HandleOAuth2(t.Context(), api.QueryUsersOperation, api.OAuth2{Token: testAccessToken})
	require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)
}

// What the MCP endpoint is told of a person's token: its scopes one by one,
// and the operations a Console session may call.
func TestCredentialOfBearerForAPersonsToken(t *testing.T) {
	t.Parallel()
	verifier := &stubAccessTokens{token: personToken(testEndpointAudience, "project.write", "user.read")}
	handler := accessTokenHandler(verifier)

	_, ok, err := handler.CredentialOfBearer(t.Context(), testAccessToken)
	require.NoError(t, err)
	require.False(t, ok, "a token for the endpoint is not taken off the endpoint")

	var through context.Context
	ThroughEndpoint(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { through = r.Context() })).
		ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	credential, ok, err := handler.CredentialOfBearer(through, testAccessToken)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, domain.PlatformProjectID, credential.ProjectID)
	assert.True(t, credential.Covers("queryUsers", []string{"user.read"}), "by the ID the spec spells")
	assert.True(t, credential.Covers("updateProject", []string{"project.write"}))
	assert.False(t, credential.Covers("deleteUser", []string{"user.delete"}), "project.write stands for no other scope")
	assert.False(t, credential.Covers("createProjectClaim", []string{"project.write"}), "only a project secret calls it")
	assert.False(t, credential.Covers("", nil))
}

// A token issued for a project's own MCP endpoint (ADR 104 §12) is taken on
// that endpoint's calls for that project alone: not off the endpoint, not on
// the platform's endpoint, and not on another project's.
func TestCredentialOfBearerForAProjectEndpointsToken(t *testing.T) {
	t.Parallel()
	const project = "proj_us1_01JABCDEFGHJKMNPQRSTVWXYZ0"
	audience := ProjectEndpointAudience(testEndpointAudience, project)
	assert.Equal(t, "https://zitadel.example/api/v1/projects/"+project+"/mcp", audience)
	handler := accessTokenHandler(&stubAccessTokens{token: personToken(audience, "user.read")})

	for name, ctx := range map[string]context.Context{
		"off the endpoint":              t.Context(),
		"on the platform's endpoint":    ThroughEndpointContext(t.Context()),
		"on another project's endpoint": ThroughProjectEndpointContext(t.Context(), "proj_us1_01JZZZZZZZZZZZZZZZZZZZZZZZ0"),
	} {
		_, ok, err := handler.CredentialOfBearer(ctx, testAccessToken)
		require.NoError(t, err, name)
		assert.False(t, ok, name)
	}

	credential, ok, err := handler.CredentialOfBearer(ThroughProjectEndpointContext(t.Context(), project), testAccessToken)
	require.NoError(t, err)
	require.True(t, ok, "on its project's endpoint")
	assert.True(t, credential.Covers("queryUsers", []string{"user.read"}))
}

// The platform answers a cell's question about its MCP endpoint for a token
// issued for the platform's endpoint, or for the named project's own.
func TestIssuedForEndpointTakesTheProjectsOwnEndpoint(t *testing.T) {
	t.Parallel()
	const project = "proj_us1_01JABCDEFGHJKMNPQRSTVWXYZ0"
	handler := accessTokenHandler(&stubAccessTokens{})
	own := []string{ProjectEndpointAudience(testEndpointAudience, project)}

	assert.True(t, handler.issuedForEndpoint(cell.EndpointMCP, project, own))
	assert.True(t, handler.issuedForEndpoint(cell.EndpointMCP, project, []string{testEndpointAudience}))
	assert.True(t, handler.issuedForEndpoint(cell.EndpointAPI, project, []string{testAPIAudience}))
	assert.False(t, handler.issuedForEndpoint(cell.EndpointMCP, "proj_us1_01JZZZZZZZZZZZZZZZZZZZZZZZ0", own), "another project")
	assert.False(t, handler.issuedForEndpoint(cell.EndpointMCP, "", own), "no project")
	assert.False(t, handler.issuedForEndpoint(cell.EndpointAPI, project, own), "the API")
}

// A person's token reaches what a Console session of theirs reaches: every
// operation the spec lets both a session cookie and a bearer call takes it.
// A new such operation joins userBoundSessionOperations.
func TestAPersonsTokenReachesWhatASessionReaches(t *testing.T) {
	t.Parallel()
	for name, operation := range bundledOperations(t) {
		if !operation.schemes["oauth2"] || !operation.schemes["sessionCookie"] {
			continue
		}
		assert.True(t, userBoundSessionOperations[api.OperationName(name)],
			"%s takes a session cookie and a bearer, but not a person's token", name)
	}
}

// Every operation that takes a person's token names at least one scope: an
// operation with none would let any token through, whatever it was issued
// for.
func TestEveryOperationAPersonsTokenReachesNamesAScope(t *testing.T) {
	t.Parallel()
	verifier := &stubAccessTokens{token: personToken(testAPIAudience)}
	handler := accessTokenHandler(verifier)
	operations := make([]api.OperationName, 0, len(userBoundSessionOperations))
	for operation := range userBoundSessionOperations {
		operations = append(operations, operation)
	}
	slices.Sort(operations)
	spec := bundledOperations(t)
	reached := 0
	for _, operation := range operations {
		declared, ok := spec[string(operation)]
		require.True(t, ok, "%s is not in the spec", operation)
		if !declared.schemes["oauth2"] {
			continue // session only: no bearer reaches it
		}
		reached++
		require.NotEmpty(t, declared.scopes, "%s takes a bearer and names no scope", operation)
		_, err := handler.HandleOAuth2(t.Context(), operation, api.OAuth2{Token: testAccessToken, Scopes: declared.scopes})
		require.ErrorIs(t, err, domain.ErrAuthScopeInsufficient(), operation)
	}
	require.NotZero(t, reached)
}

// A read of the project names project.write, which guards it from the
// preview secret. A person's token reads it with project.read, and that scope
// lets it write nothing.
func TestAPersonsTokenReadsTheProjectWithTheReadScope(t *testing.T) {
	t.Parallel()
	reader := accessTokenHandler(&stubAccessTokens{token: personToken(testAPIAudience, "project.read")})
	for operation := range projectReads {
		_, err := reader.HandleOAuth2(t.Context(), operation, api.OAuth2{Token: testAccessToken, Scopes: []string{"project.write"}})
		require.NoError(t, err, operation)
	}
	_, err := reader.HandleOAuth2(t.Context(), api.UpdateProjectOperation, api.OAuth2{Token: testAccessToken, Scopes: []string{"project.write"}})
	require.ErrorIs(t, err, domain.ErrAuthScopeInsufficient(), "the read scope does not write")

	credential, ok, err := reader.CredentialOfBearer(t.Context(), testAccessToken)
	require.NoError(t, err)
	require.True(t, ok)
	assert.True(t, credential.Covers("getProject", []string{"project.write"}))
	assert.False(t, credential.Covers("updateProject", []string{"project.write"}))

	// The list is exactly the reads of the spec that name project.write among
	// the operations a person's token reaches: a new one is added here, and
	// one that stops being such a read is taken out.
	want := map[api.OperationName]bool{}
	for name, operation := range bundledOperations(t) {
		if operation.readOnly && operation.schemes["oauth2"] && slices.Contains(operation.scopes, "project.write") &&
			userBoundSessionOperations[api.OperationName(name)] {
			want[api.OperationName(name)] = true
		}
	}
	assert.Equal(t, want, projectReads)
}

// The umbrella is a secret's: project.write on a project secret covers every
// operation, as before a person's token existed.
func TestASecretsCredentialCoversByItsScopes(t *testing.T) {
	t.Parallel()
	full := BearerCredential{granted: []string{"project.write", "project.read"}}
	assert.True(t, full.Covers("deleteUser", []string{"user.delete"}))
	assert.True(t, full.Covers("publishApplication", []string{"application.write"}))
	preview := BearerCredential{granted: []string{"project.read"}}
	assert.False(t, preview.Covers("getProject", []string{"project.write"}), "the read scope is a person's way in, not the preview secret's")
	assert.False(t, preview.Covers("queryUsers", []string{"user.read"}))
}

// A person's own reads take a token issued for the person under the scope of
// what each reads (ADR 094 §6): with the scope the person is the caller, as
// with their session, and without it the token is refused naming the scope.
func TestAPersonsTokenReadsWhatIsTheirOwn(t *testing.T) {
	t.Parallel()
	spec := bundledOperations(t)
	want := map[api.OperationName]string{
		api.GetMyUserOperation:           "user.read",
		api.ListMyProjectsOperation:      "project.read",
		api.ListMyTeamsOperation:         "team.read",
		api.GetMyUserSchemaOperation:     "schema.read",
		api.ListMyPasskeysOperation:      "user.read",
		api.ListMyIdentityLinksOperation: "user.read",
		api.GetMyPasswordStateOperation:  "user.read",
		api.ListMySessionsOperation:      "session.read",
		api.ListMyConsentsOperation:      "user.read",
		// The one update among them, under the scope that writes a user.
		api.UpdateMyUserOperation: "user.write",
	}
	require.Len(t, personOwnOperations, len(want))
	for operation, scope := range want {
		require.True(t, personOwnOperations[operation], operation)
		assert.Equal(t, []string{scope}, spec[string(operation)].scopes, "%s names the scope of what it reads", operation)

		ctx, err := accessTokenHandler(&stubAccessTokens{token: personToken(testAPIAudience, scope)}).
			HandleOAuth2(t.Context(), operation, api.OAuth2{Token: testAccessToken, Scopes: []string{scope}})
		require.NoError(t, err, operation)
		self, err := requireSelf(ctx, "")
		require.NoError(t, err, operation)
		assert.Equal(t, "user_1", self.UserID(), "%s reads the person the token was issued to", operation)

		_, err = accessTokenHandler(&stubAccessTokens{token: personToken(testAPIAudience, "openid")}).
			HandleOAuth2(t.Context(), operation, api.OAuth2{Token: testAccessToken, Scopes: []string{scope}})
		require.ErrorIs(t, err, domain.ErrAuthScopeInsufficient(), operation)
		assert.Contains(t, err.Error(), scope, "%s: the refusal names the scope to ask for", operation)
	}
}

// A secret is no person, so on a person's own read it is passed over before
// it is looked at: the request is answered as one that sent no bearer, which
// is how it was answered before the read took one, and a session cookie
// beside it may still authenticate it. The endpoint shows a secret none of
// these tools, since each could only refuse it.
func TestASecretIsNoPersonOnAPersonsOwnRead(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	tokens := mocks.NewMockTokenService(ctrl) // no call expected: never introspected
	handler := NewSecurityHandler(tokens)
	full := BearerCredential{granted: []string{"project.write", "project.read"}}
	for operation := range personOwnOperations {
		_, err := handler.HandleOAuth2(t.Context(), operation, api.OAuth2{Token: sealedFixture("proj_1")})
		require.ErrorIs(t, err, ogenerrors.ErrSkipServerSecurity, operation)

		id := strings.ToLower(string(operation)[:1]) + string(operation)[1:]
		assert.False(t, full.Covers(id, bundledOperations(t)[string(operation)].scopes), "%s is no tool for a secret", id)
	}
	assert.True(t, full.Covers("getUser", []string{"user.read"}), "a secret still covers what a secret reads")
}

// The endpoint's mark is the one the request's event records, set on the
// calls the endpoint makes and on its own check of a credential.
func TestThroughEndpointMarksTheCallAsTheMCPEndpoints(t *testing.T) {
	t.Parallel()
	var marked context.Context
	ThroughEndpoint(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { marked = r.Context() })).
		ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	assert.Equal(t, middleware.InvokedByMCP, middleware.InvokedByFromContext(marked))
	assert.Equal(t, middleware.InvokedByMCP, middleware.InvokedByFromContext(ThroughEndpointContext(t.Context())))
	assert.Empty(t, middleware.InvokedByFromContext(t.Context()))
}

func TestCredentialOfBearer_AttachContextReusesVerifiedBearer(t *testing.T) {
	t.Parallel()

	t.Run("access token verified once across CredentialOfBearer and HandleOAuth2", func(t *testing.T) {
		t.Parallel()
		verifier := &stubAccessTokens{token: personToken(testEndpointAudience, "user.read")}
		handler := accessTokenHandler(verifier)

		through := ThroughEndpointContext(t.Context())
		cred, ok, err := handler.CredentialOfBearer(through, testAccessToken)
		require.NoError(t, err)
		require.True(t, ok)
		assert.Equal(t, 1, verifier.calls)

		innerCtx := cred.AttachContext(through)
		authCtx, err := handler.HandleOAuth2(innerCtx, api.GetUserOperation, api.OAuth2{
			Token:  testAccessToken,
			Scopes: []string{"user.read"},
		})
		require.NoError(t, err)
		assert.Equal(t, 1, verifier.calls, "inner HandleOAuth2 must reuse the verified access token")
		scope, found := GetScopeContext(authCtx)
		require.True(t, found)
		assert.Equal(t, "user_1", scope.PrincipalID)

		// Operation-specific scope checks still run against the reused token.
		_, err = handler.HandleOAuth2(innerCtx, api.DeleteUserOperation, api.OAuth2{
			Token:  testAccessToken,
			Scopes: []string{"user.delete"},
		})
		require.ErrorIs(t, err, domain.ErrAuthScopeInsufficient())
		assert.Equal(t, 1, verifier.calls)
	})

	t.Run("project secret introspected once across CredentialOfBearer and HandleOAuth2", func(t *testing.T) {
		t.Parallel()
		ctrl := gomock.NewController(t)
		tokens := mocks.NewMockTokenService(ctrl)
		secret := sealedFixture("proj_1")
		tokens.EXPECT().IntrospectToken(gomock.Any(), secret).Return(&domain.Token{
			ProjectID: "proj_1",
			TokenID:   "tkn_secret",
			Type:      domain.TokenTypeProjectToken,
			Scope:     []string{"project.write", "user.read"},
		}, nil).Times(1)

		handler := NewSecurityHandler(tokens)
		cred, ok, err := handler.CredentialOfBearer(t.Context(), secret)
		require.NoError(t, err)
		require.True(t, ok)

		innerCtx := cred.AttachContext(t.Context())
		authCtx, err := handler.HandleOAuth2(innerCtx, api.GetUserOperation, api.OAuth2{
			Token:  secret,
			Scopes: []string{"user.read"},
		})
		require.NoError(t, err)
		scope, found := GetScopeContext(authCtx)
		require.True(t, found)
		assert.Equal(t, "proj_1", scope.ProjectID)
	})
}

// withProof is the context of a request that sent token with a proof of key,
// as the server's middleware leaves it.
func withProof(t *testing.T, key dpoptest.Key, token string) context.Context {
	t.Helper()
	const base = "https://zitadel.example"
	publicBase, err := url.Parse(base)
	require.NoError(t, err)
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/users", nil)
	key.Send(t, request, base+"/api/v1/users", token)
	var ctx context.Context
	dpop.Middleware(publicBase, time.Minute)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { ctx = r.Context() })).
		ServeHTTP(httptest.NewRecorder(), request)
	return ctx
}

func requireBindingRefused(t *testing.T, err error, description string) {
	t.Helper()
	var refusal *dpop.Error
	require.ErrorAs(t, err, &refusal)
	assert.Equal(t, dpop.CodeInvalidToken, refusal.Code)
	assert.Contains(t, refusal.Description, description)
}

// A token bound to a key works beside a proof of that key and no other way,
// and the endpoint's check of it refuses what the operation's own does
// (ADR 082, amendment of 2026-12-22).
func TestHandleOAuth2HoldsATokenToItsKey(t *testing.T) {
	t.Parallel()
	key := dpoptest.NewKey(t)
	bound := personToken(testAPIAudience, "user.read")
	bound.KeyThumbprint = key.Thumbprint
	unbound := personToken(testAPIAudience, "user.read")

	for name, tt := range map[string]struct {
		token   *service.AccessToken
		ctx     context.Context
		refused string
	}{
		"bound, with a proof of its key":     {token: bound, ctx: withProof(t, key, testAccessToken)},
		"bound, sent as a bearer token":      {token: bound, ctx: t.Context(), refused: "must be sent with the DPoP scheme"},
		"bound, with a proof of another key": {token: bound, ctx: withProof(t, dpoptest.NewKey(t), testAccessToken), refused: "another key"},
		"unbound, sent as a bearer token":    {token: unbound, ctx: t.Context()},
		"unbound, with a proof":              {token: unbound, ctx: withProof(t, key, testAccessToken), refused: "must be sent with the Bearer scheme"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			handler := accessTokenHandler(&stubAccessTokens{token: tt.token})
			_, err := handler.HandleOAuth2(tt.ctx, api.QueryUsersOperation, api.OAuth2{Token: testAccessToken, Scopes: []string{"user.read"}})
			_, ok, credentialErr := handler.CredentialOfBearer(tt.ctx, testAccessToken)
			if tt.refused == "" {
				require.NoError(t, err)
				require.NoError(t, credentialErr)
				assert.True(t, ok)
				return
			}
			requireBindingRefused(t, err, tt.refused)
			requireBindingRefused(t, credentialErr, tt.refused)
			assert.False(t, ok)
		})
	}
}

// A token the endpoint verified once is not verified again for the operation,
// but its key is still asked for.
func TestHandleOAuth2HoldsAVerifiedTokenToItsKey(t *testing.T) {
	t.Parallel()
	key := dpoptest.NewKey(t)
	bound := personToken(testAPIAudience, "user.read")
	bound.KeyThumbprint = key.Thumbprint
	verifier := &stubAccessTokens{token: bound}
	handler := accessTokenHandler(verifier)
	proven := withProof(t, key, testAccessToken)
	credential, ok, err := handler.CredentialOfBearer(proven, testAccessToken)
	require.NoError(t, err)
	require.True(t, ok)

	call := func(ctx context.Context) error {
		_, err := handler.HandleOAuth2(credential.AttachContext(ctx), api.QueryUsersOperation, api.OAuth2{Token: testAccessToken, Scopes: []string{"user.read"}})
		return err
	}
	require.NoError(t, call(proven))
	requireBindingRefused(t, call(t.Context()), "must be sent with the DPoP scheme")
	assert.Equal(t, 1, verifier.calls)
}

// A secret is bound to no key. It is refused before anything reads it, on an
// operation that takes a secret and on one only a person may call.
func TestHandleOAuth2RefusesASecretWithAProof(t *testing.T) {
	t.Parallel()
	const secret = "a.five.part.encrypted.secret"
	handler := NewSecurityHandler(mocks.NewMockTokenService(gomock.NewController(t)))
	for _, operation := range []api.OperationName{api.QueryUsersOperation, api.GetMyUserOperation} {
		_, err := handler.HandleOAuth2(withProof(t, dpoptest.NewKey(t), secret), operation, api.OAuth2{Token: secret})
		requireBindingRefused(t, err, "must be sent with the Bearer scheme")
	}
}
