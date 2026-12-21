package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/cache"
	"github.com/zitadel/nextgen/internal/domain"
	domainmock "github.com/zitadel/nextgen/internal/domain/mock"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
	"go.uber.org/mock/gomock"
)

func TestStatementsUserRefResolver_ResolveUserRefs(t *testing.T) {
	newResolver := func(t *testing.T, stmts *mocks.MockAllStatements) service.StatementsUserRefResolver {
		t.Helper()
		ctrl := gomock.NewController(t)
		pool := mocks.NewMockPool(ctrl)
		pool.EXPECT().Statements().Return(stmts).AnyTimes()
		return service.StatementsUserRefResolver{Pool: service.NewPool(pool)}
	}

	userSchema := func(schemaURL, document string) *domain.JSONSchema {
		return &domain.JSONSchema{
			ProjectID:  "proj",
			RevisionID: schemaURL,
			Kind:       domain.JSONSchemaKindUserSchema,
			Schema:     []byte(document),
		}
	}

	expectSchemas := func(stmts *mocks.MockAllStatements, schemas ...*domain.JSONSchema) {
		stmts.EXPECT().ListJSONSchemas(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(&database.ListResult[*domain.JSONSchema]{Items: schemas}, nil)
	}

	t.Run("resolves a mixed-schema page with one batched query", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		expectSchemas(stmts,
			userSchema("https://s/human", `{"x-identifier":"email","x-display":["givenName","familyName"]}`),
			userSchema("https://s/admin", `{"x-identifier":"username"}`),
		)
		var gotKeys []string
		stmts.EXPECT().ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, _ *database.ListOptions[domain.UserField], opts service.UserQueryOptions) (*database.ListResult[*domain.User], error) {
				gotKeys = opts.AttributeKeys
				return &database.ListResult[*domain.User]{Items: []*domain.User{
					{ProjectID: "proj", SchemaURL: "https://s/human", ID: "user-1", Attributes: domain.AttributesFromMap(map[string]any{
						"email": "ada@example.com", "givenName": "Ada", "familyName": "Lovelace",
					})},
					{ProjectID: "proj", SchemaURL: "https://s/admin", ID: "user-2", Attributes: domain.AttributesFromMap(map[string]any{
						"username": "root",
					})},
				}}, nil
			})

		refs, err := newResolver(t, stmts).ResolveUserRefs(t.Context(), "proj", []string{"user-2", "user-1", "user-2"})

		require.NoError(t, err)
		assert.Equal(t, map[string]domain.UserRef{
			"user-1": {UserID: "user-1", Identifier: "ada@example.com", IdentifierProperty: "email", Display: "Ada Lovelace"},
			"user-2": {UserID: "user-2", Identifier: "root", IdentifierProperty: "username"},
		}, refs)
		assert.ElementsMatch(t, []string{"email", "givenName", "familyName", "username"}, gotKeys,
			"hydration must be limited to the union of designated keys")
	})

	t.Run("missing users are absent from the result", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		expectSchemas(stmts, userSchema("https://s/human", `{"x-identifier":"email"}`))
		stmts.EXPECT().ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(&database.ListResult[*domain.User]{Items: []*domain.User{
				{ProjectID: "proj", SchemaURL: "https://s/human", ID: "user-1", Attributes: domain.AttributesFromMap(map[string]any{"email": "a@example.com"})},
			}}, nil)

		refs, err := newResolver(t, stmts).ResolveUserRefs(t.Context(), "proj", []string{"user-1", "user-gone"})

		require.NoError(t, err)
		assert.Len(t, refs, 1)
		assert.NotContains(t, refs, "user-gone")
	})

	t.Run("user of an unstored schema resolves to a bare ref", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		expectSchemas(stmts, userSchema("https://s/human", `{"x-identifier":"email"}`))
		stmts.EXPECT().ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(&database.ListResult[*domain.User]{Items: []*domain.User{
				{ProjectID: "proj", SchemaURL: "https://s/builtin", ID: "user-3", Attributes: domain.AttributesFromMap(map[string]any{"email": "b@example.com"})},
			}}, nil)

		refs, err := newResolver(t, stmts).ResolveUserRefs(t.Context(), "proj", []string{"user-3"})

		require.NoError(t, err)
		assert.Equal(t, domain.UserRef{UserID: "user-3"}, refs["user-3"])
	})

	t.Run("no designations anywhere hydrates no attribute rows", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		expectSchemas(stmts, userSchema("https://s/passkey", `{"type":"object"}`))
		var gotKeys []string
		stmts.EXPECT().ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, _ *database.ListOptions[domain.UserField], opts service.UserQueryOptions) (*database.ListResult[*domain.User], error) {
				gotKeys = opts.AttributeKeys
				return &database.ListResult[*domain.User]{Items: []*domain.User{
					{ProjectID: "proj", SchemaURL: "https://s/passkey", ID: "user-4"},
				}}, nil
			})

		refs, err := newResolver(t, stmts).ResolveUserRefs(t.Context(), "proj", []string{"user-4"})

		require.NoError(t, err)
		assert.Equal(t, domain.UserRef{UserID: "user-4"}, refs["user-4"])
		assert.Equal(t, []string{""}, gotKeys,
			"nil would hydrate everything; the sentinel key hydrates nothing")
	})

	t.Run("empty id set short-circuits without queries", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)

		refs, err := newResolver(t, stmts).ResolveUserRefs(t.Context(), "proj", nil)

		require.NoError(t, err)
		assert.Empty(t, refs)
	})
}

func TestStatementsUserRefResolver_ResolveRefsForUsers(t *testing.T) {
	newResolver := func(t *testing.T, stmts *mocks.MockAllStatements) service.StatementsUserRefResolver {
		t.Helper()
		ctrl := gomock.NewController(t)
		pool := mocks.NewMockPool(ctrl)
		pool.EXPECT().Statements().Return(stmts).AnyTimes()
		return service.StatementsUserRefResolver{Pool: service.NewPool(pool)}
	}

	t.Run("resolves already-listed users without a user query", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)
		// Only ListJSONSchemas may run — a ListUsers call would fail the
		// mock: the callers already hold fully hydrated users (§3a).
		stmts.EXPECT().ListJSONSchemas(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(&database.ListResult[*domain.JSONSchema]{Items: []*domain.JSONSchema{{
				ProjectID:  "proj",
				RevisionID: "https://s/human",
				Kind:       domain.JSONSchemaKindUserSchema,
				Schema:     []byte(`{"x-identifier":"email","x-display":["givenName"]}`),
			}}}, nil)

		users := []*domain.User{
			{ProjectID: "proj", SchemaURL: "https://s/human", ID: "user-1", Attributes: domain.AttributesFromMap(map[string]any{
				"email": "ada@example.com", "givenName": "Ada",
			})},
			{ProjectID: "proj", SchemaURL: "https://s/unstored", ID: "user-2", Attributes: domain.AttributesFromMap(map[string]any{
				"email": "b@example.com",
			})},
		}
		refs, err := newResolver(t, stmts).ResolveRefsForUsers(t.Context(), "proj", users)

		require.NoError(t, err)
		assert.Equal(t, domain.UserRef{
			UserID: "user-1", Identifier: "ada@example.com",
			IdentifierProperty: "email", Display: "Ada",
		}, refs["user-1"])
		assert.Equal(t, domain.UserRef{UserID: "user-2"}, refs["user-2"],
			"a user of an unstored schema resolves to a bare id ref")
	})

	t.Run("empty input short-circuits without queries", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		stmts := mocks.NewMockAllStatements(ctrl)

		refs, err := newResolver(t, stmts).ResolveRefsForUsers(t.Context(), "proj", nil)

		require.NoError(t, err)
		assert.Empty(t, refs)
	})
}

func TestCreateUser_SurvivesRefResolutionFailure(t *testing.T) {
	ctrl := gomock.NewController(t)
	pool := mocks.NewMockPool(ctrl)
	stmts := mocks.NewMockAllStatements(ctrl)
	statementer := mocks.NewMockStatementer[service.AllStatements](ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		}).AnyTimes()
	statementer.EXPECT().Statements().Return(stmts).AnyTimes()
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()

	schemaStore := domainmock.NewMockJSONSchemaStore(ctrl)
	schemaStore.EXPECT().GetJSONSchemaRevision(gomock.Any(), "proj", gomock.Any()).Return(&domain.JSONSchema{
		ProjectID:  "proj",
		RevisionID: "https://s/human",
		Kind:       domain.JSONSchemaKindUserSchema,
		Schema:     []byte(`{"type":"object","properties":{"email":{"type":"string"}}}`),
	}, nil)
	stmts.EXPECT().NewManagedID(gomock.Any()).Return("user_new", nil).AnyTimes()
	stmts.EXPECT().CreateUser(gomock.Any(), gomock.Any()).Return(nil)
	stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(&domain.User{
		ProjectID: "proj", SchemaURL: "https://s/human", ID: "user_new",
		Attributes: domain.AttributesFromMap(map[string]any{"email": "a@example.com"}),
	}, nil)
	// The create has committed; the decoration query failing must not fail
	// the create — the response simply carries no ref.
	stmts.EXPECT().ListJSONSchemas(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(nil, errors.New("schema listing down"))

	svcPool := service.NewPool(pool)
	svc := service.NewUserService(svcPool, schemaStore, nil, nil, service.StatementsUserRefResolver{Pool: svcPool}, domain.BuiltinSchemaBases{})
	user, err := svc.CreateUser(t.Context(), service.CreateUserInput{
		ProjectID:  "proj",
		SchemaURL:  "https://s/human",
		Attributes: map[string]any{"email": "a@example.com"},
	})

	require.NoError(t, err, "a ref-resolution failure must not fail the committed create")
	require.NotNil(t, user)
	assert.Nil(t, user.Ref)
}

func TestStatementsUserRefResolver_CacheReusesAndRefreshesOnNewSchema(t *testing.T) {
	ctrl := gomock.NewController(t)
	pool := mocks.NewMockPool(ctrl)
	stmts := mocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()

	schemaCache, err := cache.NewMeteredLRU[string, service.ProjectUserSchemas](cache.NameUserSchemaDesignations, 16)
	require.NoError(t, err)
	resolver := service.StatementsUserRefResolver{
		Pool:  service.NewPool(pool),
		Cache: schemaCache,
	}

	v1 := &domain.JSONSchema{
		ProjectID:  "proj",
		RevisionID: "https://s/v1",
		Kind:       domain.JSONSchemaKindUserSchema,
		Schema:     []byte(`{"x-identifier":"email"}`),
	}
	v2 := &domain.JSONSchema{
		ProjectID:  "proj",
		RevisionID: "https://s/v2",
		Kind:       domain.JSONSchemaKindUserSchema,
		Schema:     []byte(`{"x-identifier":"username"}`),
	}

	// First two ResolveRefsForUsers calls for v1 hit the DB only once.
	gomock.InOrder(
		stmts.EXPECT().ListJSONSchemas(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(&database.ListResult[*domain.JSONSchema]{Items: []*domain.JSONSchema{v1}}, nil).Times(1),
		// Third call introduces v2: cache misses on unknown schema URL and reloads.
		stmts.EXPECT().ListJSONSchemas(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(&database.ListResult[*domain.JSONSchema]{Items: []*domain.JSONSchema{v1, v2}}, nil).Times(1),
	)

	userV1 := &domain.User{
		ProjectID: "proj", SchemaURL: "https://s/v1", ID: "u1",
		Attributes: domain.AttributesFromMap(map[string]any{"email": "ada@example.com"}),
	}
	refs, err := resolver.ResolveRefsForUsers(t.Context(), "proj", []*domain.User{userV1})
	require.NoError(t, err)
	assert.Equal(t, "ada@example.com", refs["u1"].Identifier)

	refs, err = resolver.ResolveRefsForUsers(t.Context(), "proj", []*domain.User{userV1})
	require.NoError(t, err)
	assert.Equal(t, "ada@example.com", refs["u1"].Identifier)

	userV2 := &domain.User{
		ProjectID: "proj", SchemaURL: "https://s/v2", ID: "u2",
		Attributes: domain.AttributesFromMap(map[string]any{"username": "grace"}),
	}
	refs, err = resolver.ResolveRefsForUsers(t.Context(), "proj", []*domain.User{userV2})
	require.NoError(t, err)
	assert.Equal(t, "grace", refs["u2"].Identifier)

	// Subsequent ResolveUserRefs reuses the refreshed cache without calling ListJSONSchemas again.
	stmts.EXPECT().ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(&database.ListResult[*domain.User]{Items: []*domain.User{userV2}}, nil).Times(1)
	refs, err = resolver.ResolveUserRefs(t.Context(), "proj", []string{"u2"})
	require.NoError(t, err)
	assert.Equal(t, "grace", refs["u2"].Identifier)
}

func TestStatementsUserRefResolver_MissingSchemaURLReloadsOnce(t *testing.T) {
	ctrl := gomock.NewController(t)
	pool := mocks.NewMockPool(ctrl)
	stmts := mocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()

	schemaCache, err := cache.NewMeteredLRU[string, service.ProjectUserSchemas](cache.NameUserSchemaDesignations, 16)
	require.NoError(t, err)
	resolver := service.StatementsUserRefResolver{Pool: service.NewPool(pool), Cache: schemaCache}

	v1 := &domain.JSONSchema{
		ProjectID:  "proj",
		RevisionID: "https://s/v1",
		Kind:       domain.JSONSchemaKindUserSchema,
		Schema:     []byte(`{"x-identifier":"email"}`),
	}
	// An imported user's placeholder schema is stored with kind unknown, so
	// the user-schema listing never returns it.
	imported := &domain.User{ProjectID: "proj", SchemaURL: "https://s/imported", ID: "u_imp"}

	// The first call loads the schemas cold; the URL is missing and is
	// remembered, so neither later call lists the schemas again.
	stmts.EXPECT().ListJSONSchemas(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(&database.ListResult[*domain.JSONSchema]{Items: []*domain.JSONSchema{v1}}, nil).Times(1)
	for range 3 {
		refs, err := resolver.ResolveRefsForUsers(t.Context(), "proj", []*domain.User{imported})
		require.NoError(t, err)
		assert.Equal(t, "u_imp", refs["u_imp"].UserID)
	}

	// ResolveUserRefs lists the users once: the snapshot is cached and the
	// URL is known to be absent, so there is no reload and no second list.
	stmts.EXPECT().ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(&database.ListResult[*domain.User]{Items: []*domain.User{imported}}, nil).Times(1)
	refs, err := resolver.ResolveUserRefs(t.Context(), "proj", []string{"u_imp"})
	require.NoError(t, err)
	assert.Equal(t, "u_imp", refs["u_imp"].UserID)
}

// A cold ResolveUserRefs loads the schemas before it lists the users, so a
// schema published in between must not be remembered as absent: the next
// call reloads once and resolves the user through it.
func TestStatementsUserRefResolver_ColdLoadDoesNotMarkAbsent(t *testing.T) {
	ctrl := gomock.NewController(t)
	pool := mocks.NewMockPool(ctrl)
	stmts := mocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()

	schemaCache, err := cache.NewMeteredLRU[string, service.ProjectUserSchemas](cache.NameUserSchemaDesignations, 16)
	require.NoError(t, err)
	resolver := service.StatementsUserRefResolver{Pool: service.NewPool(pool), Cache: schemaCache}

	fresh := &domain.JSONSchema{
		ProjectID:  "proj",
		RevisionID: "https://s/new",
		Kind:       domain.JSONSchemaKindUserSchema,
		Schema:     []byte(`{"x-identifier":"email"}`),
	}
	user := &domain.User{
		ProjectID: "proj", SchemaURL: "https://s/new", ID: "u1",
		Attributes: domain.AttributesFromMap(map[string]any{"email": "ada@example.com"}),
	}
	gomock.InOrder(
		// Cold load: the schema is not published yet.
		stmts.EXPECT().ListJSONSchemas(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(&database.ListResult[*domain.JSONSchema]{}, nil).Times(1),
		// The next call's cache hit misses the URL and reloads.
		stmts.EXPECT().ListJSONSchemas(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(&database.ListResult[*domain.JSONSchema]{Items: []*domain.JSONSchema{fresh}}, nil).Times(1),
	)
	stmts.EXPECT().ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(&database.ListResult[*domain.User]{Items: []*domain.User{user}}, nil).Times(3)

	refs, err := resolver.ResolveUserRefs(t.Context(), "proj", []string{"u1"})
	require.NoError(t, err)
	assert.Empty(t, refs["u1"].Identifier)

	refs, err = resolver.ResolveUserRefs(t.Context(), "proj", []string{"u1"})
	require.NoError(t, err)
	assert.Equal(t, "ada@example.com", refs["u1"].Identifier)
}
