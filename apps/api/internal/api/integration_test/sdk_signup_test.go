//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"go.zitadel.com/zitadel/v5"
)

// TestSDKSignup runs the sign-up code a developer writes with the Go SDK
// against the server: started several times at once for a new person, it
// leaves them one team, which they administer and which owns one project.
func TestSDKSignup(t *testing.T) {
	t.Parallel()
	platform := harness.EnsurePlatformProject(t)
	userID := platformUser(t)
	token := harness.AccessToken(t, harness.CreateActiveSession(t, platform.ID, userID), helpers.APIAudience,
		"user.read", "team.read", "team.write", "project.write")

	var mutex sync.Mutex
	var projects []zitadel.Project
	welcome := zitadel.OnSignup(func(ctx context.Context, s *zitadel.Signup) error {
		team, err := s.Teams.Create(ctx, zitadel.NewTeam{Name: s.Person.Name + "'s team"})
		if err != nil {
			return err
		}
		project, err := s.Projects.Create(ctx, zitadel.NewProject{Name: "My first project", Team: team})
		if err != nil {
			return err
		}
		mutex.Lock()
		defer mutex.Unlock()
		projects = append(projects, project)
		return nil
	})

	errs := make([]error, 5)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() {
			client, err := zitadel.New(harness.EnsureTestServer(t).URL, token)
			if err == nil {
				err = welcome(t.Context(), client)
			}
			errs[i] = err
		})
	}
	wg.Wait()
	for _, project := range projects {
		harness.CleanupProject(t, project.ID)
	}
	for _, err := range errs {
		require.NoError(t, err)
	}

	client, err := zitadel.New(harness.EnsureTestServer(t).URL, token)
	require.NoError(t, err)
	teams, err := client.Teams.List(t.Context())
	require.NoError(t, err)
	require.Len(t, teams, 1)
	cleanupPlatformTeam(t, platform.ID, teams[0].ID)
	assert.Equal(t, "admin", teams[0].Role)
	require.Len(t, projects, 1)
	assert.Equal(t, teams[0].ID, owningTeam(t, projects[0].ID))
}
