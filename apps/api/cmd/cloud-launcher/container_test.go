package main

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// auroraURL is a container's database: Aurora's writer, reached directly.
const auroraURL = "postgresql://nextgen_app:secret@nextgen-aws-test.cluster-abc.eu-central-1.rds.amazonaws.com:5432/zitadel?sslmode=verify-full"

// setContainerEnv is what the ECS task definition of the AWS test sets.
func setContainerEnv(t *testing.T, dataDir string) {
	t.Helper()
	setLauncherEnv(t, dataDir)
	t.Setenv("CRON_SECRET", "")
	t.Setenv("CLOUD_RUNTIME", "container")
	t.Setenv("CLOUD_ENVIRONMENT", "aws-test")
	t.Setenv("AWS_REGION", "eu-central-1")
	t.Setenv("NEXTGEN_SERVER_PUBLIC_BASE", "https://aws.zitadel.com")
	t.Setenv("CLOUD_DATABASE_URL", auroraURL)
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", auroraURL)
}

func TestContainerServesLikeALongRunningServer(t *testing.T) {
	dataDir := t.TempDir()
	setContainerEnv(t, dataDir)

	args, err := prepareServer(nil)
	require.NoError(t, err)

	assert.Equal(t, []string{"server", "--config", filepath.Join(dataDir, configFile), "--seed=false"}, args,
		"the pre-deploy task migrated and seeded; the task only serves")
	assert.Equal(t, "true", os.Getenv("NEXTGEN_SERVER_CONSOLE_ENABLED"), "the image builds the console in")
	assert.Equal(t, "/console", os.Getenv("NEXTGEN_SERVER_CONSOLE_PATH"))
	assert.Equal(t, "x-amz-cf-id", os.Getenv("NEXTGEN_SERVER_REQUEST_ID_HEADER"), "the ID CloudFront's logs show")
	assert.Equal(t, "0", os.Getenv("NEXTGEN_SERVER_IDLE_TIMEOUT"), "the load balancer closes idle connections, never the server")
	assert.Empty(t, os.Getenv("NEXTGEN_EVENTS_REQUEST_FLUSH_WAIT"), "a container writes the audit event after the response")
	assert.Equal(t, "https://aws.zitadel.com", os.Getenv("NEXTGEN_SERVER_PUBLIC_BASE"))
	assert.Equal(t, "", os.Getenv("NEXTGEN_SERVER_CONSOLE_ORIGINS"), "no Vercel URL becomes a console origin")
	assert.Empty(t, os.Getenv("GOMEMLIMIT"), "the server reads the task's cgroup limit itself")

	raw, err := os.ReadFile(filepath.Join(dataDir, configFile))
	require.NoError(t, err)
	var config map[string]any
	require.NoError(t, yaml.Unmarshal(raw, &config))
	assert.NotContains(t, config, "events", "no trigger secret: the server purges audit events itself")
	assert.NotContains(t, config, "jobs", "no trigger secret: the server drains due jobs itself")

	served, err := url.Parse(os.Getenv("NEXTGEN_DATABASE_POSTGRES"))
	require.NoError(t, err)
	assert.Equal(t, "16", served.Query().Get("pool_max_conns"), "one pool per long-lived task")
	assert.Equal(t, "cache_describe", served.Query().Get("default_query_exec_mode"))
}

func TestContainerExportsEverySignalUnderItsEnvironmentName(t *testing.T) {
	setContainerEnv(t, t.TempDir())
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "https://api.axiom.co")

	_, err := prepareServer(nil)
	require.NoError(t, err)

	assert.Equal(t, "http", os.Getenv("NEXTGEN_INSTRUMENTATION_LOG_EXPORTER_TYPE"), "a container has no log drain")
	assert.Equal(t, "http", os.Getenv("NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_TYPE"))
	attrs := os.Getenv("OTEL_RESOURCE_ATTRIBUTES")
	assert.Contains(t, attrs, "deployment.environment.name=aws-test")
	assert.NotContains(t, attrs, "production", "a test environment never shows up as production")
	assert.Contains(t, attrs, "cloud.region=eu-central-1")
	assert.Empty(t, os.Getenv("NEXTGEN_INSTRUMENTATION_TRACE_TRUST_REMOTE_SPANS"), "CloudFront starts no trace a client could not forge")
	assert.Empty(t, os.Getenv("NEXTGEN_INSTRUMENTATION_IDLE_FLUSH"), "a container is never paused")
	assert.Empty(t, os.Getenv("OTEL_EXPORTER_OTLP_TIMEOUT"))
	assert.Equal(t, "true", os.Getenv("NEXTGEN_INSTRUMENTATION_LOG_ERRORS_STACK_TRACE"))
}

func TestContainerMigratesItsDatabaseInPlaceFromAnyBranch(t *testing.T) {
	calls := stubEnsureDatabase(t)
	setContainerEnv(t, t.TempDir())
	t.Setenv("VERCEL_GIT_COMMIT_REF", "aws-test")

	_, err := prepareMigration(nil)
	require.NoError(t, err, "the pipeline decides what deploys; the direct port is fine for one bounded pool")

	assert.Empty(t, *calls, "a container creates no preview database")
	assert.Equal(t, auroraURL, os.Getenv("NEXTGEN_DATABASE_POSTGRES"))
}

func TestContainerSeedsItsDatabase(t *testing.T) {
	dataDir := t.TempDir()
	locked := stubSeedLock(t)
	executed := stubExecuteServer(t, nil)
	setContainerEnv(t, dataDir)

	require.NoError(t, runSeed())

	assert.Equal(t, [][]string{{"seed", "--config", filepath.Join(dataDir, configFile)}}, *executed)
	assert.Equal(t, []string{auroraURL}, *locked)
}

func TestContainerRefusesAnIncompleteConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, key, value, want string
	}{
		{"no public base", "NEXTGEN_SERVER_PUBLIC_BASE", "", "NEXTGEN_SERVER_PUBLIC_BASE"},
		{"no environment name", "CLOUD_ENVIRONMENT", "", "CLOUD_ENVIRONMENT"},
		{"a cron secret", "CRON_SECRET", testCronSecret, "CRON_SECRET must not be set"},
		{"no database", "CLOUD_DATABASE_URL", "", "CLOUD_DATABASE_URL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setContainerEnv(t, t.TempDir())
			t.Setenv(tc.key, tc.value)

			_, err := prepareServer(nil)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}

func TestContainerRuntimeIsOptIn(t *testing.T) {
	for _, value := range []string{"", "vercel", "containers"} {
		t.Setenv("CLOUD_RUNTIME", value)
		assert.False(t, containerRuntime(), value)
	}
	t.Setenv("CLOUD_RUNTIME", " Container ")
	assert.True(t, containerRuntime())
	assert.Equal(t, "production", deploymentEnv(), "a container deploys one database, in place")
	t.Setenv("CLOUD_ENVIRONMENT", "aws-test")
	assert.Equal(t, "aws-test", describeEnv(deploymentEnv()), "the logs name the environment, not production")
}

func TestContainerBuildsItsDatabaseURLsFromAuroraParts(t *testing.T) {
	setContainerEnv(t, t.TempDir())
	t.Setenv("CLOUD_DATABASE_URL", "")
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", "")
	t.Setenv("CLOUD_DATABASE_HOST", "nextgen-aws-test.cluster-abc.eu-central-1.rds.amazonaws.com")
	t.Setenv("CLOUD_DATABASE_NAME", "zitadel")
	t.Setenv("CLOUD_DATABASE_USER", "dbadmin")
	t.Setenv("CLOUD_DATABASE_PASSWORD", "p@ss/w:rd?")

	require.NoError(t, composeDatabaseURLs())

	for _, key := range []string{"CLOUD_DATABASE_URL", "CLOUD_MIGRATOR_DATABASE_URL"} {
		u, err := url.Parse(os.Getenv(key))
		require.NoError(t, err, key)
		assert.Equal(t, "nextgen-aws-test.cluster-abc.eu-central-1.rds.amazonaws.com:5432", u.Host, key)
		assert.Equal(t, "/zitadel", u.Path, key)
		password, _ := u.User.Password()
		assert.Equal(t, "p@ss/w:rd?", password, "%s: Aurora's generated password survives the URL", key)
		assert.Equal(t, "require", u.Query().Get("sslmode"), "%s: Aurora refuses plain connections", key)
	}
}

func TestContainerKeepsDatabaseURLsSetWhole(t *testing.T) {
	setContainerEnv(t, t.TempDir())
	t.Setenv("CLOUD_DATABASE_HOST", "other.example")
	t.Setenv("CLOUD_DATABASE_NAME", "zitadel")
	t.Setenv("CLOUD_DATABASE_USER", "dbadmin")
	t.Setenv("CLOUD_DATABASE_PASSWORD", "secret")

	require.NoError(t, composeDatabaseURLs())

	assert.Equal(t, auroraURL, os.Getenv("CLOUD_DATABASE_URL"))
	assert.Equal(t, auroraURL, os.Getenv("CLOUD_MIGRATOR_DATABASE_URL"))
}

func TestContainerRefusesDatabasePartsWithoutAPassword(t *testing.T) {
	setContainerEnv(t, t.TempDir())
	t.Setenv("CLOUD_DATABASE_HOST", "nextgen-aws-test.cluster-abc.eu-central-1.rds.amazonaws.com")
	t.Setenv("CLOUD_DATABASE_NAME", "zitadel")
	t.Setenv("CLOUD_DATABASE_USER", "dbadmin")

	assert.ErrorContains(t, composeDatabaseURLs(), "CLOUD_DATABASE_PASSWORD")
}

func TestContainerReleaseMigratesThenSeeds(t *testing.T) {
	setContainerEnv(t, t.TempDir())
	var steps []string
	stub := func(fail string) {
		steps = nil
		releaseStep = func(step string) error {
			steps = append(steps, step)
			if step == fail {
				return errors.New("exit status 1")
			}
			return nil
		}
	}
	original := releaseStep
	t.Cleanup(func() { releaseStep = original })

	stub("")
	require.NoError(t, runRelease())
	assert.Equal(t, []string{"migrate", "seed"}, steps)

	stub("migrate")
	assert.ErrorContains(t, runRelease(), "migrate")
	assert.Equal(t, []string{"migrate"}, steps, "a failed migration never seeds")
}

func TestReleaseRunsInAContainerOnly(t *testing.T) {
	setLauncherEnv(t, t.TempDir())
	original := releaseStep
	t.Cleanup(func() { releaseStep = original })
	releaseStep = func(string) error { t.Fatal("ran a step outside a container"); return nil }

	assert.ErrorContains(t, runRelease(), "container")
}
