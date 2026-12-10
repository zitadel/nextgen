package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	trustedIssuerColumns    = `project_id, team_id, issuer, enabled, created_at, updated_at`
	trustedIssuerByTeamStmt = `SELECT ` + trustedIssuerColumns + ` FROM team_trusted_issuers` +
		` WHERE project_id = ? AND team_id = ?`
	trustedIssuerByIssuerStmt = `SELECT ` + trustedIssuerColumns + ` FROM team_trusted_issuers` +
		` WHERE project_id = ? AND issuer = ?`
	// putTrustedIssuerStmt keeps created_at of the row there is.
	putTrustedIssuerStmt = `INSERT INTO team_trusted_issuers` +
		` (project_id, team_id, issuer, enabled, created_at, updated_at) VALUES (?1, ?2, ?3, ?4, ?5, ?5)` +
		` ON CONFLICT (project_id, team_id) DO UPDATE SET` +
		` issuer = excluded.issuer, enabled = excluded.enabled, updated_at = excluded.updated_at` +
		` RETURNING created_at, updated_at`

	deleteExpiredAssertionJTIsStmt = `DELETE FROM assertion_jtis WHERE project_id = ? AND issuer = ? AND expires_at < ?`
	insertAssertionJTIStmt         = `INSERT INTO assertion_jtis (project_id, issuer, jti_hash, expires_at)` +
		` VALUES (?, ?, ?, ?) ON CONFLICT (project_id, issuer, jti_hash) DO NOTHING`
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

// UseAssertionJTI implements [service.TrustedIssuerStatements].
func (s trustedIssuerStatements) UseAssertionJTI(ctx context.Context, projectID, issuer, jtiHash string, expiresAt, now time.Time) (bool, error) {
	var used bool
	err := withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		if _, err := tx.Exec(ctx, deleteExpiredAssertionJTIsStmt, projectID, issuer, now.UnixNano()); err != nil {
			return wrapError(err)
		}
		result, err := tx.Exec(ctx, insertAssertionJTIStmt, projectID, issuer, jtiHash, expiresAt.UnixNano())
		if err != nil {
			return wrapError(err)
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return wrapError(err)
		}
		used = affected == 1
		return nil
	})
	return used, err
}

var _ service.TrustedIssuerStatements = (*trustedIssuerStatements)(nil)
