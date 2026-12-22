package sqlite

import (
	"context"
	"database/sql"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/branding"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
)

const (
	// createBrandingStmt takes the project's branding, or starts it; see the
	// postgres peer.
	createBrandingStmt = `INSERT INTO branding (project_id, id, created_at)` +
		` VALUES (?, ?, ?) ON CONFLICT (project_id) DO UPDATE SET project_id = excluded.project_id RETURNING id`

	createBrandingRevisionStmt = `INSERT INTO branding_revisions (project_id, id, branding_id, definition, created_at)` +
		` VALUES (?, ?, ?, ?, ?)`

	brandingQuery = `SELECT b.project_id, b.id, r.id, r.created_at, r.definition
FROM branding b
JOIN branding_revisions r
  ON r.project_id = b.project_id AND r.branding_id = b.id`

	// newestBrandingStmt is one descent of the revision index.
	newestBrandingStmt = brandingQuery + ` WHERE b.project_id = ? AND b.id = ? ORDER BY r.created_at DESC LIMIT 1`
)

type brandingStatements struct{ statement }

func newBrandingStatements(client queryExecutor) brandingStatements {
	return brandingStatements{client: client}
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
	raw, err := branding.Marshal(entity)
	if err != nil {
		return err
	}
	var defArg any
	if len(raw) > 0 {
		defArg = string(raw)
	}
	return withTransaction(ctx, b.client, func(ctx context.Context, tx queryExecutor) error {
		// Stamped inside the transaction; see CreateFlowDefinition.
		now := nowUnixNano()
		if err := tx.QueryRow(ctx, createBrandingStmt, entity.ProjectID, id, now).Scan(&entity.ID); err != nil {
			return wrapError(err)
		}
		if _, err := tx.Exec(ctx, createBrandingRevisionStmt, entity.ProjectID, entity.RevisionID, entity.ID, defArg, now); err != nil {
			return wrapError(err)
		}
		entity.CreatedAt = timeFromUnixNano(now)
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
	defer rows.Close()
	item, err := collectExactlyOneRow(rows, scanBranding)
	if err != nil {
		return nil, wrapError(err)
	}
	return item, nil
}

// GetBranding implements [service.BrandingStatements].
func (b brandingStatements) GetBranding(ctx context.Context, projectID, id string) (*domain.Branding, error) {
	rows, err := b.client.Query(ctx, newestBrandingStmt, projectID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	item, err := collectExactlyOneRow(rows, scanBranding)
	if err != nil {
		return nil, wrapError(err)
	}
	return item, nil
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
		defer rows.Close()
		items, err := collectRows(rows, scanBranding)
		if err != nil {
			return nil, wrapError(err)
		}
		return items, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.Branding]{Items: items, NextCursor: nextCursor}, nil
}

func scanBranding(rows *sql.Rows) (*domain.Branding, error) {
	var (
		projectID, id, revisionID string
		createdNano               int64
		definition                sql.NullString
	)
	if err := rows.Scan(&projectID, &id, &revisionID, &createdNano, &definition); err != nil {
		return nil, err
	}
	createdAt := timeFromUnixNano(createdNano)
	var raw []byte
	if definition.Valid && definition.String != "" {
		raw = []byte(definition.String)
	}
	return branding.ToDomain(projectID, id, revisionID, createdAt, raw)
}

var _ service.BrandingStatements = (*brandingStatements)(nil)
