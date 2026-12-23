package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
)

const (
	putProjectRegistryEntryStmt = `INSERT INTO project_registry
(project_id, cell_id, holding_team_id, name, origins, origin_kinds, created_at, updated_at, claimed_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (project_id) DO UPDATE SET
	cell_id = excluded.cell_id, holding_team_id = excluded.holding_team_id, name = excluded.name,
	origins = excluded.origins, origin_kinds = excluded.origin_kinds, created_at = excluded.created_at,
	updated_at = excluded.updated_at, claimed_at = excluded.claimed_at`

	// projectRegistryQuery reads registry entries; a caller adds the WHERE.
	projectRegistryQuery = `SELECT project_id, cell_id, holding_team_id, name, origins, origin_kinds, created_at, updated_at, claimed_at
FROM project_registry`

	getProjectRegistryEntryStmt = projectRegistryQuery + ` WHERE project_id = ?`

	updateProjectRegistrySummaryStmt = `UPDATE project_registry SET name = ?, origins = ?, origin_kinds = ?, updated_at = ? WHERE project_id = ?`

	claimProjectRegistryEntryStmt = `UPDATE project_registry SET holding_team_id = ?, claimed_at = ? WHERE project_id = ?`

	deleteProjectRegistryEntryStmt = `DELETE FROM project_registry WHERE project_id = ?`

	// reconcileProjectRegistryStmt records the projects whose entry is missing
	// or differs. ?2 is the prefix of the ids that name the cell, and ?3
	// whether the cell also serves the ids of a release before cells
	// (domain.LegacyProjectID). An entry's team is replaced by the grant's and
	// never cleared.
	reconcileProjectRegistryStmt = `WITH stored AS (
	SELECT p.id, p.name, p.created_at, p.updated_at, held.principal_id AS team_id, held.created_at AS claimed_at,
		(SELECT json_group_array(pattern ORDER BY created_at, pattern) FROM project_origins WHERE project_id = p.id) AS patterns,
		(SELECT json_group_array(kind ORDER BY created_at, pattern) FROM project_origins WHERE project_id = p.id) AS kinds
	FROM projects p
	LEFT JOIN authz_assignments held ON held.project_id = p.id
		AND held.object_type = 'project' AND held.relation = 'team' AND held.revoked_at IS NULL
	WHERE (substr(p.id, 1, length(?2)) = ?2 AND length(p.id) > length(?2) AND instr(substr(p.id, length(?2) + 1), '_') = 0)
		OR (?3 AND substr(p.id, 1, 5) = 'proj_' AND length(p.id) = 31 AND instr(substr(p.id, 6), '_') = 0)
)
INSERT INTO project_registry
(project_id, cell_id, holding_team_id, name, origins, origin_kinds, created_at, updated_at, claimed_at)
SELECT s.id, ?1, s.team_id, s.name, s.patterns, s.kinds, s.created_at, s.updated_at, s.claimed_at
FROM stored s
LEFT JOIN project_registry e ON e.project_id = s.id
WHERE e.project_id IS NULL OR e.name <> s.name OR e.origins <> s.patterns OR e.origin_kinds <> s.kinds
	OR (s.team_id IS NOT NULL AND e.holding_team_id IS NOT s.team_id)
ON CONFLICT (project_id) DO UPDATE SET
	name = excluded.name, origins = excluded.origins, origin_kinds = excluded.origin_kinds, updated_at = excluded.updated_at,
	holding_team_id = COALESCE(excluded.holding_team_id, holding_team_id),
	claimed_at = COALESCE(excluded.claimed_at, claimed_at)`

	deleteOrphanedRegistryEntriesStmt = `DELETE FROM project_registry
WHERE cell_id = ? AND NOT EXISTS (SELECT 1 FROM projects p WHERE p.id = project_registry.project_id)`

	// listUnclaimedProjectsStmt pages a cell's projects that this database
	// holds and no team holds, oldest first, after a (created_at, project_id)
	// cursor. The join leaves out the entries of projects held elsewhere.
	listUnclaimedProjectsStmt = `SELECT r.project_id, r.created_at
FROM project_registry r
JOIN projects p ON p.id = r.project_id
WHERE r.cell_id = ? AND r.holding_team_id IS NULL AND r.created_at < ?
	AND (r.created_at, r.project_id) > (?, ?)
ORDER BY r.created_at, r.project_id
LIMIT ?`
)

type projectRegistryStatements struct{ statement }

func newProjectRegistryStatements(client queryExecutor) projectRegistryStatements {
	return projectRegistryStatements{statement{client: client}}
}

// PutProjectRegistryEntry implements [service.ProjectRegistryStatements].
func (s projectRegistryStatements) PutProjectRegistryEntry(ctx context.Context, entry *domain.ProjectRegistryEntry) error {
	patterns, kinds, err := encodeRegistryOrigins(entry.Origins)
	if err != nil {
		return err
	}
	var holdingTeam any
	if entry.HoldingTeamID != "" {
		holdingTeam = entry.HoldingTeamID
	}
	_, err = s.client.Exec(ctx, putProjectRegistryEntryStmt,
		entry.ProjectID, entry.CellID, holdingTeam, entry.Name, patterns, kinds,
		entry.CreatedAt.UnixNano(), entry.UpdatedAt.UnixNano(), nullUnixNano(entry.ClaimedAt))
	return wrapError(err)
}

// GetProjectRegistryEntry implements [service.ProjectRegistryStatements].
func (s projectRegistryStatements) GetProjectRegistryEntry(ctx context.Context, projectID string) (*domain.ProjectRegistryEntry, error) {
	rows, err := s.client.Query(ctx, getProjectRegistryEntryStmt, projectID)
	if err != nil {
		return nil, wrapError(err)
	}
	entry, err := collectExactlyOneRow(rows, scanProjectRegistryEntry)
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
		entries, err := collectRows(rows, scanProjectRegistryEntry)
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
		writtenRows, err := written.RowsAffected()
		if err != nil {
			return wrapError(err)
		}
		removedRows, err := removed.RowsAffected()
		if err != nil {
			return wrapError(err)
		}
		changed = writtenRows + removedRows
		return nil
	})
	return changed, err
}

// ListUnclaimedProjects implements [service.ProjectRegistryStatements].
func (s projectRegistryStatements) ListUnclaimedProjects(ctx context.Context, cellID string, createdBefore time.Time, after domain.UnclaimedProject, limit int) ([]domain.UnclaimedProject, error) {
	afterNano := int64(math.MinInt64)
	if !after.CreatedAt.IsZero() {
		afterNano = after.CreatedAt.UnixNano()
	}
	rows, err := s.client.Query(ctx, listUnclaimedProjectsStmt, cellID, createdBefore.UnixNano(), afterNano, after.ProjectID, limit)
	if err != nil {
		return nil, wrapError(err)
	}
	projects, err := collectRows(rows, func(rows *sql.Rows) (domain.UnclaimedProject, error) {
		var (
			project     domain.UnclaimedProject
			createdNano int64
		)
		if err := rows.Scan(&project.ProjectID, &createdNano); err != nil {
			return project, err
		}
		project.CreatedAt = timeFromUnixNano(createdNano)
		return project, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return projects, nil
}

func scanProjectRegistryEntry(rows *sql.Rows) (*domain.ProjectRegistryEntry, error) {
	var (
		entry                    domain.ProjectRegistryEntry
		holdingTeam              sql.NullString
		patterns, kinds          string
		createdNano, updatedNano int64
		claimedNano              sql.NullInt64
	)
	if err := rows.Scan(
		&entry.ProjectID, &entry.CellID, &holdingTeam, &entry.Name, &patterns, &kinds,
		&createdNano, &updatedNano, &claimedNano,
	); err != nil {
		return nil, err
	}
	var decodedPatterns, decodedKinds []string
	if err := json.Unmarshal([]byte(patterns), &decodedPatterns); err != nil {
		return nil, fmt.Errorf("decode the origins of project %s in the registry: %w", entry.ProjectID, err)
	}
	if err := json.Unmarshal([]byte(kinds), &decodedKinds); err != nil {
		return nil, fmt.Errorf("decode the origin kinds of project %s in the registry: %w", entry.ProjectID, err)
	}
	entry.Origins = domain.RegistryOrigins(decodedPatterns, decodedKinds)
	entry.HoldingTeamID = holdingTeam.String
	entry.CreatedAt = timeFromUnixNano(createdNano)
	entry.UpdatedAt = timeFromUnixNano(updatedNano)
	if claimedNano.Valid {
		claimed := timeFromUnixNano(claimedNano.Int64)
		entry.ClaimedAt = &claimed
	}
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
	patterns, kinds, err := encodeRegistryOrigins(origins)
	if err != nil {
		return err
	}
	_, err = s.client.Exec(ctx, updateProjectRegistrySummaryStmt, name, patterns, kinds, updatedAt.UnixNano(), projectID)
	return wrapError(err)
}

// ClaimProjectRegistryEntry implements [service.ProjectRegistryStatements].
func (s projectRegistryStatements) ClaimProjectRegistryEntry(ctx context.Context, projectID, teamID string, claimedAt time.Time) error {
	_, err := s.client.Exec(ctx, claimProjectRegistryEntryStmt, teamID, claimedAt.UnixNano(), projectID)
	return wrapError(err)
}

// DeleteProjectRegistryEntry implements [service.ProjectRegistryStatements].
func (s projectRegistryStatements) DeleteProjectRegistryEntry(ctx context.Context, projectID string) (bool, error) {
	res, err := s.client.Exec(ctx, deleteProjectRegistryEntryStmt, projectID)
	if err != nil {
		return false, wrapError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, wrapError(err)
	}
	return n > 0, nil
}

// encodeRegistryOrigins is origins as the two columns store them: JSON
// arrays of the patterns and of their kinds, in the same order, never null.
func encodeRegistryOrigins(origins []domain.Origin) (patterns, kinds string, err error) {
	encodedPatterns, err := json.Marshal(domain.OriginPatterns(origins))
	if err != nil {
		return "", "", fmt.Errorf("encode the origins of the registry entry: %w", err)
	}
	encodedKinds, err := json.Marshal(domain.OriginKinds(origins))
	if err != nil {
		return "", "", fmt.Errorf("encode the origin kinds of the registry entry: %w", err)
	}
	return string(encodedPatterns), string(encodedKinds), nil
}
