package service_test

import (
	"context"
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

// Unlinking a provider account must leave the user a way to sign in, and only
// a method their schema enables counts as one (ADR 095 §3 for the tokens).
func TestUnlinkIdentityUserAction(t *testing.T) {
	t.Parallel()

	const (
		project = "proj_1"
		user    = "user_1"
		link    = "idplink_1"
		session = "sess_1"
	)
	ownLink := &domain.IDPIdentityLink{ID: link, ConnectionID: "conn_1"}
	links := func(ids ...string) *database.ListResult[*domain.IDPIdentityLink] {
		result := &database.ListResult[*domain.IDPIdentityLink]{}
		for _, id := range ids {
			result.Items = append(result.Items, &domain.IDPIdentityLink{ID: id})
		}
		return result
	}
	noRow := database.NewNoRowFoundError(errors.New("no rows"))
	// asking is the statement mock of a locked user whose session signed in ago.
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
		stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(nil, noRow).MaxTimes(1)
		return stmts
	}
	// found is asking with a recent sign-in, for a user who holds link.
	found := func(t *testing.T) *servicemocks.MockAllStatements {
		t.Helper()
		stmts := asking(t, time.Minute)
		stmts.EXPECT().GetIDPIdentityLink(gomock.Any(), gomock.Any()).Return(ownLink, nil)
		return stmts
	}
	unlinks := func(stmts *servicemocks.MockAllStatements) *[]*domain.Event {
		events := &[]*domain.Event{}
		stmts.EXPECT().DeleteIDPIdentityLink(gomock.Any(), project, user, link).Return(nil)
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
			*events = append(*events, ev)
			return nil
		})
		return events
	}
	run := func(stmts *servicemocks.MockAllStatements, password, passkey bool) error {
		return service.NewUnlinkIdentityUserAction(project, user, session, link, service.PinnedSignIn{Password: password, Passkey: passkey, SSOAll: true}).Apply(t.Context(), stmts)
	}

	t.Run("a sign-in outside the window is refused before the link is read", func(t *testing.T) {
		t.Parallel()
		stmts := asking(t, domain.PersonalAccessTokenSignInWindow+time.Minute)

		assert.ErrorIs(t, run(stmts, true, true), domain.ErrUserSignInRequired())
	})

	t.Run("a link the user does not have is not found", func(t *testing.T) {
		t.Parallel()
		stmts := asking(t, time.Minute)
		stmts.EXPECT().GetIDPIdentityLink(gomock.Any(), gomock.Any()).Return(nil, noRow)

		assert.ErrorIs(t, run(stmts, true, true), domain.ErrUserIdentityLinkNotFound())
	})

	t.Run("another linked account is a way in", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).Return(links(link, "idplink_2"), nil)
		events := unlinks(stmts)

		require.NoError(t, run(stmts, false, false))
		require.Len(t, *events, 1)
		event := (*events)[0]
		assert.Equal(t, domain.EventTypeIDPIdentityLinkDeleted, event.EventType)
		assert.Equal(t, project, event.ProjectID)
		require.NotNil(t, event.UserID)
		assert.Equal(t, user, *event.UserID)
		require.NotNil(t, event.EntityType)
		assert.Equal(t, "idp_identity_link", *event.EntityType)
		require.NotNil(t, event.EntityID)
		assert.Equal(t, link, *event.EntityID)
		assert.JSONEq(t, `{"connection_id":"conn_1","user_id":"user_1"}`, string(event.Payload))
	})

	t.Run("a password the schema enables is a way in", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).Return(links(link), nil)
		stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(&domain.UserPassword{}, nil)
		unlinks(stmts)

		require.NoError(t, run(stmts, true, false))
	})

	t.Run("a password the schema disables is not, and nothing is recorded", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).Return(links(link), nil)

		assert.ErrorIs(t, run(stmts, false, false), domain.ErrUserLastSignInMethod())
	})

	t.Run("a user with no password has none to fall back on", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).Return(links(link), nil)
		stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(nil, noRow)

		assert.ErrorIs(t, run(stmts, true, false), domain.ErrUserLastSignInMethod())
	})

	t.Run("a passkey the schema enables is a way in", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).Return(links(link), nil)
		stmts.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.UserPasskey]{Items: []*domain.UserPasskey{{ID: "pk_1"}}}, nil)
		unlinks(stmts)

		require.NoError(t, run(stmts, false, true))
	})

	t.Run("a passkey the schema disables is not", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).Return(links(link), nil)

		assert.ErrorIs(t, run(stmts, false, false), domain.ErrUserLastSignInMethod())
	})

	t.Run("a user with no passkey has none to fall back on", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).Return(links(link), nil)
		stmts.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.UserPasskey]{}, nil)

		assert.ErrorIs(t, run(stmts, false, true), domain.ErrUserLastSignInMethod())
	})

	t.Run("a linked account whose provider the schema does not enable is no way in, so its removal takes none away", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		unlinks(stmts)

		require.NoError(t, service.NewUnlinkIdentityUserAction(project, user, session, link, service.PinnedSignIn{}).Apply(t.Context(), stmts))
	})

	t.Run("only the links of a provider the schema enables are read, and one of them counts", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, opts *database.ListOptions[domain.IDPIdentityLinkField]) (*database.ListResult[*domain.IDPIdentityLink], error) {
			assert.True(t, opts.Filter.Restricts(database.Col(domain.IDPIdentityLinkFieldConnectionID)))
			return &database.ListResult[*domain.IDPIdentityLink]{Items: []*domain.IDPIdentityLink{{ID: "idplink_2", ConnectionID: "conn_2"}}}, nil
		})
		unlinks(stmts)

		require.NoError(t, service.NewUnlinkIdentityUserAction(project, user, session, link, service.PinnedSignIn{SSOConnectionIDs: []string{"conn_1", "conn_2"}}).Apply(t.Context(), stmts))
	})

	t.Run("a provider the schema enables with no account left is not a way in", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.IDPIdentityLink]{}, nil)

		assert.ErrorIs(t, service.NewUnlinkIdentityUserAction(project, user, session, link, service.PinnedSignIn{SSOConnectionIDs: []string{"conn_1", "conn_2"}}).Apply(t.Context(), stmts), domain.ErrUserLastSignInMethod())
	})

	t.Run("the platform project's person loses their personal access tokens", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).Return(links(link, "idplink_2"), nil)
		stmts.EXPECT().DeletePersonalAccessTokensByUserID(gomock.Any(), project, user, gomock.Any()).Return(int64(2), nil)
		events := &[]*domain.Event{}
		stmts.EXPECT().DeleteIDPIdentityLink(gomock.Any(), project, user, link).Return(nil)
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
			*events = append(*events, ev)
			return nil
		}).Times(2)

		action := service.NewUnlinkIdentityUserAction(project, user, session, link, service.PinnedSignIn{SSOAll: true})
		action.EndPersonalAccessTokensIn(project)
		require.NoError(t, action.Apply(t.Context(), stmts))
		require.Len(t, *events, 2)
		assert.Equal(t, domain.EventTypeAuthTokenRevoked, (*events)[0].EventType)
		assert.JSONEq(t, `{"reason":"identity_unlinked","type":"personal_access_token","count":2}`, string((*events)[0].Payload))
	})

	t.Run("a person of another project keeps none to lose", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).Return(links(link, "idplink_2"), nil)
		unlinks(stmts)

		action := service.NewUnlinkIdentityUserAction(project, user, session, link, service.PinnedSignIn{SSOAll: true})
		action.EndPersonalAccessTokensIn("proj_platform")
		require.NoError(t, action.Apply(t.Context(), stmts))
	})
}

// changePasswordFixture is a user service around one person who asks to change
// their own password from the session sess_own.
type changePasswordFixture struct {
	svc   service.UserService
	stmts *servicemocks.MockAllStatements
	self  domain.Self
	// steps is the order of the sign-in lock, the sign-in read and the password
	// write, as the change makes them.
	steps *[]string
}
