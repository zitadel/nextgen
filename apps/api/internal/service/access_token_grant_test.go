package service_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// A token issued from a refresh grant is checked against that grant and its
// user, and outlives the session it was issued in (ADR 082, amendment of
// 2026-12-03).
func TestAccessTokenVerifier_VerifyGrantToken(t *testing.T) {
	t.Parallel()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	now := time.Now()
	user := "user_1"
	grant := func(change func(*domain.RefreshGrant)) *domain.RefreshGrant {
		g := &domain.RefreshGrant{
			ProjectID: accessTokenProject,
			ID:        "refresh_1",
			TokenID:   "tkn_current",
			ClientID:  "client_1",
			UserID:    user,
			SessionID: "session_1",
			ExpiresAt: now.Add(24 * time.Hour),
		}
		if change != nil {
			change(g)
		}
		return g
	}
	activeSession := &domain.Session{
		ProjectID: accessTokenProject,
		ID:        "session_1",
		TokenID:   "token_session_1",
		UserID:    &user,
		ExpiresAt: now.Add(time.Hour),
		Factors:   []domain.AuthFactor{&domain.AuthFactorUser{UserID: user}},
	}
	expiredSession := *activeSession
	expiredSession.ExpiresAt = now.Add(-time.Hour)
	boom := errors.New("boom")

	tests := []struct {
		name         string
		verification *service.RefreshGrantVerification
		verifyErr    error
		userErr      error
		readUser     bool
		wantErr      error
		// wantSession is whether the token still stands in its session.
		wantSession bool
	}{
		{
			name: "a standing grant in an active session",
			verification: &service.RefreshGrantVerification{
				Grant: grant(nil), UserActive: true, Session: activeSession, SessionActive: true,
			},
			wantSession: true,
		},
		{
			name: "a standing grant whose session is gone",
			verification: &service.RefreshGrantVerification{
				Grant: grant(nil), UserActive: true,
			},
		},
		{
			name: "a standing grant whose session has no verified check",
			verification: &service.RefreshGrantVerification{
				Grant: grant(nil), UserActive: true, Session: activeSession, SessionActive: false,
			},
		},
		{
			name: "a standing grant whose session expired",
			verification: &service.RefreshGrantVerification{
				Grant: grant(nil), UserActive: true, Session: &expiredSession, SessionActive: true,
			},
		},
		{name: "a grant that is gone", verifyErr: database.NewNoRowFoundError(nil), wantErr: domain.ErrTokenRevoked()},
		{
			name: "a grant of another client",
			verification: &service.RefreshGrantVerification{
				Grant: grant(func(g *domain.RefreshGrant) { g.ClientID = "client_2" }), UserActive: true,
			},
			wantErr: domain.ErrTokenRevoked(),
		},
		{
			name: "a grant of another person",
			verification: &service.RefreshGrantVerification{
				Grant: grant(func(g *domain.RefreshGrant) { g.UserID = "user_2" }), UserActive: true,
			},
			wantErr: domain.ErrTokenRevoked(),
		},
		{
			name: "a grant given in another session",
			verification: &service.RefreshGrantVerification{
				Grant: grant(func(g *domain.RefreshGrant) { g.SessionID = "session_2" }), UserActive: true,
			},
			wantErr: domain.ErrTokenRevoked(),
		},
		{
			name: "a grant that expired",
			verification: &service.RefreshGrantVerification{
				Grant: grant(func(g *domain.RefreshGrant) { g.ExpiresAt = now.Add(-time.Second) }), UserActive: true,
			},
			wantErr: domain.ErrTokenRevoked(),
		},
		{
			name: "a person who is no longer active",
			verification: &service.RefreshGrantVerification{
				Grant: grant(nil), UserActive: false, Session: activeSession, SessionActive: true,
			},
			wantErr: domain.ErrTokenRevoked(),
		},
		{
			name:         "the user disappears after grant verification",
			verification: &service.RefreshGrantVerification{Grant: grant(nil), UserActive: true},
			userErr:      database.NewNoRowFoundError(nil),
			readUser:     true,
			wantErr:      domain.ErrTokenRevoked(),
		},
		{
			name:         "the user store fails after grant verification",
			verification: &service.RefreshGrantVerification{Grant: grant(nil), UserActive: true},
			userErr:      boom,
			readUser:     true,
			wantErr:      domain.ErrInternal(nil),
		},
		{name: "the grant store fails", verifyErr: boom, wantErr: domain.ErrInternal(nil)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			keys := servicemocks.NewMockKeyService(ctrl)
			pool := servicemocks.NewMockPool(ctrl)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			keys.EXPECT().GetProjectPublicSigningKeys(gomock.Any(), accessTokenProject, domain.SigningKeyPurposeToken).
				Return([]jose.JSONWebKey{{Key: public, KeyID: accessTokenKeyID, Algorithm: string(jose.EdDSA)}}, nil)
			pool.EXPECT().Statements().Return(stmts)
			stmts.EXPECT().GetRefreshGrantForVerification(gomock.Any(), accessTokenProject, "refresh_1").Return(tt.verification, tt.verifyErr)
			if tt.wantErr == nil || tt.readUser {
				stmts.EXPECT().GetUser(gomock.Any(), database.And(
					database.Equal(database.Col(domain.UserFieldProjectID), accessTokenProject),
					database.Equal(database.Col(domain.UserFieldID), user),
					database.Equal(database.Col(domain.UserFieldStatus), domain.UserStatusActive.String()),
				), service.UserQueryOptions{}).
					Return(&domain.User{ID: user}, tt.userErr)
			}
			token := signAccessToken(t, private, accessTokenKeyID, service.AccessTokenType, map[string]any{
				"iss":                           accessTokenIssuer,
				"sub":                           user,
				"aud":                           []string{"https://zitadel.example/api/v1/mcp"},
				"exp":                           now.Add(5 * time.Minute).Unix(),
				"iat":                           now.Unix(),
				"jti":                           "token_1",
				"client_id":                     "client_1",
				"scope":                         "user.read",
				service.AccessTokenSessionClaim: "session_1",
				service.AccessTokenGrantClaim:   "refresh_1",
			})

			got, err := service.NewAccessTokenVerifier(keys, pool, accessTokenProject, accessTokenIssuer).Verify(context.Background(), token)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, got)
				refused := errors.Is(err, domain.ErrTokenRevoked())
				assert.NotEqual(t, refused, domain.IsServerFault(err))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "refresh_1", got.GrantID)
			require.NotNil(t, got.User)
			assert.Equal(t, user, got.User.ID)
			presented := got.SessionToken()
			assert.Equal(t, user, presented.UserID)
			if tt.wantSession {
				require.NotNil(t, got.Session)
				require.NoError(t, domain.ValidateSessionToken(presented))
				assert.Equal(t, "session_1", *presented.SessionID)
				return
			}
			assert.Nil(t, got.Session, "the token outlives its session")
			assert.Nil(t, presented.SessionID, "it stands in no session once that ended")
			assert.Equal(t, domain.TokenTypeOIDCAccessToken, presented.Type)
			assert.Equal(t, "token_1", presented.TokenID)
		})
	}
}
