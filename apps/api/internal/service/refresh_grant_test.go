package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const testTokenKeyID = "enc_key_01TESTTOKENKEY"

// testTokenCrypter seals as a project's token key does: a JWE that names the
// key in its header.
var testTokenCrypter = op.NewAES256GCMCrypto([32]byte{1, 2, 3}, testTokenKeyID)

// refreshFixture is a grant after its first rotation, and the tokens of its
// history: current is the grant's token, previous the one it replaced a
// moment ago, and older one that was replaced before that.
type refreshFixture struct {
	grant   *domain.RefreshGrant
	current domain.RefreshToken
}

func newRefreshFixture(rotatedAgo time.Duration) refreshFixture {
	return refreshFixture{
		grant: &domain.RefreshGrant{
			ProjectID:       "proj_1",
			ID:              "refresh_1",
			TokenID:         "tkn_current",
			PreviousTokenID: "tkn_previous",
			RotatedAt:       new(time.Now().Add(-rotatedAgo)),
			ClientID:        "shop",
			UserID:          "user_1",
			SessionID:       "sess_1",
			ExpiresAt:       time.Now().Add(time.Hour),
		},
		current: domain.RefreshToken{
			ProjectID: "proj_1",
			GrantID:   "refresh_1",
			TokenID:   "tkn_current",
			ClientID:  "shop",
			UserID:    "user_1",
			SessionID: "sess_1",
			Issuer:    "https://zitadel.example.com/oauth",
			Resource:  "https://zitadel.example.com/api/v1/mcp",
			Scopes:    []string{"user.read", "user.write", oidc.ScopeOfflineAccess},
		},
	}
}

// refreshSigner returns a signer of access tokens and the key that verifies
// them.
func refreshSigner(t *testing.T) (jose.Signer, any) {
	t.Helper()
	key := jose.JSONWebKey{Key: make([]byte, 32), KeyID: "sig_key_1", Algorithm: string(jose.HS256)}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.HS256, Key: key}, (&jose.SignerOptions{}).WithType("at+jwt"))
	require.NoError(t, err)
	return signer, key.Key
}

func accessTokenClaims(t *testing.T, token string, key any) map[string]any {
	t.Helper()
	parsed, err := jose.ParseSigned(token, []jose.SignatureAlgorithm{jose.HS256})
	require.NoError(t, err)
	payload, err := parsed.Verify(key)
	require.NoError(t, err)
	var claims map[string]any
	require.NoError(t, json.Unmarshal(payload, &claims))
	return claims
}

func TestRefreshService_Refresh(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	defined := []string{"user.read", "user.write", "team.read"}
	type step uint8
	const (
		// stepGrant reads the grant and stops; stepEnd deletes it;
		// stepSession and stepUser read that far; stepIssue issues. A
		// lasting grant reads no session (ADR 082, amendment of
		// 2026-12-03): the mock fails a test that reads it.
		stepGrant step = iota
		stepEnd
		stepSession
		stepUser
		stepIssue
	)
	tests := []struct {
		name string
		// rotatedAgo is how long ago the fixture's grant replaced its
		// previous token.
		rotatedAgo time.Duration
		// present is the id of the token presented; the current one when
		// empty.
		present string
		change  func(f *refreshFixture, in *service.RefreshInput)
		session *domain.Session
		// boundOnly is a case of the session a session-bound grant stands
		// on, which a lasting grant never reads.
		boundOnly bool
		// Each fault is returned by the step of its name.
		grantErr, sessionErr, userErr, rotateErr, deleteErr, emitErr error
		reach                                                        step
		// wantRotated is whether the grant gets a new current token.
		wantRotated bool
		wantScopes  []string
		// wantAccessScope is the access token's scope claim.
		wantAccessScope string
		wantErr         error
		// wantRollback is a fault: the callback returns it.
		wantRollback bool
	}{
		{
			name: "current_token_rotates", reach: stepIssue, wantRotated: true,
			wantScopes: []string{"user.read", "user.write", oidc.ScopeOfflineAccess}, wantAccessScope: "user.read user.write",
		},
		{
			// A response was lost, or two processes share the grant: the
			// token that was just replaced gets the current one again.
			name: "replaced_token_is_answered_again", present: "tkn_previous", rotatedAgo: 20 * time.Second, reach: stepIssue,
			wantScopes: []string{"user.read", "user.write", oidc.ScopeOfflineAccess}, wantAccessScope: "user.read user.write",
		},
		{
			// Later than that, a second use is a stolen token's: the grant
			// ends for whoever holds it.
			name: "replaced_token_reused_later", present: "tkn_previous", rotatedAgo: domain.RefreshTokenReuseGrace + time.Second,
			reach: stepEnd, wantErr: domain.ErrRefreshTokenInvalid(),
		},
		{name: "older_token_reused", present: "tkn_older", reach: stepEnd, wantErr: domain.ErrRefreshTokenInvalid()},
		{name: "grant_gone", grantErr: database.NewNoRowFoundError(nil), wantErr: domain.ErrRefreshTokenInvalid()},
		{
			name:    "another_client",
			change:  func(_ *refreshFixture, in *service.RefreshInput) { in.ClientID = "other" },
			wantErr: domain.ErrRefreshTokenInvalid(),
		},
		{
			// A token that says another client than its grant was not issued
			// for it; whoever presents it holds no token of this grant.
			name:    "token_of_another_client",
			change:  func(f *refreshFixture, in *service.RefreshInput) { f.current.ClientID, in.ClientID = "other", "other" },
			wantErr: domain.ErrRefreshTokenInvalid(),
		},
		{
			name:    "token_of_another_user",
			change:  func(f *refreshFixture, _ *service.RefreshInput) { f.current.UserID = "user_2" },
			wantErr: domain.ErrRefreshTokenInvalid(),
		},
		{
			name:    "token_of_another_session",
			change:  func(f *refreshFixture, _ *service.RefreshInput) { f.current.SessionID = "sess_2" },
			wantErr: domain.ErrRefreshTokenInvalid(),
		},
		{
			name:   "expired",
			change: func(f *refreshFixture, _ *service.RefreshInput) { f.grant.ExpiresAt = time.Now().Add(-time.Second) },
			reach:  stepEnd, wantErr: domain.ErrRefreshTokenInvalid(),
		},
		// A session-bound grant ends with the session it was given in
		// (ADR 082 §9).
		{name: "session_gone", boundOnly: true, sessionErr: domain.ErrSessionNotFound(), reach: stepSession, wantErr: domain.ErrRefreshTokenInvalid()},
		{
			name:      "session_expired",
			boundOnly: true,
			session:   &domain.Session{ProjectID: "proj_1", ID: "sess_1", UserID: new("user_1"), ExpiresAt: time.Now().Add(-time.Second), Factors: []domain.AuthFactor{&domain.AuthFactorUser{UserID: "user_1"}}},
			reach:     stepSession, wantErr: domain.ErrRefreshTokenInvalid(),
		},
		{name: "session_of_another_user", boundOnly: true, session: activeSession(new("user_2")), reach: stepSession, wantErr: domain.ErrRefreshTokenInvalid()},
		// A user who is no longer active ends either kind of grant.
		{name: "user_not_active", userErr: database.NewNoRowFoundError(nil), reach: stepUser, wantErr: domain.ErrRefreshTokenInvalid()},
		{
			// A scope the API no longer defines leaves the grant: the next
			// refresh token does not hold it either.
			name:   "scope_no_longer_defined",
			change: func(_ *refreshFixture, in *service.RefreshInput) { in.Defined = []string{"user.read"} },
			reach:  stepIssue, wantRotated: true,
			wantScopes: []string{"user.read", oidc.ScopeOfflineAccess}, wantAccessScope: "user.read",
		},
		{
			// RFC 6749 §6: this answer's access token is narrowed, the
			// grant keeps what it holds.
			name:   "narrowed",
			change: func(_ *refreshFixture, in *service.RefreshInput) { in.Requested = []string{"user.read"} },
			reach:  stepIssue, wantRotated: true,
			wantScopes: []string{"user.read", oidc.ScopeOfflineAccess}, wantAccessScope: "user.read",
		},
		{
			name:   "scope_not_granted",
			change: func(_ *refreshFixture, in *service.RefreshInput) { in.Requested = []string{"team.read"} },
			reach:  stepUser, wantErr: domain.ErrRefreshScopeNotGranted(),
		},
		{name: "grant_read_fails", grantErr: boom, wantErr: domain.ErrInternal(nil), wantRollback: true},
		{name: "grant_read_unavailable", grantErr: database.NewUnavailableError(nil), wantErr: domain.ErrUnavailable(), wantRollback: true},
		{name: "session_read_fails", boundOnly: true, sessionErr: boom, reach: stepSession, wantErr: domain.ErrInternal(nil), wantRollback: true},
		{name: "user_read_fails", userErr: boom, reach: stepUser, wantErr: domain.ErrInternal(nil), wantRollback: true},
		{name: "rotation_fails", rotateErr: boom, reach: stepIssue, wantRotated: true, wantErr: domain.ErrInternal(nil), wantRollback: true},
		{name: "ending_fails", present: "tkn_older", deleteErr: boom, reach: stepEnd, wantErr: domain.ErrInternal(nil), wantRollback: true},
		{name: "ending_event_fails", present: "tkn_older", emitErr: boom, reach: stepEnd, wantErr: domain.ErrInternal(nil), wantRollback: true},
	}
	// Every case runs for a session-bound grant, as a client the person
	// never consented to holds, and for a lasting one (ADR 082, amendment of
	// 2026-12-03).
	for _, lasting := range []bool{false, true} {
		kind := "session_bound"
		if lasting {
			kind = "lasting"
		}
		for _, tt := range tests {
			if lasting && tt.boundOnly {
				continue
			}
			t.Run(kind+"/"+tt.name, func(t *testing.T) {
				t.Parallel()
				ctrl := gomock.NewController(t)
				pool := servicemocks.NewMockPool(ctrl)
				stmts := servicemocks.NewMockAllStatements(ctrl)
				statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
				keys := servicemocks.NewMockKeyService(ctrl)
				signer, verifyKey := refreshSigner(t)
				keys.EXPECT().GetProjectSigner(gomock.Any(), "proj_1", domain.SigningKeyPurposeToken, gomock.Any()).Return(signer, nil)
				keys.EXPECT().GetProjectCrypter(gomock.Any(), "proj_1", domain.EncryptionKeyPurposeToken).Return(testTokenCrypter, nil)

				fixture := newRefreshFixture(cmpDuration(tt.rotatedAgo, time.Hour))
				fixture.grant.Lasting = lasting
				input := service.RefreshInput{ClientID: "shop", Defined: defined}
				if tt.change != nil {
					tt.change(&fixture, &input)
				}
				presented := fixture.current
				if tt.present != "" {
					presented.TokenID = tt.present
				}
				input.Token = &presented
				session := activeSession(new("user_1"))
				if tt.session != nil {
					session = tt.session
				}
				ended := tt.reach == stepEnd ||
					(tt.reach == stepSession && tt.sessionErr != boom) ||
					(tt.reach == stepUser && errors.Is(tt.wantErr, domain.ErrRefreshTokenInvalid()))

				var callbackErr error
				pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
					func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
						callbackErr = fn(ctx, statementer)
						return callbackErr
					},
				)
				statementer.EXPECT().Statements().Return(stmts).AnyTimes()
				stmts.EXPECT().GetRefreshGrant(gomock.Any(), "proj_1", "refresh_1").Return(fixture.grant, tt.grantErr)
				if tt.reach >= stepSession && !lasting {
					stmts.EXPECT().GetSessionByID(gomock.Any(), "proj_1", "sess_1").Return(session, tt.sessionErr)
				}
				if tt.reach >= stepUser {
					stmts.EXPECT().GetUser(gomock.Any(), database.And(
						database.Equal(database.Col(domain.UserFieldProjectID), "proj_1"),
						database.Equal(database.Col(domain.UserFieldID), "user_1"),
						database.Equal(database.Col(domain.UserFieldStatus), domain.UserStatusActive.String()),
					), service.UserQueryOptions{}).Return(&domain.User{ID: "user_1"}, tt.userErr)
				}
				var events []*domain.Event
				insertEvent := func() {
					stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
						events = append(events, ev)
						return tt.emitErr
					})
				}
				if ended {
					stmts.EXPECT().DeleteRefreshGrant(gomock.Any(), "proj_1", "refresh_1").Return(tt.deleteErr)
					if tt.deleteErr == nil {
						insertEvent()
					}
				}
				var rotatedTo time.Time
				if tt.reach == stepIssue {
					ids := []string{"tkn_access"}
					if tt.wantRotated {
						ids = []string{"tkn_next", "tkn_access"}
						stmts.EXPECT().RotateRefreshGrant(gomock.Any(), "proj_1", "refresh_1", "tkn_current", "tkn_next", gomock.Any(), gomock.Any()).DoAndReturn(
							func(_ context.Context, _, _, _, _ string, _, expiresAt time.Time) error {
								rotatedTo = expiresAt
								return tt.rotateErr
							},
						)
					}
					if tt.rotateErr != nil {
						ids = ids[:1]
					}
					for _, id := range ids {
						stmts.EXPECT().NewManagedID(string(domain.TokenPrefix)).Return(id, nil)
					}
					if tt.rotateErr == nil {
						insertEvent()
					}
				}

				issued, err := service.NewRefreshService(service.NewPool(pool), keys).Refresh(t.Context(), input)

				if tt.wantErr != nil {
					assert.ErrorIs(t, err, tt.wantErr)
					assert.Zero(t, issued)
					if tt.wantRollback {
						assert.Error(t, callbackErr, "a fault must roll the refresh back")
						return
					}
					assert.NoError(t, callbackErr, "a refusal must commit what it ended")
					if !ended {
						assert.Empty(t, events)
						return
					}
					require.Len(t, events, 1)
					assert.Equal(t, domain.EventTypeAuthTokenRevoked, events[0].EventType)
					assert.Equal(t, new("refresh_grant"), events[0].EntityType)
					assert.Equal(t, new("refresh_1"), events[0].EntityID)
					assert.Equal(t, new("user_1"), events[0].UserID)
					assert.Equal(t, new("sess_1"), events[0].SessionID)
					assert.Equal(t, "shop", events[0].ClientID, "the grant's client, though the endpoint authenticated no bearer")
					return
				}
				require.NoError(t, err)
				require.NoError(t, callbackErr)
				assert.Equal(t, tt.wantScopes, issued.Scopes)
				assert.Equal(t, domain.AccessTokenTTL, issued.ExpiresIn)

				next, err := domain.OpenRefreshToken(issued.RefreshToken, testTokenCrypter)
				require.NoError(t, err)
				want := fixture.current
				want.Use = next.Use
				want.TokenID = "tkn_current"
				if tt.wantRotated {
					want.TokenID = "tkn_next"
					if lasting {
						assert.WithinDuration(t, time.Now().Add(domain.RefreshTokenTTL), rotatedTo, 5*time.Second, "an idle lifetime, which a rotation starts anew and no session shortens")
					} else {
						assert.WithinDuration(t, session.ExpiresAt, rotatedTo, time.Second, "the grant ends with its session, which is sooner than the refresh token's lifetime")
					}
				}
				want.Scopes = []string{"user.read", "user.write", oidc.ScopeOfflineAccess}
				if len(input.Defined) == 1 {
					want.Scopes = []string{"user.read", oidc.ScopeOfflineAccess}
				}
				assert.Equal(t, &want, next, "the next token keeps what the grant is for")

				claims := accessTokenClaims(t, issued.AccessToken, verifyKey)
				assert.Equal(t, tt.wantAccessScope, claims["scope"], "offline_access is no scope of the API")
				assert.Equal(t, "https://zitadel.example.com/oauth", claims["iss"])
				assert.Equal(t, []any{"https://zitadel.example.com/api/v1/mcp"}, claims["aud"])
				assert.Equal(t, "user_1", claims["sub"])
				assert.Equal(t, "shop", claims["client_id"])
				assert.Equal(t, "sess_1", claims[service.AccessTokenSessionClaim])
				if lasting {
					assert.Equal(t, "refresh_1", claims[service.AccessTokenGrantClaim], "the token stands on its grant")
				} else {
					assert.NotContains(t, claims, service.AccessTokenGrantClaim, "the token stands on its session and ends with it")
				}
				assert.Equal(t, "tkn_access", claims["jti"])

				require.Len(t, events, 1)
				assert.Equal(t, domain.EventTypeAuthTokenIssued, events[0].EventType)
				assert.Equal(t, new("tkn_access"), events[0].EntityID)
				var payload domain.AuthTokenIssuedPayload
				require.NoError(t, json.Unmarshal(events[0].Payload, &payload))
				assert.Equal(t, "shop", payload.ClientID)
				assert.Equal(t, "shop", events[0].ClientID)
			})
		}
	}
}

func cmpDuration(d, fallback time.Duration) time.Duration {
	if d != 0 {
		return d
	}
	return fallback
}

// Two requests present the current token at once. The one whose rotation
// finds the token already replaced reads the grant again, and is answered as
// a repeat: with the token the other request made current.
func TestRefreshService_RefreshLosesTheRotation(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	keys := servicemocks.NewMockKeyService(ctrl)
	signer, _ := refreshSigner(t)
	keys.EXPECT().GetProjectSigner(gomock.Any(), "proj_1", domain.SigningKeyPurposeToken, gomock.Any()).Return(signer, nil)
	keys.EXPECT().GetProjectCrypter(gomock.Any(), "proj_1", domain.EncryptionKeyPurposeToken).Return(testTokenCrypter, nil)
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		},
	)
	statementer.EXPECT().Statements().Return(stmts).AnyTimes()

	fixture := newRefreshFixture(time.Hour)
	won := *fixture.grant
	won.TokenID, won.PreviousTokenID, won.RotatedAt = "tkn_winner", "tkn_current", new(time.Now())
	gomock.InOrder(
		stmts.EXPECT().GetRefreshGrant(gomock.Any(), "proj_1", "refresh_1").Return(fixture.grant, nil),
		stmts.EXPECT().GetRefreshGrant(gomock.Any(), "proj_1", "refresh_1").Return(&won, nil),
	)
	stmts.EXPECT().GetSessionByID(gomock.Any(), "proj_1", "sess_1").Return(activeSession(new("user_1")), nil).Times(2)
	stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), service.UserQueryOptions{}).Return(&domain.User{ID: "user_1"}, nil).Times(2)
	gomock.InOrder(
		stmts.EXPECT().NewManagedID(string(domain.TokenPrefix)).Return("tkn_loser", nil),
		stmts.EXPECT().NewManagedID(string(domain.TokenPrefix)).Return("tkn_access", nil),
	)
	stmts.EXPECT().RotateRefreshGrant(gomock.Any(), "proj_1", "refresh_1", "tkn_current", "tkn_loser", gomock.Any(), gomock.Any()).
		Return(database.NewNoRowFoundError(nil))
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil)

	issued, err := service.NewRefreshService(service.NewPool(pool), keys).Refresh(t.Context(), service.RefreshInput{
		Token:    &fixture.current,
		ClientID: "shop",
		Defined:  []string{"user.read", "user.write"},
	})

	require.NoError(t, err)
	next, err := domain.OpenRefreshToken(issued.RefreshToken, testTokenCrypter)
	require.NoError(t, err)
	assert.Equal(t, "tkn_winner", next.TokenID, "both requests hold the grant's one current token")
}

// Without its keys a refresh stops before its transaction, so the grant is
// not touched.
func TestRefreshService_RefreshWithoutKeys(t *testing.T) {
	t.Parallel()
	fixture := newRefreshFixture(time.Hour)
	keyErr := domain.ErrInternal(errors.New("boom")).WithMessage("failed to load the key")

	t.Run("signer", func(t *testing.T) {
		t.Parallel()
		ctrl := gomock.NewController(t)
		keys := servicemocks.NewMockKeyService(ctrl)
		keys.EXPECT().GetProjectSigner(gomock.Any(), "proj_1", domain.SigningKeyPurposeToken, gomock.Any()).Return(nil, keyErr)
		_, err := service.NewRefreshService(service.NewPool(servicemocks.NewMockPool(ctrl)), keys).Refresh(t.Context(), service.RefreshInput{Token: &fixture.current, ClientID: "shop"})
		assert.Equal(t, keyErr, err)
	})
	t.Run("crypter", func(t *testing.T) {
		t.Parallel()
		ctrl := gomock.NewController(t)
		keys := servicemocks.NewMockKeyService(ctrl)
		signer, _ := refreshSigner(t)
		keys.EXPECT().GetProjectSigner(gomock.Any(), "proj_1", domain.SigningKeyPurposeToken, gomock.Any()).Return(signer, nil)
		keys.EXPECT().GetProjectCrypter(gomock.Any(), "proj_1", domain.EncryptionKeyPurposeToken).Return(nil, keyErr)
		_, err := service.NewRefreshService(service.NewPool(servicemocks.NewMockPool(ctrl)), keys).Refresh(t.Context(), service.RefreshInput{Token: &fixture.current, ClientID: "shop"})
		assert.Equal(t, keyErr, err)
	})
	t.Run("no token", func(t *testing.T) {
		t.Parallel()
		ctrl := gomock.NewController(t)
		_, err := service.NewRefreshService(service.NewPool(servicemocks.NewMockPool(ctrl)), servicemocks.NewMockKeyService(ctrl)).Refresh(t.Context(), service.RefreshInput{ClientID: "shop"})
		assert.ErrorIs(t, err, domain.ErrInternal(nil))
	})
}

// Open reads only what the project's token key sealed as a refresh token.
// Everything else is one refusal, and a key store that fails is a fault: a
// client must not drop a grant because the server could not read it.
func TestRefreshService_Open(t *testing.T) {
	t.Parallel()
	fixture := newRefreshFixture(time.Hour)
	sealed, err := fixture.current.Seal(testTokenCrypter)
	require.NoError(t, err)
	otherProject := fixture.current
	otherProject.ProjectID = "proj_2"
	sealedForOtherProject, err := otherProject.Seal(testTokenCrypter)
	require.NoError(t, err)
	// A session token is sealed with the same key and is no refresh token.
	sessionToken, err := (&domain.Token{ProjectID: "proj_1", TokenID: "tkn_1", UserID: "user_1", Type: domain.TokenTypeSessionToken, SessionID: new("sess_1")}).JWE(testTokenCrypter)
	require.NoError(t, err)
	otherKey, err := fixture.current.Seal(op.NewAES256GCMCrypto([32]byte{9}, testTokenKeyID))
	require.NoError(t, err)
	tokenKey := &domain.EncryptionKey{ID: testTokenKeyID, ProjectID: "proj_1", Purpose: domain.EncryptionKeyPurposeToken}
	boom := domain.ErrInternal(errors.New("boom"))

	tests := []struct {
		name   string
		sealed string
		// key is what the key store answers; nil never asks it.
		key        *domain.EncryptionKey
		keyErr     error
		crypterErr error
		// noCrypter never asks for the crypter.
		noCrypter bool
		wantErr   error
	}{
		{name: "opened", sealed: sealed, key: tokenKey},
		{name: "not_a_jwe", sealed: "the-refresh-token", wantErr: domain.ErrRefreshTokenInvalid()},
		{name: "empty", sealed: "", wantErr: domain.ErrRefreshTokenInvalid()},
		{name: "unknown_key", sealed: sealed, key: tokenKey, keyErr: domain.ErrEncryptionKeyNotFound(), noCrypter: true, wantErr: domain.ErrRefreshTokenInvalid()},
		{name: "key_store_unavailable", sealed: sealed, key: tokenKey, keyErr: domain.ErrUnavailable(), noCrypter: true, wantErr: domain.ErrUnavailable()},
		{name: "key_store_fails", sealed: sealed, key: tokenKey, keyErr: boom, noCrypter: true, wantErr: domain.ErrInternal(nil)},
		{
			name: "key_of_another_project", sealed: sealed,
			key:       &domain.EncryptionKey{ID: testTokenKeyID, ProjectID: "proj_2", Purpose: domain.EncryptionKeyPurposeToken},
			noCrypter: true, wantErr: domain.ErrRefreshTokenInvalid(),
		},
		{
			// A cookie or a secret the server sealed is no refresh token,
			// whatever it says.
			name: "key_of_another_purpose", sealed: sealed,
			key:       &domain.EncryptionKey{ID: testTokenKeyID, ProjectID: "proj_1", Purpose: domain.EncryptionKeyPurposeCookie},
			noCrypter: true, wantErr: domain.ErrRefreshTokenInvalid(),
		},
		{name: "crypter_fails", sealed: sealed, key: tokenKey, crypterErr: boom, wantErr: domain.ErrInternal(nil)},
		{name: "sealed_with_another_key", sealed: otherKey, key: tokenKey, wantErr: domain.ErrRefreshTokenInvalid()},
		{name: "session_token", sealed: sessionToken, key: tokenKey, wantErr: domain.ErrRefreshTokenInvalid()},
		{name: "says_another_project", sealed: sealedForOtherProject, key: tokenKey, wantErr: domain.ErrRefreshTokenInvalid()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			keys := servicemocks.NewMockKeyService(ctrl)
			if tt.key != nil {
				keys.EXPECT().GetEncryptionKey(gomock.Any(), testTokenKeyID, jose.A256GCM).Return(tt.key, tt.keyErr)
				if !tt.noCrypter {
					keys.EXPECT().GetCrypter(gomock.Any(), testTokenKeyID, jose.A256GCM).Return(testTokenCrypter, tt.crypterErr)
				}
			}

			token, err := service.NewRefreshService(service.NewPool(servicemocks.NewMockPool(ctrl)), keys).Open(t.Context(), "proj_1", tt.sealed)

			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, token)
				return
			}
			require.NoError(t, err)
			want := fixture.current
			want.Use = token.Use
			assert.Equal(t, &want, token)
		})
	}
}

// A code whose request was granted offline_access is redeemed for a refresh
// token too: a new grant for the request's client, user and session. It
// lasts, outliving that session, when a consent of the person for the client
// and API stands; otherwise it ends with the session (ADR 082, amendment of
// 2026-12-03). offline_access asks for the refresh token; the access token
// carries the API's scopes only.
func TestAuthRequestService_RedeemCodeStartsARefreshGrant(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// consentErr is what reading the consent returns: nil finds one.
		consentErr  error
		createErr   error
		wantLasting bool
		wantFault   bool
	}{
		{name: "consented_grant_lasts", wantLasting: true},
		// A first-party client, which the consent step skips, leaves no
		// consent: its grant is bound to the session.
		{name: "unconsented_grant_is_session_bound", consentErr: database.NewNoRowFoundError(nil)},
		{name: "consent_read_fails", consentErr: errors.New("boom"), wantFault: true},
		{name: "grant_is_not_stored", createErr: errors.New("boom"), wantFault: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			pool := servicemocks.NewMockPool(ctrl)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
			keys := servicemocks.NewMockKeyService(ctrl)
			signer, verifyKey := refreshSigner(t)
			keys.EXPECT().GetProjectSigner(gomock.Any(), "proj_1", domain.SigningKeyPurposeToken, gomock.Any()).Return(signer, nil)
			keys.EXPECT().GetProjectCrypter(gomock.Any(), "proj_1", domain.EncryptionKeyPurposeToken).Return(testTokenCrypter, nil)
			var callbackErr error
			pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
				func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
					callbackErr = fn(ctx, statementer)
					return callbackErr
				},
			)
			statementer.EXPECT().Statements().Return(stmts).AnyTimes()
			session := activeSession(new("user_1"))
			stmts.EXPECT().RedeemAuthRequestCode(gomock.Any(), "proj_1", domain.HashSecret(redeemCode)).Return(&domain.AuthRequest{
				ProjectID:     "proj_1",
				ID:            "authreq_1",
				ClientID:      "shop",
				RedirectURI:   "https://shop.example.com/callback",
				Scopes:        []string{"user.read", oidc.ScopeOfflineAccess},
				Resource:      "https://zitadel.example.com/api/v1/mcp",
				Issuer:        "https://zitadel.example.com/oauth",
				CodeHash:      domain.HashSecret(redeemCode),
				UserID:        "user_1",
				SessionID:     "sess_1",
				CodeExpiresAt: new(time.Now().Add(domain.AuthCodeTTL)),
			}, nil)
			stmts.EXPECT().GetSessionByID(gomock.Any(), "proj_1", "sess_1").Return(session, nil)
			stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), service.UserQueryOptions{}).Return(&domain.User{ID: "user_1"}, nil)
			stmts.EXPECT().GetConsent(gomock.Any(), "proj_1", "user_1", "shop", "https://zitadel.example.com/api/v1/mcp").
				Return(&domain.Consent{ID: "consent_1"}, tt.consentErr)
			stmts.EXPECT().NewManagedID(string(domain.TokenPrefix)).Return("tkn_access", nil)
			var stored *domain.RefreshGrant
			if tt.consentErr == nil || !tt.wantFault {
				stmts.EXPECT().NewManagedID(string(domain.TokenPrefix)).Return("tkn_refresh", nil)
				stmts.EXPECT().CreateRefreshGrant(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, grant *domain.RefreshGrant) error {
					grant.ID = "refresh_1"
					stored = grant
					return tt.createErr
				})
			}
			var events []*domain.Event
			if !tt.wantFault {
				stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
					events = append(events, ev)
					return nil
				}).Times(2)
			}

			issued, err := service.NewAuthRequestService(service.NewPool(pool), keys).RedeemCode(t.Context(), service.RedeemCodeInput{
				ProjectID:   "proj_1",
				ClientID:    "shop",
				Code:        redeemCode,
				RedirectURI: "https://shop.example.com/callback",
			})

			if tt.wantFault {
				assert.ErrorIs(t, err, domain.ErrInternal(nil))
				assert.Error(t, callbackErr, "the code stays redeemable")
				assert.Zero(t, issued)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, []string{"user.read", oidc.ScopeOfflineAccess}, issued.Scopes)
			require.NotNil(t, stored)
			if tt.wantLasting {
				assert.WithinDuration(t, time.Now().Add(domain.RefreshTokenTTL), stored.ExpiresAt, 5*time.Second,
					"an idle lifetime, though the session ends sooner: the grant outlives it")
				assert.True(t, stored.ExpiresAt.After(session.ExpiresAt))
			} else {
				assert.Equal(t, session.ExpiresAt, stored.ExpiresAt, "the grant ends with its session, which is sooner than the refresh token's lifetime")
			}
			stored.ExpiresAt = time.Time{}
			assert.Equal(t, &domain.RefreshGrant{
				ProjectID: "proj_1",
				ID:        "refresh_1",
				TokenID:   "tkn_refresh",
				ClientID:  "shop",
				UserID:    "user_1",
				SessionID: "sess_1",
				Lasting:   tt.wantLasting,
			}, stored)

			token, err := domain.OpenRefreshToken(issued.RefreshToken, testTokenCrypter)
			require.NoError(t, err)
			token.Use = ""
			assert.Equal(t, &domain.RefreshToken{
				ProjectID: "proj_1",
				GrantID:   "refresh_1",
				TokenID:   "tkn_refresh",
				ClientID:  "shop",
				UserID:    "user_1",
				SessionID: "sess_1",
				Issuer:    "https://zitadel.example.com/oauth",
				Resource:  "https://zitadel.example.com/api/v1/mcp",
				Scopes:    []string{"user.read", oidc.ScopeOfflineAccess},
			}, token)

			claims := accessTokenClaims(t, issued.AccessToken, verifyKey)
			assert.Equal(t, "user.read", claims["scope"], "offline_access is no scope of the API")
			assert.Equal(t, "sess_1", claims[service.AccessTokenSessionClaim])
			assert.NotContains(t, claims, service.AccessTokenGrantClaim, "the code's access token stands on the session that signed in")
			// One event for the grant, one for the access token.
			require.Len(t, events, 2)
			assert.Equal(t, domain.EventTypeAuthTokenIssued, events[0].EventType)
			assert.Equal(t, new("refresh_grant"), events[0].EntityType)
			assert.Equal(t, new("refresh_1"), events[0].EntityID)
			assert.Equal(t, new("user_1"), events[0].UserID)
			assert.Equal(t, new("sess_1"), events[0].SessionID)
			assert.Equal(t, new("user_1"), events[0].ActorID)
			assert.JSONEq(t, `{"client_id":"shop","scopes":["user.read","offline_access"]}`, string(events[0].Payload))
			assert.Equal(t, "shop", events[0].ClientID)
			assert.Equal(t, new("token"), events[1].EntityType)
			assert.Equal(t, new("tkn_access"), events[1].EntityID)
			assert.JSONEq(t, `{"client_id":"shop","scopes":["user.read"]}`, string(events[1].Payload))
			assert.Equal(t, "shop", events[1].ClientID)
		})
	}
}
