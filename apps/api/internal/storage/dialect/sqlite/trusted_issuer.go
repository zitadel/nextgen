package sqlite

import (
	"context"
	"database/sql"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	trustedIssuerColumns    = `project_id, team_id, issuer, enabled, created_at, updated_at`
	trustedIssuerByTeamStmt = `SELECT ` + trustedIssuerColumns + ` FROM team_trusted_issuers` +
		` WHERE project_id = ? AND team_id = ?`
	deleteTrustedIssuerStmt = `DELETE FROM team_trusted_issuers WHERE project_id = ? AND team_id = ?`
	// putTrustedIssuerStmt keeps created_at of the row there is.
	putTrustedIssuerStmt = `INSERT INTO team_trusted_issuers` +
		` (project_id, team_id, issuer, enabled, created_at, updated_at) VALUES (?1, ?2, ?3, ?4, ?5, ?5)` +
		` ON CONFLICT (project_id, team_id) DO UPDATE SET` +
		` issuer = excluded.issuer, enabled = excluded.enabled, updated_at = excluded.updated_at` +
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

// LockTeamTrustedIssuer implements [service.TrustedIssuerStatements]: the
// write lock of BEGIN IMMEDIATE already serializes writers, so it reads that
// the team is active.
func (s trustedIssuerStatements) LockTeamTrustedIssuer(ctx context.Context, projectID, teamID string) error {
	var locked string
	return wrapError(s.client.QueryRow(ctx, lockActiveTeamStmt, projectID, teamID, domain.TeamStatusActive.String()).Scan(&locked))
}

// DeleteTeamTrustedIssuer implements [service.TrustedIssuerStatements].
func (s trustedIssuerStatements) DeleteTeamTrustedIssuer(ctx context.Context, projectID, teamID string) (bool, error) {
	res, err := s.client.Exec(ctx, deleteTrustedIssuerStmt, projectID, teamID)
	if err != nil {
		return false, wrapError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, wrapError(err)
	}
	return n > 0, nil
}

func (s trustedIssuerStatements) getOne(ctx context.Context, stmt, projectID, key string) (*domain.TeamTrustedIssuer, error) {
	rows, err := s.client.Query(ctx, stmt, projectID, key)
	if err != nil {
		return nil, wrapError(err)
	}
	trusted, err := collectExactlyOneRow(rows, func(rows *sql.Rows) (*domain.TeamTrustedIssuer, error) {
		var (
			t                        domain.TeamTrustedIssuer
			createdNano, updatedNano int64
		)
		if err := rows.Scan(&t.ProjectID, &t.TeamID, &t.Issuer, &t.Enabled, &createdNano, &updatedNano); err != nil {
			return nil, err
		}
		t.CreatedAt, t.UpdatedAt = timeFromUnixNano(createdNano), timeFromUnixNano(updatedNano)
		return &t, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return trusted, nil
}

// PutTeamTrustedIssuer implements [service.TrustedIssuerStatements].
func (s trustedIssuerStatements) PutTeamTrustedIssuer(ctx context.Context, trusted *domain.TeamTrustedIssuer) error {
	var createdNano, updatedNano int64
	if err := s.client.QueryRow(ctx, putTrustedIssuerStmt,
		trusted.ProjectID, trusted.TeamID, trusted.Issuer, trusted.Enabled, trusted.UpdatedAt.UnixNano(),
	).Scan(&createdNano, &updatedNano); err != nil {
		return wrapError(err)
	}
	trusted.CreatedAt, trusted.UpdatedAt = timeFromUnixNano(createdNano), timeFromUnixNano(updatedNano)
	return nil
}

var _ service.TrustedIssuerStatements = (*trustedIssuerStatements)(nil)
