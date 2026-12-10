package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	teamConnectionColumns = `c.project_id, c.team_id, c.connection_id, c.issuer, c.enabled, c.client_secret, c.created_at, c.updated_at,` +
		` ARRAY(SELECT d.domain FROM zitadel_nextgen.team_connection_domains d` +
		` WHERE d.project_id = c.project_id AND d.team_id = c.team_id ORDER BY d.domain)`
	teamConnectionByTeamStmt = `SELECT ` + teamConnectionColumns + ` FROM zitadel_nextgen.team_connections c` +
		` WHERE c.project_id = $1 AND c.team_id = $2`
	teamConnectionByConnectionStmt = `SELECT ` + teamConnectionColumns + ` FROM zitadel_nextgen.team_connections c` +
		` WHERE c.project_id = $1 AND c.connection_id = $2`
	teamConnectionsByIssuerStmt = `SELECT ` + teamConnectionColumns + ` FROM zitadel_nextgen.team_connections c` +
		` WHERE c.project_id = $1 AND c.issuer = $2 ORDER BY c.team_id`
	teamConnectionByDomainStmt = `SELECT ` + teamConnectionColumns + ` FROM zitadel_nextgen.team_connections c` +
		` JOIN zitadel_nextgen.team_connection_domains x ON x.project_id = c.project_id AND x.team_id = c.team_id` +
		` WHERE c.project_id = $1 AND x.domain = $2`
	// putTeamConnectionStmt keeps created_at and the connection of the row there is.
	putTeamConnectionStmt = `INSERT INTO zitadel_nextgen.team_connections` +
		` (project_id, team_id, connection_id, enabled, client_secret, created_at, updated_at, issuer)` +
		` VALUES ($1, $2, $3, $4, $5, $6, $6, $7)` +
		` ON CONFLICT (project_id, team_id) DO UPDATE SET` +
		` issuer = EXCLUDED.issuer, enabled = EXCLUDED.enabled, client_secret = EXCLUDED.client_secret, updated_at = EXCLUDED.updated_at` +
		` RETURNING created_at, updated_at`
	deleteTeamConnectionDomainsStmt = `DELETE FROM zitadel_nextgen.team_connection_domains WHERE project_id = $1 AND team_id = $2`
	deleteTeamConnectionStmt        = `DELETE FROM zitadel_nextgen.team_connections WHERE project_id = $1 AND team_id = $2`
	insertTeamConnectionDomainsStmt = `INSERT INTO zitadel_nextgen.team_connection_domains (project_id, domain, team_id)` +
		` SELECT $1, d, $2 FROM unnest($3::text[]) AS d`
)

type teamConnectionStatements struct{ statement }

func newTeamConnectionStatements(client queryExecutor) teamConnectionStatements {
	return teamConnectionStatements{client: client}
}

// GetTeamConnection implements [service.TeamConnectionStatements].
func (s teamConnectionStatements) GetTeamConnection(ctx context.Context, projectID, teamID string) (*domain.TeamConnection, error) {
	return s.getOne(ctx, teamConnectionByTeamStmt, projectID, teamID)
}

// GetTeamConnectionByConnectionID implements [service.TeamConnectionStatements].
func (s teamConnectionStatements) GetTeamConnectionByConnectionID(ctx context.Context, projectID, connectionID string) (*domain.TeamConnection, error) {
	return s.getOne(ctx, teamConnectionByConnectionStmt, projectID, connectionID)
}

// GetTeamConnectionByDomain implements [service.TeamConnectionStatements].
func (s teamConnectionStatements) GetTeamConnectionByDomain(ctx context.Context, projectID, emailDomain string) (*domain.TeamConnection, error) {
	return s.getOne(ctx, teamConnectionByDomainStmt, projectID, emailDomain)
}

// ListTeamConnectionsByIssuer implements [service.TeamConnectionStatements].
func (s teamConnectionStatements) ListTeamConnectionsByIssuer(ctx context.Context, projectID, issuer string) ([]*domain.TeamConnection, error) {
	rows, err := s.client.Query(ctx, teamConnectionsByIssuerStmt, projectID, issuer)
	if err != nil {
		return nil, wrapError(err)
	}
	connections, err := pgx.CollectRows(rows, scanTeamConnection)
	if err != nil {
		return nil, wrapError(err)
	}
	return connections, nil
}

func (s teamConnectionStatements) getOne(ctx context.Context, stmt, projectID, key string) (*domain.TeamConnection, error) {
	rows, err := s.client.Query(ctx, stmt, projectID, key)
	if err != nil {
		return nil, wrapError(err)
	}
	connection, err := pgx.CollectExactlyOneRow(rows, scanTeamConnection)
	if err != nil {
		return nil, wrapError(err)
	}
	return connection, nil
}

// PutTeamConnection implements [service.TeamConnectionStatements].
func (s teamConnectionStatements) PutTeamConnection(ctx context.Context, connection *domain.TeamConnection) error {
	return withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		if err := tx.QueryRow(ctx, putTeamConnectionStmt,
			connection.ProjectID,
			connection.TeamID,
			connection.ConnectionID,
			connection.Enabled,
			connection.ClientSecret,
			connection.UpdatedAt,
			connection.Issuer,
		).Scan(&connection.CreatedAt, &connection.UpdatedAt); err != nil {
			return wrapError(err)
		}
		if _, err := tx.Exec(ctx, deleteTeamConnectionDomainsStmt, connection.ProjectID, connection.TeamID); err != nil {
			return wrapError(err)
		}
		if len(connection.Domains) == 0 {
			return nil
		}
		_, err := tx.Exec(ctx, insertTeamConnectionDomainsStmt, connection.ProjectID, connection.TeamID, connection.Domains)
		return wrapError(err)
	})
}

func scanTeamConnection(row pgx.CollectableRow) (*domain.TeamConnection, error) {
	var connection domain.TeamConnection
	if err := row.Scan(
		&connection.ProjectID,
		&connection.TeamID,
		&connection.ConnectionID,
		&connection.Issuer,
		&connection.Enabled,
		&connection.ClientSecret,
		&connection.CreatedAt,
		&connection.UpdatedAt,
		&connection.Domains,
	); err != nil {
		return nil, err
	}
	return &connection, nil
}

var _ service.TeamConnectionStatements = (*teamConnectionStatements)(nil)
