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
	trustedIssuerByIssuerStmt = `SELECT ` + trustedIssuerColumns + ` FROM zitadel_nextgen.team_trusted_issuers` +
		` WHERE project_id = $1 AND issuer = $2`
	// putTrustedIssuerStmt keeps created_at of the row there is.
	putTrustedIssuerStmt = `INSERT INTO zitadel_nextgen.team_trusted_issuers` +
		` (project_id, team_id, issuer, enabled, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $5)` +
		` ON CONFLICT (project_id, team_id) DO UPDATE SET` +
		` issuer = EXCLUDED.issuer, enabled = EXCLUDED.enabled, updated_at = EXCLUDED.updated_at` +
		` RETURNING created_at, updated_at`

	deleteExpiredAssertionJTIsStmt = `DELETE FROM zitadel_nextgen.assertion_jtis WHERE project_id = $1 AND issuer = $2 AND expires_at < $3`
	insertAssertionJTIStmt         = `INSERT INTO zitadel_nextgen.assertion_jtis (project_id, issuer, jti_hash, expires_at)` +
		` VALUES ($1, $2, $3, $4) ON CONFLICT (project_id, issuer, jti_hash) DO NOTHING`
)

type trustedIssuerStatements struct{ statement }

func newTrustedIssuerStatements(client queryExecutor) trustedIssuerStatements {
	return trustedIssuerStatements{client: client}
}

// GetTeamTrustedIssuer implements [service.TrustedIssuerStatements].
func (s trustedIssuerStatements) GetTeamTrustedIssuer(ctx context.Context, projectID, teamID string) (*domain.TeamTrustedIssuer, error) {
	return s.getOne(ctx, trustedIssuerByTeamStmt, projectID, teamID)
}

// GetTeamTrustedIssuerByIssuer implements [service.TrustedIssuerStatements].
func (s trustedIssuerStatements) GetTeamTrustedIssuerByIssuer(ctx context.Context, projectID, issuer string) (*domain.TeamTrustedIssuer, error) {
	return s.getOne(ctx, trustedIssuerByIssuerStmt, projectID, issuer)
}

func (s trustedIssuerStatements) getOne(ctx context.Context, stmt, projectID, key string) (*domain.TeamTrustedIssuer, error) {
	rows, err := s.client.Query(ctx, stmt, projectID, key)
	if err != nil {
		return nil, wrapError(err)
	}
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

// PutTeamTrustedIssuer implements [service.TrustedIssuerStatements].
func (s trustedIssuerStatements) PutTeamTrustedIssuer(ctx context.Context, trusted *domain.TeamTrustedIssuer) error {
	err := s.client.QueryRow(ctx, putTrustedIssuerStmt,
		trusted.ProjectID, trusted.TeamID, trusted.Issuer, trusted.Enabled, trusted.UpdatedAt,
	).Scan(&trusted.CreatedAt, &trusted.UpdatedAt)
	return wrapError(err)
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

var _ service.TrustedIssuerStatements = (*trustedIssuerStatements)(nil)
