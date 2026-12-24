package service_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const assertionIssuer = "https://idp.example/org-1"

// idjagConnection is a stored Cross App Access connection.
func idjagConnection(id, issuer, domainName string, enabled bool) *domain.IDPConnection {
	document, err := json.Marshal(map[string]any{
		"id_jag": map[string]any{"issuer": issuer, "domains": []string{domainName}, "enabled": enabled},
	})
	if err != nil {
		panic(err)
	}
	return &domain.IDPConnection{ProjectID: "proj_1", ID: id, Document: document}
}

// requireSameError requires err to be want, and not another domain error that
// only wraps it, which [errors.Is] takes for it too.
func requireSameError(t *testing.T, want, err error) {
	t.Helper()
	require.ErrorIs(t, err, want)
	if wanted, ok := errors.AsType[domain.Error](want); ok {
		got, _ := errors.AsType[domain.Error](err)
		require.Equal(t, wanted.Code, got.Code)
	}
}

// An issuer is trusted only through exactly one connection that is turned
// on and names it whole.
func TestAssertionGrantService_Trusted(t *testing.T) {
	t.Parallel()
	signIn := &domain.IDPConnection{ProjectID: "proj_1", ID: "idp_signin", Document: []byte(`{"oidc":{"issuer":"` + assertionIssuer + `"}}`)}
	on := idjagConnection("idp_1", assertionIssuer, "example.com", true)
	other := idjagConnection("idp_2", "https://idp.example/org-2", "example.com", true)
	tests := []struct {
		name   string
		issuer string
		pages  [][]*domain.IDPConnection
		// listErr is what reading the last page fails with.
		listErr error
		want    string
		wantErr error
	}{
		{name: "one_connection_names_it", issuer: assertionIssuer, pages: [][]*domain.IDPConnection{{signIn, other, on}}, want: "idp_1"},
		{name: "on_a_later_page", issuer: assertionIssuer, pages: [][]*domain.IDPConnection{{other}, {on}}, want: "idp_1"},
		{
			name: "one_of_two_is_turned_off", issuer: assertionIssuer, want: "idp_1",
			pages: [][]*domain.IDPConnection{{idjagConnection("idp_0", assertionIssuer, "example.com", false), on}},
		},
		{name: "no_issuer", issuer: ""},
		{name: "no_connection", issuer: assertionIssuer, pages: [][]*domain.IDPConnection{{}}},
		{name: "only_a_sign_in_connection_names_it", issuer: assertionIssuer, pages: [][]*domain.IDPConnection{{signIn}}},
		{name: "another_issuer_of_the_host", issuer: assertionIssuer, pages: [][]*domain.IDPConnection{{other}}},
		{name: "with_a_trailing_slash", issuer: assertionIssuer + "/", pages: [][]*domain.IDPConnection{{on}}},
		{name: "turned_off", issuer: assertionIssuer, pages: [][]*domain.IDPConnection{{idjagConnection("idp_1", assertionIssuer, "example.com", false)}}},
		{
			// It leads to no one connection, on whichever pages they are.
			name: "two_connections_name_it", issuer: assertionIssuer,
			pages: [][]*domain.IDPConnection{{on}, {idjagConnection("idp_3", assertionIssuer, "other.example", true)}},
		},
		{
			name: "a_connection_cannot_be_read", issuer: assertionIssuer, wantErr: domain.ErrInternal(nil),
			pages: [][]*domain.IDPConnection{{on, {ProjectID: "proj_1", ID: "idp_4", Document: []byte("{")}}},
		},
		{name: "the_store_does_not_answer", issuer: assertionIssuer, pages: [][]*domain.IDPConnection{{on}, nil}, listErr: database.NewUnavailableError(nil), wantErr: domain.ErrUnavailable()},
		{name: "the_store_fails", issuer: assertionIssuer, pages: [][]*domain.IDPConnection{nil}, listErr: errors.New("boom"), wantErr: domain.ErrInternal(nil)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			pool := servicemocks.NewMockPool(ctrl)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			pool.EXPECT().Statements().Return(stmts).AnyTimes()
			var read []any
			for i, items := range tt.pages {
				page, err := &database.ListResult[*domain.IDPConnection]{Items: items}, error(nil)
				if i < len(tt.pages)-1 {
					page.NextCursor = []byte("more")
				} else {
					err = tt.listErr
				}
				read = append(read, stmts.EXPECT().ListIDPConnections(gomock.Any(), gomock.Any()).Return(page, err))
			}
			gomock.InOrder(read...)

			trusted, err := service.NewAssertionGrantService(service.NewPool(pool), servicemocks.NewMockKeyService(ctrl)).Trusted(t.Context(), "proj_1", tt.issuer)

			if tt.wantErr != nil {
				requireSameError(t, tt.wantErr, err)
				assert.Nil(t, trusted, "a fault trusts nobody")
				return
			}
			require.NoError(t, err)
			if tt.want == "" {
				assert.Nil(t, trusted)
				return
			}
			assert.Equal(t, &service.TrustedAssertionIssuer{
				Issuer:     assertionIssuer,
				Connection: &domain.IDJAGConnection{ID: tt.want, Issuer: assertionIssuer, Domains: []string{"example.com"}, Enabled: true},
			}, trusted)
		})
	}
}

// Grant uses the jti up first and alone, finds the person, and then issues
// the token under a delegation while it holds the connection, which it reads
// again. Whatever stops it after the jti leaves the assertion used and
// issues nothing.
func TestAssertionGrantService_Grant(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	type step uint8
	const (
		// Each step is reached after those before it.
		stepNone step = iota
		stepJTI
		stepUser
		stepSigner
		stepShare
		stepRead
		stepDelegation
		stepEvents
	)
	one := []*domain.User{{ID: "user_1"}}
	tests := []struct {
		name   string
		change func(in *service.AssertionGrantInput)
		// replayed is whether the jti was used before.
		replayed bool
		users    []*domain.User
		// current is the connection as it is when the grant holds it, the
		// one that was trusted when nil.
		current *domain.IDPConnection
		// failure is what the last step reached fails with.
		failure error
		reach   step
		wantErr error
	}{
		{name: "granted", users: one, reach: stepEvents},
		{
			name: "granted_to_a_key", users: one, reach: stepEvents,
			change: func(in *service.AssertionGrantInput) {
				in.Key = service.KeyBinding{Thumbprint: "key_1", RefreshToken: true}
			},
		},

		// An input the caller did not check whole is a fault of the server.
		{name: "no_project", change: func(in *service.AssertionGrantInput) { in.ProjectID = "" }, wantErr: domain.ErrInternal(nil)},
		{name: "no_issuer", change: func(in *service.AssertionGrantInput) { in.Issuer = "" }, wantErr: domain.ErrInternal(nil)},
		{name: "no_trusted_issuer", change: func(in *service.AssertionGrantInput) { in.Trusted = nil }, wantErr: domain.ErrInternal(nil)},
		{name: "no_connection", change: func(in *service.AssertionGrantInput) { in.Trusted.Connection = nil }, wantErr: domain.ErrInternal(nil)},
		{name: "no_jti", change: func(in *service.AssertionGrantInput) { in.JTI = "" }, wantErr: domain.ErrInternal(nil)},
		{name: "no_client", change: func(in *service.AssertionGrantInput) { in.ClientID = "" }, wantErr: domain.ErrInternal(nil)},
		{name: "no_resource", change: func(in *service.AssertionGrantInput) { in.Resource = "" }, wantErr: domain.ErrInternal(nil)},

		{name: "used_before", replayed: true, reach: stepJTI, wantErr: service.ErrAssertionReplayed},
		{name: "using_the_jti_fails", failure: boom, reach: stepJTI, wantErr: domain.ErrInternal(nil)},
		{name: "using_the_jti_is_not_answered", failure: database.NewUnavailableError(nil), reach: stepJTI, wantErr: domain.ErrUnavailable()},

		// The connection's domains decide before any user is read.
		{name: "no_email", change: func(in *service.AssertionGrantInput) { in.Email = "" }, reach: stepJTI, wantErr: domain.ErrUserNotFound()},
		{name: "email_at_another_domain", change: func(in *service.AssertionGrantInput) { in.Email = "ada@other.example" }, reach: stepJTI, wantErr: domain.ErrUserNotFound()},
		{name: "email_at_a_subdomain", change: func(in *service.AssertionGrantInput) { in.Email = "ada@sub.example.com" }, reach: stepJTI, wantErr: domain.ErrUserNotFound()},
		{name: "nobody_has_the_email", reach: stepUser, wantErr: domain.ErrUserNotFound()},
		{name: "two_users_have_the_email", users: []*domain.User{{ID: "user_1"}, {ID: "user_2"}}, reach: stepUser, wantErr: domain.ErrUserNotFound()},
		{name: "reading_the_user_fails", failure: boom, reach: stepUser, wantErr: domain.ErrInternal(nil)},
		{name: "no_signing_key", users: one, failure: domain.ErrUnavailable(), reach: stepSigner, wantErr: domain.ErrUnavailable()},

		// The connection changed between the check and the grant.
		{name: "connection_deleted", users: one, failure: database.NewNoRowFoundError(nil), reach: stepShare, wantErr: domain.ErrUserNotFound()},
		{name: "holding_the_connection_fails", users: one, failure: boom, reach: stepShare, wantErr: domain.ErrInternal(nil)},
		{name: "connection_without_a_revision", users: one, failure: database.NewNoRowFoundError(nil), reach: stepRead, wantErr: domain.ErrUserNotFound()},
		{name: "reading_the_connection_fails", users: one, failure: boom, reach: stepRead, wantErr: domain.ErrInternal(nil)},
		{name: "connection_turned_off", users: one, current: idjagConnection("idp_1", assertionIssuer, "example.com", false), reach: stepRead, wantErr: domain.ErrUserNotFound()},
		{name: "connection_trusts_another_issuer", users: one, current: idjagConnection("idp_1", "https://idp.example/org-2", "example.com", true), reach: stepRead, wantErr: domain.ErrUserNotFound()},
		{name: "connection_lost_the_domain", users: one, current: idjagConnection("idp_1", assertionIssuer, "other.example", true), reach: stepRead, wantErr: domain.ErrUserNotFound()},
		{name: "connection_only_signs_in_now", users: one, current: &domain.IDPConnection{ProjectID: "proj_1", ID: "idp_1", Document: []byte(`{"oidc":{}}`)}, reach: stepRead, wantErr: domain.ErrUserNotFound()},
		{name: "connection_cannot_be_read", users: one, current: &domain.IDPConnection{ProjectID: "proj_1", ID: "idp_1", Document: []byte("{")}, reach: stepRead, wantErr: domain.ErrInternal(nil)},

		{name: "creating_the_delegation_fails", users: one, failure: boom, reach: stepDelegation, wantErr: domain.ErrInternal(nil)},
		{name: "recording_the_events_fails", users: one, failure: boom, reach: stepEvents, wantErr: domain.ErrInternal(nil)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			pool := servicemocks.NewMockPool(ctrl)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			tx := servicemocks.NewMockAllStatements(ctrl)
			statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
			keys := servicemocks.NewMockKeyService(ctrl)
			signer, verifyKey := refreshSigner(t)
			pool.EXPECT().Statements().Return(stmts).AnyTimes()
			statementer.EXPECT().Statements().Return(tx).AnyTimes()

			input := service.AssertionGrantInput{
				ProjectID: "proj_1",
				Issuer:    "https://zitadel.example.com/oauth",
				Trusted: &service.TrustedAssertionIssuer{
					Issuer:     assertionIssuer,
					Connection: &domain.IDJAGConnection{ID: "idp_1", Issuer: assertionIssuer, Domains: []string{"example.com"}, Enabled: true},
				},
				Email:     "Ada@Example.com",
				JTI:       "jti-1",
				ExpiresAt: time.Now().Add(time.Minute),
				ClientID:  "https://claude.example/client.json",
				Resource:  "https://zitadel.example.com/api/v1/mcp",
				Scopes:    []string{"team.read", "user.read"},
			}
			if tt.change != nil {
				tt.change(&input)
			}
			// failure is that of the last step reached.
			failure := func(at step) error {
				if at == tt.reach {
					return tt.failure
				}
				return nil
			}

			if tt.reach >= stepJTI {
				sum := sha256.Sum256([]byte("jti-1"))
				stmts.EXPECT().UseAssertionJTI(gomock.Any(), "proj_1", assertionIssuer, hex.EncodeToString(sum[:]), input.ExpiresAt.Add(2*domain.AssertionClockSkew), gomock.Any()).
					Return(!tt.replayed && failure(stepJTI) == nil, failure(stepJTI))
			}
			if tt.reach >= stepUser {
				stmts.EXPECT().ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, _ *database.ListOptions[domain.UserField], options service.UserQueryOptions) (*database.ListResult[*domain.User], error) {
						assert.Equal(t, []domain.Attribute{{Key: "email", Value: input.Email}}, options.Attributes)
						assert.True(t, options.UniqueAttributesOnly, "an email that is not unique names nobody")
						return &database.ListResult[*domain.User]{Items: tt.users}, failure(stepUser)
					},
				)
			}
			if tt.reach >= stepSigner {
				keys.EXPECT().GetProjectSigner(gomock.Any(), "proj_1", domain.SigningKeyPurposeToken, gomock.Any()).Return(signer, failure(stepSigner))
			}
			var callbackErr error
			if tt.reach >= stepShare {
				pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
					func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
						callbackErr = fn(ctx, statementer)
						// As the dialects do, which join the rollback's error.
						return errors.Join(callbackErr)
					},
				)
				share := tx.EXPECT().ShareIDPConnection(gomock.Any(), "proj_1", "idp_1").Return(failure(stepShare))
				if tt.reach >= stepRead {
					current := tt.current
					if current == nil {
						current = idjagConnection("idp_1", assertionIssuer, "example.com", true)
					}
					// Read before it is held, a new revision could still
					// come between.
					tx.EXPECT().GetIDPConnection(gomock.Any(), gomock.Any()).Return(current, failure(stepRead)).After(share.Call)
				}
			}
			var delegation domain.Delegation
			if tt.reach >= stepDelegation {
				tx.EXPECT().CreateDelegation(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, created *domain.Delegation) error {
					created.ID = "delegation_1"
					delegation = *created
					return failure(stepDelegation)
				})
			}
			var events []*domain.Event
			if tt.reach >= stepEvents {
				tx.EXPECT().NewManagedID(string(domain.TokenPrefix)).Return("tkn_access", nil)
				tx.EXPECT().InsertEvents(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, inserted []*domain.Event) error {
					events = inserted
					return failure(stepEvents)
				})
			}

			issued, err := service.NewAssertionGrantService(service.NewPool(pool), keys).Grant(t.Context(), input)

			if tt.wantErr != nil {
				requireSameError(t, tt.wantErr, err)
				assert.Zero(t, issued, "nothing is issued")
				if tt.reach >= stepShare {
					assert.Error(t, callbackErr, "the delegation is rolled back")
				}
				return
			}
			require.NoError(t, err)
			assert.Equal(t, []string{"team.read", "user.read"}, issued.Scopes)
			assert.Equal(t, domain.AccessTokenTTL, issued.ExpiresIn)
			assert.True(t, issued.RefreshToken.IsZero(), "the client asks for another assertion instead")

			assert.WithinDuration(t, time.Now().Add(domain.AccessTokenTTL), delegation.ExpiresAt, 2*time.Second, "the delegation ends with its token")
			assert.Equal(t, domain.Delegation{
				ProjectID:       "proj_1",
				ID:              "delegation_1",
				Type:            domain.DelegationTypeIDJAG,
				UserID:          "user_1",
				ClientID:        "https://claude.example/client.json",
				IDPConnectionID: "idp_1",
				Grantor:         "user_1",
				Resource:        "https://zitadel.example.com/api/v1/mcp",
				Scopes:          []string{"team.read", "user.read"},
				Issuer:          assertionIssuer,
				ExpiresAt:       delegation.ExpiresAt,
			}, delegation)

			claims := accessTokenClaims(t, issued.AccessToken.Reveal(), verifyKey)
			assert.InDelta(t, float64(delegation.ExpiresAt.Unix()), claims["exp"], 1)
			delete(claims, "exp")
			delete(claims, "iat")
			want := map[string]any{
				"iss":                              "https://zitadel.example.com/oauth",
				"sub":                              "user_1",
				"aud":                              []any{"https://zitadel.example.com/api/v1/mcp"},
				"client_id":                        "https://claude.example/client.json",
				"scope":                            "team.read user.read",
				"jti":                              "tkn_access",
				service.AccessTokenDelegationClaim: "delegation_1",
			}
			if input.Key.Thumbprint != "" {
				want["cnf"] = map[string]any{"jkt": "key_1"}
			}
			assert.Equal(t, want, claims, "the token names its delegation, and no session")

			require.Len(t, events, 2)
			assert.Equal(t, domain.EventTypeAuthzDelegationCreated, events[0].EventType)
			assert.Equal(t, new("delegation_1"), events[0].EntityID)
			assert.Equal(t, domain.EventTypeAuthTokenIssued, events[1].EventType)
			assert.Equal(t, new("tkn_access"), events[1].EntityID)
			for _, event := range events {
				assert.Equal(t, new("user_1"), event.UserID)
				assert.Equal(t, "https://claude.example/client.json", event.ClientID)
			}
		})
	}
}
