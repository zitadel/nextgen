package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	"github.com/zitadel/nextgen/internal/storage/flowdefinition"
)

const (
	purposeArrCast = "::zitadel_nextgen.flow_definition_purposes[]"

	// createFlowDefinitionStmt takes the flow definition of the name, or starts
	// it. The conflict update holds the row until the transaction ends, so a
	// second publish of the name waits and then follows the first.
	createFlowDefinitionStmt = `INSERT INTO zitadel_nextgen.flow_definitions (project_id, id, name)` +
		` VALUES ($1, $2, $3) ON CONFLICT (project_id, name) DO UPDATE SET name = EXCLUDED.name RETURNING id`

	// clock_timestamp() rather than now(), so the publish that waited is the
	// newer one (ADR 063 section 7).
	createFlowDefinitionRevisionStmt = `INSERT INTO zitadel_nextgen.flow_definition_revisions ` +
		`(project_id, id, flow_definition_id, schema_version, purposes, definition, created_at, updated_at) ` +
		`SELECT $1, $2, $3, $4, $5` + purposeArrCast + `, $6::jsonb, stamp, stamp FROM clock_timestamp() AS stamp ` +
		`RETURNING created_at, updated_at`

	deleteFlowDefinitionStmt = `DELETE FROM zitadel_nextgen.flow_definitions WHERE project_id = $1 AND id = $2`

	deleteFlowDefinitionRevisionStmt = `DELETE FROM zitadel_nextgen.flow_definition_revisions WHERE project_id = $1 AND id = $2`

	flowDefinitionQuery = `SELECT f.project_id, f.id, r.id, f.name, r.schema_version, r.definition, r.created_at, r.updated_at
FROM zitadel_nextgen.flow_definitions f
JOIN zitadel_nextgen.flow_definition_revisions r
  ON r.project_id = f.project_id AND r.flow_definition_id = f.id`

	// lockFlowDefinitionRevisionStmt reads a revision and holds its flow
	// definition, so no publish adds a revision while a delete looks for one.
	lockFlowDefinitionRevisionStmt = flowDefinitionQuery + ` WHERE f.project_id = $1 AND r.id = $2 FOR UPDATE OF f`

	// newestFlowDefinitionStmt is one descent of
	// uq_flow_definition_revisions_flow_definition_created_at.
	newestFlowDefinitionStmt = flowDefinitionQuery + ` WHERE f.project_id = $1 AND f.id = $2 ORDER BY r.created_at DESC LIMIT 1`

	// latestFlowDefinitionRevision keeps only the newest revision of each flow definition.
	//
	// The uniqueness of (project_id, flow_definition_id, created_at) makes
	// created_at a total order within a resource, so no tiebreak belongs here.
	//
	// The sub-query deliberately carries no authz predicate, so "newest" is
	// the newest revision that exists rather than the newest the caller may
	// read. Which revision is current is a property of the flow, not of the
	// reader.
	latestFlowDefinitionRevision = `NOT EXISTS (SELECT 1 FROM zitadel_nextgen.flow_definition_revisions newer` +
		` WHERE newer.project_id = r.project_id` +
		` AND newer.flow_definition_id = r.flow_definition_id` +
		` AND newer.created_at > r.created_at)`
)

type flowDefinitionStatements struct{ statement }

func newFlowDefinitionStatements(client queryExecutor) flowDefinitionStatements {
	return flowDefinitionStatements{
		client: client,
	}
}

// CreateFlowDefinition implements [service.FlowDefinitionStatements].
func (f flowDefinitionStatements) CreateFlowDefinition(ctx context.Context, entity *domain.FlowDefinition) error {
	if err := ensureManagedID(&entity.RevisionID, domain.PrefixFlowDefinitionRevision); err != nil {
		return err
	}
	id := entity.ID
	if err := ensureManagedID(&id, domain.PrefixFlowDefinition); err != nil {
		return err
	}
	content, err := flowdefinition.Marshal(entity)
	if err != nil {
		return err
	}
	purposes := flowdefinition.PurposeStrings(entity)
	return withTransaction(ctx, f.client, func(ctx context.Context, tx queryExecutor) error {
		if err := tx.QueryRow(ctx, createFlowDefinitionStmt, entity.ProjectID, id, entity.Name).Scan(&entity.ID); err != nil {
			return wrapError(err)
		}
		if err := tx.QueryRow(ctx, createFlowDefinitionRevisionStmt,
			entity.ProjectID,
			entity.RevisionID,
			entity.ID,
			entity.SchemaVersion,
			purposes,
			content,
		).Scan(&entity.CreatedAt, &entity.UpdatedAt); err != nil {
			return wrapError(err)
		}
		rsi := newResourceScopeStatements(tx)
		if err := rsi.UpsertResourceScope(ctx, domain.NewResourceScope(domain.ResourceKindFlowDefinition, entity.ProjectID, entity.ID)); err != nil {
			return err
		}
		// The new revision is the newest of its flow, so search answers with it.
		return writeSearchEntry(ctx, tx, domain.FlowDefinitionSearchEntry(entity))
	})
}

// GetFlowDefinitionRevision implements [service.FlowDefinitionStatements].
func (f flowDefinitionStatements) GetFlowDefinitionRevision(ctx context.Context, projectID, id string) (*domain.FlowDefinition, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, flowDefinitionQuery, &database.ListOptions[domain.FlowDefinitionField]{
		Filter: database.And(
			database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), projectID),
			database.Equal(database.Col(domain.FlowDefinitionFieldRevisionID), id),
		),
	}, flowdefinition.Schema); err != nil {
		return nil, err
	}

	rows, err := f.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	def, err := pgx.CollectExactlyOneRow(rows, f.scanFlowDefinition)
	if err != nil {
		return nil, wrapError(err)
	}
	return def, nil
}

// GetFlowDefinition implements [service.FlowDefinitionStatements].
func (f flowDefinitionStatements) GetFlowDefinition(ctx context.Context, projectID, id string) (*domain.FlowDefinition, error) {
	rows, err := f.client.Query(ctx, newestFlowDefinitionStmt, projectID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	def, err := pgx.CollectExactlyOneRow(rows, f.scanFlowDefinition)
	if err != nil {
		return nil, wrapError(err)
	}
	return def, nil
}

// ListFlowDefinitions implements [service.FlowDefinitionStatements].
func (f flowDefinitionStatements) ListFlowDefinitions(ctx context.Context, filter *database.ListOptions[domain.FlowDefinitionField], queryOpts service.FlowDefinitionQueryOptions) (*database.ListResult[*domain.FlowDefinition], error) {
	opts := flowdefinition.EnsureListOptions(filter)
	defs, nextCursor, err := pagination.Page(opts.Pagination, flowdefinition.Schema, func(limit uint32) ([]*domain.FlowDefinition, error) {
		opts := opts.WithLimit(limit)

		var conjuncts []string
		if queryOpts.LatestRevision {
			conjuncts = append(conjuncts, latestFlowDefinitionRevision)
		}

		var compiler statementCompiler
		err := compileList(ctx, &compiler, flowDefinitionQuery, opts, flowdefinition.Schema, "f", "id", conjuncts...)
		if err != nil {
			return nil, err
		}

		rows, err := f.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		defs, err := pgx.CollectRows(rows, f.scanFlowDefinition)
		if err != nil {
			return nil, wrapError(err)
		}

		return defs, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.FlowDefinition]{
		Items:      defs,
		NextCursor: nextCursor,
	}, nil
}

// DeleteFlowDefinitionRevision implements [service.FlowDefinitionStatements].
func (f flowDefinitionStatements) DeleteFlowDefinitionRevision(ctx context.Context, projectID, revisionID string) error {
	return withTransaction(ctx, f.client, func(ctx context.Context, tx queryExecutor) error {
		rows, err := tx.Query(ctx, lockFlowDefinitionRevisionStmt, projectID, revisionID)
		if err != nil {
			return wrapError(err)
		}
		deleted, err := pgx.CollectExactlyOneRow(rows, f.scanFlowDefinition)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return wrapError(err)
		}
		if _, err := tx.Exec(ctx, deleteFlowDefinitionRevisionStmt, projectID, revisionID); err != nil {
			return wrapError(err)
		}
		rows, err = tx.Query(ctx, newestFlowDefinitionStmt, projectID, deleted.ID)
		if err != nil {
			return wrapError(err)
		}
		newest, err := pgx.CollectRows(rows, f.scanFlowDefinition)
		if err != nil {
			return wrapError(err)
		}
		if len(newest) > 0 {
			// The search entry follows the newest revision left.
			return writeSearchEntry(ctx, tx, domain.FlowDefinitionSearchEntry(newest[0]))
		}
		if _, err := tx.Exec(ctx, deleteFlowDefinitionStmt, projectID, deleted.ID); err != nil {
			return wrapError(err)
		}
		rsi := newResourceScopeStatements(tx)
		if err := rsi.DeleteResourceScope(ctx, domain.ResourceKindFlowDefinition, projectID, deleted.ID); err != nil {
			return err
		}
		return deleteSearchEntry(ctx, tx, projectID, domain.ResourceKindFlowDefinition, deleted.Name)
	})
}

func (f flowDefinitionStatements) scanFlowDefinition(row pgx.CollectableRow) (*domain.FlowDefinition, error) {
	var (
		projectID, id, revisionID, name, schemaVersion string
		definition                                     []byte
		createdAt, updatedAt                           time.Time
	)
	if err := row.Scan(&projectID, &id, &revisionID, &name, &schemaVersion, &definition, &createdAt, &updatedAt); err != nil {
		return nil, err
	}
	return flowdefinition.ToDomain(projectID, id, revisionID, name, schemaVersion, createdAt, updatedAt, definition)
}

var _ service.FlowDefinitionStatements = (*flowDefinitionStatements)(nil)
