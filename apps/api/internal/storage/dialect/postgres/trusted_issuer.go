package postgres

import (
	"context"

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

var _ service.TrustedIssuerStatements = (*trustedIssuerStatements)(nil)
