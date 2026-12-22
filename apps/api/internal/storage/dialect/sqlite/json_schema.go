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
	// createJSONSchemaStmt takes the schema of the object type, or starts it;
	// see the postgres peer.
	createJSONSchemaStmt = `INSERT INTO json_schemas (project_id, id, object_type, created_at)` +
		` VALUES (?, ?, ?, ?) ON CONFLICT (project_id, object_type) WHERE object_type IS NOT NULL` +
		` DO UPDATE SET object_type = excluded.object_type RETURNING id`

	createJSONSchemaRevisionStmt = `INSERT INTO json_schema_revisions (project_id, id, schema_id, kind, payload, created_at)` +
		` VALUES (?, ?, ?, ?, ?, ?)`

	deleteJSONSchemaStmt = `DELETE FROM json_schemas WHERE project_id = ? AND id = ?`

	deleteJSONSchemaRevisionStmt = `DELETE FROM json_schema_revisions WHERE project_id = ? AND id = ?`

	jsonSchemaColumns = `SELECT s.project_id, r.id, s.id, s.object_type, r.kind, r.created_at, r.payload`

	jsonSchemaTables = `
FROM json_schemas s
JOIN json_schema_revisions r
  ON r.project_id = s.project_id AND r.schema_id = s.id`

	jsonSchemaQuery = jsonSchemaColumns + jsonSchemaTables

	jsonSchemaRevisionStmt = jsonSchemaQuery + ` WHERE s.project_id = ? AND r.id = ?`

	// newestJSONSchemaStmt is one descent of the revision index.
	newestJSONSchemaStmt = jsonSchemaQuery + ` WHERE s.project_id = ? AND s.id = ? ORDER BY r.created_at DESC LIMIT 1`

	listUserSchemaRevisionIDsStmt = `SELECT r.id
FROM json_schema_revisions target
JOIN json_schema_revisions r
  ON r.project_id = target.project_id
 AND r.kind = 'user-schema'
 AND r.schema_id = target.schema_id
WHERE target.project_id = ?
  AND target.id = ?
ORDER BY r.created_at, r.id`

	// jsonSchemaInUseQuery is jsonSchemaQuery plus whether any user is on the
	// row's revision. See the postgres peer.
	jsonSchemaInUseQuery = jsonSchemaColumns +
		`, EXISTS (SELECT 1 FROM users u WHERE u.project_id = r.project_id AND u.schema_url = r.id)` +
		jsonSchemaTables

	// latestJSONSchemaRevision keeps only the newest revision of each schema; see the
	// postgres peer.
	latestJSONSchemaRevision = `NOT EXISTS (SELECT 1 FROM json_schema_revisions AS newer` +
		` WHERE newer.project_id = r.project_id` +
		` AND newer.schema_id = r.schema_id` +
		` AND newer.created_at > r.created_at)`
)

type jsonSchemaStatements struct{ statement }

func newJSONSchemaStatements(client queryExecutor) jsonSchemaStatements {
	return jsonSchemaStatements{client: client}
}

// CreateJSONSchema implements [service.JSONSchemaStatements].
func (js jsonSchemaStatements) CreateJSONSchema(ctx context.Context, schema *domain.JSONSchema) error {
	if err := ensureManagedID(&schema.RevisionID, domain.PrefixJSONSchemaRevision); err != nil {
		return err
	}
	id := schema.ID
	if err := ensureManagedID(&id, domain.PrefixJSONSchema); err != nil {
		return err
	}
	payload := string(schema.Schema)
	if payload == "" {
		payload = "{}"
	}
	return withTransaction(ctx, js.client, func(ctx context.Context, tx queryExecutor) error {
		// Stamped inside the transaction; see CreateFlowDefinition.
		now := nowUnixNano()
		if err := tx.QueryRow(ctx, createJSONSchemaStmt, schema.ProjectID, id, schema.ObjectType, now).Scan(&schema.ID); err != nil {
			return wrapError(err)
		}
		if _, err := tx.Exec(ctx, createJSONSchemaRevisionStmt,
			schema.ProjectID, schema.RevisionID, schema.ID, schema.Kind.String(), payload, now,
		); err != nil {
			return wrapError(err)
		}
		schema.CreatedAt = timeFromUnixNano(now)
		schema.Schema = []byte(payload)
		rsi := newResourceScopeStatements(tx)
		if err := rsi.UpsertResourceScope(ctx, domain.NewResourceScope(domain.ResourceKindSchema, schema.ProjectID, schema.ID)); err != nil {
			return err
		}
		// The new revision is the newest of its schema, so search answers with
		// it.
		if entry, ok := domain.SchemaSearchEntry(schema); ok {
			return writeSearchEntry(ctx, tx, entry)
		}
		return nil
	})
}

// DeleteJSONSchemaRevision implements [service.JSONSchemaStatements].
func (js jsonSchemaStatements) DeleteJSONSchemaRevision(ctx context.Context, projectID, revisionID string) error {
	return withTransaction(ctx, js.client, func(ctx context.Context, tx queryExecutor) error {
		deleted, err := scanJSONSchemaRow(tx.QueryRow(ctx, jsonSchemaRevisionStmt, projectID, revisionID))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return wrapError(err)
		}
		if _, err := tx.Exec(ctx, deleteJSONSchemaRevisionStmt, projectID, revisionID); err != nil {
			return wrapError(err)
		}
		newest, err := scanJSONSchemaRow(tx.QueryRow(ctx, newestJSONSchemaStmt, projectID, deleted.ID))
		switch {
		case err == nil:
			// The search entry follows the newest revision left.
			if next, ok := domain.SchemaSearchEntry(newest); ok {
				return writeSearchEntry(ctx, tx, next)
			}
			return nil
		case !errors.Is(err, sql.ErrNoRows):
			return wrapError(err)
		}
		if _, err := tx.Exec(ctx, deleteJSONSchemaStmt, projectID, deleted.ID); err != nil {
			return wrapError(err)
		}
		rsi := newResourceScopeStatements(tx)
		if err := rsi.DeleteResourceScope(ctx, domain.ResourceKindSchema, projectID, deleted.ID); err != nil {
			return err
		}
		if entry, ok := domain.SchemaSearchEntry(deleted); ok {
			return deleteSearchEntry(ctx, tx, entry.ProjectID, entry.Kind, entry.Key)
		}
		return nil
	})
}

// GetJSONSchemaRevision implements [service.JSONSchemaStatements].
func (js jsonSchemaStatements) GetJSONSchemaRevision(ctx context.Context, projectID, schemaID string) (*domain.JSONSchema, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, jsonSchemaQuery, &database.ListOptions[domain.JSONSchemaField]{
		Filter: database.And(
			database.Equal(database.Col(domain.JSONSchemaFieldProjectID), projectID),
			database.Equal(database.Col(domain.JSONSchemaFieldRevisionID), schemaID),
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

// GetJSONSchema implements [service.JSONSchemaStatements].
func (js jsonSchemaStatements) GetJSONSchema(ctx context.Context, projectID, id string) (*domain.JSONSchema, error) {
	schema, err := scanJSONSchemaRow(js.client.QueryRow(ctx, newestJSONSchemaStmt, projectID, id))
	if err != nil {
		return nil, wrapError(err)
	}
	return schema, nil
}

// ListUserSchemaRevisionIDs implements [service.JSONSchemaStatements].
func (js jsonSchemaStatements) ListUserSchemaRevisionIDs(ctx context.Context, projectID, revisionID string) ([]string, error) {
	rows, err := js.client.Query(ctx, listUserSchemaRevisionIDsStmt, projectID, revisionID)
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
		if opts.LatestRevision {
			conjuncts = append(conjuncts, latestJSONSchemaRevision)
		}

		query := jsonSchemaQuery
		if opts.IncludeInUse {
			query = jsonSchemaInUseQuery
		}

		var compiler statementCompiler
		if err := compileList(ctx, &compiler, query, filter, jsonSchemaSchema, "s", "id", conjuncts...); err != nil {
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
	if err := row.Scan(&schema.ProjectID, &schema.RevisionID, &schema.ID, &objectType, &kind, &createdNano, &payloadStr); err != nil {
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
		dest := []any{&schema.ProjectID, &schema.RevisionID, &schema.ID, &objectType, &kind, &createdNano, &payloadStr}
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
		SQLName:  "s.project_id",
		Accessor: func(s *domain.JSONSchema) any { return s.ProjectID },
		Coerce:   database.CoerceString,
	},
	domain.JSONSchemaFieldRevisionID: {
		SQLName:  "r.id",
		Accessor: func(s *domain.JSONSchema) any { return s.RevisionID },
		Coerce:   database.CoerceString,
	},
	domain.JSONSchemaFieldID: {
		SQLName:  "s.id",
		Accessor: func(s *domain.JSONSchema) any { return s.ID },
		Coerce:   database.CoerceString,
	},
	domain.JSONSchemaFieldObjectType: {
		SQLName:  "s.object_type",
		Accessor: func(s *domain.JSONSchema) any { return database.NullableValue(s.ObjectType) },
		Coerce:   database.CoerceString,
		Nullable: true,
	},
	domain.JSONSchemaFieldCreatedAt: {
		SQLName:  "r.created_at",
		Accessor: func(s *domain.JSONSchema) any { return s.CreatedAt },
		Coerce:   database.CoerceTime,
	},
	domain.JSONSchemaFieldKind: {
		SQLName:  "r.kind",
		Accessor: func(s *domain.JSONSchema) any { return s.Kind.String() },
		Coerce:   database.CoerceString,
	},
})
