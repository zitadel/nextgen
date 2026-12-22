package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/branding"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
)

const (
	// createBrandingStmt takes the project's branding, or starts it; see
	// createFlowDefinitionStmt.
	createBrandingStmt = `INSERT INTO zitadel_nextgen.branding (project_id, id)` +
		` VALUES ($1, $2) ON CONFLICT (project_id) DO UPDATE SET project_id = EXCLUDED.project_id RETURNING id`

	// clock_timestamp() for the reason createFlowDefinitionRevisionStmt gives.
	createBrandingRevisionStmt = `INSERT INTO zitadel_nextgen.branding_revisions (project_id, id, branding_id, definition, created_at)` +
		` VALUES ($1, $2, $3, $4, clock_timestamp()) RETURNING created_at`

	brandingQuery = `SELECT b.project_id, b.id, r.id, r.created_at, r.definition
FROM zitadel_nextgen.branding b
JOIN zitadel_nextgen.branding_revisions r
  ON r.project_id = b.project_id AND r.branding_id = b.id`

	// newestBrandingStmt is one descent of
	// uq_branding_revisions_branding_created_at.
	newestBrandingStmt = brandingQuery + ` WHERE b.project_id = $1 AND b.id = $2 ORDER BY r.created_at DESC LIMIT 1`
)

type brandingStatements struct{ statement }

func newBrandingStatements(client queryExecutor) brandingStatements {
	return brandingStatements{
		client: client,
	}
}

// CreateBranding implements [service.BrandingStatements].
func (b brandingStatements) CreateBranding(ctx context.Context, entity *domain.Branding) error {
	if err := ensureManagedID(&entity.RevisionID, domain.PrefixBrandingRevision); err != nil {
		return err
	}
	id := entity.ID
	if err := ensureManagedID(&id, domain.PrefixBranding); err != nil {
		return err
	}
	definition, err := branding.Marshal(entity)
	if err != nil {
		return err
	}
	return withTransaction(ctx, b.client, func(ctx context.Context, tx queryExecutor) error {
		if err := tx.QueryRow(ctx, createBrandingStmt, entity.ProjectID, id).Scan(&entity.ID); err != nil {
			return wrapError(err)
		}
		if err := tx.QueryRow(ctx, createBrandingRevisionStmt, entity.ProjectID, entity.RevisionID, entity.ID, definition).
			Scan(&entity.CreatedAt); err != nil {
			return wrapError(err)
		}
		rsi := newResourceScopeStatements(tx)
		return rsi.UpsertResourceScope(ctx, domain.NewResourceScope(domain.ResourceKindBranding, entity.ProjectID, entity.ID))
	})
}

// GetBrandingRevision implements [service.BrandingStatements].
func (b brandingStatements) GetBrandingRevision(ctx context.Context, projectID, id string) (*domain.Branding, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, brandingQuery, &database.ListOptions[domain.BrandingField]{
		Filter: database.And(
			database.Equal(database.Col(domain.BrandingFieldProjectID), projectID),
			database.Equal(database.Col(domain.BrandingFieldRevisionID), id),
		),
	}, branding.Schema); err != nil {
		return nil, err
	}

	rows, err := b.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	entity, err := pgx.CollectExactlyOneRow(rows, b.scanBranding)
	if err != nil {
		return nil, wrapError(err)
	}
	return entity, nil
}

// GetBranding implements [service.BrandingStatements].
func (b brandingStatements) GetBranding(ctx context.Context, projectID, id string) (*domain.Branding, error) {
	rows, err := b.client.Query(ctx, newestBrandingStmt, projectID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	entity, err := pgx.CollectExactlyOneRow(rows, b.scanBranding)
	if err != nil {
		return nil, wrapError(err)
	}
	return entity, nil
}

// ListBrandings implements [service.BrandingStatements].
func (b brandingStatements) ListBrandings(ctx context.Context, filter *database.ListOptions[domain.BrandingField]) (*database.ListResult[*domain.Branding], error) {
	items, nextCursor, err := pagination.Page(filter.Pagination, branding.Schema, func(limit uint32) ([]*domain.Branding, error) {
		filter := filter.WithLimit(limit)
		var compiler statementCompiler
		if err := compileList(ctx, &compiler, brandingQuery, filter, branding.Schema, "b", "id"); err != nil {
			return nil, err
		}

		rows, err := b.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}

		items, err := pgx.CollectRows(rows, b.scanBranding)
		if err != nil {
			return nil, wrapError(err)
		}

		return items, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.Branding]{
		Items:      items,
		NextCursor: nextCursor,
	}, nil
}

func (b brandingStatements) scanBranding(row pgx.CollectableRow) (*domain.Branding, error) {
	var (
		projectID, id, revisionID string
		createdAt                 time.Time
		definition                []byte
	)
	if err := row.Scan(&projectID, &id, &revisionID, &createdAt, &definition); err != nil {
		return nil, err
	}
	return branding.ToDomain(projectID, id, revisionID, createdAt, definition)
}

var _ service.BrandingStatements = (*brandingStatements)(nil)
