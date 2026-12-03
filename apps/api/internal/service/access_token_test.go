package service_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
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

const (
	accessTokenProject = "proj_platform"
	accessTokenIssuer  = "https://zitadel.example/oauth"
	accessTokenKeyID   = "key_1"
)

// accessTokenFixture is what one case of the verifier's test varies: the
// token's header and claims, the key that signs it, and what the stores say.
type accessTokenFixture struct {
	typ     string
	keyID   string
	claims  map[string]any
	signer  ed25519.PrivateKey
	raw     string
	keysErr error
	session *domain.Session
	// sessionErr is what reading the session answers when session is nil.
	sessionErr error
}

func signAccessToken(t *testing.T, key ed25519.PrivateKey, keyID, typ string, claims map[string]any) string {
	t.Helper()
	options := (&jose.SignerOptions{}).WithHeader(jose.HeaderKey("kid"), keyID)
	if typ != "" {
		options = options.WithType(jose.ContentType(typ))
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.EdDSA, Key: key}, options)
	require.NoError(t, err)
	payload, err := json.Marshal(claims)
	require.NoError(t, err)
	signed, err := signer.Sign(payload)
	require.NoError(t, err)
	token, err := signed.CompactSerialize()
	require.NoError(t, err)
	return token
}

func TestAccessTokenVerifier_Verify(t *testing.T) {
	t.Parallel()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	_, stranger, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	now := time.Now()
	user := "user_1"
	activeSession := func() *domain.Session {
		return &domain.Session{
			ProjectID: accessTokenProject,
			ID:        "session_1",
			TokenID:   "token_session_1",
			UserID:    &user,
			ExpiresAt: now.Add(time.Hour),
			Factors:   []domain.AuthFactor{&domain.AuthFactorUser{UserID: user}},
		}
	}
	claims := func(change func(map[string]any)) map[string]any {
		c := map[string]any{
			"iss":       accessTokenIssuer,
			"sub":       user,
			"aud":       []string{"https://zitadel.example/api/v1"},
			"exp":       now.Add(5 * time.Minute).Unix(),
			"iat":       now.Unix(),
			"jti":       "token_1",
			"client_id": "client_1",
			"scope":     "user.read team.read",
			"sid":       "session_1",
		}
		if change != nil {
			change(c)
		}
		return c
	}
	otherUser := "user_2"

	tests := []struct {
		name    string
		fixture accessTokenFixture
		wantErr error
		// How far the verifier gets: the keys, then the session. A bearer that
		// is not a token of this issuer's kind reads neither.
		readsKeys, readsSession bool
	}{
		{
			name:      "a token of the issuer, in an active session of its subject",
			fixture:   accessTokenFixture{claims: claims(nil), session: activeSession()},
			readsKeys: true, readsSession: true,
		},
		{
			name:      "the application/ form of the type",
			fixture:   accessTokenFixture{typ: "application/at+jwt", claims: claims(nil), session: activeSession()},
			readsKeys: true, readsSession: true,
		},
		{
			name:    "not a signed token",
			fixture: accessTokenFixture{raw: "a.b.c.d.e"},
			wantErr: domain.ErrInvalidToken(),
		},
		{
			name:    "an ID token's type",
			fixture: accessTokenFixture{typ: "JWT", claims: claims(nil)},
			wantErr: domain.ErrInvalidToken(),
		},
		{
			name:      "a key the issuer does not have",
			fixture:   accessTokenFixture{keyID: "key_other", claims: claims(nil)},
			wantErr:   domain.ErrInvalidToken(),
			readsKeys: true,
		},
		{
			name:      "another key under the issuer's key ID",
			fixture:   accessTokenFixture{signer: stranger, claims: claims(nil)},
			wantErr:   domain.ErrInvalidToken(),
			readsKeys: true,
		},
		{
			name:      "another issuer",
			fixture:   accessTokenFixture{claims: claims(func(c map[string]any) { c["iss"] = "https://zitadel.example/oauth/proj_customer" })},
			wantErr:   domain.ErrInvalidToken(),
			readsKeys: true,
		},
		{
			name:      "expired",
			fixture:   accessTokenFixture{claims: claims(func(c map[string]any) { c["exp"] = now.Add(-time.Second).Unix() })},
			wantErr:   domain.ErrInvalidToken(),
			readsKeys: true,
		},
		{
			name:      "no expiry",
			fixture:   accessTokenFixture{claims: claims(func(c map[string]any) { delete(c, "exp") })},
			wantErr:   domain.ErrInvalidToken(),
			readsKeys: true,
		},
		{
			name:      "no session",
			fixture:   accessTokenFixture{claims: claims(func(c map[string]any) { delete(c, "sid") })},
			wantErr:   domain.ErrInvalidToken(),
			readsKeys: true,
		},
		{
			name:      "no subject",
			fixture:   accessTokenFixture{claims: claims(func(c map[string]any) { delete(c, "sub") })},
			wantErr:   domain.ErrInvalidToken(),
			readsKeys: true,
		},
		{
			name:      "a session that is gone",
			fixture:   accessTokenFixture{claims: claims(nil), sessionErr: domain.ErrSessionNotFound()},
			wantErr:   domain.ErrTokenRevoked(),
			readsKeys: true, readsSession: true,
		},
		{
			name: "a session of another person",
			fixture: accessTokenFixture{claims: claims(nil), session: func() *domain.Session {
				s := activeSession()
				s.UserID = &otherUser
				return s
			}()},
			wantErr:   domain.ErrTokenRevoked(),
			readsKeys: true, readsSession: true,
		},
		{
			name: "a session that expired",
			fixture: accessTokenFixture{claims: claims(nil), session: func() *domain.Session {
				s := activeSession()
				s.ExpiresAt = now.Add(-time.Minute)
				return s
			}()},
			wantErr:   domain.ErrTokenRevoked(),
			readsKeys: true, readsSession: true,
		},
		{
			name: "a session nobody signed in to",
			fixture: accessTokenFixture{claims: claims(nil), session: func() *domain.Session {
				s := activeSession()
				s.Factors = nil
				return s
			}()},
			wantErr:   domain.ErrTokenRevoked(),
			readsKeys: true, readsSession: true,
		},
		{
			name:      "the key store is unavailable",
			fixture:   accessTokenFixture{claims: claims(nil), keysErr: database.NewUnavailableError(nil)},
			wantErr:   domain.ErrUnavailable(),
			readsKeys: true,
		},
		{
			name:      "the session store fails",
			fixture:   accessTokenFixture{claims: claims(nil), sessionErr: errors.New("boom")},
			wantErr:   domain.ErrInternal(nil),
			readsKeys: true, readsSession: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			keys := servicemocks.NewMockKeyService(ctrl)
			pool := servicemocks.NewMockPool(ctrl)
			stmts := servicemocks.NewMockAllStatements(ctrl)

			f := tt.fixture
			if tt.readsKeys {
				keys.EXPECT().GetProjectPublicSigningKeys(gomock.Any(), accessTokenProject, domain.SigningKeyPurposeToken).
					Return([]jose.JSONWebKey{{Key: public, KeyID: accessTokenKeyID, Algorithm: string(jose.EdDSA)}}, f.keysErr)
			}
			if tt.readsSession {
				pool.EXPECT().Statements().Return(stmts)
				stmts.EXPECT().GetSessionByID(gomock.Any(), accessTokenProject, "session_1").Return(f.session, f.sessionErr)
			}

			token := f.raw
			if token == "" {
				typ, keyID, signer := f.typ, f.keyID, f.signer
				if typ == "" {
					typ = service.AccessTokenType
				}
				if keyID == "" {
					keyID = accessTokenKeyID
				}
				if signer == nil {
					signer = private
				}
				token = signAccessToken(t, signer, keyID, typ, f.claims)
			}

			verifier := service.NewAccessTokenVerifier(keys, pool, accessTokenProject, accessTokenIssuer)
			got, err := verifier.Verify(context.Background(), token)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, got)
				// A refusal is never a server fault, and a fault never a refusal:
				// the API answers 401 for the one and 5xx for the other.
				refused := errors.Is(err, domain.ErrInvalidToken()) || errors.Is(err, domain.ErrTokenRevoked())
				assert.NotEqual(t, refused, domain.IsServerFault(err))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, accessTokenProject, got.ProjectID)
			assert.Equal(t, user, got.UserID)
			assert.Equal(t, "client_1", got.ClientID)
			assert.Equal(t, "token_1", got.TokenID)
			assert.Equal(t, []string{"user.read", "team.read"}, got.Scopes)
			assert.Equal(t, []string{"https://zitadel.example/api/v1"}, got.Audience)

			session := got.SessionToken()
			require.NoError(t, domain.ValidateSessionToken(session))
			assert.Equal(t, user, session.UserID)
			assert.Equal(t, "session_1", *session.SessionID)
			assert.Empty(t, session.Scope, "a session's token grants no scope, and neither does this one")
		})
	}
}

// A token a lasting grant's refresh issued names its grant, and stands on
// it: the verifier checks, on every call, that the grant still stands for
// the token's subject and client, that it is lasting, and that the subject
// is an active user. It never reads the session the grant was given in (the
// mock fails a test that does), so the token outlives that session (ADR 082,
// amendment of 2026-12-03). A session-bound grant's tokens name no grant and
// are verified against their session (TestAccessTokenVerifier_Verify).
func TestAccessTokenVerifier_VerifyGrantBacked(t *testing.T) {
	t.Parallel()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	now := time.Now()
	expiry := now.Add(5 * time.Minute).Truncate(time.Second)
	claims := func(change func(map[string]any)) map[string]any {
		c := map[string]any{
			"iss":       accessTokenIssuer,
			"sub":       "user_1",
			"aud":       []string{"https://zitadel.example/api/v1"},
			"exp":       expiry.Unix(),
			"iat":       now.Unix(),
			"jti":       "token_1",
			"client_id": "client_1",
			"scope":     "user.read",
			"sid":       "session_ended",
			"grant_id":  "refresh_1",
		}
		if change != nil {
			change(c)
		}
		return c
	}
	grant := func(change func(*domain.RefreshGrant)) *domain.RefreshGrant {
		g := &domain.RefreshGrant{
			ProjectID: accessTokenProject,
			ID:        "refresh_1",
			ClientID:  "client_1",
			UserID:    "user_1",
			SessionID: "session_ended",
			Lasting:   true,
			ExpiresAt: now.Add(domain.RefreshTokenTTL),
		}
		if change != nil {
			change(g)
		}
		return g
	}
	boom := errors.New("boom")

	tests := []struct {
		name     string
		claims   map[string]any
		grant    *domain.RefreshGrant
		grantErr error
		// readsUser is whether the verifier gets as far as the user.
		readsUser bool
		userErr   error
		wantErr   error
	}{
		{name: "a grant that stands, of an active user", claims: claims(nil), grant: grant(nil), readsUser: true},
		{
			name:   "a token that names its grant and no session",
			claims: claims(func(c map[string]any) { delete(c, "sid") }), grant: grant(nil), readsUser: true,
		},
		{name: "a grant that was revoked", claims: claims(nil), grantErr: database.NewNoRowFoundError(nil), wantErr: domain.ErrTokenRevoked()},
		{
			name: "a grant of another person", claims: claims(nil),
			grant: grant(func(g *domain.RefreshGrant) { g.UserID = "user_2" }), wantErr: domain.ErrTokenRevoked(),
		},
		{
			name: "a grant of another client", claims: claims(nil),
			grant: grant(func(g *domain.RefreshGrant) { g.ClientID = "client_2" }), wantErr: domain.ErrTokenRevoked(),
		},
		{
			// Only a lasting grant's refresh names its grant: a session-bound
			// grant never stands in for the session it ends with.
			name: "a session-bound grant", claims: claims(nil),
			grant: grant(func(g *domain.RefreshGrant) { g.Lasting = false }), wantErr: domain.ErrTokenRevoked(),
		},
		{
			name: "a grant that expired", claims: claims(nil),
			grant: grant(func(g *domain.RefreshGrant) { g.ExpiresAt = now.Add(-time.Second) }), wantErr: domain.ErrTokenRevoked(),
		},
		{
			name: "a user who is no longer active", claims: claims(nil), grant: grant(nil),
			readsUser: true, userErr: database.NewNoRowFoundError(nil), wantErr: domain.ErrTokenRevoked(),
		},
		{name: "the grant store fails", claims: claims(nil), grantErr: boom, wantErr: domain.ErrInternal(nil)},
		{name: "the grant store is unavailable", claims: claims(nil), grantErr: database.NewUnavailableError(nil), wantErr: domain.ErrUnavailable()},
		{name: "the user store fails", claims: claims(nil), grant: grant(nil), readsUser: true, userErr: boom, wantErr: domain.ErrInternal(nil)},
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
			stmts.EXPECT().GetRefreshGrant(gomock.Any(), accessTokenProject, "refresh_1").Return(tt.grant, tt.grantErr)
			if tt.readsUser {
				stmts.EXPECT().GetUser(gomock.Any(), database.And(
					database.Equal(database.Col(domain.UserFieldProjectID), accessTokenProject),
					database.Equal(database.Col(domain.UserFieldID), "user_1"),
					database.Equal(database.Col(domain.UserFieldStatus), domain.UserStatusActive.String()),
				), service.UserQueryOptions{}).Return(&domain.User{ID: "user_1"}, tt.userErr)
			}

			verifier := service.NewAccessTokenVerifier(keys, pool, accessTokenProject, accessTokenIssuer)
			got, err := verifier.Verify(context.Background(), signAccessToken(t, private, accessTokenKeyID, service.AccessTokenType, tt.claims))
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, got)
				refused := errors.Is(err, domain.ErrInvalidToken()) || errors.Is(err, domain.ErrTokenRevoked())
				assert.NotEqual(t, refused, domain.IsServerFault(err))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "refresh_1", got.GrantID)
			assert.Nil(t, got.Session, "the token stands on its grant, not on a session")
			assert.Equal(t, "user_1", got.UserID)
			assert.Equal(t, []string{"user.read"}, got.Scopes)

			// What the API's handlers read: the same person, no session, and
			// no longer than the access token itself.
			presented := got.SessionToken()
			assert.Equal(t, domain.TokenTypeOIDCAccessToken, presented.Type)
			assert.Equal(t, "user_1", presented.UserID)
			assert.Equal(t, "token_1", presented.TokenID)
			assert.Nil(t, presented.SessionID, "no operation that needs a session, or a recent sign-in, takes it")
			assert.Equal(t, new("refresh_1"), presented.OIDCSessionID)
			require.NotNil(t, presented.ExpiresAt)
			assert.True(t, expiry.Equal(*presented.ExpiresAt))
			self, err := domain.SelfFromSession(presented, now)
			require.NoError(t, err, "the person's own operations take it")
			assert.Equal(t, "user_1", self.UserID())
		})
	}
}

// A token signed with an algorithm the issuer's keys do not use is refused
// before any key is read: "none", and a shared-secret one an attacker could
// sign with the public key.
func TestAccessTokenVerifier_RefusesOtherAlgorithms(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	verifier := service.NewAccessTokenVerifier(servicemocks.NewMockKeyService(ctrl), servicemocks.NewMockPool(ctrl), accessTokenProject, accessTokenIssuer)

	hmacSigner, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.HS256, Key: []byte("0123456789abcdef0123456789abcdef")},
		(&jose.SignerOptions{}).WithType(service.AccessTokenType).WithHeader("kid", accessTokenKeyID))
	require.NoError(t, err)
	signed, err := hmacSigner.Sign([]byte(`{"iss":"` + accessTokenIssuer + `"}`))
	require.NoError(t, err)
	hs256, err := signed.CompactSerialize()
	require.NoError(t, err)

	for name, token := range map[string]string{
		"HS256": hs256,
		// {"alg":"none","typ":"at+jwt"} . {} . no signature
		"none": "eyJhbGciOiJub25lIiwidHlwIjoiYXQrand0In0.e30.",
	} {
		_, err := verifier.Verify(context.Background(), token)
		require.ErrorIs(t, err, domain.ErrInvalidToken(), name)
	}
}
