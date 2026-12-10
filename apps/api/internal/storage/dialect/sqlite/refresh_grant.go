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
	refreshGrantColumns    = `project_id, id, token_id, previous_token_id, rotated_at, client_id, user_id, session_id, assertion_issuer, created_at, expires_at`
	createRefreshGrantStmt = `INSERT INTO refresh_grants` +
		` (project_id, id, token_id, client_id, user_id, session_id, assertion_issuer, created_at, expires_at)` +
		` VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`
	getRefreshGrantStmt   = `SELECT ` + refreshGrantColumns + ` FROM refresh_grants WHERE project_id = ? AND id = ?`
	getAssertionGrantStmt = `SELECT ` + refreshGrantColumns + ` FROM refresh_grants` +
		` WHERE project_id = ? AND user_id = ? AND client_id = ? AND assertion_issuer = ?`
	rotateRefreshGrantStmt = `UPDATE refresh_grants SET previous_token_id = token_id, token_id = ?, rotated_at = ?, expires_at = ?` +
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
		emptyAsNull(grant.TokenID),
		grant.ClientID,
		grant.UserID,
		emptyAsNull(grant.SessionID),
		emptyAsNull(grant.AssertionIssuer),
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

// GetAssertionGrant implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) GetAssertionGrant(ctx context.Context, projectID, userID, clientID, issuer string) (*domain.RefreshGrant, error) {
	rows, err := s.client.Query(ctx, getAssertionGrantStmt, projectID, userID, clientID, issuer)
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

func scanRefreshGrant(rows *sql.Rows) (*domain.RefreshGrant, error) {
	var (
		grant       domain.RefreshGrant
		token       sql.NullString
		previous    sql.NullString
		session     sql.NullString
		assertion   sql.NullString
		rotatedNano sql.NullInt64
		createdNano int64
		expiresNano int64
	)
	if err := rows.Scan(
		&grant.ProjectID,
		&grant.ID,
		&token,
		&previous,
		&rotatedNano,
		&grant.ClientID,
		&grant.UserID,
		&session,
		&assertion,
		&createdNano,
		&expiresNano,
	); err != nil {
		return nil, err
	}
	grant.TokenID = token.String
	grant.PreviousTokenID = previous.String
	grant.SessionID = session.String
	grant.AssertionIssuer = assertion.String
	if rotatedNano.Valid {
		grant.RotatedAt = new(timeFromUnixNano(rotatedNano.Int64))
	}
	grant.CreatedAt = timeFromUnixNano(createdNano)
	grant.ExpiresAt = timeFromUnixNano(expiresNano)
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
