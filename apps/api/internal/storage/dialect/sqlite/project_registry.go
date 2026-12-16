package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
)

const (
	putProjectRegistryEntryStmt = `INSERT INTO project_registry
(project_id, cell_id, holding_team_id, name, origins, created_at, updated_at, claimed_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (project_id) DO UPDATE SET
	cell_id = excluded.cell_id, holding_team_id = excluded.holding_team_id, name = excluded.name,
	origins = excluded.origins, created_at = excluded.created_at, updated_at = excluded.updated_at,
	claimed_at = excluded.claimed_at`

	getProjectRegistryEntryStmt = `SELECT project_id, cell_id, holding_team_id, name, origins, created_at, updated_at, claimed_at
FROM project_registry WHERE project_id = ?`

	updateProjectRegistrySummaryStmt = `UPDATE project_registry SET name = ?, origins = ?, updated_at = ? WHERE project_id = ?`

	claimProjectRegistryEntryStmt = `UPDATE project_registry SET holding_team_id = ?, claimed_at = ? WHERE project_id = ?`

	deleteProjectRegistryEntryStmt = `DELETE FROM project_registry WHERE project_id = ?`
)

type projectRegistryStatements struct{ statement }

func newProjectRegistryStatements(client queryExecutor) projectRegistryStatements {
	return projectRegistryStatements{statement{client: client}}
}

// PutProjectRegistryEntry implements [service.ProjectRegistryStatements].
func (s projectRegistryStatements) PutProjectRegistryEntry(ctx context.Context, entry *domain.ProjectRegistryEntry) error {
	origins, err := encodeRegistryOrigins(entry.Origins)
	if err != nil {
		return err
	}
	var holdingTeam any
	if entry.HoldingTeamID != "" {
		holdingTeam = entry.HoldingTeamID
	}
	_, err = s.client.Exec(ctx, putProjectRegistryEntryStmt,
		entry.ProjectID, entry.CellID, holdingTeam, entry.Name, origins,
		entry.CreatedAt.UnixNano(), entry.UpdatedAt.UnixNano(), nullUnixNano(entry.ClaimedAt))
	return wrapError(err)
}

// GetProjectRegistryEntry implements [service.ProjectRegistryStatements].
func (s projectRegistryStatements) GetProjectRegistryEntry(ctx context.Context, projectID string) (*domain.ProjectRegistryEntry, error) {
	var (
		entry                    domain.ProjectRegistryEntry
		holdingTeam              sql.NullString
		origins                  string
		createdNano, updatedNano int64
		claimedNano              sql.NullInt64
	)
	if err := s.client.QueryRow(ctx, getProjectRegistryEntryStmt, projectID).Scan(
		&entry.ProjectID, &entry.CellID, &holdingTeam, &entry.Name, &origins,
		&createdNano, &updatedNano, &claimedNano,
	); err != nil {
		return nil, wrapError(err)
	}
	if err := json.Unmarshal([]byte(origins), &entry.Origins); err != nil {
		return nil, fmt.Errorf("decode the origins of project %s in the registry: %w", projectID, err)
	}
	entry.HoldingTeamID = holdingTeam.String
	entry.CreatedAt = timeFromUnixNano(createdNano)
	entry.UpdatedAt = timeFromUnixNano(updatedNano)
	if claimedNano.Valid {
		claimed := timeFromUnixNano(claimedNano.Int64)
		entry.ClaimedAt = &claimed
	}
	return &entry, nil
}

// UpdateProjectRegistrySummary implements [service.ProjectRegistryStatements].
func (s projectRegistryStatements) UpdateProjectRegistrySummary(ctx context.Context, projectID, name string, origins []string, updatedAt time.Time) error {
	encoded, err := encodeRegistryOrigins(origins)
	if err != nil {
		return err
	}
	_, err = s.client.Exec(ctx, updateProjectRegistrySummaryStmt, name, encoded, updatedAt.UnixNano(), projectID)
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

// encodeRegistryOrigins is origins as the column stores them: a JSON array,
// never null.
func encodeRegistryOrigins(origins []string) (string, error) {
	if origins == nil {
		origins = []string{}
	}
	encoded, err := json.Marshal(origins)
	if err != nil {
		return "", fmt.Errorf("encode the origins of the registry entry: %w", err)
	}
	return string(encoded), nil
}
