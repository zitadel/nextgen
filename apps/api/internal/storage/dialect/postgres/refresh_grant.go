package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/muhlemmer/gu"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const (
	refreshGrantColumns    = `project_id, id, token_id, previous_token_id, rotated_at, client_id, user_id, session_id, created_at, expires_at, login_config_version`
	createRefreshGrantStmt = `INSERT INTO zitadel_nextgen.refresh_grants` +
		` (project_id, id, token_id, client_id, user_id, session_id, expires_at, login_config_version)` +
		` VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING created_at`
	getRefreshGrantStmt    = `SELECT ` + refreshGrantColumns + ` FROM zitadel_nextgen.refresh_grants WHERE project_id = $1 AND id = $2`
	rotateRefreshGrantStmt = `UPDATE zitadel_nextgen.refresh_grants SET previous_token_id = token_id, token_id = $4, rotated_at = $5, expires_at = $6` +
		` WHERE project_id = $1 AND id = $2 AND token_id = $3`
	deleteRefreshGrantStmt           = `DELETE FROM zitadel_nextgen.refresh_grants WHERE project_id = $1 AND id = $2`
	deleteRefreshGrantsBySessionStmt = `DELETE FROM zitadel_nextgen.refresh_grants WHERE project_id = $1 AND session_id = $2`
	listRefreshGrantsByVersionStmt   = `SELECT ` + refreshGrantColumns + ` FROM zitadel_nextgen.refresh_grants WHERE project_id = $1 AND login_config_version = $2 ORDER BY id`
)

type refreshGrantStatements struct{ statement }

func newRefreshGrantStatements(client queryExecutor) refreshGrantStatements {
	return refreshGrantStatements{client: client}
}

// CreateRefreshGrant implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) CreateRefreshGrant(ctx context.Context, grant *domain.RefreshGrant) error {
	if err := ensureManagedID(&grant.ID, domain.PrefixRefreshGrant); err != nil {
		return err
	}
	if err := s.client.QueryRow(ctx, createRefreshGrantStmt,
		grant.ProjectID,
		grant.ID,
		grant.TokenID,
		grant.ClientID,
		grant.UserID,
		grant.SessionID,
		grant.ExpiresAt,
		nullIfEmpty(grant.LoginConfigVersion),
	).Scan(&grant.CreatedAt); err != nil {
		return wrapError(err)
	}
	return nil
}

// GetRefreshGrant implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) GetRefreshGrant(ctx context.Context, projectID, id string) (*domain.RefreshGrant, error) {
	rows, err := s.client.Query(ctx, getRefreshGrantStmt, projectID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	grant, err := pgx.CollectExactlyOneRow(rows, scanRefreshGrant)
	if err != nil {
		return nil, wrapError(err)
	}
	return grant, nil
}

// RotateRefreshGrant implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) RotateRefreshGrant(ctx context.Context, projectID, id, tokenID, nextTokenID string, now, expiresAt time.Time) error {
	tag, err := s.client.Exec(ctx, rotateRefreshGrantStmt, projectID, id, tokenID, nextTokenID, now, expiresAt)
	if err != nil {
		return wrapError(err)
	}
	if tag.RowsAffected() == 0 {
		return database.NewNoRowFoundError(nil)
	}
	return nil
}

// DeleteRefreshGrant implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) DeleteRefreshGrant(ctx context.Context, projectID, id string) (bool, error) {
	tag, err := s.client.Exec(ctx, deleteRefreshGrantStmt, projectID, id)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() > 0, nil
}

// DeleteRefreshGrantsBySessionID implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) DeleteRefreshGrantsBySessionID(ctx context.Context, projectID, sessionID string) error {
	_, err := s.client.Exec(ctx, deleteRefreshGrantsBySessionStmt, projectID, sessionID)
	return wrapError(err)
}

// ListRefreshGrantsByLoginConfigVersion implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) ListRefreshGrantsByLoginConfigVersion(ctx context.Context, projectID, version string) ([]*domain.RefreshGrant, error) {
	rows, err := s.client.Query(ctx, listRefreshGrantsByVersionStmt, projectID, version)
	if err != nil {
		return nil, wrapError(err)
	}
	grants, err := pgx.CollectRows(rows, scanRefreshGrant)
	if err != nil {
		return nil, wrapError(err)
	}
	return grants, nil
}

func scanRefreshGrant(row pgx.CollectableRow) (*domain.RefreshGrant, error) {
	var (
		grant    domain.RefreshGrant
		previous *string
		version  *string
	)
	if err := row.Scan(
		&grant.ProjectID,
		&grant.ID,
		&grant.TokenID,
		&previous,
		&grant.RotatedAt,
		&grant.ClientID,
		&grant.UserID,
		&grant.SessionID,
		&grant.CreatedAt,
		&grant.ExpiresAt,
		&version,
	); err != nil {
		return nil, err
	}
	grant.PreviousTokenID = gu.Value(previous)
	grant.LoginConfigVersion = gu.Value(version)
	return &grant, nil
}

var _ service.RefreshGrantStatements = (*refreshGrantStatements)(nil)
