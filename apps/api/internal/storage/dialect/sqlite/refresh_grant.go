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
	refreshGrantColumns    = `project_id, id, token_id, previous_token_id, rotated_at, client_id, user_id, session_id, created_at, expires_at, login_config_version`
	createRefreshGrantStmt = `INSERT INTO refresh_grants` +
		` (project_id, id, token_id, client_id, user_id, session_id, created_at, expires_at, login_config_version)` +
		` VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`
	getRefreshGrantStmt    = `SELECT ` + refreshGrantColumns + ` FROM refresh_grants WHERE project_id = ? AND id = ?`
	rotateRefreshGrantStmt = `UPDATE refresh_grants SET previous_token_id = token_id, token_id = ?, rotated_at = ?, expires_at = ?` +
		` WHERE project_id = ? AND id = ? AND token_id = ?`
	deleteRefreshGrantStmt           = `DELETE FROM refresh_grants WHERE project_id = ? AND id = ?`
	deleteRefreshGrantsBySessionStmt = `DELETE FROM refresh_grants WHERE project_id = ? AND session_id = ?`
	listRefreshGrantsByVersionStmt   = `SELECT ` + refreshGrantColumns + ` FROM refresh_grants WHERE project_id = ? AND login_config_version = ? ORDER BY id`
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
	now := nowUnixNano()
	if _, err := s.client.Exec(ctx, createRefreshGrantStmt,
		grant.ProjectID,
		grant.ID,
		grant.TokenID,
		grant.ClientID,
		grant.UserID,
		grant.SessionID,
		now,
		grant.ExpiresAt.UnixNano(),
		nullIfEmpty(grant.LoginConfigVersion),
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
func (s refreshGrantStatements) DeleteRefreshGrant(ctx context.Context, projectID, id string) (bool, error) {
	result, err := s.client.Exec(ctx, deleteRefreshGrantStmt, projectID, id)
	if err != nil {
		return false, wrapError(err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, wrapError(err)
	}
	return affected > 0, nil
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
	defer rows.Close()
	var grants []*domain.RefreshGrant
	for rows.Next() {
		grant, err := scanRefreshGrant(rows)
		if err != nil {
			return nil, wrapError(err)
		}
		grants = append(grants, grant)
	}
	if err := rows.Err(); err != nil {
		return nil, wrapError(err)
	}
	return grants, nil
}

func scanRefreshGrant(rows *sql.Rows) (*domain.RefreshGrant, error) {
	var (
		grant       domain.RefreshGrant
		previous    sql.NullString
		rotatedNano sql.NullInt64
		createdNano int64
		expiresNano int64
		version     sql.NullString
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
		&createdNano,
		&expiresNano,
		&version,
	); err != nil {
		return nil, err
	}
	grant.PreviousTokenID = previous.String
	grant.LoginConfigVersion = version.String
	if rotatedNano.Valid {
		grant.RotatedAt = new(timeFromUnixNano(rotatedNano.Int64))
	}
	grant.CreatedAt = timeFromUnixNano(createdNano)
	grant.ExpiresAt = timeFromUnixNano(expiresNano)
	return &grant, nil
}

var _ service.RefreshGrantStatements = (*refreshGrantStatements)(nil)
