package main

import (
	"os"
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func stampCell(t *testing.T, id string) {
	t.Helper()
	old := buildCell
	buildCell = id
	t.Cleanup(func() { buildCell = old })
}

// TestTheLeadsFunctionRunsTheControlPlane: the cell NEXTGEN_PLATFORM_LEAD
// names (eu1 by default) leads; its control plane process serves no cell
// and leads nothing; a build without a stamped cell is not regional.
func TestTheLeadsFunctionRunsTheControlPlane(t *testing.T) {
	t.Setenv(launcherRoleVar, "")
	t.Setenv(platformLeadVar, "")
	t.Setenv("NEXTGEN_CELL_ID", "")
	stampCell(t, "eu1")
	assert.True(t, leadsPlatform(), "eu1 leads by default")
	stampCell(t, "us1")
	assert.False(t, leadsPlatform())
	t.Setenv(platformLeadVar, "us1")
	assert.True(t, leadsPlatform(), "the lead is a setting")

	t.Setenv(launcherRoleVar, platformRole)
	assert.Equal(t, "", cellID(), "the control plane serves no cell")
	assert.False(t, regional())
	assert.False(t, leadsPlatform())

	t.Setenv(launcherRoleVar, "")
	stampCell(t, "")
	t.Setenv("NEXTGEN_CELL_ID", "us1")
	assert.False(t, leadsPlatform(), "a cell named at runtime (Cloud Run) has a control plane of its own")
}

// TestTheControlPlaneRunsOnTheDeploymentsEnvironment: the deployment's
// environment as it came, with the role and its own port, and nothing the
// lead's cell set for itself.
func TestTheControlPlaneRunsOnTheDeploymentsEnvironment(t *testing.T) {
	env := platformEnv([]string{"PORT=3000", "CLOUD_DATABASE_URL=cp", launcherRoleVar + "=x", platformLocalURLVar + "=http://old"}, "PORT=4100")
	assert.ElementsMatch(t, []string{"CLOUD_DATABASE_URL=cp", launcherRoleVar + "=" + platformRole, "PORT=4100"}, env)
	assert.NotContains(t, platformEnv([]string{platformLeadVar + "=eu1"}), platformLeadVar+"=eu1", "the control plane beside the lead's cell has no lead path to strip")
}

// TestALeadWithoutItsCellRunsTheControlPlaneAlone: a deployment without cell
// databases (production before cells) keeps a control plane: the lead's
// function becomes it, and the other region's function sends it everything.
func TestALeadWithoutItsCellRunsTheControlPlaneAlone(t *testing.T) {
	for _, k := range []string{"CLOUD_EU1_DATABASE_URL", "CLOUD_EU1_MIGRATOR_DATABASE_URL", "CLOUD_US1_DATABASE_URL", "CLOUD_US1_MIGRATOR_DATABASE_URL", "NEXTGEN_CELLS", "NEXTGEN_CELL_ID", launcherRoleVar, platformLeadVar} {
		t.Setenv(k, "")
	}
	stampCell(t, "eu1")
	require.NoError(t, settleCell())
	assert.True(t, isPlatformProcess())
	assert.False(t, besideCell())
	assert.Equal(t, "", cellID())
	assert.Equal(t, "eu1", os.Getenv(platformLeadVar), "the control plane strips the lead's path")
	assert.Empty(t, os.Getenv("NEXTGEN_CELL_ID"))
	assert.False(t, leadsPlatform(), "nothing to start beside it")

	t.Setenv(launcherRoleVar, "")
	stampCell(t, "us1")
	assert.ErrorIs(t, settleCell(), errCellNotProvisioned, "another region's function forwards (serveNotProvisioned)")
}

// TestTheLeadMustBeACellID: the lead becomes a path segment.
func TestTheLeadMustBeACellID(t *testing.T) {
	for _, bad := range []string{"EU1", "eu1/cp", "../x", "eu-1"} {
		t.Setenv(platformLeadVar, bad)
		assert.Error(t, checkLead(), bad)
	}
	t.Setenv(platformLeadVar, "us1")
	assert.NoError(t, checkLead())
}

// TestTheControlPlaneBesideACellHasItsOwnDataDirectory: both processes write
// their config into their data directory.
func TestTheControlPlaneBesideACellHasItsOwnDataDirectory(t *testing.T) {
	assert.Equal(t, defaultDataDir+"-platform", platformDataDir(nil))
	assert.Equal(t, "/data/x-platform", platformDataDir([]string{"NEXTGEN_SERVER_DATA_DIR=/data/x/"}))
}

// TestTheControlPlaneBesideACellListensOnLoopbackWithHalfTheMemory: the lead's
// function runs two servers; each takes half the memory one would, and the
// control plane is reachable only from the cell beside it.
func TestTheControlPlaneBesideACellListensOnLoopbackWithHalfTheMemory(t *testing.T) {
	original := systemMemory
	runtimeLimit := debug.SetMemoryLimit(-1)
	t.Cleanup(func() {
		systemMemory = original
		debug.SetMemoryLimit(runtimeLimit)
	})
	systemMemory = func() (uint64, error) { return 2 << 30, nil }

	setLauncherEnv(t, t.TempDir())
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("PORT", "4100")
	t.Setenv(launcherRoleVar, platformRole)
	stampCell(t, "eu1")
	_, err := prepareServer(nil)
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1:4100", os.Getenv("NEXTGEN_SERVER_ADDRESS"))
	assert.Equal(t, "966367638", os.Getenv("GOMEMLIMIT"), "45% of 2 GiB")
}
