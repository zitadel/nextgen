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
	refreshGrantColumns    = `project_id, id, token_id, previous_token_id, rotated_at, client_id, user_id, session_id, lasting, created_at, expires_at`
	createRefreshGrantStmt = `INSERT INTO zitadel_nextgen.refresh_grants` +
		` (project_id, id, token_id, client_id, user_id, session_id, lasting, expires_at)` +
		` VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING created_at`
	getRefreshGrantStmt    = `SELECT ` + refreshGrantColumns + ` FROM zitadel_nextgen.refresh_grants WHERE project_id = $1 AND id = $2`
	rotateRefreshGrantStmt = `UPDATE zitadel_nextgen.refresh_grants SET previous_token_id = token_id, token_id = $4, rotated_at = $5, expires_at = $6` +
		` WHERE project_id = $1 AND id = $2 AND token_id = $3`
	deleteRefreshGrantStmt           = `DELETE FROM zitadel_nextgen.refresh_grants WHERE project_id = $1 AND id = $2`
	deleteRefreshGrantsBySessionStmt = `DELETE FROM zitadel_nextgen.refresh_grants WHERE project_id = $1 AND session_id = $2 AND NOT lasting`
	deleteRefreshGrantsByUserStmt    = `DELETE FROM zitadel_nextgen.refresh_grants WHERE project_id = $1 AND user_id = $2`
)

type refreshGrantStatements struct{ statement }

func newRefreshGrantStatements(client queryExecutor) refreshGrantStatements {
	return refreshGrantStatements{statement: statement{client: client}}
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
		grant.Lasting,
		grant.ExpiresAt,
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
func (s refreshGrantStatements) DeleteRefreshGrant(ctx context.Context, projectID, id string) error {
	_, err := s.client.Exec(ctx, deleteRefreshGrantStmt, projectID, id)
	return wrapError(err)
}

// DeleteRefreshGrantsBySessionID implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) DeleteRefreshGrantsBySessionID(ctx context.Context, projectID, sessionID string) error {
	_, err := s.client.Exec(ctx, deleteRefreshGrantsBySessionStmt, projectID, sessionID)
	return wrapError(err)
}

// DeleteRefreshGrantsByUserID implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) DeleteRefreshGrantsByUserID(ctx context.Context, projectID, userID string) (int64, error) {
	tag, err := s.client.Exec(ctx, deleteRefreshGrantsByUserStmt, projectID, userID)
	if err != nil {
		return 0, wrapError(err)
	}
	return tag.RowsAffected(), nil
}

func scanRefreshGrant(row pgx.CollectableRow) (*domain.RefreshGrant, error) {
	var (
		grant    domain.RefreshGrant
		previous *string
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
		&grant.Lasting,
		&grant.CreatedAt,
		&grant.ExpiresAt,
	); err != nil {
		return nil, err
	}
	grant.PreviousTokenID = gu.Value(previous)
	return &grant, nil
}

var _ service.RefreshGrantStatements = (*refreshGrantStatements)(nil)
