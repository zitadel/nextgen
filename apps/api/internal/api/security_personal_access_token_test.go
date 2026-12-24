package api

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/ogen-go/ogen/ogenerrors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/dpop/dpoptest"
	"github.com/zitadel/nextgen/internal/service/mocks"
)

// testPersonalAccessToken starts as a PAT does; the stub verifier judges it.
const testPersonalAccessToken = domain.PersonalAccessTokenPrefix + "01JD3B7K2M9P4R6T8V0X2Z4C6E_secretandchecksum"

// stubPersonalAccessTokens is a PAT verifier that answers with what a case
// gives it.
type stubPersonalAccessTokens struct {
	token *domain.Token
	err   error
	calls int
}

func (s *stubPersonalAccessTokens) Verify(context.Context, string) (*domain.Token, error) {
	s.calls++
	return s.token, s.err
}

func personalAccessToken(scopes ...string) *domain.Token {
	expires := time.Now().Add(time.Hour)
	return &domain.Token{
		ProjectID: domain.PlatformProjectID,
		TokenID:   "tkn_pat_1",
		UserID:    "user_1",
		Type:      domain.TokenTypePersonalAccessToken,
		Scope:     scopes,
		ExpiresAt: &expires,
	}
}

func personalAccessTokenHandler(verifier PersonalAccessTokenVerifier) *SecurityHandler {
	return NewSecurityHandler(nil).
		WithPlatformProject(domain.PlatformProjectID).
		WithPersonalAccessTokens(verifier)
}

// A PAT makes its owner the principal, as an access token issued for them
// does, holds them to its scopes, and its events name the owner, the PAT and
// that a PAT acted (ADR 095 §2, §6).
func TestHandleOAuth2TakesAPersonalAccessToken(t *testing.T) {
	t.Parallel()
	verifier := &stubPersonalAccessTokens{token: personalAccessToken("user.read", "team.read")}
	ctx, err := personalAccessTokenHandler(verifier).HandleOAuth2(t.Context(), api.QueryUsersOperation,
		api.OAuth2{Token: testPersonalAccessToken, Scopes: []string{"user.read"}})
	require.NoError(t, err)
	assert.Equal(t, 1, verifier.calls)

	scope, ok := GetScopeContext(ctx)
	require.True(t, ok)
	assert.Equal(t, domain.AuthzPrincipalTypeUser, scope.PrincipalType, "a PAT is not a principal: its owner is")
	assert.Equal(t, "user_1", scope.PrincipalID)
	assert.Equal(t, domain.PlatformProjectID, scope.ProjectID)
	assert.Equal(t, domain.PlatformProjectID, scope.PlatformProjectID, "its owner may be an operator, as in the Console")
	assert.Empty(t, scope.Scope, "a PAT's scopes grant nothing")
	assert.True(t, scope.Limited)
	assert.Equal(t, []string{"user.read", "team.read"}, scope.Ceiling)

	self, ok := sessionTokenFromContext(ctx)
	require.True(t, ok, "the owner's own operations read the owner as they read a session's user")
	assert.Equal(t, "user_1", self.UserID)

	actor, ok := audit.ActorFromContext(ctx)
	require.True(t, ok)
	require.NotNil(t, actor.ActorID)
	assert.Equal(t, "user_1", *actor.ActorID, "the event's actor is the owner")
	assert.Equal(t, domain.EventActorTypeHuman, *actor.ActorType, "a PAT's actor has its owner's kind")
	assert.Equal(t, "tkn_pat_1", actor.TokenID, "the event names the PAT")
	assert.Equal(t, "pat_shared", actor.DelegationType)
	assert.Empty(t, actor.ClientID, "a PAT is never a client's identity")
	assert.Nil(t, actor.SessionID)
}

// The scopes are a ceiling: an operation that names one the PAT lacks is
// refused, naming the scope, and the API answers 403.
func TestHandleOAuth2RefusesAScopeThePersonalAccessTokenLacks(t *testing.T) {
	t.Parallel()
	verifier := &stubPersonalAccessTokens{token: personalAccessToken("user.read")}
	_, err := personalAccessTokenHandler(verifier).HandleOAuth2(t.Context(), api.DeleteUserOperation,
		api.OAuth2{Token: testPersonalAccessToken, Scopes: []string{"user.delete"}})
	require.ErrorIs(t, err, domain.ErrAuthScopeInsufficient())
	var refused domain.Error
	require.ErrorAs(t, err, &refused)
	assert.Contains(t, refused.Message, "user.delete")

	status, _, details := apiError(&ogenerrors.SecurityError{Err: err})
	assert.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, api.ErrorCode("auth.scope_insufficient"), details.Code)
}

// A PAT reaches what an access token issued for a person reaches and nothing
// more: an operation only a project secret may call refuses it whatever
// scopes it holds (ADR 095 §2).
func TestHandleOAuth2TakesAPersonalAccessTokenOnlyWhereAPersonsTokenIsTaken(t *testing.T) {
	t.Parallel()
	everyScope := personalAccessToken("application.write", "project.write", "user.write")
	for _, operation := range []api.OperationName{
		api.QueryProjectsOperation,
		api.CreateProjectClaimOperation,
		api.CreateUserPasskeyRegistrationOperation,
	} {
		require.False(t, userBoundSessionOperations[operation], operation)
		_, err := personalAccessTokenHandler(&stubPersonalAccessTokens{token: everyScope}).HandleOAuth2(t.Context(), operation,
			api.OAuth2{Token: testPersonalAccessToken})
		require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied, operation)
	}
}

// A person's token with the create scope creates a PAT; a PAT never does,
// even one that somehow held the scope, so a leaked PAT cannot outlive its
// own expiry (ADR 095 §5).
func TestOnlyAPersonsTokenCreatesAPersonalAccessToken(t *testing.T) {
	t.Parallel()
	needed := []string{domain.ScopePersonalAccessTokenCreate}

	_, err := accessTokenHandler(&stubAccessTokens{token: personToken(testAPIAudience, "user.read")}).HandleOAuth2(t.Context(),
		api.CreateMyPersonalAccessTokenOperation, api.OAuth2{Token: testAccessToken, Scopes: needed})
	require.ErrorIs(t, err, domain.ErrAuthScopeInsufficient(), "the scope is a deliberate grant")

	_, err = accessTokenHandler(&stubAccessTokens{token: personToken(testAPIAudience, "user.read", domain.ScopePersonalAccessTokenCreate)}).HandleOAuth2(t.Context(),
		api.CreateMyPersonalAccessTokenOperation, api.OAuth2{Token: testAccessToken, Scopes: needed})
	require.NoError(t, err)

	verifier := &stubPersonalAccessTokens{token: personalAccessToken("user.read", domain.ScopePersonalAccessTokenCreate)}
	_, err = personalAccessTokenHandler(verifier).HandleOAuth2(t.Context(),
		api.CreateMyPersonalAccessTokenOperation, api.OAuth2{Token: testPersonalAccessToken, Scopes: needed})
	require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)
}

// What the verifier answers decides: a refused PAT is a missing credential,
// a server that could not decide passes on as its fault, never as a 401.
func TestHandleOAuth2PassesOnWhatThePersonalAccessTokenVerifierAnswers(t *testing.T) {
	t.Parallel()
	for _, refused := range []error{domain.ErrInvalidToken(), domain.ErrTokenRevoked()} {
		_, err := personalAccessTokenHandler(&stubPersonalAccessTokens{err: refused}).HandleOAuth2(t.Context(), api.QueryUsersOperation,
			api.OAuth2{Token: testPersonalAccessToken})
		require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)
	}
	fault := domain.ErrUnavailable()
	_, err := personalAccessTokenHandler(&stubPersonalAccessTokens{err: fault}).HandleOAuth2(t.Context(), api.QueryUsersOperation,
		api.OAuth2{Token: testPersonalAccessToken})
	require.ErrorIs(t, err, fault)
	require.False(t, errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied))
}

// Only the platform project's people hold PATs: a server without one, or
// without a verifier, takes none, and a PAT of another project is refused.
func TestHandleOAuth2TakesAPersonalAccessTokenOnlyOfThePlatform(t *testing.T) {
	t.Parallel()
	verifier := &stubPersonalAccessTokens{token: personalAccessToken("user.read")}
	_, err := NewSecurityHandler(nil).WithPersonalAccessTokens(verifier).HandleOAuth2(t.Context(), api.QueryUsersOperation,
		api.OAuth2{Token: testPersonalAccessToken})
	require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)
	assert.Zero(t, verifier.calls, "no platform project, no PAT is even looked at")

	_, err = NewSecurityHandler(nil).WithPlatformProject(domain.PlatformProjectID).HandleOAuth2(t.Context(), api.QueryUsersOperation,
		api.OAuth2{Token: testPersonalAccessToken})
	require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)

	elsewhere := personalAccessToken("user.read")
	elsewhere.ProjectID = "proj_customer"
	_, err = personalAccessTokenHandler(&stubPersonalAccessTokens{token: elsewhere}).HandleOAuth2(t.Context(), api.QueryUsersOperation,
		api.OAuth2{Token: testPersonalAccessToken})
	require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)
}

// A PAT goes to its own verifier, never to the access token one, and an
// access token never to the PAT one.
func TestHandleOAuth2SendsEachBearerToItsVerifier(t *testing.T) {
	t.Parallel()
	pats := &stubPersonalAccessTokens{token: personalAccessToken("user.read")}
	accessTokens := &stubAccessTokens{token: personToken(testAPIAudience, "user.read")}
	handler := accessTokenHandler(accessTokens).WithPersonalAccessTokens(pats)

	_, err := handler.HandleOAuth2(t.Context(), api.QueryUsersOperation, api.OAuth2{Token: testPersonalAccessToken, Scopes: []string{"user.read"}})
	require.NoError(t, err)
	_, err = handler.HandleOAuth2(t.Context(), api.QueryUsersOperation, api.OAuth2{Token: testAccessToken, Scopes: []string{"user.read"}})
	require.NoError(t, err)
	assert.Equal(t, 1, pats.calls)
	assert.Equal(t, 1, accessTokens.calls)
}

// The MCP endpoint learns a PAT is a person's credential: its tools are the
// operations a person's token reaches, cut to the PAT's scopes.
func TestCredentialOfBearerForAPersonalAccessToken(t *testing.T) {
	t.Parallel()
	verifier := &stubPersonalAccessTokens{token: personalAccessToken("user.read", "personal_access_token.delete")}
	credential, ok, err := personalAccessTokenHandler(verifier).CredentialOfBearer(t.Context(), testPersonalAccessToken)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, domain.PlatformProjectID, credential.ProjectID)
	assert.True(t, credential.Covers("queryUsers", []string{"user.read"}))
	assert.False(t, credential.Covers("deleteUser", []string{"user.delete"}), "a scope it lacks")
	assert.True(t, credential.Covers("revokeMyPersonalAccessToken", []string{"personal_access_token.delete"}), "a PAT may revoke itself")
	assert.False(t, credential.Covers("createMyPersonalAccessToken", []string{domain.ScopePersonalAccessTokenCreate}), "a PAT never creates one")

	holding := &stubPersonalAccessTokens{token: personalAccessToken(domain.ScopePersonalAccessTokenCreate)}
	credential, ok, err = personalAccessTokenHandler(holding).CredentialOfBearer(t.Context(), testPersonalAccessToken)
	require.NoError(t, err)
	require.True(t, ok)
	assert.False(t, credential.Covers("createMyPersonalAccessToken", []string{domain.ScopePersonalAccessTokenCreate}), "not even one that held the scope")
	assert.False(t, credential.Covers("publishApplication", []string{"user.read"}), "where a person's token is not taken")
}

// With personal_access_tokens.enabled off the server holds no PAT service,
// and the three operations say so, for any caller, rather than act.
func TestPersonalAccessTokenOperationsWhenTheyAreOff(t *testing.T) {
	t.Parallel()
	ctx := context.WithValue(t.Context(), sessionTokenKey{}, &domain.Token{
		ProjectID: domain.PlatformProjectID,
		UserID:    "user_1",
		Type:      domain.TokenTypeSessionToken,
	})
	h := &Handler{}

	_, err := h.CreateMyPersonalAccessToken(ctx, &api.CreatePersonalAccessTokenRequest{Name: "CI", Scopes: []string{"user.read"}})
	require.ErrorIs(t, err, domain.ErrNotImplemented())
	_, err = h.ListMyPersonalAccessTokens(ctx, api.ListMyPersonalAccessTokensParams{})
	require.ErrorIs(t, err, domain.ErrNotImplemented())
	_, err = h.RevokeMyPersonalAccessToken(ctx, api.RevokeMyPersonalAccessTokenParams{PersonalAccessTokenID: "tkn_1"})
	require.ErrorIs(t, err, domain.ErrNotImplemented())
}

// A personal access token is a person's own, and no project secret is anyone's
// person: a secret, whose scopes would cover them, is shown none of the three
// operations as a tool, while the others its scopes cover stay.
func TestAProjectSecretIsShownNoPersonalAccessTokenOperation(t *testing.T) {
	t.Parallel()
	secret := BearerCredential{ProjectID: "proj_1", granted: []string{
		"user.read", domain.ScopePersonalAccessTokenCreate, "personal_access_token.read", "personal_access_token.delete",
	}}
	assert.True(t, secret.Covers("queryUsers", []string{"user.read"}))
	assert.False(t, secret.Covers("createMyPersonalAccessToken", []string{domain.ScopePersonalAccessTokenCreate}))
	assert.False(t, secret.Covers("listMyPersonalAccessTokens", []string{"personal_access_token.read"}))
	assert.False(t, secret.Covers("revokeMyPersonalAccessToken", []string{"personal_access_token.delete"}))

	// The API passes a secret over on them before it is looked at, as on a
	// person's own read: the request is answered as one that sent no bearer.
	tokens := mocks.NewMockTokenService(gomock.NewController(t)) // no call expected: never introspected
	for operation := range personalAccessTokenOperations {
		_, err := NewSecurityHandler(tokens).HandleOAuth2(t.Context(), operation, api.OAuth2{Token: "a.five.part.encrypted.secret"})
		require.ErrorIs(t, err, ogenerrors.ErrSkipServerSecurity, operation)
	}
}

// A PAT is bound to no key, so one sent with a proof is refused before the
// store is read (ADR 082, amendment of 2026-12-22).
func TestHandleOAuth2RefusesAPersonalAccessTokenWithAProof(t *testing.T) {
	t.Parallel()
	verifier := &stubPersonalAccessTokens{token: personalAccessToken("user.read")}
	_, err := personalAccessTokenHandler(verifier).HandleOAuth2(withProof(t, dpoptest.NewKey(t), testPersonalAccessToken),
		api.QueryUsersOperation, api.OAuth2{Token: testPersonalAccessToken, Scopes: []string{"user.read"}})
	requireBindingRefused(t, err, "must be sent with the Bearer scheme")
	assert.Zero(t, verifier.calls)
}
