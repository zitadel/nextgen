package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	storageproject "github.com/zitadel/nextgen/internal/storage/project"
)

// The project registry (D94): every project the database knows. Statements on
// projects keep the entry of a project the database holds; these keep a
// control plane's entries for the projects its cells hold.
const (
	reserveProjectStmt = `INSERT INTO zitadel_nextgen.project_registry
	(project_id, name, origins, cell, jurisdiction, edge_cache, state, created_by)
VALUES ($1, $2, $3, $4, $5, $6, 'reserving', NULLIF($7, ''))
RETURNING created_at, updated_at`

	activateProjectStmt = `UPDATE zitadel_nextgen.project_registry
SET state = 'active', name = $2, origins = $3, updated_at = now()
WHERE project_id = $1 AND state = 'reserving'
RETURNING project_id, name, origins, cell, jurisdiction, edge_cache, state, COALESCE(created_by, ''), created_at, updated_at`

	abandonProjectReservationStmt = `UPDATE zitadel_nextgen.project_registry
SET state = 'abandoning', updated_at = now()
WHERE project_id = $1 AND state = 'reserving'`

	dropProjectReservationStmt = `DELETE FROM zitadel_nextgen.project_registry WHERE project_id = $1 AND state <> 'active'`

	unsettledProjectEntriesStmt = `SELECT project_id, name, origins, cell, jurisdiction, edge_cache, state, COALESCE(created_by, ''), created_at, updated_at
FROM zitadel_nextgen.project_registry
WHERE state <> 'active' AND created_at < $1
    AND ($2::text IS NULL OR (created_at, project_id) > ($3, $2::text))
ORDER BY created_at, project_id
LIMIT $4`

	getProjectEntryStmt = `SELECT project_id, name, origins, cell, jurisdiction, edge_cache, state, COALESCE(created_by, ''), created_at, updated_at
FROM zitadel_nextgen.project_registry WHERE project_id = $1`

	describeProjectEntryStmt = `UPDATE zitadel_nextgen.project_registry
SET name = $2, origins = $3, updated_at = now()
WHERE project_id = $1 AND state = 'active' AND cell <> ''
RETURNING project_id`

	entryOriginsStmt = `SELECT project_id, origins FROM zitadel_nextgen.project_registry WHERE project_id = ANY($1)`
)

type projectRegistryStatements struct{ statement }

func newProjectRegistryStatements(client queryExecutor) projectRegistryStatements {
	return projectRegistryStatements{statement: statement{client: client}}
}

var _ service.ProjectRegistryStatements = (*projectRegistryStatements)(nil)

// ReserveProject implements [service.ProjectRegistryStatements].
func (rs projectRegistryStatements) ReserveProject(ctx context.Context, entry *domain.ProjectEntry) error {
	if err := ensureManagedID(&entry.ProjectID, domain.PrefixProject); err != nil {
		return err
	}
	origins, err := storageproject.MarshalEntryOrigins(entry.Origins)
	if err != nil {
		return err
	}
	if entry.EdgeCache == "" {
		entry.EdgeCache = "jurisdiction"
	}
	if err := wrapError(rs.client.QueryRow(ctx, reserveProjectStmt,
		entry.ProjectID, entry.Name, origins, entry.Cell, entry.Jurisdiction, entry.EdgeCache, entry.CreatedBy,
	).Scan(&entry.CreatedAt, &entry.UpdatedAt)); err != nil {
		return err
	}
	entry.Origins = domain.NormalizeOrigins(entry.Origins)
	entry.State = domain.ProjectEntryReserving
	return nil
}

// ActivateProject implements [service.ProjectRegistryStatements].
func (rs projectRegistryStatements) ActivateProject(ctx context.Context, id, name string, origins []domain.Origin) (*domain.ProjectEntry, error) {
	encoded, err := storageproject.MarshalEntryOrigins(origins)
	if err != nil {
		return nil, err
	}
	rows, err := rs.client.Query(ctx, activateProjectStmt, id, name, encoded)
	if err != nil {
		return nil, wrapError(err)
	}
	entry, err := pgx.CollectExactlyOneRow(rows, scanProjectEntry)
	return entry, wrapError(err)
}

// AbandonProjectReservation implements [service.ProjectRegistryStatements].
func (rs projectRegistryStatements) AbandonProjectReservation(ctx context.Context, id string) (bool, error) {
	tag, err := rs.client.Exec(ctx, abandonProjectReservationStmt, id)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() > 0, nil
}

// DropProjectReservation implements [service.ProjectRegistryStatements].
func (rs projectRegistryStatements) DropProjectReservation(ctx context.Context, id string) (bool, error) {
	tag, err := rs.client.Exec(ctx, dropProjectReservationStmt, id)
	if err != nil {
		return false, wrapError(err)
	}
	return tag.RowsAffected() > 0, nil
}

// UnsettledProjectEntries implements [service.ProjectRegistryStatements].
func (rs projectRegistryStatements) UnsettledProjectEntries(ctx context.Context, before time.Time, after *domain.ProjectEntry, limit int) ([]*domain.ProjectEntry, error) {
	var afterID *string
	afterAt := before
	if after != nil {
		afterID, afterAt = &after.ProjectID, after.CreatedAt
	}
	rows, err := rs.client.Query(ctx, unsettledProjectEntriesStmt, before, afterID, afterAt, limit)
	if err != nil {
		return nil, wrapError(err)
	}
	entries, err := pgx.CollectRows(rows, scanProjectEntry)
	return entries, wrapError(err)
}

// GetProjectEntry implements [service.ProjectRegistryStatements].
func (rs projectRegistryStatements) GetProjectEntry(ctx context.Context, id string) (*domain.ProjectEntry, error) {
	rows, err := rs.client.Query(ctx, getProjectEntryStmt, id)
	if err != nil {
		return nil, wrapError(err)
	}
	entry, err := pgx.CollectExactlyOneRow(rows, scanProjectEntry)
	return entry, wrapError(err)
}

// DescribeProjectEntry implements [service.ProjectRegistryStatements].
func (rs projectRegistryStatements) DescribeProjectEntry(ctx context.Context, id, name string, origins []domain.Origin) error {
	encoded, err := storageproject.MarshalEntryOrigins(origins)
	if err != nil {
		return err
	}
	var described string
	return wrapError(rs.client.QueryRow(ctx, describeProjectEntryStmt, id, name, encoded).Scan(&described))
}

// hydrateEntryOrigins sets the origins of projects a cell holds from their
// registry entries.
func (rs projectRegistryStatements) hydrateEntryOrigins(ctx context.Context, projects []*domain.Project) error {
	ids := make([]string, len(projects))
	for i, p := range projects {
		ids[i] = p.ID
	}
	rows, err := rs.client.Query(ctx, entryOriginsStmt, ids)
	if err != nil {
		return wrapError(err)
	}
	defer rows.Close()
	byID := make(map[string][]domain.Origin, len(projects))
	for rows.Next() {
		var (
			id  string
			raw []byte
		)
		if err := rows.Scan(&id, &raw); err != nil {
			return wrapError(err)
		}
		origins, err := storageproject.UnmarshalEntryOrigins(raw)
		if err != nil {
			return err
		}
		byID[id] = origins
	}
	if err := rows.Err(); err != nil {
		return wrapError(err)
	}
	for _, p := range projects {
		if origins, ok := byID[p.ID]; ok {
			p.Origins = origins
		} else {
			p.Origins = []domain.Origin{}
		}
	}
	return nil
}

func scanProjectEntry(row pgx.CollectableRow) (*domain.ProjectEntry, error) {
	entry := new(domain.ProjectEntry)
	var (
		origins []byte
		state   string
	)
	if err := row.Scan(&entry.ProjectID, &entry.Name, &origins, &entry.Cell, &entry.Jurisdiction, &entry.EdgeCache,
		&state, &entry.CreatedBy, &entry.CreatedAt, &entry.UpdatedAt); err != nil {
		return nil, err
	}
	decoded, err := storageproject.UnmarshalEntryOrigins(origins)
	if err != nil {
		return nil, err
	}
	entry.Origins = decoded
	entry.State = domain.ProjectEntryState(state)
	return entry, nil
}
