package main

import (
	"os"
	"runtime/debug"
	"strings"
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
// environment as it came, with the role and what is its own, and nothing
// the lead's cell set for itself.
func TestTheControlPlaneRunsOnTheDeploymentsEnvironment(t *testing.T) {
	env := platformEnv([]string{"PORT=3000", "CLOUD_DATABASE_URL=cp", launcherRoleVar + "=x"}, "PORT=4100")
	assert.ElementsMatch(t, []string{"CLOUD_DATABASE_URL=cp", launcherRoleVar + "=" + platformRole, "PORT=4100"}, env)
	assert.NotContains(t, platformEnv([]string{platformLeadVar + "=eu1"}), platformLeadVar+"=eu1", "the control plane beside the lead's cell has no lead path to strip")
}

// TestOnlyServingRunsTheControlPlaneBeside: the build steps run the control
// plane's own step instead (runPlatformStep).
func TestOnlyServingRunsTheControlPlaneBeside(t *testing.T) {
	assert.True(t, servingArgs(nil))
	assert.True(t, servingArgs([]string{"server", "--seed=false"}))
	for _, step := range []string{"migrate", "seed", "drop-preview"} {
		assert.False(t, servingArgs([]string{step}), step)
	}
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
	assert.NotEqual(t, platformRole, os.Getenv(launcherRoleVar))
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

// TestTheControlPlaneBesideACellIsRenderedFromTheDeploymentsEnvironment:
// the lead renders the control plane's configuration into its own data
// directory, under the control plane's role, then gives the cell its
// environment back. One process takes the function's whole memory share.
func TestTheControlPlaneBesideACellIsRenderedFromTheDeploymentsEnvironment(t *testing.T) {
	original := systemMemory
	runtimeLimit := debug.SetMemoryLimit(-1)
	t.Cleanup(func() {
		systemMemory = original
		debug.SetMemoryLimit(runtimeLimit)
	})
	systemMemory = func() (uint64, error) { return 2 << 30, nil }

	dir := t.TempDir()
	setLauncherEnv(t, dir)
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("PORT", "4100")
	t.Setenv("GOMEMLIMIT", "")
	t.Setenv(launcherRoleVar, "")
	stampCell(t, "eu1")
	before := os.Environ()
	b, err := prepareBeside(before)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(b.ConfigPath, platformDataDir(before)+"/"), b.ConfigPath)
	assert.Contains(t, b.Env, launcherRoleVar+"="+platformRole)
	assert.Contains(t, b.Env, "GOMEMLIMIT=1932735276", "90% of 2 GiB: one process")
	assert.ElementsMatch(t, before, os.Environ(), "the cell's environment is back")
	assert.Equal(t, "eu1", cellID())
}

// TestARegionWithACopyAnswersPlatformReads: every cell's function but the
// lead's runs the control plane's read side, when the deployment names the
// region's copy of the control plane's database and does not keep platform
// reads on the lead.
func TestARegionWithACopyAnswersPlatformReads(t *testing.T) {
	const copyDSN = "postgres://cell_reader@copy.us.example:5432/postgres?sslmode=require"
	t.Setenv(launcherRoleVar, "")
	t.Setenv(platformLeadVar, "")
	t.Setenv(platformReadsVar, "")
	t.Setenv("NEXTGEN_CELL_ID", "")
	t.Setenv("NEXTGEN_CELL_PLATFORM_DSN", "")
	t.Setenv("CLOUD_US1_PLATFORM_DSN", "")
	t.Setenv("CLOUD_EU1_PLATFORM_DSN", copyDSN)

	stampCell(t, "us1")
	assert.False(t, readsPlatform(), "no copy named for us1")
	t.Setenv("CLOUD_US1_PLATFORM_DSN", copyDSN)
	assert.True(t, readsPlatform())
	assert.Equal(t, copyDSN, platformCopyDSN())

	t.Setenv(platformReadsVar, "Lead")
	assert.False(t, readsPlatform(), "the deployment keeps platform reads on the lead")
	t.Setenv(platformReadsVar, "")

	stampCell(t, "eu1")
	assert.False(t, readsPlatform(), "the lead runs the control plane itself")
	t.Setenv(platformLeadVar, "us1")
	assert.True(t, readsPlatform(), "eu1 once us1 leads")

	t.Setenv(launcherRoleVar, platformRole)
	assert.False(t, readsPlatform(), "the control plane's own process")
	t.Setenv(launcherRoleVar, "")
	stampCell(t, "")
	assert.False(t, readsPlatform(), "a build without a stamped cell")
}

// TestTheReadSideIsRenderedOverTheRegionsCopy: the control plane's
// configuration, as the lead renders it, with the region's copy as its
// database (a preview's branch database swapped in), and the cell's
// environment back afterwards.
func TestTheReadSideIsRenderedOverTheRegionsCopy(t *testing.T) {
	original := systemMemory
	runtimeLimit := debug.SetMemoryLimit(-1)
	t.Cleanup(func() {
		systemMemory = original
		debug.SetMemoryLimit(runtimeLimit)
	})
	systemMemory = func() (uint64, error) { return 2 << 30, nil }

	const copyDSN = "postgres://cell_reader@copy.us.example:5432/postgres?sslmode=require"
	dir := t.TempDir()
	setLauncherEnv(t, dir)
	t.Setenv("VERCEL_ENV", "preview")
	t.Setenv("VERCEL_GIT_COMMIT_REF", "feature/regional-reads")
	t.Setenv("CLOUD_DATABASE_URL", "postgres://serving@writer.eu.example:5432/postgres?sslmode=require")
	t.Setenv("CLOUD_DATABASE_POOLER", "none")
	t.Setenv("CLOUD_US1_PLATFORM_DSN", copyDSN)
	t.Setenv("NEXTGEN_CELLS", "eu1,us1")
	t.Setenv("PORT", "4100")
	t.Setenv(launcherRoleVar, "")
	t.Setenv(platformLeadVar, "")
	stampCell(t, "us1")
	name, err := previewDatabaseName("feature/regional-reads")
	require.NoError(t, err)

	before := os.Environ()
	b, err := prepareReader(before, platformCopyDSN())
	require.NoError(t, err)
	assert.True(t, b.Reader)
	assert.True(t, strings.HasPrefix(b.ConfigPath, platformDataDir(before)+"/"), b.ConfigPath)
	assert.Contains(t, b.Env, launcherRoleVar+"="+platformRole)
	var database, directory string
	for _, kv := range b.Env {
		if v, ok := strings.CutPrefix(kv, "NEXTGEN_DATABASE_POSTGRES="); ok {
			database = v
		}
		if v, ok := strings.CutPrefix(kv, "NEXTGEN_CELL_DIRECTORY_DSN="); ok {
			directory = v
		}
	}
	assert.True(t, strings.HasPrefix(database, "postgres://cell_reader@copy.us.example:5432/"+name+"?"), "the branch's database on the region's copy: %s", database)
	assert.Equal(t, database, directory, "the read side reads the directory from the copy too")
	assert.ElementsMatch(t, before, os.Environ(), "the cell's environment is back")
	assert.Equal(t, "us1", cellID())
}
