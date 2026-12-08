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
	// The project's registry entry (D94) is written, renamed and removed with
	// the project.
	createProjectEntryStmt = `INSERT INTO project_registry (project_id, name, created_at, updated_at) VALUES (?, ?, ?, ?)`
	createProjectStmt      = `INSERT INTO projects (id, name, password_hash_policy, created_at, updated_at)
VALUES (?, ?, ?, ?, ?) RETURNING id, created_at, updated_at`

	deleteByIDProjectEntryStmt = `DELETE FROM project_registry WHERE project_id = ?`
	deleteByIDProjectStmt      = `DELETE FROM projects WHERE id = ?`

	updateProjectEntryStmt = `UPDATE project_registry SET name = ?, updated_at = ? WHERE project_id = ?`
	updateProjectStmt      = `UPDATE projects SET name = ?, updated_at = ? WHERE id = ?
RETURNING id, name, password_hash_policy, created_at, updated_at`

	setProjectPasswordHashPolicyStmt = `UPDATE projects SET password_hash_policy = ?, updated_at = ? WHERE id = ?
RETURNING id`

	// projectsSource is every project a read can name: the ones this
	// database holds, and the active registry entries of projects a cell
	// holds, which a SQLite server never has but the statement contract
	// tests write (see the postgres peer).
	projectsSource = `(SELECT id, name, password_hash_policy, created_at, updated_at, '' AS cell FROM projects
UNION ALL SELECT project_id, name, NULL, created_at, updated_at, cell FROM project_registry
WHERE cell <> '' AND state = 'active') AS projects`
	projectQuery = `SELECT id, name, password_hash_policy, created_at, updated_at, cell FROM ` + projectsSource

	// No FOR UPDATE: the dialect begins every transaction with
	// _txlock=immediate (BEGIN IMMEDIATE) on a single connection, so the
	// database write lock is already held from BEGIN and a second writer waits
	// for the first to commit. The select only reports an unknown project.
	lockProjectStmt = `SELECT project_id FROM project_registry WHERE project_id = ? AND state = 'active'`
)

type projectStatements struct{ statement }

func newProjectStatements(client queryExecutor) projectStatements {
	return projectStatements{statement: statement{client: client}}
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
		if _, err := tx.Exec(ctx, createProjectEntryStmt, project.ID, project.Name, now, now); err != nil {
			return wrapError(err)
		}
		var createdNano, updatedNano int64
		if err := tx.QueryRow(ctx, createProjectStmt,
			project.ID, project.Name, nullBytesArg(policy), now, now,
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
	var changed bool
	err := withTransaction(ctx, ps.client, func(ctx context.Context, tx queryExecutor) error {
		changed = false
		for _, stmt := range []string{deleteByIDProjectStmt, deleteByIDProjectEntryStmt} {
			res, err := tx.Exec(ctx, stmt, id)
			if err != nil {
				return wrapError(err)
			}
			n, err := res.RowsAffected()
			if err != nil {
				return wrapError(err)
			}
			changed = changed || n > 0
		}
		return nil
	})
	return changed, err
}

// GetProjectByID implements [service.ProjectStatements].
func (ps projectStatements) GetProjectByID(ctx context.Context, id string) (*domain.Project, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, projectQuery, &database.ListOptions[domain.ProjectField]{
		Filter: database.Equal(database.Col(domain.ProjectFieldID), id),
	}, projectSchema); err != nil {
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
	if err := ps.hydrateOrigins(ctx, project); err != nil {
		return nil, err
	}
	return project, nil
}

// UpdateProject implements [service.ProjectStatements].
func (ps projectStatements) UpdateProject(ctx context.Context, project *domain.Project) error {
	now := nowUnixNano()
	if err := withTransaction(ctx, ps.client, func(ctx context.Context, tx queryExecutor) error {
		if _, err := tx.Exec(ctx, updateProjectEntryStmt, project.Name, now, project.ID); err != nil {
			return wrapError(err)
		}
		return wrapError(ps.scanProjectRow(tx.QueryRow(ctx, updateProjectStmt, project.Name, now, project.ID), project))
	}); err != nil {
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

func (ps projectStatements) scanProjectRow(row *sql.Row, project *domain.Project) error {
	var (
		policyStr            sql.NullString
		createdNano, updNano int64
	)
	if err := row.Scan(&project.ID, &project.Name, &policyStr, &createdNano, &updNano); err != nil {
		return err
	}
	policy, err := storageproject.UnmarshalPasswordHashPolicy([]byte(policyStr.String))
	if err != nil {
		return err
	}
	project.PasswordHashPolicy = policy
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
		if err := compileRead(&compiler, projectQuery, filter, projectSchema); err != nil {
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
	if err := ps.hydrateOrigins(ctx, projects...); err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.Project]{Items: projects, NextCursor: nextCursor}, nil
}

// hydrateOrigins reads the origins of a project this database holds from its
// origins, and those of a project a cell holds from its registry entry.
func (ps projectStatements) hydrateOrigins(ctx context.Context, projects ...*domain.Project) error {
	local, remote := storageproject.SplitByCell(projects)
	if len(local) > 0 {
		ids := make([]string, len(local))
		for i, p := range local {
			ids[i] = p.ID
		}
		listed, err := newOriginStatements(ps.client).ListOrigins(ctx, storageproject.ListOriginsOptions(ids))
		if err != nil {
			return err
		}
		storageproject.AssignOrigins(local, listed.Items)
	}
	for _, p := range remote {
		entry, err := newProjectRegistryStatements(ps.client).GetProjectEntry(ctx, p.ID)
		if err != nil {
			return err
		}
		p.Origins = entry.Origins
	}
	return nil
}

func scanProject(rows *sql.Rows) (*domain.Project, error) {
	return scanProjectWith(rows)
}

// scanProjectWith scans a project row followed by the extra columns.
func scanProjectWith(rows *sql.Rows, extra ...any) (*domain.Project, error) {
	project := new(domain.Project)
	var (
		policyStr            sql.NullString
		createdNano, updNano int64
	)
	if err := rows.Scan(append([]any{&project.ID, &project.Name, &policyStr, &createdNano, &updNano, &project.Cell}, extra...)...); err != nil {
		return nil, err
	}
	policy, err := storageproject.UnmarshalPasswordHashPolicy([]byte(policyStr.String))
	if err != nil {
		return nil, fmt.Errorf("decode password_hash_policy: %w", err)
	}
	project.PasswordHashPolicy = policy
	project.Origins = []domain.Origin{}
	project.CreatedAt = timeFromUnixNano(createdNano)
	project.UpdatedAt = timeFromUnixNano(updNano)
	return project, nil
}

// writeProjectWithOwningTeam reads one project with its owning team as an extra
// column, in one round trip. GetProject runs it only when asked for the owning
// team: GetProjectByID runs on hot paths and stays a plain read.
func writeProjectWithOwningTeam(c *statementCompiler, id string) {
	c.WriteString("SELECT id, name, password_hash_policy, created_at, updated_at, cell, (")
	authz.WriteActiveOwningTeamID(c, sqliteAuthzEnv(), func(w authz.ArgWriter) { w.WriteString("projects.id") })
	c.WriteString(") FROM ")
	c.WriteString(projectsSource)
	c.WriteString(" WHERE id = ")
	c.WriteArg(id)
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
	if err := ps.hydrateOrigins(ctx, project); err != nil {
		return nil, err
	}
	project.OwningTeamID = owningTeamID.String
	return project, nil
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
