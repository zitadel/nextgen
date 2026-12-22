package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	"github.com/zitadel/nextgen/internal/storage/flowdefinition"
)

const (
	// createFlowDefinitionStmt takes the flow definition of the name, or starts
	// it; see the postgres peer.
	createFlowDefinitionStmt = `INSERT INTO flow_definitions (project_id, id, name, created_at)` +
		` VALUES (?, ?, ?, ?) ON CONFLICT (project_id, name) DO UPDATE SET name = excluded.name RETURNING id`

	createFlowDefinitionRevisionStmt = `INSERT INTO flow_definition_revisions ` +
		`(project_id, id, flow_definition_id, schema_version, purposes, definition, created_at, updated_at) ` +
		`VALUES (?, ?, ?, ?, ?, ?, ?, ?)`

	deleteFlowDefinitionStmt = `DELETE FROM flow_definitions WHERE project_id = ? AND id = ?`

	deleteFlowDefinitionRevisionStmt = `DELETE FROM flow_definition_revisions WHERE project_id = ? AND id = ?`

	flowDefinitionQuery = `SELECT f.project_id, f.id, r.id, f.name, r.schema_version, r.definition, r.created_at, r.updated_at
FROM flow_definitions f
JOIN flow_definition_revisions r
  ON r.project_id = f.project_id AND r.flow_definition_id = f.id`

	flowDefinitionRevisionStmt = flowDefinitionQuery + ` WHERE f.project_id = ? AND r.id = ?`

	// newestFlowDefinitionStmt is one descent of the revision index.
	newestFlowDefinitionStmt = flowDefinitionQuery + ` WHERE f.project_id = ? AND f.id = ? ORDER BY r.created_at DESC LIMIT 1`

	// latestFlowDefinitionRevision keeps only the newest revision of each flow definition;
	// see the postgres peer.
	latestFlowDefinitionRevision = `NOT EXISTS (SELECT 1 FROM flow_definition_revisions AS newer` +
		` WHERE newer.project_id = r.project_id` +
		` AND newer.flow_definition_id = r.flow_definition_id` +
		` AND newer.created_at > r.created_at)`
)

type flowDefinitionStatements struct{ statement }

func newFlowDefinitionStatements(client queryExecutor) flowDefinitionStatements {
	return flowDefinitionStatements{client: client}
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
	var defStr sql.NullString
	if len(content) > 0 {
		defStr = sql.NullString{String: string(content), Valid: true}
	}
	purposes, err := encodeJSON(flowdefinition.PurposeStrings(entity))
	if err != nil {
		return wrapError(err)
	}
	return withTransaction(ctx, f.client, func(ctx context.Context, tx queryExecutor) error {
		// Stamped inside the transaction, so revision order follows
		// transaction order.
		now := nowUnixNano()
		if err := tx.QueryRow(ctx, createFlowDefinitionStmt, entity.ProjectID, id, entity.Name, now).Scan(&entity.ID); err != nil {
			return wrapError(err)
		}
		if _, err := tx.Exec(ctx, createFlowDefinitionRevisionStmt,
			entity.ProjectID, entity.RevisionID, entity.ID, entity.SchemaVersion,
			purposes, defStr, now, now,
		); err != nil {
			return wrapError(err)
		}
		entity.CreatedAt, entity.UpdatedAt = timeFromUnixNano(now), timeFromUnixNano(now)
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
	defer rows.Close()
	def, err := collectExactlyOneRow(rows, f.scanFlowDefinition)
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
	defer rows.Close()
	def, err := collectExactlyOneRow(rows, f.scanFlowDefinition)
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
		if err := compileList(ctx, &compiler, flowDefinitionQuery, opts, flowdefinition.Schema, "f", "id", conjuncts...); err != nil {
			return nil, err
		}
		rows, err := f.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		defer rows.Close()
		defs, err := collectRows(rows, f.scanFlowDefinition)
		if err != nil {
			return nil, wrapError(err)
		}
		return defs, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.FlowDefinition]{Items: defs, NextCursor: nextCursor}, nil
}

// DeleteFlowDefinitionRevision implements [service.FlowDefinitionStatements].
func (f flowDefinitionStatements) DeleteFlowDefinitionRevision(ctx context.Context, projectID, revisionID string) error {
	return withTransaction(ctx, f.client, func(ctx context.Context, tx queryExecutor) error {
		deleted, err := f.flowDefinitionRevision(ctx, tx, projectID, revisionID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return wrapError(err)
		}
		if _, err := tx.Exec(ctx, deleteFlowDefinitionRevisionStmt, projectID, revisionID); err != nil {
			return wrapError(err)
		}
		rows, err := tx.Query(ctx, newestFlowDefinitionStmt, projectID, deleted.ID)
		if err != nil {
			return wrapError(err)
		}
		defer rows.Close()
		newest, err := collectRows(rows, f.scanFlowDefinition)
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

func (f flowDefinitionStatements) flowDefinitionRevision(ctx context.Context, tx queryExecutor, projectID, revisionID string) (*domain.FlowDefinition, error) {
	rows, err := tx.Query(ctx, flowDefinitionRevisionStmt, projectID, revisionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectExactlyOneRow(rows, f.scanFlowDefinition)
}

func (f flowDefinitionStatements) scanFlowDefinition(rows *sql.Rows) (*domain.FlowDefinition, error) {
	var (
		projectID, id, revisionID, name, schemaVersion string
		definitionStr                                  sql.NullString
		createdNano, updatedNano                       int64
	)
	if err := rows.Scan(&projectID, &id, &revisionID, &name, &schemaVersion, &definitionStr, &createdNano, &updatedNano); err != nil {
		return nil, err
	}
	var raw []byte
	if definitionStr.Valid && definitionStr.String != "" {
		raw = []byte(definitionStr.String)
	}
	createdAt := timeFromUnixNano(createdNano)
	updatedAt := timeFromUnixNano(updatedNano)
	return flowdefinition.ToDomain(projectID, id, revisionID, name, schemaVersion, createdAt, updatedAt, raw)
}

var _ service.FlowDefinitionStatements = (*flowDefinitionStatements)(nil)
