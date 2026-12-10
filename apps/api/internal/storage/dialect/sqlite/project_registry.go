package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	storageproject "github.com/zitadel/nextgen/internal/storage/project"
)

// The project registry (D94); see the postgres peer. A SQLite server holds
// every project it knows, so only the statement contract tests write entries
// for projects a cell holds.
const (
	reserveProjectStmt = `INSERT INTO project_registry
	(project_id, name, origins, cell, jurisdiction, edge_cache, state, created_by, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, 'reserving', NULLIF(?, ''), ?, ?)`

	activateProjectStmt = `UPDATE project_registry
SET state = 'active', name = ?, origins = ?, updated_at = ?
WHERE project_id = ? AND state = 'reserving'
RETURNING project_id, name, origins, cell, jurisdiction, edge_cache, state, COALESCE(created_by, ''), created_at, updated_at`

	abandonProjectReservationStmt = `UPDATE project_registry SET state = 'abandoning', updated_at = ?
WHERE project_id = ? AND state = 'reserving'`

	dropProjectReservationStmt = `DELETE FROM project_registry WHERE project_id = ? AND state <> 'active'`

	unsettledProjectEntriesStmt = `SELECT project_id, name, origins, cell, jurisdiction, edge_cache, state, COALESCE(created_by, ''), created_at, updated_at
FROM project_registry
WHERE state <> 'active' AND created_at < ?
    AND (? IS NULL OR (created_at, project_id) > (?, ?))
ORDER BY created_at, project_id
LIMIT ?`

	getProjectEntryStmt = `SELECT project_id, name, origins, cell, jurisdiction, edge_cache, state, COALESCE(created_by, ''), created_at, updated_at
FROM project_registry WHERE project_id = ?`

	describeProjectEntryStmt = `UPDATE project_registry SET name = ?, origins = ?, updated_at = ?
WHERE project_id = ? AND state = 'active' AND cell <> ''
RETURNING project_id`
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
	now := nowUnixNano()
	if _, err := rs.client.Exec(ctx, reserveProjectStmt,
		entry.ProjectID, entry.Name, string(origins), entry.Cell, entry.Jurisdiction, entry.EdgeCache, entry.CreatedBy, now, now,
	); err != nil {
		return wrapError(err)
	}
	entry.Origins = domain.NormalizeOrigins(entry.Origins)
	entry.State = domain.ProjectEntryReserving
	entry.CreatedAt = timeFromUnixNano(now)
	entry.UpdatedAt = entry.CreatedAt
	return nil
}

// ActivateProject implements [service.ProjectRegistryStatements].
func (rs projectRegistryStatements) ActivateProject(ctx context.Context, id, name string, origins []domain.Origin) (*domain.ProjectEntry, error) {
	encoded, err := storageproject.MarshalEntryOrigins(origins)
	if err != nil {
		return nil, err
	}
	rows, err := rs.client.Query(ctx, activateProjectStmt, name, string(encoded), nowUnixNano(), id)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	entry, err := collectExactlyOneRow(rows, scanProjectEntry)
	return entry, wrapError(err)
}

// AbandonProjectReservation implements [service.ProjectRegistryStatements].
func (rs projectRegistryStatements) AbandonProjectReservation(ctx context.Context, id string) (bool, error) {
	return rs.changed(rs.client.Exec(ctx, abandonProjectReservationStmt, nowUnixNano(), id))
}

// DropProjectReservation implements [service.ProjectRegistryStatements].
func (rs projectRegistryStatements) DropProjectReservation(ctx context.Context, id string) (bool, error) {
	return rs.changed(rs.client.Exec(ctx, dropProjectReservationStmt, id))
}

func (projectRegistryStatements) changed(res sql.Result, err error) (bool, error) {
	if err != nil {
		return false, wrapError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, wrapError(err)
	}
	return n > 0, nil
}

// UnsettledProjectEntries implements [service.ProjectRegistryStatements].
func (rs projectRegistryStatements) UnsettledProjectEntries(ctx context.Context, before time.Time, after *domain.ProjectEntry, limit int) ([]*domain.ProjectEntry, error) {
	var afterID *string
	afterAt := before.UTC().UnixNano()
	if after != nil {
		afterID, afterAt = &after.ProjectID, after.CreatedAt.UTC().UnixNano()
	}
	rows, err := rs.client.Query(ctx, unsettledProjectEntriesStmt, before.UTC().UnixNano(), afterID, afterAt, afterID, limit)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	entries, err := collectRows(rows, scanProjectEntry)
	return entries, wrapError(err)
}

// GetProjectEntry implements [service.ProjectRegistryStatements].
func (rs projectRegistryStatements) GetProjectEntry(ctx context.Context, id string) (*domain.ProjectEntry, error) {
	rows, err := rs.client.Query(ctx, getProjectEntryStmt, id)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	entry, err := collectExactlyOneRow(rows, scanProjectEntry)
	return entry, wrapError(err)
}

// DescribeProjectEntry implements [service.ProjectRegistryStatements].
func (rs projectRegistryStatements) DescribeProjectEntry(ctx context.Context, id, name string, origins []domain.Origin) error {
	encoded, err := storageproject.MarshalEntryOrigins(origins)
	if err != nil {
		return err
	}
	var described string
	return wrapError(rs.client.QueryRow(ctx, describeProjectEntryStmt, name, string(encoded), nowUnixNano(), id).Scan(&described))
}

func scanProjectEntry(rows *sql.Rows) (*domain.ProjectEntry, error) {
	entry := new(domain.ProjectEntry)
	var (
		origins              string
		state                string
		createdNano, updNano int64
	)
	if err := rows.Scan(&entry.ProjectID, &entry.Name, &origins, &entry.Cell, &entry.Jurisdiction, &entry.EdgeCache,
		&state, &entry.CreatedBy, &createdNano, &updNano); err != nil {
		return nil, err
	}
	decoded, err := storageproject.UnmarshalEntryOrigins([]byte(origins))
	if err != nil {
		return nil, err
	}
	entry.Origins = decoded
	entry.State = domain.ProjectEntryState(state)
	entry.CreatedAt = timeFromUnixNano(createdNano)
	entry.UpdatedAt = timeFromUnixNano(updNano)
	return entry, nil
}
