package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func newMockedReleaseServiceWithBranding(t *testing.T) (service.ReleaseService, *servicemocks.MockAllStatements) {
	t.Helper()
	pool, statements := mockedBuildPool(t)
	return service.NewReleaseService(pool, nil, nil, service.NewBrandingService(pool), nil, nil, nil, nil, testBuiltinBases), statements
}

// newMockedReleaseServiceWithSchemas builds with the schema writer. Its
// resolver is nil, so a Build that tried to fetch a schema would panic.
func newMockedReleaseServiceWithSchemas(t *testing.T) (service.ReleaseService, *servicemocks.MockAllStatements) {
	t.Helper()
	pool, statements := mockedBuildPool(t)
	schemas := service.NewSchemaService(pool, nil, nil, testBuiltinBases)
	return service.NewReleaseService(pool, schemas, nil, nil, nil, nil, nil, nil, testBuiltinBases), statements
}

// mockedBuildPool runs every transaction inline on statements and accepts
// every event.
func mockedBuildPool(t *testing.T) (*service.DB, *servicemocks.MockAllStatements) {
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
	return service.NewPool(pool), statements
}

func TestBuildRelease_EmptyBundle(t *testing.T) {
	t.Parallel()
	svc, _ := newMockedReleaseService(t)
	_, err := svc.Build(t.Context(), service.BuildReleaseInput{ProjectID: "proj_1"})
	require.Error(t, err)
	var de domain.Error
	require.ErrorAs(t, err, &de)
	assert.Equal(t, domain.ErrReleaseInvalid(nil, nil).Code, de.Code)
	assert.Contains(t, de.Details, "empty")
}

func TestBuildRelease_DuplicateSchemaHandle(t *testing.T) {
	t.Parallel()
	svc, _ := newMockedReleaseService(t)
	doc := []byte(`{"kind":"user-schema","objectType":"human-user","metaSchema":"https://example.com/user-schema.json"}`)
	_, err := svc.Build(t.Context(), service.BuildReleaseInput{
		ProjectID: "proj_1",
		Schemas: []service.BuildSchema{
			{Index: 0, Document: doc},
			{Index: 1, Document: doc},
		},
	})
	require.Error(t, err)
	var bundleErr *service.BundleValidationError
	require.ErrorAs(t, err, &bundleErr)
	require.Len(t, bundleErr.Resources, 2)
	assert.Equal(t, domain.ReleasePointerKindSchema, bundleErr.Resources[0].Kind)
	assert.Contains(t, bundleErr.Resources[0].Err.Details.(string), "appears twice")
	assert.Contains(t, bundleErr.Resources[1].Err.Details.(string), "appears twice")
}

func TestBuildRelease_SchemaIDRefused(t *testing.T) {
	t.Parallel()
	svc, _ := newMockedReleaseService(t)
	doc := []byte(`{"$id":"https://example.com/human-user.json","kind":"user-schema","objectType":"human-user"}`)
	_, err := svc.Build(t.Context(), service.BuildReleaseInput{
		ProjectID: "proj_1",
		Schemas:   []service.BuildSchema{{Index: 0, Document: doc}},
	})
	require.Error(t, err)
	var bundleErr *service.BundleValidationError
	require.ErrorAs(t, err, &bundleErr)
	require.Len(t, bundleErr.Resources, 1)
	assert.Equal(t, domain.ReleasePointerKindSchema, bundleErr.Resources[0].Kind)
	assert.Contains(t, bundleErr.Resources[0].Err.Details.(string), "$id")
}

func TestBuildRelease_DuplicateFlowName(t *testing.T) {
	t.Parallel()
	svc, _ := newMockedReleaseService(t)
	_, err := svc.Build(t.Context(), service.BuildReleaseInput{
		ProjectID: "proj_1",
		FlowDefinitions: []service.BuildFlowDefinition{
			{Index: 0, Request: service.FlowDefinitionRequest{Name: "login"}},
			{Index: 1, Request: service.FlowDefinitionRequest{Name: "login"}},
		},
	})
	require.Error(t, err)
	var bundleErr *service.BundleValidationError
	require.ErrorAs(t, err, &bundleErr)
	require.Len(t, bundleErr.Resources, 2)
	assert.Equal(t, domain.ReleasePointerKindFlowDefinition, bundleErr.Resources[0].Kind)
	assert.Contains(t, bundleErr.Resources[0].Err.Details.(string), "appears twice")
}

func TestBuildRelease_InvalidBrandingAggregates(t *testing.T) {
	t.Parallel()
	svc, _ := newMockedReleaseService(t)
	_, err := svc.Build(t.Context(), service.BuildReleaseInput{
		ProjectID: "proj_1",
		Branding: &service.CreateBrandingInput{
			ProjectID:      "proj_1",
			Layout:         "not-a-layout",
			LiquidTemplate: `<script>alert(1)</script>`,
		},
	})
	require.Error(t, err)
	var bundleErr *service.BundleValidationError
	require.ErrorAs(t, err, &bundleErr)
	require.Len(t, bundleErr.Resources, 1)
	assert.Equal(t, domain.ReleasePointerKindBranding, bundleErr.Resources[0].Kind)
	assert.Equal(t, domain.ReleaseBrandingHandle, bundleErr.Resources[0].Handle)
	assert.Equal(t, domain.ErrBrandingInvalid(nil, nil).Code, bundleErr.Resources[0].Err.Code)
}

func TestBuildRelease_AllocatesBrandingAndCreatesRelease(t *testing.T) {
	t.Parallel()
	svc, statements := newMockedReleaseServiceWithBranding(t)

	statements.EXPECT().
		ListBrandings(gomock.Any(), gomock.Any()).
		Return(&database.ListResult[*domain.Branding]{}, nil)
	statements.EXPECT().
		CreateBranding(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, entity *domain.Branding) error {
			entity.ID = "brnd_new"
			return nil
		})
	statements.EXPECT().
		GetReleaseByContentHash(gomock.Any(), "proj_1", gomock.Any()).
		Return(nil, new(database.NoRowFoundError))
	statements.EXPECT().
		CreateRelease(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, rel *domain.Release) error {
			rel.ID = "rel_new"
			return nil
		})

	result, err := svc.Build(t.Context(), service.BuildReleaseInput{
		ProjectID: "proj_1",
		Branding: &service.CreateBrandingInput{
			ProjectID: "proj_1",
			Layout:    domain.BrandingLayoutCentered,
		},
		Message: new("first branding"),
	})
	require.NoError(t, err)
	assert.True(t, result.Created)
	require.Len(t, result.Release.Pointers, 1)
	assert.Equal(t, domain.ReleasePointerKindBranding, result.Release.Pointers[0].Kind)
	assert.Equal(t, "brnd_new", result.Release.Pointers[0].RevisionID)
}

// The bundle's pinning settings are stored on the release and hashed with it,
// so the same revisions with another keep are another release.
func TestBuildRelease_StoresPinning(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		pinning *service.BuildPinning
		want    *domain.ReleasePinning
	}{
		"absent":           {nil, nil},
		"keep absent is 0": {&service.BuildPinning{}, &domain.ReleasePinning{Keep: 0}},
		"keep 2":           {&service.BuildPinning{Keep: new(2)}, &domain.ReleasePinning{Keep: 2}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc, statements := newMockedReleaseServiceWithBranding(t)
			statements.EXPECT().
				ListBrandings(gomock.Any(), gomock.Any()).
				Return(&database.ListResult[*domain.Branding]{Items: []*domain.Branding{{ProjectID: "proj_1", ID: "brnd_1", Layout: domain.BrandingLayoutCentered}}}, nil)
			pointers := []domain.ReleasePointer{{Kind: domain.ReleasePointerKindBranding, Handle: domain.ReleaseBrandingHandle, RevisionID: "brnd_1"}}
			statements.EXPECT().
				GetReleaseByContentHash(gomock.Any(), "proj_1", domain.ReleaseContentHash(pointers, tc.want)).
				Return(nil, new(database.NoRowFoundError))
			statements.EXPECT().CreateRelease(gomock.Any(), gomock.Any()).Return(nil)

			result, err := svc.Build(t.Context(), service.BuildReleaseInput{
				ProjectID: "proj_1",
				Branding:  &service.CreateBrandingInput{ProjectID: "proj_1", Layout: domain.BrandingLayoutCentered},
				Pinning:   tc.pinning,
			})
			require.NoError(t, err)
			assert.Equal(t, tc.want, result.Release.Pinning)
		})
	}

	t.Run("keep out of range", func(t *testing.T) {
		t.Parallel()
		svc, _ := newMockedReleaseServiceWithBranding(t)
		_, err := svc.Build(t.Context(), service.BuildReleaseInput{
			ProjectID: "proj_1",
			Branding:  &service.CreateBrandingInput{ProjectID: "proj_1", Layout: domain.BrandingLayoutCentered},
			Pinning:   &service.BuildPinning{Keep: new(domain.MaxPinningKeep + 1)},
		})
		assert.ErrorIs(t, err, domain.ErrReleaseInvalid(nil, nil))
	})
}

func TestBuildRelease_ReusesUnchangedBranding(t *testing.T) {
	t.Parallel()
	svc, statements := newMockedReleaseServiceWithBranding(t)

	existing := &domain.Branding{
		ProjectID: "proj_1",
		ID:        "brnd_existing",
		Layout:    domain.BrandingLayoutCentered,
	}
	statements.EXPECT().
		ListBrandings(gomock.Any(), gomock.Any()).
		Return(&database.ListResult[*domain.Branding]{Items: []*domain.Branding{existing}}, nil)
	existingRelease := &domain.Release{
		ProjectID: "proj_1",
		ID:        "rel_existing",
		Pointers: []domain.ReleasePointer{{
			Kind:       domain.ReleasePointerKindBranding,
			Handle:     domain.ReleaseBrandingHandle,
			RevisionID: "brnd_existing",
		}},
		Metadata: domain.ReleaseMetadata{Message: new("kept")},
	}
	statements.EXPECT().
		GetReleaseByContentHash(gomock.Any(), "proj_1", gomock.Any()).
		Return(existingRelease, nil)

	result, err := svc.Build(t.Context(), service.BuildReleaseInput{
		ProjectID: "proj_1",
		Branding: &service.CreateBrandingInput{
			ProjectID: "proj_1",
			Layout:    domain.BrandingLayoutCentered,
		},
		Message: new("different message ignored on reuse"),
	})
	require.NoError(t, err)
	assert.False(t, result.Created)
	assert.Equal(t, "rel_existing", result.Release.ID)
}

func TestBuildRelease_CreateReleaseFailurePropagates(t *testing.T) {
	t.Parallel()
	svc, statements := newMockedReleaseServiceWithBranding(t)

	statements.EXPECT().
		ListBrandings(gomock.Any(), gomock.Any()).
		Return(&database.ListResult[*domain.Branding]{}, nil)
	statements.EXPECT().
		CreateBranding(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, entity *domain.Branding) error {
			entity.ID = "brnd_orphan_candidate"
			return nil
		})
	statements.EXPECT().
		GetReleaseByContentHash(gomock.Any(), "proj_1", gomock.Any()).
		Return(nil, new(database.NoRowFoundError))
	statements.EXPECT().
		CreateRelease(gomock.Any(), gomock.Any()).
		Return(errors.New("forced release insert failure"))

	_, err := svc.Build(t.Context(), service.BuildReleaseInput{
		ProjectID: "proj_1",
		Branding: &service.CreateBrandingInput{
			ProjectID: "proj_1",
			Layout:    domain.BrandingLayoutCentered,
		},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to build release")
}

// A bundle may name a built-in schema by URL under a base the project was not
// seeded under: Build reuses the row the project stores under the other base
// and pins it, as Create does.
func TestBuildRelease_ReusesBuiltinSchemaUnderAnotherBase(t *testing.T) {
	t.Parallel()
	const asked = "https://schemas.test/builtin/v0/default-human-user.json"
	const stored = "https://schemas.test/builtin/v1/default-human-user.json"
	svc, statements := newMockedReleaseServiceWithSchemas(t)

	statements.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj_1", asked).Return(nil, new(database.NoRowFoundError))
	statements.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj_1", stored).Return(&domain.JSONSchema{
		ProjectID:  "proj_1",
		URL:        stored,
		ObjectType: new("human-user"),
		Schema: []byte(`{"type": "object", "x-identifier": "email",
			"x-auth-methods": {"password": {"enabled": true}},
			"properties": {"email": {"type": "string", "format": "email", "x-unique": "team"}}}`),
	}, nil)
	statements.EXPECT().
		GetReleaseByContentHash(gomock.Any(), "proj_1", gomock.Any()).
		Return(nil, new(database.NoRowFoundError))
	statements.EXPECT().
		CreateRelease(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, rel *domain.Release) error {
			rel.ID = "rel_new"
			return nil
		})

	result, err := svc.Build(t.Context(), service.BuildReleaseInput{
		ProjectID: "proj_1",
		Schemas:   []service.BuildSchema{{Index: 0, URL: asked}},
	})
	require.NoError(t, err)
	assert.Equal(t, []domain.ReleasePointer{
		{Kind: domain.ReleasePointerKindSchema, Handle: "human-user", RevisionID: stored},
	}, result.Release.Pointers)
}

// A URL in the built-in namespace names a document the project holds or never
// will: a miss under every base fails that bundle entry and is never fetched.
func TestBuildRelease_NeverFetchesTheBuiltinNamespace(t *testing.T) {
	t.Parallel()
	svc, statements := newMockedReleaseServiceWithSchemas(t)
	statements.EXPECT().
		GetJSONSchemaByID(gomock.Any(), "proj_1", gomock.Any()).
		Return(nil, new(database.NoRowFoundError)).
		Times(2)

	_, err := svc.Build(t.Context(), service.BuildReleaseInput{
		ProjectID: "proj_1",
		Schemas:   []service.BuildSchema{{Index: 0, URL: "https://schemas.test/builtin/v0/default-human-user.json"}},
	})
	var bundleErr *service.BundleValidationError
	require.ErrorAs(t, err, &bundleErr)
	require.Len(t, bundleErr.Resources, 1)
	assert.Equal(t, domain.ReleasePointerKindSchema, bundleErr.Resources[0].Kind)
	assert.Equal(t, domain.ErrJSONSchemaNotFound().Code, bundleErr.Resources[0].Err.Code)
}

// A policy write that trips the project's foreign key answers like every
// other bundled kind's: the project is gone, not the policy invalid.
func TestBuildRelease_PolicyForAMissingProjectIsProjectNotFound(t *testing.T) {
	t.Parallel()
	pool, statements := mockedBuildPool(t)
	svc := service.NewReleaseService(pool, nil, nil, nil, nil, nil, service.NewPolicyService(pool, mustPolicyEngine(t)), nil, testBuiltinBases)

	statements.EXPECT().GetPolicy(gomock.Any(), gomock.Any()).Return(nil, new(database.NoRowFoundError))
	statements.EXPECT().CreatePolicy(gomock.Any(), gomock.Any()).Return(new(database.ForeignKeyError))

	_, err := svc.Build(t.Context(), service.BuildReleaseInput{
		ProjectID: "proj_gone",
		Policies:  []service.BuildPolicy{{Operation: service.OperationPasswordSet, Config: map[string]any{}}},
	})
	assert.ErrorIs(t, err, domain.ErrReleaseProjectNotFound())
}

// Spanner replays an aborted transaction's callback. Each attempt starts from
// the failures found before the transaction, so an in-tx refusal is reported
// once.
func TestBuildRelease_ReplayedTransactionReportsARefusalOnce(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()
	pool.EXPECT().
		Transaction(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			_ = fn(ctx, statementer) // the attempt Spanner aborts
			return fn(ctx, statementer)
		})
	statementer.EXPECT().Statements().Return(statements).AnyTimes()
	// The slug is held by an application registered through the API.
	statements.EXPECT().GetApplication(gomock.Any(), gomock.Any()).Return(&domain.Application{ID: "app_1", Slug: "shop"}, nil).Times(2)

	validator, err := domain.NewSchemaValidator("https://example.com/api/schemas")
	require.NoError(t, err)
	db := service.NewPool(pool)
	svc := service.NewReleaseService(db, nil, nil, nil, nil, service.NewApplicationService(db, validator, nil, nil, nil), nil, nil, testBuiltinBases)
	_, err = svc.Build(t.Context(), service.BuildReleaseInput{
		ProjectID: "proj_1",
		Applications: []service.BuildApplication{{Index: 0, Document: []byte(`{"slug":"shop","name":"Shop","clients":[` +
			`{"slug":"web","client_id":"shop-web","type":"confidential","secret":"${{ SHOP_WEB_SECRET }}",` +
			`"grant_types":["authorization_code"],"redirect_uris":["https://shop.example.com/callback"]}]}`)}},
	})
	var bundleErr *service.BundleValidationError
	require.ErrorAs(t, err, &bundleErr)
	require.Len(t, bundleErr.Resources, 1)
	assert.ErrorIs(t, bundleErr.Resources[0].Err, domain.ErrApplicationRegistered())
}

// A secret may only name a variable a variable can be: a longer name would
// pin a release no deploy can satisfy.
func TestBuildRelease_SecretNamingAnImpossibleVariable(t *testing.T) {
	t.Parallel()
	pool, _ := mockedBuildPool(t)
	validator, err := domain.NewSchemaValidator("https://example.com/api/schemas")
	require.NoError(t, err)
	svc := service.NewReleaseService(pool, nil, nil, nil, nil, service.NewApplicationService(pool, validator, nil, nil, nil), nil, nil, testBuiltinBases)
	name := strings.Repeat("A", domain.MaxVariableNameLength+1)
	_, err = svc.Build(t.Context(), service.BuildReleaseInput{
		ProjectID: "proj_1",
		Applications: []service.BuildApplication{{Index: 0, Document: []byte(`{"slug":"shop","name":"Shop","clients":[` +
			`{"slug":"web","client_id":"shop-web","type":"confidential","secret":"${{ ` + name + ` }}",` +
			`"grant_types":["authorization_code"],"redirect_uris":["https://shop.example.com/callback"]}]}`)}},
	})
	var bundleErr *service.BundleValidationError
	require.ErrorAs(t, err, &bundleErr)
	require.Len(t, bundleErr.Resources, 1)
	assert.Equal(t, domain.ReleasePointerKindApplication, bundleErr.Resources[0].Kind)
}
