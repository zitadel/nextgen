package acceptance

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/gruntwork-io/terratest/modules/helm"
	"github.com/gruntwork-io/terratest/modules/k8s"
	"github.com/stretchr/testify/require"
)

const postgresRelease = "db"

// PostgresOption configures PostgreSQL installation.
type PostgresOption func(*postgresConfig)

type postgresConfig struct {
	tlsEnabled       bool
	tlsSecretName    string
	mutualTLS        bool
	postgresPassword string
	database         string
}

// WithPostgresTLS enables TLS for PostgreSQL with the given secret name.
func WithPostgresTLS(secretName string) PostgresOption {
	return func(c *postgresConfig) {
		c.tlsEnabled = true
		c.tlsSecretName = secretName
	}
}

// WithPostgresMutualTLS enables mutual TLS for PostgreSQL. The secret must
// contain ca.crt (for verifying client certs), tls.crt and tls.key.
func WithPostgresMutualTLS(secretName string) PostgresOption {
	return func(c *postgresConfig) {
		c.tlsEnabled = true
		c.tlsSecretName = secretName
		c.mutualTLS = true
	}
}

// WithPostgresDatabase sets the default database name created on init.
func WithPostgresDatabase(database string) PostgresOption {
	return func(c *postgresConfig) {
		c.database = database
	}
}

// WithPostgresPassword sets the postgres password.
func WithPostgresPassword(password string) PostgresOption {
	return func(c *postgresConfig) {
		c.postgresPassword = password
	}
}

// postgresChartPath returns the absolute path to the vendored PostgreSQL chart
// .tgz bundled under tests/acceptance/charts/.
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

// InstallPostgres installs PostgreSQL via Helm into the given namespace using
// a vendored Bitnami PostgreSQL chart. Persistence is disabled for test
// environments.
func InstallPostgres(t *testing.T, k *k8s.KubectlOptions, opts ...PostgresOption) {
	t.Helper()

	cfg := &postgresConfig{}
	for _, opt := range opts {
		opt(cfg)
	}

	values := map[string]string{
		"image.repository":                   "bitnamilegacy/postgresql",
		"volumePermissions.image.repository": "bitnamilegacy/os-shell",
		"metrics.image.repository":           "bitnamilegacy/postgres-exporter",
		"primary.persistence.enabled":        "false",
	}

	if cfg.tlsEnabled {
		values["tls.enabled"] = "true"
		values["tls.certificatesSecret"] = cfg.tlsSecretName
		values["tls.certFilename"] = "tls.crt"
		values["tls.certKeyFilename"] = "tls.key"
		values["volumePermissions.enabled"] = "true"
		if cfg.mutualTLS {
			values["tls.certCAFilename"] = "ca.crt"
			values["primary.pgHbaConfiguration"] = "hostssl all all all cert"
		}
	} else if cfg.postgresPassword == "" {
		values["primary.pgHbaConfiguration"] = "host all all all trust"
	}

	if cfg.database != "" {
		values["auth.database"] = cfg.database
	}

	if cfg.postgresPassword != "" {
		values["auth.postgresPassword"] = cfg.postgresPassword
	}

	options := &helm.Options{
		KubectlOptions: k,
		SetValues:      values,
		ExtraArgs: map[string][]string{
			"upgrade": {"--install", "--wait", "--timeout", "10m", "--hide-notes"},
		},
	}

	require.NoError(t, helm.UpgradeE(t, options, postgresChartPath(t), postgresRelease))
}
