package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	"github.com/zitadel/nextgen/internal/storage/oauthsettings"
)

const (
	createOAuthSettingsStmt = `INSERT INTO zitadel_nextgen.oauth_settings (project_id, id, definition) VALUES ($1, $2, $3) RETURNING created_at`
	oauthSettingsQuery      = `SELECT project_id, id, created_at, definition FROM zitadel_nextgen.oauth_settings`
)

type oauthSettingsStatements struct{ statement }

func newOAuthSettingsStatements(client queryExecutor) oauthSettingsStatements {
	return oauthSettingsStatements{
		client: client,
	}
}

// CreateOAuthSettings implements [service.OAuthSettingsStatements].
func (o oauthSettingsStatements) CreateOAuthSettings(ctx context.Context, entity *domain.OAuthSettings) error {
	if err := ensureManagedID(&entity.ID, domain.PrefixOAuthSettings); err != nil {
		return err
	}
	definition, err := oauthsettings.MarshalDefinition(entity)
	if err != nil {
		return err
	}
	return withTransaction(ctx, o.client, func(ctx context.Context, tx queryExecutor) error {
		if err := tx.QueryRow(ctx, createOAuthSettingsStmt, entity.ProjectID, entity.ID, json.RawMessage(definition)).
			Scan(&entity.CreatedAt); err != nil {
			return wrapError(err)
		}
		entity.CreatedAt = entity.CreatedAt.UTC()
		rsi := newResourceScopeStatements(tx)
		return rsi.UpsertResourceScope(ctx, domain.NewResourceScope(domain.ResourceKindOAuthSettings, entity.ProjectID, entity.ID))
	})
}

// GetOAuthSettingsByID implements [service.OAuthSettingsStatements].
func (o oauthSettingsStatements) GetOAuthSettingsByID(ctx context.Context, projectID, id string) (*domain.OAuthSettings, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, oauthSettingsQuery, &database.ListOptions[domain.OAuthSettingsField]{
		Filter: database.And(
			database.Equal(database.Col(domain.OAuthSettingsFieldProjectID), projectID),
			database.Equal(database.Col(domain.OAuthSettingsFieldID), id),
		),
	}, oauthsettings.Schema); err != nil {
		return nil, err
	}

	rows, err := o.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	entity, err := pgx.CollectExactlyOneRow(rows, o.scanOAuthSettings)
	if err != nil {
		return nil, wrapError(err)
	}
	return entity, nil
}

// ListOAuthSettings implements [service.OAuthSettingsStatements].
func (o oauthSettingsStatements) ListOAuthSettings(ctx context.Context, filter *database.ListOptions[domain.OAuthSettingsField]) (*database.ListResult[*domain.OAuthSettings], error) {
	items, nextCursor, err := pagination.Page(filter.Pagination, oauthsettings.Schema, func(limit uint32) ([]*domain.OAuthSettings, error) {
		filter := filter.WithLimit(limit)
		var compiler statementCompiler
		if err := compileList(ctx, &compiler, oauthSettingsQuery, filter, oauthsettings.Schema, "zitadel_nextgen.oauth_settings", "id"); err != nil {
			return nil, err
		}

		rows, err := o.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}

		items, err := pgx.CollectRows(rows, o.scanOAuthSettings)
		if err != nil {
			return nil, wrapError(err)
		}

		return items, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.OAuthSettings]{
		Items:      items,
		NextCursor: nextCursor,
	}, nil
}

func (o oauthSettingsStatements) scanOAuthSettings(row pgx.CollectableRow) (*domain.OAuthSettings, error) {
	var (
		projectID  string
		id         string
		createdAt  time.Time
		definition []byte
	)
	if err := row.Scan(&projectID, &id, &createdAt, &definition); err != nil {
		return nil, err
	}
	return oauthsettings.ToDomain(projectID, id, createdAt, definition)
}

var _ service.OAuthSettingsStatements = (*oauthSettingsStatements)(nil)
