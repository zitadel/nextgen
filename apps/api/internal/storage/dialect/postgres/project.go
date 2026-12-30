package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	storageproject "github.com/zitadel/nextgen/internal/storage/project"
)

const createProjectStmt = `INSERT INTO zitadel_nextgen.projects (id, name, password_hash_policy, link_target) VALUES ($1, $2, $3, $4) RETURNING id, created_at, updated_at`

type projectStatements struct{ statement }

func newProjectStatements(client queryExecutor) projectStatements {
	return projectStatements{
		client: client,
	}
}

// CreateProject implements [service.ProjectStatements].
func (ps projectStatements) CreateProject(ctx context.Context, project *domain.Project) error {
	if err := ensureManagedID(&project.ID, domain.PrefixProject); err != nil {
		return err
	}
	policy, err := storageproject.MarshalPasswordHashPolicy(project.PasswordHashPolicy)
	if err != nil {
		return err
	}
	origins := domain.NormalizeOrigins(project.Origins)
	return withTransaction(ctx, ps.client, func(ctx context.Context, tx queryExecutor) error {
		if err := wrapError(tx.QueryRow(ctx, createProjectStmt, project.ID, project.Name, policy, project.LinkTarget).
			Scan(&project.ID, &project.CreatedAt, &project.UpdatedAt)); err != nil {
			return err
		}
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

const (
	deleteByIDProjectStmt = `DELETE FROM zitadel_nextgen.projects WHERE id = $1`

	markProjectDeletedStmt    = `UPDATE zitadel_nextgen.projects SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL`
	isProjectDeletedStmt      = `SELECT EXISTS (SELECT 1 FROM zitadel_nextgen.projects WHERE id = $1 AND deleted_at IS NOT NULL)`
	listDeletedProjectIDsStmt = `SELECT id FROM zitadel_nextgen.projects WHERE deleted_at IS NOT NULL ORDER BY deleted_at, id`

	// projectNotDeleted keeps a project that waits for its purge out of every
	// read of projects.
	projectNotDeleted = "deleted_at IS NULL"

	projectQuery = "SELECT id, name, password_hash_policy, passkey_domain, link_target, created_at, updated_at, " + projectOriginsColumn + " FROM zitadel_nextgen.projects"

	// projectOriginsColumn reads a project's origins in the same statement as
	// its row, ordered as ListOrigins orders them, so a project read is one
	// round trip instead of a second ListOrigins. storageproject.DecodeOrigins
	// decodes it.
	projectOriginsColumn = `COALESCE((SELECT json_agg(json_build_array(o.pattern, o.kind) ORDER BY o.created_at, o.pattern)
FROM zitadel_nextgen.project_origins o WHERE o.project_id = projects.id), '[]')`

	// projectWithOwningTeamSelect and projectWithOwningTeamFrom frame a
	// project read with its owning team as an extra column: the owning-team
	// subquery goes between them, the project id after.
	projectWithOwningTeamSelect = `SELECT id, name, password_hash_policy, passkey_domain, link_target, created_at, updated_at, ` + projectOriginsColumn + `, (`
	projectWithOwningTeamFrom   = `) FROM zitadel_nextgen.projects WHERE id = `

	// FOR NO KEY UPDATE holds the project row until the transaction ends. A
	// second caller waits here, then reads the first one's result. A plain SELECT
	// would not wait at READ COMMITTED, and FOR UPDATE would also hold up every
	// insert that references the project through a foreign key.
	lockProjectStmt = `SELECT id FROM zitadel_nextgen.projects WHERE id = $1 AND deleted_at IS NULL FOR NO KEY UPDATE`
)

// DeleteProjectByID implements [service.ProjectStatements].
// resource_scope_index rows for this project cascade via the project_id FK.
func (ps projectStatements) DeleteProjectByID(ctx context.Context, id string) (bool, error) {
	tag, err := ps.client.Exec(ctx, deleteByIDProjectStmt, id)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() > 0, nil
}

// MarkProjectDeleted implements [service.ProjectStatements].
func (ps projectStatements) MarkProjectDeleted(ctx context.Context, id string) (bool, error) {
	tag, err := ps.client.Exec(ctx, markProjectDeletedStmt, id)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() > 0, nil
}

// ListDeletedProjectIDs implements [service.ProjectStatements].
func (ps projectStatements) ListDeletedProjectIDs(ctx context.Context) ([]string, error) {
	rows, err := ps.client.Query(ctx, listDeletedProjectIDsStmt)
	if err != nil {
		return nil, wrapError(err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return ids, wrapError(err)
}

// DeleteDeletedProjectRows implements [service.ProjectStatements].
func (ps projectStatements) DeleteDeletedProjectRows(ctx context.Context, projectID string, limit uint32) (int64, error) {
	var total int64
	err := withTransaction(ctx, ps.client, func(ctx context.Context, tx queryExecutor) error {
		total = 0
		for _, table := range storageproject.PurgedInBatches {
			var compiler statementCompiler
			compiler.WriteString("DELETE FROM zitadel_nextgen.")
			compiler.WriteString(table)
			compiler.WriteString(" WHERE ctid = ANY(ARRAY(SELECT ctid FROM zitadel_nextgen.")
			compiler.WriteString(table)
			compiler.WriteString(" WHERE project_id = ")
			compiler.WriteArg(projectID)
			compiler.WriteString(" AND EXISTS (SELECT 1 FROM zitadel_nextgen.projects p WHERE p.id = ")
			compiler.WriteArg(projectID)
			compiler.WriteString(" AND p.deleted_at IS NOT NULL) LIMIT ")
			compiler.WriteArg(int64(limit) - total)
			compiler.WriteString("))")
			tag, err := tx.Exec(ctx, compiler.String(), compiler.args...)
			if err != nil {
				return wrapError(err)
			}
			deleted := tag.RowsAffected()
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
	project, err := pgx.CollectExactlyOneRow(rows, ps.scanProject)
	if err != nil {
		return nil, wrapError(err)
	}
	return project, nil
}

const (
	updateProjectStmt                = `UPDATE zitadel_nextgen.projects SET name = $2, updated_at = now() WHERE id = $1 AND deleted_at IS NULL RETURNING id, name, password_hash_policy, passkey_domain, link_target, created_at, updated_at`
	setProjectPasswordHashPolicyStmt = `UPDATE zitadel_nextgen.projects SET password_hash_policy = $2, updated_at = now() WHERE id = $1 AND deleted_at IS NULL RETURNING updated_at`
	setProjectPasskeyDomainStmt      = `UPDATE zitadel_nextgen.projects SET passkey_domain = NULLIF($2, ''), updated_at = now() WHERE id = $1 AND deleted_at IS NULL RETURNING updated_at`
	setProjectLinkTargetStmt         = `UPDATE zitadel_nextgen.projects SET link_target = $2, updated_at = now() WHERE id = $1 AND deleted_at IS NULL RETURNING updated_at`
)

// UpdateProject implements [service.ProjectStatements].
// Only the name is updated; origins are left untouched. The whole row is
// read back onto the project.
func (ps projectStatements) UpdateProject(ctx context.Context, project *domain.Project) error {
	var (
		policy        []byte
		passkeyDomain pgtype.Text
	)
	if err := wrapError(ps.client.QueryRow(ctx, updateProjectStmt, project.ID, project.Name).
		Scan(&project.ID, &project.Name, &policy, &passkeyDomain, &project.LinkTarget, &project.CreatedAt, &project.UpdatedAt)); err != nil {
		return err
	}
	decoded, err := storageproject.UnmarshalPasswordHashPolicy(policy)
	if err != nil {
		return err
	}
	project.PasswordHashPolicy = decoded
	project.PasskeyDomain = passkeyDomain.String
	return ps.hydrateOrigins(ctx, project)
}

// SetProjectPasswordHashPolicy implements [service.ProjectStatements].
// A nil policy writes NULL, which hands the project back to the deployment
// default.
func (ps projectStatements) SetProjectPasswordHashPolicy(ctx context.Context, projectID string, policy *domain.PasswordHashPolicy) error {
	encoded, err := storageproject.MarshalPasswordHashPolicy(policy)
	if err != nil {
		return err
	}
	var updatedAt time.Time
	return wrapError(ps.client.QueryRow(ctx, setProjectPasswordHashPolicyStmt, projectID, encoded).Scan(&updatedAt))
}

// SetProjectPasskeyDomain implements [service.ProjectStatements].
func (ps projectStatements) SetProjectPasskeyDomain(ctx context.Context, projectID, passkeyDomain string) error {
	var updatedAt time.Time
	return wrapError(ps.client.QueryRow(ctx, setProjectPasskeyDomainStmt, projectID, passkeyDomain).Scan(&updatedAt))
}

// SetProjectLinkTarget implements [service.ProjectStatements].
func (ps projectStatements) SetProjectLinkTarget(ctx context.Context, projectID string, target *domain.LinkTarget) error {
	var updatedAt time.Time
	return wrapError(ps.client.QueryRow(ctx, setProjectLinkTargetStmt, projectID, target).Scan(&updatedAt))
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

		projects, err := pgx.CollectRows(rows, ps.scanProject)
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

func (ps projectStatements) scanProject(row pgx.CollectableRow) (*domain.Project, error) {
	return ps.scanProjectWith(row)
}

// scanProjectWith scans a project row with its origins column (projectQuery)
// followed by the extra columns.
func (ps projectStatements) scanProjectWith(row pgx.CollectableRow, extra ...any) (*domain.Project, error) {
	project := new(domain.Project)
	var (
		policy, origins []byte
		passkeyDomain   pgtype.Text
	)
	if err := row.Scan(append([]any{&project.ID, &project.Name, &policy, &passkeyDomain, &project.LinkTarget, &project.CreatedAt, &project.UpdatedAt, &origins}, extra...)...); err != nil {
		return nil, err
	}
	decoded, err := storageproject.UnmarshalPasswordHashPolicy(policy)
	if err != nil {
		return nil, err
	}
	project.PasswordHashPolicy = decoded
	project.PasskeyDomain = passkeyDomain.String
	if project.Origins, err = storageproject.DecodeOrigins(origins); err != nil {
		return nil, err
	}
	return project, nil
}

// writeProjectWithOwningTeam reads one project with its owning team as an extra
// column, in one round trip. GetProject runs it only when asked for the owning
// team: GetProjectByID runs on hot paths and stays a plain read.
func writeProjectWithOwningTeam(c *statementCompiler, id string) {
	c.WriteString(projectWithOwningTeamSelect)
	authz.WriteActiveOwningTeamID(c, postgresAuthzEnv(), func(w authz.ArgWriter) { w.WriteString("projects.id") })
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
	var owningTeamID *string
	project, err := pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (*domain.Project, error) {
		return ps.scanProjectWith(row, &owningTeamID)
	})
	if err != nil {
		return nil, wrapError(err)
	}
	if owningTeamID != nil {
		project.OwningTeamID = *owningTeamID
	}
	return project, nil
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

// LockAndGetProject implements [service.ProjectStatements]. It takes the
// project lock first and reads the project in a second statement. One
// SELECT ... FOR NO KEY UPDATE would read the origins subquery with the
// snapshot taken when the statement started, so a deploy that waited for an
// origin writer's lock would still see the origins from before that write.
func (ps projectStatements) LockAndGetProject(ctx context.Context, id string) (*domain.Project, error) {
	if err := ps.LockProject(ctx, id); err != nil {
		return nil, err
	}
	return ps.GetProjectByID(ctx, id)
}

// LockProject implements [service.ProjectStatements].
func (ps projectStatements) LockProject(ctx context.Context, id string) error {
	var locked string
	return wrapError(ps.client.QueryRow(ctx, lockProjectStmt, id).Scan(&locked))
}
