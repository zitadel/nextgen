package api

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ogen-go/ogen/ogenerrors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/dpop/dpoptest"
)

// stubAuthority answers every question with what a case gives it.
type stubAuthority struct {
	answer *cell.Answer
	err    error
	asked  []cell.AuthorizeRequest
}

func (s *stubAuthority) Authorize(_ context.Context, req cell.AuthorizeRequest) (*cell.Answer, error) {
	s.asked = append(s.asked, req)
	return s.answer, s.err
}

// A platform's refusal is 401; a platform that cannot answer is a server
// fault with its own status, never a refusal (internal/AGENTS.md, Errors):
// an outage must not sign anyone out.
func TestHandleOAuth2KeepsAPlatformOutageAServerFault(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		err     error
		refusal bool
	}{
		"a refusal":                {err: cell.ErrRefused, refusal: true},
		"a wrapped refusal":        {err: errors.Join(errors.New("over the wire"), cell.ErrRefused), refusal: true},
		"an unavailable platform":  {err: domain.ErrUnavailable()},
		"a server fault":           {err: domain.ErrInternal(errors.New("database down"))},
		"an unclassified error":    {err: errors.New("boom")},
		"a client error it passed": {err: domain.ErrTokenRevoked()},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			authority := &stubAuthority{err: tc.err}
			_, err := personalAccessTokenHandler(nil).WithPlatformAuthority(authority).HandleOAuth2(t.Context(), api.QueryUsersOperation,
				api.OAuth2{Token: testPersonalAccessToken, Scopes: []string{"user.read"}})
			require.Error(t, err)
			require.Len(t, authority.asked, 1)
			assert.Equal(t, testPersonalAccessToken, authority.asked[0].Credential)
			assert.Equal(t, cell.EndpointAPI, authority.asked[0].Endpoint)
			if tc.refusal {
				assert.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)
				return
			}
			assert.NotErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)
			assert.True(t, domain.IsServerFault(err), "%v", err)
		})
	}
}

// The handler builds the principal from the platform's answer and hands
// the grant set on the path's project to the resolver.
func TestHandleOAuth2BuildsThePrincipalFromTheAnswer(t *testing.T) {
	t.Parallel()
	expires := time.Now().Add(time.Minute)
	authority := &stubAuthority{answer: &cell.Answer{
		Principal: cell.Principal{
			UserID: "user_1", HomeProjectID: domain.PlatformProjectID, Active: true,
			TokenID: "tkn_pat_1", TokenType: string(domain.TokenTypePersonalAccessToken),
			Scopes: []string{"user.read"}, Ceiling: cell.CeilingScopes,
		},
		Grants:    []cell.Grant{{Relation: "viewer", Path: cell.GrantPathTeam, Scope: "team", ScopeID: "team_1"}},
		ExpiresAt: expires,
	}}
	ctx := withPathProject(t.Context(), "proj_customer")
	ctx, err := personalAccessTokenHandler(nil).WithPlatformAuthority(authority).HandleOAuth2(ctx, api.QueryUsersOperation,
		api.OAuth2{Token: testPersonalAccessToken, Scopes: []string{"user.read"}})
	require.NoError(t, err)
	require.Len(t, authority.asked, 1)
	assert.Equal(t, "proj_customer", authority.asked[0].ProjectID)

	scope, ok := GetScopeContext(ctx)
	require.True(t, ok)
	assert.Equal(t, "user_1", scope.PrincipalID)
	assert.Equal(t, domain.PlatformProjectID, scope.ProjectID)
	assert.Equal(t, domain.PlatformProjectID, scope.PlatformProjectID)
	assert.True(t, scope.Limited)
	assert.Equal(t, []string{"user.read"}, scope.Ceiling)
	require.NotNil(t, scope.Grants)
	assert.Equal(t, &domain.AuthzGrantSet{ProjectID: "proj_customer", Active: true, Grants: []domain.AuthzGrant{
		{Relation: "viewer", Path: domain.AuthzGrantPathTeam, ScopeKind: domain.AuthzScopeKindTeam, ScopeID: "team_1"},
	}}, scope.Grants)
}

// A remote cell verifies no access token itself: it sorts one by the
// platform's issuer and asks the platform, whose answer makes the person the
// principal. Without the issuer it cannot tell the token is the platform's,
// and refuses it unasked.
func TestHandleOAuth2SortsAPlatformAccessTokenByTheIssuerItIsGiven(t *testing.T) {
	t.Parallel()
	answer := &cell.Answer{
		Principal: cell.Principal{
			UserID: "user_1", HomeProjectID: domain.PlatformProjectID, Active: true,
			TokenID: "tkn_session_1", TokenType: string(domain.TokenTypeSessionToken),
			Scopes: []string{"project.write"}, Ceiling: cell.CeilingScopes,
		},
		ExpiresAt: time.Now().Add(time.Minute),
	}
	token := signedFixture(testPlatformIssuer)
	call := func(h *SecurityHandler) (context.Context, error) {
		return h.HandleOAuth2(withPathProject(t.Context(), "proj_us1_1"), api.CreateProjectOperation,
			api.OAuth2{Token: token, Scopes: []string{"project.write"}})
	}

	t.Run("with the issuer", func(t *testing.T) {
		t.Parallel()
		authority := &stubAuthority{answer: answer}
		ctx, err := call(NewSecurityHandler(nil).WithPlatformProject(domain.PlatformProjectID).
			WithPlatformAuthority(authority).WithPlatformIssuer(testPlatformIssuer))
		require.NoError(t, err)
		require.Len(t, authority.asked, 1)
		assert.Equal(t, token, authority.asked[0].Credential)
		scope, ok := GetScopeContext(ctx)
		require.True(t, ok)
		assert.Equal(t, "user_1", scope.PrincipalID)
	})
	t.Run("without it", func(t *testing.T) {
		t.Parallel()
		authority := &stubAuthority{answer: answer}
		_, err := call(NewSecurityHandler(nil).WithPlatformProject(domain.PlatformProjectID).
			WithPlatformAuthority(authority))
		require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)
		assert.Empty(t, authority.asked)
	})
}

// A cell sees the proof sent with a token, the platform the token: the answer
// names the key the token is bound to, and the cell holds the request to it,
// on every request, as the platform does on its own (ADR 082, amendment of
// 2026-12-22).
func TestHandleOAuth2HoldsATokenToTheKeyThePlatformNames(t *testing.T) {
	t.Parallel()
	key := dpoptest.NewKey(t)
	for name, tt := range map[string]struct {
		thumbprint string
		ctx        context.Context
		refused    string
	}{
		"bound, with a proof of its key":     {thumbprint: key.Thumbprint, ctx: withProof(t, key, testAccessToken)},
		"bound, sent as a bearer token":      {thumbprint: key.Thumbprint, ctx: t.Context(), refused: "must be sent with the DPoP scheme"},
		"bound, with a proof of another key": {thumbprint: key.Thumbprint, ctx: withProof(t, dpoptest.NewKey(t), testAccessToken), refused: "another key"},
		"unbound, sent as a bearer token":    {ctx: t.Context()},
		"unbound, with a proof":              {ctx: withProof(t, key, testAccessToken), refused: "must be sent with the Bearer scheme"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			handler := NewSecurityHandler(nil).WithPlatformProject(domain.PlatformProjectID).WithPlatformIssuer(testPlatformIssuer).
				WithPlatformAuthority(&stubAuthority{answer: &cell.Answer{
					Principal: cell.Principal{
						UserID: "user_1", HomeProjectID: domain.PlatformProjectID, Active: true,
						TokenID: "tkn_1", TokenType: string(domain.TokenTypeOIDCAccessToken),
						Scopes: []string{"user.read"}, Ceiling: cell.CeilingScopes, KeyThumbprint: tt.thumbprint,
					},
					ExpiresAt: time.Now().Add(time.Minute),
				}})
			_, err := handler.HandleOAuth2(withPathProject(tt.ctx, "proj_us1_1"), api.QueryUsersOperation,
				api.OAuth2{Token: testAccessToken, Scopes: []string{"user.read"}})
			_, ok, credentialErr := handler.CredentialOfBearer(tt.ctx, testAccessToken)
			if tt.refused == "" {
				require.NoError(t, err)
				require.NoError(t, credentialErr)
				assert.True(t, ok)
				return
			}
			requireBindingRefused(t, err, tt.refused)
			requireBindingRefused(t, credentialErr, tt.refused)
		})
	}
}
