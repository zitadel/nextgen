package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	storageproject "github.com/zitadel/nextgen/internal/storage/project"
)

const createProjectStmt = `INSERT INTO zitadel_nextgen.projects (id, name, password_hash_policy, claim_window_ends_at) VALUES ($1, $2, $3, $4) RETURNING id, created_at, updated_at`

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
		if err := wrapError(tx.QueryRow(ctx, createProjectStmt, project.ID, project.Name, policy, project.ClaimWindowEndsAt).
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
	projectQuery          = "SELECT id, name, password_hash_policy, created_at, updated_at, claim_window_ends_at FROM zitadel_nextgen.projects"

	// FOR NO KEY UPDATE holds the project row until the transaction ends. A
	// second caller waits here, then reads the first one's result. A plain SELECT
	// would not wait at READ COMMITTED, and FOR UPDATE would also hold up every
	// insert that references the project through a foreign key.
	lockProjectStmt = `SELECT id FROM zitadel_nextgen.projects WHERE id = $1 FOR NO KEY UPDATE`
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
	project, err := pgx.CollectExactlyOneRow(rows, ps.scanProject)
	if err != nil {
		return nil, wrapError(err)
	}
	if err := ps.hydrateOrigins(ctx, project); err != nil {
		return nil, err
	}
	return project, nil
}

const (
	updateProjectStmt                = `UPDATE zitadel_nextgen.projects SET name = $2, updated_at = now() WHERE id = $1 RETURNING id, name, password_hash_policy, created_at, updated_at, claim_window_ends_at`
	setProjectPasswordHashPolicyStmt = `UPDATE zitadel_nextgen.projects SET password_hash_policy = $2, updated_at = now() WHERE id = $1 RETURNING updated_at`
)

// UpdateProject implements [service.ProjectStatements].
// Only the name is updated; origins are left untouched. The whole row is
// read back onto the project.
func (ps projectStatements) UpdateProject(ctx context.Context, project *domain.Project) error {
	var policy []byte
	if err := wrapError(ps.client.QueryRow(ctx, updateProjectStmt, project.ID, project.Name).
		Scan(&project.ID, &project.Name, &policy, &project.CreatedAt, &project.UpdatedAt, &project.ClaimWindowEndsAt)); err != nil {
		return err
	}
	decoded, err := storageproject.UnmarshalPasswordHashPolicy(policy)
	if err != nil {
		return err
	}
	project.PasswordHashPolicy = decoded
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

		projects, err := pgx.CollectRows(rows, ps.scanProject)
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

// scanProjectWith scans a project row followed by the extra columns.
func (ps projectStatements) scanProjectWith(row pgx.CollectableRow, extra ...any) (*domain.Project, error) {
	project := new(domain.Project)
	var policy []byte
	if err := row.Scan(append([]any{&project.ID, &project.Name, &policy, &project.CreatedAt, &project.UpdatedAt, &project.ClaimWindowEndsAt}, extra...)...); err != nil {
		return nil, err
	}
	decoded, err := storageproject.UnmarshalPasswordHashPolicy(policy)
	if err != nil {
		return nil, err
	}
	project.PasswordHashPolicy = decoded
	project.Origins = []domain.Origin{}
	return project, nil
}

// writeProjectWithOwningTeam reads one project with its owning team as an extra
// column, in one round trip. GetProject runs it only when asked for the owning
// team: GetProjectByID runs on hot paths and stays a plain read.
func writeProjectWithOwningTeam(c *statementCompiler, id string) {
	c.WriteString("SELECT id, name, password_hash_policy, created_at, updated_at, claim_window_ends_at, (")
	authz.WriteActiveOwningTeamID(c, postgresAuthzEnv(), func(w authz.ArgWriter) { w.WriteString("projects.id") })
	c.WriteString(") FROM zitadel_nextgen.projects WHERE id = ")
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
	var owningTeamID *string
	project, err := pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (*domain.Project, error) {
		return ps.scanProjectWith(row, &owningTeamID)
	})
	if err != nil {
		return nil, wrapError(err)
	}
	if err := ps.hydrateOrigins(ctx, project); err != nil {
		return nil, err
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

// LockProject implements [service.ProjectStatements].
func (ps projectStatements) LockProject(ctx context.Context, id string) error {
	var locked string
	return wrapError(ps.client.QueryRow(ctx, lockProjectStmt, id).Scan(&locked))
}

const (
	setProjectClaimWindowEndStmt = `UPDATE zitadel_nextgen.projects SET claim_window_ends_at = $2 WHERE id = $1`
	getProjectClaimWindowEndStmt = `SELECT claim_window_ends_at FROM zitadel_nextgen.projects WHERE id = $1`
	listLapsedProjectIDsStmt     = `SELECT id FROM zitadel_nextgen.projects WHERE claim_window_ends_at < $1 ORDER BY claim_window_ends_at, id LIMIT $2`
)

// SetProjectClaimWindowEnd implements [service.ProjectStatements].
func (ps projectStatements) SetProjectClaimWindowEnd(ctx context.Context, id string, end *time.Time) error {
	tag, err := ps.client.Exec(ctx, setProjectClaimWindowEndStmt, id, end)
	if err != nil {
		return wrapError(err)
	}
	if tag.RowsAffected() == 0 {
		return database.NewNoRowFoundError(nil)
	}
	return nil
}

// GetProjectClaimWindowEnd implements [service.ProjectStatements].
func (ps projectStatements) GetProjectClaimWindowEnd(ctx context.Context, id string) (*time.Time, error) {
	var end *time.Time
	if err := wrapError(ps.client.QueryRow(ctx, getProjectClaimWindowEndStmt, id).Scan(&end)); err != nil {
		return nil, err
	}
	return end, nil
}

// ListLapsedProjectIDs implements [service.ProjectStatements].
func (ps projectStatements) ListLapsedProjectIDs(ctx context.Context, endedBefore time.Time, limit int) ([]string, error) {
	rows, err := ps.client.Query(ctx, listLapsedProjectIDsStmt, endedBefore, limit)
	if err != nil {
		return nil, wrapError(err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, wrapError(err)
	}
	return ids, nil
}
