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
		},
	).AnyTimes()
	return service.NewConsentService(service.NewPool(pool), domain.PlatformProjectID), stmts
}

// The person's consents are paged by the ID of the last one of a page.
func TestConsentService_ListMinePages(t *testing.T) {
	t.Parallel()
	svc, stmts := newConsentService(t)
	stored := []*domain.Consent{{ID: "consent_c"}, {ID: "consent_b"}, {ID: "consent_a"}}
	stmts.EXPECT().ListUserConsents(gomock.Any(), "proj_1", "user_1").Return(stored, nil).Times(3)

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

// recordedEvents collects the events stmts inserts.
func recordedEvents(stmts *servicemocks.MockAllStatements) *[]*domain.Event {
	events := &[]*domain.Event{}
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
		*events = append(*events, ev)
		return nil
	}).AnyTimes()
	return events
}

// Revoking a consent ends the personal access tokens its client created for
// the person, in the revoke's transaction, and records one auth.token.revoked
// that names the client, why and how many (ADR 095 §3, §6).
func TestConsentService_RevokeMineEndsThePersonalAccessTokensOfItsClient(t *testing.T) {
	t.Parallel()
	platform := domain.PlatformProjectID
	consent := &domain.Consent{ID: "consent_1", ProjectID: platform, UserID: "user_1", ClientID: "https://agent.example/client.json"}

	t.Run("the client's PATs end, recorded once", func(t *testing.T) {
		t.Parallel()
		svc, stmts := newConsentService(t)
		stmts.EXPECT().RevokeConsent(gomock.Any(), platform, "user_1", "consent_1").Return(consent, nil)
		stmts.EXPECT().DeletePersonalAccessTokensByClientID(gomock.Any(), platform, "user_1", consent.ClientID, gomock.Any()).Return(int64(2), nil)
		events := recordedEvents(stmts)

		require.NoError(t, svc.RevokeMine(t.Context(), service.RevokeMyConsentInput{ProjectID: platform, UserID: "user_1", ConsentID: "consent_1"}))
		require.Len(t, *events, 1)
		revoked := (*events)[0]
		assert.Equal(t, domain.EventTypeAuthTokenRevoked, revoked.EventType)
		require.NotNil(t, revoked.UserID)
		assert.Equal(t, "user_1", *revoked.UserID)
		assert.Equal(t, consent.ClientID, revoked.ClientID, "the event names the client whose tokens ended")
		assert.Nil(t, revoked.EntityID, "one event stands for all of them")
		assert.JSONEq(t, `{"reason":"consent_revoked","type":"personal_access_token","count":2}`, string(revoked.Payload))
	})

	t.Run("ending none records nothing", func(t *testing.T) {
		t.Parallel()
		svc, stmts := newConsentService(t)
		stmts.EXPECT().RevokeConsent(gomock.Any(), platform, "user_1", "consent_1").Return(consent, nil)
		stmts.EXPECT().DeletePersonalAccessTokensByClientID(gomock.Any(), platform, "user_1", consent.ClientID, gomock.Any()).Return(int64(0), nil)
		events := recordedEvents(stmts)

		require.NoError(t, svc.RevokeMine(t.Context(), service.RevokeMyConsentInput{ProjectID: platform, UserID: "user_1", ConsentID: "consent_1"}))
		assert.Empty(t, *events)
	})

	t.Run("a consent in any other project runs no delete", func(t *testing.T) {
		t.Parallel()
		svc, stmts := newConsentService(t) // no EXPECT for the delete: it must not run
		stmts.EXPECT().RevokeConsent(gomock.Any(), "proj_1", "user_1", "consent_1").Return(&domain.Consent{ID: "consent_1", ClientID: consent.ClientID}, nil)

		require.NoError(t, svc.RevokeMine(t.Context(), service.RevokeMyConsentInput{ProjectID: "proj_1", UserID: "user_1", ConsentID: "consent_1"}))
	})

	t.Run("a failure to end them fails the revoke", func(t *testing.T) {
		t.Parallel()
		svc, stmts := newConsentService(t)
		stmts.EXPECT().RevokeConsent(gomock.Any(), platform, "user_1", "consent_1").Return(consent, nil)
		stmts.EXPECT().DeletePersonalAccessTokensByClientID(gomock.Any(), platform, "user_1", consent.ClientID, gomock.Any()).Return(int64(0), errors.New("database is gone"))

		err := svc.RevokeMine(t.Context(), service.RevokeMyConsentInput{ProjectID: platform, UserID: "user_1", ConsentID: "consent_1"})
		require.Error(t, err)
		assert.True(t, domain.IsServerFault(err), "the transaction rolls back: no revoked consent with the client's tokens left")
	})

	t.Run("a failure to record that they ended fails the revoke", func(t *testing.T) {
		t.Parallel()
		svc, stmts := newConsentService(t)
		stmts.EXPECT().RevokeConsent(gomock.Any(), platform, "user_1", "consent_1").Return(consent, nil)
		stmts.EXPECT().DeletePersonalAccessTokensByClientID(gomock.Any(), platform, "user_1", consent.ClientID, gomock.Any()).Return(int64(1), nil)
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(errors.New("events are gone"))

		require.Error(t, svc.RevokeMine(t.Context(), service.RevokeMyConsentInput{ProjectID: platform, UserID: "user_1", ConsentID: "consent_1"}),
			"tokens never end without the event that says so")
	})
}

// A password set for the person revokes every consent of theirs. The set has
// already ended every live PAT of the person in the same transaction, so the
// consents find none of their clients' left and record no second event.
func TestEndConsentsRecordsNoSecondRevocation(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	platform := domain.PlatformProjectID
	consents := []*domain.Consent{
		{ID: "consent_a", ClientID: "client_a"},
		{ID: "consent_b", ClientID: "client_b"},
		{ID: "consent_gone", ClientID: "client_c"},
	}
	stmts.EXPECT().ListUserConsents(gomock.Any(), platform, "user_1").Return(consents, nil)
	stmts.EXPECT().RevokeConsent(gomock.Any(), platform, "user_1", "consent_a").Return(consents[0], nil)
	stmts.EXPECT().RevokeConsent(gomock.Any(), platform, "user_1", "consent_b").Return(consents[1], nil)
	stmts.EXPECT().RevokeConsent(gomock.Any(), platform, "user_1", "consent_gone").Return(nil, database.NewNoRowFoundError(nil))
	stmts.EXPECT().DeletePersonalAccessTokensByClientID(gomock.Any(), platform, "user_1", "client_a", gomock.Any()).Return(int64(0), nil)
	stmts.EXPECT().DeletePersonalAccessTokensByClientID(gomock.Any(), platform, "user_1", "client_b", gomock.Any()).Return(int64(0), nil)
	// No InsertEvent: ending none records nothing.

	require.NoError(t, service.EndConsents(t.Context(), stmts, platform, platform, "user_1"))
}
