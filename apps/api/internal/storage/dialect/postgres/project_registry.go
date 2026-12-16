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
