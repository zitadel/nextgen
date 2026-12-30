package sqlite

import (
	"context"
	"database/sql"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
)

const (
	createAuthzAssignmentStmt = `
INSERT INTO authz_assignments (
    id, project_id, catalog_id,
    principal_type, principal_id, object_type, relation,
    scope_kind, scope_team_id, scope_resource_id,
    grantor_type, grantor_id, delegation_id,
    expires_at, revoked_at, created_at, updated_at
) VALUES (
    ?, ?, ?,
    ?, ?, ?, ?,
    ?, ?, ?,
    ?, ?, ?,
    ?, ?, ?, ?
) RETURNING created_at, updated_at`

	getAuthzAssignmentStmt = `
SELECT id, project_id, catalog_id,
       principal_type, principal_id, object_type, relation,
       scope_kind, scope_team_id, scope_resource_id,
       grantor_type, grantor_id, delegation_id,
       expires_at, revoked_at, created_at, updated_at
FROM authz_assignments
WHERE project_id = ? AND id = ?`

	listManagedGrantsQuery = `
SELECT id, project_id, catalog_id,
       principal_type, principal_id, object_type, relation,
       scope_kind, scope_team_id, scope_resource_id,
       grantor_type, grantor_id, delegation_id,
       expires_at, revoked_at, created_at, updated_at
FROM authz_assignments`

	// Served by the principal index on authz_assignments.
	listActiveAuthzAssignmentsByPrincipalStmt = `
SELECT id, project_id, catalog_id,
       principal_type, principal_id, object_type, relation,
       scope_kind, scope_team_id, scope_resource_id,
       grantor_type, grantor_id, delegation_id,
       expires_at, revoked_at, created_at, updated_at
FROM authz_assignments
WHERE principal_type = ? AND principal_id = ?
  AND revoked_at IS NULL
ORDER BY project_id, created_at, id`

	listAuthzAssignmentsOnOtherProjectsStmt = `
SELECT a.id AS id, a.project_id AS project_id, a.catalog_id,
       a.principal_type, a.principal_id, a.object_type, a.relation,
       a.scope_kind, a.scope_team_id, a.scope_resource_id,
       a.grantor_type, a.grantor_id, a.delegation_id,
       a.expires_at, a.revoked_at, a.created_at AS created_at, a.updated_at
FROM users u
JOIN authz_assignments a ON a.principal_type = 'user' AND a.principal_id = u.id
WHERE u.project_id = ?1 AND a.project_id <> ?1 AND a.revoked_at IS NULL
UNION ALL
SELECT a.id, a.project_id, a.catalog_id,
       a.principal_type, a.principal_id, a.object_type, a.relation,
       a.scope_kind, a.scope_team_id, a.scope_resource_id,
       a.grantor_type, a.grantor_id, a.delegation_id,
       a.expires_at, a.revoked_at, a.created_at, a.updated_at
FROM teams t
JOIN authz_assignments a ON a.principal_type = 'team' AND a.principal_id = t.id
WHERE t.project_id = ?1 AND a.project_id <> ?1 AND a.revoked_at IS NULL
ORDER BY project_id, created_at, id`

	listActiveAuthzAssignmentsByRelationStmt = `
SELECT id, project_id, catalog_id,
       principal_type, principal_id, object_type, relation,
       scope_kind, scope_team_id, scope_resource_id,
       grantor_type, grantor_id, delegation_id,
       expires_at, revoked_at, created_at, updated_at
FROM authz_assignments
WHERE project_id = ? AND object_type = ? AND relation = ?
  AND revoked_at IS NULL
ORDER BY created_at, id`

	listAuthzAssignmentsStmt = `
SELECT id, project_id, catalog_id,
       principal_type, principal_id, object_type, relation,
       scope_kind, scope_team_id, scope_resource_id,
       grantor_type, grantor_id, delegation_id,
       expires_at, revoked_at, created_at, updated_at
FROM authz_assignments
WHERE project_id = ? AND principal_type = ? AND principal_id = ?
  AND (? OR revoked_at IS NULL)
ORDER BY created_at, id`

	revokeAuthzAssignmentStmt = `
UPDATE authz_assignments
SET revoked_at = ?, updated_at = ?
WHERE project_id = ? AND id = ? AND revoked_at IS NULL
RETURNING revoked_at, updated_at`

	revokeAuthzAssignmentsByPrincipalStmt = `
UPDATE authz_assignments
SET revoked_at = ?, updated_at = ?
WHERE principal_type = ? AND principal_id = ? AND revoked_at IS NULL
RETURNING id, project_id, catalog_id,
          principal_type, principal_id, object_type, relation,
          scope_kind, scope_team_id, scope_resource_id,
          grantor_type, grantor_id, delegation_id,
          expires_at, revoked_at, created_at, updated_at`

	getActiveOwningTeamGrantStmt = `
SELECT id, project_id, catalog_id,
       principal_type, principal_id, object_type, relation,
       scope_kind, scope_team_id, scope_resource_id,
       grantor_type, grantor_id, delegation_id,
       expires_at, revoked_at, created_at, updated_at
FROM authz_assignments
WHERE project_id = ? AND object_type = 'project' AND relation = 'team'
  AND revoked_at IS NULL
ORDER BY created_at, id
LIMIT 1`

	hasActiveOwningTeamGrantStmt = `
SELECT EXISTS (
    SELECT 1 FROM authz_assignments
    WHERE principal_type = 'team' AND principal_id = ?
      AND object_type = 'project' AND relation = 'team'
      AND revoked_at IS NULL
)`
)

type authzAssignmentStatements struct{ statement }

func newAuthzAssignmentStatements(client queryExecutor) authzAssignmentStatements {
	return authzAssignmentStatements{client: client}
}

// CreateAuthzAssignment implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) CreateAuthzAssignment(ctx context.Context, a *domain.AuthzAssignment) error {
	if err := authz.ValidateAssignment(a); err != nil {
		return err
	}
	if err := ensureManagedID(&a.ID, domain.PrefixAuthzAssignment); err != nil {
		return err
	}
	now := nowUnixNano()
	var createdNano, updatedNano int64
	err := s.client.QueryRow(ctx, createAuthzAssignmentStmt,
		a.ID, a.ProjectID, a.CatalogID,
		a.PrincipalType.String(), a.PrincipalID, a.ObjectType, a.Relation,
		a.ScopeKind.String(), a.ScopeTeamID, a.ScopeResourceID,
		a.GrantorType, a.GrantorID, a.DelegationID,
		nullUnixNano(a.ExpiresAt), nullUnixNano(a.RevokedAt), now, now,
	).Scan(&createdNano, &updatedNano)
	if err != nil {
		return wrapError(err)
	}
	a.CreatedAt = timeFromUnixNano(createdNano)
	a.UpdatedAt = timeFromUnixNano(updatedNano)
	return nil
}

// GetAuthzAssignment implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) GetAuthzAssignment(ctx context.Context, projectID, id string) (*domain.AuthzAssignment, error) {
	rows, err := s.client.Query(ctx, getAuthzAssignmentStmt, projectID, id)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	assignment, err := collectExactlyOneRow(rows, scanAuthzAssignment)
	if err != nil {
		return nil, wrapError(err)
	}
	return assignment, nil
}

// ListAuthzAssignments implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) ListAuthzAssignments(ctx context.Context, projectID string, principalType domain.AuthzPrincipalType, principalID string, includeRevoked bool) ([]*domain.AuthzAssignment, error) {
	include := 0
	if includeRevoked {
		include = 1
	}
	rows, err := s.client.Query(ctx, listAuthzAssignmentsStmt, projectID, principalType.String(), principalID, include)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	assignments, err := collectRows(rows, scanAuthzAssignment)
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
	defer rows.Close()
	assignments, err := collectRows(rows, scanAuthzAssignment)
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
	defer rows.Close()
	assignments, err := collectRows(rows, scanAuthzAssignment)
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
	defer rows.Close()
	assignments, err := collectRows(rows, scanAuthzAssignment)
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
		defer rows.Close()
		assignments, err := collectRows(rows, scanAuthzAssignment)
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
	now := nowUnixNano()
	var revokedNano, updatedNano int64
	err := s.client.QueryRow(ctx, revokeAuthzAssignmentStmt, now, now, projectID, id).Scan(&revokedNano, &updatedNano)
	if err != nil {
		if err == sql.ErrNoRows {
			return database.NewNoRowFoundError(nil)
		}
		return wrapError(err)
	}
	return nil
}

// RevokeAuthzAssignmentsByPrincipal implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) RevokeAuthzAssignmentsByPrincipal(ctx context.Context, principalType domain.AuthzPrincipalType, principalID string) ([]*domain.AuthzAssignment, error) {
	now := nowUnixNano()
	rows, err := s.client.Query(ctx, revokeAuthzAssignmentsByPrincipalStmt, now, now, principalType.String(), principalID)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	assignments, err := collectRows(rows, scanAuthzAssignment)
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
	defer rows.Close()
	assignment, err := collectExactlyOneRow(rows, scanAuthzAssignment)
	if err != nil {
		return nil, wrapError(err)
	}
	return assignment, nil
}

const deleteAuthzAssignmentsOfProjectStmt = `DELETE FROM authz_assignments WHERE project_id = ?`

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
		authz.WriteAuthorizedProjectIDs(&compiler, sqliteAuthzEnv(), homeProjectID, userID)
		compiler.WriteString(")")
		if err := compileWhereRest(&compiler, opts, projectSchema); err != nil {
			return nil, err
		}

		rows, err := s.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		defer rows.Close()
		projects, err := collectRows(rows, scanProject)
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

func scanAuthzAssignment(rows *sql.Rows) (*domain.AuthzAssignment, error) {
	a := new(domain.AuthzAssignment)
	var (
		expiresNano, revokedNano sql.NullInt64
		createdNano, updatedNano int64
	)
	if err := rows.Scan(
		&a.ID, &a.ProjectID, &a.CatalogID,
		&a.PrincipalType, &a.PrincipalID, &a.ObjectType, &a.Relation,
		&a.ScopeKind, &a.ScopeTeamID, &a.ScopeResourceID,
		&a.GrantorType, &a.GrantorID, &a.DelegationID,
		&expiresNano, &revokedNano, &createdNano, &updatedNano,
	); err != nil {
		return nil, err
	}
	if expiresNano.Valid {
		t := timeFromUnixNano(expiresNano.Int64)
		a.ExpiresAt = &t
	}
	if revokedNano.Valid {
		t := timeFromUnixNano(revokedNano.Int64)
		a.RevokedAt = &t
	}
	a.CreatedAt = timeFromUnixNano(createdNano)
	a.UpdatedAt = timeFromUnixNano(updatedNano)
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
		authz.WriteProjectMemberSources(&c, sqliteAuthzEnv(), projectID, relations, afterUserID, page.OrderBy.Direction == database.OrderDesc, limit)
		rows, err := s.client.Query(ctx, c.String(), c.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		defer rows.Close()
		sources, err := collectRows(rows, func(rows *sql.Rows) (authz.ProjectMemberSourceRow, error) {
			var (
				source   authz.ProjectMemberSourceRow
				teamName sql.NullString
			)
			err := rows.Scan(&source.UserID, &source.HomeProjectID, &source.SourceRank, &source.RoleAssignmentID, &source.TeamID, &source.Relation, &teamName)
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
		authz.WriteProjectsLosingLastOwner(&c, sqliteAuthzEnv(), userID, teamID)
	} else {
		authz.WriteProjectsOwnedThroughMember(&c, sqliteAuthzEnv(), userID, teamID)
	}
	rows, err := s.client.Query(ctx, c.String(), c.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, wrapError(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, wrapError(err)
	}
	return ids, nil
}
