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
	refreshGrantColumns    = `project_id, id, token_id, previous_token_id, rotated_at, client_id, user_id, session_id, assertion_issuer, created_at, expires_at`
	createRefreshGrantStmt = `INSERT INTO zitadel_nextgen.refresh_grants` +
		` (project_id, id, token_id, client_id, user_id, session_id, assertion_issuer, expires_at)` +
		` VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING created_at`
	getRefreshGrantStmt   = `SELECT ` + refreshGrantColumns + ` FROM zitadel_nextgen.refresh_grants WHERE project_id = $1 AND id = $2`
	getAssertionGrantStmt = `SELECT ` + refreshGrantColumns + ` FROM zitadel_nextgen.refresh_grants` +
		` WHERE project_id = $1 AND user_id = $2 AND client_id = $3 AND assertion_issuer = $4`
	rotateRefreshGrantStmt = `UPDATE zitadel_nextgen.refresh_grants SET previous_token_id = token_id, token_id = $4, rotated_at = $5, expires_at = $6` +
		` WHERE project_id = $1 AND id = $2 AND token_id = $3`
	deleteRefreshGrantStmt           = `DELETE FROM zitadel_nextgen.refresh_grants WHERE project_id = $1 AND id = $2`
	deleteRefreshGrantsBySessionStmt = `DELETE FROM zitadel_nextgen.refresh_grants WHERE project_id = $1 AND session_id = $2`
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
		emptyAsNull(grant.TokenID),
		grant.ClientID,
		grant.UserID,
		emptyAsNull(grant.SessionID),
		emptyAsNull(grant.AssertionIssuer),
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

// GetAssertionGrant implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) GetAssertionGrant(ctx context.Context, projectID, userID, clientID, issuer string) (*domain.RefreshGrant, error) {
	rows, err := s.client.Query(ctx, getAssertionGrantStmt, projectID, userID, clientID, issuer)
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

func scanRefreshGrant(row pgx.CollectableRow) (*domain.RefreshGrant, error) {
	var (
		grant                               domain.RefreshGrant
		token, previous, session, assertion *string
	)
	if err := row.Scan(
		&grant.ProjectID,
		&grant.ID,
		&token,
		&previous,
		&grant.RotatedAt,
		&grant.ClientID,
		&grant.UserID,
		&session,
		&assertion,
		&grant.CreatedAt,
		&grant.ExpiresAt,
	); err != nil {
		return nil, err
	}
	grant.TokenID = gu.Value(token)
	grant.PreviousTokenID = gu.Value(previous)
	grant.SessionID = gu.Value(session)
	grant.AssertionIssuer = gu.Value(assertion)
	return &grant, nil
}

// emptyAsNull stores an empty string as NULL, for the columns a grant given
// on an assertion leaves unset.
func emptyAsNull(s string) any {
	if s == "" {
		return nil
	}
	return s
}

var _ service.RefreshGrantStatements = (*refreshGrantStatements)(nil)
