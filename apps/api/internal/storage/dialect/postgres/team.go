package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
)

const (
	createTeamStmt = `INSERT INTO zitadel_nextgen.teams (project_id, id, name, personal_owner_user_id) VALUES ($1, $2, $3, NULLIF($4, '')) RETURNING project_id, id, name, status, created_at, updated_at, COALESCE(personal_owner_user_id, ''), COALESCE(default_residency, '')`
	teamQuery      = `SELECT project_id, id, name, status, created_at, updated_at, COALESCE(personal_owner_user_id, ''), COALESCE(default_residency, '') FROM zitadel_nextgen.teams`
	updateTeamStmt = `UPDATE zitadel_nextgen.teams SET name = $3, updated_at = now() WHERE project_id = $1 AND id = $2 AND status = $4 RETURNING project_id, id, name, status, created_at, updated_at, COALESCE(personal_owner_user_id, ''), COALESCE(default_residency, '')`
	// setTeamDefaultResidencyStmt sets or, with '', clears the cell a
	// project the active team comes to hold on create goes to (ADR 103 §11).
	setTeamDefaultResidencyStmt = `UPDATE zitadel_nextgen.teams SET default_residency = NULLIF($3, ''), updated_at = now() WHERE project_id = $1 AND id = $2 AND status = $4 RETURNING project_id, id, name, status, created_at, updated_at, COALESCE(personal_owner_user_id, ''), COALESCE(default_residency, '')`

	// FOR SHARE conflicts with the row lock deactivateTeamStmt's UPDATE takes,
	// and with nothing another reader of the team takes. A plain SELECT would
	// not wait at READ COMMITTED. After a wait the status is read again, so a
	// team deactivated meanwhile matches no row.
	lockActiveTeamStmt = `SELECT id FROM zitadel_nextgen.teams WHERE project_id = $1 AND id = $2 AND status = $3 FOR SHARE`
	// The project row is locked before the team, the order a project delete
	// takes them in, so the delete waits here instead of on the team while
	// this transaction waits on the project at its foreign key check (a
	// deadlock). FOR KEY SHARE is the lock that check takes, and only a
	// delete of the project conflicts with it.
	lockTeamProjectStmt = `SELECT id FROM zitadel_nextgen.projects WHERE id = $1 FOR KEY SHARE`

	deactivateTeamStmt = `
UPDATE zitadel_nextgen.teams
SET status = $1, updated_at = now()
WHERE project_id = $2 AND id = $3 AND status = $4`

	// revokeTeamRolesStmt revokes the roles held on a team that is being
	// deactivated (ADR 099 §1): a deactivated team gives nobody anything.
	revokeTeamRolesStmt = `
UPDATE zitadel_nextgen.authz_assignments
SET revoked_at = now(), updated_at = now()
WHERE project_id = $1 AND object_type = 'team' AND scope_kind = 'team' AND scope_team_id = $2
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
UPDATE zitadel_nextgen.authz_assignments
SET revoked_at = now(), updated_at = now()
WHERE project_id = $1 AND principal_type = 'user' AND scope_kind = 'team'
  AND revoked_at IS NULL
  AND principal_id IN (
    SELECT id FROM zitadel_nextgen.users
    WHERE project_id = $1 AND lifecycle_owner_team_id = $2
  )
RETURNING id, project_id, catalog_id,
          principal_type, principal_id, object_type, relation,
          scope_kind, scope_team_id, scope_resource_id,
          grantor_type, grantor_id, delegation_id,
          expires_at, revoked_at, created_at, updated_at`

	deactivateTeamMembershipsStmt = `
UPDATE zitadel_nextgen.team_memberships
SET status = $1, updated_at = now()
WHERE project_id = $2 AND team_id = $3 AND status <> $1
RETURNING team_id, user_id`

	deactivateTeamOwnedUsersStmt = `
UPDATE zitadel_nextgen.users
SET status = $1, updated_at = now()
WHERE project_id = $2 AND lifecycle_owner_team_id = $3 AND status <> $1
RETURNING id`

	deactivateOwnedUsersMembershipsStmt = `
UPDATE zitadel_nextgen.team_memberships
SET status = $1, updated_at = now()
WHERE project_id = $2 AND status <> $1
  AND user_id IN (
    SELECT id FROM zitadel_nextgen.users
    WHERE project_id = $3 AND lifecycle_owner_team_id = $4
  )
RETURNING team_id, user_id`
)

type teamStatements struct{ statement }

func newTeamStatements(client queryExecutor) teamStatements {
	return teamStatements{
		client: client,
	}
}

// CreateTeam implements [service.TeamStatements].
func (ts teamStatements) CreateTeam(ctx context.Context, team *domain.Team) error {
	if err := ensureManagedID(&team.ID, domain.PrefixTeam); err != nil {
		return err
	}
	return withTransaction(ctx, ts.client, func(ctx context.Context, tx queryExecutor) error {
		var status string
		err := tx.QueryRow(ctx, createTeamStmt, team.ProjectID, team.ID, team.Name, team.PersonalOwnerUserID).
			Scan(&team.ProjectID, &team.ID, &team.Name, &status, &team.CreatedAt, &team.UpdatedAt, &team.PersonalOwnerUserID, &team.DefaultResidency)
		if err != nil {
			return wrapError(err)
		}
		team.Status = domain.TeamStatus(status)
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
	if err := ts.client.QueryRow(ctx, lockTeamProjectStmt, projectID).Scan(&locked); err != nil {
		return wrapError(err)
	}
	return wrapError(ts.client.QueryRow(ctx, lockActiveTeamStmt, projectID, id, domain.TeamStatusActive.String()).Scan(&locked))
}

// GetTeam implements [service.TeamStatements].
func (ts teamStatements) GetTeam(ctx context.Context, filter database.Filter[domain.TeamField]) (*domain.Team, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, teamQuery, &database.ListOptions[domain.TeamField]{
		Filter: filter,
	}, teamSchema); err != nil {
		return nil, err
	}

	rows, err := ts.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	team, err := pgx.CollectExactlyOneRow(rows, ts.scanTeam)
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
	return withTransaction(ctx, ts.client, func(ctx context.Context, tx queryExecutor) error {
		if err := tx.QueryRow(ctx, updateTeamStmt, team.ProjectID, team.ID, team.Name, domain.TeamStatusActive.String()).
			Scan(
				&team.ProjectID,
				&team.ID,
				&team.Name,
				&team.Status,
				&team.CreatedAt,
				&team.UpdatedAt,
				&team.PersonalOwnerUserID,
				&team.DefaultResidency,
			); err != nil {
			return wrapError(err)
		}
		return writeSearchEntry(ctx, tx, domain.TeamSearchEntry(team))
	})
}

// SetTeamDefaultResidency implements [service.TeamStatements].
func (ts teamStatements) SetTeamDefaultResidency(ctx context.Context, team *domain.Team) error {
	var status string
	if err := ts.client.QueryRow(ctx, setTeamDefaultResidencyStmt, team.ProjectID, team.ID, team.DefaultResidency, domain.TeamStatusActive.String()).
		Scan(&team.ProjectID, &team.ID, &team.Name, &status, &team.CreatedAt, &team.UpdatedAt, &team.PersonalOwnerUserID, &team.DefaultResidency); err != nil {
		return wrapError(err)
	}
	team.Status = domain.TeamStatus(status)
	return nil
}

// ListTeams implements [service.TeamStatements].
func (ts teamStatements) ListTeams(ctx context.Context, filter *database.ListOptions[domain.TeamField]) (*database.ListResult[*domain.Team], error) {
	teams, nextCursor, err := pagination.Page(filter.Pagination, teamSchema, func(limit uint32) ([]*domain.Team, error) {
		filter := filter.WithLimit(limit)
		var compiler statementCompiler
		if err := compileList(ctx, &compiler, teamQuery, filter, teamSchema, "zitadel_nextgen.teams", "id"); err != nil {
			return nil, err
		}

		rows, err := ts.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}

		teams, err := pgx.CollectRows(rows, ts.scanTeam)
		if err != nil {
			return nil, wrapError(err)
		}

		return teams, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.Team]{
		Items:      teams,
		NextCursor: nextCursor,
	}, nil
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

	var deactivation *domain.TeamDeactivation
	err := withTransaction(ctx, ts.client, func(ctx context.Context, tx queryExecutor) error {
		tag, err := tx.Exec(ctx, deactivateTeamStmt, teamDeactivated, projectID, id, teamActive)
		if err != nil {
			return wrapError(err)
		}
		// No active team: unknown, or already tombstoned.
		if tag.RowsAffected() == 0 {
			return nil
		}
		result := &domain.TeamDeactivation{}
		memberships := func(sql string, args ...any) error {
			rows, err := tx.Query(ctx, sql, args...)
			if err != nil {
				return wrapError(err)
			}
			removed, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.TeamMembership, error) {
				m := domain.TeamMembership{ProjectID: projectID, Status: domain.MembershipStatusRemoved}
				return m, row.Scan(&m.TeamID, &m.UserID)
			})
			if err != nil {
				return wrapError(err)
			}
			result.RemovedMemberships = append(result.RemovedMemberships, removed...)
			return nil
		}
		// Users before memberships: a user's delete locks the user's row
		// (LockUserForDelete) then their memberships (LockUserAccess), so
		// locking owned users here first keeps the two cascades from
		// deadlocking on Postgres.
		rows, err := tx.Query(ctx, deactivateTeamOwnedUsersStmt, userDeactivated, projectID, id)
		if err != nil {
			return wrapError(err)
		}
		if result.DeactivatedUserIDs, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return wrapError(err)
		}
		if err := memberships(deactivateTeamMembershipsStmt, membershipRemoved, projectID, id); err != nil {
			return err
		}
		if err := memberships(deactivateOwnedUsersMembershipsStmt, membershipRemoved, projectID, projectID, id); err != nil {
			return err
		}
		roles, err := tx.Query(ctx, revokeTeamRolesStmt, projectID, id)
		if err != nil {
			return wrapError(err)
		}
		if result.RevokedRoles, err = pgx.CollectRows(roles, scanAuthzAssignment); err != nil {
			return wrapError(err)
		}
		roles, err = tx.Query(ctx, revokeOwnedUsersTeamRolesStmt, projectID, id)
		if err != nil {
			return wrapError(err)
		}
		owned, err := pgx.CollectRows(roles, scanAuthzAssignment)
		if err != nil {
			return wrapError(err)
		}
		result.RevokedRoles = append(result.RevokedRoles, owned...)
		deactivation = result
		edges := newAuthzMembershipEdgeStatements(tx)
		return edges.DeleteAuthzMembershipEdgesForTeamDeactivate(ctx, projectID, id)
	})
	if err != nil {
		return nil, err
	}
	return deactivation, nil
}

func (ts teamStatements) scanTeam(row pgx.CollectableRow) (*domain.Team, error) {
	team := new(domain.Team)
	var status string
	if err := row.Scan(&team.ProjectID, &team.ID, &team.Name, &status, &team.CreatedAt, &team.UpdatedAt, &team.PersonalOwnerUserID, &team.DefaultResidency); err != nil {
		return nil, err
	}
	team.Status = domain.TeamStatus(status)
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
