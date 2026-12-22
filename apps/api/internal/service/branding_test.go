package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/cache"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func newMockedBrandingService(t *testing.T) (*service.BrandingService, *servicemocks.MockAllStatements) {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()
	pool.EXPECT().
		Transaction(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		}).
		AnyTimes()
	statementer.EXPECT().Statements().Return(statements).AnyTimes()
	statements.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	return service.NewBrandingService(service.NewPool(pool)), statements
}

func TestBrandingServiceCreate(t *testing.T) {
	svc, statements := newMockedBrandingService(t)

	var stored *domain.Branding
	statements.EXPECT().
		CreateBranding(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, b *domain.Branding) error {
			b.RevisionID = "brnd_test01"
			stored = b
			return nil
		})

	created, err := svc.Create(t.Context(), service.CreateBrandingInput{
		ProjectID:      "proj_1",
		Layout:         domain.BrandingLayoutSplit,
		LiquidTemplate: "<div>{% mandatory_gates %}</div>",
		LogoURL:        "https://cdn.example.com/logo.svg",
	})
	require.NoError(t, err)
	require.NotNil(t, stored)
	assert.Equal(t, created, stored)
	assert.True(t, strings.HasPrefix(created.RevisionID, "brnd_"), "id %q should carry the brnd prefix", created.RevisionID)
	assert.Equal(t, domain.BrandingLayoutSplit, created.Layout)
}

func TestBrandingServiceCreateRejectsInvalidTemplate(t *testing.T) {
	svc, _ := newMockedBrandingService(t)

	_, err := svc.Create(t.Context(), service.CreateBrandingInput{
		ProjectID:      "proj_1",
		LiquidTemplate: `<img src=x onerror="alert(1)">`,
	})
	require.Error(t, err)
	var domErr domain.Error
	require.True(t, errors.As(err, &domErr))
	assert.Equal(t, domain.ErrBrandingInvalid(nil, nil).Code, domErr.Code)
}

func TestBrandingServiceCreateMapsIntegrityViolation(t *testing.T) {
	svc, statements := newMockedBrandingService(t)

	statements.EXPECT().
		CreateBranding(gomock.Any(), gomock.Any()).
		Return(database.NewForeignKeyError("branding", "fk_branding_project", nil))

	_, err := svc.Create(t.Context(), service.CreateBrandingInput{
		ProjectID: "proj_missing",
	})
	require.Error(t, err)
	var domErr domain.Error
	require.True(t, errors.As(err, &domErr))
	assert.Equal(t, domain.ErrBrandingInvalid(nil, nil).Code, domErr.Code)
}

func TestBrandingServiceGetNotFound(t *testing.T) {
	svc, statements := newMockedBrandingService(t)

	statements.EXPECT().
		GetBrandingRevision(gomock.Any(), "proj_1", "brnd_missing").
		Return(nil, &database.NoRowFoundError{})

	_, err := svc.GetRevision(t.Context(), "proj_1", "brnd_missing")
	var domErr domain.Error
	require.True(t, errors.As(err, &domErr))
	assert.Equal(t, domain.ErrBrandingNotFound().Code, domErr.Code)
}

func TestBrandingServiceGetCachesImmutableRevisions(t *testing.T) {
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()

	revisions, err := cache.NewMeteredLRU[service.BrandingRevisionKey, *domain.Branding](cache.NameBrandingRevision, 16)
	require.NoError(t, err)
	svc := service.NewBrandingService(service.NewPool(pool), service.WithBrandingRevisionCache(revisions))

	stored := &domain.Branding{ProjectID: "proj_1", RevisionID: "brnd_1", Layout: domain.BrandingLayoutSplit}
	statements.EXPECT().GetBrandingRevision(gomock.Any(), "proj_1", "brnd_1").Return(stored, nil).Times(1)
	statements.EXPECT().GetBrandingRevision(gomock.Any(), "proj_1", "brnd_missing").Return(nil, &database.NoRowFoundError{}).Times(2)

	first, err := svc.GetPinned(t.Context(), "proj_1", "brnd_1")
	require.NoError(t, err)
	second, err := svc.GetPinned(t.Context(), "proj_1", "brnd_1")
	require.NoError(t, err)
	assert.Same(t, first, second)
	managed, err := svc.GetRevision(t.Context(), "proj_1", "brnd_1")
	require.NoError(t, err)
	assert.Same(t, first, managed, "a management read answers from the cache")

	// Missing revisions must not be cached.
	_, err = svc.GetPinned(t.Context(), "proj_1", "brnd_missing")
	require.Error(t, err)
	_, err = svc.GetPinned(t.Context(), "proj_1", "brnd_missing")
	require.Error(t, err)
}

func TestBrandingServiceGetDoesNotFillTheRevisionCache(t *testing.T) {
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()

	revisions, err := cache.NewMeteredLRU[service.BrandingRevisionKey, *domain.Branding](cache.NameBrandingRevision, 16)
	require.NoError(t, err)
	svc := service.NewBrandingService(service.NewPool(pool), service.WithBrandingRevisionCache(revisions))

	stored := &domain.Branding{ProjectID: "proj_1", RevisionID: "brnd_old", Layout: domain.BrandingLayoutSplit}
	statements.EXPECT().GetBrandingRevision(gomock.Any(), "proj_1", "brnd_old").Return(stored, nil).Times(2)

	_, err = svc.GetRevision(t.Context(), "proj_1", "brnd_old")
	require.NoError(t, err)
	_, err = svc.GetRevision(t.Context(), "proj_1", "brnd_old")
	require.NoError(t, err)
	_, ok := revisions.Get(service.BrandingRevisionKey{ProjectID: "proj_1", RevisionID: "brnd_old"})
	assert.False(t, ok)
}
