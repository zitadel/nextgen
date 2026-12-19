package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func TestDeletePasskeyUserAction(t *testing.T) {
	t.Parallel()

	const (
		project = "proj_1"
		user    = "user_1"
		session = "sess_1"
		passkey = "upk_1"
		attempt = "att_1"
	)
	noRow := database.NewNoRowFoundError(nil)
	held := func(ids ...string) *database.ListResult[*domain.UserPasskey] {
		result := &database.ListResult[*domain.UserPasskey]{}
		for _, id := range ids {
			result.Items = append(result.Items, &domain.UserPasskey{ID: id, CredentialID: domain.EncodePasskeyCredentialID([]byte(id))})
		}
		return result
	}
	locked := func(t *testing.T) *servicemocks.MockAllStatements {
		t.Helper()
		stmts := servicemocks.NewMockAllStatements(gomock.NewController(t))
		stmts.EXPECT().LockUserSignInMethods(gomock.Any(), project, user).Return(nil)
		return stmts
	}
	found := func(t *testing.T, ids ...string) *servicemocks.MockAllStatements {
		t.Helper()
		stmts := locked(t)
		stmts.EXPECT().GetUserPasskey(gomock.Any(), gomock.Any()).Return(held(passkey).Items[0], nil)
		if len(ids) > 0 {
			stmts.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).Return(held(ids...), nil)
		}
		return stmts
	}
	sessionRead := func(stmts *servicemocks.MockAllStatements, ago time.Duration) {
		owner := user
		stmts.EXPECT().GetSessionByID(gomock.Any(), project, session).Return(&domain.Session{
			ProjectID: project,
			ID:        session,
			UserID:    &owner,
			Factors:   []domain.AuthFactor{domain.SetAuthFactorPassword(time.Now().Add(-ago))},
		}, nil)
	}
	signedIn := func(stmts *servicemocks.MockAllStatements, ago time.Duration) {
		sessionRead(stmts, ago)
		stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(nil, noRow)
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
	self := func(attemptID string) *service.DeletePasskeyUserAction {
		return service.NewDeletePasskeyUserAction(project, user, session, passkey, attemptID)
	}

	t.Run("a sign-in outside the window is refused", func(t *testing.T) {
		t.Parallel()
		stmts := found(t, passkey, "upk_2")
		sessionRead(stmts, domain.PersonalAccessTokenSignInWindow+time.Minute)

		assert.ErrorIs(t, self("").Apply(t.Context(), stmts), domain.ErrUserSignInRequired())
	})

	t.Run("a passkey the user does not have is not found", func(t *testing.T) {
		t.Parallel()
		stmts := locked(t)
		signedIn(stmts, time.Minute)
		stmts.EXPECT().GetUserPasskey(gomock.Any(), gomock.Any()).Return(nil, noRow)

		assert.ErrorIs(t, self("").Apply(t.Context(), stmts), domain.ErrUserPasskeyNotFound())
	})

	t.Run("the only passkey stays", func(t *testing.T) {
		t.Parallel()
		stmts := found(t, passkey)

		assert.ErrorIs(t, self("").Apply(t.Context(), stmts), domain.ErrAuthAttemptUnmetAuthenticationRequirements())
	})

	t.Run("with a second passkey and a recent sign-in the removal is recorded", func(t *testing.T) {
		t.Parallel()
		stmts := found(t, passkey, "upk_2")
		signedIn(stmts, time.Minute)
		events := removes(stmts, 1)

		require.NoError(t, self("").Apply(t.Context(), stmts))
		require.Len(t, *events, 1)
		assert.Equal(t, domain.EventTypeAuthFactorPasskeyRemoved, (*events)[0].EventType)
		require.NotNil(t, (*events)[0].SessionID)
		assert.Equal(t, session, *(*events)[0].SessionID)
		assert.JSONEq(t, `{"user_id":"user_1","factor_id":"upk_1"}`, string((*events)[0].Payload))
	})

	t.Run("a named attempt that does not exist has no fallback to the sign-in", func(t *testing.T) {
		t.Parallel()
		stmts := found(t, passkey, "upk_2")
		sessionRead(stmts, time.Minute)
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), project, attempt).Return(nil, domain.ErrAuthAttemptNotFound())

		assert.ErrorIs(t, self(attempt).Apply(t.Context(), stmts), domain.ErrAuthAttemptUnmetAuthenticationRequirements())
	})

	t.Run("a named attempt that checks another passkey removes it without reading the sign-in", func(t *testing.T) {
		t.Parallel()
		stmts := found(t, passkey, "upk_2")
		sessionRead(stmts, domain.PersonalAccessTokenSignInWindow+time.Hour)
		factor := domain.SetAuthFactorPasskey(time.Now())
		factor.UserVerified = true
		factor.CredentialID = []byte("upk_2")
		sessionID := session
		stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), project, attempt).Return(&domain.AuthAttempt{
			ID:         attempt,
			ProjectID:  project,
			SessionID:  &sessionID,
			CreatedAt:  time.Now().Add(-time.Minute),
			TimeToLive: new(domain.AuthAttemptTTL),
			Checks:     []domain.AuthCheck{&domain.AuthFactorUser{UserID: user}, factor},
		}, nil)
		removes(stmts, 1)

		require.NoError(t, self(attempt).Apply(t.Context(), stmts))
	})

	for name, tc := range map[string]struct {
		user    string
		session string
		chain   string
	}{
		"an attempt of another user joins no chain":    {user: "user_2", session: session},
		"an attempt of another session joins no chain": {user: user, session: "sess_2"},
		"the caller's own attempt joins its chain":     {user: user, session: session, chain: "chain_1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stmts := found(t, passkey, "upk_2")
			sessionRead(stmts, time.Minute)
			factor := domain.SetAuthFactorPasskey(time.Now())
			stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), project, attempt).Return(&domain.AuthAttempt{
				ID:            attempt,
				ProjectID:     project,
				SessionID:     &tc.session,
				CorrelationID: "chain_1",
				CreatedAt:     time.Now().Add(-time.Minute),
				TimeToLive:    new(domain.AuthAttemptTTL),
				Checks:        []domain.AuthCheck{&domain.AuthFactorUser{UserID: tc.user}, factor},
			}, nil)
			ctx := audit.WithActorSlot(t.Context())

			assert.ErrorIs(t, self(attempt).Apply(ctx, stmts), domain.ErrAuthAttemptUnmetAuthenticationRequirements())
			assert.Equal(t, tc.chain, middleware.CorrelationFromContext(ctx).Chain())
		})
	}

	t.Run("an administrator removes the last passkey without a proof", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		events := removes(stmts, 1)

		require.NoError(t, service.NewAdminDeletePasskeyUserAction(project, user, passkey).Apply(t.Context(), stmts))
		require.Len(t, *events, 1)
		assert.Nil(t, (*events)[0].SessionID)
	})

	t.Run("an administrator's unknown passkey is not found", func(t *testing.T) {
		t.Parallel()
		stmts := locked(t)
		stmts.EXPECT().GetUserPasskey(gomock.Any(), gomock.Any()).Return(nil, noRow)

		assert.ErrorIs(t, service.NewAdminDeletePasskeyUserAction(project, user, passkey).Apply(t.Context(), stmts), domain.ErrUserPasskeyNotFound())
	})

	t.Run("a person of another project keeps their personal access tokens", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		events := removes(stmts, 1)

		removal := service.NewAdminDeletePasskeyUserAction(project, user, passkey)
		removal.EndPersonalAccessTokensIn("proj_2")
		require.NoError(t, removal.Apply(t.Context(), stmts))
		require.Len(t, *events, 1)
	})

	t.Run("the platform project's person loses their personal access tokens", func(t *testing.T) {
		t.Parallel()
		stmts := found(t)
		stmts.EXPECT().DeletePersonalAccessTokensByUserID(gomock.Any(), project, user, gomock.Any()).Return(int64(2), nil)
		events := removes(stmts, 2)

		removal := service.NewAdminDeletePasskeyUserAction(project, user, passkey)
		removal.EndPersonalAccessTokensIn(project)
		require.NoError(t, removal.Apply(t.Context(), stmts))
		require.Len(t, *events, 2)
		assert.JSONEq(t, `{"reason":"passkey_removed","type":"personal_access_token","count":2}`, string((*events)[0].Payload))
	})
}
