package sqlite

import (
	"context"
	"database/sql"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	"github.com/zitadel/nextgen/internal/storage/teammembership"
	"github.com/zitadel/nextgen/internal/storage/userteam"
)

const (
	lockActiveTeamMembershipStmt = `SELECT user_id FROM team_memberships WHERE project_id = ? AND team_id = ? AND user_id = ? AND status = ?`

	createTeamMembershipStmt = `INSERT INTO team_memberships (project_id, team_id, user_id, status, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?) RETURNING created_at, updated_at`

	updateTeamMembershipStatusStmt = `UPDATE team_memberships SET status = ?, updated_at = ?
WHERE project_id = ? AND team_id = ? AND user_id = ? AND status <> ?`

	teamMembershipQuery = `SELECT project_id, team_id, user_id, status, created_at, updated_at FROM team_memberships`

	// userTeamQuery is the roster read: memberships joined to the team they
	// point at, so one page carries each team's name. The aliases `m` and `t`
	// are the ones userteam.Schema qualifies its column names with.
	userTeamQuery = `SELECT m.project_id, m.user_id, m.team_id, t.name, m.status, m.created_at, m.updated_at,
  COALESCE(t.personal_owner_user_id = m.user_id, 0)
FROM team_memberships m
JOIN teams t ON t.project_id = m.project_id AND t.id = m.team_id`
)

type teamMembershipStatements struct{ statement }

func newTeamMembershipStatements(client queryExecutor) teamMembershipStatements {
	return teamMembershipStatements{client: client}
}

// CreateTeamMembership implements [service.TeamMembershipStatements].
func (s teamMembershipStatements) CreateTeamMembership(ctx context.Context, membership *domain.TeamMembership) error {
	now := nowUnixNano()
	return withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		var createdNano, updNano int64
		err := tx.QueryRow(ctx, createTeamMembershipStmt,
			membership.ProjectID, membership.TeamID, membership.UserID, membership.Status.String(), now, now,
		).Scan(&createdNano, &updNano)
		if err != nil {
			return wrapError(err)
		}
		membership.CreatedAt = timeFromUnixNano(createdNano)
		membership.UpdatedAt = timeFromUnixNano(updNano)
		edges := newAuthzMembershipEdgeStatements(tx)
		return service.SyncUserTeamMembershipEdge(ctx, &edges, membership.ProjectID, membership.TeamID, membership.UserID, membership.Status)
	})
}

// GetTeamMembership implements [service.TeamMembershipStatements].
func (s teamMembershipStatements) GetTeamMembership(ctx context.Context, projectID, teamID, userID string) (*domain.TeamMembership, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, teamMembershipQuery, &database.ListOptions[domain.TeamMembershipField]{
		Filter: database.And(
			database.Equal(database.Col(domain.TeamMembershipFieldProjectID), projectID),
			database.Equal(database.Col(domain.TeamMembershipFieldTeamID), teamID),
			database.Equal(database.Col(domain.TeamMembershipFieldUserID), userID),
		),
	}, teammembership.Schema); err != nil {
		return nil, err
	}
	rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	m, err := collectExactlyOneRow(rows, scanTeamMembership)
	if err != nil {
		return nil, wrapError(err)
	}
	return m, nil
}

// LockActiveTeamMembership implements [service.TeamMembershipStatements].
func (s teamMembershipStatements) LockActiveTeamMembership(ctx context.Context, projectID, teamID, userID string) error {
	var locked string
	return wrapError(s.client.QueryRow(ctx, lockActiveTeamMembershipStmt, projectID, teamID, userID, domain.MembershipStatusActive.String()).Scan(&locked))
}

// ListTeamMemberships implements [service.TeamMembershipStatements].
func (s teamMembershipStatements) ListTeamMemberships(ctx context.Context, filter *database.ListOptions[domain.TeamMembershipField]) (*database.ListResult[*domain.TeamMembership], error) {
	memberships, nextCursor, err := pagination.Page(filter.Pagination, teammembership.Schema, func(limit uint32) ([]*domain.TeamMembership, error) {
		filter := filter.WithLimit(limit)
		var compiler statementCompiler
		if err := compileRead(&compiler, teamMembershipQuery, filter, teammembership.Schema); err != nil {
			return nil, err
		}
		rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		defer rows.Close()
		memberships, err := collectRows(rows, scanTeamMembership)
		if err != nil {
			return nil, wrapError(err)
		}
		return memberships, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.TeamMembership]{Items: memberships, NextCursor: nextCursor}, nil
}

// ListUserTeams implements [service.TeamMembershipStatements].
func (s teamMembershipStatements) ListUserTeams(ctx context.Context, filter *database.ListOptions[domain.UserTeamField]) (*database.ListResult[*domain.UserTeam], error) {
	teams, nextCursor, err := pagination.Page(filter.Pagination, userteam.Schema, func(limit uint32) ([]*domain.UserTeam, error) {
		filter := filter.WithLimit(limit)
		var compiler statementCompiler
		if err := compileRead(&compiler, userTeamQuery, filter, userteam.Schema); err != nil {
			return nil, err
		}
		rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		defer rows.Close()
		teams, err := collectRows(rows, scanUserTeam)
		if err != nil {
			return nil, wrapError(err)
		}
		return teams, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.UserTeam]{Items: teams, NextCursor: nextCursor}, nil
}

// UpdateTeamMembershipStatus implements [service.TeamMembershipStatements].
func (s teamMembershipStatements) UpdateTeamMembershipStatus(ctx context.Context, projectID, teamID, userID string, status domain.MembershipStatus) (changed bool, err error) {
	now := nowUnixNano()
	err = withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		n, err := execAffected(ctx, tx, updateTeamMembershipStatusStmt, status.String(), now, projectID, teamID, userID, status.String())
		if err != nil {
			return err
		}
		if changed = n > 0; !changed {
			return nil
		}
		edges := newAuthzMembershipEdgeStatements(tx)
		return service.SyncUserTeamMembershipEdge(ctx, &edges, projectID, teamID, userID, status)
	})
	return changed, err
}

func scanTeamMembership(rows *sql.Rows) (*domain.TeamMembership, error) {
	membership := new(domain.TeamMembership)
	var (
		statusStr            string
		createdNano, updNano int64
	)
	if err := rows.Scan(
		&membership.ProjectID, &membership.TeamID, &membership.UserID,
		&statusStr, &createdNano, &updNano,
	); err != nil {
		return nil, err
	}
	membership.Status = domain.MembershipStatus(statusStr)
	membership.CreatedAt = timeFromUnixNano(createdNano)
	membership.UpdatedAt = timeFromUnixNano(updNano)
	return membership, nil
}

func scanUserTeam(rows *sql.Rows) (*domain.UserTeam, error) {
	team := new(domain.UserTeam)
	var (
		statusStr            string
		createdNano, updNano int64
	)
	if err := rows.Scan(
		&team.ProjectID, &team.UserID, &team.TeamID, &team.TeamName,
		&statusStr, &createdNano, &updNano, &team.Personal,
	); err != nil {
		return nil, err
	}
	team.Status = domain.MembershipStatus(statusStr)
	team.CreatedAt = timeFromUnixNano(createdNano)
	team.UpdatedAt = timeFromUnixNano(updNano)
	return team, nil
}

var _ service.TeamMembershipStatements = (*teamMembershipStatements)(nil)

const (
	lockActiveTeamAdminsStmt = `SELECT m.user_id
FROM team_memberships m
JOIN users u ON u.project_id = m.project_id AND u.id = m.user_id AND u.status = ?
WHERE m.project_id = ? AND m.team_id = ? AND m.status = ?
  AND EXISTS (
    SELECT 1 FROM authz_assignments a
    WHERE a.project_id = m.project_id AND a.principal_type = 'user' AND a.principal_id = m.user_id
      AND a.object_type = 'team' AND a.relation = 'admin' AND a.scope_kind = 'team' AND a.scope_team_id = m.team_id
      AND a.revoked_at IS NULL AND (a.expires_at IS NULL OR a.expires_at > ?)
  )
ORDER BY m.user_id`
	countActiveTeamMembersStmt = `SELECT count(*) FROM team_memberships WHERE project_id = ? AND team_id = ? AND status = ?`
)

// LockActiveTeamAdmins implements [service.TeamMembershipStatements].
func (s teamMembershipStatements) LockActiveTeamAdmins(ctx context.Context, projectID, teamID string) ([]string, int, error) {
	rows, err := s.client.Query(ctx, lockActiveTeamAdminsStmt, domain.UserStatusActive.String(), projectID, teamID, domain.MembershipStatusActive.String(), nowUnixNano())
	if err != nil {
		return nil, 0, wrapError(err)
	}
	defer func() { _ = rows.Close() }()
	var admins []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, 0, wrapError(err)
		}
		admins = append(admins, id)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, wrapError(err)
	}
	var members int
	if err := s.client.QueryRow(ctx, countActiveTeamMembersStmt, projectID, teamID, domain.MembershipStatusActive.String()).Scan(&members); err != nil {
		return nil, 0, wrapError(err)
	}
	return admins, members, nil
}
