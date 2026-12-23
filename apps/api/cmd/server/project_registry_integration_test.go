//go:build sqlite_integration

package server

import (
	"context"
	"crypto/rand"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// An `all` server started on the database of a release that kept no registry
// of projects lists its people's projects, and goes on finding the ones that
// release creates while both serve.
func TestAnUpgradedServerListsTheProjectsOfAnEarlierRelease(t *testing.T) {
	ctx := t.Context()
	env := map[string]string{
		"NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT": "true",
		"NEXTGEN_SERVER_DATA_DIR":            t.TempDir(),
	}
	before, _ := startRole(t, env)
	ada := signUp(t, before)
	// claimed is a project as the earlier release left it: an id that names
	// no cell, the grant of the team that holds it, and no registry entry.
	claimed := func(t *testing.T) string {
		t.Helper()
		id := "proj_" + rand.Text()
		require.NoError(t, before.db.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
			if err := tx.Statements().CreateProject(ctx, &domain.Project{ID: id, Name: "earlier " + id, Origins: []domain.Origin{}}); err != nil {
				return err
			}
			return tx.Statements().CreatePlatformGrant(ctx, domain.NewClaimTeamAssignment(id, ada.teamID))
		}))
		return id
	}
	upgraded := claimed(t)

	after, server := startRole(t, env)
	listed := func() map[string]any {
		got := withCookie(t, server, http.MethodGet, "/api/v1/platform/users/me/projects", ada.cookie, "")
		require.Equal(t, http.StatusOK, got.status, got.body)
		teams := map[string]any{}
		projects, _ := got.body["projects"].([]any)
		for _, item := range projects {
			project := item.(map[string]any)
			teams[project["id"].(string)] = project["team_id"]
		}
		return teams
	}
	assert.Equal(t, map[string]any{upgraded: ada.teamID}, listed())

	during := claimed(t)
	now := time.Now()
	_, err := after.db.Statements().SetPeriodic(ctx, service.JobNameProjectRegistryReconcile,
		service.ProjectRegistryReconcilePeriod, domain.PeriodicOpts{RunAt: &now})
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		_, err := after.jobs.RunDueOnce(ctx, 10)
		require.NoError(t, err)
		return len(listed()) == 2
	}, 20*time.Second, 200*time.Millisecond, "the job records what the earlier release created since")
	assert.Equal(t, ada.teamID, listed()[during])
}
