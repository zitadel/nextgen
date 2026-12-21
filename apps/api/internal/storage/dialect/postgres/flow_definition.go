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

	// createFlowDefinitionStmt appends a revision. Without a given resource id
	// ($3) it joins the resource of the newest revision of the same name, else
	// takes the minted one ($8).
	createFlowDefinitionStmt = `INSERT INTO zitadel_nextgen.flow_definitions ` +
		`(project_id, id, flow_definition_id, name, schema_version, purposes, definition, created_at, updated_at) ` +
		`VALUES ($1, $2, COALESCE(NULLIF($3, ''), (SELECT o.flow_definition_id FROM zitadel_nextgen.flow_definitions o` +
		` WHERE o.project_id = $1 AND o.name = $4 ORDER BY o.created_at DESC LIMIT 1), $8),` +
		` $4, $5, $6` + purposeArrCast + `, $7, NOW(), NOW()) RETURNING flow_definition_id, created_at, updated_at`

	deleteFlowDefinitionStmt = `DELETE FROM zitadel_nextgen.flow_definitions WHERE project_id = $1 AND id = $2 RETURNING flow_definition_id, name`

	flowDefinitionQuery = `SELECT project_id, flow_definition_id, id, name, schema_version, definition, created_at, updated_at ` +
		`FROM zitadel_nextgen.flow_definitions`

	// newestFlowDefinitionStmt is one descent of
	// idx_flow_definitions_resource_revision.
	newestFlowDefinitionStmt = flowDefinitionQuery + ` WHERE project_id = $1 AND flow_definition_id = $2 ORDER BY created_at DESC LIMIT 1`

	// latestFlowDefinitionRevision keeps only the newest revision of each flow definition.
	//
	// The uniqueness of (project_id, flow_definition_id, created_at) makes
	// created_at a total order within a resource, so no tiebreak belongs here.
	//
	// The sub-query deliberately carries no authz predicate, so "newest" is
	// the newest revision that exists rather than the newest the caller may
	// read. Which revision is current is a property of the flow, not of the
	// reader.
	latestFlowDefinitionRevision = `NOT EXISTS (SELECT 1 FROM zitadel_nextgen.flow_definitions newer` +
		` WHERE newer.project_id = zitadel_nextgen.flow_definitions.project_id` +
		` AND newer.flow_definition_id = zitadel_nextgen.flow_definitions.flow_definition_id` +
		` AND newer.created_at > zitadel_nextgen.flow_definitions.created_at)`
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
	var mintedID string
	if err := ensureManagedID(&mintedID, domain.PrefixFlowDefinition); err != nil {
		return err
	}
	content, err := flowdefinition.Marshal(entity)
	if err != nil {
		return err
	}
	purposes := flowdefinition.PurposeStrings(entity)
	return withTransaction(ctx, f.client, func(ctx context.Context, tx queryExecutor) error {
		if entity.ID == "" {
			if err := lockRevisionHandle(ctx, tx, "flowdef", entity.ProjectID, entity.Name); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, createFlowDefinitionStmt,
			entity.ProjectID,
			entity.RevisionID,
			entity.ID,
			entity.Name,
			entity.SchemaVersion,
			purposes,
			content,
			mintedID,
		).Scan(&entity.ID, &entity.CreatedAt, &entity.UpdatedAt); err != nil {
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
		err := compileList(ctx, &compiler, flowDefinitionQuery, opts, flowdefinition.Schema, "zitadel_nextgen.flow_definitions", "flow_definition_id", conjuncts...)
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
		var id, name string
		if err := tx.QueryRow(ctx, deleteFlowDefinitionStmt, projectID, revisionID).Scan(&id, &name); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return wrapError(err)
		}
		rows, err := tx.Query(ctx, newestFlowDefinitionStmt, projectID, id)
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
		rsi := newResourceScopeStatements(tx)
		if err := rsi.DeleteResourceScope(ctx, domain.ResourceKindFlowDefinition, projectID, id); err != nil {
			return err
		}
		return deleteSearchEntry(ctx, tx, projectID, domain.ResourceKindFlowDefinition, name)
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
