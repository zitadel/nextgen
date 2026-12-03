package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const (
	refreshGrantColumns    = `project_id, id, token_id, previous_token_id, rotated_at, client_id, user_id, session_id, lasting, created_at, expires_at`
	createRefreshGrantStmt = `INSERT INTO refresh_grants` +
		` (project_id, id, token_id, client_id, user_id, session_id, lasting, created_at, expires_at)` +
		` VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`
	getRefreshGrantStmt    = `SELECT ` + refreshGrantColumns + ` FROM refresh_grants WHERE project_id = ? AND id = ?`
	rotateRefreshGrantStmt = `UPDATE refresh_grants SET previous_token_id = token_id, token_id = ?, rotated_at = ?, expires_at = ?` +
		` WHERE project_id = ? AND id = ? AND token_id = ?`
	deleteRefreshGrantStmt           = `DELETE FROM refresh_grants WHERE project_id = ? AND id = ?`
	deleteRefreshGrantsBySessionStmt = `DELETE FROM refresh_grants WHERE project_id = ? AND session_id = ? AND lasting = 0`
	deleteRefreshGrantsByUserStmt    = `DELETE FROM refresh_grants WHERE project_id = ? AND user_id = ?`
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
	now := nowUnixNano()
	if _, err := s.client.Exec(ctx, createRefreshGrantStmt,
		grant.ProjectID,
		grant.ID,
		grant.TokenID,
		grant.ClientID,
		grant.UserID,
		grant.SessionID,
		grant.Lasting,
		now,
		grant.ExpiresAt.UnixNano(),
	); err != nil {
		return wrapError(err)
	}
	grant.CreatedAt = timeFromUnixNano(now)
	return nil
}

// GetRefreshGrant implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) GetRefreshGrant(ctx context.Context, projectID, id string) (*domain.RefreshGrant, error) {
	rows, err := s.client.Query(ctx, getRefreshGrantStmt, projectID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	grant, err := collectExactlyOneRow(rows, scanRefreshGrant)
	if err != nil {
		return nil, wrapError(err)
	}
	return grant, nil
}

// RotateRefreshGrant implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) RotateRefreshGrant(ctx context.Context, projectID, id, tokenID, nextTokenID string, now, expiresAt time.Time) error {
	n, err := execAffected(ctx, s.client, rotateRefreshGrantStmt,
		nextTokenID,
		now.UnixNano(),
		expiresAt.UnixNano(),
		projectID,
		id,
		tokenID,
	)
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
	return execAffected(ctx, s.client, deleteRefreshGrantsByUserStmt, projectID, userID)
}

func scanRefreshGrant(rows *sql.Rows) (*domain.RefreshGrant, error) {
	var (
		grant       domain.RefreshGrant
		previous    sql.NullString
		rotatedNano sql.NullInt64
		createdNano int64
		expiresNano int64
	)
	if err := rows.Scan(
		&grant.ProjectID,
		&grant.ID,
		&grant.TokenID,
		&previous,
		&rotatedNano,
		&grant.ClientID,
		&grant.UserID,
		&grant.SessionID,
		&grant.Lasting,
		&createdNano,
		&expiresNano,
	); err != nil {
		return nil, err
	}
	grant.PreviousTokenID = previous.String
	if rotatedNano.Valid {
		grant.RotatedAt = new(timeFromUnixNano(rotatedNano.Int64))
	}
	grant.CreatedAt = timeFromUnixNano(createdNano)
	grant.ExpiresAt = timeFromUnixNano(expiresNano)
	return &grant, nil
}

var _ service.RefreshGrantStatements = (*refreshGrantStatements)(nil)
