package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
)

const (
	// createJSONSchemaStmt takes the schema of the object type, or starts it;
	// see createFlowDefinitionStmt. A NULL object type always starts one.
	createJSONSchemaStmt = `INSERT INTO zitadel_nextgen.json_schemas (project_id, id, object_type)` +
		` VALUES ($1, $2, $3) ON CONFLICT (project_id, object_type) WHERE object_type IS NOT NULL` +
		` DO UPDATE SET object_type = EXCLUDED.object_type RETURNING id`

	// clock_timestamp() for the reason createFlowDefinitionRevisionStmt gives.
	createJSONSchemaRevisionStmt = `INSERT INTO zitadel_nextgen.json_schema_revisions (project_id, id, schema_id, kind, payload, created_at)` +
		` VALUES ($1, $2, $3, $4, $5, clock_timestamp()) RETURNING created_at, payload`
)

type jsonSchemaStatements struct{ statement }

func newJSONSchemaStatements(client queryExecutor) jsonSchemaStatements {
	return jsonSchemaStatements{
		client: client,
	}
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
	return withTransaction(ctx, js.client, func(ctx context.Context, tx queryExecutor) error {
		if err := tx.QueryRow(ctx, createJSONSchemaStmt, schema.ProjectID, id, schema.ObjectType).Scan(&schema.ID); err != nil {
			return wrapError(err)
		}
		if err := tx.QueryRow(ctx, createJSONSchemaRevisionStmt, schema.ProjectID, schema.RevisionID, schema.ID, schema.Kind.String(), schema.Schema).
			Scan(&schema.CreatedAt, &schema.Schema); err != nil {
			return wrapError(err)
		}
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

const deleteJSONSchemaStmt = `DELETE FROM zitadel_nextgen.json_schemas WHERE project_id = $1 AND id = $2`

const deleteJSONSchemaRevisionStmt = `DELETE FROM zitadel_nextgen.json_schema_revisions WHERE project_id = $1 AND id = $2`

// lockJSONSchemaRevisionStmt reads a revision and holds its schema; see
// lockFlowDefinitionRevisionStmt.
const lockJSONSchemaRevisionStmt = jsonSchemaQuery + ` WHERE s.project_id = $1 AND r.id = $2 FOR UPDATE OF s`

// newestJSONSchemaStmt is one descent of
// uq_json_schema_revisions_schema_created_at.
const newestJSONSchemaStmt = jsonSchemaQuery + ` WHERE s.project_id = $1 AND s.id = $2 ORDER BY r.created_at DESC LIMIT 1`

// DeleteJSONSchemaRevision implements [service.JSONSchemaStatements].
func (js jsonSchemaStatements) DeleteJSONSchemaRevision(ctx context.Context, projectID, revisionID string) error {
	return withTransaction(ctx, js.client, func(ctx context.Context, tx queryExecutor) error {
		rows, err := tx.Query(ctx, lockJSONSchemaRevisionStmt, projectID, revisionID)
		if err != nil {
			return wrapError(err)
		}
		deleted, err := pgx.CollectRows(rows, jsonSchemaScanner(false))
		if err != nil {
			return wrapError(err)
		}
		if len(deleted) == 0 {
			return nil
		}
		if _, err := tx.Exec(ctx, deleteJSONSchemaRevisionStmt, projectID, revisionID); err != nil {
			return wrapError(err)
		}
		rows, err = tx.Query(ctx, newestJSONSchemaStmt, projectID, deleted[0].ID)
		if err != nil {
			return wrapError(err)
		}
		newest, err := pgx.CollectRows(rows, jsonSchemaScanner(false))
		if err != nil {
			return wrapError(err)
		}
		if len(newest) > 0 {
			// The search entry follows the newest revision left.
			if next, ok := domain.SchemaSearchEntry(newest[0]); ok {
				return writeSearchEntry(ctx, tx, next)
			}
			return nil
		}
		if _, err := tx.Exec(ctx, deleteJSONSchemaStmt, projectID, deleted[0].ID); err != nil {
			return wrapError(err)
		}
		rsi := newResourceScopeStatements(tx)
		if err := rsi.DeleteResourceScope(ctx, domain.ResourceKindSchema, projectID, deleted[0].ID); err != nil {
			return err
		}
		if entry, ok := domain.SchemaSearchEntry(deleted[0]); ok {
			return deleteSearchEntry(ctx, tx, entry.ProjectID, entry.Kind, entry.Key)
		}
		return nil
	})
}

const (
	jsonSchemaColumns = `SELECT s.project_id, r.id, s.id, s.object_type, r.kind, r.created_at, r.payload`

	jsonSchemaTables = `
FROM zitadel_nextgen.json_schemas s
JOIN zitadel_nextgen.json_schema_revisions r
  ON r.project_id = s.project_id AND r.schema_id = s.id`

	jsonSchemaQuery = jsonSchemaColumns + jsonSchemaTables
)

const listUserSchemaRevisionIDsStmt = `SELECT r.id
FROM zitadel_nextgen.json_schema_revisions target
JOIN zitadel_nextgen.json_schema_revisions r
  ON r.project_id = target.project_id
 AND r.kind = 'user-schema'
 AND r.schema_id = target.schema_id
WHERE target.project_id = $1
  AND target.id = $2
ORDER BY r.created_at, r.id`

// jsonSchemaInUseQuery is jsonSchemaQuery plus whether any user is on the row's
// revision. The EXISTS is one probe of idx_users_schema_url per listed row, so
// its cost follows the page, not the user count, and it adds no rows.
const jsonSchemaInUseQuery = jsonSchemaColumns +
	`, EXISTS (SELECT 1 FROM zitadel_nextgen.users u WHERE u.project_id = r.project_id AND u.schema_url = r.id)` +
	jsonSchemaTables

// latestJSONSchemaRevision keeps only the newest revision of each schema.
//
// The uniqueness of (project_id, schema_id, created_at) makes created_at a
// total order within a schema, so no tiebreak belongs in here.
//
// The sub-query deliberately carries no authz predicate, so "newest" is the
// newest revision that exists rather than the newest the caller may read.
// Which revision is current is a property of the schema, not of the reader,
// and returning a replaced revision as the current one would have callers
// write against a schema their peers have already moved off.
const latestJSONSchemaRevision = `NOT EXISTS (SELECT 1 FROM zitadel_nextgen.json_schema_revisions newer` +
	` WHERE newer.project_id = r.project_id` +
	` AND newer.schema_id = r.schema_id` +
	` AND newer.created_at > r.created_at)`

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
	schema, err := pgx.CollectExactlyOneRow(rows, jsonSchemaScanner(false))
	if err != nil {
		return nil, wrapError(err)
	}
	return schema, nil
}

// GetJSONSchema implements [service.JSONSchemaStatements].
func (js jsonSchemaStatements) GetJSONSchema(ctx context.Context, projectID, id string) (*domain.JSONSchema, error) {
	rows, err := js.client.Query(ctx, newestJSONSchemaStmt, projectID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	schema, err := pgx.CollectExactlyOneRow(rows, jsonSchemaScanner(false))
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
	urls, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, wrapError(err)
	}
	if len(urls) == 0 {
		return nil, wrapError(pgx.ErrNoRows)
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

		schemas, err := pgx.CollectRows(rows, jsonSchemaScanner(opts.IncludeInUse))
		if err != nil {
			return nil, wrapError(err)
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

func jsonSchemaScanner(withInUse bool) pgx.RowToFunc[*domain.JSONSchema] {
	return func(row pgx.CollectableRow) (*domain.JSONSchema, error) {
		schema := new(domain.JSONSchema)
		var kind string
		dest := []any{&schema.ProjectID, &schema.RevisionID, &schema.ID, &schema.ObjectType, &kind, &schema.CreatedAt, &schema.Schema}
		if withInUse {
			schema.InUse = new(bool)
			dest = append(dest, schema.InUse)
		}
		if err := row.Scan(dest...); err != nil {
			return nil, err
		}
		parsedKind, err := domain.JSONSchemaKindString(kind)
		if err != nil {
			return nil, err
		}
		schema.Kind = parsedKind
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
