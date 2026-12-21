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
	// createBrandingStmt appends a revision. Without a given branding id ($3)
	// it joins the project's branding, else takes the minted one ($5).
	createBrandingStmt = `INSERT INTO zitadel_nextgen.branding (project_id, id, branding_id, definition)` +
		` VALUES ($1, $2, COALESCE(NULLIF($3, ''), (SELECT o.branding_id FROM zitadel_nextgen.branding o` +
		` WHERE o.project_id = $1 ORDER BY o.created_at DESC LIMIT 1), $5), $4) RETURNING branding_id, created_at`
	brandingQuery = `SELECT project_id, branding_id, id, created_at, definition FROM zitadel_nextgen.branding`
	// newestBrandingStmt is one descent of idx_branding_resource_revision.
	newestBrandingStmt = brandingQuery + ` WHERE project_id = $1 AND branding_id = $2 ORDER BY created_at DESC LIMIT 1`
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
	var mintedID string
	if err := ensureManagedID(&mintedID, domain.PrefixBranding); err != nil {
		return err
	}
	definition, err := branding.Marshal(entity)
	if err != nil {
		return err
	}
	return withTransaction(ctx, b.client, func(ctx context.Context, tx queryExecutor) error {
		if entity.ID == "" {
			if err := lockRevisionHandle(ctx, tx, "brnd", entity.ProjectID, ""); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, createBrandingStmt, entity.ProjectID, entity.RevisionID, entity.ID, definition, mintedID).
			Scan(&entity.ID, &entity.CreatedAt); err != nil {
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
		if err := compileList(ctx, &compiler, brandingQuery, filter, branding.Schema, "zitadel_nextgen.branding", "branding_id"); err != nil {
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
