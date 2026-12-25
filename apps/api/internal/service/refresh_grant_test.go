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
			CreatedAt:       time.Now().Add(-time.Hour),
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
		// stepUser reads that far; stepIssue issues.
		stepGrant step = iota
		stepEnd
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
		// Each fault is returned by the step of its name.
		grantErr, userErr, rotateErr, deleteErr, emitErr error
		reach                                            step
		// wantRotated is whether the grant gets a new current token.
		wantRotated bool
		wantScopes  []string
		// wantNextScopes is what the next token holds, when not what the
		// fixture's defined scopes leave.
		wantNextScopes []string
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
			// A grant given to a client that authenticated with a secret,
			// presented by one that did not: the client was declared public
			// since. The grant is kept for the holder of the secret.
			name:    "confidential_grant_without_a_secret",
			change:  func(_ *refreshFixture, in *service.RefreshInput) { in.Confidential = false },
			wantErr: domain.ErrRefreshTokenInvalid(),
		},
		{
			name: "public_grant_without_a_secret",
			change: func(f *refreshFixture, in *service.RefreshInput) {
				f.current.Public, in.Confidential = true, false
			},
			reach: stepIssue, wantRotated: true,
			wantScopes: []string{"user.read", "user.write", oidc.ScopeOfflineAccess}, wantAccessScope: "user.read user.write",
		},
		{
			name: "confidential_grant_with_key_but_without_secret",
			change: func(f *refreshFixture, in *service.RefreshInput) {
				f.grant.KeyThumbprint = "key_1"
				in.Confidential = false
				in.Key = service.KeyBinding{Thumbprint: "key_1", RefreshToken: true}
			},
			wantErr: domain.ErrRefreshTokenInvalid(),
		},
		{
			name: "public_bound_grant_without_key",
			change: func(f *refreshFixture, in *service.RefreshInput) {
				f.current.Public, in.Confidential = true, false
				f.grant.KeyThumbprint = "key_1"
			},
			wantErr: service.ErrRefreshTokenKeyNotProven,
		},
		{
			name: "public_bound_grant_with_key",
			change: func(f *refreshFixture, in *service.RefreshInput) {
				f.current.Public, in.Confidential = true, false
				f.grant.KeyThumbprint = "key_1"
				in.Key = service.KeyBinding{Thumbprint: "key_1", RefreshToken: true}
			},
			reach: stepIssue, wantRotated: true,
			wantScopes: []string{"user.read", "user.write", oidc.ScopeOfflineAccess}, wantAccessScope: "user.read user.write",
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
		// The grant outlives the session it was given in and is never read
		// for it; it ends with its user (ADR 082, amendment of 2026-12-03).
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
			// A token sealed before grants became role assignments keeps
			// that access under the new names, also when it asks for it.
			name: "scope_renamed",
			change: func(f *refreshFixture, in *service.RefreshInput) {
				f.current.Scopes = []string{"user.read", "grant.read", oidc.ScopeOfflineAccess}
				in.Defined = []string{"user.read", "role_assignment.read"}
				in.Requested = []string{"grant.read"}
			},
			reach: stepIssue, wantRotated: true,
			wantScopes:      []string{"role_assignment.read", oidc.ScopeOfflineAccess},
			wantNextScopes:  []string{"user.read", "role_assignment.read", oidc.ScopeOfflineAccess},
			wantAccessScope: "role_assignment.read",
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
		// A refresh that proves a key gets tokens of that key (RFC 9449 §5).
		{
			name: "bound_grant_with_its_key", reach: stepIssue, wantRotated: true,
			change: func(f *refreshFixture, in *service.RefreshInput) {
				f.grant.KeyThumbprint = "key_1"
				in.Key = service.KeyBinding{Thumbprint: "key_1", RefreshToken: true}
			},
			wantScopes: []string{"user.read", "user.write", oidc.ScopeOfflineAccess}, wantAccessScope: "user.read user.write",
		},
		{
			// A public client that starts to prove its key: from here on the
			// grant is bound too.
			name: "unbound_grant_with_a_key", reach: stepIssue, wantRotated: true,
			change: func(_ *refreshFixture, in *service.RefreshInput) {
				in.Key = service.KeyBinding{Thumbprint: "key_1", RefreshToken: true}
			},
			wantScopes: []string{"user.read", "user.write", oidc.ScopeOfflineAccess}, wantAccessScope: "user.read user.write",
		},
		{
			// A confidential client's access token is bound and its refresh
			// token is not.
			name: "confidential_client_with_a_key", reach: stepIssue, wantRotated: true,
			change: func(_ *refreshFixture, in *service.RefreshInput) {
				in.Key = service.KeyBinding{Thumbprint: "key_1"}
			},
			wantScopes: []string{"user.read", "user.write", oidc.ScopeOfflineAccess}, wantAccessScope: "user.read user.write",
		},
		// Without its key no token of a bound grant is of use to whoever copied
		// it, and none ends the grant: not the current one, not the one it
		// replaced a moment ago, which may be from before the grant was bound,
		// and not an older one.
		{
			name:   "bound_grant_without_a_key",
			change: func(f *refreshFixture, _ *service.RefreshInput) { f.grant.KeyThumbprint = "key_1" }, wantErr: service.ErrRefreshTokenKeyNotProven,
		},
		{
			name: "bound_grant_with_another_key",
			change: func(f *refreshFixture, in *service.RefreshInput) {
				f.grant.KeyThumbprint = "key_1"
				in.Key = service.KeyBinding{Thumbprint: "key_2", RefreshToken: true}
			},
			wantErr: service.ErrRefreshTokenKeyNotProven,
		},
		{
			name: "replaced_token_of_a_bound_grant_without_a_key", present: "tkn_previous", rotatedAgo: 20 * time.Second,
			change: func(f *refreshFixture, _ *service.RefreshInput) { f.grant.KeyThumbprint = "key_1" }, wantErr: service.ErrRefreshTokenKeyNotProven,
		},
		{
			name: "older_token_of_a_bound_grant_without_a_key", present: "tkn_older",
			change: func(f *refreshFixture, _ *service.RefreshInput) { f.grant.KeyThumbprint = "key_1" }, wantErr: service.ErrRefreshTokenKeyNotProven,
		},
		{
			name: "older_token_of_a_bound_grant_with_its_key", present: "tkn_older",
			change: func(f *refreshFixture, in *service.RefreshInput) {
				f.grant.KeyThumbprint = "key_1"
				in.Key = service.KeyBinding{Thumbprint: "key_1", RefreshToken: true}
			},
			reach: stepEnd, wantErr: domain.ErrRefreshTokenInvalid(),
		},
		{name: "grant_read_fails", grantErr: boom, wantErr: domain.ErrInternal(nil), wantRollback: true},
		{name: "grant_read_unavailable", grantErr: database.NewUnavailableError(nil), wantErr: domain.ErrUnavailable(), wantRollback: true},
		{name: "user_read_fails", userErr: boom, reach: stepUser, wantErr: domain.ErrInternal(nil), wantRollback: true},
		{name: "rotation_fails", rotateErr: boom, reach: stepIssue, wantRotated: true, wantErr: domain.ErrInternal(nil), wantRollback: true},
		{name: "ending_fails", present: "tkn_older", deleteErr: boom, reach: stepEnd, wantErr: domain.ErrInternal(nil), wantRollback: true},
		{name: "ending_event_fails", present: "tkn_older", emitErr: boom, reach: stepEnd, wantErr: domain.ErrInternal(nil), wantRollback: true},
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

			fixture := newRefreshFixture(cmpDuration(tt.rotatedAgo, time.Hour))
			input := service.RefreshInput{ClientID: "shop", Confidential: true, Defined: defined}
			if tt.change != nil {
				tt.change(&fixture, &input)
			}
			presented := fixture.current
			if tt.present != "" {
				presented.TokenID = tt.present
			}
			input.Token = &presented
			ended := tt.reach == stepEnd ||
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
			if tt.reach >= stepUser {
				if _, inactive := errors.AsType[*database.NoRowFoundError](tt.userErr); inactive {
					stmts.EXPECT().UserActive(gomock.Any(), "proj_1", "user_1").Return(false, nil)
				} else {
					stmts.EXPECT().UserActive(gomock.Any(), "proj_1", "user_1").Return(tt.userErr == nil, tt.userErr)
				}
			}
			var events []*domain.Event
			insertEvent := func() {
				stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
					events = append(events, ev)
					return tt.emitErr
				})
			}
			if ended {
				stmts.EXPECT().DeleteRefreshGrant(gomock.Any(), "proj_1", "refresh_1").Return(tt.deleteErr == nil, tt.deleteErr)
				if tt.deleteErr == nil {
					insertEvent()
				}
			}
			var rotatedTo time.Time
			// The key the grant is bound to from here on.
			wantKey := ""
			if input.Key.RefreshToken {
				wantKey = input.Key.Thumbprint
			}
			if tt.reach == stepIssue {
				ids := []string{"tkn_access"}
				if tt.wantRotated {
					ids = []string{"tkn_next", "tkn_access"}
					stmts.EXPECT().RotateRefreshGrant(gomock.Any(), "proj_1", "refresh_1", "tkn_current", "tkn_next", wantKey, gomock.Any(), gomock.Any()).DoAndReturn(
						func(_ context.Context, _, _, _, _, _ string, _, expiresAt time.Time) error {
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

			next, err := domain.OpenRefreshToken(issued.RefreshToken.Reveal(), testTokenCrypter)
			require.NoError(t, err)
			want := fixture.current
			want.Use = next.Use
			want.TokenID = "tkn_current"
			if tt.wantRotated {
				want.TokenID = "tkn_next"
				assert.WithinDuration(t, time.Now().Add(domain.RefreshGrantIdleTTL), rotatedTo, time.Second, "each rotation renews the idle window, whatever the session")
			}
			want.Scopes = []string{"user.read", "user.write", oidc.ScopeOfflineAccess}
			if len(input.Defined) == 1 {
				want.Scopes = []string{"user.read", oidc.ScopeOfflineAccess}
			}
			if tt.wantNextScopes != nil {
				want.Scopes = tt.wantNextScopes
			}
			assert.Equal(t, &want, next, "the next token keeps what the grant is for")

			claims := accessTokenClaims(t, issued.AccessToken.Reveal(), verifyKey)
			assert.Equal(t, tt.wantAccessScope, claims["scope"], "offline_access is no scope of the API")
			assert.Equal(t, "https://zitadel.example.com/oauth", claims["iss"])
			assert.Equal(t, []any{"https://zitadel.example.com/api/v1/mcp"}, claims["aud"])
			assert.Equal(t, "user_1", claims["sub"])
			assert.Equal(t, "shop", claims["client_id"])
			assert.Equal(t, "sess_1", claims[service.AccessTokenSessionClaim])
			assert.Equal(t, "refresh_1", claims[service.AccessTokenGrantClaim], "the token is checked against its grant, not its session")
			assert.Equal(t, "tkn_access", claims["jti"])
			if input.Key.Thumbprint != "" {
				assert.Equal(t, map[string]any{"jkt": input.Key.Thumbprint}, claims["cnf"])
			} else {
				assert.NotContains(t, claims, "cnf")
			}
			assert.InDelta(t, float64(time.Now().Add(domain.AccessTokenTTL).Unix()), claims["exp"], 2, "a token from a grant is not cut short by its session")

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

// A client revokes one of its grant's tokens (RFC 7009): any token of the
// grant ends it, current or replaced, and the event says the client asked.
// A token that is not the grant's ends nothing and is no error.
func TestRefreshService_Revoke(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	tests := []struct {
		name                         string
		change                       func(f *refreshFixture)
		grantErr, deleteErr, emitErr error
		wantEnded                    bool
		wantErr                      error
	}{
		{name: "current_token", wantEnded: true},
		{name: "replaced_token", change: func(f *refreshFixture) { f.current.TokenID = "tkn_older" }, wantEnded: true},
		{name: "expired_grant", change: func(f *refreshFixture) { f.grant.ExpiresAt = time.Now().Add(-time.Hour) }, wantEnded: true},
		{name: "grant_gone", grantErr: database.NewNoRowFoundError(nil)},
		{name: "token_of_another_client", change: func(f *refreshFixture) { f.current.ClientID = "other" }},
		{name: "token_of_another_user", change: func(f *refreshFixture) { f.current.UserID = "user_2" }},
		{name: "token_of_another_session", change: func(f *refreshFixture) { f.current.SessionID = "sess_2" }},
		{name: "grant_read_unavailable", grantErr: database.NewUnavailableError(nil), wantErr: domain.ErrUnavailable()},
		{name: "grant_read_fails", grantErr: boom, wantErr: domain.ErrInternal(nil)},
		{name: "delete_fails", deleteErr: boom, wantEnded: true, wantErr: domain.ErrInternal(nil)},
		{name: "event_fails", emitErr: boom, wantEnded: true, wantErr: domain.ErrInternal(nil)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			pool := servicemocks.NewMockPool(ctrl)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
			fixture := newRefreshFixture(time.Hour)
			if tt.change != nil {
				tt.change(&fixture)
			}
			pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
				func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
					return fn(ctx, statementer)
				},
			)
			statementer.EXPECT().Statements().Return(stmts).AnyTimes()
			stmts.EXPECT().GetRefreshGrant(gomock.Any(), "proj_1", "refresh_1").Return(fixture.grant, tt.grantErr)
			var events []*domain.Event
			if tt.wantEnded {
				stmts.EXPECT().DeleteRefreshGrant(gomock.Any(), "proj_1", "refresh_1").Return(tt.deleteErr == nil, tt.deleteErr)
				if tt.deleteErr == nil {
					stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
						events = append(events, ev)
						return tt.emitErr
					})
				}
			}

			err := service.NewRefreshService(service.NewPool(pool), servicemocks.NewMockKeyService(ctrl)).Revoke(t.Context(), &fixture.current, domain.AuthTokenRevokedReasonClientRevoked)

			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			if !tt.wantEnded {
				assert.Empty(t, events)
				return
			}
			require.Len(t, events, 1)
			assert.Equal(t, domain.EventTypeAuthTokenRevoked, events[0].EventType)
			assert.Equal(t, new("refresh_grant"), events[0].EntityType)
			assert.Equal(t, new("refresh_1"), events[0].EntityID)
			assert.Equal(t, new("user_1"), events[0].UserID)
			assert.Equal(t, "shop", events[0].ClientID)
			var payload domain.AuthTokenRevokedPayload
			require.NoError(t, json.Unmarshal(events[0].Payload, &payload))
			assert.Equal(t, domain.AuthTokenRevokedPayload{Reason: domain.AuthTokenRevokedReasonClientRevoked}, payload)
		})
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
	stmts.EXPECT().UserActive(gomock.Any(), "proj_1", "user_1").Return(true, nil).Times(2)
	gomock.InOrder(
		stmts.EXPECT().NewManagedID(string(domain.TokenPrefix)).Return("tkn_loser", nil),
		stmts.EXPECT().NewManagedID(string(domain.TokenPrefix)).Return("tkn_access", nil),
	)
	stmts.EXPECT().RotateRefreshGrant(gomock.Any(), "proj_1", "refresh_1", "tkn_current", "tkn_loser", "", gomock.Any(), gomock.Any()).
		Return(database.NewNoRowFoundError(nil))
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil)

	issued, err := service.NewRefreshService(service.NewPool(pool), keys).Refresh(t.Context(), service.RefreshInput{
		Token:        &fixture.current,
		ClientID:     "shop",
		Confidential: true,
		Defined:      []string{"user.read", "user.write"},
	})

	require.NoError(t, err)
	next, err := domain.OpenRefreshToken(issued.RefreshToken.Reveal(), testTokenCrypter)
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
// token too: a new grant for the request's client, user and session, which
// ends with that session. offline_access asks for the refresh token; the
// access token carries the API's scopes only.
func TestAuthRequestService_RedeemCodeStartsARefreshGrant(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		key  service.KeyBinding
		// wantRefreshKey is the key the grant is bound to.
		wantRefreshKey string
		createErr      error
		// public redeems the code as a client without a secret, whose grant
		// then refreshes without one.
		public bool
	}{
		{name: "granted"},
		{name: "granted_to_a_public_client", public: true},
		{name: "granted_to_a_public_client's_key", public: true, key: service.KeyBinding{Thumbprint: "key_1", RefreshToken: true}, wantRefreshKey: "key_1"},
		{name: "granted_to_a_confidential_client's_key", key: service.KeyBinding{Thumbprint: "key_1"}},
		{name: "grant_is_not_stored", createErr: errors.New("boom")},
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
			stmts.EXPECT().RedeemAuthRequestCode(gomock.Any(), "proj_1", domain.HashOf(redeemCode)).Return(&domain.AuthRequest{
				ProjectID:     "proj_1",
				ID:            "authreq_1",
				ClientID:      "shop",
				RedirectURI:   "https://shop.example.com/callback",
				Scopes:        []string{"user.read", oidc.ScopeOfflineAccess},
				Resource:      "https://zitadel.example.com/api/v1/mcp",
				Issuer:        "https://zitadel.example.com/oauth",
				CodeHash:      domain.HashOf(redeemCode),
				UserID:        "user_1",
				SessionID:     "sess_1",
				CodeExpiresAt: new(time.Now().Add(domain.AuthCodeTTL)),
			}, nil)
			stmts.EXPECT().GetSessionByID(gomock.Any(), "proj_1", "sess_1").Return(session, nil)
			stmts.EXPECT().UserActive(gomock.Any(), "proj_1", "user_1").Return(true, nil)
			// The grant starts first, so the access token can name it.
			gomock.InOrder(
				stmts.EXPECT().NewManagedID(string(domain.TokenPrefix)).Return("tkn_refresh", nil),
				stmts.EXPECT().NewManagedID(string(domain.TokenPrefix)).Return("tkn_access", nil).MaxTimes(1),
			)
			var stored *domain.RefreshGrant
			stmts.EXPECT().CreateRefreshGrant(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, grant *domain.RefreshGrant) error {
				grant.ID = "refresh_1"
				stored = grant
				return tt.createErr
			})
			var events []*domain.Event
			if tt.createErr == nil {
				stmts.EXPECT().InsertEvents(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, evs []*domain.Event) error {
					events = append(events, evs...)
					return nil
				}).Times(1)
			}

			issued, err := service.NewAuthRequestService(service.NewPool(pool), keys).RedeemCode(t.Context(), service.RedeemCodeInput{
				ProjectID:    "proj_1",
				ClientID:     "shop",
				Code:         redeemCode,
				RedirectURI:  "https://shop.example.com/callback",
				Confidential: !tt.public,
				Key:          tt.key,
			})

			if tt.createErr != nil {
				assert.ErrorIs(t, err, domain.ErrInternal(nil))
				assert.Error(t, callbackErr, "the code stays redeemable")
				assert.Zero(t, issued)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, []string{"user.read", oidc.ScopeOfflineAccess}, issued.Scopes)
			assert.WithinDuration(t, time.Now().Add(domain.RefreshGrantIdleTTL), stored.ExpiresAt, time.Second, "the grant lasts its idle window, not its session")
			stored.ExpiresAt = time.Time{}
			assert.Equal(t, &domain.RefreshGrant{
				ProjectID: "proj_1",
				ID:        "refresh_1",
				TokenID:   "tkn_refresh",
				ClientID:  "shop",
				UserID:    "user_1",
				SessionID: "sess_1",

				KeyThumbprint: tt.wantRefreshKey,
			}, stored)

			token, err := domain.OpenRefreshToken(issued.RefreshToken.Reveal(), testTokenCrypter)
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
				Public:    tt.public,
			}, token)

			claims := accessTokenClaims(t, issued.AccessToken.Reveal(), verifyKey)
			assert.Equal(t, "user.read", claims["scope"], "offline_access is no scope of the API")
			assert.Equal(t, "refresh_1", claims[service.AccessTokenGrantClaim], "the first access token belongs to the grant too")
			if tt.key.Thumbprint != "" {
				assert.Equal(t, map[string]any{"jkt": "key_1"}, claims["cnf"], "the access token is bound for either client")
			} else {
				assert.NotContains(t, claims, "cnf")
			}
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
