package spanner

import (
	"context"
	"strings"
	"time"

	"cloud.google.com/go/spanner"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
)

const (
	authzAssignmentsTable = "authz_assignments"

	createAuthzAssignmentStmt = `
INSERT INTO authz_assignments (
    id, project_id, catalog_id,
    principal_type, principal_id, object_type, relation,
    scope_kind, scope_team_id, scope_resource_id,
    grantor_type, grantor_id, delegation_id,
    expires_at, revoked_at, active_unique_key, owning_team_key
) VALUES (
    @p1, @p2, @p3,
    @p4, @p5, @p6, @p7,
    @p8, @p9, @p10,
    @p11, @p12, @p13,
    @p14, @p15, @p16, @p17
) THEN RETURN created_at, updated_at`

	// Served by the principal index on authz_assignments.
	listActiveAuthzAssignmentsByPrincipalStmt = `
SELECT id, project_id, catalog_id,
       principal_type, principal_id, object_type, relation,
       scope_kind, scope_team_id, scope_resource_id,
       grantor_type, grantor_id, delegation_id,
       expires_at, revoked_at, created_at, updated_at
FROM authz_assignments
WHERE principal_type = @p1 AND principal_id = @p2
  AND revoked_at IS NULL
ORDER BY project_id, created_at, id`

	listActiveAuthzAssignmentsByRelationStmt = `
SELECT id, project_id, catalog_id,
       principal_type, principal_id, object_type, relation,
       scope_kind, scope_team_id, scope_resource_id,
       grantor_type, grantor_id, delegation_id,
       expires_at, revoked_at, created_at, updated_at
FROM authz_assignments
WHERE project_id = @p1 AND object_type = @p2 AND relation = @p3
  AND revoked_at IS NULL
ORDER BY created_at, id`

	listAuthzAssignmentsStmt = `
SELECT id, project_id, catalog_id,
       principal_type, principal_id, object_type, relation,
       scope_kind, scope_team_id, scope_resource_id,
       grantor_type, grantor_id, delegation_id,
       expires_at, revoked_at, created_at, updated_at
FROM authz_assignments
WHERE project_id = @p1 AND principal_type = @p2 AND principal_id = @p3
  AND (@p4 = TRUE OR revoked_at IS NULL)
ORDER BY created_at, id`

	listManagedGrantsQuery = `
SELECT id, project_id, catalog_id,
       principal_type, principal_id, object_type, relation,
       scope_kind, scope_team_id, scope_resource_id,
       grantor_type, grantor_id, delegation_id,
       expires_at, revoked_at, created_at, updated_at
FROM authz_assignments`

	revokeAuthzAssignmentStmt = `
UPDATE authz_assignments
SET revoked_at = CURRENT_TIMESTAMP(), updated_at = CURRENT_TIMESTAMP(),
    active_unique_key = NULL, owning_team_key = NULL
WHERE project_id = @p1 AND id = @p2 AND revoked_at IS NULL
THEN RETURN revoked_at, updated_at`

	revokeAuthzAssignmentsByPrincipalStmt = `
UPDATE authz_assignments
SET revoked_at = CURRENT_TIMESTAMP(), updated_at = CURRENT_TIMESTAMP(),
    active_unique_key = NULL, owning_team_key = NULL
WHERE principal_type = @p1 AND principal_id = @p2 AND revoked_at IS NULL
THEN RETURN id, project_id, catalog_id,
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
WHERE project_id = @p1 AND object_type = 'project' AND relation = 'team'
  AND revoked_at IS NULL
ORDER BY created_at, id
LIMIT 1`

	hasActiveOwningTeamGrantStmt = `
SELECT EXISTS (
    SELECT 1 FROM authz_assignments
    WHERE principal_type = 'team' AND principal_id = @p1
      AND object_type = 'project' AND relation = 'team'
      AND revoked_at IS NULL
)`
)

var authzAssignmentColumns = []string{
	"id", "project_id", "catalog_id",
	"principal_type", "principal_id", "object_type", "relation",
	"scope_kind", "scope_team_id", "scope_resource_id",
	"grantor_type", "grantor_id", "delegation_id",
	"expires_at", "revoked_at", "created_at", "updated_at",
}

type authzAssignmentStatements struct{ statement }

func newAuthzAssignmentStatements(db queryExecutor) authzAssignmentStatements {
	return authzAssignmentStatements{
		statement: statement{
			db: db,
		},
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
	if canBuffer(ctx, s.db) {
		now, err := bufferInsert(ctx, s.db, authzAssignmentsTable, []string{
			"id", "project_id", "catalog_id",
			"principal_type", "principal_id", "object_type", "relation",
			"scope_kind", "scope_team_id", "scope_resource_id",
			"grantor_type", "grantor_id", "delegation_id",
			"expires_at", "revoked_at", "active_unique_key", "owning_team_key",
		}, []any{
			a.ID, a.ProjectID, a.CatalogID,
			a.PrincipalType.String(), a.PrincipalID, a.ObjectType, a.Relation,
			a.ScopeKind.String(), spannerNullString(a.ScopeTeamID), spannerNullString(a.ScopeResourceID),
			spannerNullString(a.GrantorType), spannerNullString(a.GrantorID), spannerNullString(a.DelegationID),
			spannerNullTime(a.ExpiresAt), spannerNullTime(a.RevokedAt), spannerNullString(activeUniqueKey(a)),
			spannerNullString(owningTeamKey(a)),
		}, true)
		if err != nil {
			return err
		}
		a.CreatedAt, a.UpdatedAt = now, now
		return nil
	}
	stmt := buildStatement(createAuthzAssignmentStmt,
		a.ID, a.ProjectID, a.CatalogID,
		a.PrincipalType.String(), a.PrincipalID, a.ObjectType, a.Relation,
		a.ScopeKind.String(), spannerNullString(a.ScopeTeamID), spannerNullString(a.ScopeResourceID),
		spannerNullString(a.GrantorType), spannerNullString(a.GrantorID), spannerNullString(a.DelegationID),
		spannerNullTime(a.ExpiresAt), spannerNullTime(a.RevokedAt), spannerNullString(activeUniqueKey(a)),
		spannerNullString(owningTeamKey(a)),
	).statement()
	return s.db.Write(ctx, stmt, func(iter *spanner.RowIterator) error {
		_, err := collectOneRow(iter, func(row *spanner.Row) (struct{}, error) {
			return struct{}{}, row.Columns(&a.CreatedAt, &a.UpdatedAt)
		})
		return err
	})
}

// GetAuthzAssignment implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) GetAuthzAssignment(ctx context.Context, projectID, id string) (*domain.AuthzAssignment, error) {
	row, err := s.db.ReadRow(ctx, authzAssignmentsTable, spanner.Key{projectID, id}, authzAssignmentColumns)
	if err != nil {
		return nil, err
	}
	return scanAuthzAssignment(row)
}

// ListAuthzAssignments implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) ListAuthzAssignments(ctx context.Context, projectID string, principalType domain.AuthzPrincipalType, principalID string, includeRevoked bool) ([]*domain.AuthzAssignment, error) {
	var assignments []*domain.AuthzAssignment
	err := s.db.Query(ctx, buildStatement(listAuthzAssignmentsStmt, projectID, principalType.String(), principalID, includeRevoked).statement(), func(iter *spanner.RowIterator) error {
		var qErr error
		assignments, qErr = collectRows(iter, scanAuthzAssignment)
		return qErr
	})
	return assignments, err
}

// ListActiveAuthzAssignmentsByRelation implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) ListActiveAuthzAssignmentsByRelation(ctx context.Context, projectID, objectType, relation string) ([]*domain.AuthzAssignment, error) {
	var assignments []*domain.AuthzAssignment
	err := s.db.Query(ctx, buildStatement(listActiveAuthzAssignmentsByRelationStmt, projectID, objectType, relation).statement(), func(iter *spanner.RowIterator) error {
		var qErr error
		assignments, qErr = collectRows(iter, scanAuthzAssignment)
		return qErr
	})
	return assignments, err
}

// ListActiveAuthzAssignmentsByPrincipal implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) ListActiveAuthzAssignmentsByPrincipal(ctx context.Context, principalType domain.AuthzPrincipalType, principalID string) ([]*domain.AuthzAssignment, error) {
	var assignments []*domain.AuthzAssignment
	err := s.db.Query(ctx, buildStatement(listActiveAuthzAssignmentsByPrincipalStmt, principalType.String(), principalID).statement(), func(iter *spanner.RowIterator) error {
		var qErr error
		assignments, qErr = collectRows(iter, scanAuthzAssignment)
		return qErr
	})
	return assignments, err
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
		var assignments []*domain.AuthzAssignment
		err := s.db.Query(ctx, compiler.statement(), func(iter *spanner.RowIterator) error {
			var qErr error
			assignments, qErr = collectRows(iter, scanAuthzAssignment)
			return qErr
		})
		return assignments, err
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
	stmt := buildStatement(revokeAuthzAssignmentStmt, projectID, id).statement()
	return s.db.Write(ctx, stmt, func(iter *spanner.RowIterator) error {
		_, err := collectOneRow(iter, func(row *spanner.Row) (struct{}, error) {
			var revokedAt, updatedAt time.Time
			return struct{}{}, row.Columns(&revokedAt, &updatedAt)
		})
		return err
	})
}

// RevokeAuthzAssignmentsByPrincipal implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) RevokeAuthzAssignmentsByPrincipal(ctx context.Context, principalType domain.AuthzPrincipalType, principalID string) ([]*domain.AuthzAssignment, error) {
	var assignments []*domain.AuthzAssignment
	stmt := buildStatement(revokeAuthzAssignmentsByPrincipalStmt, principalType.String(), principalID).statement()
	err := s.db.Write(ctx, stmt, func(iter *spanner.RowIterator) error {
		var qErr error
		assignments, qErr = collectRows(iter, scanAuthzAssignment)
		return qErr
	})
	return assignments, err
}

func scanAuthzAssignment(row *spanner.Row) (*domain.AuthzAssignment, error) {
	a := new(domain.AuthzAssignment)
	if err := row.Columns(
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

// GetActiveOwningTeamGrant implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) GetActiveOwningTeamGrant(ctx context.Context, projectID string) (*domain.AuthzAssignment, error) {
	var assignment *domain.AuthzAssignment
	err := s.db.Query(ctx, buildStatement(getActiveOwningTeamGrantStmt, projectID).statement(), func(iter *spanner.RowIterator) error {
		found, qErr := collectOneRow(iter, scanAuthzAssignment)
		if qErr != nil {
			return qErr
		}
		assignment = found
		return nil
	})
	if err != nil {
		return nil, err
	}
	return assignment, nil
}

// HasActiveOwningTeamGrant implements [service.AuthzAssignmentStatements].
func (s authzAssignmentStatements) HasActiveOwningTeamGrant(ctx context.Context, teamID string) (bool, error) {
	var owns bool
	err := s.db.Query(ctx, buildStatement(hasActiveOwningTeamGrantStmt, teamID).statement(),
		func(iter *spanner.RowIterator) error {
			var qErr error
			owns, qErr = collectOneRow(iter, func(row *spanner.Row) (bool, error) {
				var found bool
				return found, row.Columns(&found)
			})
			return qErr
		})
	if err != nil {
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
		compiler.WriteString(" WHERE id IN (")
		authz.WriteAuthorizedProjectIDs(&compiler, spannerAuthzEnv(), homeProjectID, userID)
		compiler.WriteString(")")
		if err := compileWhereRest(&compiler, opts, projectSchema); err != nil {
			return nil, err
		}

		scan := newProjectStatements(s.db).scanProject
		var projects []*domain.Project
		if err := s.db.Query(ctx, compiler.statement(), func(iter *spanner.RowIterator) error {
			var qErr error
			projects, qErr = collectRows(iter, scan)
			return qErr
		}); err != nil {
			return nil, err
		}
		return projects, nil
	})
	if err != nil {
		return nil, err
	}
	if err := newProjectStatements(s.db).hydrateOrigins(ctx, projects...); err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.Project]{
		Items:      projects,
		NextCursor: nextCursor,
	}, nil
}

// activeUniqueKey is Spanner's stand-in for Postgres's partial unique index on
// active (non-revoked, non-delegated) assignments. Returns nil when the row must
// not participate in uniqueness.
func activeUniqueKey(a *domain.AuthzAssignment) *string {
	if a.RevokedAt != nil || a.DelegationID != nil {
		return nil
	}
	scopeTeam := ""
	if a.ScopeTeamID != nil {
		scopeTeam = *a.ScopeTeamID
	}
	scopeResource := ""
	if a.ScopeResourceID != nil {
		scopeResource = *a.ScopeResourceID
	}
	key := strings.Join([]string{
		a.ProjectID, a.CatalogID, a.PrincipalType.String(), a.PrincipalID,
		a.ObjectType, a.Relation, a.ScopeKind.String(), scopeTeam, scopeResource,
	}, "\x1f")
	return &key
}

// owningTeamKey is Spanner's stand-in for Postgres's partial unique index
// authz_assignments_one_owning_team (ADR 054 §2: at most one active
// owning-team grant per project). project_id while the grant is an active
// project/team row, NULL otherwise.
func owningTeamKey(a *domain.AuthzAssignment) *string {
	if a.RevokedAt != nil || a.ObjectType != "project" || a.Relation != "team" {
		return nil
	}
	key := a.ProjectID
	return &key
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
		authz.WriteProjectMemberSources(&c, spannerAuthzEnv(), projectID, relations, afterUserID, page.OrderBy.Direction == database.OrderDesc, limit)
		var sources []authz.ProjectMemberSourceRow
		err := s.db.Query(ctx, c.statement(), func(iter *spanner.RowIterator) error {
			var qErr error
			sources, qErr = collectRows(iter, func(row *spanner.Row) (authz.ProjectMemberSourceRow, error) {
				var (
					source   authz.ProjectMemberSourceRow
					teamName spanner.NullString
				)
				err := row.Columns(&source.UserID, &source.HomeProjectID, &source.SourceRank, &source.GrantID, &source.TeamID, &source.Relation, &teamName)
				source.TeamName = teamName.StringVal
				return source, err
			})
			return qErr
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
		authz.WriteProjectsLosingLastOwner(&c, spannerAuthzEnv(), userID, teamID)
	} else {
		authz.WriteProjectsOwnedThroughMember(&c, spannerAuthzEnv(), userID, teamID)
	}
	var ids []string
	err := s.db.Query(ctx, c.statement(), func(iter *spanner.RowIterator) error {
		var qErr error
		ids, qErr = collectRows(iter, func(row *spanner.Row) (string, error) {
			var id string
			if err := row.Columns(&id); err != nil {
				return "", err
			}
			return id, nil
		})
		return qErr
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}
