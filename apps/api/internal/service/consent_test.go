package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func newConsentService(t *testing.T) (service.ConsentService, *servicemocks.MockAllStatements) {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	statementer.EXPECT().Statements().Return(stmts).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		}).AnyTimes()
	return service.NewConsentService(service.NewPool(pool)), stmts
}

// The person's consents are paged by the ID of the last one of a page.
func TestConsentService_ListMinePages(t *testing.T) {
	t.Parallel()
	svc, stmts := newConsentService(t)
	stored := []*domain.Consent{{ID: "consent_c"}, {ID: "consent_b"}, {ID: "consent_a"}}
	stmts.EXPECT().ListUserConsents(gomock.Any(), "proj_1", "user_1").Return(stored, nil).Times(3)
	stmts.EXPECT().ListStoredClients(gomock.Any(), "proj_1", gomock.Any()).Return(nil, nil).AnyTimes()

	first, next, err := svc.ListMine(t.Context(), service.ListMyConsentsInput{ProjectID: "proj_1", UserID: "user_1", Limit: 2})
	require.NoError(t, err)
	assert.Equal(t, stored[:2], first)
	require.NotEmpty(t, next)

	rest, last, err := svc.ListMine(t.Context(), service.ListMyConsentsInput{ProjectID: "proj_1", UserID: "user_1", Limit: 2, PageToken: next})
	require.NoError(t, err)
	assert.Equal(t, stored[2:], rest)
	assert.Empty(t, last)

	_, _, err = svc.ListMine(t.Context(), service.ListMyConsentsInput{ProjectID: "proj_1", UserID: "user_1", PageToken: "not-a-consent"})
	assert.ErrorIs(t, err, domain.ErrRequestInvalid())
}

func TestConsentService_RevokeMineOfAConsentThePersonDoesNotHave(t *testing.T) {
	t.Parallel()
	svc, stmts := newConsentService(t)
	stmts.EXPECT().RevokeConsent(gomock.Any(), "proj_1", "user_1", "consent_other").Return(nil, database.NewNoRowFoundError(nil))

	err := svc.RevokeMine(t.Context(), service.RevokeMyConsentInput{ProjectID: "proj_1", UserID: "user_1", ConsentID: "consent_other"})
	assert.ErrorIs(t, err, domain.ErrConsentNotFound())
}

// Disconnecting one app ends its consent and grants, and records it as
// auth.token.revoked naming the app, with its own reason.
func TestConsentService_RevokeMineRecordsTheDisconnectedApp(t *testing.T) {
	t.Parallel()
	svc, stmts := newConsentService(t)
	stmts.EXPECT().RevokeConsent(gomock.Any(), "proj_1", "user_1", "consent_1").Return(&domain.Consent{ID: "consent_1", ClientID: "client_1"}, nil)
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, event *domain.Event) error {
		assert.Equal(t, domain.EventTypeAuthTokenRevoked, event.EventType)
		assert.Equal(t, "proj_1", event.ProjectID)
		assert.Equal(t, "client_1", event.ClientID)
		assert.Equal(t, "user_1", *event.UserID)
		assert.Equal(t, "refresh_grant", *event.EntityType)
		assert.Nil(t, event.EntityID)
		assert.JSONEq(t, `{"reason":"app_disconnected"}`, string(event.Payload))
		return nil
	})

	require.NoError(t, svc.RevokeMine(t.Context(), service.RevokeMyConsentInput{ProjectID: "proj_1", UserID: "user_1", ConsentID: "consent_1"}))
}

// A revoke whose event cannot be written fails, and the transaction takes
// the revoke back with it.
func TestConsentService_RevokeMineFailsWithItsEvent(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ failure, want error }{
		{failure: errors.New("connection reset"), want: domain.ErrInternal(nil)},
		{failure: domain.ErrUnavailable(), want: domain.ErrUnavailable()},
	} {
		svc, stmts := newConsentService(t)
		stmts.EXPECT().RevokeConsent(gomock.Any(), "proj_1", "user_1", "consent_1").Return(&domain.Consent{ID: "consent_1", ClientID: "client_1"}, nil)
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(tt.failure)

		err := svc.RevokeMine(t.Context(), service.RevokeMyConsentInput{ProjectID: "proj_1", UserID: "user_1", ConsentID: "consent_1"})
		assert.ErrorIs(t, err, tt.want)
	}
}

// Revoking all ends the person's grants whichever client holds them, and
// writes one auth.token.revoked that counts them, so disconnecting every app
// leaves a trail. Ending none writes nothing, and a failure is no success.
func TestConsentService_RevokeAllMine(t *testing.T) {
	t.Parallel()
	newService := func(t *testing.T) (service.ConsentService, *servicemocks.MockAllStatements) {
		ctrl := gomock.NewController(t)
		pool := servicemocks.NewMockPool(ctrl)
		stmts := servicemocks.NewMockAllStatements(ctrl)
		statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
		pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
			func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
				return fn(ctx, statementer)
			},
		)
		statementer.EXPECT().Statements().Return(stmts).AnyTimes()
		return service.NewConsentService(service.NewPool(pool)), stmts
	}
	input := service.RevokeAllMyConsentsInput{ProjectID: "proj_1", UserID: "user_1"}

	t.Run("ends_and_records", func(t *testing.T) {
		t.Parallel()
		svc, stmts := newService(t)
		stmts.EXPECT().EndUserGrants(gomock.Any(), "proj_1", "user_1").Return(int64(3), nil)
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, event *domain.Event) error {
			assert.Equal(t, domain.EventTypeAuthTokenRevoked, event.EventType)
			assert.JSONEq(t, `{"reason":"apps_disconnected","count":3}`, string(event.Payload))
			return nil
		})
		require.NoError(t, svc.RevokeAllMine(t.Context(), input))
	})
	t.Run("nothing_to_end", func(t *testing.T) {
		t.Parallel()
		svc, stmts := newService(t)
		stmts.EXPECT().EndUserGrants(gomock.Any(), "proj_1", "user_1").Return(int64(0), nil)
		require.NoError(t, svc.RevokeAllMine(t.Context(), input))
	})
	t.Run("fails", func(t *testing.T) {
		t.Parallel()
		svc, stmts := newService(t)
		stmts.EXPECT().EndUserGrants(gomock.Any(), "proj_1", "user_1").Return(int64(0), errors.New("connection reset"))
		assert.ErrorIs(t, svc.RevokeAllMine(t.Context(), input), domain.ErrInternal(nil))
	})
}

// An administrator ending a person's grants is recorded with its own
// reason, also when no grant ended: it acts on someone else's account and
// may still have deleted consents and unredeemed codes.
func TestConsentService_RevokeAllOfUser(t *testing.T) {
	t.Parallel()
	newService := func(t *testing.T) (service.ConsentService, *servicemocks.MockAllStatements) {
		ctrl := gomock.NewController(t)
		pool := servicemocks.NewMockPool(ctrl)
		stmts := servicemocks.NewMockAllStatements(ctrl)
		statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
		pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
			func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
				return fn(ctx, statementer)
			},
		)
		statementer.EXPECT().Statements().Return(stmts).AnyTimes()
		return service.NewConsentService(service.NewPool(pool)), stmts
	}
	input := service.RevokeAllUserConsentsInput{ProjectID: "proj_1", UserID: "user_1"}

	for _, tc := range []struct {
		name  string
		ended int64
		want  string
	}{
		{name: "ends_and_records", ended: 3, want: `{"reason":"admin_revoked","count":3}`},
		{name: "nothing_ended_is_recorded_too", ended: 0, want: `{"reason":"admin_revoked"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc, stmts := newService(t)
			stmts.EXPECT().EndUserGrants(gomock.Any(), "proj_1", "user_1").Return(tc.ended, nil)
			stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, event *domain.Event) error {
				assert.Equal(t, domain.EventTypeAuthTokenRevoked, event.EventType)
				require.NotNil(t, event.UserID)
				assert.Equal(t, "user_1", *event.UserID)
				assert.JSONEq(t, tc.want, string(event.Payload))
				return nil
			})
			require.NoError(t, svc.RevokeAllOfUser(t.Context(), input))
		})
	}
}

// A client the request's release pins names from that release's application
// revision; a client it does not pin keeps the newest revision's name.
func TestConsentService_ListMineNamesTheClientsFromThePinnedRevision(t *testing.T) {
	t.Parallel()

	svc, stmts := newConsentService(t)
	ctx := service.WithRuntimeResolution(t.Context(), &service.RuntimeResolution{
		Release: &domain.Release{ID: "rel_1", ProjectID: "proj_1", Pointers: []domain.ReleasePointer{{
			Kind:       domain.ReleasePointerKindApplication,
			Handle:     "shop",
			RevisionID: "app_rev_old",
		}}},
	})
	stmts.EXPECT().ListUserConsents(gomock.Any(), "proj_1", "user_1").Return([]*domain.Consent{
		{ID: "consent_a", ClientID: "client_a"},
		{ID: "consent_b", ClientID: "client_b"},
	}, nil)
	stmts.EXPECT().ListStoredClients(gomock.Any(), "proj_1", []string{"client_a", "client_b"}).Return([]*domain.StoredClient{
		{ClientID: "client_a", Slug: "web", Document: []byte(`{"name":"Shop","clients":[{"slug":"web","client_id":"client_a","name":"Shop new"}]}`)},
		{ClientID: "client_b", Slug: "api", Document: []byte(`{"name":"Support assistant","clients":[{"slug":"api","client_id":"client_b"}]}`)},
	}, nil)
	stmts.EXPECT().ListApplicationRevisionsByID(gomock.Any(), "proj_1", []string{"app_rev_old"}).Return([]*domain.Application{
		{ID: "app_1", Document: []byte(`{"name":"Shop","clients":[{"slug":"web","client_id":"client_a","name":"Shop old"}]}`)},
	}, nil)

	got, _, err := svc.ListMine(ctx, service.ListMyConsentsInput{ProjectID: "proj_1", UserID: "user_1"})
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "Shop old", got[0].ClientName)
	assert.Equal(t, "Support assistant", got[1].ClientName)
}

// A consent is named by its client's name in the application that stores the
// client, or by the application's name when the client has none. A client no
// application holds keeps no name.
func TestConsentService_ListMineNamesTheClients(t *testing.T) {
	t.Parallel()
	svc, stmts := newConsentService(t)
	stored := []*domain.Consent{
		{ID: "consent_a", ClientID: "client_a"},
		{ID: "consent_b", ClientID: "client_b"},
		{ID: "consent_c", ClientID: "client_missing"},
	}
	stmts.EXPECT().ListUserConsents(gomock.Any(), "proj_1", "user_1").Return(stored, nil)
	stmts.EXPECT().ListStoredClients(gomock.Any(), "proj_1", []string{"client_a", "client_b", "client_missing"}).Return([]*domain.StoredClient{
		{ClientID: "client_a", Slug: "web", Document: []byte(`{"name":"Shop","clients":[{"slug":"web","name":"Shop web"}]}`)},
		{ClientID: "client_b", Slug: "api", Document: []byte(`{"name":"Support assistant","clients":[{"slug":"api"}]}`)},
	}, nil)

	got, _, err := svc.ListMine(t.Context(), service.ListMyConsentsInput{ProjectID: "proj_1", UserID: "user_1"})
	require.NoError(t, err)
	require.Len(t, got, 3)
	assert.Equal(t, "Shop web", got[0].ClientName)
	assert.Equal(t, "Support assistant", got[1].ClientName)
	assert.Empty(t, got[2].ClientName)
}
