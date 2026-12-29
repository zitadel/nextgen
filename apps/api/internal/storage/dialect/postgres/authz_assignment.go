package postgres

import (
	"context"
	"database/sql"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
)

const (
	createAuthzAssignmentStmt = `
INSERT INTO zitadel_nextgen.authz_assignments (
    id, project_id, catalog_id,
    principal_type, principal_id, object_type, relation,
    scope_kind, scope_team_id, scope_resource_id,
    grantor_type, grantor_id, delegation_id,
    expires_at, revoked_at
) VALUES (
    $1, $2, $3,
    $4, $5, $6, $7,
    $8, $9, $10,
    $11, $12, $13,
    $14, $15
) RETURNING created_at, updated_at`

	getAuthzAssignmentStmt = `
SELECT id, project_id, catalog_id,
       principal_type, principal_id, object_type, relation,
       scope_kind, scope_team_id, scope_resource_id,
       grantor_type, grantor_id, delegation_id,
       expires_at, revoked_at, created_at, updated_at
FROM zitadel_nextgen.authz_assignments
WHERE project_id = $1 AND id = $2`

	listManagedGrantsQuery = `
SELECT id, project_id, catalog_id,
       principal_type, principal_id, object_type, relation,
       scope_kind, scope_team_id, scope_resource_id,
       grantor_type, grantor_id, delegation_id,
       expires_at, revoked_at, created_at, updated_at
FROM zitadel_nextgen.authz_assignments`

	// Served by the principal index on authz_assignments.
	listActiveAuthzAssignmentsByPrincipalStmt = `
SELECT id, project_id, catalog_id,
       principal_type, principal_id, object_type, relation,
       scope_kind, scope_team_id, scope_resource_id,
       grantor_type, grantor_id, delegation_id,
       expires_at, revoked_at, created_at, updated_at
FROM zitadel_nextgen.authz_assignments
WHERE principal_type = $1 AND principal_id = $2
  AND revoked_at IS NULL
ORDER BY project_id, created_at, id`

	listAuthzAssignmentsOnOtherProjectsStmt = `
SELECT a.id, a.project_id, a.catalog_id,
       a.principal_type, a.principal_id, a.object_type, a.relation,
       a.scope_kind, a.scope_team_id, a.scope_resource_id,
       a.grantor_type, a.grantor_id, a.delegation_id,
       a.expires_at, a.revoked_at, a.created_at, a.updated_at
FROM zitadel_nextgen.users u
JOIN zitadel_nextgen.authz_assignments a ON a.principal_type = 'user' AND a.principal_id = u.id
WHERE u.project_id = $1 AND a.project_id <> $1 AND a.revoked_at IS NULL
UNION ALL
SELECT a.id, a.project_id, a.catalog_id,
       a.principal_type, a.principal_id, a.object_type, a.relation,
       a.scope_kind, a.scope_team_id, a.scope_resource_id,
       a.grantor_type, a.grantor_id, a.delegation_id,
       a.expires_at, a.revoked_at, a.created_at, a.updated_at
FROM zitadel_nextgen.teams t
JOIN zitadel_nextgen.authz_assignments a ON a.principal_type = 'team' AND a.principal_id = t.id
WHERE t.project_id = $1 AND a.project_id <> $1 AND a.revoked_at IS NULL
ORDER BY project_id, created_at, id`

	listActiveAuthzAssignmentsByRelationStmt = `
SELECT id, project_id, catalog_id,
       principal_type, principal_id, object_type, relation,
       scope_kind, scope_team_id, scope_resource_id,
       grantor_type, grantor_id, delegation_id,
       expires_at, revoked_at, created_at, updated_at
FROM zitadel_nextgen.authz_assignments
WHERE project_id = $1 AND object_type = $2 AND relation = $3
  AND revoked_at IS NULL
ORDER BY created_at, id`

	listAuthzAssignmentsStmt = `
SELECT id, project_id, catalog_id,
       principal_type, principal_id, object_type, relation,
       scope_kind, scope_team_id, scope_resource_id,
       grantor_type, grantor_id, delegation_id,
       expires_at, revoked_at, created_at, updated_at
FROM zitadel_nextgen.authz_assignments
WHERE project_id = $1 AND principal_type = $2 AND principal_id = $3
  AND ($4::bool OR revoked_at IS NULL)
ORDER BY created_at, id`

	revokeAuthzAssignmentStmt = `
UPDATE zitadel_nextgen.authz_assignments
SET revoked_at = now(), updated_at = now()
WHERE project_id = $1 AND id = $2 AND revoked_at IS NULL
RETURNING revoked_at, updated_at`

	revokeAuthzAssignmentsByPrincipalStmt = `
UPDATE zitadel_nextgen.authz_assignments
SET revoked_at = now(), updated_at = now()
WHERE principal_type = $1 AND principal_id = $2 AND revoked_at IS NULL
RETURNING id, project_id, catalog_id,
          principal_type, principal_id, object_type, relation,
          scope_kind, scope_team_id, scope_resource_id,
          grantor_type, grantor_id, delegation_id,
          expires_at, revoked_at, created_at, updated_at`

	// Literal 'project'/'team' so the planner can serve this from the partial
	// index authz_assignments_one_owning_team; the relation names match
	// domain.NewClaimTeamAssignment and the seeded system catalog.
	getActiveOwningTeamGrantStmt = `
SELECT id, project_id, catalog_id,
       principal_type, principal_id, object_type, relation,
       scope_kind, scope_team_id, scope_resource_id,
       grantor_type, grantor_id, delegation_id,
       expires_at, revoked_at, created_at, updated_at
FROM zitadel_nextgen.authz_assignments
WHERE project_id = $1 AND object_type = 'project' AND relation = 'team'
  AND revoked_at IS NULL
ORDER BY created_at, id
LIMIT 1`

	hasActiveOwningTeamGrantStmt = `
SELECT EXISTS (
    SELECT 1 FROM zitadel_nextgen.authz_assignments
    WHERE principal_type = 'team' AND principal_id = $1
      AND object_type = 'project' AND relation = 'team'
      AND revoked_at IS NULL
)`
)

type authzAssignmentStatements struct{ statement }

func newAuthzAssignmentStatements(client queryExecutor) authzAssignmentStatements {
	return authzAssignmentStatements{
		client: client,
	}
}

// CreateAuthzAssignment implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) CreateAuthzAssignment(ctx context.Context, a *domain.AuthzAssignment) error {
	if err := authz.ValidateAssignment(a); err != nil {
		return err
	}
	if err := ensureManagedID(&a.ID, domain.PrefixAuthzAssignment); err != nil {
		return err
	}
	return wrapError(s.client.QueryRow(ctx, createAuthzAssignmentStmt,
		a.ID, a.ProjectID, a.CatalogID,
		a.PrincipalType.String(), a.PrincipalID, a.ObjectType, a.Relation,
		a.ScopeKind.String(), a.ScopeTeamID, a.ScopeResourceID,
		a.GrantorType, a.GrantorID, a.DelegationID,
		a.ExpiresAt, a.RevokedAt,
	).Scan(&a.CreatedAt, &a.UpdatedAt))
}

// GetAuthzAssignment implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) GetAuthzAssignment(ctx context.Context, projectID, id string) (*domain.AuthzAssignment, error) {
	rows, err := s.client.Query(ctx, getAuthzAssignmentStmt, projectID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	assignment, err := pgx.CollectExactlyOneRow(rows, scanAuthzAssignment)
	if err != nil {
		return nil, wrapError(err)
	}
	return assignment, nil
}

// ListAuthzAssignments implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) ListAuthzAssignments(ctx context.Context, projectID string, principalType domain.AuthzPrincipalType, principalID string, includeRevoked bool) ([]*domain.AuthzAssignment, error) {
	rows, err := s.client.Query(ctx, listAuthzAssignmentsStmt, projectID, principalType.String(), principalID, includeRevoked)
	if err != nil {
		return nil, wrapError(err)
	}
	assignments, err := pgx.CollectRows(rows, scanAuthzAssignment)
	if err != nil {
		return nil, wrapError(err)
	}
	return assignments, nil
}

// ListActiveAuthzAssignmentsByRelation implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) ListActiveAuthzAssignmentsByRelation(ctx context.Context, projectID, objectType, relation string) ([]*domain.AuthzAssignment, error) {
	rows, err := s.client.Query(ctx, listActiveAuthzAssignmentsByRelationStmt, projectID, objectType, relation)
	if err != nil {
		return nil, wrapError(err)
	}
	assignments, err := pgx.CollectRows(rows, scanAuthzAssignment)
	if err != nil {
		return nil, wrapError(err)
	}
	return assignments, nil
}

// ListActiveAuthzAssignmentsByPrincipal implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) ListActiveAuthzAssignmentsByPrincipal(ctx context.Context, principalType domain.AuthzPrincipalType, principalID string) ([]*domain.AuthzAssignment, error) {
	rows, err := s.client.Query(ctx, listActiveAuthzAssignmentsByPrincipalStmt, principalType.String(), principalID)
	if err != nil {
		return nil, wrapError(err)
	}
	assignments, err := pgx.CollectRows(rows, scanAuthzAssignment)
	if err != nil {
		return nil, wrapError(err)
	}
	return assignments, nil
}

// ListAuthzAssignmentsOnOtherProjects implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) ListAuthzAssignmentsOnOtherProjects(ctx context.Context, projectID string) ([]*domain.AuthzAssignment, error) {
	rows, err := s.client.Query(ctx, listAuthzAssignmentsOnOtherProjectsStmt, projectID)
	if err != nil {
		return nil, wrapError(err)
	}
	assignments, err := pgx.CollectRows(rows, scanAuthzAssignment)
	if err != nil {
		return nil, wrapError(err)
	}
	return assignments, nil
}

// ListManagedGrants implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) ListManagedGrants(ctx context.Context, projectID string, filter *database.ListOptions[domain.AuthzAssignmentField]) (*database.ListResult[*domain.AuthzAssignment], error) {
	filter, err := authz.ScopeManagedGrantList(projectID, filter)
	if err != nil {
		return nil, wrapError(err)
	}
	assignments, nextCursor, err := pagination.Page(filter.Pagination, authz.AuthzAssignmentSchema, func(limit uint32) ([]*domain.AuthzAssignment, error) {
		filter := filter.WithLimit(limit)
		var compiler statementCompiler
		if err := compileList(ctx, &compiler, listManagedGrantsQuery, filter, authz.AuthzAssignmentSchema, "", "", authz.ManagedGrantListConjunct); err != nil {
			return nil, err
		}
		rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		assignments, err := pgx.CollectRows(rows, scanAuthzAssignment)
		if err != nil {
			return nil, wrapError(err)
		}
		return assignments, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.AuthzAssignment]{
		Items:      assignments,
		NextCursor: nextCursor,
	}, nil
}

func (s authzAssignmentStatements) RevokeAuthzAssignment(ctx context.Context, projectID, id string) error {
	var revokedAt, updatedAt time.Time
	return wrapError(s.client.QueryRow(ctx, revokeAuthzAssignmentStmt, projectID, id).Scan(&revokedAt, &updatedAt))
}

// RevokeAuthzAssignmentsByPrincipal implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) RevokeAuthzAssignmentsByPrincipal(ctx context.Context, principalType domain.AuthzPrincipalType, principalID string) ([]*domain.AuthzAssignment, error) {
	rows, err := s.client.Query(ctx, revokeAuthzAssignmentsByPrincipalStmt, principalType.String(), principalID)
	if err != nil {
		return nil, wrapError(err)
	}
	assignments, err := pgx.CollectRows(rows, scanAuthzAssignment)
	if err != nil {
		return nil, wrapError(err)
	}
	return assignments, nil
}

// GetActiveOwningTeamGrant implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) GetActiveOwningTeamGrant(ctx context.Context, projectID string) (*domain.AuthzAssignment, error) {
	rows, err := s.client.Query(ctx, getActiveOwningTeamGrantStmt, projectID)
	if err != nil {
		return nil, wrapError(err)
	}
	assignment, err := pgx.CollectExactlyOneRow(rows, scanAuthzAssignment)
	if err != nil {
		return nil, wrapError(err)
	}
	return assignment, nil
}

const deleteAuthzAssignmentsOfProjectStmt = `DELETE FROM zitadel_nextgen.authz_assignments WHERE project_id = $1`

// DeleteAuthzAssignmentsOfProject implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) DeleteAuthzAssignmentsOfProject(ctx context.Context, projectID string) error {
	_, err := s.client.Exec(ctx, deleteAuthzAssignmentsOfProjectStmt, projectID)
	return wrapError(err)
}

// HasActiveOwningTeamGrant implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) HasActiveOwningTeamGrant(ctx context.Context, teamID string) (bool, error) {
	var owns bool
	if err := s.client.QueryRow(ctx, hasActiveOwningTeamGrantStmt, teamID).Scan(&owns); err != nil {
		return false, wrapError(err)
	}
	return owns, nil
}

// ListAuthorizedProjects implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) ListAuthorizedProjects(ctx context.Context, homeProjectID, userID string, opts *database.ListOptions[domain.ProjectField]) (*database.ListResult[*domain.Project], error) {
	projects, nextCursor, err := pagination.Page(opts.Pagination, projectSchema, func(limit uint32) ([]*domain.Project, error) {
		opts := opts.WithLimit(limit)
		var compiler statementCompiler
		compiler.WriteString(projectQuery)
		compiler.WriteString(" WHERE " + projectNotDeleted + " AND id IN (")
		authz.WriteAuthorizedProjectIDs(&compiler, postgresAuthzEnv(), homeProjectID, userID)
		compiler.WriteString(")")
		if err := compileWhereRest(&compiler, opts, projectSchema); err != nil {
			return nil, err
		}

		rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		projects, err := pgx.CollectRows(rows, newProjectStatements(s.client).scanProject)
		if err != nil {
			return nil, wrapError(err)
		}
		return projects, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.Project]{
		Items:      projects,
		NextCursor: nextCursor,
	}, nil
}

func scanAuthzAssignment(row pgx.CollectableRow) (*domain.AuthzAssignment, error) {
	a := new(domain.AuthzAssignment)
	if err := row.Scan(
		&a.ID, &a.ProjectID, &a.CatalogID,
		&a.PrincipalType, &a.PrincipalID, &a.ObjectType, &a.Relation,
		&a.ScopeKind, &a.ScopeTeamID, &a.ScopeResourceID,
		&a.GrantorType, &a.GrantorID, &a.DelegationID,
		&a.ExpiresAt, &a.RevokedAt, &a.CreatedAt, &a.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return a, nil
}

var _ service.AuthzAssignmentStatements = (*authzAssignmentStatements)(nil)

// ListProjectMembers implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) ListProjectMembers(ctx context.Context, projectID, minRelation string, page database.Page[domain.ProjectMemberField]) (*database.ListResult[*domain.ProjectMemberRecord], error) {
	afterUserID, err := authz.ProjectMembersCursorUserID(page)
	if err != nil {
		return nil, err
	}
	relations := domain.ProjectRolesAtLeast(minRelation)
	members, next, err := pagination.Page(page, authz.ProjectMemberSchema, func(limit uint32) ([]*domain.ProjectMemberRecord, error) {
		var c statementCompiler
		authz.WriteProjectMemberSources(&c, postgresAuthzEnv(), projectID, relations, afterUserID, page.OrderBy.Direction == database.OrderDesc, limit)
		rows, err := s.client.Query(ctx, c.String(), c.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		sources, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (authz.ProjectMemberSourceRow, error) {
			var (
				source   authz.ProjectMemberSourceRow
				teamName sql.NullString
			)
			err := row.Scan(&source.UserID, &source.HomeProjectID, &source.SourceRank, &source.RoleAssignmentID, &source.TeamID, &source.Relation, &teamName)
			source.TeamName = teamName.String
			return source, err
		})
		if err != nil {
			return nil, wrapError(err)
		}
		return authz.GroupProjectMemberSourcesByUser(sources), nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.ProjectMemberRecord]{Items: members, NextCursor: next}, nil
}

// ListProjectsOwnedThroughMember implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) ListProjectsOwnedThroughMember(ctx context.Context, userID, teamID string) ([]string, error) {
	return s.listOwnerProjects(ctx, userID, teamID, false)
}

// ListProjectsLosingLastOwner implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) ListProjectsLosingLastOwner(ctx context.Context, userID, teamID string) ([]string, error) {
	return s.listOwnerProjects(ctx, userID, teamID, true)
}

func (s authzAssignmentStatements) listOwnerProjects(ctx context.Context, userID, teamID string, losing bool) ([]string, error) {
	var c statementCompiler
	if losing {
		authz.WriteProjectsLosingLastOwner(&c, postgresAuthzEnv(), userID, teamID)
	} else {
		authz.WriteProjectsOwnedThroughMember(&c, postgresAuthzEnv(), userID, teamID)
	}
	rows, err := s.client.Query(ctx, c.String(), c.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	ids, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (string, error) {
		var id string
		err := row.Scan(&id)
		return id, err
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return ids, nil
}
