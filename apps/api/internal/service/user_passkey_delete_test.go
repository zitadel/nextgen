package service_test

import (
	"context"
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

// A person removes a passkey of theirs only with a recent sign-in, and never
// the only way they can sign in.
func TestDeletePasskeyUserAction(t *testing.T) {
	t.Parallel()

	const (
		project = "proj_1"
		user    = "user_1"
		session = "sess_1"
		passkey = "upk_1"
	)
	noRow := database.NewNoRowFoundError(nil)
	passkeys := func(ids ...string) *database.ListResult[*domain.UserPasskey] {
		result := &database.ListResult[*domain.UserPasskey]{}
		for _, id := range ids {
			result.Items = append(result.Items, &domain.UserPasskey{ID: id})
		}
		return result
	}
	// asking is the statement mock of a locked user whose session signed in
	// ago, and who has no password.
	asking := func(t *testing.T, ago time.Duration) *servicemocks.MockAllStatements {
		t.Helper()
		stmts := servicemocks.NewMockAllStatements(gomock.NewController(t))
		owner := user
		stmts.EXPECT().LockUserSignInMethods(gomock.Any(), project, user).Return(nil)
		stmts.EXPECT().GetSessionByID(gomock.Any(), project, session).Return(&domain.Session{
			ProjectID: project,
			ID:        session,
			UserID:    &owner,
			Factors:   []domain.AuthFactor{domain.SetAuthFactorPassword(time.Now().Add(-ago))},
		}, nil)
		return stmts
	}
	// found is asking with a recent sign-in, for the passkey the user holds.
	found := func(t *testing.T) *servicemocks.MockAllStatements {
		t.Helper()
		stmts := asking(t, time.Minute)
		stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(nil, noRow).AnyTimes()
		stmts.EXPECT().GetUserPasskey(gomock.Any(), gomock.Any()).Return(&domain.UserPasskey{ID: passkey}, nil)
		return stmts
	}
	removes := func(stmts *servicemocks.MockAllStatements, times int) *[]*domain.Event {
		events := &[]*domain.Event{}
		stmts.EXPECT().DeleteUserPasskey(gomock.Any(), gomock.Any()).Return(nil)
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
			*events = append(*events, ev)
			return nil
		}).Times(times)
		return events
	}
	noLinks := func(stmts *servicemocks.MockAllStatements) {
		stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.IDPIdentityLink]{}, nil)
	}
	// linksOf answers a link list from the links the list's filter admits, as the
	// store does, so a query that reads a provider the schema disables counts it.
	linksOf := func(links ...*domain.IDPIdentityLink) func(context.Context, *database.ListOptions[domain.IDPIdentityLinkField]) (*database.ListResult[*domain.IDPIdentityLink], error) {
		return func(_ context.Context, opts *database.ListOptions[domain.IDPIdentityLinkField]) (*database.ListResult[*domain.IDPIdentityLink], error) {
			result := &database.ListResult[*domain.IDPIdentityLink]{}
			for _, link := range links {
				if admitsLink(opts.Filter, link) {
					result.Items = append(result.Items, link)
				}
			}
			return result, nil
		}
	}
	action := func(passkeySignIn bool) *service.DeletePasskeyUserAction {
		return service.NewDeletePasskeyUserAction(project, user, session, passkey, service.PinnedSignIn{Password: true, Passkey: passkeySignIn, SSOAll: true}, false)
	}
	underMFA := func() *service.DeletePasskeyUserAction {
		return service.NewDeletePasskeyUserAction(project, user, session, passkey, service.PinnedSignIn{Password: true, Passkey: true, SSOAll: true}, true)
	}
	// withPassword is asking with a recent sign-in, for the passkey the user
	// holds, and a password.
	withPassword := func(t *testing.T) *servicemocks.MockAllStatements {
		t.Helper()
		stmts := asking(t, time.Minute)
		stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(&domain.UserPassword{ID: "upw_1"}, nil).AnyTimes()
		stmts.EXPECT().GetUserPasskey(gomock.Any(), gomock.Any()).Return(&domain.UserPasskey{ID: passkey}, nil)
		return stmts
	}

	t.Run("a sign-in outside the window is refused before anything is read", func(t *testing.T) {
		t.Parallel()
		stmts := asking(t, domain.PersonalAccessTokenSignInWindow+time.Minute)

		assert.ErrorIs(t, action(true).Apply(t.Context(), stmts), domain.ErrUserSignInRequired())
	})

	t.Run("a passkey the user does not have is not found", func(t *testing.T) {
		t.Parallel()
		stmts := asking(t, time.Minute)
		stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(nil, noRow)
		stmts.EXPECT().GetUserPasskey(gomock.Any(), gomock.Any()).Return(nil, noRow)

		assert.ErrorIs(t, action(true).Apply(t.Context(), stmts), domain.ErrUserPasskeyNotFound())
	})

	t.Run("the only way in stays", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		noLinks(stmts)
		stmts.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).Return(passkeys(passkey), nil)

		assert.ErrorIs(t, action(true).Apply(t.Context(), stmts), domain.ErrUserLastSignInMethod())
	})

	t.Run("another passkey is a way in, and the removal is recorded", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		noLinks(stmts)
		stmts.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).Return(passkeys(passkey, "upk_2"), nil)
		events := removes(stmts, 1)

		require.NoError(t, action(true).Apply(t.Context(), stmts))
		require.Len(t, *events, 1)
		assert.Equal(t, domain.EventTypeAuthFactorPasskeyRemoved, (*events)[0].EventType)
		require.NotNil(t, (*events)[0].SessionID)
		assert.Equal(t, session, *(*events)[0].SessionID)
		assert.JSONEq(t, `{"user_id":"user_1","factor_id":"upk_1"}`, string((*events)[0].Payload))
	})

	t.Run("under mfa_enabled the last passkey stays, even with a password", func(t *testing.T) {
		t.Parallel()
		stmts := withPassword(t)
		noLinks(stmts)
		stmts.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).Return(passkeys(passkey), nil)

		err := underMFA().Apply(t.Context(), stmts)
		require.ErrorIs(t, err, domain.ErrUserLastSignInMethod())
		var refused domain.Error
		require.ErrorAs(t, err, &refused)
		assert.Equal(t, domain.SignInRemovalDetails{Reason: domain.SignInRemovalMFAUnmet}, refused.Details)
	})

	t.Run("under mfa_enabled a linked account does not keep the last passkey", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).DoAndReturn(linksOf(&domain.IDPIdentityLink{ID: "idplink_1", ProjectID: project, UserID: user, ConnectionID: "conn_any"}))
		stmts.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).Return(passkeys(passkey), nil)

		assert.ErrorIs(t, underMFA().Apply(t.Context(), stmts), domain.ErrUserLastSignInMethod())
	})

	t.Run("under mfa_enabled a second passkey lets the first go", func(t *testing.T) {
		t.Parallel()
		stmts := withPassword(t)
		noLinks(stmts)
		stmts.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).Return(passkeys(passkey, "upk_2"), nil)
		removes(stmts, 1)

		require.NoError(t, underMFA().Apply(t.Context(), stmts))
	})

	t.Run("without mfa_enabled the last passkey goes when a password stays", func(t *testing.T) {
		t.Parallel()
		stmts := withPassword(t)
		noLinks(stmts)
		stmts.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).Return(passkeys(passkey), nil)
		removes(stmts, 1)

		require.NoError(t, action(true).Apply(t.Context(), stmts))
	})

	t.Run("a passkey the schema disables is no way in, so it goes", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		removes(stmts, 1)

		require.NoError(t, action(false).Apply(t.Context(), stmts))
	})

	t.Run("a linked account of a provider the schema does not enable is no way in, so the passkey stays", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		disabled := &domain.IDPIdentityLink{ID: "idplink_1", ProjectID: project, UserID: user, ConnectionID: "conn_disabled"}
		stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).DoAndReturn(linksOf(disabled))
		stmts.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).Return(passkeys(passkey), nil)
		removal := service.NewDeletePasskeyUserAction(project, user, session, passkey, service.PinnedSignIn{Passkey: true, SSOConnectionIDs: []string{"conn_enabled"}}, false)

		assert.ErrorIs(t, removal.Apply(t.Context(), stmts), domain.ErrUserLastSignInMethod())
	})

	t.Run("the platform project's person loses their personal access tokens", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		stmts.EXPECT().DeletePersonalAccessTokensByUserID(gomock.Any(), project, user, gomock.Any()).Return(int64(2), nil)
		events := removes(stmts, 2)

		removal := action(false)
		removal.EndPersonalAccessTokensIn(project)
		require.NoError(t, removal.Apply(t.Context(), stmts))
		require.Len(t, *events, 2)
		assert.JSONEq(t, `{"reason":"passkey_removed","type":"personal_access_token","count":2}`, string((*events)[0].Payload))
	})
}

// admitsLink reports whether a link matches a list filter, field by field.
func admitsLink(filter database.Filter[domain.IDPIdentityLinkField], link *domain.IDPIdentityLink) bool {
	switch f := filter.(type) {
	case nil:
		return true
	case database.AndFilter[domain.IDPIdentityLinkField]:
		for _, sub := range f.Filters {
			if !admitsLink(sub, link) {
				return false
			}
		}
		return true
	case database.OrFilter[domain.IDPIdentityLinkField]:
		for _, sub := range f.Filters {
			if admitsLink(sub, link) {
				return true
			}
		}
		return false
	case *database.CompareFilter[domain.IDPIdentityLinkField]:
		for _, term := range f.Terms {
			values := map[domain.IDPIdentityLinkField]any{
				domain.IDPIdentityLinkFieldID:           link.ID,
				domain.IDPIdentityLinkFieldProjectID:    link.ProjectID,
				domain.IDPIdentityLinkFieldUserID:       link.UserID,
				domain.IDPIdentityLinkFieldConnectionID: link.ConnectionID,
			}
			if values[term.Column.Field()] != term.Value {
				return false
			}
		}
		return true
	}
	return false
}
