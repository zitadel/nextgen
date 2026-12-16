package postgres

import (
	"context"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
)

const (
	putProjectRegistryEntryStmt = `INSERT INTO zitadel_nextgen.project_registry
(project_id, cell_id, holding_team_id, name, origins, created_at, updated_at, claimed_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (project_id) DO UPDATE SET
	cell_id = EXCLUDED.cell_id, holding_team_id = EXCLUDED.holding_team_id, name = EXCLUDED.name,
	origins = EXCLUDED.origins, created_at = EXCLUDED.created_at, updated_at = EXCLUDED.updated_at,
	claimed_at = EXCLUDED.claimed_at`

	getProjectRegistryEntryStmt = `SELECT project_id, cell_id, holding_team_id, name, origins, created_at, updated_at, claimed_at
FROM zitadel_nextgen.project_registry WHERE project_id = $1`

	updateProjectRegistrySummaryStmt = `UPDATE zitadel_nextgen.project_registry
SET name = $2, origins = $3, updated_at = $4 WHERE project_id = $1`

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
		entry.ProjectID, entry.CellID, emptyAsNull(entry.HoldingTeamID), entry.Name, registryOrigins(entry.Origins),
		entry.CreatedAt, entry.UpdatedAt, entry.ClaimedAt)
	return wrapError(err)
}

// GetProjectRegistryEntry implements [service.ProjectRegistryStatements].
func (s projectRegistryStatements) GetProjectRegistryEntry(ctx context.Context, projectID string) (*domain.ProjectRegistryEntry, error) {
	var (
		entry       domain.ProjectRegistryEntry
		holdingTeam *string
	)
	if err := s.client.QueryRow(ctx, getProjectRegistryEntryStmt, projectID).Scan(
		&entry.ProjectID, &entry.CellID, &holdingTeam, &entry.Name, &entry.Origins,
		&entry.CreatedAt, &entry.UpdatedAt, &entry.ClaimedAt,
	); err != nil {
		return nil, wrapError(err)
	}
	if holdingTeam != nil {
		entry.HoldingTeamID = *holdingTeam
	}
	return &entry, nil
}

// UpdateProjectRegistrySummary implements [service.ProjectRegistryStatements].
func (s projectRegistryStatements) UpdateProjectRegistrySummary(ctx context.Context, projectID, name string, origins []string, updatedAt time.Time) error {
	_, err := s.client.Exec(ctx, updateProjectRegistrySummaryStmt, projectID, name, registryOrigins(origins), updatedAt)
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

// registryOrigins is origins as the NOT NULL column takes them: never nil.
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
