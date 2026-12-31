package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	storageproject "github.com/zitadel/nextgen/internal/storage/project"
)

const (
	createProjectStmt = `INSERT INTO projects (id, name, password_hash_policy, link_target, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?) RETURNING id, created_at, updated_at`

	deleteByIDProjectStmt = `DELETE FROM projects WHERE id = ?`

	markProjectDeletedStmt    = `UPDATE projects SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL`
	isProjectDeletedStmt      = `SELECT EXISTS (SELECT 1 FROM projects WHERE id = ? AND deleted_at IS NOT NULL)`
	listDeletedProjectIDsStmt = `SELECT id FROM projects WHERE deleted_at IS NOT NULL ORDER BY deleted_at, id`

	// projectNotDeleted keeps a project that waits for its purge out of every
	// read of projects.
	projectNotDeleted = "deleted_at IS NULL"

	updateProjectStmt = `UPDATE projects SET name = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL
RETURNING id, name, password_hash_policy, passkey_domain, link_target, created_at, updated_at`

	setProjectPasswordHashPolicyStmt = `UPDATE projects SET password_hash_policy = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL
RETURNING id`

	setProjectPasskeyDomainStmt = `UPDATE projects SET passkey_domain = NULLIF(?, ''), updated_at = ? WHERE id = ? AND deleted_at IS NULL
RETURNING id`

	setProjectLinkTargetStmt = `UPDATE projects SET link_target = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL
RETURNING id`

	projectQuery = `SELECT id, name, password_hash_policy, passkey_domain, link_target, created_at, updated_at, ` + projectOriginsColumn + ` FROM projects`

	// projectOriginsColumn reads a project's origins in the same statement as
	// its row, ordered as ListOrigins orders them, so a project read is one
	// round trip instead of a second ListOrigins. storageproject.DecodeOrigins
	// decodes it.
	projectOriginsColumn = `COALESCE((SELECT json_group_array(json_array(o.pattern, o.kind) ORDER BY o.created_at, o.pattern)
FROM project_origins o WHERE o.project_id = projects.id), '[]')`

	// projectWithOwningTeamSelect and projectWithOwningTeamFrom frame a
	// project read with its owning team as an extra column: the owning-team
	// subquery goes between them, the project id after.
	projectWithOwningTeamSelect = `SELECT id, name, password_hash_policy, passkey_domain, link_target, created_at, updated_at, ` + projectOriginsColumn + `, (`
	projectWithOwningTeamFrom   = `) FROM projects WHERE id = `

	// No FOR UPDATE: the dialect begins every transaction with
	// _txlock=immediate (BEGIN IMMEDIATE) on a single connection, so the
	// database write lock is already held from BEGIN and a second writer waits
	// for the first to commit. The select only reports an unknown project.
	lockProjectStmt = `SELECT id FROM projects WHERE id = ? AND deleted_at IS NULL`
)

type projectStatements struct{ statement }

func newProjectStatements(client queryExecutor) projectStatements {
	return projectStatements{client: client}
}

// CreateProject implements [service.ProjectStatements].
func (ps projectStatements) CreateProject(ctx context.Context, project *domain.Project) error {
	if err := ensureManagedID(&project.ID, domain.PrefixProject); err != nil {
		return err
	}
	policy, err := storageproject.MarshalPasswordHashPolicy(project.PasswordHashPolicy)
	if err != nil {
		return wrapError(err)
	}
	origins := domain.NormalizeOrigins(project.Origins)
	now := nowUnixNano()
	return withTransaction(ctx, ps.client, func(ctx context.Context, tx queryExecutor) error {
		var createdNano, updatedNano int64
		if err := tx.QueryRow(ctx, createProjectStmt,
			project.ID, project.Name, nullBytesArg(policy), project.LinkTarget, now, now,
		).Scan(&project.ID, &createdNano, &updatedNano); err != nil {
			return wrapError(err)
		}
		project.CreatedAt = timeFromUnixNano(createdNano)
		project.UpdatedAt = timeFromUnixNano(updatedNano)
		rsi := newResourceScopeStatements(tx)
		if err := rsi.UpsertResourceScope(ctx, domain.NewProjectResourceScope(project.ID)); err != nil {
			return err
		}
		originsStmts := newOriginStatements(tx)
		for _, origin := range origins {
			if _, err := originsStmts.InsertOrigin(ctx, project.ID, origin); err != nil {
				return err
			}
		}
		project.Origins = origins
		return nil
	})
}

// DeleteProjectByID implements [service.ProjectStatements].
func (ps projectStatements) DeleteProjectByID(ctx context.Context, id string) (bool, error) {
	res, err := ps.client.Exec(ctx, deleteByIDProjectStmt, id)
	if err != nil {
		return false, wrapError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, wrapError(err)
	}
	return n > 0, nil
}

// MarkProjectDeleted implements [service.ProjectStatements].
func (ps projectStatements) MarkProjectDeleted(ctx context.Context, id string) (bool, error) {
	marked, err := execAffected(ctx, ps.client, markProjectDeletedStmt, nowUnixNano(), id)
	return marked > 0, err
}

// ListDeletedProjectIDs implements [service.ProjectStatements].
func (ps projectStatements) ListDeletedProjectIDs(ctx context.Context) ([]string, error) {
	rows, err := ps.client.Query(ctx, listDeletedProjectIDsStmt)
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
	return ids, wrapError(rows.Err())
}

// DeleteDeletedProjectRows implements [service.ProjectStatements].
func (ps projectStatements) DeleteDeletedProjectRows(ctx context.Context, projectID string, limit uint32) (int64, error) {
	var total int64
	err := withTransaction(ctx, ps.client, func(ctx context.Context, tx queryExecutor) error {
		total = 0
		for _, table := range storageproject.PurgedInBatches {
			var compiler statementCompiler
			compiler.WriteString("DELETE FROM ")
			compiler.WriteString(table)
			compiler.WriteString(" WHERE rowid IN (SELECT rowid FROM ")
			compiler.WriteString(table)
			compiler.WriteString(" WHERE project_id = ")
			compiler.WriteArg(projectID)
			compiler.WriteString(" AND EXISTS (SELECT 1 FROM projects p WHERE p.id = ")
			compiler.WriteArg(projectID)
			compiler.WriteString(" AND p.deleted_at IS NOT NULL) LIMIT ")
			compiler.WriteArg(int64(limit) - total)
			compiler.WriteString(")")
			deleted, err := execAffected(ctx, tx, compiler.String(), compiler.args...)
			if err != nil {
				return err
			}
			// The next table only once this one is empty: its rows may be held
			// by the ones left here.
			if total += deleted; total >= int64(limit) {
				break
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return total, nil
}

// GetProjectByID implements [service.ProjectStatements].
func (ps projectStatements) GetProjectByID(ctx context.Context, id string) (*domain.Project, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, projectQuery, &database.ListOptions[domain.ProjectField]{
		Filter: database.Equal(database.Col(domain.ProjectFieldID), id),
	}, projectSchema, projectNotDeleted); err != nil {
		return nil, err
	}
	rows, err := ps.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	project, err := collectExactlyOneRow(rows, scanProject)
	if err != nil {
		return nil, wrapError(err)
	}
	return project, nil
}

// UpdateProject implements [service.ProjectStatements].
func (ps projectStatements) UpdateProject(ctx context.Context, project *domain.Project) error {
	now := nowUnixNano()
	row := ps.client.QueryRow(ctx, updateProjectStmt, project.Name, now, project.ID)
	if err := wrapError(ps.scanProjectRow(row, project)); err != nil {
		return err
	}
	return ps.hydrateOrigins(ctx, project)
}

// SetProjectPasswordHashPolicy implements [service.ProjectStatements].
func (ps projectStatements) SetProjectPasswordHashPolicy(ctx context.Context, projectID string, policy *domain.PasswordHashPolicy) error {
	encoded, err := storageproject.MarshalPasswordHashPolicy(policy)
	if err != nil {
		return wrapError(err)
	}
	var id string
	return wrapError(ps.client.QueryRow(ctx, setProjectPasswordHashPolicyStmt, nullBytesArg(encoded), nowUnixNano(), projectID).Scan(&id))
}

// SetProjectPasskeyDomain implements [service.ProjectStatements].
func (ps projectStatements) SetProjectPasskeyDomain(ctx context.Context, projectID, passkeyDomain string) error {
	var id string
	return wrapError(ps.client.QueryRow(ctx, setProjectPasskeyDomainStmt, passkeyDomain, nowUnixNano(), projectID).Scan(&id))
}

// SetProjectLinkTarget implements [service.ProjectStatements].
func (ps projectStatements) SetProjectLinkTarget(ctx context.Context, projectID string, target *domain.LinkTarget) error {
	var id string
	return wrapError(ps.client.QueryRow(ctx, setProjectLinkTargetStmt, target, nowUnixNano(), projectID).Scan(&id))
}

func (ps projectStatements) scanProjectRow(row *sql.Row, project *domain.Project) error {
	var (
		policyStr            sql.NullString
		passkeyDomain        sql.NullString
		createdNano, updNano int64
	)
	if err := row.Scan(&project.ID, &project.Name, &policyStr, &passkeyDomain, &project.LinkTarget, &createdNano, &updNano); err != nil {
		return err
	}
	policy, err := storageproject.UnmarshalPasswordHashPolicy([]byte(policyStr.String))
	if err != nil {
		return err
	}
	project.PasswordHashPolicy = policy
	project.PasskeyDomain = passkeyDomain.String
	project.Origins = []domain.Origin{}
	project.CreatedAt = timeFromUnixNano(createdNano)
	project.UpdatedAt = timeFromUnixNano(updNano)
	return nil
}

// ListProjects implements [service.ProjectStatements].
func (ps projectStatements) ListProjects(ctx context.Context, filter *database.ListOptions[domain.ProjectField]) (*database.ListResult[*domain.Project], error) {
	projects, nextCursor, err := pagination.Page(filter.Pagination, projectSchema, func(limit uint32) ([]*domain.Project, error) {
		filter := filter.WithLimit(limit)
		var compiler statementCompiler
		if err := compileRead(&compiler, projectQuery, filter, projectSchema, projectNotDeleted); err != nil {
			return nil, err
		}
		rows, err := ps.client.Query(ctx, compiler.String(), compiler.args...)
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
	return &database.ListResult[*domain.Project]{Items: projects, NextCursor: nextCursor}, nil
}

func (ps projectStatements) hydrateOrigins(ctx context.Context, projects ...*domain.Project) error {
	if len(projects) == 0 {
		return nil
	}
	ids := make([]string, len(projects))
	for i, p := range projects {
		ids[i] = p.ID
	}
	listed, err := newOriginStatements(ps.client).ListOrigins(ctx, storageproject.ListOriginsOptions(ids))
	if err != nil {
		return err
	}
	storageproject.AssignOrigins(projects, listed.Items)
	return nil
}

func scanProject(rows *sql.Rows) (*domain.Project, error) {
	return scanProjectWith(rows)
}

// scanProjectWith scans a project row with its origins column (projectQuery)
// followed by the extra columns.
func scanProjectWith(rows *sql.Rows, extra ...any) (*domain.Project, error) {
	project := new(domain.Project)
	var (
		policyStr            sql.NullString
		passkeyDomain        sql.NullString
		originsStr           string
		createdNano, updNano int64
	)
	if err := rows.Scan(append([]any{&project.ID, &project.Name, &policyStr, &passkeyDomain, &project.LinkTarget, &createdNano, &updNano, &originsStr}, extra...)...); err != nil {
		return nil, err
	}
	policy, err := storageproject.UnmarshalPasswordHashPolicy([]byte(policyStr.String))
	if err != nil {
		return nil, fmt.Errorf("decode password_hash_policy: %w", err)
	}
	project.PasswordHashPolicy = policy
	project.PasskeyDomain = passkeyDomain.String
	if project.Origins, err = storageproject.DecodeOrigins([]byte(originsStr)); err != nil {
		return nil, err
	}
	project.CreatedAt = timeFromUnixNano(createdNano)
	project.UpdatedAt = timeFromUnixNano(updNano)
	return project, nil
}

// writeProjectWithOwningTeam reads one project with its owning team as an extra
// column, in one round trip. GetProject runs it only when asked for the owning
// team: GetProjectByID runs on hot paths and stays a plain read.
func writeProjectWithOwningTeam(c *statementCompiler, id string) {
	c.WriteString(projectWithOwningTeamSelect)
	authz.WriteActiveOwningTeamID(c, sqliteAuthzEnv(), func(w authz.ArgWriter) { w.WriteString("projects.id") })
	c.WriteString(projectWithOwningTeamFrom)
	c.WriteArg(id)
	c.WriteString(" AND " + projectNotDeleted)
}

// GetProject implements [service.ProjectStatements].
func (ps projectStatements) GetProject(ctx context.Context, id string, opts service.ProjectQueryOptions) (*domain.Project, error) {
	if !opts.OwningTeam {
		return ps.GetProjectByID(ctx, id)
	}
	var c statementCompiler
	writeProjectWithOwningTeam(&c, id)
	rows, err := ps.client.Query(ctx, c.String(), c.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	var owningTeamID sql.NullString
	project, err := collectExactlyOneRow(rows, func(rows *sql.Rows) (*domain.Project, error) {
		return scanProjectWith(rows, &owningTeamID)
	})
	if err != nil {
		return nil, wrapError(err)
	}
	project.OwningTeamID = owningTeamID.String
	return project, nil
}

// LockAndGetProject implements [service.ProjectStatements]. The write lock
// is held from BEGIN IMMEDIATE (see lockProjectStmt), so this is a plain read.
func (ps projectStatements) LockAndGetProject(ctx context.Context, id string) (*domain.Project, error) {
	return ps.GetProjectByID(ctx, id)
}

// LockProject implements [service.ProjectStatements].
func (ps projectStatements) LockProject(ctx context.Context, id string) error {
	var locked string
	return wrapError(ps.client.QueryRow(ctx, lockProjectStmt, id).Scan(&locked))
}

var _ service.ProjectStatements = (*projectStatements)(nil)

var projectSchema = database.NewSchema(map[domain.ProjectField]database.FieldBinding[domain.Project]{
	domain.ProjectFieldID: {
		SQLName:  "id",
		Accessor: func(p *domain.Project) any { return p.ID },
		Coerce:   database.CoerceString,
	},
	domain.ProjectFieldName: {
		SQLName:  "name",
		Accessor: func(p *domain.Project) any { return p.Name },
		Coerce:   database.CoerceString,
	},
	domain.ProjectFieldCreatedAt: {
		SQLName:  "created_at",
		Accessor: func(p *domain.Project) any { return p.CreatedAt },
		Coerce:   database.CoerceTime,
	},
	domain.ProjectFieldUpdatedAt: {
		SQLName:  "updated_at",
		Accessor: func(p *domain.Project) any { return p.UpdatedAt },
		Coerce:   database.CoerceTime,
	},
})
