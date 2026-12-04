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
		` (project_id, id, token_id, client_id, user_id, session_id, assertion_issuer, expires_at)` +
		` VALUES (@p1, @p2, @p3, @p4, @p5, @p6, @p7, @p8) THEN RETURN created_at`
	// The assertion index is NULL_FILTERED, hence the IS NOT NULL; the
	// emulator needs its own hint, which Cloud Spanner ignores (see
	// redeemAuthRequestCodeStmt).
	getAssertionGrantStmt = `SELECT project_id, id, token_id, previous_token_id, rotated_at, client_id, user_id, session_id, assertion_issuer, created_at, expires_at` +
		` FROM refresh_grants@{FORCE_INDEX=uq_refresh_grants_assertion, spanner_emulator.disable_query_null_filtered_index_check=true}` +
		` WHERE project_id = @p1 AND user_id = @p2 AND client_id = @p3 AND assertion_issuer = @p4 AND assertion_issuer IS NOT NULL`
	rotateRefreshGrantStmt = `UPDATE refresh_grants SET previous_token_id = token_id, token_id = @p4, rotated_at = @p5, expires_at = @p6` +
		` WHERE project_id = @p1 AND id = @p2 AND token_id = @p3`
	deleteRefreshGrantStmt           = `DELETE FROM refresh_grants WHERE project_id = @p1 AND id = @p2`
	deleteRefreshGrantsBySessionStmt = `DELETE FROM refresh_grants WHERE project_id = @p1 AND session_id = @p2`
)

var refreshGrantColumns = []string{
	"project_id", "id", "token_id", "previous_token_id", "rotated_at",
	"client_id", "user_id", "session_id", "assertion_issuer", "created_at", "expires_at",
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
		emptyAsNull(grant.TokenID),
		grant.ClientID,
		grant.UserID,
		emptyAsNull(grant.SessionID),
		emptyAsNull(grant.AssertionIssuer),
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

// GetAssertionGrant implements [service.RefreshGrantStatements].
func (s refreshGrantStatements) GetAssertionGrant(ctx context.Context, projectID, userID, clientID, issuer string) (*domain.RefreshGrant, error) {
	var grant *domain.RefreshGrant
	err := s.db.Query(ctx, buildStatement(getAssertionGrantStmt, projectID, userID, clientID, issuer).statement(), func(iter *spanner.RowIterator) error {
		var err error
		grant, err = collectOneRow(iter, scanRefreshGrant)
		return err
	})
	if err != nil {
		return nil, err
	}
	return grant, nil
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

func scanRefreshGrant(row *spanner.Row) (*domain.RefreshGrant, error) {
	var (
		grant                               domain.RefreshGrant
		token, previous, session, assertion spanner.NullString
	)
	if err := row.Columns(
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
	grant.TokenID = token.StringVal
	grant.PreviousTokenID = previous.StringVal
	grant.SessionID = session.StringVal
	grant.AssertionIssuer = assertion.StringVal
	grant.CreatedAt = grant.CreatedAt.UTC()
	grant.ExpiresAt = grant.ExpiresAt.UTC()
	if grant.RotatedAt != nil {
		grant.RotatedAt = new(grant.RotatedAt.UTC())
	}
	return &grant, nil
}

// emptyAsNull stores an empty string as NULL, for the columns a grant given
// on an assertion leaves unset.
func emptyAsNull(s string) any {
	if s == "" {
		return spanner.NullString{}
	}
	return s
}

var _ service.RefreshGrantStatements = (*refreshGrantStatements)(nil)
