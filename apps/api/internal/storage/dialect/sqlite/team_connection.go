package sqlite

import (
	"context"
	"database/sql"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	teamConnectionColumns = `c.project_id, c.team_id, c.connection_id, c.issuer, c.enabled, c.client_secret, c.created_at, c.updated_at,` +
		` (SELECT json_group_array(domain) FROM (SELECT d.domain FROM team_connection_domains d` +
		` WHERE d.project_id = c.project_id AND d.team_id = c.team_id ORDER BY d.domain))`
	teamConnectionByTeamStmt = `SELECT ` + teamConnectionColumns + ` FROM team_connections c` +
		` WHERE c.project_id = ? AND c.team_id = ?`
	teamConnectionByConnectionStmt = `SELECT ` + teamConnectionColumns + ` FROM team_connections c` +
		` WHERE c.project_id = ? AND c.connection_id = ?`
	teamConnectionsByIssuerStmt = `SELECT ` + teamConnectionColumns + ` FROM team_connections c` +
		` WHERE c.project_id = ? AND c.issuer = ? ORDER BY c.team_id`
	teamConnectionByDomainStmt = `SELECT ` + teamConnectionColumns + ` FROM team_connections c` +
		` JOIN team_connection_domains x ON x.project_id = c.project_id AND x.team_id = c.team_id` +
		` WHERE c.project_id = ? AND x.domain = ?`
	// putTeamConnectionStmt keeps created_at and the connection of the row there is.
	putTeamConnectionStmt = `INSERT INTO team_connections` +
		` (project_id, team_id, connection_id, enabled, client_secret, created_at, updated_at, issuer)` +
		` VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?6, ?7)` +
		` ON CONFLICT (project_id, team_id) DO UPDATE SET` +
		` issuer = excluded.issuer, enabled = excluded.enabled, client_secret = excluded.client_secret, updated_at = excluded.updated_at` +
		` RETURNING created_at, updated_at`
	deleteTeamConnectionDomainsStmt = `DELETE FROM team_connection_domains WHERE project_id = ? AND team_id = ?`
	deleteTeamConnectionStmt        = `DELETE FROM team_connections WHERE project_id = ? AND team_id = ?`
	insertTeamConnectionDomainStmt  = `INSERT INTO team_connection_domains (project_id, domain, team_id) VALUES (?, ?, ?)`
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
	defer rows.Close()
	var connections []*domain.TeamConnection
	for rows.Next() {
		connection, err := scanTeamConnection(rows)
		if err != nil {
			return nil, wrapError(err)
		}
		connections = append(connections, connection)
	}
	return connections, wrapError(rows.Err())
}

func (s teamConnectionStatements) getOne(ctx context.Context, stmt, projectID, key string) (*domain.TeamConnection, error) {
	rows, err := s.client.Query(ctx, stmt, projectID, key)
	if err != nil {
		return nil, wrapError(err)
	}
	connection, err := collectExactlyOneRow(rows, scanTeamConnection)
	if err != nil {
		return nil, wrapError(err)
	}
	return connection, nil
}

// PutTeamConnection implements [service.TeamConnectionStatements].
func (s teamConnectionStatements) PutTeamConnection(ctx context.Context, connection *domain.TeamConnection) error {
	return withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		var createdNano, updatedNano int64
		if err := tx.QueryRow(ctx, putTeamConnectionStmt,
			connection.ProjectID,
			connection.TeamID,
			connection.ConnectionID,
			connection.Enabled,
			connection.ClientSecret,
			connection.UpdatedAt.UnixNano(),
			connection.Issuer,
		).Scan(&createdNano, &updatedNano); err != nil {
			return wrapError(err)
		}
		connection.CreatedAt = timeFromUnixNano(createdNano)
		connection.UpdatedAt = timeFromUnixNano(updatedNano)
		if _, err := tx.Exec(ctx, deleteTeamConnectionDomainsStmt, connection.ProjectID, connection.TeamID); err != nil {
			return wrapError(err)
		}
		for _, d := range connection.Domains {
			if _, err := tx.Exec(ctx, insertTeamConnectionDomainStmt, connection.ProjectID, d, connection.TeamID); err != nil {
				return wrapError(err)
			}
		}
		return nil
	})
}

func scanTeamConnection(rows *sql.Rows) (*domain.TeamConnection, error) {
	var (
		connection               domain.TeamConnection
		domains                  string
		createdNano, updatedNano int64
	)
	if err := rows.Scan(
		&connection.ProjectID,
		&connection.TeamID,
		&connection.ConnectionID,
		&connection.Issuer,
		&connection.Enabled,
		&connection.ClientSecret,
		&createdNano,
		&updatedNano,
		&domains,
	); err != nil {
		return nil, err
	}
	var err error
	if connection.Domains, err = decodeJSONStrings(domains); err != nil {
		return nil, err
	}
	connection.CreatedAt = timeFromUnixNano(createdNano)
	connection.UpdatedAt = timeFromUnixNano(updatedNano)
	return &connection, nil
}

var _ service.TeamConnectionStatements = (*teamConnectionStatements)(nil)
