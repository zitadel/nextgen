package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
)

const (
	createJSONSchemaStmt = `INSERT INTO json_schemas (project_id, url, object_type, kind, payload, created_at)
VALUES (?, ?, ?, ?, ?, ?) RETURNING project_id, url, object_type, kind, created_at, payload`

	deleteByIDJSONSchemaStmt = `DELETE FROM json_schemas WHERE project_id = ? AND url = ? RETURNING project_id, url, object_type, kind, created_at, payload`

	// newestJSONSchemaByObjectTypeStmt is one descent of the object type
	// revision index.
	newestJSONSchemaByObjectTypeStmt = jsonSchemaQuery + ` WHERE project_id = ? AND object_type = ? ORDER BY created_at DESC LIMIT 1`

	jsonSchemaQuery = `SELECT project_id, url, object_type, kind, created_at, payload FROM json_schemas`

	listUserSchemaRevisionURLsStmt = `SELECT r.url
FROM json_schemas target
JOIN json_schemas r
  ON r.project_id = target.project_id
 AND r.kind = 'user-schema'
 AND r.object_type = target.object_type
WHERE target.project_id = ?
  AND target.url = ?
  AND target.object_type IS NOT NULL
ORDER BY r.created_at, r.url`

	// jsonSchemaInUseQuery is jsonSchemaQuery plus whether any user is on the
	// row's revision. See the postgres peer.
	jsonSchemaInUseQuery = `SELECT project_id, url, object_type, kind, created_at, payload,` +
		` EXISTS (SELECT 1 FROM users u WHERE u.project_id = json_schemas.project_id AND u.schema_url = json_schemas.url)` +
		` FROM json_schemas`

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

type jsonSchemaStatements struct{ statement }

func newJSONSchemaStatements(client queryExecutor) jsonSchemaStatements {
	return jsonSchemaStatements{client: client}
}

// CreateJSONSchema implements [service.JSONSchemaStatements].
func (js jsonSchemaStatements) CreateJSONSchema(ctx context.Context, schema *domain.JSONSchema) error {
	if err := ensureManagedID(&schema.RevisionID, domain.PrefixJSONSchema); err != nil {
		return err
	}
	now := nowUnixNano()
	payload := string(schema.Schema)
	if payload == "" {
		payload = "{}"
	}
	return withTransaction(ctx, js.client, func(ctx context.Context, tx queryExecutor) error {
		row := tx.QueryRow(ctx, createJSONSchemaStmt,
			schema.ProjectID, schema.RevisionID, schema.ObjectType, schema.Kind.String(), payload, now,
		)
		scanned, err := scanJSONSchemaRow(row)
		if err != nil {
			return wrapError(err)
		}
		*schema = *scanned
		rsi := newResourceScopeStatements(tx)
		if err := rsi.UpsertResourceScope(ctx, domain.NewResourceScope(domain.ResourceKindSchema, schema.ProjectID, schema.RevisionID)); err != nil {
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

// DeleteJSONSchemaByID implements [service.JSONSchemaStatements].
func (js jsonSchemaStatements) DeleteJSONSchemaByID(ctx context.Context, projectID, schemaID string) error {
	return withTransaction(ctx, js.client, func(ctx context.Context, tx queryExecutor) error {
		deleted, err := scanJSONSchemaRow(tx.QueryRow(ctx, deleteByIDJSONSchemaStmt, projectID, schemaID))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return wrapError(err)
		}
		rsi := newResourceScopeStatements(tx)
		if err := rsi.DeleteResourceScope(ctx, domain.ResourceKindSchema, projectID, schemaID); err != nil {
			return err
		}
		return js.replaceSearchEntry(ctx, tx, deleted)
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
		newest, err := scanJSONSchemaRow(tx.QueryRow(ctx, newestJSONSchemaByObjectTypeStmt, deleted.ProjectID, *deleted.ObjectType))
		switch {
		case err == nil:
			if next, ok := domain.SchemaSearchEntry(newest); ok {
				return writeSearchEntry(ctx, tx, next)
			}
		case !errors.Is(err, sql.ErrNoRows):
			return wrapError(err)
		}
	}
	return deleteSearchEntry(ctx, tx, entry.ProjectID, entry.Kind, entry.Key)
}

// GetJSONSchemaRevision implements [service.JSONSchemaStatements].
func (js jsonSchemaStatements) GetJSONSchemaRevision(ctx context.Context, projectID, schemaID string) (*domain.JSONSchema, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, jsonSchemaQuery, &database.ListOptions[domain.JSONSchemaField]{
		Filter: database.And(
			database.Equal(database.Col(domain.JSONSchemaFieldProjectID), projectID),
			database.Equal(database.Col(domain.JSONSchemaFieldURL), schemaID),
		),
	}, jsonSchemaSchema); err != nil {
		return nil, err
	}
	rows, err := js.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	schema, err := collectExactlyOneRow(rows, jsonSchemaScanner(false))
	if err != nil {
		return nil, wrapError(err)
	}
	return schema, nil
}

// ListUserSchemaRevisionURLs implements [service.JSONSchemaStatements].
func (js jsonSchemaStatements) ListUserSchemaRevisionURLs(ctx context.Context, projectID, schemaID string) ([]string, error) {
	rows, err := js.client.Query(ctx, listUserSchemaRevisionURLsStmt, projectID, schemaID)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	var urls []string
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, wrapError(err)
		}
		urls = append(urls, u)
	}
	if err := rows.Err(); err != nil {
		return nil, wrapError(err)
	}
	if len(urls) == 0 {
		return nil, database.NewNoRowFoundError(nil)
	}
	return urls, nil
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
		rows, err := js.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		defer rows.Close()
		schemas, err := collectRows(rows, jsonSchemaScanner(opts.IncludeInUse))
		if err != nil {
			return nil, wrapError(err)
		}
		return schemas, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.JSONSchema]{Items: schemas, NextCursor: nextCursor}, nil
}

func scanJSONSchemaRow(row *sql.Row) (*domain.JSONSchema, error) {
	schema := new(domain.JSONSchema)
	var (
		objectType  sql.NullString
		kind        string
		createdNano int64
		payloadStr  sql.NullString
	)
	if err := row.Scan(&schema.ProjectID, &schema.RevisionID, &objectType, &kind, &createdNano, &payloadStr); err != nil {
		return nil, err
	}
	parsedKind, err := domain.JSONSchemaKindString(kind)
	if err != nil {
		return nil, err
	}
	schema.Kind = parsedKind
	schema.CreatedAt = timeFromUnixNano(createdNano)
	if objectType.Valid {
		v := objectType.String
		schema.ObjectType = &v
	}
	schema.Schema = nullJSONBytes(payloadStr)
	return schema, nil
}

// jsonSchemaScanner reads a row of jsonSchemaQuery, or of jsonSchemaInUseQuery
// when withInUse is set.
func jsonSchemaScanner(withInUse bool) func(rows *sql.Rows) (*domain.JSONSchema, error) {
	return func(rows *sql.Rows) (*domain.JSONSchema, error) {
		schema := new(domain.JSONSchema)
		var (
			objectType  sql.NullString
			kind        string
			createdNano int64
			payloadStr  sql.NullString
		)
		dest := []any{&schema.ProjectID, &schema.RevisionID, &objectType, &kind, &createdNano, &payloadStr}
		if withInUse {
			schema.InUse = new(bool)
			dest = append(dest, schema.InUse)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		parsedKind, err := domain.JSONSchemaKindString(kind)
		if err != nil {
			return nil, err
		}
		schema.Kind = parsedKind
		schema.CreatedAt = timeFromUnixNano(createdNano)
		if objectType.Valid {
			v := objectType.String
			schema.ObjectType = &v
		}
		schema.Schema = nullJSONBytes(payloadStr)
		return schema, nil
	}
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
		Accessor: func(s *domain.JSONSchema) any { return s.RevisionID },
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
