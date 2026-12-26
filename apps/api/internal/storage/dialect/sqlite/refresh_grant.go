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
	refreshGrantColumns    = `project_id, id, token_id, previous_token_id, rotated_at, client_id, user_id, session_id, created_at, expires_at, key_thumbprint`
	createRefreshGrantStmt = `INSERT INTO refresh_grants` +
		` (project_id, id, token_id, client_id, user_id, session_id, created_at, expires_at, key_thumbprint)` +
		` VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''))`
	getRefreshGrantStmt                = `SELECT ` + refreshGrantColumns + ` FROM refresh_grants WHERE project_id = ? AND id = ?`
	getRefreshGrantForVerificationStmt = `SELECT g.project_id, g.id, g.token_id, g.previous_token_id, g.rotated_at,` +
		` g.client_id, g.user_id, g.session_id, g.created_at, g.expires_at, g.key_thumbprint,` +
		` COALESCE(u.status = 'active', 0),` +
		` s.id, s.token_id, s.user_id, s.created_at, s.expires_at,` +
		` CASE WHEN s.id IS NULL THEN 0 ELSE EXISTS (` +
		` SELECT 1 FROM checks c` +
		` WHERE c.project_id = s.project_id AND c.session_id = s.id AND c.last_verified_at IS NOT NULL` +
		` ) END` +
		` FROM refresh_grants g` +
		` LEFT JOIN users u ON u.project_id = g.project_id AND u.id = g.user_id` +
		` LEFT JOIN sessions s ON s.project_id = g.project_id AND s.id = g.session_id` +
		` WHERE g.project_id = ? AND g.id = ?`
	rotateRefreshGrantStmt = `UPDATE refresh_grants SET previous_token_id = token_id, token_id = ?, rotated_at = ?, expires_at = ?, key_thumbprint = NULLIF(?, '')` +
		` WHERE project_id = ? AND id = ? AND token_id = ?`
	deleteRefreshGrantStmt           = `DELETE FROM refresh_grants WHERE project_id = ? AND id = ?`
	deleteRefreshGrantsBySessionStmt = `DELETE FROM refresh_grants WHERE project_id = ? AND session_id = ?`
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
		grant.KeyThumbprint,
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

// GetRefreshGrantForVerification implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) GetRefreshGrantForVerification(ctx context.Context, projectID, id string) (*service.RefreshGrantVerification, error) {
	rows, err := s.client.Query(ctx, getRefreshGrantForVerificationStmt, projectID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	res, err := collectExactlyOneRow(rows, func(rows *sql.Rows) (*service.RefreshGrantVerification, error) {
		var (
			userActive       bool
			sessionID        sql.NullString
			sessionTokenID   sql.NullString
			sessionUserID    sql.NullString
			sessionCreatedAt sql.NullInt64
			sessionExpiresAt sql.NullInt64
			sessionActive    bool
		)
		grant, err := scanRefreshGrantWith(rows,
			&userActive,
			&sessionID,
			&sessionTokenID,
			&sessionUserID,
			&sessionCreatedAt,
			&sessionExpiresAt,
			&sessionActive,
		)
		if err != nil {
			return nil, err
		}
		out := &service.RefreshGrantVerification{
			Grant:         grant,
			UserActive:    userActive,
			SessionActive: sessionActive,
		}
		if sessionID.Valid {
			sess := &domain.Session{
				ProjectID: grant.ProjectID,
				ID:        sessionID.String,
			}
			if sessionTokenID.Valid {
				sess.TokenID = sessionTokenID.String
			}
			if sessionUserID.Valid {
				uid := sessionUserID.String
				sess.UserID = &uid
			}
			if sessionCreatedAt.Valid {
				sess.CreatedAt = timeFromUnixNano(sessionCreatedAt.Int64)
			}
			if sessionExpiresAt.Valid {
				sess.ExpiresAt = timeFromUnixNano(sessionExpiresAt.Int64)
			}
			out.Session = sess
		}
		return out, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return res, nil
}

// RotateRefreshGrant implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) RotateRefreshGrant(ctx context.Context, projectID, id, tokenID, nextTokenID, keyThumbprint string, now, expiresAt time.Time) error {
	n, err := execAffected(ctx, s.client, rotateRefreshGrantStmt,
		nextTokenID,
		now.UnixNano(),
		expiresAt.UnixNano(),
		keyThumbprint,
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

func scanRefreshGrant(rows *sql.Rows) (*domain.RefreshGrant, error) {
	return scanRefreshGrantWith(rows)
}

func scanRefreshGrantWith(rows *sql.Rows, extra ...any) (*domain.RefreshGrant, error) {
	var (
		grant       domain.RefreshGrant
		previous    sql.NullString
		rotatedNano sql.NullInt64
		createdNano int64
		expiresNano int64
		key         sql.NullString
	)
	if err := rows.Scan(append([]any{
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
		&key,
	}, extra...)...); err != nil {
		return nil, err
	}
	grant.PreviousTokenID = previous.String
	grant.KeyThumbprint = key.String
	if rotatedNano.Valid {
		grant.RotatedAt = new(timeFromUnixNano(rotatedNano.Int64))
	}
	grant.CreatedAt = timeFromUnixNano(createdNano)
	grant.ExpiresAt = timeFromUnixNano(expiresNano)
	return &grant, nil
}

const deleteRefreshGrantsExpiredBeforeStmt = `DELETE FROM refresh_grants WHERE (project_id, id) IN (` +
	`SELECT project_id, id FROM refresh_grants WHERE expires_at < ? ORDER BY expires_at LIMIT ?)`

// DeleteRefreshGrantsExpiredBefore implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) DeleteRefreshGrantsExpiredBefore(ctx context.Context, before time.Time, limit uint32) (int64, error) {
	return execAffected(ctx, s.client, deleteRefreshGrantsExpiredBeforeStmt, before.UnixNano(), limit)
}

var _ service.RefreshGrantStatements = (*refreshGrantStatements)(nil)
