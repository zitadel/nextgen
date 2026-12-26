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
	refreshGrantColumns    = `project_id, id, token_id, previous_token_id, rotated_at, client_id, user_id, session_id, created_at, expires_at, key_thumbprint`
	createRefreshGrantStmt = `INSERT INTO zitadel_nextgen.refresh_grants` +
		` (project_id, id, token_id, client_id, user_id, session_id, expires_at, key_thumbprint)` +
		` VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, '')) RETURNING created_at`
	getRefreshGrantStmt                = `SELECT ` + refreshGrantColumns + ` FROM zitadel_nextgen.refresh_grants WHERE project_id = $1 AND id = $2`
	getRefreshGrantForVerificationStmt = `SELECT g.project_id, g.id, g.token_id, g.previous_token_id, g.rotated_at,` +
		` g.client_id, g.user_id, g.session_id, g.created_at, g.expires_at, g.key_thumbprint,` +
		` COALESCE(u.status = 'active', FALSE),` +
		` s.id, s.token_id, s.user_id, s.created_at, s.expires_at,` +
		` CASE WHEN s.id IS NULL THEN FALSE ELSE EXISTS (` +
		` SELECT 1 FROM zitadel_nextgen.checks c` +
		` WHERE c.project_id = s.project_id AND c.session_id = s.id AND c.last_verified_at IS NOT NULL` +
		` ) END` +
		` FROM zitadel_nextgen.refresh_grants g` +
		` LEFT JOIN zitadel_nextgen.users u ON u.project_id = g.project_id AND u.id = g.user_id` +
		` LEFT JOIN zitadel_nextgen.sessions s ON s.project_id = g.project_id AND s.id = g.session_id` +
		` WHERE g.project_id = $1 AND g.id = $2`
	rotateRefreshGrantStmt = `UPDATE zitadel_nextgen.refresh_grants SET previous_token_id = token_id, token_id = $4, rotated_at = $5, expires_at = $6, key_thumbprint = NULLIF($7, '')` +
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
		grant.TokenID,
		grant.ClientID,
		grant.UserID,
		grant.SessionID,
		grant.ExpiresAt,
		grant.KeyThumbprint,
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

// GetRefreshGrantForVerification implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) GetRefreshGrantForVerification(ctx context.Context, projectID, id string) (*service.RefreshGrantVerification, error) {
	rows, err := s.client.Query(ctx, getRefreshGrantForVerificationStmt, projectID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	res, err := pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (*service.RefreshGrantVerification, error) {
		var (
			userActive       bool
			sessionID        *string
			sessionTokenID   *string
			sessionUserID    *string
			sessionCreatedAt *time.Time
			sessionExpiresAt *time.Time
			sessionActive    bool
		)
		grant, err := scanRefreshGrantWith(row,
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
		if sessionID != nil {
			sess := &domain.Session{
				ProjectID: grant.ProjectID,
				ID:        *sessionID,
				UserID:    sessionUserID,
			}
			if sessionTokenID != nil {
				sess.TokenID = *sessionTokenID
			}
			if sessionCreatedAt != nil {
				sess.CreatedAt = *sessionCreatedAt
			}
			if sessionExpiresAt != nil {
				sess.ExpiresAt = *sessionExpiresAt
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
	tag, err := s.client.Exec(ctx, rotateRefreshGrantStmt, projectID, id, tokenID, nextTokenID, now, expiresAt, keyThumbprint)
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
	return scanRefreshGrantWith(row)
}

func scanRefreshGrantWith(row pgx.CollectableRow, extra ...any) (*domain.RefreshGrant, error) {
	var (
		grant    domain.RefreshGrant
		previous *string
		key      *string
	)
	if err := row.Scan(append([]any{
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
		&key,
	}, extra...)...); err != nil {
		return nil, err
	}
	grant.PreviousTokenID = gu.Value(previous)
	grant.KeyThumbprint = gu.Value(key)
	return &grant, nil
}

// deleteRefreshGrantsExpiredBeforeStmt names its rows by ctid, which leaves the
// planner no join of the whole table with the few rows to delete.
const deleteRefreshGrantsExpiredBeforeStmt = `DELETE FROM zitadel_nextgen.refresh_grants WHERE ctid = ANY(ARRAY(` +
	`SELECT ctid FROM zitadel_nextgen.refresh_grants WHERE expires_at < $1 ORDER BY expires_at LIMIT $2))`

// DeleteRefreshGrantsExpiredBefore implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) DeleteRefreshGrantsExpiredBefore(ctx context.Context, before time.Time, limit uint32) (int64, error) {
	tag, err := s.client.Exec(ctx, deleteRefreshGrantsExpiredBeforeStmt, before, limit)
	return tag.RowsAffected(), wrapError(err)
}

var _ service.RefreshGrantStatements = (*refreshGrantStatements)(nil)
