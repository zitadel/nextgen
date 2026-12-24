package support

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/gruntwork-io/terratest/modules/helm"
	"github.com/stretchr/testify/require"

	testsupport "github.com/zitadel/nextgen/packages/helm/tests/support"
)

// postgresChartPath returns the absolute path to the vendored PostgreSQL chart
// .tgz bundled under tests/smoke/support/charts/.
func postgresChartPath(t *testing.T) string {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("failed to determine caller info for chart path resolution")
	}
	absPath, err := filepath.Abs(filepath.Join(filepath.Dir(filename), "charts", "postgresql-18.5.23.tgz"))
	require.NoError(t, err)
	return absPath
}

// WithPostgres installs a lightweight Bitnami PostgreSQL release named "db"
// into the test environment's namespace. It disables persistence and
// authentication so databases are ephemeral and trust-authenticated. The
// "zitadel" database is pre-created because DSN-mode init expects it to exist.
func WithPostgres(t *testing.T, env *testsupport.Env) {
	t.Helper()

	helmOptions := &helm.Options{
		KubectlOptions: env.Kube,
		SetValues: map[string]string{
			"image.repository":                   "bitnamilegacy/postgresql",
			"volumePermissions.image.repository": "bitnamilegacy/os-shell",
			"auth.database":                      "zitadel",
		},
		ExtraArgs: map[string][]string{
			"upgrade": {
				"--install",
				"--hide-notes",
				"--set-string", "primary.persistence.enabled=false",
				"--set-string", "primary.pgHbaConfiguration=host all all all trust",
				"--set-string", "primary.extendedConfiguration=max_connections = 500",
			},
		},
	}

	require.NoError(t, helm.UpgradeE(t, helmOptions, postgresChartPath(t), "db"))
}
