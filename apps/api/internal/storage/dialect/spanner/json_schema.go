package spanner

import (
	"context"
	"encoding/json"

	"cloud.google.com/go/spanner"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
)

const (
	jsonSchemasTable         = "json_schemas"
	createJSONSchemaStmt     = `INSERT INTO json_schemas (project_id, url, object_type, kind, payload) VALUES (@p1, @p2, @p3, @p4, @p5) THEN RETURN project_id, url, object_type, kind, created_at, payload`
	deleteByIDJSONSchemaStmt = `DELETE FROM json_schemas WHERE project_id = @p1 AND url = @p2 THEN RETURN project_id, url, object_type, kind, created_at, payload`
	jsonSchemaQuery          = "SELECT project_id, url, object_type, kind, created_at, payload FROM json_schemas"

	// newestJSONSchemaByObjectTypeStmt is one descent of the object type
	// revision index.
	newestJSONSchemaByObjectTypeStmt = jsonSchemaQuery + ` WHERE project_id = @p1 AND object_type = @p2 ORDER BY created_at DESC LIMIT 1`

	// jsonSchemaInUseQuery is jsonSchemaQuery plus whether any user is on the
	// row's revision. See the postgres peer.
	jsonSchemaInUseQuery = "SELECT project_id, url, object_type, kind, created_at, payload," +
		" EXISTS (SELECT 1 FROM users u WHERE u.project_id = json_schemas.project_id AND u.schema_url = json_schemas.url)" +
		" FROM json_schemas"

	// latestRevisionPerObjectType keeps only the newest revision of each
	// object_type. It is an anti-join rather than `created_at = (SELECT MAX(…))`
	// because the correlation on a NULL object_type is NULL either way: MAX then
	// yields NULL and the row is filtered out, while NOT EXISTS passes it
	// through, which is what a row that is a revision of nothing deserves.
	//
	// The uniqueness of (project_id, object_type, created_at) makes created_at a
	// total order within an object_type, so no tiebreak belongs in here.
	//
	// The sub-query deliberately carries no authz predicate, so "newest" is the
	// newest revision that exists rather than the newest the caller may read: a
	// caller granted only a superseded revision sees it under revisions=all and
	// sees nothing for that object type under revisions=latest. Which revision
	// is current is a property of the object type, not of the reader, and
	// returning a replaced revision as the current one would have callers write
	// against a schema their peers have already moved off.
	latestRevisionPerObjectType = `NOT EXISTS (SELECT 1 FROM json_schemas AS newer` +
		` WHERE newer.project_id = json_schemas.project_id` +
		` AND newer.object_type = json_schemas.object_type` +
		` AND newer.created_at > json_schemas.created_at)`
)

var jsonSchemaColumns = []string{
	"project_id", "url", "object_type", "kind", "created_at", "payload",
}

type jsonSchemaStatements struct{ statement }

func newJSONSchemaStatements(db queryExecutor) jsonSchemaStatements {
	return jsonSchemaStatements{
		statement: statement{
			db: db,
		},
	}
}

// CreateJSONSchema implements [service.JSONSchemaStatements].
func (js jsonSchemaStatements) CreateJSONSchema(ctx context.Context, schema *domain.JSONSchema) error {
	if err := ensureManagedID(&schema.URL, domain.PrefixJSONSchema); err != nil {
		return err
	}
	return withTransaction(ctx, js.db, func(ctx context.Context, tx queryExecutor) error {
		if canBuffer(ctx, tx) {
			createdAt, err := bufferInsert(ctx, tx, jsonSchemasTable,
				[]string{"project_id", "url", "object_type", "kind", "payload"},
				[]any{schema.ProjectID, schema.URL, schema.ObjectType, schema.Kind.String(), encodeJSONSchemaPayload(schema.Schema)},
				false)
			if err != nil {
				return err
			}
			schema.CreatedAt = createdAt
		} else if err := js.insertJSONSchema(ctx, tx, schema); err != nil {
			return err
		}
		rsi := newResourceScopeStatements(tx)
		if err := rsi.UpsertResourceScope(ctx, domain.NewResourceScope(domain.ResourceKindSchema, schema.ProjectID, schema.URL)); err != nil {
			return err
		}
		// The new revision is the newest of its object type, so search answers
		// with it.
		if entry, ok := domain.SchemaSearchEntry(schema); ok {
			return writeSearchEntry(ctx, tx, entry)
		}
		return nil
	})
}

// insertJSONSchema inserts schema with one DML round trip and reads the stored
// row back into it.
func (js jsonSchemaStatements) insertJSONSchema(ctx context.Context, tx queryExecutor, schema *domain.JSONSchema) error {
	stmt := buildStatement(createJSONSchemaStmt, schema.ProjectID, schema.URL, schema.ObjectType, schema.Kind.String(), encodeJSONSchemaPayload(schema.Schema)).statement()
	return tx.Write(ctx, stmt, func(iter *spanner.RowIterator) error {
		_, err := collectOneRow(iter, func(row *spanner.Row) (struct{}, error) {
			scanned, err := jsonSchemaScanner(false)(row)
			if err != nil {
				return struct{}{}, err
			}
			*schema = *scanned
			return struct{}{}, nil
		})
		return err
	})
}

// DeleteJSONSchemaByID implements [service.JSONSchemaStatements].
func (js jsonSchemaStatements) DeleteJSONSchemaByID(ctx context.Context, projectID, schemaID string) error {
	return withTransaction(ctx, js.db, func(ctx context.Context, tx queryExecutor) error {
		var deleted []*domain.JSONSchema
		if err := tx.Write(ctx, buildStatement(deleteByIDJSONSchemaStmt, projectID, schemaID).statement(), func(iter *spanner.RowIterator) error {
			var err error
			deleted, err = collectRows(iter, jsonSchemaScanner(false))
			return err
		}); err != nil {
			return err
		}
		if len(deleted) == 0 {
			return nil
		}
		rsi := newResourceScopeStatements(tx)
		if err := rsi.DeleteResourceScope(ctx, domain.ResourceKindSchema, projectID, schemaID); err != nil {
			return err
		}
		return js.replaceSearchEntry(ctx, tx, deleted[0])
	})
}

// replaceSearchEntry points the search entry of a deleted schema's object type
// at the newest revision left, or removes it when none is.
func (js jsonSchemaStatements) replaceSearchEntry(ctx context.Context, tx queryExecutor, deleted *domain.JSONSchema) error {
	entry, ok := domain.SchemaSearchEntry(deleted)
	if !ok {
		return nil
	}
	if deleted.ObjectType != nil {
		var newest []*domain.JSONSchema
		if err := tx.Query(ctx, buildStatement(newestJSONSchemaByObjectTypeStmt, deleted.ProjectID, *deleted.ObjectType).statement(), func(iter *spanner.RowIterator) error {
			var err error
			newest, err = collectRows(iter, jsonSchemaScanner(false))
			return err
		}); err != nil {
			return err
		}
		if len(newest) > 0 {
			if next, ok := domain.SchemaSearchEntry(newest[0]); ok {
				return writeSearchEntry(ctx, tx, next)
			}
		}
	}
	return deleteSearchEntry(ctx, tx, entry.ProjectID, entry.Kind, entry.Key)
}

// GetJSONSchemaByID implements [service.JSONSchemaStatements].
func (js jsonSchemaStatements) GetJSONSchemaByID(ctx context.Context, projectID, schemaID string) (*domain.JSONSchema, error) {
	row, err := js.db.ReadRow(ctx, jsonSchemasTable, spanner.Key{projectID, schemaID}, jsonSchemaColumns)
	if err != nil {
		return nil, err
	}
	return jsonSchemaScanner(false)(row)
}

// ListJSONSchemas implements [service.JSONSchemaStatements].
func (js jsonSchemaStatements) ListJSONSchemas(ctx context.Context, filter *database.ListOptions[domain.JSONSchemaField], opts service.JSONSchemaQueryOptions) (*database.ListResult[*domain.JSONSchema], error) {
	schemas, nextCursor, err := pagination.Page(filter.Pagination, jsonSchemaSchema, func(limit uint32) ([]*domain.JSONSchema, error) {
		filter := filter.WithLimit(limit)
		var conjuncts []string
		if opts.LatestRevisionPerObjectType {
			conjuncts = append(conjuncts, latestRevisionPerObjectType)
		}

		query := jsonSchemaQuery
		if opts.IncludeInUse {
			query = jsonSchemaInUseQuery
		}

		var compiler statementCompiler
		if err := compileList(ctx, &compiler, query, filter, jsonSchemaSchema, "json_schemas", "url", conjuncts...); err != nil {
			return nil, err
		}

		var schemas []*domain.JSONSchema
		err := js.db.Query(ctx, compiler.statement(), func(iter *spanner.RowIterator) error {
			var err error
			schemas, err = collectRows(iter, jsonSchemaScanner(opts.IncludeInUse))
			return err
		})
		if err != nil {
			return nil, err
		}

		return schemas, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.JSONSchema]{
		Items:      schemas,
		NextCursor: nextCursor,
	}, nil
}

// jsonSchemaScanner reads a row of jsonSchemaQuery, or of jsonSchemaInUseQuery
// when withInUse is set.
func jsonSchemaScanner(withInUse bool) func(row *spanner.Row) (*domain.JSONSchema, error) {
	return func(row *spanner.Row) (*domain.JSONSchema, error) {
		schema := new(domain.JSONSchema)
		var (
			payload spanner.NullJSON
			kind    string
		)
		dest := []any{&schema.ProjectID, &schema.URL, &schema.ObjectType, &kind, &schema.CreatedAt, &payload}
		if withInUse {
			schema.InUse = new(bool)
			dest = append(dest, schema.InUse)
		}
		if err := row.Columns(dest...); err != nil {
			return nil, err
		}
		parsedKind, err := domain.JSONSchemaKindString(kind)
		if err != nil {
			return nil, wrapError(err)
		}
		schema.Kind = parsedKind
		data, err := decodeJSONSchemaPayload(payload)
		if err != nil {
			return nil, err
		}
		schema.Schema = data
		return schema, nil
	}
}

func encodeJSONSchemaPayload(b []byte) any {
	if len(b) == 0 {
		return spanner.NullJSON{Valid: false}
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return spanner.NullJSON{Value: string(b), Valid: true}
	}
	return spanner.NullJSON{Value: v, Valid: true}
}

func decodeJSONSchemaPayload(payload spanner.NullJSON) ([]byte, error) {
	if !payload.Valid {
		return nil, nil
	}
	return json.Marshal(payload.Value)
}

var _ service.JSONSchemaStatements = (*jsonSchemaStatements)(nil)

var jsonSchemaSchema = database.NewSchema(map[domain.JSONSchemaField]database.FieldBinding[domain.JSONSchema]{
	domain.JSONSchemaFieldProjectID: {
		SQLName:  "project_id",
		Accessor: func(s *domain.JSONSchema) any { return s.ProjectID },
		Coerce:   database.CoerceString,
	},
	domain.JSONSchemaFieldURL: {
		SQLName:  "url",
		Accessor: func(s *domain.JSONSchema) any { return s.URL },
		Coerce:   database.CoerceString,
	},
	domain.JSONSchemaFieldObjectType: {
		SQLName:  "object_type",
		Accessor: func(s *domain.JSONSchema) any { return database.NullableValue(s.ObjectType) },
		Coerce:   database.CoerceString,
		Nullable: true,
	},
	domain.JSONSchemaFieldCreatedAt: {
		SQLName:  "created_at",
		Accessor: func(s *domain.JSONSchema) any { return s.CreatedAt },
		Coerce:   database.CoerceTime,
	},
	domain.JSONSchemaFieldKind: {
		SQLName:  "kind",
		Accessor: func(s *domain.JSONSchema) any { return s.Kind.String() },
		Coerce:   database.CoerceString,
	},
})
