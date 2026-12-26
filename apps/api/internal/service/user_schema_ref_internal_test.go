package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// fakeUserSchemas serves schema reads from memory: by id, and by objectType
// as the newest-revision list does.
type fakeUserSchemas []*domain.JSONSchema

func (f fakeUserSchemas) GetJSONSchemaByID(_ context.Context, _, id string) (*domain.JSONSchema, error) {
	for _, schema := range f {
		if schema.URL == id {
			return schema, nil
		}
	}
	return nil, new(database.NoRowFoundError)
}

func (f fakeUserSchemas) ListJSONSchemas(_ context.Context, opts *database.ListOptions[domain.JSONSchemaField], _ JSONSchemaQueryOptions) (*database.ListResult[*domain.JSONSchema], error) {
	out := &database.ListResult[*domain.JSONSchema]{}
	for _, filter := range opts.Filter.(database.AndFilter[domain.JSONSchemaField]).Filters {
		term := filter.(*database.CompareFilter[domain.JSONSchemaField]).Terms[0]
		if term.Column.Field() != domain.JSONSchemaFieldObjectType {
			continue
		}
		for _, schema := range f {
			if schema.ObjectType != nil && *schema.ObjectType == term.Value {
				out.Items = append(out.Items, schema)
			}
		}
	}
	return out, nil
}

func (f fakeUserSchemas) ListUserSchemaRevisionURLs(_ context.Context, _, schemaID string) ([]string, error) {
	var objectType string
	for _, schema := range f {
		if schema.URL == schemaID && schema.ObjectType != nil {
			objectType = *schema.ObjectType
			break
		}
	}
	if objectType == "" {
		return nil, new(database.NoRowFoundError)
	}
	var urls []string
	for _, schema := range f {
		if schema.ObjectType != nil && *schema.ObjectType == objectType {
			urls = append(urls, schema.URL)
		}
	}
	return urls, nil
}

// unlistedUserSchemas resolves schema ids but lists no revision.
type unlistedUserSchemas struct{ fakeUserSchemas }

func (unlistedUserSchemas) ListJSONSchemas(context.Context, *database.ListOptions[domain.JSONSchemaField], JSONSchemaQueryOptions) (*database.ListResult[*domain.JSONSchema], error) {
	return &database.ListResult[*domain.JSONSchema]{}, nil
}

func (unlistedUserSchemas) ListUserSchemaRevisionURLs(context.Context, string, string) ([]string, error) {
	return nil, nil
}

func TestUserSchemaRevisionURLs(t *testing.T) {
	v1 := &domain.JSONSchema{URL: "sch_human_v1", ObjectType: new("human-user")}
	v2 := &domain.JSONSchema{URL: "sch_human_v2", ObjectType: new("human-user")}
	staff := &domain.JSONSchema{URL: "https://example.com/staff.json", ObjectType: new("staff-user")}
	schemas := fakeUserSchemas{v1, v2, staff}

	tests := []struct {
		name     string
		stmts    userSchemaStatements
		schemaID string
		want     []string
		wantErr  error
	}{
		{name: "one revision", schemaID: staff.URL, want: []string{staff.URL}},
		{name: "several revisions", schemaID: v2.URL, want: []string{v1.URL, v2.URL}},
		{name: "unknown id", schemaID: "sch_unknown", wantErr: domain.ErrJSONSchemaNotFound()},
		// The id resolves but the listing finds no revision: an empty list
		// would compile to broken SQL in the users read.
		{name: "no revisions listed", stmts: unlistedUserSchemas{schemas}, schemaID: v2.URL, wantErr: domain.ErrInternal(nil)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stmts := tt.stmts
			if stmts == nil {
				stmts = schemas
			}
			got, err := userSchemaRevisionURLs(t.Context(), stmts, "proj", tt.schemaID)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.ElementsMatch(t, tt.want, got)
		})
	}
}
