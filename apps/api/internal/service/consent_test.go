package service_test

import (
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
	return service.NewConsentService(service.NewPool(pool)), stmts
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

// Revoking all ends the person's grants whichever client holds them, which
// the statement does in one go; a failure of it is no success.
func TestConsentService_RevokeAllMine(t *testing.T) {
	t.Parallel()
	svc, stmts := newConsentService(t)
	stmts.EXPECT().EndUserGrants(gomock.Any(), "proj_1", "user_1").Return(nil)
	require.NoError(t, svc.RevokeAllMine(t.Context(), service.RevokeAllMyConsentsInput{ProjectID: "proj_1", UserID: "user_1"}))

	stmts.EXPECT().EndUserGrants(gomock.Any(), "proj_1", "user_2").Return(errors.New("connection reset"))
	err := svc.RevokeAllMine(t.Context(), service.RevokeAllMyConsentsInput{ProjectID: "proj_1", UserID: "user_2"})
	assert.ErrorIs(t, err, domain.ErrInternal(nil))
}
