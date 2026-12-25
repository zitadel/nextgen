package service_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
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
	resolver := domain.NewJSONSchemaResolver(nil, 0, 0, nil, nil)
	return service.NewSchemaService(service.NewPool(pool), resolver, validator, testSchemaBases), statements, pool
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

// A unique violation on json_schemas can come from either of the table's two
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
			found:   &domain.JSONSchema{URL: schemaID},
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
				Return(database.NewUniqueError("json_schemas", "", errors.New("duplicate key")))
			statements.EXPECT().
				GetJSONSchemaByID(gomock.Any(), "proj_a", schemaID).
				Return(tc.found, tc.findErr)

			_, err := svc.CreateSchema(context.Background(), service.CreateSchemaInput{
				ProjectID: "proj_a",
				Schema:    conflictSchemaDocument(schemaID),
			})
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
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
	var cursorBytes []byte
	if cursor != "" {
		cursorBytes = []byte(cursor)
	}
	return &database.ListOptions[domain.JSONSchemaField]{
		Filter: database.And(filters...),
		Pagination: database.Page[domain.JSONSchemaField]{
			Limit:  limit,
			Cursor: cursorBytes,
			OrderBy: database.OrderBy[domain.JSONSchemaField]{
				Columns: []database.Column[domain.JSONSchemaField]{
					database.Col(domain.JSONSchemaFieldCreatedAt),
					database.Col(domain.JSONSchemaFieldURL),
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
				Items:      []*domain.JSONSchema{{URL: "sch_b"}, {URL: "sch_a"}},
				NextCursor: []byte("next"),
			},
			checkOut: func(t *testing.T, out *service.ListSchemasOutput) {
				assert.Len(t, out.Items, 2)
				assert.Equal(t, "all.next", out.NextPageToken)
			},
		},
		{
			name: "latest mode reaches the statement and stamps its own token",
			input: service.ListSchemasInput{
				ProjectID:                   "proj_a",
				LatestRevisionPerObjectType: true,
			},
			wantOpts:      listSchemasOpts(20, ""),
			wantQueryOpts: service.JSONSchemaQueryOptions{LatestRevisionPerObjectType: true},
			result: &database.ListResult[*domain.JSONSchema]{
				Items:      []*domain.JSONSchema{{URL: "sch_b"}},
				NextCursor: []byte("next"),
			},
			checkOut: func(t *testing.T, out *service.ListSchemasOutput) {
				assert.Equal(t, "latest.next", out.NextPageToken)
			},
		},
		{
			name: "latest mode page token is unwrapped into the cursor",
			input: service.ListSchemasInput{
				ProjectID:                   "proj_a",
				LatestRevisionPerObjectType: true,
				PageToken:                   "latest.tok",
			},
			wantOpts:      listSchemasOpts(20, "tok"),
			wantQueryOpts: service.JSONSchemaQueryOptions{LatestRevisionPerObjectType: true},
			result:        &database.ListResult[*domain.JSONSchema]{},
		},
		{
			// Both modes sort identically, so nothing downstream would notice the
			// swap: the token has to be refused here or the caller silently gets
			// a page of a row set they did not ask for.
			name: "token from the other mode is rejected",
			input: service.ListSchemasInput{
				ProjectID:                   "proj_a",
				LatestRevisionPerObjectType: true,
				PageToken:                   "all.tok",
			},
			wantNoCall: true,
			wantErr:    domain.ErrRequestInvalid(),
		},
		{
			name:       "unstamped page token is rejected",
			input:      service.ListSchemasInput{ProjectID: "proj_a", PageToken: "tok"},
			wantNoCall: true,
			wantErr:    domain.ErrRequestInvalid(),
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
			input:    service.ListSchemasInput{ProjectID: "proj_a", PageToken: "all.tok"},
			wantOpts: listSchemasOpts(20, "tok"),
			result:   &database.ListResult[*domain.JSONSchema]{},
		},
		{
			name:     "last page returns no token",
			input:    service.ListSchemasInput{ProjectID: "proj_a"},
			wantOpts: listSchemasOpts(20, ""),
			result: &database.ListResult[*domain.JSONSchema]{
				Items: []*domain.JSONSchema{{URL: "sch_a"}},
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
			input:        service.ListSchemasInput{ProjectID: "proj_a", PageToken: "all.bad"},
			wantOpts:     listSchemasOpts(20, "bad"),
			statementErr: database.ErrInvalidCursor(),
			wantErr:      domain.ErrRequestInvalid(),
		},
		{
			name:         "cursor order mismatch maps to request invalid",
			input:        service.ListSchemasInput{ProjectID: "proj_a", PageToken: "all.bad"},
			wantOpts:     listSchemasOpts(20, "bad"),
			statementErr: database.ErrCursorOrderMismatch(),
			wantErr:      domain.ErrRequestInvalid(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			svc, statements := newMockedSchemaService(t)
			if !tc.wantNoCall {
				statements.EXPECT().
					ListJSONSchemas(gomock.Any(), tc.wantOpts, tc.wantQueryOpts).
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
	statements.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj_1", asked).Return(nil, new(database.NoRowFoundError))
	statements.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj_1", stored).Return(&domain.JSONSchema{ProjectID: "proj_1", URL: stored}, nil)

	got, err := svc.GetSchema(t.Context(), "proj_1", "", asked)
	require.NoError(t, err)
	assert.Equal(t, stored, got.URL)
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
		statements.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj_1", asked).Return(&domain.JSONSchema{ProjectID: "proj_1", URL: asked}, nil)

		got, err := svc.CreateSchemaByUrl(t.Context(), service.CreateSchemaByURLInput{ProjectID: "proj_1", URL: mustURL(t, asked)})
		require.NoError(t, err)
		assert.Equal(t, asked, got.URL)
	})
	t.Run("a row under another base is a conflict that names it", func(t *testing.T) {
		t.Parallel()
		svc, statements := newMockedSchemaService(t)
		statements.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj_1", asked).Return(nil, new(database.NoRowFoundError))
		statements.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj_1", stored).Return(&domain.JSONSchema{ProjectID: "proj_1", URL: stored}, nil)

		_, err := svc.CreateSchemaByUrl(t.Context(), service.CreateSchemaByURLInput{ProjectID: "proj_1", URL: mustURL(t, asked)})
		require.ErrorIs(t, err, domain.ErrJSONSchemaAlreadyExists())
		de, ok := errors.AsType[domain.Error](err)
		require.True(t, ok)
		assert.Contains(t, fmt.Sprint(de.Details), stored)
	})
	t.Run("no row under any base is not found", func(t *testing.T) {
		t.Parallel()
		svc, statements := newMockedSchemaService(t)
		statements.EXPECT().GetJSONSchemaByID(gomock.Any(), "proj_1", gomock.Any()).Return(nil, new(database.NoRowFoundError)).Times(2)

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

// The documents of a schema are fetched first and stored in one transaction
// after that. Another request may store one of them in between, which is fine
// when it is the same document.
func TestSchemaService_FetchesBeforeTheTransaction(t *testing.T) {
	t.Parallel()

	const projectID = "proj_1"
	const document = `{"$schema":"https://json-schema.org/draft/2020-12/schema"}`
	var inTransaction atomic.Bool
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.False(t, inTransaction.Load(), "%s was fetched inside the transaction", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/root.json" {
			_, _ = fmt.Fprintf(w, `{"$schema":"https://json-schema.org/draft/2020-12/schema","allOf":[{"$ref":"http://%[1]s/new.json"},{"$ref":"http://reader:secret@%[1]s/raced.json?sig=token"}]}`, r.Host)
			return
		}
		_, _ = w.Write([]byte(document))
	}))
	t.Cleanup(origin.Close)
	racedURL := strings.Replace(origin.URL, "http://", "http://reader:secret@", 1) + "/raced.json?sig=token"

	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockStatementPool(ctrl)
	statements := servicemocks.NewMockAllStatements(ctrl)
	tx := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	pool.EXPECT().Statements().Return(statements).AnyTimes()
	tx.EXPECT().Statements().Return(statements).AnyTimes()
	var stored, announced []string
	racedDocument, conflicts := document, 0
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			stored, announced = nil, nil
			if conflicts > 0 {
				conflicts--
				return database.NewUniqueError("json_schemas", "", errors.New("duplicate key"))
			}
			inTransaction.Store(true)
			defer inTransaction.Store(false)
			return fn(ctx, tx)
		}).AnyTimes()
	statements.EXPECT().GetJSONSchemaByID(gomock.Any(), projectID, gomock.Any()).
		DoAndReturn(func(_ context.Context, _, schemaURL string) (*domain.JSONSchema, error) {
			// Another request stored this one while the documents were fetched.
			raced := inTransaction.Load() && schemaURL == racedURL
			if raced || slices.Contains(stored, schemaURL) {
				return &domain.JSONSchema{ProjectID: projectID, URL: schemaURL, Schema: []byte(racedDocument)}, nil
			}
			return nil, database.NewNoRowFoundError(nil)
		}).AnyTimes()
	statements.EXPECT().CreateJSONSchema(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, schema *domain.JSONSchema) error {
			stored = append(stored, schema.URL)
			return nil
		}).AnyTimes()
	statements.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, event *domain.Event) error {
			assert.Equal(t, domain.EventTypeSchemaCreated, event.EventType)
			announced = append(announced, *event.EntityID)
			return nil
		}).AnyTimes()

	resolver := domain.NewJSONSchemaResolver(nil, 0, 0, origin.Client(), nil)
	validator, err := domain.NewSchemaValidator(conflictSchemaBase)
	require.NoError(t, err)
	svc := service.NewSchemaService(service.NewPool(pool), resolver, validator, testSchemaBases)
	const inlineURL = conflictSchemaBase + "/inline.json"
	inlineDocument := bytes.Replace(conflictSchemaDocument(inlineURL), []byte(`{ "type": "string" }`),
		fmt.Appendf(nil, `{ "allOf": [{ "$ref": "%s/new.json" }, { "$ref": "%s" }] }`, origin.URL, racedURL), 1)
	for rootURL, publish := range map[string]func() (*domain.JSONSchema, error){
		origin.URL + "/root.json": func() (*domain.JSONSchema, error) {
			return svc.CreateSchemaByUrl(t.Context(), service.CreateSchemaByURLInput{ProjectID: projectID, URL: mustURL(t, origin.URL+"/root.json")})
		},
		inlineURL: func() (*domain.JSONSchema, error) {
			return svc.CreateSchema(t.Context(), service.CreateSchemaInput{ProjectID: projectID, Schema: inlineDocument})
		},
	} {
		racedDocument = document
		for conflicts = range 2 {
			stored = nil
			schema, err := publish()
			require.NoError(t, err)
			assert.Equal(t, rootURL, schema.URL)
			assert.Equal(t, []string{rootURL, origin.URL + "/new.json"}, stored)
			assert.Equal(t, stored, announced)
		}

		stored, conflicts = nil, 0
		racedDocument = `{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object"}`
		_, err := publish()
		require.ErrorIs(t, err, domain.ErrJSONSchemaAlreadyExists())
		refusal, _ := errors.AsType[domain.Error](err)
		assert.Equal(t, fmt.Sprintf("another document was stored as %q in the meantime", origin.URL+"/raced.json"), refusal.Details)
	}
}
