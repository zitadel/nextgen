package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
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
}
