package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/crypto"
	cryptomock "github.com/zitadel/nextgen/internal/crypto/mock"
	"github.com/zitadel/nextgen/internal/domain"
	domainmock "github.com/zitadel/nextgen/internal/domain/mock"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
	v2user "github.com/zitadel/nextgen/internal/storage/user"
)

func TestUserService_ListUsers_ValidationErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   service.ListUsersInput
		wantErr error
	}{
		{
			name: "unknown filter field is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "owner", Operation: "equals", Value: "x"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "unknown sort field is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Sorting:   &service.Sorting{Field: "owner", Direction: "asc"},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "unknown sort direction is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Sorting:   &service.Sorting{Field: "created_at", Direction: "sideways"},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "non-string id value is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "id", Operation: "equals", Value: 42}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "ordering operation on schema is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "schema", Operation: "greater_than", Value: "sch_1"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "not_equals on id not implemented",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "id", Operation: "not_equals", Value: "usr_1"}},
			},
			wantErr: domain.ErrNotImplemented(),
		},
		{
			name: "unknown status value is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "status", Operation: "equals", Value: "retired"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "contains on status is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "status", Operation: "contains", Value: "act"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "not_equals on status not implemented",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "status", Operation: "not_equals", Value: "active"}},
			},
			wantErr: domain.ErrNotImplemented(),
		},
		{
			// The column is null for self-owned users and `= NULL` matches
			// nothing, so a null value must be refused rather than silently
			// returning an empty page.
			name: "null lifecycle owner value is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "lifecycle_owner_team_id", Operation: "equals", Value: nil}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "identifier cannot be sorted by",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Sorting:   &service.Sorting{Field: "identifier", Direction: "asc"},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "ordering operation on identifier is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "identifier", Operation: "less_than", Value: "alex"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "not_contains on identifier is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "identifier", Operation: "not_contains", Value: "alex"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			// No index serves a substring match, so it is not offered.
			name: "contains on identifier is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "identifier", Operation: "contains", Value: "alex"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "starts_with on a field other than identifier is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "id", Operation: "starts_with", Value: "user_"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			// A search comes back in the order of the search index.
			name: "sorting with an identifier filter is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "identifier", Operation: "starts_with", Value: "alex"}},
				Sorting:   &service.Sorting{Field: "created_at", Direction: "desc"},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "a second identifier filter is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters: []service.Filter{
					{Field: "identifier", Operation: "starts_with", Value: "alex"},
					{Field: "identifier", Operation: "starts_with", Value: "ben"},
				},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "an identifier value longer than the search text is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "identifier", Operation: "starts_with", Value: strings.Repeat("a", domain.SearchTextMaxRunes+1)}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "equals on identifier is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "identifier", Operation: "equals", Value: "alex"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "not_equals on identifier is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "identifier", Operation: "not_equals", Value: "alex"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "NUL byte in an identifier value is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "identifier", Operation: "starts_with", Value: "a\x00b"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "NUL byte in an id value is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "id", Operation: "contains", Value: "a\x00b"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "invalid UTF-8 in a filter value is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "id", Operation: "equals", Value: "a\xffb"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "non-string identifier value is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "identifier", Operation: "starts_with", Value: 42}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			// As a prefix it would select every user with an identifier.
			name: "empty identifier value is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "identifier", Operation: "starts_with", Value: ""}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "team_id cannot be sorted by",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Sorting:   &service.Sorting{Field: "team_id", Direction: "asc"},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			// The storage option holds one team and filters are ANDed, so a
			// second value would silently win over the first.
			name: "team_id given twice is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters: []service.Filter{
					{Field: "team_id", Operation: "equals", Value: "team_1"},
					{Field: "team_id", Operation: "equals", Value: "team_2"},
				},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "schema_object_type cannot be sorted by",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Sorting:   &service.Sorting{Field: "schema_object_type", Direction: "asc"},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "ordering operation on schema_object_type is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "schema_object_type", Operation: "less_than", Value: "consumer"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "non-string schema_object_type value is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "schema_object_type", Operation: "equals", Value: 42}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "not_contains on schema not implemented",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "schema", Operation: "not_contains", Value: "v1"}},
			},
			wantErr: domain.ErrNotImplemented(),
		},
		{
			name: "contains on team_id is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "team_id", Operation: "contains", Value: "team_"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "non-string team_id value is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "team_id", Operation: "equals", Value: 42}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "unparseable created_at value is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "created_at", Operation: "equals", Value: "not-a-time"}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
		{
			name: "non-string created_at value is invalid",
			input: service.ListUsersInput{
				ProjectID: "proj_1",
				Filters:   []service.Filter{{Field: "created_at", Operation: "equals", Value: 42}},
			},
			wantErr: domain.ErrRequestInvalid(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// Validation fails before storage is reached, so no ListUsers
			// expectation is set and gomock would flag an unexpected call.
			svc, _ := newMockedUserService(t)

			out, err := svc.ListUsers(t.Context(), tc.input)
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, out)
		})
	}
}

func TestUserService_ListUsers_TranslatesQuery(t *testing.T) {
	t.Parallel()

	t.Run("defaults to created_at desc with id as tiebreaker", func(t *testing.T) {
		t.Parallel()

		svc, stmts := newMockedUserService(t)
		var got *database.ListOptions[domain.UserField]
		stmts.EXPECT().
			ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, opts *database.ListOptions[domain.UserField], _ service.UserQueryOptions) (*database.ListResult[*domain.User], error) {
				got = opts
				return &database.ListResult[*domain.User]{}, nil
			})

		_, err := svc.ListUsers(t.Context(), service.ListUsersInput{ProjectID: "proj_1"})
		require.NoError(t, err)

		require.Equal(t, database.OrderDesc, got.Pagination.OrderBy.Direction)
		require.Len(t, got.Pagination.OrderBy.Columns, 2)
		assert.Equal(t, domain.UserFieldCreatedAt, got.Pagination.OrderBy.Columns[0].Field())
		assert.Equal(t, domain.UserFieldID, got.Pagination.OrderBy.Columns[1].Field())
	})

	t.Run("sorting overrides the default and keeps the id tiebreaker", func(t *testing.T) {
		t.Parallel()

		svc, stmts := newMockedUserService(t)
		var got *database.ListOptions[domain.UserField]
		stmts.EXPECT().
			ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, opts *database.ListOptions[domain.UserField], _ service.UserQueryOptions) (*database.ListResult[*domain.User], error) {
				got = opts
				return &database.ListResult[*domain.User]{}, nil
			})

		_, err := svc.ListUsers(t.Context(), service.ListUsersInput{
			ProjectID: "proj_1",
			Sorting:   &service.Sorting{Field: "status", Direction: "asc"},
		})
		require.NoError(t, err)

		require.Equal(t, database.OrderAsc, got.Pagination.OrderBy.Direction)
		require.Len(t, got.Pagination.OrderBy.Columns, 2)
		assert.Equal(t, domain.UserFieldStatus, got.Pagination.OrderBy.Columns[0].Field())
		assert.Equal(t, domain.UserFieldID, got.Pagination.OrderBy.Columns[1].Field())
	})

	t.Run("every filter field maps and reaches storage", func(t *testing.T) {
		t.Parallel()

		svc, stmts := newMockedUserService(t)
		stmts.EXPECT().
			ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(&database.ListResult[*domain.User]{}, nil)

		_, err := svc.ListUsers(t.Context(), service.ListUsersInput{
			ProjectID: "proj_1",
			Filters: []service.Filter{
				{Field: "created_at", Operation: "greater_than", Value: time.Now().UTC().Format(time.RFC3339)},
				{Field: "id", Operation: "equals", Value: "usr_1"},
				{Field: "schema", Operation: "contains", Value: "sch_"},
				{Field: "schema_object_type", Operation: "equals", Value: "consumer"},
				{Field: "status", Operation: "equals", Value: "active"},
				{Field: "team_id", Operation: "equals", Value: "team_1"},
				{Field: "lifecycle_owner_team_id", Operation: "equals", Value: "team_2"},
			},
		})
		require.NoError(t, err)
	})

	// Membership is not a column on the user, so it must not become a
	// database.Filter — it reaches storage as the EXISTS option instead.
	t.Run("team_id reaches storage as a query option, not a filter", func(t *testing.T) {
		t.Parallel()

		svc, stmts := newMockedUserService(t)
		var gotOpts service.UserQueryOptions
		var gotList *database.ListOptions[domain.UserField]
		stmts.EXPECT().
			ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, opts *database.ListOptions[domain.UserField], q service.UserQueryOptions) (*database.ListResult[*domain.User], error) {
				gotList = opts
				gotOpts = q
				return &database.ListResult[*domain.User]{}, nil
			})

		_, err := svc.ListUsers(t.Context(), service.ListUsersInput{
			ProjectID: "proj_1",
			Filters:   []service.Filter{{Field: "team_id", Operation: "equals", Value: "team_1"}},
		})
		require.NoError(t, err)

		require.NotNil(t, gotOpts.MembershipTeamID)
		assert.Equal(t, "team_1", *gotOpts.MembershipTeamID)
		// Only the implicit project predicate is left on the row filter.
		assert.NotNil(t, gotList.Filter)
	})

	t.Run("schema and object type filters compile to row filters", func(t *testing.T) {
		t.Parallel()

		svc, stmts := newMockedUserService(t)
		var got *database.ListOptions[domain.UserField]
		stmts.EXPECT().
			ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, opts *database.ListOptions[domain.UserField], _ service.UserQueryOptions) (*database.ListResult[*domain.User], error) {
				got = opts
				return &database.ListResult[*domain.User]{}, nil
			})

		_, err := svc.ListUsers(t.Context(), service.ListUsersInput{
			ProjectID: "proj_1",
			Filters: []service.Filter{
				{Field: "schema_object_type", Operation: "contains", Value: "consum"},
				{Field: "schema_object_type", Operation: "not_equals", Value: "business"},
				{Field: "schema", Operation: "not_equals", Value: "https://example.test/consumer-v2.json"},
			},
		})
		require.NoError(t, err)

		objectType := database.Col(domain.UserFieldSchemaObjectType)
		assert.Equal(t, database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), "proj_1"),
			database.StringContainsFold(objectType, "consum"),
			database.Not[domain.UserField](database.StringEqual(objectType, "business")),
			database.Not[domain.UserField](database.StringEqual(database.Col(domain.UserFieldSchemaURL), "https://example.test/consumer-v2.json")),
		), got.Filter)
	})

	t.Run("no membership filter leaves the query option unset", func(t *testing.T) {
		t.Parallel()

		svc, stmts := newMockedUserService(t)
		var gotOpts service.UserQueryOptions
		stmts.EXPECT().
			ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, _ *database.ListOptions[domain.UserField], q service.UserQueryOptions) (*database.ListResult[*domain.User], error) {
				gotOpts = q
				return &database.ListResult[*domain.User]{}, nil
			})

		_, err := svc.ListUsers(t.Context(), service.ListUsersInput{ProjectID: "proj_1"})
		require.NoError(t, err)

		assert.Nil(t, gotOpts.MembershipTeamID)
	})
}

// A patch that loses the race re-merges against the interleaved write
// (last-write-wins) instead of clobbering it: the stale statement result
// triggers a fresh read, and the second write carries the interleaved change.
func TestUserService_PatchUser_LastWriteWinsRetry(t *testing.T) {
	t.Parallel()

	const schemaJSON = `{
		"type": "object",
		"properties": {
			"email": {"type": "string"},
			"givenName": {"type": "string"}
		}
	}`
	firstRead := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	secondRead := firstRead.Add(time.Second)
	storedUser := func(updatedAt time.Time, email string) *domain.User {
		return &domain.User{
			ProjectID: "proj_1",
			SchemaURL: "https://example.test/schema.json",
			ID:        "user_1",
			Metadata:  domain.UserMetadata{UpdatedAt: updatedAt},
			Attributes: domain.Attributes{
				{Key: "email", Value: email},
				{Key: "givenName", Value: "Alice"},
			},
		}
	}

	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, tx func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return tx(ctx, statementer)
		},
	).AnyTimes()
	statementer.EXPECT().Statements().Return(stmts).AnyTimes()
	stmts.EXPECT().ListJSONSchemas(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(&database.ListResult[*domain.JSONSchema]{}, nil).AnyTimes()
	stmts.EXPECT().GetUserUniqueAttributeScopes(gomock.Any(), "proj_1", "user_1").
		Return(map[domain.AttributeKey]string{}, nil).AnyTimes()
	// The successful attempt emits user.updated (#877); the payload is asserted
	// in TestPatchUserAction_EventPayloadAttributeKeys, not here.
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()

	schemaStore := domainmock.NewMockJSONSchemaStore(ctrl)
	schemaStore.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj_1", "https://example.test/schema.json").
		Return(&domain.JSONSchema{
			ProjectID: "proj_1",
			URL:       "https://example.test/schema.json",
			Schema:    []byte(schemaJSON),
		}, nil).Times(2)

	gomock.InOrder(
		stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(storedUser(firstRead, "alice@example.com"), nil),
		stmts.EXPECT().PatchUser(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, patch *domain.PatchUser) error {
				assert.Equal(t, firstRead, patch.ExpectedUpdatedAt)
				return database.NewNoRowFoundError(nil)
			},
		),
		// The retry reads the interleaved writer's state (a new email).
		stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(storedUser(secondRead, "moved@example.com"), nil),
		stmts.EXPECT().PatchUser(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, patch *domain.PatchUser) error {
				assert.Equal(t, secondRead, patch.ExpectedUpdatedAt)
				email, ok := patch.Attributes.Get("email")
				require.True(t, ok)
				assert.Equal(t, "moved@example.com", email.Value, "the re-merge must keep the interleaved write")
				name, ok := patch.Attributes.Get("givenName")
				require.True(t, ok)
				assert.Equal(t, "Alicia", name.Value)
				return nil
			},
		),
		// Read-back for the response.
		stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(storedUser(secondRead.Add(time.Second), "moved@example.com"), nil),
	)

	svcPool := service.NewPool(pool)
	svc := service.NewUserService(svcPool, schemaStore, nil, nil, service.StatementsUserRefResolver{Pool: svcPool}, domain.BuiltinSchemaBases{})

	got, err := svc.PatchUser(t.Context(), service.PatchUserInput{
		ProjectID:  "proj_1",
		UserID:     "user_1",
		Attributes: map[string]any{"givenName": "Alicia"},
	})
	require.NoError(t, err)
	require.NotNil(t, got)
}

// When every retry loses the race, the caller gets a 409-mapped conflict,
// not the stale guard's row-not-found: a 404 would claim the user is gone
// while it demonstrably exists.
func TestUserService_PatchUser_ConflictAfterRetriesExhausted(t *testing.T) {
	t.Parallel()

	const schemaJSON = `{"type": "object", "properties": {"givenName": {"type": "string"}}}`

	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, tx func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return tx(ctx, statementer)
		},
	).AnyTimes()
	statementer.EXPECT().Statements().Return(stmts).AnyTimes()

	schemaStore := domainmock.NewMockJSONSchemaStore(ctrl)
	schemaStore.EXPECT().GetJSONSchemaByID(gomock.Any(), gomock.Any(), "https://example.test/schema.json").
		Return(&domain.JSONSchema{URL: "https://example.test/schema.json", Schema: []byte(schemaJSON)}, nil).AnyTimes()
	stmts.EXPECT().GetUserUniqueAttributeScopes(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(map[domain.AttributeKey]string{}, nil).AnyTimes()

	stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(&domain.User{
			ProjectID:  "proj_1",
			SchemaURL:  "https://example.test/schema.json",
			ID:         "user_1",
			Attributes: domain.Attributes{{Key: "givenName", Value: "Alice"}},
		}, nil).Times(3)
	stmts.EXPECT().PatchUser(gomock.Any(), gomock.Any()).
		Return(database.NewNoRowFoundError(nil)).Times(3)

	svcPool := service.NewPool(pool)
	svc := service.NewUserService(svcPool, schemaStore, nil, nil, service.StatementsUserRefResolver{Pool: svcPool}, domain.BuiltinSchemaBases{})

	_, err := svc.PatchUser(t.Context(), service.PatchUserInput{
		ProjectID:  "proj_1",
		UserID:     "user_1",
		Attributes: map[string]any{"givenName": "Alicia"},
	})
	require.ErrorIs(t, err, domain.ErrUserConflict())
}

func TestUserService_PatchUser_EmptyPatchRefused(t *testing.T) {
	t.Parallel()

	svc, _ := newMockedUserService(t)
	_, err := svc.PatchUser(t.Context(), service.PatchUserInput{ProjectID: "proj_1", UserID: "user_1"})
	require.ErrorIs(t, err, domain.ErrUserInvalid())
}

// A patch naming a schema of another objectType is refused before the write
// transaction opens, so the user keeps both its attributes and its schema.
func TestUserService_PatchUser_OtherLogicalSchemaRefused(t *testing.T) {
	t.Parallel()

	const schemaJSON = `{"type": "object", "properties": {"givenName": {"type": "string"}}}`

	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	// No Transaction, PatchUser or InsertEvent expectation: reaching any of
	// them fails the test.

	stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(&domain.User{
			ProjectID:  "proj_1",
			SchemaURL:  "https://example.test/human.json",
			ID:         "user_1",
			Attributes: domain.Attributes{{Key: "givenName", Value: "Alice"}},
		}, nil)
	stmts.EXPECT().GetUserUniqueAttributeScopes(gomock.Any(), "proj_1", "user_1").
		Return(map[domain.AttributeKey]string{}, nil)

	schemaStore := domainmock.NewMockJSONSchemaStore(ctrl)
	schemaStore.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj_1", "https://example.test/human.json").
		Return(&domain.JSONSchema{
			ProjectID:  "proj_1",
			URL:        "https://example.test/human.json",
			ObjectType: new("human-user"),
			Schema:     []byte(schemaJSON),
		}, nil)
	schemaStore.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj_1", "https://example.test/machine.json").
		Return(&domain.JSONSchema{
			ProjectID:  "proj_1",
			URL:        "https://example.test/machine.json",
			ObjectType: new("machine-user"),
			Schema:     []byte(schemaJSON),
		}, nil)

	svcPool := service.NewPool(pool)
	svc := service.NewUserService(svcPool, schemaStore, nil, nil, service.StatementsUserRefResolver{Pool: svcPool}, domain.BuiltinSchemaBases{})

	_, err := svc.PatchUser(t.Context(), service.PatchUserInput{
		ProjectID: "proj_1",
		UserID:    "user_1",
		SchemaURL: new("https://example.test/machine.json"),
	})
	require.ErrorIs(t, err, domain.ErrUserInvalid())
}

// The read is pinned to the caller's own record and the schema it points at:
// identity and project come from Self, never from the request.
func TestUserService_GetMyUserSchema(t *testing.T) {
	t.Parallel()

	svc, stmts := newMockedUserService(t)
	self, err := domain.SelfFromSession(&domain.Token{ProjectID: "proj_1", UserID: "user_1"}, time.Now())
	require.NoError(t, err)
	stmts.EXPECT().GetUser(gomock.Any(), database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), "proj_1"),
		database.Equal(database.Col(domain.UserFieldID), "user_1"),
	), gomock.Any()).Return(&domain.User{ProjectID: "proj_1", ID: "user_1", SchemaURL: "https://example.test/schema.json"}, nil)
	stmts.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj_1", "https://example.test/schema.json").
		Return(&domain.JSONSchema{ProjectID: "proj_1", URL: "https://example.test/schema.json"}, nil)

	schema, err := svc.GetMyUserSchema(t.Context(), service.GetMyUserInput{Self: self})
	require.NoError(t, err)
	assert.Equal(t, "https://example.test/schema.json", schema.URL)
}

func newMockedUserService(t *testing.T) (service.UserService, *servicemocks.MockAllStatements) {
	t.Helper()

	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	// Ref resolution lists the project's schemas on every read path; an empty
	// listing resolves every user to a bare id ref without further queries.
	stmts.EXPECT().ListJSONSchemas(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(&database.ListResult[*domain.JSONSchema]{}, nil).AnyTimes()

	svcPool := service.NewPool(pool)
	return service.NewUserService(svcPool, nil, nil, nil, service.StatementsUserRefResolver{Pool: svcPool}, domain.BuiltinSchemaBases{}), stmts
}

// An identifier lives under a different property per schema, and each revision's
// own designation governs its users, so the search has one arm per property,
// counted only for the users on the schemas that designate it.
func TestUserService_ListUsers_IdentifierFilter(t *testing.T) {
	t.Parallel()

	schemaCol := database.Col(domain.UserFieldSchemaURL)
	schema := func(url, identifier string) *domain.JSONSchema {
		return &domain.JSONSchema{URL: url, Schema: []byte(`{"x-identifier":"` + identifier + `"}`)}
	}

	t.Run("starts_with searches each designated property in the order of the search index", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		pool := servicemocks.NewMockPool(ctrl)
		stmts := servicemocks.NewMockAllStatements(ctrl)
		pool.EXPECT().Statements().Return(stmts).AnyTimes()
		// A caller allowed part of the project still needs every schema's
		// designation, but only the users its grants cover: the schema read
		// is unrestricted and the users read keeps the caller's filter.
		callerFilter := service.AuthzListFilter{ResourceKind: domain.ResourceKindUser}
		stmts.EXPECT().ListJSONSchemas(gomock.Cond(func(ctx context.Context) bool {
			return service.AuthzListUnrestricted(ctx)
		}), gomock.Any(), gomock.Any()).
			Return(&database.ListResult[*domain.JSONSchema]{Items: []*domain.JSONSchema{
				schema("https://example.test/a-v1", "email"),
				schema("https://example.test/a-v2", "email"),
				schema("https://example.test/b", "username"),
				{URL: "https://example.test/undesignated", Schema: []byte(`{}`)},
			}}, nil).AnyTimes()
		svcPool := service.NewPool(pool)
		svc := service.NewUserService(svcPool, nil, nil, nil, service.StatementsUserRefResolver{Pool: svcPool}, domain.BuiltinSchemaBases{})

		var (
			got     *database.ListOptions[domain.UserField]
			gotOpts service.UserQueryOptions
		)
		stmts.EXPECT().
			ListUsers(gomock.Cond(func(ctx context.Context) bool {
				filter, ok := service.AuthzListFilterFromContext(ctx)
				return ok && filter.ResourceKind == callerFilter.ResourceKind
			}), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, opts *database.ListOptions[domain.UserField], queryOpts service.UserQueryOptions) (*database.ListResult[*domain.User], error) {
				got, gotOpts = opts, queryOpts
				return &database.ListResult[*domain.User]{}, nil
			})

		_, err := svc.ListUsers(service.WithAuthzListFilter(t.Context(), callerFilter), service.ListUsersInput{
			ProjectID: "proj_1",
			Filters:   []service.Filter{{Field: "identifier", Operation: "starts_with", Value: "Alex@Example.com"}},
		})
		require.NoError(t, err)
		assert.Equal(t, database.And[domain.UserField](database.Equal(database.Col(domain.UserFieldProjectID), "proj_1")), got.Filter)
		assert.Equal(t, v2user.SearchOrder(), got.Pagination.OrderBy)
		// The term is folded as the stored text is, so the two compare alike.
		assert.Equal(t, &service.UserSearch{
			ProjectID: "proj_1",
			Prefix:    "alex@example.com",
			Arms: []service.UserSearchArm{
				{Key: "email", Users: database.Or(database.Equal(schemaCol, "https://example.test/a-v1"), database.Equal(schemaCol, "https://example.test/a-v2"))},
				{Key: "username", Users: database.Or[domain.UserField](database.Equal(schemaCol, "https://example.test/b"))},
			},
		}, gotOpts.Search)
	})

	// The read still runs, carrying the page token storage validates.
	t.Run("no designating schema searches no property through the read", func(t *testing.T) {
		t.Parallel()

		svc, stmts := newMockedUserService(t)
		var (
			got     *database.ListOptions[domain.UserField]
			gotOpts service.UserQueryOptions
		)
		stmts.EXPECT().
			ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, opts *database.ListOptions[domain.UserField], queryOpts service.UserQueryOptions) (*database.ListResult[*domain.User], error) {
				got, gotOpts = opts, queryOpts
				return &database.ListResult[*domain.User]{}, nil
			})

		_, err := svc.ListUsers(t.Context(), service.ListUsersInput{
			ProjectID: "proj_1",
			PageToken: "token",
			Filters:   []service.Filter{{Field: "identifier", Operation: "starts_with", Value: "alex"}},
		})
		require.NoError(t, err)
		assert.Equal(t, &service.UserSearch{ProjectID: "proj_1", Prefix: "alex", Arms: []service.UserSearchArm{}}, gotOpts.Search)
		assert.Equal(t, []byte("token"), got.Pagination.Cursor)
	})

	// With no designation, what else the request asks for is still validated,
	// wherever the identifier filter stands.
	invalid := []struct {
		name  string
		input service.ListUsersInput
	}{
		{"unknown filter after", service.ListUsersInput{Filters: []service.Filter{
			{Field: "identifier", Operation: "starts_with", Value: "x"},
			{Field: "nope", Operation: "equals", Value: "bogus"},
		}}},
		{"unknown filter before", service.ListUsersInput{Filters: []service.Filter{
			{Field: "nope", Operation: "equals", Value: "bogus"},
			{Field: "identifier", Operation: "starts_with", Value: "x"},
		}}},
		{"unknown sort", service.ListUsersInput{
			Filters: []service.Filter{{Field: "identifier", Operation: "starts_with", Value: "x"}},
			Sorting: &service.Sorting{Field: "nope", Direction: "asc"},
		}},
	}
	for _, tc := range invalid {
		t.Run("no designating schema still refuses "+tc.name, func(t *testing.T) {
			t.Parallel()

			svc, _ := newMockedUserService(t)
			tc.input.ProjectID = "proj_1"
			_, err := svc.ListUsers(t.Context(), tc.input)
			require.ErrorIs(t, err, domain.ErrRequestInvalid())
		})
	}
}

// A `schema` equality on a built-in schema's `$id` must match the users
// stored under any of its bases, and an inequality must exclude all of them: a user created by naming one base is stored
// under the base the project holds the row at.
func TestUserService_ListUsers_SchemaFilterCoversEveryBuiltinBase(t *testing.T) {
	t.Parallel()

	bases := domain.NewBuiltinSchemaBases("https://schemas.test/builtin/v1", "https://schemas.test/builtin/v0")
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	stmts.EXPECT().ListJSONSchemas(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(&database.ListResult[*domain.JSONSchema]{}, nil).AnyTimes()
	svcPool := service.NewPool(pool)
	svc := service.NewUserService(svcPool, nil, nil, nil, service.StatementsUserRefResolver{Pool: svcPool}, bases)

	var gotList *database.ListOptions[domain.UserField]
	stmts.EXPECT().
		ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, opts *database.ListOptions[domain.UserField], _ service.UserQueryOptions) (*database.ListResult[*domain.User], error) {
			gotList = opts
			return &database.ListResult[*domain.User]{}, nil
		}).Times(3)

	_, err := svc.ListUsers(t.Context(), service.ListUsersInput{
		ProjectID: "proj_1",
		Filters:   []service.Filter{{Field: "schema", Operation: "equals", Value: "https://schemas.test/builtin/v0/default-human-user.json"}},
	})
	require.NoError(t, err)

	and, ok := gotList.Filter.(database.AndFilter[domain.UserField])
	require.True(t, ok, "%T", gotList.Filter)
	require.Len(t, and.Filters, 2)
	or, ok := and.Filters[1].(database.OrFilter[domain.UserField])
	require.True(t, ok, "%T", and.Filters[1])
	var spellings []string
	for _, f := range or.Filters {
		s, ok := f.(*database.StringFilter[domain.UserField])
		require.True(t, ok, "%T", f)
		assert.Equal(t, domain.UserFieldSchemaURL, s.Column.Field())
		assert.Equal(t, database.StringMatchEqual, s.Match)
		spellings = append(spellings, s.Value)
	}
	assert.ElementsMatch(t, []string{
		"https://schemas.test/builtin/v0/default-human-user.json",
		"https://schemas.test/builtin/v1/default-human-user.json",
	}, spellings)

	// not_equals excludes the same spellings equals includes.
	_, err = svc.ListUsers(t.Context(), service.ListUsersInput{
		ProjectID: "proj_1",
		Filters:   []service.Filter{{Field: "schema", Operation: "not_equals", Value: "https://schemas.test/builtin/v0/default-human-user.json"}},
	})
	require.NoError(t, err)
	and, ok = gotList.Filter.(database.AndFilter[domain.UserField])
	require.True(t, ok, "%T", gotList.Filter)
	assert.Equal(t, database.Not[domain.UserField](or), and.Filters[1])

	// A schema outside the namespace, or a non-equality, is filtered as written.
	_, err = svc.ListUsers(t.Context(), service.ListUsersInput{
		ProjectID: "proj_1",
		Filters:   []service.Filter{{Field: "schema", Operation: "equals", Value: "sch_1"}},
	})
	require.NoError(t, err)
	and, ok = gotList.Filter.(database.AndFilter[domain.UserField])
	require.True(t, ok)
	_, ok = and.Filters[1].(*database.StringFilter[domain.UserField])
	assert.True(t, ok, "%T", and.Filters[1])
}

const takenAttributesSchema = `{
	"type": "object",
	"properties": {
		"email": {"type": "string", "x-unique": "project"},
		"username": {"type": "string", "x-unique": "team"},
		"givenName": {"type": "string"}
	}
}`

// newTakenAttributesFixture wires a user service whose write collides on a
// unique value. holders answers the unique claim probe per attribute key with the
// id of the user holding it; a key it does not name is free. A non-nil
// lookupErr fails the probe instead.
func newTakenAttributesFixture(t *testing.T, holders map[domain.AttributeKey]string, lookupErr error) (service.UserService, *servicemocks.MockAllStatements) {
	t.Helper()

	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, tx func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return tx(ctx, statementer)
		},
	).AnyTimes()
	statementer.EXPECT().Statements().Return(stmts).AnyTimes()
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	stmts.EXPECT().GetUserUniqueAttributeScopes(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(map[domain.AttributeKey]string{"username": "team_1"}, nil).AnyTimes()

	schemaStore := domainmock.NewMockJSONSchemaStore(ctrl)
	schemaStore.EXPECT().GetJSONSchemaByID(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(&domain.JSONSchema{URL: "https://example.test/schema.json", Schema: []byte(takenAttributesSchema)}, nil).AnyTimes()

	stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(&domain.User{
		// The patch's read of the user it merges into.
		ProjectID:  "proj_1",
		SchemaURL:  "https://example.test/schema.json",
		ID:         "user_1",
		Attributes: domain.Attributes{{Key: "givenName", Value: "Alice"}},
	}, nil).AnyTimes()
	stmts.EXPECT().GetTakenUniqueAttributeKeys(gomock.Any(), "proj_1", gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, _, userID string, claims []service.UniqueAttributeClaim) ([]domain.AttributeKey, error) {
			if lookupErr != nil {
				return nil, lookupErr
			}
			// Each unique attribute of the write is one claim under its
			// unique team scope.
			var taken []domain.AttributeKey
			for _, c := range claims {
				if c.Key == "username" {
					assert.Equal(t, "team_1", c.TeamID)
				} else {
					assert.Empty(t, c.TeamID)
				}
				if holder, ok := holders[c.Key]; ok && holder != userID {
					taken = append(taken, c.Key)
				}
			}
			return taken, nil
		},
	).AnyTimes()

	svcPool := service.NewPool(pool)
	return service.NewUserService(svcPool, schemaStore, nil, nil, service.StatementsUserRefResolver{Pool: svcPool}, domain.BuiltinSchemaBases{}), stmts
}

// A dry run answers what the patch would answer and stops before the
// transaction: the fixture holds no PatchUser, so a write fails the test, and
// the event is emitted only inside that transaction.
func TestUserService_PatchUserDryRun(t *testing.T) {
	t.Parallel()

	t.Run("a valid patch answers the user it would leave", func(t *testing.T) {
		t.Parallel()
		svc, stmts := newTakenAttributesFixture(t, nil, nil)
		stmts.EXPECT().ListJSONSchemas(gomock.Any(), gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.JSONSchema]{}, nil)

		user, err := svc.PatchUser(t.Context(), service.PatchUserInput{
			ProjectID:  "proj_1",
			UserID:     "user_1",
			Attributes: map[string]any{"email": "alice@example.com"},
			DryRun:     true,
		})
		require.NoError(t, err)
		assert.Equal(t, "user_1", user.ID)
		assert.Equal(t, "https://example.test/schema.json", user.SchemaURL)
		attributes, err := user.Attributes.ToMap()
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"email": "alice@example.com", "givenName": "Alice"}, attributes)
	})

	t.Run("an invalid patch answers the real refusal", func(t *testing.T) {
		t.Parallel()
		svc, _ := newTakenAttributesFixture(t, nil, nil)

		_, err := svc.PatchUser(t.Context(), service.PatchUserInput{
			ProjectID:  "proj_1",
			UserID:     "user_1",
			Attributes: map[string]any{"email": 5},
			DryRun:     true,
		})
		require.ErrorIs(t, err, domain.ErrUserAttributesInvalid(nil))
		var derr domain.Error
		require.ErrorAs(t, err, &derr)
		assert.Equal(t, domain.UserAttributesDetails{Keys: []domain.AttributeKey{"email"}}, derr.Details)
	})

	t.Run("a value another user holds now answers the conflict", func(t *testing.T) {
		t.Parallel()
		svc, _ := newTakenAttributesFixture(t, map[domain.AttributeKey]string{
			"email":    "user_1", // the user's own claim
			"username": "user_2",
		}, nil)

		_, err := svc.PatchUser(t.Context(), service.PatchUserInput{
			ProjectID:  "proj_1",
			UserID:     "user_1",
			Attributes: map[string]any{"email": "alice@example.com", "username": "taken"},
			DryRun:     true,
		})
		requireTakenFields(t, err, "username")
	})

	t.Run("a failed lookup is a server fault, not a yes", func(t *testing.T) {
		t.Parallel()
		svc, _ := newTakenAttributesFixture(t, nil, errors.New("database down"))

		_, err := svc.PatchUser(t.Context(), service.PatchUserInput{
			ProjectID:  "proj_1",
			UserID:     "user_1",
			Attributes: map[string]any{"email": "alice@example.com"},
			DryRun:     true,
		})
		require.ErrorIs(t, err, domain.ErrInternal(nil))
	})
}

func requireTakenFields(t *testing.T, err error, keys ...domain.AttributeKey) {
	t.Helper()
	require.ErrorIs(t, err, domain.ErrUserAlreadyExists())
	var derr domain.Error
	require.ErrorAs(t, err, &derr)
	if len(keys) == 0 {
		assert.Nil(t, derr.Details)
		return
	}
	assert.Equal(t, domain.UserAttributesDetails{Keys: keys}, derr.Details)
}

// A uniqueness conflict names the attribute whose value is taken, not the
// user who holds it. A unique value the user being written holds itself, and
// a non-unique attribute, are not named.
func TestUserService_UniquenessConflictNamesTheAttribute(t *testing.T) {
	t.Parallel()
	unique := database.NewUniqueError("zitadel_nextgen.user_attributes", "idx_user_attributes_unique", nil)

	t.Run("create", func(t *testing.T) {
		t.Parallel()
		svc, stmts := newTakenAttributesFixture(t, map[domain.AttributeKey]string{"email": "user_2"}, nil)
		stmts.EXPECT().LockActiveTeam(gomock.Any(), "proj_1", "team_1").Return(nil)
		stmts.EXPECT().CreateUser(gomock.Any(), gomock.Any()).Return(unique)

		_, err := svc.CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  "proj_1",
			TeamID:     new("team_1"),
			SchemaURL:  "https://example.test/schema.json",
			Attributes: map[string]any{"email": "taken@example.com", "username": "alice", "givenName": "Alice"},
		})
		requireTakenFields(t, err, "email")
	})

	t.Run("patch", func(t *testing.T) {
		t.Parallel()
		svc, stmts := newTakenAttributesFixture(t, map[domain.AttributeKey]string{
			"email":    "user_1", // the user's own claim
			"username": "user_2",
		}, nil)
		stmts.EXPECT().PatchUser(gomock.Any(), gomock.Any()).Return(unique)

		_, err := svc.PatchUser(t.Context(), service.PatchUserInput{
			ProjectID:  "proj_1",
			UserID:     "user_1",
			Attributes: map[string]any{"email": "alice@example.com", "username": "taken"},
		})
		requireTakenFields(t, err, "username")
	})

	t.Run("a value freed since stays unnamed", func(t *testing.T) {
		t.Parallel()
		svc, stmts := newTakenAttributesFixture(t, nil, nil)
		stmts.EXPECT().PatchUser(gomock.Any(), gomock.Any()).Return(unique)

		_, err := svc.PatchUser(t.Context(), service.PatchUserInput{
			ProjectID:  "proj_1",
			UserID:     "user_1",
			Attributes: map[string]any{"email": "alice@example.com"},
		})
		requireTakenFields(t, err)
	})

	t.Run("a failed lookup stays unnamed", func(t *testing.T) {
		t.Parallel()
		svc, stmts := newTakenAttributesFixture(t, nil, database.NewUnavailableError(nil))
		stmts.EXPECT().CreateUser(gomock.Any(), gomock.Any()).Return(unique)

		_, err := svc.CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  "proj_1",
			SchemaURL:  "https://example.test/schema.json",
			Attributes: map[string]any{"email": "taken@example.com"},
		})
		requireTakenFields(t, err)
	})
}

// TestCreateUserAction_LifecycleOwner holds creating a user under a team's
// lifecycle (ADR 024): the team is locked active in the create's transaction,
// the user is written owned by it and a member of it, and the event says so.
func TestCreateUserAction_LifecycleOwner(t *testing.T) {
	t.Parallel()

	const (
		schemaURL = "https://example.test/schema.json"
		owner     = "team_owner"
	)
	schemaJSON := []byte(`{"type": "object", "properties": {"email": {"type": "string"}}}`)

	tests := []struct {
		name    string
		team    error
		wantErr error
	}{
		{name: "an active team owns the user and has them as a member"},
		{name: "a team that is not active owns no new user", team: database.NewNoRowFoundError(nil), wantErr: domain.ErrUserInvalid()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			schemaStore := domainmock.NewMockJSONSchemaStore(ctrl)
			schemaStore.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj_1", schemaURL).
				Return(&domain.JSONSchema{ProjectID: "proj_1", URL: schemaURL, Schema: schemaJSON}, nil)
			action := service.NewCreateUserAction(service.CreateUserInput{
				ProjectID:            "proj_1",
				LifecycleOwnerTeamID: new(owner),
				SchemaURL:            schemaURL,
				Attributes:           map[string]any{"email": "alice@example.com"},
			}, schemaStore)
			require.NoError(t, action.Prepare(t.Context()))

			// A refused owner writes neither the user nor an event.
			stmts := servicemocks.NewMockAllStatements(ctrl)
			var created *domain.CreateUser
			var events []*domain.Event
			stmts.EXPECT().LockActiveTeam(gomock.Any(), "proj_1", owner).Return(tt.team)
			if tt.wantErr == nil {
				stmts.EXPECT().CreateUser(gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, u *domain.CreateUser) error {
						created = u
						return nil
					})
				stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, ev *domain.Event) error {
						events = append(events, ev)
						return nil
					}).Times(2)
			}

			err := action.Apply(t.Context(), stmts)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, new(owner), created.LifecycleOwnerTeamID)
			assert.Equal(t, new(owner), created.InitialMembershipTeamID)

			// The create, then the membership it inserted.
			require.Len(t, events, 2)
			assert.Equal(t, domain.EventTypeUserCreated, events[0].EventType)
			var payload domain.UserCreatedPayload
			require.NoError(t, json.Unmarshal(events[0].Payload, &payload))
			assert.Equal(t, owner, payload.LifecycleOwnerTeamID)
			assert.Equal(t, domain.EventTypeTeamMembershipUpdated, events[1].EventType)
			assert.Equal(t, new(owner), events[1].EntityID)
		})
	}
}

// A user created into a team that is not active is refused, as for a
// lifecycle owner, but the message names team_id.
func TestCreateUserAction_TeamThatIsNotActive(t *testing.T) {
	t.Parallel()
	const schemaURL = "https://example.test/schema.json"
	ctrl := gomock.NewController(t)
	schemaStore := domainmock.NewMockJSONSchemaStore(ctrl)
	schemaStore.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj_1", schemaURL).
		Return(&domain.JSONSchema{ProjectID: "proj_1", URL: schemaURL, Schema: []byte(`{"type": "object", "properties": {"email": {"type": "string"}}}`)}, nil)
	action := service.NewCreateUserAction(service.CreateUserInput{
		ProjectID:  "proj_1",
		TeamID:     new("team_1"),
		SchemaURL:  schemaURL,
		Attributes: map[string]any{"email": "alice@example.com"},
	}, schemaStore)
	require.NoError(t, action.Prepare(t.Context()))

	// A refused team writes neither the user nor an event.
	stmts := servicemocks.NewMockAllStatements(ctrl)
	stmts.EXPECT().LockActiveTeam(gomock.Any(), "proj_1", "team_1").Return(database.NewNoRowFoundError(nil))

	err := action.Apply(t.Context(), stmts)
	require.ErrorIs(t, err, domain.ErrUserInvalid())
	de, ok := errors.AsType[domain.Error](err)
	require.True(t, ok)
	assert.Equal(t, "team_id names no active team of this project. Use the id of an active team of the project the user is created in.", de.Message)
}

// Deleting a user keeps an admin on every team they administer that other
// active members stay on, as removing them from it would.
func TestDeleteUserAction_KeepsAnAdminOnEveryTeam(t *testing.T) {
	t.Parallel()

	teamAdmin := func(teamID string) *domain.AuthzAssignment {
		return domain.NewTeamRoleAssignment("proj_1", teamID, "user_1", domain.ProjectRoleAdmin)
	}
	tests := []struct {
		name    string
		admins  []string
		members int
		wantErr bool
	}{
		{name: "the last admin while members stay is refused", admins: []string{"user_1"}, members: 2, wantErr: true},
		{name: "the last admin who is the last member is deleted", admins: []string{"user_1"}, members: 1},
		{name: "one of two admins is deleted", admins: []string{"user_1", "user_2"}, members: 3},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).AnyTimes()
			calls := []any{
				stmts.EXPECT().LockUserForDelete(gomock.Any(), "proj_1", "user_1").Return(nil),
				stmts.EXPECT().ListProjectsOwnedThroughMember(gomock.Any(), "user_1", ""),
				stmts.EXPECT().ListAuthzAssignments(gomock.Any(), "proj_1", domain.AuthzPrincipalTypeUser, "user_1", false).
					Return([]*domain.AuthzAssignment{teamAdmin("team_b"), teamAdmin("team_a"), teamAdmin("team_a")}, nil),
				stmts.EXPECT().LockActiveTeamAdmins(gomock.Any(), "proj_1", "team_a").Return([]string{"user_1", "user_3"}, 2, nil),
				stmts.EXPECT().LockActiveTeamAdmins(gomock.Any(), "proj_1", "team_b").Return(tc.admins, tc.members, nil),
			}
			if !tc.wantErr {
				calls = append(calls,
					stmts.EXPECT().LockUserAccess(gomock.Any(), "proj_1", "user_1").Return(&domain.UserAccess{}, nil),
					stmts.EXPECT().EndUserGrants(gomock.Any(), "proj_1", "user_1"),
					stmts.EXPECT().DeleteUserByID(gomock.Any(), "proj_1", "user_1"),
					stmts.EXPECT().ReleasePersonalTeam(gomock.Any(), "proj_1", "user_1"),
					stmts.EXPECT().RevokeAuthzAssignmentsByPrincipal(gomock.Any(), domain.AuthzPrincipalTypeUser, "user_1"),
				)
			}
			gomock.InOrder(calls...)

			err := service.NewDeleteUserAction(service.DeleteUserInput{ProjectID: "proj_1", UserID: "user_1"}).Apply(t.Context(), stmts)
			if tc.wantErr {
				require.ErrorIs(t, err, domain.ErrTeamLastAdmin())
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestDeleteUserAction_RevokesTheUsersGrants(t *testing.T) {
	t.Parallel()

	t.Run("a deleted user loses every grant, each with its own event", func(t *testing.T) {
		t.Parallel()
		ctrl := gomock.NewController(t)
		stmts := servicemocks.NewMockAllStatements(ctrl)
		var events []*domain.Event
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, ev *domain.Event) error {
				events = append(events, ev)
				return nil
			},
		).AnyTimes()
		gomock.InOrder(
			stmts.EXPECT().LockUserForDelete(gomock.Any(), "proj_platform", "user_1").Return(nil),
			stmts.EXPECT().ListProjectsOwnedThroughMember(gomock.Any(), "user_1", ""),
			stmts.EXPECT().ListAuthzAssignments(gomock.Any(), "proj_platform", domain.AuthzPrincipalTypeUser, "user_1", false),
			stmts.EXPECT().LockUserAccess(gomock.Any(), "proj_platform", "user_1").Return(&domain.UserAccess{}, nil),
			stmts.EXPECT().EndUserGrants(gomock.Any(), "proj_platform", "user_1"),
			stmts.EXPECT().DeletePersonalAccessTokensByUserID(gomock.Any(), "proj_platform", "user_1", gomock.Any()),
			stmts.EXPECT().DeleteUserByID(gomock.Any(), "proj_platform", "user_1"),
			// A deleted user's personal team becomes an ordinary one.
			stmts.EXPECT().ReleasePersonalTeam(gomock.Any(), "proj_platform", "user_1"),
			stmts.EXPECT().RevokeAuthzAssignmentsByPrincipal(gomock.Any(), domain.AuthzPrincipalTypeUser, "user_1").
				Return([]*domain.AuthzAssignment{
					{ID: "asgn_a", ProjectID: "proj_a", PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "user_1", Relation: "admin"},
					{ID: "asgn_b", ProjectID: "proj_b", PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "user_1", Relation: "viewer"},
				}, nil),
		)

		action := service.NewDeleteUserAction(service.DeleteUserInput{ProjectID: "proj_platform", UserID: "user_1"})
		action.EndPersonalAccessTokensIn("proj_platform")
		err := action.Apply(t.Context(), stmts)
		require.NoError(t, err)

		require.Len(t, events, 3)
		for i, want := range []struct{ project, entity, relation string }{
			{"proj_a", "asgn_a", "admin"},
			{"proj_b", "asgn_b", "viewer"},
		} {
			assert.Equal(t, domain.EventTypeRoleAssignmentDeleted, events[i].EventType)
			assert.Equal(t, want.project, events[i].ProjectID)
			require.NotNil(t, events[i].EntityID)
			assert.Equal(t, want.entity, *events[i].EntityID)
			var payload domain.RoleAssignmentDeletedPayload
			require.NoError(t, json.Unmarshal(events[i].Payload, &payload))
			assert.Equal(t, domain.RoleAssignmentDeletedPayload{PrincipalType: "user", PrincipalID: "user_1", Role: want.relation}, payload)
		}
		assert.Equal(t, domain.EventTypeUserDeleted, events[2].EventType)
	})

	// What the user could still sign in or act with ends with them, and each
	// ending is recorded with reason user_deleted: their refresh grants and
	// personal access tokens, each session with its tokens, and each team
	// membership that was not removed already.
	t.Run("a deleted user's access ends, each ending with its event", func(t *testing.T) {
		t.Parallel()
		ctrl := gomock.NewController(t)
		stmts := servicemocks.NewMockAllStatements(ctrl)
		var events []*domain.Event
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, ev *domain.Event) error {
				events = append(events, ev)
				return nil
			},
		).AnyTimes()
		gomock.InOrder(
			stmts.EXPECT().LockUserForDelete(gomock.Any(), "proj_1", "user_1").Return(nil),
			stmts.EXPECT().ListProjectsOwnedThroughMember(gomock.Any(), "user_1", ""),
			stmts.EXPECT().ListAuthzAssignments(gomock.Any(), "proj_1", domain.AuthzPrincipalTypeUser, "user_1", false),
			stmts.EXPECT().LockUserAccess(gomock.Any(), "proj_1", "user_1").Return(&domain.UserAccess{
				SessionIDs: []string{"sess_1"},
				TeamIDs:    []string{"team_1"},
			}, nil),
		)
		stmts.EXPECT().EndUserGrants(gomock.Any(), "proj_1", "user_1").Return(int64(2), nil)
		stmts.EXPECT().DeletePersonalAccessTokensByUserID(gomock.Any(), "proj_1", "user_1", gomock.Any()).Return(int64(1), nil)
		stmts.EXPECT().DeleteUserByID(gomock.Any(), "proj_1", "user_1")
		stmts.EXPECT().ReleasePersonalTeam(gomock.Any(), "proj_1", "user_1")
		stmts.EXPECT().RevokeAuthzAssignmentsByPrincipal(gomock.Any(), domain.AuthzPrincipalTypeUser, "user_1")

		action := service.NewDeleteUserAction(service.DeleteUserInput{ProjectID: "proj_1", UserID: "user_1"})
		action.EndPersonalAccessTokensIn("proj_1")
		err := action.Apply(t.Context(), stmts)
		require.NoError(t, err)

		type recorded struct{ eventType, sessionID, payload string }
		var got []recorded
		for _, ev := range events {
			assert.Equal(t, "proj_1", ev.ProjectID)
			require.NotNil(t, ev.UserID, ev.EventType)
			assert.Equal(t, "user_1", *ev.UserID)
			r := recorded{eventType: string(ev.EventType), payload: string(ev.Payload)}
			if ev.SessionID != nil {
				r.sessionID = *ev.SessionID
			}
			got = append(got, r)
		}
		assert.Equal(t, []recorded{
			{"auth.token.revoked", "", `{"reason":"user_deleted","count":2}`},
			{"auth.token.revoked", "", `{"reason":"user_deleted","type":"personal_access_token","count":1}`},
			{"auth.token.revoked", "sess_1", `{"reason":"user_deleted"}`},
			{"session.deleted", "sess_1", `{"reason":"user_deleted"}`},
			{"team.membership.updated", "", `{"user_id":"user_1","team_id":"team_1","status":"removed"}`},
			{"user.deleted", "", `{}`},
		}, got)
	})

	// The revoke is keyed on the user alone, so a delete that matched no user
	// in the caller's project must not reach a same-id user's grants elsewhere.
	t.Run("a user outside the project keeps their grants", func(t *testing.T) {
		t.Parallel()
		ctrl := gomock.NewController(t)
		stmts := servicemocks.NewMockAllStatements(ctrl)
		stmts.EXPECT().LockUserForDelete(gomock.Any(), "proj_other", "user_1").Return(database.NewNoRowFoundError(nil))
		stmts.EXPECT().DeleteUserByID(gomock.Any(), "proj_other", "user_1").Return(database.NewNoRowFoundError(nil))

		err := service.NewDeleteUserAction(service.DeleteUserInput{ProjectID: "proj_other", UserID: "user_1"}).
			Apply(t.Context(), stmts)
		require.NoError(t, err)
	})
}

// A search reads every property a schema designates as identifier or display
// part, and answers with each user once, the best match first.
func TestUserService_SearchUsers(t *testing.T) {
	t.Parallel()

	newService := func(t *testing.T) (service.UserService, *servicemocks.MockAllStatements) {
		t.Helper()
		ctrl := gomock.NewController(t)
		pool := servicemocks.NewMockPool(ctrl)
		stmts := servicemocks.NewMockAllStatements(ctrl)
		pool.EXPECT().Statements().Return(stmts).AnyTimes()
		stmts.EXPECT().ListJSONSchemas(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(&database.ListResult[*domain.JSONSchema]{Items: []*domain.JSONSchema{
				{URL: "https://example.test/named", Schema: []byte(`{"x-identifier":"email","x-display":["givenName","familyName"]}`)},
				{URL: "https://example.test/plain", Schema: []byte(`{"x-identifier":"username"}`)},
				{URL: "https://example.test/undesignated", Schema: []byte(`{}`)},
			}}, nil).AnyTimes()
		svcPool := service.NewPool(pool)
		return service.NewUserService(svcPool, nil, nil, nil, service.StatementsUserRefResolver{Pool: svcPool}, domain.BuiltinSchemaBases{}), stmts
	}
	row := func(id, text string) *domain.User {
		return &domain.User{ProjectID: "proj_1", ID: id, MatchedText: text}
	}

	t.Run("searches every designated property and keeps each user's best match", func(t *testing.T) {
		t.Parallel()
		svc, stmts := newService(t)

		var (
			got     *database.ListOptions[domain.UserField]
			gotOpts service.UserQueryOptions
		)
		stmts.EXPECT().ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, opts *database.ListOptions[domain.UserField], queryOpts service.UserQueryOptions) (*database.ListResult[*domain.User], error) {
				got, gotOpts = opts, queryOpts
				return &database.ListResult[*domain.User]{Items: []*domain.User{
					row("user_ann", "ann"),
					row("user_ann", "ann@example.com"),
					row("user_anna", "anna"),
					row("user_annika", "annika@example.com"),
				}}, nil
			})

		out, err := svc.SearchUsers(t.Context(), service.SearchUsersInput{ProjectID: "proj_1", Query: "ANN", Limit: 2})
		require.NoError(t, err)

		assert.Equal(t, &service.UserSearch{
			ProjectID: "proj_1",
			Prefix:    "ann",
			Arms:      []service.UserSearchArm{{Key: "email"}, {Key: "familyName"}, {Key: "givenName"}, {Key: "username"}},
		}, gotOpts.Search)
		assert.Equal(t, v2user.SearchOrder(), got.Pagination.OrderBy)
		// One schema designates three properties, so a user fills at most
		// three rows: nine rows hold the two users asked for and one more.
		assert.EqualValues(t, 9, got.Pagination.Limit)

		require.Len(t, out.Items, 2)
		assert.Equal(t, "user_ann", out.Items[0].ID)
		assert.Equal(t, "ann", out.Items[0].MatchedText, "the first row of a user is their best match")
		assert.Equal(t, "user_anna", out.Items[1].ID)
		assert.True(t, out.More, "a third user matches")
	})

	t.Run("reports no more when every match fits", func(t *testing.T) {
		t.Parallel()
		svc, stmts := newService(t)
		stmts.EXPECT().ListUsers(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(&database.ListResult[*domain.User]{Items: []*domain.User{row("user_ann", "ann"), row("user_ann", "ann@example.com")}}, nil)

		out, err := svc.SearchUsers(t.Context(), service.SearchUsersInput{ProjectID: "proj_1", Query: "ann", Limit: 2})
		require.NoError(t, err)
		require.Len(t, out.Items, 1)
		assert.False(t, out.More)
	})

	t.Run("text that folds to nothing finds nobody without a read", func(t *testing.T) {
		t.Parallel()
		svc, _ := newService(t)
		out, err := svc.SearchUsers(t.Context(), service.SearchUsersInput{ProjectID: "proj_1", Query: "", Limit: 2})
		require.NoError(t, err)
		assert.Empty(t, out.Items)
		assert.False(t, out.More)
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
	// revoked makes the session read find no session.
	revoked *bool
	// lockErr is what taking the sign-in lock answers.
	lockErr *error
	// passwordErr is what reading the stored password answers, when set.
	passwordErr *error
	// attempt is the attempt the change names; nil makes it not exist.
	attempt **domain.AuthAttempt
	// passkeyEnrolled makes the person have an enrolled passkey.
	passkeyEnrolled *bool
	// linkEnrolled makes the person have a linked provider account.
	linkEnrolled *bool
}

// changeProofAttempt is an attempt of user_1 on sess_own, begun two minutes ago,
// that holds the given verified factors.
func changeProofAttempt(t *testing.T, factors ...domain.AuthFactor) *domain.AuthAttempt {
	t.Helper()
	user := domain.SetAuthFactorUser(time.Now())
	user.UserID = "user_1"
	attempt, err := domain.NewAuthAttempt("proj_1", nil, domain.WithSession(new("sess_own"), append([]domain.AuthFactor{user}, factors...)...))
	require.NoError(t, err)
	attempt.CreatedAt = time.Now().Add(-2 * time.Minute)
	return attempt
}

// newChangePasswordFixture wires the fixture. The current password reads as
// current, or as none when current is nil, and verifying it answers verifyErr.
// The write replaces the password replaced, empty when the user had none.
func newChangePasswordFixture(t *testing.T, current *domain.UserPassword, verifyErr error, replaced string) changePasswordFixture {
	t.Helper()
	return newChangePasswordFixtureSignedInAgo(t, current, verifyErr, replaced, time.Minute)
}

// newChangePasswordFixtureSignedInAgo is newChangePasswordFixture with the session
// that asks signed in ago before the change.
func newChangePasswordFixtureSignedInAgo(t *testing.T, current *domain.UserPassword, verifyErr error, replaced string, ago time.Duration, opts ...service.UserServiceOption) changePasswordFixture {
	t.Helper()

	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockStatementPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, tx func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return tx(ctx, statementer)
		},
	).AnyTimes()
	statementer.EXPECT().Statements().Return(stmts).AnyTimes()

	var readErr error
	if current == nil {
		readErr = database.NewNoRowFoundError(nil)
	}
	passwordErr := new(error)
	stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, database.Filter[domain.UserPasswordField]) (*domain.UserPassword, error) {
		if *passwordErr != nil {
			return nil, *passwordErr
		}
		return current, readErr
	}).AnyTimes()
	passkeyEnrolled := new(bool)
	// A person with several passkeys makes a single-row read fail, as the
	// statements do: only a page read can tell the person has some.
	stmts.EXPECT().GetUserPasskey(gomock.Any(), gomock.Any()).Return(nil, database.NewMultipleRowsFoundError(nil)).AnyTimes()
	stmts.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, *database.ListOptions[domain.UserPasskeyField]) (*database.ListResult[*domain.UserPasskey], error) {
		if *passkeyEnrolled {
			return &database.ListResult[*domain.UserPasskey]{Items: []*domain.UserPasskey{{}}}, nil
		}
		return &database.ListResult[*domain.UserPasskey]{}, nil
	}).AnyTimes()
	linkEnrolled := new(bool)
	stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, *database.ListOptions[domain.IDPIdentityLinkField]) (*database.ListResult[*domain.IDPIdentityLink], error) {
		if *linkEnrolled {
			return &database.ListResult[*domain.IDPIdentityLink]{Items: []*domain.IDPIdentityLink{{}}}, nil
		}
		return &database.ListResult[*domain.IDPIdentityLink]{}, nil
	}).AnyTimes()
	attempt := new(*domain.AuthAttempt)
	*attempt = changeProofAttempt(t, domain.SetAuthFactorPassword(time.Now().Add(-time.Minute)))
	stmts.EXPECT().GetAuthAttemptByID(gomock.Any(), "proj_1", "att_1").DoAndReturn(func(context.Context, string, string) (*domain.AuthAttempt, error) {
		if *attempt == nil {
			return nil, domain.ErrAuthAttemptNotFound()
		}
		return *attempt, nil
	}).AnyTimes()
	signedInOwner := "user_1"
	steps := &[]string{}
	revoked := new(bool)
	lockErr := new(error)
	stmts.EXPECT().LockUserSignInMethods(gomock.Any(), "proj_1", "user_1").DoAndReturn(func(context.Context, string, string) error {
		*steps = append(*steps, "lock")
		return *lockErr
	}).AnyTimes()
	stmts.EXPECT().GetSessionByID(gomock.Any(), "proj_1", "sess_own").DoAndReturn(func(context.Context, string, string) (*domain.Session, error) {
		*steps = append(*steps, "session")
		if *revoked {
			return nil, domain.ErrSessionNotFound()
		}
		return &domain.Session{
			ProjectID: "proj_1",
			ID:        "sess_own",
			UserID:    &signedInOwner,
			Factors:   []domain.AuthFactor{domain.SetAuthFactorPassword(time.Now().Add(-ago))},
		}, nil
	}).AnyTimes()

	history := []*domain.UserPassword{}
	if replaced != "" {
		history = append(history, &domain.UserPassword{ID: replaced})
	}
	stmts.EXPECT().SetUserPassword(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, *domain.SetUserPassword) error {
		*steps = append(*steps, "write")
		return nil
	}).MaxTimes(1)
	stmts.EXPECT().GetUserPasswordHistory(gomock.Any(), "proj_1", "user_1").Return(history, nil).MaxTimes(1)

	hasher := cryptomock.NewMockPasswordHasher(ctrl)
	hasher.EXPECT().VerifyAndRehash(gomock.Any(), gomock.Any(), gomock.Any()).Return("", verifyErr).MaxTimes(1)
	hasher.EXPECT().Hash(gomock.Any(), gomock.Any()).Return("hashed:new", nil).MaxTimes(1)

	self, err := domain.SelfFromSession(&domain.Token{Type: domain.TokenTypeSessionToken, ProjectID: "proj_1", UserID: "user_1", SessionID: new("sess_own")}, time.Now())
	require.NoError(t, err)

	return changePasswordFixture{
		steps:           steps,
		revoked:         revoked,
		lockErr:         lockErr,
		passwordErr:     passwordErr,
		attempt:         attempt,
		passkeyEnrolled: passkeyEnrolled,
		linkEnrolled:    linkEnrolled,
		svc: service.NewUserService(
			pool,
			domainmock.NewMockJSONSchemaStore(ctrl),
			service.FixedProjectHasherResolver{Hasher: hasher},
			noPolicyGate(t),
			service.StatementsUserRefResolver{Pool: pool},
			domain.BuiltinSchemaBases{},
			opts...,
		),
		stmts: stmts,
		self:  self,
	}
}

// change asks for the new password, giving the current one.
func (f changePasswordFixture) change(t *testing.T) error {
	t.Helper()
	return f.svc.ChangeMyPassword(t.Context(), service.ChangeMyPasswordInput{
		Self:            f.self,
		CurrentPassword: "the-current-password",
		AuthAttemptID:   "att_1",
		NewPassword:     "the-new-password",
	})
}

// records lets the audit events of the change be written and returns them.
func (f changePasswordFixture) records() *[]*domain.Event {
	events := &[]*domain.Event{}
	f.stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, event *domain.Event) error {
		*events = append(*events, event)
		return nil
	}).AnyTimes()
	return events
}

// ends lets the change commit: the person's grants survive it, and every session
// but the asking one, which the statement reports as ended.
func (f changePasswordFixture) ends(ended ...string) *[]*domain.Event {
	events := &[]*domain.Event{}
	f.stmts.EXPECT().EndUserGrants(gomock.Any(), "proj_1", "user_1").Times(0)
	f.stmts.EXPECT().DeleteOtherUserSessions(gomock.Any(), "proj_1", "user_1", "sess_own").Return(ended, nil)
	f.stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, event *domain.Event) error {
		*events = append(*events, event)
		return nil
	}).AnyTimes()
	return events
}

func TestUserService_ChangeMyPassword(t *testing.T) {
	t.Parallel()

	current := &domain.UserPassword{ID: "pw_current", EncodedHash: "hashed:current"}

	t.Run("a wrong current password changes nothing and records the failed check", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, crypto.ErrHashMismatch, "")
		recorded := f.records()

		assert.ErrorIs(t, f.change(t), domain.ErrUserPasswordInvalid())
		require.Len(t, *recorded, 1)
		assert.Equal(t, domain.EventTypeAuthFactorPasswordFailed, (*recorded)[0].EventType)
		assert.Equal(t, "sess_own", *(*recorded)[0].SessionID)
	})

	t.Run("a stored hash that cannot be read answers an internal error and records no failed check", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, crypto.ErrInvalidHash, "")
		recorded := f.records()

		err := f.change(t)
		assert.ErrorIs(t, err, domain.ErrInternal(nil))
		assert.NotErrorIs(t, err, domain.ErrUserPasswordInvalid())
		assert.Empty(t, *recorded)
	})

	t.Run("a blank current password is refused without a check and records nothing", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, crypto.ErrHashMismatch, "")
		recorded := f.records()

		err := f.svc.ChangeMyPassword(t.Context(), service.ChangeMyPasswordInput{
			Self:            f.self,
			CurrentPassword: "",
			NewPassword:     "the-new-password",
		})
		assert.ErrorIs(t, err, domain.ErrUserPasswordInvalid())
		assert.Empty(t, *recorded)
	})

	t.Run("the verified password is replaced", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, nil, "pw_current")
		events := f.ends()

		require.NoError(t, f.change(t))
		set := eventsOfType(*events, domain.EventTypeAuthFactorPasswordSet)
		require.Len(t, set, 1)
		require.NotNil(t, set[0].SessionID)
		assert.Equal(t, "sess_own", *set[0].SessionID)
	})

	t.Run("a change with no attempt is refused before the write", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, nil, "pw_current")
		*f.attempt = nil

		assert.ErrorIs(t, f.change(t), domain.ErrAuthAttemptUnmetAuthenticationRequirements())
		assert.NotContains(t, *f.steps, "write")
	})

	t.Run("a change whose password check is stale is refused before the write", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, nil, "pw_current")
		*f.attempt = changeProofAttempt(t, domain.SetAuthFactorPassword(time.Now().Add(-3*time.Minute)))

		assert.ErrorIs(t, f.change(t), domain.ErrAuthAttemptUnmetAuthenticationRequirements())
		assert.NotContains(t, *f.steps, "write")
	})

	t.Run("a change of an attempt of another session is refused before the write", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, nil, "pw_current")
		*f.attempt = changeProofAttempt(t, domain.SetAuthFactorPassword(time.Now().Add(-time.Minute)))
		other := "sess_other"
		(*f.attempt).SessionID = &other

		assert.ErrorIs(t, f.change(t), domain.ErrAuthAttemptUnmetAuthenticationRequirements())
		assert.NotContains(t, *f.steps, "write")
	})

	t.Run("a user with an enrolled passkey needs a fresh passkey check as well", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, nil, "pw_current")
		*f.passkeyEnrolled = true

		assert.ErrorIs(t, f.change(t), domain.ErrAuthAttemptUnmetAuthenticationRequirements())
		assert.NotContains(t, *f.steps, "write")
	})

	t.Run("a user with an enrolled passkey proves both factor types in one attempt", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, nil, "pw_current")
		*f.passkeyEnrolled = true
		*f.attempt = changeProofAttempt(t,
			domain.SetAuthFactorPassword(time.Now().Add(-time.Minute)),
			domain.SetAuthFactorPasskey(time.Now().Add(-time.Minute)),
		)
		f.ends()

		require.NoError(t, f.change(t))
	})

	t.Run("a first password for a user with a passkey needs a fresh passkey check", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, nil, nil, "")
		*f.passkeyEnrolled = true

		assert.ErrorIs(t, f.change(t), domain.ErrAuthAttemptUnmetAuthenticationRequirements())
		assert.NotContains(t, *f.steps, "write")
	})

	t.Run("a first password for a user with a passkey is set on a fresh passkey check", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, nil, nil, "")
		*f.passkeyEnrolled = true
		*f.attempt = changeProofAttempt(t, domain.SetAuthFactorPasskey(time.Now().Add(-time.Minute)))
		f.ends()

		require.NoError(t, f.change(t))
	})

	t.Run("a first password for a user with a linked provider needs a fresh provider check", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, nil, nil, "")
		*f.linkEnrolled = true

		assert.ErrorIs(t, f.change(t), domain.ErrAuthAttemptUnmetAuthenticationRequirements())
		assert.NotContains(t, *f.steps, "write")
	})

	// underSchema serves the change by a release that pins a user schema with the
	// given x-auth-methods, and no identity provider.
	underSchema := func(t *testing.T, f changePasswordFixture, authMethods string) error {
		t.Helper()
		schema := &domain.JSONSchema{URL: "sch_1", ObjectType: new("human-user"), Schema: []byte(`{"$schema":"https://json-schema.org/draft/2020-12/schema","x-auth-methods":` + authMethods + `}`)}
		f.stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(&domain.User{SchemaURL: "sch_1"}, nil).AnyTimes()
		f.stmts.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj_1", "sch_1").Return(schema, nil).AnyTimes()
		ctx := service.WithRuntimeResolution(t.Context(), &service.RuntimeResolution{
			Release: &domain.Release{Pointers: []domain.ReleasePointer{{Kind: domain.ReleasePointerKindSchema, Handle: "human-user", RevisionID: "sch_1"}}},
		})
		return f.svc.ChangeMyPassword(ctx, service.ChangeMyPasswordInput{
			Self:            f.self,
			CurrentPassword: "the-current-password",
			AuthAttemptID:   "att_1",
			NewPassword:     "the-new-password",
		})
	}

	t.Run("a passkey the schema turns off is not asked for", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, nil, "pw_current")
		*f.passkeyEnrolled = true
		f.ends()

		require.NoError(t, underSchema(t, f, `{"password":{"enabled":true},"passkey":{"enabled":false}}`))
	})

	t.Run("a passkey the schema turns on is asked for", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, nil, "pw_current")
		*f.passkeyEnrolled = true

		assert.ErrorIs(t, underSchema(t, f, `{"password":{"enabled":true},"passkey":{"enabled":true}}`), domain.ErrAuthAttemptUnmetAuthenticationRequirements())
	})

	t.Run("a linked provider the schema turns off is not asked for", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, nil, "pw_current")
		*f.linkEnrolled = true
		f.ends()

		require.NoError(t, underSchema(t, f, `{"password":{"enabled":true},"sso":{"enabled":false}}`))
	})

	t.Run("a linked provider the release does not pin is not asked for", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, nil, "pw_current")
		*f.linkEnrolled = true
		f.ends()

		require.NoError(t, underSchema(t, f, `{"password":{"enabled":true},"sso":{"enabled":true,"providers":["google"]}}`))
	})

	t.Run("a first password is refused when the release offers no factor the person holds, even with a fresh check of it", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, nil, nil, "")
		*f.passkeyEnrolled = true
		*f.attempt = changeProofAttempt(t, domain.SetAuthFactorPasskey(time.Now().Add(-time.Minute)))

		assert.ErrorIs(t, underSchema(t, f, `{"password":{"enabled":true},"passkey":{"enabled":false}}`), domain.ErrAuthAttemptUnmetAuthenticationRequirements())
		assert.NotContains(t, *f.steps, "write")
	})

	t.Run("a first password is refused when the release offers no provider the person is linked to", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, nil, nil, "")
		*f.linkEnrolled = true

		assert.ErrorIs(t, underSchema(t, f, `{"password":{"enabled":true},"sso":{"enabled":true,"providers":["github"]}}`), domain.ErrAuthAttemptUnmetAuthenticationRequirements())
		assert.NotContains(t, *f.steps, "write")
	})

	t.Run("a first password with no factor held sets on the recent sign-in alone under a release that offers none", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, nil, nil, "")
		f.ends()

		require.NoError(t, underSchema(t, f, `{"password":{"enabled":true},"passkey":{"enabled":false}}`))
	})

	t.Run("a user with several passkeys changes the password on fresh checks of both factors", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, nil, "pw_current")
		*f.passkeyEnrolled = true
		*f.attempt = changeProofAttempt(t,
			domain.SetAuthFactorPassword(time.Now().Add(-time.Minute)),
			domain.SetAuthFactorPasskey(time.Now().Add(-time.Minute)),
		)
		f.ends()

		require.NoError(t, f.change(t))
	})

	t.Run("a user with no password sets a first one", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, nil, nil, "")
		f.ends()

		require.NoError(t, f.change(t))
	})

	t.Run("a first password takes the sign-in lock, then reads the sign-in, then writes", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, nil, nil, "")
		f.ends()

		require.NoError(t, f.change(t))
		assert.Equal(t, []string{"lock", "session", "write"}, *f.steps)
	})

	t.Run("a change takes the sign-in lock, then reads the session, then writes", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, nil, "pw_current")
		f.ends()

		require.NoError(t, f.change(t))
		assert.Equal(t, []string{"lock", "session", "write"}, *f.steps)
	})

	t.Run("an unavailable store at the sign-in lock is unavailable and changes nothing", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, nil, "pw_current")
		*f.lockErr = database.NewUnavailableError(errors.New("no connection"))

		assert.ErrorIs(t, f.change(t), domain.ErrUnavailable())
		assert.Equal(t, []string{"lock"}, *f.steps)
	})

	t.Run("an unavailable store reading the stored password is unavailable and changes nothing", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, nil, "pw_current")
		*f.passwordErr = database.NewUnavailableError(errors.New("no connection"))

		assert.ErrorIs(t, f.change(t), domain.ErrUnavailable())
		assert.NotContains(t, *f.steps, "write")
	})

	t.Run("a change from a revoked session is refused and changes nothing", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, nil, "pw_current")
		*f.revoked = true

		assert.ErrorIs(t, f.change(t), domain.ErrUserSignInRequired())
		assert.Equal(t, []string{"lock", "session"}, *f.steps)
	})

	t.Run("a first password set after a long sign-in is refused and changes nothing", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixtureSignedInAgo(t, nil, nil, "", domain.PersonalAccessTokenSignInWindow+time.Minute)

		assert.ErrorIs(t, f.change(t), domain.ErrUserSignInRequired())
	})

	t.Run("a password set since the verification is not overwritten", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, current, nil, "pw_reset")

		assert.ErrorIs(t, f.change(t), domain.ErrUserConflict())
	})

	t.Run("a first password set by someone else is not overwritten", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixture(t, nil, nil, "pw_reset")

		assert.ErrorIs(t, f.change(t), domain.ErrUserConflict())
	})

	t.Run("the other sessions and the personal access tokens end, and the grants survive", func(t *testing.T) {
		t.Parallel()
		f := newChangePasswordFixtureSignedInAgo(t, current, nil, "pw_current", time.Minute, service.WithPersonalAccessTokenProject("proj_1"))
		f.stmts.EXPECT().DeletePersonalAccessTokensByUserID(gomock.Any(), "proj_1", "user_1", gomock.Any()).Return(int64(1), nil)
		f.stmts.EXPECT().EndUserGrants(gomock.Any(), "proj_1", "user_1").Times(0)
		f.stmts.EXPECT().DeleteOtherUserSessions(gomock.Any(), "proj_1", "user_1", "sess_own").Return([]string{"sess_other"}, nil)
		events := []*domain.Event{}
		f.stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, event *domain.Event) error {
			events = append(events, event)
			return nil
		}).AnyTimes()

		require.NoError(t, f.change(t))

		revoked := eventsOfType(events, domain.EventTypeAuthTokenRevoked)
		require.Len(t, revoked, 2)
		assert.JSONEq(t, `{"reason":"password_set","type":"personal_access_token","count":1}`, string(revoked[0].Payload))
		assert.JSONEq(t, `{"reason":"password_set"}`, string(revoked[1].Payload))
		require.NotNil(t, revoked[1].SessionID)
		assert.Equal(t, "sess_other", *revoked[1].SessionID)
		deleted := eventsOfType(events, domain.EventTypeSessionDeleted)
		require.Len(t, deleted, 1)
		assert.JSONEq(t, `{"reason":"revoked"}`, string(deleted[0].Payload))
		require.NotNil(t, deleted[0].EntityID)
		assert.Equal(t, "sess_other", *deleted[0].EntityID)
	})
}

// eventsOfType returns the events of one type, in the order they were written.
func eventsOfType(events []*domain.Event, eventType domain.EventType) []*domain.Event {
	var matched []*domain.Event
	for _, event := range events {
		if event.EventType == eventType {
			matched = append(matched, event)
		}
	}
	return matched
}

func TestUserService_SubResourceReadsSkipUserExistsWhenVerified(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	svc := service.NewUserService(service.NewPool(pool), nil, nil, nil, nil, domain.BuiltinSchemaBases{})

	// UserExists must NEVER be called when UserVerified is true.
	stmts.EXPECT().UserExists(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
	stmts.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.UserPasskey]{}, nil)
	stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.IDPIdentityLink]{}, nil)
	stmts.EXPECT().ListUserTeams(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.UserTeam]{}, nil)
	stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(nil, database.NewNoRowFoundError(nil))

	passkeys, _, err := svc.ListPasskeys(t.Context(), service.ListPasskeysInput{ProjectID: "proj_1", UserID: "user_1", UserVerified: true})
	require.NoError(t, err)
	assert.Empty(t, passkeys)

	links, _, err := svc.ListIdentityLinks(t.Context(), service.ListIdentityLinksInput{ProjectID: "proj_1", UserID: "user_1", UserVerified: true})
	require.NoError(t, err)
	assert.Empty(t, links)

	teams, err := svc.ListUserTeams(t.Context(), service.ListUserTeamsInput{ProjectID: "proj_1", UserID: "user_1", UserVerified: true})
	require.NoError(t, err)
	assert.Empty(t, teams.Items)

	setAt, err := svc.GetPasswordSetAt(t.Context(), service.GetPasswordInput{ProjectID: "proj_1", UserID: "user_1", UserVerified: true})
	require.NoError(t, err)
	assert.Nil(t, setAt)
}
