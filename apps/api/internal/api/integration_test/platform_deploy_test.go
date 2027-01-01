//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/errgroup"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	platformbootstrap "github.com/zitadel/nextgen/internal/bootstrap/platform"
	"github.com/zitadel/nextgen/internal/domain"
)

// TestPlatformProjectSignsInFromTheConsole bootstraps the platform project as
// the server does on start, twice, and signs in to it from the console's
// origin the way the console does.
func TestPlatformProjectSignsInFromTheConsole(t *testing.T) {
	projects := harness.EnsureProjectService(t)
	require.NoError(t, platformbootstrap.Ensure(t.Context(), projects, harness.EnsureServiceDB(t), true))
	// The platform project is outside any test's own project, so this test
	// removes it (internal/AGENTS.md).
	t.Cleanup(func() {
		_, _ = harness.EnsureServiceDB(t).Statements().DeleteProjectByID(context.Background(), domain.PlatformProjectID)
	})
	builtAt := time.Now()
	deploy := func() error {
		return platformbootstrap.EnsureDeployed(t.Context(), helpers.BuiltinSchemaBaseURL, builtAt,
			helpers.ConsoleOrigin, platformbootstrap.OAuth{}, projects, harness.EnsureReleaseService(t), harness.EnsureDeploymentService(t))
	}
	served := func() []domain.OriginDeployment {
		t.Helper()
		read, err := harness.EnsureServiceDB(t).Statements().GetNewestPerOrigin(t.Context(), domain.PlatformProjectID,
			[]string{helpers.ConsoleOrigin})
		require.NoError(t, err)
		return read
	}

	// Replicas that start together race on an empty project: on a serverless
	// platform a cold burst brings up one per request. Each can mint its own copy
	// of the schema, so the next start settles on the newest.
	var starts errgroup.Group
	for range 4 {
		starts.Go(deploy)
	}
	require.NoError(t, starts.Wait())
	require.Len(t, served(), 1, "the console origin is served")
	require.NoError(t, deploy())
	settled := served()
	require.NoError(t, deploy())
	assert.Equal(t, settled, served(), "a restart that changes nothing deploys nothing")

	console := visitorAt(domain.PlatformProjectID, helpers.ConsoleOrigin)
	attempt := console.start(t, map[string]any{}).AttemptID.Value
	console.refused(t, console.verifyPath(attempt), map[string]any{"identifier": "nobody@example.test", "password": "a guess"},
		http.StatusForbidden, "sign_in.refused")
}
