package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
)

const (
	putProjectRegistryEntryStmt = `INSERT INTO zitadel_nextgen.project_registry
(project_id, cell_id, holding_team_id, name, origins, origin_kinds, created_at, updated_at, claimed_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (project_id) DO UPDATE SET
	cell_id = EXCLUDED.cell_id, holding_team_id = EXCLUDED.holding_team_id, name = EXCLUDED.name,
	origins = EXCLUDED.origins, origin_kinds = EXCLUDED.origin_kinds, created_at = EXCLUDED.created_at, updated_at = EXCLUDED.updated_at,
	claimed_at = EXCLUDED.claimed_at`

	// projectRegistryQuery reads registry entries; a caller adds the WHERE.
	projectRegistryQuery = `SELECT project_id, cell_id, holding_team_id, name, origins, origin_kinds, created_at, updated_at, claimed_at
FROM zitadel_nextgen.project_registry`

	getProjectRegistryEntryStmt = projectRegistryQuery + ` WHERE project_id = $1`

	updateProjectRegistrySummaryStmt = `UPDATE zitadel_nextgen.project_registry
SET name = $2, origins = $3, origin_kinds = $4, updated_at = $5 WHERE project_id = $1`

	claimProjectRegistryEntryStmt = `UPDATE zitadel_nextgen.project_registry
SET holding_team_id = $2, claimed_at = $3 WHERE project_id = $1`

	deleteProjectRegistryEntryStmt = `DELETE FROM zitadel_nextgen.project_registry WHERE project_id = $1`

	// reconcileProjectRegistryStmt records the projects whose entry is missing
	// or differs. $2 is the prefix of the ids that name the cell, and $3
	// whether the cell also serves the ids of a release before cells
	// (domain.LegacyProjectID). An entry's team is replaced by the grant's and
	// never cleared, so a claim that commits meanwhile stays.
	reconcileProjectRegistryStmt = `INSERT INTO zitadel_nextgen.project_registry AS r
(project_id, cell_id, holding_team_id, name, origins, origin_kinds, created_at, updated_at, claimed_at)
SELECT p.id, $1, held.principal_id, p.name, o.patterns, o.kinds, p.created_at, p.updated_at, held.created_at
FROM zitadel_nextgen.projects p
CROSS JOIN LATERAL (
	SELECT COALESCE(array_agg(pattern ORDER BY created_at, pattern), '{}') AS patterns,
		COALESCE(array_agg(kind ORDER BY created_at, pattern), '{}') AS kinds
	FROM zitadel_nextgen.project_origins WHERE project_id = p.id
) o
LEFT JOIN zitadel_nextgen.authz_assignments held ON held.project_id = p.id
	AND held.object_type = 'project' AND held.relation = 'team' AND held.revoked_at IS NULL
LEFT JOIN zitadel_nextgen.project_registry e ON e.project_id = p.id
WHERE (
	(starts_with(p.id, $2) AND length(p.id) > length($2) AND strpos(substr(p.id, length($2) + 1), '_') = 0)
	OR ($3 AND starts_with(p.id, 'proj_') AND length(p.id) = 31 AND strpos(substr(p.id, 6), '_') = 0)
) AND (
	e.project_id IS NULL OR e.name <> p.name OR e.origins <> o.patterns OR e.origin_kinds <> o.kinds
	OR (held.principal_id IS NOT NULL AND e.holding_team_id IS DISTINCT FROM held.principal_id)
)
ORDER BY p.id
ON CONFLICT (project_id) DO UPDATE SET
	name = EXCLUDED.name, origins = EXCLUDED.origins, origin_kinds = EXCLUDED.origin_kinds, updated_at = EXCLUDED.updated_at,
	holding_team_id = COALESCE(EXCLUDED.holding_team_id, r.holding_team_id),
	claimed_at = COALESCE(EXCLUDED.claimed_at, r.claimed_at)`

	deleteOrphanedRegistryEntriesStmt = `DELETE FROM zitadel_nextgen.project_registry r
WHERE r.cell_id = $1 AND NOT EXISTS (SELECT 1 FROM zitadel_nextgen.projects p WHERE p.id = r.project_id)`

	// listUnclaimedProjectsStmt pages a cell's projects that this database
	// holds and no team holds, oldest first, after a (created_at, project_id)
	// cursor. The join leaves out the entries of projects held elsewhere.
	listUnclaimedProjectsStmt = `SELECT r.project_id, r.created_at
FROM zitadel_nextgen.project_registry r
JOIN zitadel_nextgen.projects p ON p.id = r.project_id
WHERE r.cell_id = $1 AND r.holding_team_id IS NULL AND r.created_at < $2
	AND (r.created_at, r.project_id) > ($3, $4)
ORDER BY r.created_at, r.project_id
LIMIT $5`
)

type projectRegistryStatements struct{ statement }

func newProjectRegistryStatements(client queryExecutor) projectRegistryStatements {
	return projectRegistryStatements{statement{client: client}}
}

// PutProjectRegistryEntry implements [service.ProjectRegistryStatements].
func (s projectRegistryStatements) PutProjectRegistryEntry(ctx context.Context, entry *domain.ProjectRegistryEntry) error {
	_, err := s.client.Exec(ctx, putProjectRegistryEntryStmt,
		entry.ProjectID, entry.CellID, emptyAsNull(entry.HoldingTeamID), entry.Name,
		registryOrigins(domain.OriginPatterns(entry.Origins)), registryOrigins(domain.OriginKinds(entry.Origins)),
		entry.CreatedAt, entry.UpdatedAt, entry.ClaimedAt)
	return wrapError(err)
}

// GetProjectRegistryEntry implements [service.ProjectRegistryStatements].
func (s projectRegistryStatements) GetProjectRegistryEntry(ctx context.Context, projectID string) (*domain.ProjectRegistryEntry, error) {
	rows, err := s.client.Query(ctx, getProjectRegistryEntryStmt, projectID)
	if err != nil {
		return nil, wrapError(err)
	}
	entry, err := pgx.CollectExactlyOneRow(rows, scanProjectRegistryEntry)
	if err != nil {
		return nil, wrapError(err)
	}
	return entry, nil
}

// ListProjectRegistry implements [service.ProjectRegistryStatements].
func (s projectRegistryStatements) ListProjectRegistry(ctx context.Context, opts *database.ListOptions[domain.ProjectField]) (*database.ListResult[*domain.ProjectRegistryEntry], error) {
	return listProjectRegistry(ctx, s.client, opts, nil)
}

// listProjectRegistry pages registry entries; where, when set, writes a
// predicate the entries must meet, ANDed with opts' filter.
func listProjectRegistry(ctx context.Context, client queryExecutor, opts *database.ListOptions[domain.ProjectField], where func(*statementCompiler)) (*database.ListResult[*domain.ProjectRegistryEntry], error) {
	entries, nextCursor, err := pagination.Page(opts.Pagination, projectRegistrySchema, func(limit uint32) ([]*domain.ProjectRegistryEntry, error) {
		opts := opts.WithLimit(limit)
		var compiler statementCompiler
		if where == nil {
			if err := compileRead(&compiler, projectRegistryQuery, opts, projectRegistrySchema); err != nil {
				return nil, err
			}
		} else {
			compiler.WriteString(projectRegistryQuery)
			compiler.WriteString(" WHERE ")
			where(&compiler)
			if err := compileWhereRest(&compiler, opts, projectRegistrySchema); err != nil {
				return nil, err
			}
		}
		rows, err := client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		entries, err := pgx.CollectRows(rows, scanProjectRegistryEntry)
		if err != nil {
			return nil, wrapError(err)
		}
		return entries, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.ProjectRegistryEntry]{Items: entries, NextCursor: nextCursor}, nil
}

func scanProjectRegistryEntry(row pgx.CollectableRow) (*domain.ProjectRegistryEntry, error) {
	var (
		entry       domain.ProjectRegistryEntry
		holdingTeam *string
		patterns    []string
		kinds       []string
	)
	if err := row.Scan(
		&entry.ProjectID, &entry.CellID, &holdingTeam, &entry.Name, &patterns, &kinds,
		&entry.CreatedAt, &entry.UpdatedAt, &entry.ClaimedAt,
	); err != nil {
		return nil, err
	}
	if holdingTeam != nil {
		entry.HoldingTeamID = *holdingTeam
	}
	entry.Origins = domain.RegistryOrigins(patterns, kinds)
	return &entry, nil
}

// projectRegistrySchema binds the project fields a person's list of projects
// filters and sorts by to the registry's columns.
var projectRegistrySchema = database.NewSchema(map[domain.ProjectField]database.FieldBinding[domain.ProjectRegistryEntry]{
	domain.ProjectFieldID: {
		SQLName:  "project_id",
		Accessor: func(e *domain.ProjectRegistryEntry) any { return e.ProjectID },
		Coerce:   database.CoerceString,
	},
	domain.ProjectFieldName: {
		SQLName:  "name",
		Accessor: func(e *domain.ProjectRegistryEntry) any { return e.Name },
		Coerce:   database.CoerceString,
	},
	domain.ProjectFieldCreatedAt: {
		SQLName:  "created_at",
		Accessor: func(e *domain.ProjectRegistryEntry) any { return e.CreatedAt },
		Coerce:   database.CoerceTime,
	},
	domain.ProjectFieldUpdatedAt: {
		SQLName:  "updated_at",
		Accessor: func(e *domain.ProjectRegistryEntry) any { return e.UpdatedAt },
		Coerce:   database.CoerceTime,
	},
})

// UpdateProjectRegistrySummary implements [service.ProjectRegistryStatements].
func (s projectRegistryStatements) UpdateProjectRegistrySummary(ctx context.Context, projectID, name string, origins []domain.Origin, updatedAt time.Time) error {
	_, err := s.client.Exec(ctx, updateProjectRegistrySummaryStmt, projectID, name,
		registryOrigins(domain.OriginPatterns(origins)), registryOrigins(domain.OriginKinds(origins)), updatedAt)
	return wrapError(err)
}

// ClaimProjectRegistryEntry implements [service.ProjectRegistryStatements].
func (s projectRegistryStatements) ClaimProjectRegistryEntry(ctx context.Context, projectID, teamID string, claimedAt time.Time) error {
	_, err := s.client.Exec(ctx, claimProjectRegistryEntryStmt, projectID, teamID, claimedAt)
	return wrapError(err)
}

// DeleteProjectRegistryEntry implements [service.ProjectRegistryStatements].
func (s projectRegistryStatements) DeleteProjectRegistryEntry(ctx context.Context, projectID string) (bool, error) {
	tag, err := s.client.Exec(ctx, deleteProjectRegistryEntryStmt, projectID)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() > 0, nil
}

// ReconcileProjectRegistry implements [service.ProjectRegistryStatements].
func (s projectRegistryStatements) ReconcileProjectRegistry(ctx context.Context, cellID string) (changed int64, err error) {
	err = withTransaction(ctx, s.client, func(ctx context.Context, tx queryExecutor) error {
		written, err := tx.Exec(ctx, reconcileProjectRegistryStmt, cellID, string(domain.ProjectIDPrefix(cellID))+"_", cellID == domain.DefaultCellID)
		if err != nil {
			return wrapError(err)
		}
		removed, err := tx.Exec(ctx, deleteOrphanedRegistryEntriesStmt, cellID)
		if err != nil {
			return wrapError(err)
		}
		changed = written.RowsAffected() + removed.RowsAffected()
		return nil
	})
	return changed, err
}

// ListUnclaimedProjects implements [service.ProjectRegistryStatements].
func (s projectRegistryStatements) ListUnclaimedProjects(ctx context.Context, cellID string, createdBefore time.Time, after domain.UnclaimedProject, limit int) ([]domain.UnclaimedProject, error) {
	rows, err := s.client.Query(ctx, listUnclaimedProjectsStmt, cellID, createdBefore, after.CreatedAt, after.ProjectID, limit)
	if err != nil {
		return nil, wrapError(err)
	}
	projects, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.UnclaimedProject, error) {
		var project domain.UnclaimedProject
		err := row.Scan(&project.ProjectID, &project.CreatedAt)
		return project, err
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return projects, nil
}

// registryOrigins is a list as the NOT NULL array columns take it: never nil.
func registryOrigins(origins []string) []string {
	if origins == nil {
		return []string{}
	}
	return origins
}

// emptyAsNull is s as a nullable column takes it: NULL when empty.
func emptyAsNull(s string) any {
	if s == "" {
		return nil
	}
	return s
}
