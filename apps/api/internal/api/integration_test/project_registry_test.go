//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ADR 104 §11: the registry of projects follows every project of the cell, in
// the transaction that changes the project: created, renamed, deleted, and
// held by the team of the person who creates it.
func TestTheRegistryFollowsAProject(t *testing.T) {
	t.Parallel()
	stmts := harness.EnsureServiceDB(t).Statements()
	projects := harness.EnsureProjectService(t)

	project, err := projects.Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	entry, err := stmts.GetProjectRegistryEntry(t.Context(), project.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.DefaultCellID, entry.CellID)
	assert.Equal(t, project.Name, entry.Name)
	assert.Empty(t, entry.HoldingTeamID, "a project created without a person is held by no team")
	assert.Nil(t, entry.ClaimedAt)

	renamed := helpers.ProjectName()
	_, err = projects.Update(t.Context(), service.UpdateProjectRequest{ID: project.ID, Name: &renamed})
	require.NoError(t, err)
	entry, err = stmts.GetProjectRegistryEntry(t.Context(), project.ID)
	require.NoError(t, err)
	assert.Equal(t, renamed, entry.Name)

	require.NoError(t, projects.Delete(t.Context(), project.ID))
	_, err = stmts.GetProjectRegistryEntry(t.Context(), project.ID)
	require.ErrorIs(t, err, new(database.NoRowFoundError), "a deleted project leaves the registry")

	platformID := harness.EnsurePlatformProject(t).ID
	person := platformUser(t)
	team := harness.CreatePersonalTeam(t, platformID, person)
	owned, err := projects.CreateOwned(t.Context(), helpers.ProjectName(), nil, true, platformID, person, "", nil)
	require.NoError(t, err)
	entry, err = stmts.GetProjectRegistryEntry(t.Context(), owned.ID)
	require.NoError(t, err)
	assert.Equal(t, team.ID, entry.HoldingTeamID)
	assert.NotNil(t, entry.ClaimedAt)

	_, err = stmts.GetProjectRegistryEntry(t.Context(), domain.PlatformProjectID)
	require.ErrorIs(t, err, new(database.NoRowFoundError), "the platform project is no cell's")
}
