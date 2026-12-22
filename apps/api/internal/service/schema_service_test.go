package service_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func newMockedSchemaService(t *testing.T) (*service.SchemaService, *servicemocks.MockAllStatements) {
	t.Helper()
	svc, statements, _ := newMockedSchemaServiceWithPool(t, nil)
	return svc, statements
}

func newMockedSchemaServiceWithPool(
	t *testing.T,
	validator *domain.SchemaValidator,
) (*service.SchemaService, *servicemocks.MockAllStatements, *servicemocks.MockStatementPool) {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockStatementPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()
	return service.NewSchemaService(service.NewPool(pool), nil, validator, testSchemaBases), statements, pool
}

// testSchemaBases is the built-in schema namespace the schema service tests
// run under; conflictSchemaBase sits outside it, so those ids resolve as written.
var testSchemaBases = domain.NewBuiltinSchemaBases("https://schemas.test/builtin/v1", "https://schemas.test/builtin/v0")

const conflictSchemaBase = "https://schemas.example.com/schemas"

func conflictSchemaDocument(schemaID string) []byte {
	return fmt.Appendf(nil, `{
      "$id": %q,
      "title": "conflict",
      "$schema": "https://json-schema.org/draft/2020-12/schema",
      "objectType": "conflict-user",
      "metaSchema": "%s/user-schema.json",
      "kind": "user-schema",
      "type": "object",
      "x-auth-methods": { "passkey": { "enabled": true } },
      "properties": { "givenName": { "type": "string" } }
    }`, schemaID, conflictSchemaBase)
}

// A unique violation on json_schema_revisions can come from either of the table's two
// unique constraints, and only Postgres says which. CreateSchema reads the URL
// back to tell them apart, so the two answers hang on what that read finds.
func TestSchemaService_CreateSchemaUniqueViolation(t *testing.T) {
	t.Parallel()

	const schemaID = conflictSchemaBase + "/conflict-user.json"

	tests := []struct {
		name    string
		found   *domain.JSONSchema
		findErr error
		wantErr domain.Error
	}{
		{
			name:    "url is taken",
			found:   &domain.JSONSchema{RevisionID: schemaID},
			wantErr: domain.ErrJSONSchemaAlreadyExists(),
		},
		{
			name:    "url is free, so the revision lost the timestamp",
			findErr: database.NewNoRowFoundError(errors.New("no rows")),
			wantErr: domain.ErrJSONSchemaRevisionConflict(),
		},
		{
			// An inconclusive read must not invent the narrower answer.
			name:    "read back fails",
			findErr: errors.New("boom"),
			wantErr: domain.ErrJSONSchemaAlreadyExists(),
		},
	}

	validator, err := domain.NewSchemaValidator(conflictSchemaBase)
	require.NoError(t, err)

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			svc, statements, pool := newMockedSchemaServiceWithPool(t, validator)
			pool.EXPECT().
				Transaction(gomock.Any(), gomock.Any()).
				Return(database.NewUniqueError("json_schema_revisions", "", errors.New("duplicate key")))
			statements.EXPECT().
				GetJSONSchemaRevision(gomock.Any(), "proj_a", schemaID).
				Return(tc.found, tc.findErr)

			_, err := svc.CreateSchema(context.Background(), service.CreateSchemaInput{
				ProjectID: "proj_a",
				Schema:    conflictSchemaDocument(schemaID),
			})
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

// A revision may declare the `$id` an older revision of the same schema is
// stored under: it gets a revision id of its own and keeps the `$id`.
func TestSchemaService_CreateSchemaReusesOwnID(t *testing.T) {
	t.Parallel()

	const schemaID = conflictSchemaBase + "/conflict-user.json"
	validator, err := domain.NewSchemaValidator(conflictSchemaBase)
	require.NoError(t, err)
	pool, statements := mockedBuildPool(t)
	statements.EXPECT().
		GetJSONSchemaRevision(gomock.Any(), "proj_a", schemaID).
		Return(&domain.JSONSchema{ID: "sch_1", RevisionID: schemaID, ObjectType: new("conflict-user")}, nil)
	var inserted *domain.JSONSchema
	statements.EXPECT().CreateJSONSchema(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, schema *domain.JSONSchema) error {
			copied := *schema
			inserted = &copied
			return errors.New("stop after the insert")
		})

	_, _ = service.NewSchemaService(pool, nil, validator, testSchemaBases).CreateSchema(t.Context(), service.CreateSchemaInput{
		ProjectID: "proj_a",
		Schema:    conflictSchemaDocument(schemaID),
	})

	require.NotNil(t, inserted)
	assert.Empty(t, inserted.RevisionID, "the statement mints the revision id")
	assert.Contains(t, string(inserted.Schema), schemaID)
}

// Only a missing row leaves the `$id` to the insert; any other failed read is
// the answer, and nothing is inserted after it.
func TestSchemaService_CreateSchemaReadsTheIDHolder(t *testing.T) {
	t.Parallel()

	const schemaID = conflictSchemaBase + "/conflict-user.json"
	validator, err := domain.NewSchemaValidator(conflictSchemaBase)
	require.NoError(t, err)
	input := service.CreateSchemaInput{ProjectID: "proj_a", Schema: conflictSchemaDocument(schemaID)}

	t.Run("no row", func(t *testing.T) {
		t.Parallel()
		pool, statements := mockedBuildPool(t)
		statements.EXPECT().GetJSONSchemaRevision(gomock.Any(), "proj_a", schemaID).
			Return(nil, database.NewNoRowFoundError(errors.New("no rows")))
		stop := errors.New("stop after the insert")
		statements.EXPECT().CreateJSONSchema(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, schema *domain.JSONSchema) error {
				assert.Equal(t, schemaID, schema.RevisionID)
				return stop
			})

		_, err := service.NewSchemaService(pool, nil, validator, testSchemaBases).CreateSchema(t.Context(), input)
		require.ErrorIs(t, err, stop)
	})

	t.Run("failed read", func(t *testing.T) {
		t.Parallel()
		pool, statements := mockedBuildPool(t)
		cause := errors.New("boom")
		statements.EXPECT().GetJSONSchemaRevision(gomock.Any(), "proj_a", schemaID).Return(nil, cause)

		_, err := service.NewSchemaService(pool, nil, validator, testSchemaBases).CreateSchema(t.Context(), input)
		require.ErrorIs(t, err, domain.ErrInternal(nil))
		require.ErrorIs(t, err, cause)
	})
}

// A schema the meta-schema refuses is answered with the property path and the
// keyword that failed in its details, not a bare "invalid request": the parent
// error is never serialized, and the message stays fixed (ADR 030).
func TestSchemaService_CreateSchemaNamesTheFailingKeyword(t *testing.T) {
	t.Parallel()

	validator, err := domain.NewSchemaValidator(conflictSchemaBase)
	require.NoError(t, err)
	svc, _, _ := newMockedSchemaServiceWithPool(t, validator)

	doc := strings.Replace(
		string(conflictSchemaDocument("https://schemas.example.com/schemas/broken.json")),
		`"givenName": { "type": "string" }`, `"givenName": { "type": "strng" }`, 1)

	_, err = svc.CreateSchema(t.Context(), service.CreateSchemaInput{ProjectID: "proj_a", Schema: []byte(doc)})

	require.ErrorIs(t, err, domain.ErrJSONSchemaInvalid())
	de, ok := errors.AsType[domain.Error](err)
	require.True(t, ok)
	assert.Equal(t, domain.ErrJSONSchemaInvalid().Message, de.Message)
	details, ok := de.Details.(string)
	require.True(t, ok, "details should carry the validator's text, got %T", de.Details)
	assert.Contains(t, details, "givenName")
	assert.Contains(t, details, "type")
}

// listSchemasOpts builds the full statement input the service is expected to
// produce for project "proj_a". Passing it to EXPECT (rather than gomock.Any
// plus per-field assertions) makes every case validate every field: a wrong
// filter, ordering, limit or cursor fails the mock match.
func listSchemasOpts(
	limit uint32,
	cursor string,
	extraFilters ...database.Filter[domain.JSONSchemaField],
) *database.ListOptions[domain.JSONSchemaField] {
	filters := append([]database.Filter[domain.JSONSchemaField]{
		database.Equal(database.Col(domain.JSONSchemaFieldProjectID), "proj_a"),
	}, extraFilters...)
	// No page token means no cursor at all, not an empty one — the two are
	// different values to the matcher.
	return &database.ListOptions[domain.JSONSchemaField]{
		Filter: database.And(filters...),
		Pagination: database.Page[domain.JSONSchemaField]{
			Limit:  limit,
			Cursor: []byte(cursor),
			OrderBy: database.OrderBy[domain.JSONSchemaField]{
				Columns: []database.Column[domain.JSONSchemaField]{
					database.Col(domain.JSONSchemaFieldCreatedAt),
					database.Col(domain.JSONSchemaFieldRevisionID),
				},
				Direction: database.OrderDesc,
			},
		},
	}
}

func TestSchemaService_ListSchemas(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		input         service.ListSchemasInput
		wantOpts      *database.ListOptions[domain.JSONSchemaField]
		wantQueryOpts service.JSONSchemaQueryOptions
		result        *database.ListResult[*domain.JSONSchema]
		statementErr  error
		// wantNoCall marks a case rejected before the statement is reached.
		wantNoCall bool
		wantErr    error
		checkOut   func(t *testing.T, out *service.ListSchemasOutput)
	}{
		{
			name:     "defaults to newest first with url tiebreaker",
			input:    service.ListSchemasInput{ProjectID: "proj_a"},
			wantOpts: listSchemasOpts(20, ""),
			result: &database.ListResult[*domain.JSONSchema]{
				Items:      []*domain.JSONSchema{{RevisionID: "sch_b"}, {RevisionID: "sch_a"}},
				NextCursor: []byte("next"),
			},
			checkOut: func(t *testing.T, out *service.ListSchemasOutput) {
				assert.Len(t, out.Items, 2)
				assert.Equal(t, "next", out.NextPageToken)
			},
		},
		{
			name:  "object type filter applied",
			input: service.ListSchemasInput{ProjectID: "proj_a", ObjectTypes: []string{"human-user"}},
			wantOpts: listSchemasOpts(20, "",
				database.Or(database.Equal(database.Col(domain.JSONSchemaFieldObjectType), "human-user")),
			),
			result: &database.ListResult[*domain.JSONSchema]{},
		},
		{
			name: "kind filter applied",
			input: service.ListSchemasInput{
				ProjectID: "proj_a",
				Kind:      new(domain.JSONSchemaKindUserSchema),
			},
			wantOpts: listSchemasOpts(20, "",
				database.Equal(database.Col(domain.JSONSchemaFieldKind), domain.JSONSchemaKindUserSchema.String()),
			),
			result: &database.ListResult[*domain.JSONSchema]{},
		},
		{
			name:          "in_use reaches the statement",
			input:         service.ListSchemasInput{ProjectID: "proj_a", IncludeInUse: true},
			wantOpts:      listSchemasOpts(20, ""),
			wantQueryOpts: service.JSONSchemaQueryOptions{IncludeInUse: true},
			result:        &database.ListResult[*domain.JSONSchema]{},
		},
		{
			name:     "limit clamped to max",
			input:    service.ListSchemasInput{ProjectID: "proj_a", Limit: 500},
			wantOpts: listSchemasOpts(100, ""),
			result:   &database.ListResult[*domain.JSONSchema]{},
		},
		{
			name:     "page token passed through as cursor",
			input:    service.ListSchemasInput{ProjectID: "proj_a", PageToken: "tok"},
			wantOpts: listSchemasOpts(20, "tok"),
			result:   &database.ListResult[*domain.JSONSchema]{},
		},
		{
			name:     "last page returns no token",
			input:    service.ListSchemasInput{ProjectID: "proj_a"},
			wantOpts: listSchemasOpts(20, ""),
			result: &database.ListResult[*domain.JSONSchema]{
				Items: []*domain.JSONSchema{{RevisionID: "sch_a"}},
			},
			checkOut: func(t *testing.T, out *service.ListSchemasOutput) {
				assert.Empty(t, out.NextPageToken)
			},
		},
		{
			name:         "statement error is wrapped",
			input:        service.ListSchemasInput{ProjectID: "proj_a"},
			wantOpts:     listSchemasOpts(20, ""),
			statementErr: errors.New("boom"),
			wantErr:      domain.ErrInternal(nil),
		},
		{
			name:         "invalid cursor maps to request invalid",
			input:        service.ListSchemasInput{ProjectID: "proj_a", PageToken: "bad"},
			wantOpts:     listSchemasOpts(20, "bad"),
			statementErr: database.ErrInvalidCursor(),
			wantErr:      domain.ErrRequestInvalid(),
		},
		{
			name:         "cursor order mismatch maps to request invalid",
			input:        service.ListSchemasInput{ProjectID: "proj_a", PageToken: "bad"},
			wantOpts:     listSchemasOpts(20, "bad"),
			statementErr: database.ErrCursorOrderMismatch(),
			wantErr:      domain.ErrRequestInvalid(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			svc, statements := newMockedSchemaService(t)
			// The list answers each schema once, at its newest revision.
			wantQueryOpts := tc.wantQueryOpts
			wantQueryOpts.LatestRevision = true
			if !tc.wantNoCall {
				statements.EXPECT().
					ListJSONSchemas(gomock.Any(), tc.wantOpts, wantQueryOpts).
					Return(tc.result, tc.statementErr)
			}

			out, err := svc.ListSchemas(context.Background(), tc.input)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			if tc.checkOut != nil {
				tc.checkOut(t, out)
			}
		})
	}
}

// A built-in schema's `$id` resolves under whichever base the project stores
// it at: the row comes back under its own URL.
func TestSchemaService_GetSchemaUnderAnotherBuiltinBase(t *testing.T) {
	t.Parallel()

	const asked = "https://schemas.test/builtin/v0/default-human-user.json"
	const stored = "https://schemas.test/builtin/v1/default-human-user.json"

	svc, statements := newMockedSchemaService(t)
	statements.EXPECT().GetJSONSchemaRevision(gomock.Any(), "proj_1", asked).Return(nil, new(database.NoRowFoundError))
	statements.EXPECT().GetJSONSchemaRevision(gomock.Any(), "proj_1", stored).Return(&domain.JSONSchema{ProjectID: "proj_1", RevisionID: stored}, nil)

	got, err := svc.GetSchemaRevision(t.Context(), "proj_1", asked)
	require.NoError(t, err)
	assert.Equal(t, stored, got.RevisionID)
}

// Nothing under the built-in namespace is ever fetched, so creating a schema
// by such a URL answers from the project's rows: the row under that very URL,
// a conflict naming the base it is stored at, or not found. The resolver is
// nil here, so reaching it would fail the test.
func TestSchemaService_CreateSchemaByUrlInBuiltinNamespace(t *testing.T) {
	t.Parallel()

	const asked = "https://schemas.test/builtin/v0/default-human-user.json"
	const stored = "https://schemas.test/builtin/v1/default-human-user.json"

	t.Run("the row under the requested URL is returned", func(t *testing.T) {
		t.Parallel()
		svc, statements := newMockedSchemaService(t)
		statements.EXPECT().GetJSONSchemaRevision(gomock.Any(), "proj_1", asked).Return(&domain.JSONSchema{ProjectID: "proj_1", RevisionID: asked}, nil)

		got, err := svc.CreateSchemaByUrl(t.Context(), service.CreateSchemaByURLInput{ProjectID: "proj_1", URL: mustURL(t, asked)})
		require.NoError(t, err)
		assert.Equal(t, asked, got.RevisionID)
	})
	t.Run("a row under another base is a conflict that names it", func(t *testing.T) {
		t.Parallel()
		svc, statements := newMockedSchemaService(t)
		statements.EXPECT().GetJSONSchemaRevision(gomock.Any(), "proj_1", asked).Return(nil, new(database.NoRowFoundError))
		statements.EXPECT().GetJSONSchemaRevision(gomock.Any(), "proj_1", stored).Return(&domain.JSONSchema{ProjectID: "proj_1", RevisionID: stored}, nil)

		_, err := svc.CreateSchemaByUrl(t.Context(), service.CreateSchemaByURLInput{ProjectID: "proj_1", URL: mustURL(t, asked)})
		require.ErrorIs(t, err, domain.ErrJSONSchemaAlreadyExists())
		de, ok := errors.AsType[domain.Error](err)
		require.True(t, ok)
		assert.Contains(t, fmt.Sprint(de.Details), stored)
	})
	t.Run("no row under any base is not found", func(t *testing.T) {
		t.Parallel()
		svc, statements := newMockedSchemaService(t)
		statements.EXPECT().GetJSONSchemaRevision(gomock.Any(), "proj_1", gomock.Any()).Return(nil, new(database.NoRowFoundError)).Times(2)

		_, err := svc.CreateSchemaByUrl(t.Context(), service.CreateSchemaByURLInput{ProjectID: "proj_1", URL: mustURL(t, asked)})
		require.ErrorIs(t, err, domain.ErrJSONSchemaNotFound())
	})
}

func mustURL(t *testing.T, raw string) url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	require.NoError(t, err)
	return *u
}

func TestResolveSchemaError_MapsUnavailable(t *testing.T) {
	t.Parallel()
	err := service.ResolveSchemaErrorForTest(database.NewUnavailableError(errors.New("db down")))
	require.ErrorIs(t, err, domain.ErrUnavailable())
}

func TestRecordingSchemaStore_EmitsSchemaCreated(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	objectType := "human-user"
	schema := &domain.JSONSchema{
		ProjectID:  "proj_1",
		ID:         "sch_1",
		RevisionID: "https://schemas.example.com/schemas/user.json",
		Kind:       domain.JSONSchemaKindUserSchema,
		ObjectType: &objectType,
		Schema:     []byte(`{}`),
	}
	var events []*domain.Event
	stmts.EXPECT().CreateJSONSchema(gomock.Any(), schema).Return(nil)
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
		events = append(events, ev)
		return nil
	})

	require.NoError(t, service.EmitThroughRecordingSchemaStoreForTest(t.Context(), stmts, schema))
	require.Len(t, events, 1)
	assert.Equal(t, domain.EventTypeSchemaCreated, events[0].EventType)
	require.NotNil(t, events[0].EntityID)
	assert.Equal(t, schema.ID, *events[0].EntityID)
}
