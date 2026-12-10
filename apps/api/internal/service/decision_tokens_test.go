package service_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
)

const (
	decisionTokenProject = "proj_shop"
	approvalPageClient   = "https://zitadel.example/console/approvals/client.json"
)

// decisionTokenStores is what the verifiers read: the project's signing
// key, one session and one delegation.
type decisionTokenStores struct {
	session    *domain.Session
	delegation *domain.Delegation
}

func decisionTokenVerifierDeps(t *testing.T, public ed25519.PublicKey, stores decisionTokenStores) (*servicemocks.MockKeyService, *servicemocks.MockPool) {
	t.Helper()
	ctrl := gomock.NewController(t)
	keys := servicemocks.NewMockKeyService(ctrl)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	keys.EXPECT().GetProjectPublicSigningKeys(gomock.Any(), decisionTokenProject, domain.SigningKeyPurposeToken).
		Return([]jose.JSONWebKey{{Key: public, KeyID: accessTokenKeyID, Algorithm: string(jose.EdDSA)}}, nil).AnyTimes()
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	stmts.EXPECT().GetSessionByID(gomock.Any(), decisionTokenProject, "session_1").DoAndReturn(
		func(context.Context, string, string) (*domain.Session, error) {
			if stores.session == nil {
				return nil, domain.ErrSessionNotFound()
			}
			return stores.session, nil
		}).AnyTimes()
	stmts.EXPECT().GetDelegation(gomock.Any(), decisionTokenProject, "dlg_1").Return(stores.delegation, nil).AnyTimes()
	return keys, pool
}

func decisionTokenClaims(now time.Time, change func(map[string]any)) map[string]any {
	c := map[string]any{
		"iss":       "https://shop.example",
		"sub":       "user_1",
		"aud":       []string{"https://api.shop.example"},
		"exp":       now.Add(5 * time.Minute).Unix(),
		"jti":       "token_1",
		"client_id": "client_agent",
		"scope":     "refunds.write",
		"sid":       "session_1",
	}
	if change != nil {
		change(c)
	}
	return c
}

func activeDecisionSession(now time.Time, factors ...domain.AuthFactor) *domain.Session {
	user := "user_1"
	return &domain.Session{
		ProjectID: decisionTokenProject,
		ID:        "session_1",
		UserID:    &user,
		ExpiresAt: now.Add(time.Hour),
		Factors:   append([]domain.AuthFactor{&domain.AuthFactorUser{UserID: user}}, factors...),
	}
}

func TestProjectDecisionTokens_VerifyDecisionToken(t *testing.T) {
	t.Parallel()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	_, stranger, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	now := time.Now()
	revoked := now.Add(-time.Minute)
	delegated := func(c map[string]any) {
		c["delegation_id"] = "dlg_1"
		c["act"] = map[string]any{"sub": "client_agent"}
	}
	delegation := func(revokedAt *time.Time) *domain.Delegation {
		return &domain.Delegation{
			ProjectID: decisionTokenProject, ID: "dlg_1", UserID: "user_1", ClientID: "client_agent",
			Grantor: "user_1", ExpiresAt: now.Add(time.Hour), RevokedAt: revokedAt,
		}
	}

	tests := []struct {
		name    string
		claims  map[string]any
		signer  ed25519.PrivateKey
		stores  decisionTokenStores
		want    *service.DecisionToken
		wantErr error
	}{
		{
			name:   "an agent's token for a user, under a live delegation",
			claims: decisionTokenClaims(now, delegated),
			stores: decisionTokenStores{session: activeDecisionSession(now), delegation: delegation(nil)},
			want: &service.DecisionToken{
				Audience: []string{"https://api.shop.example"},
				Caller: domain.DecisionCallerChain{
					UserID: "user_1", ClientID: "client_agent", Act: []byte(`{"sub":"client_agent"}`),
					DelegationID: "dlg_1", Grantor: "user_1", Scopes: []string{"refunds.write"},
				},
			},
		},
		{
			name:   "a revoked delegation is no refusal: the decision denies it and names who asked",
			claims: decisionTokenClaims(now, delegated),
			stores: decisionTokenStores{session: activeDecisionSession(now), delegation: delegation(&revoked)},
			want: &service.DecisionToken{
				Audience: []string{"https://api.shop.example"},
				Caller: domain.DecisionCallerChain{
					UserID: "user_1", ClientID: "client_agent", Act: []byte(`{"sub":"client_agent"}`),
					DelegationID: "dlg_1", Scopes: []string{"refunds.write"},
				},
				DelegationEnded: true,
			},
		},
		{
			name: "a client's own token acts for nobody",
			claims: decisionTokenClaims(now, func(c map[string]any) {
				c["sub"] = "client_agent"
				delete(c, "sid")
			}),
			want: &service.DecisionToken{
				Audience: []string{"https://api.shop.example"},
				Caller:   domain.DecisionCallerChain{ClientID: "client_agent", Scopes: []string{"refunds.write"}},
			},
		},
		{
			name:    "a token another key signed",
			claims:  decisionTokenClaims(now, nil),
			signer:  stranger,
			wantErr: domain.ErrInvalidToken(),
		},
		{
			name:    "a token whose session ended",
			claims:  decisionTokenClaims(now, nil),
			wantErr: domain.ErrTokenRevoked(),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			keys, pool := decisionTokenVerifierDeps(t, public, tt.stores)
			signer := tt.signer
			if signer == nil {
				signer = private
			}
			token := signAccessToken(t, signer, accessTokenKeyID, service.AccessTokenType, tt.claims)

			got, err := service.NewProjectDecisionTokens(keys, pool).VerifyDecisionToken(context.Background(), decisionTokenProject, token)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestProjectApprovers_AuthenticateApprover(t *testing.T) {
	t.Parallel()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	now := time.Now()
	passkey := func(at time.Time, verified bool) *domain.AuthFactorPasskey {
		f := domain.SetAuthFactorPasskey(at)
		f.UserVerified = verified
		return f
	}
	sso := func(at time.Time) *domain.AuthFactorSSO {
		f := &domain.AuthFactorSSO{ConnectionID: "conn_1"}
		f.SetLastVerifiedAt(at)
		return f
	}
	pageToken := func(change func(map[string]any)) map[string]any {
		return decisionTokenClaims(now, func(c map[string]any) {
			c["client_id"] = approvalPageClient
			if change != nil {
				change(c)
			}
		})
	}

	tests := []struct {
		name    string
		claims  map[string]any
		session *domain.Session
		want    *service.Approver
		wantErr error
	}{
		{
			name:    "the newest check that counts: a passkey with user verification after an SSO sign-in",
			claims:  pageToken(nil),
			session: activeDecisionSession(now, sso(now.Add(-10*time.Minute)), passkey(now.Add(-2*time.Minute), true)),
			want:    &service.Approver{UserID: "user_1", Method: domain.ApprovalMethodPasskey, CheckedAt: now.Add(-2 * time.Minute)},
		},
		{
			name:    "the company's identity provider",
			claims:  pageToken(nil),
			session: activeDecisionSession(now, sso(now.Add(-time.Minute))),
			want:    &service.Approver{UserID: "user_1", Method: domain.ApprovalMethodSSO, CheckedAt: now.Add(-time.Minute)},
		},
		{
			name:    "a passkey without user verification counts for nothing",
			claims:  pageToken(nil),
			session: activeDecisionSession(now, passkey(now, false)),
			want:    &service.Approver{UserID: "user_1"},
		},
		{
			name:    "a token of another client, such as the agent's own for the user",
			claims:  decisionTokenClaims(now, nil),
			session: activeDecisionSession(now, passkey(now, true)),
			wantErr: domain.ErrInvalidToken(),
		},
		{
			name: "a client's own token answers for nobody",
			claims: pageToken(func(c map[string]any) {
				c["sub"] = approvalPageClient
				delete(c, "sid")
			}),
			wantErr: domain.ErrInvalidToken(),
		},
		{
			name:    "a token whose session ended",
			claims:  pageToken(nil),
			wantErr: domain.ErrTokenRevoked(),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			keys, pool := decisionTokenVerifierDeps(t, public, decisionTokenStores{session: tt.session})
			token := signAccessToken(t, private, accessTokenKeyID, service.AccessTokenType, tt.claims)
			approvers := service.NewProjectApprovers(keys, pool, func(projectID string) []string {
				assert.Equal(t, decisionTokenProject, projectID)
				return []string{approvalPageClient}
			})

			got, err := approvers.AuthenticateApprover(context.Background(), decisionTokenProject, token)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want.UserID, got.UserID)
			assert.Equal(t, tt.want.Method, got.Method)
			assert.True(t, tt.want.CheckedAt.Equal(got.CheckedAt), "checked at %v, want %v", got.CheckedAt, tt.want.CheckedAt)
		})
	}
}
