package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	trustedIssuerColumns    = `project_id, team_id, issuer, enabled, created_at, updated_at`
	trustedIssuerByTeamStmt = `SELECT ` + trustedIssuerColumns + ` FROM zitadel_nextgen.team_trusted_issuers` +
		` WHERE project_id = $1 AND team_id = $2`
	// lockTrustedIssuerTeamStmt conflicts with lockActiveTeamStmt's FOR
	// SHARE and with itself, not with the FOR KEY SHARE of a foreign key
	// check. After a wait the status is read again.
	lockTrustedIssuerTeamStmt = `SELECT id FROM zitadel_nextgen.teams WHERE project_id = $1 AND id = $2 AND status = $3 FOR NO KEY UPDATE`
	deleteTrustedIssuerStmt   = `DELETE FROM zitadel_nextgen.team_trusted_issuers WHERE project_id = $1 AND team_id = $2`
	// activeTrustedIssuerByIssuerStmt finds an enabled issuer whose team is
	// active.
	activeTrustedIssuerByIssuerStmt = `SELECT t.project_id, t.team_id, t.issuer, t.enabled, t.created_at, t.updated_at` +
		` FROM zitadel_nextgen.team_trusted_issuers t JOIN zitadel_nextgen.teams tm ON tm.project_id = t.project_id AND tm.id = t.team_id` +
		` WHERE t.project_id = $1 AND t.issuer = $2 AND t.enabled AND tm.status = $3`
	// lockActiveTeamMemberStmt conflicts with the update that removes the
	// member, which then revokes the member's delegations of the team.
	lockActiveTeamMemberStmt = `SELECT user_id FROM zitadel_nextgen.team_memberships` +
		` WHERE project_id = $1 AND team_id = $2 AND user_id = $3 AND status = $4 FOR SHARE`
	deleteExpiredAssertionJTIsStmt = `DELETE FROM zitadel_nextgen.assertion_jtis WHERE project_id = $1 AND issuer = $2 AND expires_at < $3`
	insertAssertionJTIStmt         = `INSERT INTO zitadel_nextgen.assertion_jtis (project_id, issuer, jti_hash, expires_at)` +
		` VALUES ($1, $2, $3, $4) ON CONFLICT (project_id, issuer, jti_hash) DO NOTHING`
	// putTrustedIssuerStmt keeps created_at of the row there is.
	putTrustedIssuerStmt = `INSERT INTO zitadel_nextgen.team_trusted_issuers` +
		` (project_id, team_id, issuer, enabled, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $5)` +
		` ON CONFLICT (project_id, team_id) DO UPDATE SET` +
		` issuer = EXCLUDED.issuer, enabled = EXCLUDED.enabled, updated_at = EXCLUDED.updated_at` +
		` RETURNING created_at, updated_at`
)

type trustedIssuerStatements struct{ statement }

func newTrustedIssuerStatements(client queryExecutor) trustedIssuerStatements {
	return trustedIssuerStatements{client: client}
}

// GetTeamTrustedIssuer implements [service.TrustedIssuerStatements].
func (s trustedIssuerStatements) GetTeamTrustedIssuer(ctx context.Context, projectID, teamID string) (*domain.TeamTrustedIssuer, error) {
	return s.getOne(ctx, trustedIssuerByTeamStmt, projectID, teamID)
}

// LockTeamTrustedIssuer implements [service.TrustedIssuerStatements].
func (s trustedIssuerStatements) LockTeamTrustedIssuer(ctx context.Context, projectID, teamID string) error {
	var locked string
	if err := s.client.QueryRow(ctx, lockTeamProjectStmt, projectID).Scan(&locked); err != nil {
		return wrapError(err)
	}
	return wrapError(s.client.QueryRow(ctx, lockTrustedIssuerTeamStmt, projectID, teamID, domain.TeamStatusActive.String()).Scan(&locked))
}

// DeleteTeamTrustedIssuer implements [service.TrustedIssuerStatements].
func (s trustedIssuerStatements) DeleteTeamTrustedIssuer(ctx context.Context, projectID, teamID string) (bool, error) {
	tag, err := s.client.Exec(ctx, deleteTrustedIssuerStmt, projectID, teamID)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() > 0, nil
}

func (s trustedIssuerStatements) getOne(ctx context.Context, stmt, projectID, key string) (*domain.TeamTrustedIssuer, error) {
	rows, err := s.client.Query(ctx, stmt, projectID, key)
	if err != nil {
		return nil, wrapError(err)
	}
	return collectTrustedIssuer(rows)
}

func collectTrustedIssuer(rows pgx.Rows) (*domain.TeamTrustedIssuer, error) {
	trusted, err := pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (*domain.TeamTrustedIssuer, error) {
		var t domain.TeamTrustedIssuer
		err := row.Scan(&t.ProjectID, &t.TeamID, &t.Issuer, &t.Enabled, &t.CreatedAt, &t.UpdatedAt)
		return &t, err
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return trusted, nil
}

// GetActiveTrustedIssuerByIssuer implements [service.TrustedIssuerStatements].
func (s trustedIssuerStatements) GetActiveTrustedIssuerByIssuer(ctx context.Context, projectID, issuer string) (*domain.TeamTrustedIssuer, error) {
	rows, err := s.client.Query(ctx, activeTrustedIssuerByIssuerStmt, projectID, issuer, domain.TeamStatusActive.String())
	if err != nil {
		return nil, wrapError(err)
	}
	return collectTrustedIssuer(rows)
}

// LockActiveTeamMember implements [service.TrustedIssuerStatements].
func (s trustedIssuerStatements) LockActiveTeamMember(ctx context.Context, projectID, teamID, userID string) error {
	var locked string
	return wrapError(s.client.QueryRow(ctx, lockActiveTeamMemberStmt, projectID, teamID, userID, domain.MembershipStatusActive.String()).Scan(&locked))
}

// UseAssertionJTI implements [service.TrustedIssuerStatements].
func (s trustedIssuerStatements) UseAssertionJTI(ctx context.Context, projectID, issuer, jtiHash string, expiresAt, now time.Time) (bool, error) {
	var used bool
	err := withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		if _, err := tx.Exec(ctx, deleteExpiredAssertionJTIsStmt, projectID, issuer, now); err != nil {
			return wrapError(err)
		}
		tag, err := tx.Exec(ctx, insertAssertionJTIStmt, projectID, issuer, jtiHash, expiresAt)
		if err != nil {
			return wrapError(err)
		}
		used = tag.RowsAffected() == 1
		return nil
	})
	return used, err
}

// PutTeamTrustedIssuer implements [service.TrustedIssuerStatements].
func (s trustedIssuerStatements) PutTeamTrustedIssuer(ctx context.Context, trusted *domain.TeamTrustedIssuer) error {
	err := s.client.QueryRow(ctx, putTrustedIssuerStmt,
		trusted.ProjectID, trusted.TeamID, trusted.Issuer, trusted.Enabled, trusted.UpdatedAt,
	).Scan(&trusted.CreatedAt, &trusted.UpdatedAt)
	return wrapError(err)
}

var _ service.TrustedIssuerStatements = (*trustedIssuerStatements)(nil)
