package sqlite

import (
	"context"
	"database/sql"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
)

const (
	createTeamStmt = `INSERT INTO teams (project_id, id, name, created_at, updated_at, personal_owner_user_id)
VALUES (?, ?, ?, ?, ?, NULLIF(?, '')) RETURNING project_id, id, name, status, created_at, updated_at, COALESCE(personal_owner_user_id, ''), COALESCE(default_residency, '')`

	updateTeamStmt = `UPDATE teams SET name = ?, updated_at = ?
WHERE project_id = ? AND id = ? AND status = ?
RETURNING project_id, id, name, status, created_at, updated_at, COALESCE(personal_owner_user_id, ''), COALESCE(default_residency, '')`

	// setTeamDefaultResidencyStmt sets or, with '', clears the cell a
	// project the active team comes to hold on create goes to (ADR 102 §11).
	setTeamDefaultResidencyStmt = `UPDATE teams SET default_residency = NULLIF(?, ''), updated_at = ?
WHERE project_id = ? AND id = ? AND status = ?
RETURNING project_id, id, name, status, created_at, updated_at, COALESCE(personal_owner_user_id, ''), COALESCE(default_residency, '')`

	// No FOR SHARE: the write lock is held from BEGIN IMMEDIATE (see
	// lockProjectStmt). The select only reports a team that is not active.
	lockActiveTeamStmt = `SELECT id FROM teams WHERE project_id = ? AND id = ? AND status = ?`

	deactivateTeamStmt = `UPDATE teams SET status = ?, updated_at = ? WHERE project_id = ? AND id = ? AND status = ?`

	// revokeTeamRolesStmt revokes the roles held on a team that is being
	// deactivated (ADR 099 §1): a deactivated team gives nobody anything.
	revokeTeamRolesStmt = `
UPDATE authz_assignments
SET revoked_at = ?, updated_at = ?
WHERE project_id = ? AND object_type = 'team' AND scope_kind = 'team' AND scope_team_id = ?
  AND revoked_at IS NULL
RETURNING id, project_id, catalog_id,
          principal_type, principal_id, object_type, relation,
          scope_kind, scope_team_id, scope_resource_id,
          grantor_type, grantor_id, delegation_id,
          expires_at, revoked_at, created_at, updated_at`

	// revokeOwnedUsersTeamRolesStmt revokes what the users whose lifecycle
	// the team owns hold on the other teams of the project, as their
	// memberships there end with the team (deactivateOwnedUsersMembershipsStmt):
	// removing a member takes what is scoped to the team from them too.
	revokeOwnedUsersTeamRolesStmt = `
UPDATE authz_assignments
SET revoked_at = ?, updated_at = ?
WHERE project_id = ? AND principal_type = 'user' AND scope_kind = 'team'
  AND revoked_at IS NULL
  AND principal_id IN (SELECT id FROM users WHERE project_id = ? AND lifecycle_owner_team_id = ?)
RETURNING id, project_id, catalog_id,
          principal_type, principal_id, object_type, relation,
          scope_kind, scope_team_id, scope_resource_id,
          grantor_type, grantor_id, delegation_id,
          expires_at, revoked_at, created_at, updated_at`

	deactivateTeamMembershipsStmt = `UPDATE team_memberships SET status = ?, updated_at = ?
WHERE project_id = ? AND team_id = ? AND status <> ?
RETURNING team_id, user_id`

	deactivateTeamOwnedUsersStmt = `UPDATE users SET status = ?, updated_at = ?
WHERE project_id = ? AND lifecycle_owner_team_id = ? AND status <> ?
RETURNING id`

	deactivateOwnedUsersMembershipsStmt = `UPDATE team_memberships SET status = ?, updated_at = ?
WHERE project_id = ? AND status <> ?
  AND user_id IN (SELECT id FROM users WHERE project_id = ? AND lifecycle_owner_team_id = ?)
RETURNING team_id, user_id`

	getTeamQuery = `SELECT project_id, id, name, status, created_at, updated_at, COALESCE(personal_owner_user_id, ''), COALESCE(default_residency, '') FROM teams`
)

type teamStatements struct{ statement }

func newTeamStatements(client queryExecutor) teamStatements {
	return teamStatements{client: client}
}

// CreateTeam implements [service.TeamStatements].
func (ts teamStatements) CreateTeam(ctx context.Context, team *domain.Team) error {
	if err := ensureManagedID(&team.ID, domain.PrefixTeam); err != nil {
		return err
	}
	now := nowUnixNano()
	return withTransaction(ctx, ts.client, func(ctx context.Context, tx queryExecutor) error {
		row := tx.QueryRow(ctx, createTeamStmt, team.ProjectID, team.ID, team.Name, now, now, team.PersonalOwnerUserID)
		if err := scanTeamRow(row, team); err != nil {
			return wrapError(err)
		}
		rsi := newResourceScopeStatements(tx)
		if err := rsi.UpsertResourceScope(ctx, domain.NewTeamResourceScope(team.ProjectID, team.ID)); err != nil {
			return err
		}
		return writeSearchEntry(ctx, tx, domain.TeamSearchEntry(team))
	})
}

// GetTeamByID implements [service.TeamStatements].
func (ts teamStatements) GetTeamByID(ctx context.Context, projectID, id string) (*domain.Team, error) {
	return ts.GetTeam(ctx, database.And(
		database.Equal(database.Col(domain.TeamFieldProjectID), projectID),
		database.Equal(database.Col(domain.TeamFieldID), id),
	))
}

// LockActiveTeam implements [service.TeamStatements].
func (ts teamStatements) LockActiveTeam(ctx context.Context, projectID, id string) error {
	var locked string
	return wrapError(ts.client.QueryRow(ctx, lockActiveTeamStmt, projectID, id, domain.TeamStatusActive.String()).Scan(&locked))
}

// GetTeam implements [service.TeamStatements].
func (ts teamStatements) GetTeam(ctx context.Context, filter database.Filter[domain.TeamField]) (*domain.Team, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, getTeamQuery, &database.ListOptions[domain.TeamField]{
		Filter: filter,
	}, teamSchema); err != nil {
		return nil, err
	}
	rows, err := ts.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	team, err := collectExactlyOneRow(rows, scanTeam)
	if err != nil {
		return nil, wrapError(err)
	}
	return team, nil
}

// UpdateTeam implements [service.TeamStatements].
// The whole team is returned after the update.
// Only active teams are updated.
// Update of a deactivated or a non-existent team returns [database.NoRowFoundError].
func (ts teamStatements) UpdateTeam(ctx context.Context, team *domain.Team) error {
	now := nowUnixNano()
	return withTransaction(ctx, ts.client, func(ctx context.Context, tx queryExecutor) error {
		row := tx.QueryRow(
			ctx,
			updateTeamStmt,
			team.Name,
			now,
			team.ProjectID,
			team.ID,
			domain.TeamStatusActive.String(),
		)
		if err := scanTeamRow(row, team); err != nil {
			return wrapError(err)
		}
		return writeSearchEntry(ctx, tx, domain.TeamSearchEntry(team))
	})
}

// SetTeamDefaultResidency implements [service.TeamStatements].
func (ts teamStatements) SetTeamDefaultResidency(ctx context.Context, team *domain.Team) error {
	row := ts.client.QueryRow(ctx, setTeamDefaultResidencyStmt,
		team.DefaultResidency, nowUnixNano(), team.ProjectID, team.ID, domain.TeamStatusActive.String())
	return wrapError(scanTeamRow(row, team))
}

// ListTeams implements [service.TeamStatements].
func (ts teamStatements) ListTeams(ctx context.Context, filter *database.ListOptions[domain.TeamField]) (*database.ListResult[*domain.Team], error) {
	teams, nextCursor, err := pagination.Page(filter.Pagination, teamSchema, func(limit uint32) ([]*domain.Team, error) {
		filter := filter.WithLimit(limit)
		var compiler statementCompiler
		if err := compileList(ctx, &compiler, getTeamQuery, filter, teamSchema, "teams", "id"); err != nil {
			return nil, err
		}
		rows, err := ts.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		defer rows.Close()
		teams, err := collectRows(rows, scanTeam)
		if err != nil {
			return nil, wrapError(err)
		}
		return teams, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.Team]{Items: teams, NextCursor: nextCursor}, nil
}

// DeactivateTeam implements [service.TeamStatements].
// Deactivating a team that is not active is a no-op, so updated_at records when
// the team was deactivated, not when delete was last called.
func (ts teamStatements) DeactivateTeam(ctx context.Context, projectID, id string) (bool, error) {
	deactivation, err := ts.DeactivateTeamCascade(ctx, projectID, id)
	return deactivation != nil, err
}

// DeactivateTeamCascade implements [service.TeamStatements].
func (ts teamStatements) DeactivateTeamCascade(ctx context.Context, projectID, id string) (*domain.TeamDeactivation, error) {
	membershipRemoved := domain.MembershipStatusRemoved.String()
	userDeactivated := domain.UserStatusDeactivated.String()
	teamDeactivated := domain.TeamStatusDeactivated.String()
	teamActive := domain.TeamStatusActive.String()
	now := nowUnixNano()

	var deactivation *domain.TeamDeactivation
	err := withTransaction(ctx, ts.client, func(ctx context.Context, tx queryExecutor) error {
		result, err := tx.Exec(ctx, deactivateTeamStmt, teamDeactivated, now, projectID, id, teamActive)
		if err != nil {
			return wrapError(err)
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return wrapError(err)
		}
		// No active team: unknown, or already tombstoned.
		if affected == 0 {
			return nil
		}
		changed := &domain.TeamDeactivation{}
		query := func(stmt string, scan func(*sql.Rows) error, args ...any) error {
			rows, err := tx.Query(ctx, stmt, args...)
			if err != nil {
				return wrapError(err)
			}
			defer rows.Close()
			for rows.Next() {
				if err := scan(rows); err != nil {
					return wrapError(err)
				}
			}
			return wrapError(rows.Err())
		}
		membership := func(rows *sql.Rows) error {
			m := domain.TeamMembership{ProjectID: projectID, Status: domain.MembershipStatusRemoved}
			if err := rows.Scan(&m.TeamID, &m.UserID); err != nil {
				return err
			}
			changed.RemovedMemberships = append(changed.RemovedMemberships, m)
			return nil
		}
		user := func(rows *sql.Rows) error {
			var userID string
			if err := rows.Scan(&userID); err != nil {
				return err
			}
			changed.DeactivatedUserIDs = append(changed.DeactivatedUserIDs, userID)
			return nil
		}
		// Users before memberships: keep the step order in step with Postgres
		// (a delete locks the user, then LockUserAccess the memberships). SQLite itself cannot
		// deadlock here with one writer.
		if err := query(deactivateTeamOwnedUsersStmt, user, userDeactivated, now, projectID, id, userDeactivated); err != nil {
			return err
		}
		if err := query(deactivateTeamMembershipsStmt, membership, membershipRemoved, now, projectID, id, membershipRemoved); err != nil {
			return err
		}
		if err := query(deactivateOwnedUsersMembershipsStmt, membership, membershipRemoved, now, projectID, membershipRemoved, projectID, id); err != nil {
			return err
		}
		roles, err := tx.Query(ctx, revokeTeamRolesStmt, now, now, projectID, id)
		if err != nil {
			return wrapError(err)
		}
		changed.RevokedRoles, err = collectRows(roles, scanAuthzAssignment)
		if err != nil {
			return wrapError(err)
		}
		roles, err = tx.Query(ctx, revokeOwnedUsersTeamRolesStmt, now, now, projectID, projectID, id)
		if err != nil {
			return wrapError(err)
		}
		owned, err := collectRows(roles, scanAuthzAssignment)
		if err != nil {
			return wrapError(err)
		}
		changed.RevokedRoles = append(changed.RevokedRoles, owned...)
		deactivation = changed
		edges := newAuthzMembershipEdgeStatements(tx)
		return edges.DeleteAuthzMembershipEdgesForTeamDeactivate(ctx, projectID, id)
	})
	if err != nil {
		return nil, err
	}
	return deactivation, nil
}

func scanTeamRow(row *sql.Row, team *domain.Team) error {
	var (
		statusStr            string
		createdNano, updNano int64
	)
	if err := row.Scan(&team.ProjectID, &team.ID, &team.Name, &statusStr, &createdNano, &updNano, &team.PersonalOwnerUserID, &team.DefaultResidency); err != nil {
		return err
	}
	team.Status = domain.TeamStatus(statusStr)
	team.CreatedAt = timeFromUnixNano(createdNano)
	team.UpdatedAt = timeFromUnixNano(updNano)
	return nil
}

func scanTeam(rows *sql.Rows) (*domain.Team, error) {
	team := new(domain.Team)
	var (
		statusStr            string
		createdNano, updNano int64
	)
	if err := rows.Scan(&team.ProjectID, &team.ID, &team.Name, &statusStr, &createdNano, &updNano, &team.PersonalOwnerUserID, &team.DefaultResidency); err != nil {
		return nil, err
	}
	team.Status = domain.TeamStatus(statusStr)
	team.CreatedAt = timeFromUnixNano(createdNano)
	team.UpdatedAt = timeFromUnixNano(updNano)
	return team, nil
}

var _ service.TeamStatements = (*teamStatements)(nil)

var teamSchema = database.NewSchema(map[domain.TeamField]database.FieldBinding[domain.Team]{
	domain.TeamFieldProjectID: {
		SQLName:  "project_id",
		Accessor: func(t *domain.Team) any { return t.ProjectID },
		Coerce:   database.CoerceString,
	},
	domain.TeamFieldID: {
		SQLName:  "id",
		Accessor: func(t *domain.Team) any { return t.ID },
		Coerce:   database.CoerceString,
	},
	domain.TeamFieldName: {
		SQLName:  "name",
		Accessor: func(t *domain.Team) any { return t.Name },
		Coerce:   database.CoerceString,
	},
	domain.TeamFieldStatus: {
		SQLName:  "status",
		Accessor: func(t *domain.Team) any { return string(t.Status) },
		Coerce:   database.CoerceString,
	},
	domain.TeamFieldCreatedAt: {
		SQLName:  "created_at",
		Accessor: func(t *domain.Team) any { return t.CreatedAt },
		Coerce:   database.CoerceTime,
	},
	domain.TeamFieldUpdatedAt: {
		SQLName:  "updated_at",
		Accessor: func(t *domain.Team) any { return t.UpdatedAt },
		Coerce:   database.CoerceTime,
	},
})
