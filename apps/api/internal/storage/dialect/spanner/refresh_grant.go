package spanner

import (
	"context"
	"time"

	"cloud.google.com/go/spanner"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const (
	refreshGrantTable      = "refresh_grants"
	createRefreshGrantStmt = `INSERT INTO refresh_grants` +
		` (project_id, id, token_id, client_id, user_id, session_id, lasting, expires_at)` +
		` VALUES (@p1, @p2, @p3, @p4, @p5, @p6, @p7, @p8) THEN RETURN created_at`
	rotateRefreshGrantStmt = `UPDATE refresh_grants SET previous_token_id = token_id, token_id = @p4, rotated_at = @p5, expires_at = @p6` +
		` WHERE project_id = @p1 AND id = @p2 AND token_id = @p3`
	deleteRefreshGrantStmt           = `DELETE FROM refresh_grants WHERE project_id = @p1 AND id = @p2`
	deleteRefreshGrantsBySessionStmt = `DELETE FROM refresh_grants WHERE project_id = @p1 AND session_id = @p2 AND NOT lasting`
	deleteRefreshGrantsByUserStmt    = `DELETE FROM refresh_grants WHERE project_id = @p1 AND user_id = @p2`
)

var refreshGrantColumns = []string{
	"project_id", "id", "token_id", "previous_token_id", "rotated_at",
	"client_id", "user_id", "session_id", "lasting", "created_at", "expires_at",
}

type refreshGrantStatements struct{ statement }

func newRefreshGrantStatements(db queryExecutor) refreshGrantStatements {
	return refreshGrantStatements{statement: statement{db: db}}
}

// CreateRefreshGrant implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) CreateRefreshGrant(ctx context.Context, grant *domain.RefreshGrant) error {
	if err := ensureManagedID(&grant.ID, domain.PrefixRefreshGrant); err != nil {
		return err
	}
	stmt := buildStatement(createRefreshGrantStmt,
		grant.ProjectID,
		grant.ID,
		grant.TokenID,
		grant.ClientID,
		grant.UserID,
		grant.SessionID,
		grant.Lasting,
		grant.ExpiresAt,
	).statement()
	return s.db.Write(ctx, stmt, scanReturnedTimestamp(&grant.CreatedAt))
}

// GetRefreshGrant implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) GetRefreshGrant(ctx context.Context, projectID, id string) (*domain.RefreshGrant, error) {
	row, err := s.db.ReadRow(ctx, refreshGrantTable, spanner.Key{projectID, id}, refreshGrantColumns)
	if err != nil {
		return nil, err
	}
	return scanRefreshGrant(row)
}

// RotateRefreshGrant implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) RotateRefreshGrant(ctx context.Context, projectID, id, tokenID, nextTokenID string, now, expiresAt time.Time) error {
	n, err := s.db.Update(ctx, buildStatement(rotateRefreshGrantStmt, projectID, id, tokenID, nextTokenID, now, expiresAt).statement())
	if err != nil {
		return err
	}
	if n == 0 {
		return database.NewNoRowFoundError(nil)
	}
	return nil
}

// DeleteRefreshGrant implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) DeleteRefreshGrant(ctx context.Context, projectID, id string) error {
	_, err := s.db.Update(ctx, buildStatement(deleteRefreshGrantStmt, projectID, id).statement())
	return err
}

// DeleteRefreshGrantsBySessionID implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) DeleteRefreshGrantsBySessionID(ctx context.Context, projectID, sessionID string) error {
	_, err := s.db.Update(ctx, buildStatement(deleteRefreshGrantsBySessionStmt, projectID, sessionID).statement())
	return err
}

// DeleteRefreshGrantsByUserID implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) DeleteRefreshGrantsByUserID(ctx context.Context, projectID, userID string) (int64, error) {
	return s.db.Update(ctx, buildStatement(deleteRefreshGrantsByUserStmt, projectID, userID).statement())
}

func scanRefreshGrant(row *spanner.Row) (*domain.RefreshGrant, error) {
	var (
		grant    domain.RefreshGrant
		previous spanner.NullString
	)
	if err := row.Columns(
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
	grant.PreviousTokenID = previous.StringVal
	grant.CreatedAt = grant.CreatedAt.UTC()
	grant.ExpiresAt = grant.ExpiresAt.UTC()
	if grant.RotatedAt != nil {
		grant.RotatedAt = new(grant.RotatedAt.UTC())
	}
	return &grant, nil
}

var _ service.RefreshGrantStatements = (*refreshGrantStatements)(nil)
