package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/cmd/server"
	"github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/build"
	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/instrumentation/zotel"
	"github.com/zitadel/nextgen/internal/jobs"
	"github.com/zitadel/nextgen/internal/mcp"
	"github.com/zitadel/nextgen/internal/oauth"
	"github.com/zitadel/nextgen/internal/securityheaders"
)

// Public test-only key: never use it outside tests.
const testPEM = `-----BEGIN RSA PRIVATE KEY-----
MIIEowIBAAKCAQEAqWhiG3cN1Na+l60PId3oH+f4cdlEWWJlmaeQ3LPO2BYzgWB+
ok5b3PS40Ut35oKTBWSvc3VZpsrW3GAnbAb5iM9Cmv6b4kYpeSx81rpSyRPxyY63
k8qohO5ucy+S9bb7/0ttS7X174tjTsGNDYo/5iyxNCpBfV6Z1urWvznVBbcxcEeU
RKXJY+qCPGTjVHt6DX83GIBlndiwu23eV73wPP60/PHrA/PhjwIwbPvdHer+BPaA
HyADVqec2+jeBen6bj/5a0mZBzXpTGcTNmTMPp2q7KAwuIKxgcUpj1O/BooX6dzg
7CkVQaqAEub5ZdfeZFWbSth0Z8Twv+lAnAp2IwIDAQABAoIBADopICWVxiXgZCbm
v189NEhf96f+k7ysT31lThK3mLgPRzePzWojxN4jFqCkbFGzWo5rduEI1PKyiPm3
+VDZRCp4HcHgz9vrgqmbYHDIH0vxkP1GBjizRw/8W+cn2iiJ3hJT7v4jRoArNrj/
MlIHuNBpX50tNLa6F871aSzVyhDfuAKuUBXtkC9wgOTy5gTSSJxK/vPEPC03M0yR
sXx++rXnoOhe3osiXjyyoi+LobDke+xD01hPsC+6DJd/uWg2HwrF4LiblN5pUV/X
j08Ul+r3XKqlbYySZHLpgiI+sRijXO84uoDz93lM4SPj17N3m361GsNEm3bz953W
wc9J4GECgYEA63PhAahDjDIXr6BiZPa7ldi36Tq6aJfcd+XBeMGgFls1eaSkvqzH
rLOVSc4LM6Ow683SOPdxtPNHjoyWsHgEeuGtHoCLWuFjyn8B9Ul+2r62XtXoRsgN
VuCPKT/8UFe1ky04HSLmalan6nEA+ZZPEvvV91LHS0F3yqKvtOBrluUCgYEAuDEH
1SU3howQcOFqooFV+IUzfh9F67ZwXEpaRXnk+KMuge7Dg7L1TfHC7fgHuNqvhqt4
kae28plTchkdGgffIprx17PxvppZkFbfmNIjiAKHUYb4ckSQSPTiNA8SCRByPfuz
/cswdVZGmIlPrkM7QWRlUX+m3HfoxISNsyrxwGcCgYEAvOugyfyiHlZ/LNtKt+pF
f6mBf7EwqwXWz5lZkLQD6IxMrwsNaTUnjgoWKj8aO9gG+F2QZUceRGvDqbximLvk
FFkJ2GSZ7FTXBj68an0LPSczG4sVMd4I3gGWvSlrIWgO+EWbNb2wFfjsCK+dcaZK
UlghSa5w3JBuNvgsdbxwd4UCgYBXxwX0jcfoVtd+8+3dg8V0qgXgFQc9TbQ+RzC9
61kzJJEFWsPR/3bnrk83GPyVG6KKiyzqPQLymh8qQM2dmiK8WxrlsNuD+gq0vrHQ
IlTMfGgAclH0IrigDBPAu23c4/mNkGY2jJ6LTJJYHxfZ9DBI+Y9PR4Y9iudiv8jH
ma+cAQKBgA1Er8mPGinNyos8MncNeOywAJJTeNqrIW54L8O0yAp/fZvAyBy8r0Xr
wz2/5YL+agjxRBUJ4t1VCqgC64jy61FirbdfEv0dsxhibSsvVeiTTqtRw5k6bRuE
K/D7/IQqWot48pYboihh2o1v55aQeueKd4LUqvHThIiJpmZm7CP4
-----END RSA PRIVATE KEY-----
`

// A distinct public test-only key for the rotation case.
const testPreviousPEM = `-----BEGIN RSA PRIVATE KEY-----
MIIEowIBAAKCAQEA1W3ksxA11GR+tX2CkPwoczTWREV/JfX7b1uxtMuduYyaGCz8
OUsTCtlylI7jdOftt/LxwnsvbbUzlkRFrPej3FgzS2dGYk/NpoZlcS22cI32UgeW
2Gv2vKQkOQI0cPvLXLYAmjh4XvjJhEtarYrWPvAvEslQZp1cFLBB/v4us46xv5U8
SmohpkQC1szvQW3AVjATvK1glavT/5cbTRYZvgv7KtmihSor/gtG6BHEJVIsbYXm
UII2+URxai25lDZmssT0V27/bOD/ZIKZVyxpM9ImwRAS1Q3UXEGGcG7n+VjsglgK
CuC0Yt1yPSlcKX4IsNcF4KQwHmpU4AVFVQA90wIDAQABAoIBAAIifMCbv2YV8TyA
el9X3lG0rBX3uftXuAGXobHkvXmfIeVvAcDS8uhPX3mD6lt/fF20JN3knIdU4iS1
HxtJSM7J5Q1yhX4zPSPWwUn+Ao6ipN2SLNySS9/8Jk6ZqoucwR52xY/FU9LjWySj
Gk+VDWqIvXfLIq48EbE1SBu0UCREmu4VFc9Gk32/FRIx7jBlnztT98fMVG+NQA41
vV9dcnDYovne2rGKqIMyMBQnUqMaNAaGA+/edT4QtrNF+g2Xt8I0+ygnC2Xwf8HE
oMDoiMtp7V8uO2t5Q9N3mZtWAuNRhGXZ2GVFXk3pWE5yYNNnFrH50Oo1z5w9gwzc
FY0LkkUCgYEA7+OgYO6JNEUlE3lV9HPgoFfwZWweKETV8N4/xJ+rkIUWU6sZGsci
nk3b/PjzB1JZkCrYmBrS0ApAhkUpeAod7C6auuJ5sgZq3lpTU0ROPecLhAgfAwcF
QGIZnh4xoRTHyzK2PfUxreGZGeaGANO3XHkeujJEdeQvRokEs6zaVscCgYEA48NY
rrI7n7scqb2Jk2B3/Eczuh9O4nFfguCXWu61ApD/GMDX8A679mkHJqboiLdOFs1N
o2SXVxuN3wr5+XUYiWLgEyGxuAY7qpny7TYZc8P/7wf8WSVxUkaJH5uddT0PxsHF
PX3a7pKWeA264Mpi2eLFz96EgiortiCqGVHKZJUCgYAvNhtAOHHkSZ9sX7rc61lP
9T6ol0iwICwCxZrDNbFsNeUY/llofbyAb05WUSBzVm+uAeCyvsSykPH1+vKYX1VY
QCvPj/bnZH/v1tMDVjQX1rrbd0WzMNSFwUjNZ5/Y1eAkS4y2UOVAFWAuSsIgs4oo
tuWnO3FhylDLjvfP7LrjzQKBgQCwiye/adn7iv7Bt2/fM6RtgQdgWoo7zaM6ADpx
upvF3HxPRJNcuR8K9ggb9r5B0swNsp9eakdAttP2MjznFtOpEmIbkj9+JB61s1Tw
d8Gs0R0du7PnqbU4EAKT5HxddrI23tWzP02nJSrK7eGQAnAy8atg39sYRfXR22nd
7F8ULQKBgFywzJfaILr8JCaO4xdilPTJugJLxzBIbqqVd43QyJLkvXWn1B0oFkUF
Y4xy2fHAv82sC6/ublYOrjHIHldujn3JmaH27PZ4QiBfexfogrGr1xO1hffjvLFe
3bcEqH6sjjR78O3M85YiteVwgZN5fj9qE+92Isl5tAVSyt8i//88
-----END RSA PRIVATE KEY-----
`

const (
	pooledURL   = "postgresql://cloud-server.abc123:secret@eu-central.pg.psdb.cloud:6432/postgres?sslmode=verify-full&sslrootcert=system"
	migratorURL = "postgresql://cloud-migrator.abc123:secret@eu-central.pg.psdb.cloud:5432/postgres?sslmode=verify-full&sslrootcert=system"
	branch      = "claude/nextgen-deployment-plan-bd5396"
)

// setLauncherEnv gives every variable the launcher reads or writes a known
// value; t.Setenv restores the original after the test, including the ones
// the launcher sets itself.
func setLauncherEnv(t *testing.T, dataDir string) {
	t.Helper()
	// A deployment's run sets the Go memory limit on this process's runtime
	// (vercelDefaults); the next test starts from the limit before it.
	runtimeLimit := debug.SetMemoryLimit(-1)
	t.Cleanup(func() { debug.SetMemoryLimit(runtimeLimit) })
	for _, key := range []string{
		"BOOTSTRAP_ADMIN_USER_JSON_B64",
		"CLOUD_DATABASE_URL",
		"CLOUD_MIGRATOR_DATABASE_URL",
		"CLOUD_PRODUCTION_BRANCH",
		"GOMEMLIMIT",
		"NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_TYPE",
		"NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_ENDPOINT",
		"NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_INSECURE",
		"NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_BATCH_DURATION",
		"NEXTGEN_INSTRUMENTATION_TRACE_FRACTION",
		"NEXTGEN_INSTRUMENTATION_TRACE_TRUST_REMOTE_SPANS",
		"NEXTGEN_INSTRUMENTATION_IDLE_FLUSH",
		"NEXTGEN_INSTRUMENTATION_LOG_ERRORS_STACK_TRACE",
		"NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_ENDPOINT",
		"NEXTGEN_INSTRUMENTATION_LOG_EXPORTER_ENDPOINT",
		"NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_INSECURE",
		"OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE",
		"OTEL_EXPORTER_OTLP_TIMEOUT",
		"OTEL_BSP_EXPORT_TIMEOUT",
		"OTEL_METRIC_EXPORT_TIMEOUT",
		"MASTER_KEY_PREVIOUS_ID",
		"MASTER_KEY_PREVIOUS_PEM_B64",
		"NEXTGEN_DATABASE_POSTGRES",
		"NEXTGEN_EVENTS_REQUEST_FLUSH_WAIT",
		"NEXTGEN_INSTRUMENTATION_LOG_EXPORTER_BATCH_DURATION",
		"NEXTGEN_INSTRUMENTATION_LOG_EXPORTER_TYPE",
		"NEXTGEN_INSTRUMENTATION_LOG_FORMAT",
		"NEXTGEN_ENV",
		"NEXTGEN_INSTRUMENTATION_METRIC_DROP",
		"NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_BATCH_DURATION",
		"NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_TYPE",
		"NEXTGEN_INSTRUMENTATION_SERVICE_NAME",
		"NEXTGEN_INSTRUMENTATION_SERVICE_VERSION",
		"NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_BATCH_DURATION",
		"NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_TYPE",
		"NEXTGEN_OAUTH_CLIENT_DOCUMENT_HOSTS",
		"NEXTGEN_OAUTH_CONSENT_SKIP",
		"NEXTGEN_OAUTH_ENABLED",
		"NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT",
		"NEXTGEN_PLATFORM_OPERATORS",
		"NEXTGEN_PLATFORM_ROOT_USER_ID",
		"NEXTGEN_SERVER_ADDRESS",
		"NEXTGEN_SERVER_CONSOLE_ENABLED",
		"NEXTGEN_SERVER_CONSOLE_ORIGINS",
		"NEXTGEN_SERVER_CONSOLE_PATH",
		"NEXTGEN_SERVER_IDLE_TIMEOUT",
		"NEXTGEN_SERVER_PUBLIC_BASE",
		"NEXTGEN_SERVER_REQUEST_ID_HEADER",
		"DD_API_KEY",
		"DD_SITE",
		"OTEL_EXPORTER_OTLP_ENDPOINT",
		"OTEL_EXPORTER_OTLP_HEADERS",
		"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT",
		"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT",
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT",
		"OTEL_RESOURCE_ATTRIBUTES",
		"PORT",
		"VERCEL_BRANCH_URL",
		"VERCEL_ENV",
		"VERCEL_GIT_COMMIT_REF",
		"VERCEL_PROJECT_PRODUCTION_URL",
		"VERCEL_REGION",
		"VERCEL_URL",
	} {
		// Unset, not empty: an empty NEXTGEN_INSTRUMENTATION_METRIC_DROP is
		// an operator's choice. t.Setenv restores the value afterwards.
		t.Setenv(key, "")
		require.NoError(t, os.Unsetenv(key))
	}
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", dataDir)
	t.Setenv("MASTER_KEY_PEM_B64", base64.StdEncoding.EncodeToString([]byte(testPEM)))
	t.Setenv("MASTER_KEY_ID", "cloud-2026-10")
	// Every deployment has one; a case about a local run clears it.
	t.Setenv("CRON_SECRET", testCronSecret)
}

const testCronSecret = "0123456789abcdef-cron"

type ensureCall struct {
	baseDSN, name, ref string
}

// stubEnsureDatabase records the preview databases the launcher asks for
// instead of connecting anywhere.
func stubEnsureDatabase(t *testing.T) *[]ensureCall {
	t.Helper()
	calls := &[]ensureCall{}
	previous := ensureDatabase
	ensureDatabase = func(_ context.Context, baseDSN, name, ref string, _ time.Time) error {
		*calls = append(*calls, ensureCall{baseDSN, name, ref})
		return nil
	}
	t.Cleanup(func() { ensureDatabase = previous })
	return calls
}

func previewName(t *testing.T) string {
	t.Helper()
	name, err := previewDatabaseName(branch)
	require.NoError(t, err)
	return name
}

func TestPrepareServerRendersTheMasterKeyIntoTheConfig(t *testing.T) {
	dataDir := t.TempDir()
	setLauncherEnv(t, dataDir)
	t.Setenv("PORT", "9090")
	// A local run has no cron job, so the server keeps its own purge loop.
	t.Setenv("CRON_SECRET", "")

	args, err := prepareServer(nil)
	require.NoError(t, err)

	configPath := filepath.Join(dataDir, "nextgen.yaml")
	assert.Equal(t, []string{"server", "--config", configPath, "--migrate"}, args, "a local run migrates its own database")

	config, err := os.ReadFile(configPath)
	require.NoError(t, err)
	assert.YAMLEq(t, "server:\n"+
		"  generate_master_key: false\n"+
		"  master_keys:\n"+
		"    cloud-2026-10:\n"+
		"      use_for_encryption: true\n"+
		"      private_key: "+strconv.Quote(testPEM), string(config))
	info, err := os.Stat(configPath)
	require.NoError(t, err)
	assertOwnerOnly(t, info)

	assert.Equal(t, ":9090", os.Getenv("NEXTGEN_SERVER_ADDRESS"), "the listen address follows Vercel's PORT")
	assert.Empty(t, os.Getenv("MASTER_KEY_PEM_B64"), "the secret leaves the environment once it is on disk")
	assert.NoDirExists(t, filepath.Join(dataDir, "master-keys"), "nothing is written where the server adopts keys from")
}

func TestPrepareServerNormalizesThePEM(t *testing.T) {
	dataDir := t.TempDir()
	setLauncherEnv(t, dataDir)
	// Pasted keys arrive with carriage returns, blank lines and indentation.
	t.Setenv("MASTER_KEY_PEM_B64", base64.StdEncoding.EncodeToString([]byte(
		"  "+strings.ReplaceAll(testPEM, "\n", "\r\n\r\n   "))))

	_, err := prepareServer(nil)
	require.NoError(t, err)

	config, err := os.ReadFile(filepath.Join(dataDir, "nextgen.yaml"))
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, yaml.Unmarshal(config, &decoded))
	keys := decoded["server"].(map[string]any)["master_keys"].(map[string]any)
	assert.Equal(t, testPEM, keys["cloud-2026-10"].(map[string]any)["private_key"])
	assert.NotContains(t, string(config), "\r")
	assert.Equal(t, ":8080", os.Getenv("NEXTGEN_SERVER_ADDRESS"), "PORT defaults to 8080")
}

// A rotation configures the key being rotated out for decryption only; the
// server re-wraps what it wrapped at startup.
func TestPrepareServerRendersThePreviousMasterKeyForDecryption(t *testing.T) {
	dataDir := t.TempDir()
	setLauncherEnv(t, dataDir)
	t.Setenv("CRON_SECRET", "")
	previousPEM := testPreviousPEM
	t.Setenv("MASTER_KEY_PREVIOUS_PEM_B64", base64.StdEncoding.EncodeToString([]byte(previousPEM)))
	t.Setenv("MASTER_KEY_PREVIOUS_ID", "cloud-2026-09")

	_, err := prepareServer(nil)
	require.NoError(t, err)

	config, err := os.ReadFile(filepath.Join(dataDir, "nextgen.yaml"))
	require.NoError(t, err)
	assert.YAMLEq(t, "server:\n"+
		"  generate_master_key: false\n"+
		"  master_keys:\n"+
		"    cloud-2026-10:\n"+
		"      use_for_encryption: true\n"+
		"      private_key: "+strconv.Quote(testPEM)+"\n"+
		"    cloud-2026-09:\n"+
		"      use_for_encryption: false\n"+
		"      private_key: "+strconv.Quote(previousPEM), string(config))
	assert.Empty(t, os.Getenv("MASTER_KEY_PREVIOUS_PEM_B64"), "the previous key leaves the environment too")
}

// An AES-256 JSON Web Key is the post-quantum default; rotating away from a
// legacy RSA key keeps the RSA key for decryption until everything is
// re-wrapped.
func TestPrepareServerRendersAnAESMasterKeyRotatingFromRSA(t *testing.T) {
	dataDir := t.TempDir()
	setLauncherEnv(t, dataDir)
	t.Setenv("CRON_SECRET", "")
	jwk, err := crypto.NewAESMasterKeyJWK()
	require.NoError(t, err)
	// Pasted JSON may carry a trailing newline.
	t.Setenv("MASTER_KEY_PEM_B64", base64.StdEncoding.EncodeToString(append(jwk, '\n')))
	t.Setenv("MASTER_KEY_ID", "cloud-2026-12")
	t.Setenv("MASTER_KEY_PREVIOUS_PEM_B64", base64.StdEncoding.EncodeToString([]byte(testPEM)))
	t.Setenv("MASTER_KEY_PREVIOUS_ID", "cloud-2026-10")

	_, err = prepareServer(nil)
	require.NoError(t, err)

	config, err := os.ReadFile(filepath.Join(dataDir, "nextgen.yaml"))
	require.NoError(t, err)
	assert.YAMLEq(t, "server:\n"+
		"  generate_master_key: false\n"+
		"  master_keys:\n"+
		"    cloud-2026-12:\n"+
		"      use_for_encryption: true\n"+
		"      private_key: "+strconv.Quote(string(jwk))+"\n"+
		"    cloud-2026-10:\n"+
		"      use_for_encryption: false\n"+
		"      private_key: "+strconv.Quote(testPEM), string(config))
}

func TestPrepareServerServesProductionFromThePooledURL(t *testing.T) {
	setLauncherEnv(t, t.TempDir())
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)

	_, err := prepareServer(nil)
	require.NoError(t, err)

	served, err := url.Parse(os.Getenv("NEXTGEN_DATABASE_POSTGRES"))
	require.NoError(t, err)
	assert.Equal(t, "eu-central.pg.psdb.cloud:6432", served.Host, "the pooler, never the direct port")
	assert.Equal(t, "cloud-server.abc123", served.User.Username())
	assert.Equal(t, "/postgres", served.Path, "production serves the database it is given")
	assert.Equal(t, url.Values{
		"sslmode":                 {"verify-full"},
		"sslrootcert":             {"system"},
		"pool_max_conns":          {"4"},
		"default_query_exec_mode": {"cache_describe"},
	}, served.Query())
}

// A function runs only while it serves a request, so the server's own purge
// loop cannot run here: the cron job in vercel.json calls the server's
// trigger with CRON_SECRET, which the server takes from the config file.
func TestPrepareServerLeavesThePurgeToTheCronJob(t *testing.T) {
	dataDir := t.TempDir()
	setLauncherEnv(t, dataDir)
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	// A quote is the one character the YAML string has to escape.
	const secret = "0123456789'abcdef"
	t.Setenv("CRON_SECRET", secret)
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)

	_, err := prepareServer(nil)
	require.NoError(t, err)

	raw, err := os.ReadFile(filepath.Join(dataDir, "nextgen.yaml"))
	require.NoError(t, err)
	var config struct {
		Events struct {
			Retention struct {
				TriggerSecret string `yaml:"trigger_secret"`
			} `yaml:"retention"`
		} `yaml:"events"`
		Jobs struct {
			TriggerSecret string `yaml:"trigger_secret"`
		} `yaml:"jobs"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &config))
	assert.Equal(t, secret, config.Events.Retention.TriggerSecret)
	assert.Equal(t, secret, config.Jobs.TriggerSecret)
	assert.Empty(t, os.Getenv("CRON_SECRET"), "the secret leaves the environment once it is on disk")
	assert.Empty(t, os.Getenv("CLOUD_MIGRATOR_DATABASE_URL"), "the server does not carry the migrator's login")
}

// The daemon runs between requests, so its server polls for due jobs and
// purges on its own timers: a trigger secret in its config would turn both off.
func TestPrepareDaemonRunsTheBackgroundWorkItself(t *testing.T) {
	dataDir := t.TempDir()
	setLauncherEnv(t, dataDir)
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("CRON_SECRET", testCronSecret)
	t.Setenv("PORT", "3000")
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "https://otlp.example.com")
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "")

	args, err := prepareDaemon(nil)
	require.NoError(t, err)

	raw, err := os.ReadFile(filepath.Join(dataDir, "nextgen.yaml"))
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "trigger_secret")
	assert.Empty(t, os.Getenv("CRON_SECRET"), "the secret does not stay in the environment either")
	assert.Empty(t, os.Getenv("CLOUD_MIGRATOR_DATABASE_URL"), "nor does the migrator's login")
	assert.Contains(t, args, "--seed=false", "the build seeded")
	assert.Equal(t, daemonAddress, os.Getenv("NEXTGEN_SERVER_ADDRESS"), "loopback, whatever PORT says")
	assert.Equal(t, "966367638", os.Getenv("GOMEMLIMIT"), "90% of 1 GiB")
	assert.Contains(t, os.Getenv("OTEL_RESOURCE_ATTRIBUTES"), "zitadel.process=daemon")
}

func TestPrepareDaemonRefusesToRunOutsideADeployment(t *testing.T) {
	setLauncherEnv(t, t.TempDir())
	t.Setenv("VERCEL_ENV", "")

	_, err := prepareDaemon(nil)
	assert.ErrorContains(t, err, "VERCEL_ENV")
}

// The daemon is the server's image with another command, and Vercel probes the
// port vercel.json names: the launcher has to agree with both.
func TestVercelJSONRunsTheJobsDaemon(t *testing.T) {
	repo := filepath.Join("..", "..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(repo, "vercel.json"))
	require.NoError(t, err)
	type image struct {
		Root       string `json:"root"`
		Entrypoint string `json:"entrypoint"`
	}
	var config struct {
		Services map[string]image `json:"services"`
		Daemons  map[string]struct {
			image
			Command   []string       `json:"command"`
			Instances map[string]int `json:"instances"`
			Resources struct {
				Requests struct {
					Memory string `json:"memory"`
				} `json:"requests"`
			} `json:"resources"`
			LivenessProbe struct {
				HTTPGet struct {
					Port int    `json:"port"`
					Path string `json:"path"`
				} `json:"httpGet"`
			} `json:"livenessProbe"`
		} `json:"daemons"`
	}
	require.NoError(t, json.Unmarshal(raw, &config))

	require.Contains(t, config.Daemons, "jobs")
	daemon := config.Daemons["jobs"]
	assert.Equal(t, config.Services["server"], daemon.image, "the server's own image")
	assert.Equal(t, []string{"/launcher", "daemon"}, daemon.Command, "it replaces the image's entrypoint")
	assert.Equal(t, map[string]int{"fra1": 1}, daemon.Instances, "next to the server and the database")
	assert.Equal(t, fmt.Sprintf("%dGi", daemonMemory>>30), daemon.Resources.Requests.Memory)
	assert.Equal(t, daemonAddress, fmt.Sprintf("127.0.0.1:%d", daemon.LivenessProbe.HTTPGet.Port))
	assert.Equal(t, "/livez", daemon.LivenessProbe.HTTPGet.Path)

	dockerfile, err := os.ReadFile(filepath.Join(repo, daemon.Root, daemon.Entrypoint))
	require.NoError(t, err)
	assert.Contains(t, string(dockerfile), `COPY --from=build /launcher /launcher`)
	assert.Contains(t, string(dockerfile), `ENTRYPOINT ["/launcher"]`)
}

func TestPrepareServerServesAPreviewFromItsOwnDatabase(t *testing.T) {
	setLauncherEnv(t, t.TempDir())
	t.Setenv("VERCEL_ENV", "preview")
	t.Setenv("VERCEL_GIT_COMMIT_REF", branch)
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)

	_, err := prepareServer(nil)
	require.NoError(t, err)

	served, err := url.Parse(os.Getenv("NEXTGEN_DATABASE_POSTGRES"))
	require.NoError(t, err)
	assert.Equal(t, "eu-central.pg.psdb.cloud:6432", served.Host)
	assert.Equal(t, "/"+previewName(t), served.Path, "the branch's database, not the cluster's base database")
	assert.Equal(t, "4", served.Query().Get("pool_max_conns"))
}

func TestPreviewDatabaseName(t *testing.T) {
	name := previewName(t)
	assert.Regexp(t, `^preview_claude_nextgen_deployment_plan_bd5396_[0-9a-f]{8}$`, name)

	again, err := previewDatabaseName(branch)
	require.NoError(t, err)
	assert.Equal(t, name, again, "every build and every function of a branch agree")

	long := "feature/" + strings.Repeat("a-very-long-branch-name-", 4)
	first, err := previewDatabaseName(long + "one")
	require.NoError(t, err)
	second, err := previewDatabaseName(long + "two")
	require.NoError(t, err)
	assert.NotEqual(t, first, second, "the hash keeps branches apart where the readable part is cut")
	assert.LessOrEqual(t, len(first), 63, "Postgres identifiers hold 63 bytes")

	odd, err := previewDatabaseName("---")
	require.NoError(t, err)
	assert.Regexp(t, `^preview_[0-9a-f]{8}$`, odd)

	_, err = previewDatabaseName("")
	assert.ErrorContains(t, err, "needs its Git branch")
}

func TestWithDatabaseKeepsCredentialsAndParameters(t *testing.T) {
	dsn, err := withDatabase(migratorURL, "preview_x_0000")
	require.NoError(t, err)
	assert.Equal(t, "postgresql://cloud-migrator.abc123:secret@eu-central.pg.psdb.cloud:5432/preview_x_0000?sslmode=verify-full&sslrootcert=system", dsn)

	_, err = withDatabase("host=db user=u", "x")
	assert.ErrorContains(t, err, "postgres:// or postgresql://")
}

func TestWithParamsKeepsWhatTheURLAlreadySets(t *testing.T) {
	dsn, err := withParams("postgres://u:p@host/db?pool_max_conns=10&sslmode=verify-full", servingParams)
	require.NoError(t, err)

	parsed, err := url.Parse(dsn)
	require.NoError(t, err)
	assert.Equal(t, "10", parsed.Query().Get("pool_max_conns"), "an explicit pool size wins")
	assert.Equal(t, "verify-full", parsed.Query().Get("sslmode"))
	assert.Equal(t, "cache_describe", parsed.Query().Get("default_query_exec_mode"))
}

func TestPrepareServerPinsTheDeploymentShape(t *testing.T) {
	setLauncherEnv(t, t.TempDir())
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("VERCEL_PROJECT_PRODUCTION_URL", "nextgen-preview-cloud.vercel.app")
	// Leftovers from an earlier layout must not move the console.
	t.Setenv("NEXTGEN_SERVER_CONSOLE_ENABLED", "true")
	t.Setenv("NEXTGEN_SERVER_CONSOLE_PATH", "/ui/console")
	t.Setenv("NEXTGEN_SERVER_REQUEST_ID_HEADER", "x-request-id")
	t.Setenv("NEXTGEN_SERVER_IDLE_TIMEOUT", "60s")

	_, err := prepareServer(nil)
	require.NoError(t, err)

	assert.Equal(t, "false", os.Getenv("NEXTGEN_SERVER_CONSOLE_ENABLED"), "the console is a service of its own")
	assert.Equal(t, "/console", os.Getenv("NEXTGEN_SERVER_CONSOLE_PATH"), "where vercel.json mounts the console")
	assert.Equal(t, "x-vercel-id", os.Getenv("NEXTGEN_SERVER_REQUEST_ID_HEADER"), "the ID Vercel's dashboard shows")
	assert.Equal(t, "0", os.Getenv("NEXTGEN_SERVER_IDLE_TIMEOUT"), "Vercel's proxy reuses its connections")
	assert.Empty(t, os.Getenv("NEXTGEN_EVENTS_REQUEST_FLUSH_WAIT"), "a container writes the event after the response")
	assert.Equal(t, "true", os.Getenv("NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT"))
	assert.Equal(t, "json", os.Getenv("NEXTGEN_INSTRUMENTATION_LOG_FORMAT"))
	assert.Equal(t, "https://nextgen-preview-cloud.vercel.app", os.Getenv("NEXTGEN_SERVER_PUBLIC_BASE"))
	assert.Equal(t, "https://nextgen-preview-cloud.vercel.app", os.Getenv("NEXTGEN_SERVER_CONSOLE_ORIGINS"))
	assert.Equal(t, "true", os.Getenv("NEXTGEN_OAUTH_ENABLED"), "an MCP client signs a person in")
	assert.Equal(t, "false", os.Getenv("NEXTGEN_OAUTH_CONSENT_SKIP"), "the consent step shows each time, with the last answer ticked")
	assert.Equal(t, "claude.ai,chatgpt.com,vscode.dev,zed.dev,goose-docs.ai,antigravity.google", os.Getenv("NEXTGEN_OAUTH_CLIENT_DOCUMENT_HOSTS"),
		"the platform issuer fetches no client document from any other host")
}

func TestPrepareServerShapesAContainerDeployment(t *testing.T) {
	setLauncherEnv(t, t.TempDir())
	t.Setenv("NEXTGEN_ENV", "preview")
	t.Setenv("VERCEL_GIT_COMMIT_REF", branch)
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("CRON_SECRET", "")
	t.Setenv("NEXTGEN_SERVER_PUBLIC_BASE", "https://pr-1-123.europe-west3.run.app")
	t.Setenv("NEXTGEN_SERVER_CONSOLE_ENABLED", "false")

	args, err := prepareServer(nil)
	require.NoError(t, err, "a container drains its own jobs, so it needs no cron secret")

	assert.Contains(t, args, "--seed=false", "the start script seeded before the server")
	assert.Contains(t, args, "--require-schema", "a revision whose migrations did not run must not serve")
	assert.Equal(t, "true", os.Getenv("NEXTGEN_SERVER_CONSOLE_ENABLED"), "the container serves the console it embeds")
	assert.Equal(t, "/console", os.Getenv("NEXTGEN_SERVER_CONSOLE_PATH"), "where the cloud's console build expects to be")
	assert.Empty(t, os.Getenv("NEXTGEN_SERVER_REQUEST_ID_HEADER"), "no Vercel proxy names the request")
	assert.Empty(t, os.Getenv("NEXTGEN_SERVER_IDLE_TIMEOUT"))
	assert.Empty(t, os.Getenv("GOMEMLIMIT"), "a container's cgroup carries its memory limit")
	assert.Equal(t, "gcp", os.Getenv("NEXTGEN_INSTRUMENTATION_LOG_FORMAT"), "Cloud Logging reads severity and trace from gcp's field names")
	assert.Equal(t, "https://pr-1-123.europe-west3.run.app", os.Getenv("NEXTGEN_SERVER_PUBLIC_BASE"))
	assert.Contains(t, os.Getenv("NEXTGEN_DATABASE_POSTGRES"), "/"+previewName(t)+"?", "a preview serves its branch's database")
	config, err := os.ReadFile(filepath.Join(os.Getenv("NEXTGEN_SERVER_DATA_DIR"), configFile))
	require.NoError(t, err)
	assert.NotContains(t, string(config), "trigger_secret", "the server purges and drains by itself")
}

func TestDeploymentEnvTreatsAnUnknownContainerEnvAsProduction(t *testing.T) {
	for _, tc := range []struct{ nextgen, vercel, want string }{
		{"preview", "", "preview"},
		{"production", "", "production"},
		{"prod", "preview", "production"},
		{"", "preview", "preview"},
		{"", "", ""},
	} {
		t.Setenv("NEXTGEN_ENV", tc.nextgen)
		t.Setenv("VERCEL_ENV", tc.vercel)
		assert.Equal(t, tc.want, deploymentEnv(), "NEXTGEN_ENV=%q VERCEL_ENV=%q", tc.nextgen, tc.vercel)
	}
}

// The server starts only with a host list the client_admission policy takes:
// a list it refuses would fail the build's seeding.
func TestClientDocumentHostsAreAListTheServerTakes(t *testing.T) {
	require.NoError(t, server.OAuthConfig{ClientDocumentHosts: clientDocumentHosts}.Validate())
}

// vercel.json mounts the console service, and builds it, at the path the
// server's console links point to; JSON has no comments to say so.
func TestVercelJSONServesTheConsoleAtConsolePath(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "vercel.json"))
	require.NoError(t, err)
	var config struct {
		Services map[string]struct {
			BuildCommand string `json:"buildCommand"`
			Rewrites     []struct {
				Source      string `json:"source"`
				Destination string `json:"destination"`
			} `json:"rewrites"`
		} `json:"services"`
		Rewrites []struct {
			Source      string          `json:"source"`
			Destination json.RawMessage `json:"destination"`
		} `json:"rewrites"`
	}
	require.NoError(t, json.Unmarshal(raw, &config))

	console := config.Services["console"]
	assert.Contains(t, console.BuildCommand, "CONSOLE_BASE_PATH="+consolePath+"/ ", "the base the console is built for")
	// The service receives the request's full path; its first rewrite maps
	// the mount onto the build's own root.
	require.NotEmpty(t, console.Rewrites)
	assert.Equal(t, consolePath+"/:path(.*)? → /:path", console.Rewrites[0].Source+" → "+console.Rewrites[0].Destination,
		"where the console service serves the build from")

	// The first matching rewrite wins, and the server's runtime document
	// (cmd/server/console_runtime.go) lies under the console's mount.
	var routes []string
	for _, rewrite := range config.Rewrites {
		var destination struct{ Service string }
		if json.Unmarshal(rewrite.Destination, &destination) != nil {
			continue
		}
		if rewrite.Source == "/console/runtime.json" || strings.HasPrefix(rewrite.Source, consolePath+"/") {
			routes = append(routes, rewrite.Source+" → "+destination.Service)
		}
	}
	assert.Equal(t, []string{"/console/runtime.json → server", consolePath + "/(.*) → console"}, routes)
}

// go.zitadel.com serves Go's vanity-import metadata for the client module
// (packages/go): every path on that host answers with one static page, whose
// go-import prefix is the module path and whose subdirectory is the module's
// directory. The three live in different files, so this test holds them
// together, and it pins the host rewrite ahead of the catch-all that would
// otherwise send the request to the website.
func TestVercelJSONServesGoImportMetadataOnGoHost(t *testing.T) {
	repo := filepath.Join("..", "..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(repo, "vercel.json"))
	require.NoError(t, err)
	var config struct {
		Services map[string]struct {
			OutputDirectory string `json:"outputDirectory"`
			Rewrites        []struct {
				Source      string `json:"source"`
				Destination string `json:"destination"`
			} `json:"rewrites"`
		} `json:"services"`
		Rewrites []struct {
			Source string `json:"source"`
			Has    []struct {
				Type  string `json:"type"`
				Value string `json:"value"`
			} `json:"has"`
			Destination json.RawMessage `json:"destination"`
		} `json:"rewrites"`
	}
	require.NoError(t, json.Unmarshal(raw, &config))

	const host = goImportHost
	// Top-level rewrites match in order: the host rule must come before any
	// catch-all without a host condition, or the website answers for the host.
	hostRule := -1
	for i, rewrite := range config.Rewrites {
		var destination struct{ Service string }
		_ = json.Unmarshal(rewrite.Destination, &destination)
		if len(rewrite.Has) == 1 && rewrite.Has[0].Type == "host" && rewrite.Has[0].Value == host {
			assert.Equal(t, "/(.*)", rewrite.Source, "every path on the host")
			assert.Equal(t, "go-import", destination.Service)
			hostRule = i
			break
		}
		if rewrite.Source == "/(.*)" && len(rewrite.Has) == 0 {
			t.Fatalf("the catch-all %q → %s precedes the %s host rewrite", rewrite.Source, destination.Service, host)
		}
	}
	require.NotEqual(t, -1, hostRule, "no top-level rewrite for host %s", host)

	service, ok := config.Services["go-import"]
	require.True(t, ok, "no go-import service")
	require.Len(t, service.Rewrites, 1)
	assert.Equal(t, "/(.*) → /index.html", service.Rewrites[0].Source+" → "+service.Rewrites[0].Destination,
		"the one page answers every path")

	page, err := os.ReadFile(filepath.Join(repo, "apps", "cloud", "go-import", service.OutputDirectory, "index.html"))
	require.NoError(t, err)
	goImport := regexp.MustCompile(`<meta name="go-import" content="([^"]*)"`).FindSubmatch(page)
	require.NotNil(t, goImport, "index.html has no go-import meta")
	fields := strings.Fields(string(goImport[1]))
	require.Len(t, fields, 4, "go-import content is PREFIX VCS REPO SUBDIR (Go 1.25+)")

	goMod, err := os.ReadFile(filepath.Join(repo, "packages", "go", "go.mod"))
	require.NoError(t, err)
	module := regexp.MustCompile(`(?m)^module (\S+)$`).FindSubmatch(goMod)
	require.NotNil(t, module, "packages/go/go.mod has no module line")
	assert.Equal(t, string(module[1]), fields[0], "the go-import prefix is the module path")
	assert.True(t, strings.HasPrefix(fields[0], host+"/"), "the module path lives under the host")
	assert.Equal(t, "git", fields[1])
	assert.Equal(t, "https://github.com/zitadel/zitadel", fields[2],
		"the repository the module ships from after the migration; see the runbook's Go import path")
	assert.Equal(t, "packages/go", fields[3], "the module's directory in the repository")
}

// The other services' functions run in the project-wide regions; the server
// stays beside its database in Frankfurt. The container builder matches a
// functions key against the entrypoint's path and silently ignores one that
// does not match.
func TestVercelJSONKeepsTheServerInFrankfurt(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "vercel.json"))
	require.NoError(t, err)
	var config struct {
		Services map[string]struct {
			Entrypoint string `json:"entrypoint"`
			Functions  map[string]struct {
				Regions []string `json:"regions"`
			} `json:"functions"`
		} `json:"services"`
	}
	require.NoError(t, json.Unmarshal(raw, &config))

	server := config.Services["server"]
	require.Len(t, server.Functions, 1)
	function, ok := server.Functions[server.Entrypoint]
	require.True(t, ok, "the server's functions key is its entrypoint, %q", server.Entrypoint)
	assert.Equal(t, []string{"fra1"}, function.Regions, "the region of the PlanetScale databases")
}

// The cron job is the only caller of the audit event purge in the cloud, so
// its path is the server's trigger, and nothing routes it anywhere but the
// server: a redirect would end the run, which a cron job does not follow, and
// another service would answer 404. The database metrics cron is the cloud
// functions' own, under their `/cloud/` prefix.
func TestVercelJSONSchedulesTheEventRetentionPurge(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "vercel.json"))
	require.NoError(t, err)
	var config struct {
		Crons []struct {
			Path     string `json:"path"`
			Schedule string `json:"schedule"`
		} `json:"crons"`
		Redirects []struct {
			Source string `json:"source"`
		} `json:"redirects"`
		Rewrites []struct {
			Source      string          `json:"source"`
			Has         []hasCondition  `json:"has"`
			Destination json.RawMessage `json:"destination"`
		} `json:"rewrites"`
	}
	require.NoError(t, json.Unmarshal(raw, &config))

	require.Len(t, config.Crons, 3)
	assert.Equal(t, audit.RetentionTriggerPath, config.Crons[0].Path)
	assert.Equal(t, "17 * * * *", config.Crons[0].Schedule, "hourly, as a self-hosted server purges")
	assert.Equal(t, jobs.TriggerPath, config.Crons[1].Path)
	assert.Equal(t, "*/1 * * * *", config.Crons[1].Schedule, "every minute for sessions.gc")
	assert.Equal(t, "/cloud/cron/planetscale-metrics", config.Crons[2].Path)
	assert.Equal(t, "*/1 * * * *", config.Crons[2].Schedule, "every minute, one point per series")

	for path, want := range map[string]string{
		audit.RetentionTriggerPath:        "server",
		jobs.TriggerPath:                  "server",
		"/cloud/cron/planetscale-metrics": "cloud-functions",
	} {
		for _, redirect := range config.Redirects {
			assert.False(t, routeMatches(redirect.Source, path), "%s redirected by %s", path, redirect.Source)
		}
		var service string
		for _, rewrite := range config.Rewrites {
			// The cron job calls the cloud's own host, so go.zitadel.com's rule
			// does not apply; every other rule still does.
			if forGoImportHost(rewrite.Has) {
				continue
			}
			if routeMatches(rewrite.Source, path) {
				var destination struct{ Service string }
				require.NoError(t, json.Unmarshal(rewrite.Destination, &destination))
				service = destination.Service
				break
			}
		}
		assert.Equal(t, want, service, "the first rewrite that matches %s", path)
	}
}

// The cloud gives the server its own paths and nothing else: the API under
// its prefix, the few paths the server answers at the root and, until 1.0.0,
// the root paths of the API's resources, which clients released before the
// prefix call (ADR 077 §4). Their names are fixed: a client can only call an
// operation it knows, so a resource added since needs no root rule, and
// neither does `/flows`, which no client calls without the prefix. The OAuth
// server's paths are the server's too, and of `/.well-known/` the two
// metadata documents an MCP client reads (ADR 092), not the website's
// `security.txt`. Every other path is the website's, whose 404 answers what
// nothing serves (ADR 076, as amended). A missed rule shows here, not in
// production.
func TestVercelJSONSendsTheServerOnlyItsOwnPaths(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "vercel.json"))
	require.NoError(t, err)
	var config struct {
		Rewrites []struct {
			Source      string          `json:"source"`
			Has         []hasCondition  `json:"has"`
			Destination json.RawMessage `json:"destination"`
		} `json:"rewrites"`
	}
	require.NoError(t, json.Unmarshal(raw, &config))
	serviceFor := func(path string) string {
		for _, rewrite := range config.Rewrites {
			// These paths are the cloud's own host's, so go.zitadel.com's rule
			// does not apply; every other rule still does.
			if forGoImportHost(rewrite.Has) || !routeMatches(rewrite.Source, path) {
				continue
			}
			var destination struct{ Service string }
			if json.Unmarshal(rewrite.Destination, &destination) != nil {
				return "(external)"
			}
			return destination.Service
		}
		return "(none)"
	}

	server := []string{
		client.PathPrefix,
		client.PathPrefix + "/users/me",
		"/console/runtime.json",
		"/livez",
		"/readyz",
		securityheaders.ReportPath,
		audit.RetentionTriggerPath,
		jobs.TriggerPath,
		mcp.Path,
		mcp.MetadataPath,
		api.IDPCallbackUpstreamPath("github"),
		api.IDPCallbackPath("github"),
		// A project whose id names a cell has it in its callback's path.
		"/idp/proj_local_1/github/callback",
		api.IDPCallbackPathFor("proj_local_1", "github"),
		// The platform project's issuer and a project's.
		oauth.Prefix + "/authorize",
		oauth.Prefix + "/token",
		oauth.Prefix + "/proj_1/token",
		oauth.Prefix + "/proj_1/jwks",
		"/.well-known/oauth-authorization-server" + oauth.Prefix,
		"/.well-known/oauth-authorization-server" + oauth.Prefix + "/proj_1",
	}
	for _, name := range []string{
		"auth_attempts", "branding", "deployments", "events", "flow", "flow_definitions",
		"connections", "policies", "projects", "releases", "role_assignments", "schemas", "sessions",
		"teams", "users", "variables",
	} {
		server = append(server, "/"+name, "/"+name+"/x_1/y")
	}
	for _, path := range server {
		assert.Equal(t, "server", serviceFor(path), path)
	}

	others := map[string]string{
		"/":                                 "website",
		"/changelog":                        "website",
		"/robots.txt":                       "website",
		"/.env":                             "website",
		"/api":                              "website",
		"/flows":                            "website",
		"/userss/x":                         "website",
		"/idp/github":                       "website",
		"/oauth":                            "website",
		"/oauthx/token":                     "website",
		"/.well-known/security.txt":         "website",
		"/.well-known/openid-configuration": "website",
		"/mcp":                              "website",
		"/schemas/v1/user-schema.json":      "schemas",
		"/console/users":                    "console",
		"/docs/reference/api":               "docs",
		"/cloud/zitadel/api/v1/flows":       "cloud-functions",
		"/telemetry/mixpanel/track":         "cloud-functions",
	}
	for path, want := range others {
		assert.Equal(t, want, serviceFor(path), path)
	}
}

// goImportHost is the host vercel.json gives to the go-import service whole
// (TestVercelJSONServesGoImportMetadataOnGoHost).
const goImportHost = "go.zitadel.com"

// hasCondition is one entry of a vercel.json rule's `has`: the request
// property it is conditioned on (host, header, cookie or query) and its value.
type hasCondition struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

// forGoImportHost reports whether a rule applies only on goImportHost, never
// on the cloud's own host. Any other condition keeps the rule in the cloud's
// routing, a host condition naming another host included, so a rule that
// takes one of the cloud's paths there still fails the tests.
func forGoImportHost(has []hasCondition) bool {
	return slices.ContainsFunc(has, func(c hasCondition) bool {
		return c.Type == "host" && c.Value == goImportHost
	})
}

// routeMatches reports whether a vercel.json source matches path, for the
// forms the file uses: literal paths, (.*), a named :param that takes one
// segment, and one with a pattern of its own, :param(...), optional with a
// trailing ? together with the slash before it.
func routeMatches(source, path string) bool {
	return routePattern(source).MatchString(path)
}

var routeToken = regexp.MustCompile(`(/?):\w+(?:\(([^)]*)\))?(\?)?|\(([^)]*)\)`)

func routePattern(source string) *regexp.Regexp {
	var pattern strings.Builder
	last := 0
	for _, match := range routeToken.FindAllStringSubmatchIndex(source, -1) {
		pattern.WriteString(regexp.QuoteMeta(source[last:match[0]]))
		last = match[1]
		if match[8] >= 0 {
			pattern.WriteString("(" + source[match[8]:match[9]] + ")")
			continue
		}
		param := "[^/]+"
		if match[4] >= 0 {
			param = source[match[4]:match[5]]
		}
		group := regexp.QuoteMeta(source[match[2]:match[3]]) + "(" + param + ")"
		if match[6] >= 0 {
			group = "(?:" + group + ")?"
		}
		pattern.WriteString(group)
	}
	pattern.WriteString(regexp.QuoteMeta(source[last:]))
	return regexp.MustCompile("^" + pattern.String() + "$")
}

// The build that migrates and seeds and the image that serves each compile the
// launcher: without the console, which is a service of its own, and with the
// same stamps, or a preview would seed one database and serve another.
func TestBuildScriptAndImageCompileTheSameLauncher(t *testing.T) {
	stamps := regexp.MustCompile(`-X ([\w./]+)=`)
	compiled := func(path ...string) (names []string) {
		raw, err := os.ReadFile(filepath.Join(path...))
		require.NoError(t, err)
		assert.Regexp(t, `go build -trimpath -buildvcs=false -tags noconsole `, string(raw))
		for _, stamp := range stamps.FindAllStringSubmatch(string(raw), -1) {
			names = append(names, stamp[1])
		}
		return names
	}
	script := compiled("..", "..", "..", "cloud", "build-launcher.sh")
	assert.Contains(t, script, "main.buildRef", "the branch picks a preview's database")
	assert.Equal(t, script, compiled("Dockerfile"))
}

func TestPrepareServerKeepsExplicitDefaults(t *testing.T) {
	setLauncherEnv(t, t.TempDir())
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("VERCEL_PROJECT_PRODUCTION_URL", "nextgen-preview-cloud.vercel.app")
	t.Setenv("NEXTGEN_SERVER_PUBLIC_BASE", "https://cloud.example.com")
	t.Setenv("NEXTGEN_INSTRUMENTATION_LOG_FORMAT", "text")
	// The switch an operator turns the OAuth server off with, and a narrower
	// host list.
	t.Setenv("NEXTGEN_OAUTH_ENABLED", "false")
	t.Setenv("NEXTGEN_OAUTH_CLIENT_DOCUMENT_HOSTS", "claude.ai")

	_, err := prepareServer(nil)
	require.NoError(t, err)

	assert.Equal(t, "https://cloud.example.com", os.Getenv("NEXTGEN_SERVER_PUBLIC_BASE"))
	assert.Equal(t, "text", os.Getenv("NEXTGEN_INSTRUMENTATION_LOG_FORMAT"))
	assert.Equal(t, "false", os.Getenv("NEXTGEN_OAUTH_ENABLED"))
	assert.Equal(t, "claude.ai", os.Getenv("NEXTGEN_OAUTH_CLIENT_DOCUMENT_HOSTS"))
}

// A Vercel function has no cgroup memory limit the server could read, so the
// launcher derives the Go memory limit from the VM's memory, which is the
// function's.
func TestPrepareServerSetsTheGoMemoryLimitOnVercel(t *testing.T) {
	prepare := func(t *testing.T, env ...string) {
		t.Helper()
		setLauncherEnv(t, t.TempDir())
		t.Setenv("VERCEL_ENV", "production")
		t.Setenv("CLOUD_DATABASE_URL", pooledURL)
		for i := 0; i+1 < len(env); i += 2 {
			t.Setenv(env[i], env[i+1])
		}
		_, err := prepareServer(nil)
		require.NoError(t, err)
	}
	original := systemMemory
	runtimeLimit := debug.SetMemoryLimit(-1)
	t.Cleanup(func() {
		systemMemory = original
		debug.SetMemoryLimit(runtimeLimit)
	})
	systemMemory = func() (uint64, error) { return 2 << 30, nil }

	t.Run("from the function's memory", func(t *testing.T) {
		debug.SetMemoryLimit(math.MaxInt64)
		prepare(t)
		assert.Equal(t, "1932735276", os.Getenv("GOMEMLIMIT"), "90% of 2 GiB")
		assert.EqualValues(t, 1932735276, debug.SetMemoryLimit(-1), "the server runs in this process, whose runtime read GOMEMLIMIT at its start")
	})
	t.Run("a limit of its own wins", func(t *testing.T) {
		debug.SetMemoryLimit(math.MaxInt64)
		prepare(t, "GOMEMLIMIT", "1GiB")
		assert.Equal(t, "1GiB", os.Getenv("GOMEMLIMIT"))
		assert.EqualValues(t, int64(math.MaxInt64), debug.SetMemoryLimit(-1))
	})
	t.Run("a local run keeps the server's own detection", func(t *testing.T) {
		debug.SetMemoryLimit(math.MaxInt64)
		prepare(t, "VERCEL_ENV", "", "CLOUD_DATABASE_URL", "")
		assert.Empty(t, os.Getenv("GOMEMLIMIT"))
		assert.EqualValues(t, int64(math.MaxInt64), debug.SetMemoryLimit(-1))
	})
}

func TestPrepareServerExportsTelemetryOnlyWithAnOTLPEndpoint(t *testing.T) {
	prepare := func(t *testing.T, endpoint string, env ...string) {
		t.Helper()
		setLauncherEnv(t, t.TempDir())
		t.Setenv("VERCEL_ENV", "production")
		t.Setenv("CLOUD_DATABASE_URL", pooledURL)
		t.Setenv("PORT", "34567")
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", endpoint)
		t.Setenv("NEXTGEN_INSTRUMENTATION_LOG_EXPORTER_TYPE", "stderr")
		for i := 0; i+1 < len(env); i += 2 {
			t.Setenv(env[i], env[i+1])
		}
		_, err := prepareServer(nil)
		require.NoError(t, err)
	}

	t.Run("without, off Vercel", func(t *testing.T) {
		prepare(t, "", "VERCEL_ENV", "", "CLOUD_DATABASE_URL", "")
		assert.Empty(t, os.Getenv("NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_TYPE"), "no exporter would retry localhost:4318")
		assert.Empty(t, os.Getenv("NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_TYPE"))
		assert.Empty(t, os.Getenv("NEXTGEN_INSTRUMENTATION_SERVICE_NAME"))
		assert.Empty(t, os.Getenv("NEXTGEN_INSTRUMENTATION_SERVICE_VERSION"))
	})
	t.Run("a drop of its own wins", func(t *testing.T) {
		prepare(t, "https://otlp.example.com/otlp", "NEXTGEN_INSTRUMENTATION_METRIC_DROP", "ogen.server.duration")
		assert.Equal(t, "ogen.server.duration", os.Getenv("NEXTGEN_INSTRUMENTATION_METRIC_DROP"))
	})
	t.Run("an empty drop keeps every instrument", func(t *testing.T) {
		prepare(t, "https://otlp.example.com/otlp", "NEXTGEN_INSTRUMENTATION_METRIC_DROP", "")
		assert.Empty(t, os.Getenv("NEXTGEN_INSTRUMENTATION_METRIC_DROP"))
	})
	t.Run("without spans nothing replaces the histograms", func(t *testing.T) {
		prepare(t, "https://otlp.example.com/otlp", "NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_TYPE", "none")
		_, set := os.LookupEnv("NEXTGEN_INSTRUMENTATION_METRIC_DROP")
		assert.False(t, set)
	})
	t.Run("the commit is the version", func(t *testing.T) {
		buildCommit = func() string { return "0123456789abcdef0123456789abcdef01234567" }
		t.Cleanup(func() { buildCommit = build.Commit })
		prepare(t, "https://otlp.example.com/otlp")
		assert.Equal(t, "0123456789ab", os.Getenv("NEXTGEN_INSTRUMENTATION_SERVICE_VERSION"))
	})
	t.Run("a version of its own wins", func(t *testing.T) {
		buildCommit = func() string { return "0123456789abcdef0123456789abcdef01234567" }
		t.Cleanup(func() { buildCommit = build.Commit })
		prepare(t, "https://otlp.example.com/otlp", "NEXTGEN_INSTRUMENTATION_SERVICE_VERSION", "canary")
		assert.Equal(t, "canary", os.Getenv("NEXTGEN_INSTRUMENTATION_SERVICE_VERSION"))
	})
	t.Run("an unstamped build keeps the release", func(t *testing.T) {
		buildCommit = func() string { return "unknown" }
		t.Cleanup(func() { buildCommit = build.Commit })
		prepare(t, "https://otlp.example.com/otlp")
		assert.Empty(t, os.Getenv("NEXTGEN_INSTRUMENTATION_SERVICE_VERSION"))
	})
	t.Run("with", func(t *testing.T) {
		prepare(t, "https://otlp.example.com/otlp")
		for _, signal := range []string{"TRACE", "METRIC"} {
			prefix := "NEXTGEN_INSTRUMENTATION_" + signal + "_EXPORTER_"
			assert.Equal(t, "http", os.Getenv(prefix+"TYPE"), signal)
			assert.NotEmpty(t, os.Getenv(prefix+"BATCH_DURATION"), "the cloud names its export cadence")
		}
		assert.Equal(t, "stderr", os.Getenv("NEXTGEN_INSTRUMENTATION_LOG_EXPORTER_TYPE"), "a configured exporter wins")
		assert.Equal(t, "zitadel.server", os.Getenv("NEXTGEN_INSTRUMENTATION_SERVICE_NAME"))
		assert.Empty(t, os.Getenv("OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE"), "the backend chooses the temporality")
		assert.Equal(t, "1s", os.Getenv("NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_BATCH_DURATION"), "little is lost with a container that crashes")
		assert.Equal(t, "10s", os.Getenv("NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_BATCH_DURATION"))
		assert.Equal(t, "db.client.operation.duration,ogen.server.duration", os.Getenv("NEXTGEN_INSTRUMENTATION_METRIC_DROP"), "spans carry the same latency")
		for name := range strings.SplitSeq(os.Getenv("NEXTGEN_INSTRUMENTATION_METRIC_DROP"), ",") {
			assert.Contains(t, zotel.DroppableInstruments(), name, "an unknown name would stop every cold start")
		}
		assert.Equal(t, ":34567", os.Getenv("NEXTGEN_SERVER_ADDRESS"))
		assert.Equal(t, "true", os.Getenv("NEXTGEN_INSTRUMENTATION_TRACE_TRUST_REMOTE_SPANS"), "server spans continue Vercel's trace")
		assert.Empty(t, os.Getenv("NEXTGEN_INSTRUMENTATION_IDLE_FLUSH"), "a container exports on its own timers")
		assert.Equal(t, "true", os.Getenv("NEXTGEN_INSTRUMENTATION_LOG_ERRORS_STACK_TRACE"), "error lines link to their code")
	})
	t.Run("on Vercel the log drain carries the logs", func(t *testing.T) {
		prepare(t, "https://otlp.example.com/otlp", "NEXTGEN_INSTRUMENTATION_LOG_EXPORTER_TYPE", "")
		assert.Empty(t, os.Getenv("NEXTGEN_INSTRUMENTATION_LOG_EXPORTER_TYPE"), "each record would arrive twice")
		assert.Equal(t, "http", os.Getenv("NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_TYPE"))
	})
	t.Run("a logs endpoint of its own exports the logs", func(t *testing.T) {
		prepare(t, "https://otlp.example.com/otlp", "NEXTGEN_INSTRUMENTATION_LOG_EXPORTER_TYPE", "", "OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", "https://otlp.example.com/v1/logs")
		assert.Equal(t, "http", os.Getenv("NEXTGEN_INSTRUMENTATION_LOG_EXPORTER_TYPE"))
		assert.Equal(t, "1s", os.Getenv("NEXTGEN_INSTRUMENTATION_LOG_EXPORTER_BATCH_DURATION"))
	})
	t.Run("a local run exports the logs", func(t *testing.T) {
		prepare(t, "https://otlp.example.com/otlp", "NEXTGEN_INSTRUMENTATION_LOG_EXPORTER_TYPE", "", "VERCEL_ENV", "", "CLOUD_DATABASE_URL", "")
		assert.Equal(t, "http", os.Getenv("NEXTGEN_INSTRUMENTATION_LOG_EXPORTER_TYPE"))
	})
	t.Run("trust of its own wins", func(t *testing.T) {
		prepare(t, "https://otlp.example.com/otlp", "NEXTGEN_INSTRUMENTATION_TRACE_TRUST_REMOTE_SPANS", "false")
		assert.Equal(t, "false", os.Getenv("NEXTGEN_INSTRUMENTATION_TRACE_TRUST_REMOTE_SPANS"))
	})
	t.Run("a local run trusts no traceparent", func(t *testing.T) {
		prepare(t, "https://otlp.example.com/otlp", "VERCEL_ENV", "", "CLOUD_DATABASE_URL", "")
		assert.Empty(t, os.Getenv("NEXTGEN_INSTRUMENTATION_TRACE_TRUST_REMOTE_SPANS"), "no edge stands in front of it")
		assert.Empty(t, os.Getenv("NEXTGEN_INSTRUMENTATION_LOG_ERRORS_STACK_TRACE"), "a local run keeps the server's default")
	})
	t.Run("the resource names the environment and the region", func(t *testing.T) {
		prepare(t, "https://otlp.example.com/otlp", "VERCEL_REGION", "fra1")
		assert.Equal(t, "deployment.environment.name=production,deployment.environment=production,cloud.region=fra1", os.Getenv("OTEL_RESOURCE_ATTRIBUTES"))
	})
	t.Run("attributes of its own win", func(t *testing.T) {
		prepare(t, "https://otlp.example.com/otlp", "VERCEL_REGION", "fra1", "OTEL_RESOURCE_ATTRIBUTES", "deployment.environment.name=staging,cloud.region=eu")
		assert.Equal(t, "deployment.environment.name=staging,cloud.region=eu", os.Getenv("OTEL_RESOURCE_ATTRIBUTES"))
	})
}

func TestPrepareServerExportsOnlyToANamedEndpoint(t *testing.T) {
	prepare := func(t *testing.T, env map[string]string) {
		t.Helper()
		setLauncherEnv(t, t.TempDir())
		t.Setenv("VERCEL_ENV", "production")
		t.Setenv("CLOUD_DATABASE_URL", pooledURL)
		t.Setenv("PORT", "34567")
		for k, v := range env {
			t.Setenv(k, v)
		}
		_, err := prepareServer(nil)
		require.NoError(t, err)
	}

	t.Run("a signal's own endpoint turns on only that signal", func(t *testing.T) {
		prepare(t, map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "https://otlp.example.com/v1/traces"})
		assert.Equal(t, "http", os.Getenv("NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_TYPE"))
		assert.Equal(t, "1s", os.Getenv("NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_BATCH_DURATION"))
		assert.Empty(t, os.Getenv("NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_TYPE"))
		assert.Empty(t, os.Getenv("NEXTGEN_INSTRUMENTATION_LOG_EXPORTER_TYPE"))
		assert.Equal(t, "zitadel.server", os.Getenv("NEXTGEN_INSTRUMENTATION_SERVICE_NAME"))
	})
	t.Run("no endpoint exports only the spans, to Vercel, and still serves", func(t *testing.T) {
		prepare(t, map[string]string{"DD_API_KEY": "key123", "DD_SITE": "datadoghq.eu"})
		assert.Empty(t, os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"), "no vendor key picks a backend")
		assert.Equal(t, collectorAddress, os.Getenv("NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_ENDPOINT"))
		assert.Empty(t, os.Getenv("NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_TYPE"), "Vercel's collector refuses metrics")
		assert.Empty(t, os.Getenv("NEXTGEN_INSTRUMENTATION_LOG_EXPORTER_TYPE"))
		assert.Equal(t, "true", os.Getenv("NEXTGEN_INSTRUMENTATION_LOG_ERRORS_STACK_TRACE"), "the log drain carries error lines without an exporter")
	})
}

func TestSpansGoToVercelsCollectorWithoutAnEndpointOfTheirOwn(t *testing.T) {
	const socket = "/run/vercel/otel.sock"
	for name, tt := range map[string]struct {
		env      map[string]string
		daemon   bool
		endpoint string
	}{
		"a container":                    {endpoint: collectorAddress},
		"a preview":                      {env: map[string]string{"VERCEL_ENV": "preview", "VERCEL_GIT_COMMIT_REF": "feature"}, endpoint: collectorAddress},
		"the daemon":                     {env: map[string]string{collectorSocketVar: socket}, daemon: true, endpoint: "unix://" + socket},
		"the daemon without a socket":    {daemon: true},
		"an endpoint for spans":          {env: map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "https://otlp.example.com/v1/traces"}},
		"an endpoint for every signal":   {env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "https://otlp.example.com"}},
		"an endpoint for only metrics":   {env: map[string]string{"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": "https://otlp.example.com/v1/metrics"}, endpoint: collectorAddress},
		"a container that is not Vercel": {env: map[string]string{"NEXTGEN_ENV": "production", "NEXTGEN_SERVER_PUBLIC_BASE": "https://zitadel.example"}},
	} {
		t.Run(name, func(t *testing.T) {
			setLauncherEnv(t, t.TempDir())
			t.Setenv(collectorSocketVar, "")
			t.Setenv("VERCEL_ENV", "production")
			t.Setenv("CLOUD_DATABASE_URL", pooledURL)
			t.Setenv("PORT", "34567")
			for key, value := range tt.env {
				t.Setenv(key, value)
			}

			_, err := prepareServing(nil, tt.daemon)
			require.NoError(t, err)

			assert.Equal(t, tt.endpoint, os.Getenv("NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_ENDPOINT"))
			if tt.endpoint != "" {
				assert.Equal(t, "http", os.Getenv("NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_TYPE"))
				assert.Equal(t, "true", os.Getenv("NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_INSECURE"))
				assert.Equal(t, "zitadel.server", os.Getenv("NEXTGEN_INSTRUMENTATION_SERVICE_NAME"))
				assert.Equal(t, "true", os.Getenv("NEXTGEN_INSTRUMENTATION_TRACE_TRUST_REMOTE_SPANS"), "the spans join Vercel's trace")
			}
		})
	}
}

func TestConsoleOrigins(t *testing.T) {
	setLauncherEnv(t, t.TempDir())
	t.Setenv("VERCEL_URL", "nextgen-preview-cloud-abc123-zitadel.vercel.app")
	t.Setenv("VERCEL_BRANCH_URL", "nextgen-preview-cloud-git-feature-zitadel.vercel.app")

	t.Setenv("VERCEL_PROJECT_PRODUCTION_URL", "preview.zitadel.com")

	previewHosts := "https://nextgen-preview-cloud-abc123-zitadel.vercel.app,https://nextgen-preview-cloud-git-feature-zitadel.vercel.app"
	assert.Equal(t, previewHosts, consoleOrigins("preview", ""),
		"a preview serves the console on its own URL and its branch's, never on the production domain")
	assert.Equal(t, "https://console.example.com,"+previewHosts, consoleOrigins("preview", " https://console.example.com "),
		"a configured custom domain keeps Vercel's hosts beside it")
	assert.Equal(t, previewHosts, consoleOrigins("preview", previewHosts), "a second call adds nothing")
	assert.Equal(t, previewHosts+",https://preview.zitadel.com", consoleOrigins("production", ""),
		"production also serves it on the production domain")

	t.Setenv("VERCEL_URL", "")
	t.Setenv("VERCEL_BRANCH_URL", "")
	assert.Empty(t, consoleOrigins("", ""), "a local run names none")
}

func TestPublicBase(t *testing.T) {
	setLauncherEnv(t, t.TempDir())
	t.Setenv("VERCEL_PROJECT_PRODUCTION_URL", "nextgen-preview-cloud.vercel.app")
	t.Setenv("VERCEL_BRANCH_URL", "nextgen-preview-cloud-git-feature-zitadel.vercel.app")
	t.Setenv("VERCEL_URL", "nextgen-preview-cloud-abc123-zitadel.vercel.app")

	assert.Equal(t, "https://nextgen-preview-cloud.vercel.app", publicBase("production"))
	assert.Equal(t, "https://nextgen-preview-cloud-git-feature-zitadel.vercel.app", publicBase("preview"), "a preview keeps its branch's stable URL")
	assert.Equal(t, "https://nextgen-preview-cloud-abc123-zitadel.vercel.app", publicBase("development"))

	t.Setenv("VERCEL_BRANCH_URL", "")
	assert.Equal(t, "https://nextgen-preview-cloud-abc123-zitadel.vercel.app", publicBase("preview"))

	t.Setenv("VERCEL_URL", "")
	assert.Empty(t, publicBase(""), "a local run keeps the server's default")
}

func TestPrepareServerRendersTheBootstrapAdminDocument(t *testing.T) {
	dataDir := t.TempDir()
	setLauncherEnv(t, dataDir)
	doc := `{"header":{"version":1,"id":"user_platformadmin"},"authenticators":{}}`
	t.Setenv("BOOTSTRAP_ADMIN_USER_JSON_B64", base64.StdEncoding.EncodeToString([]byte(doc)))

	args, err := prepareServer([]string{"--disable-master-key-generation"})
	require.NoError(t, err)

	adminPath := filepath.Join(dataDir, "admin-user.json")
	assert.Equal(t, []string{"server", "--config", filepath.Join(dataDir, "nextgen.yaml"), "--migrate", "--user-file", adminPath, "--disable-master-key-generation"}, args)
	written, err := os.ReadFile(adminPath)
	require.NoError(t, err)
	assert.Equal(t, doc, string(written))
	assert.Empty(t, os.Getenv("BOOTSTRAP_ADMIN_USER_JSON_B64"))
}

func TestPrepareServerMakesTheBootstrapAdminTheRootAccount(t *testing.T) {
	setLauncherEnv(t, t.TempDir())
	doc := `{"header":{"version":1,"project_id":"proj_platform","id":"user_platformadmin"},"authenticators":{}}`
	t.Setenv("BOOTSTRAP_ADMIN_USER_JSON_B64", base64.StdEncoding.EncodeToString([]byte(doc)))

	_, err := prepareServer(nil)
	require.NoError(t, err)
	assert.Equal(t, "user_platformadmin", os.Getenv("NEXTGEN_PLATFORM_ROOT_USER_ID"))
	assert.Empty(t, os.Getenv("NEXTGEN_PLATFORM_OPERATORS"), "the root account is a platform admin by being root")
}

func TestPrepareServerKeepsAConfiguredRootAccount(t *testing.T) {
	setLauncherEnv(t, t.TempDir())
	doc := `{"header":{"version":1,"id":"user_platformadmin"},"authenticators":{}}`
	t.Setenv("BOOTSTRAP_ADMIN_USER_JSON_B64", base64.StdEncoding.EncodeToString([]byte(doc)))
	t.Setenv("NEXTGEN_PLATFORM_ROOT_USER_ID", "user_root")

	_, err := prepareServer(nil)
	require.NoError(t, err)
	assert.Equal(t, "user_root", os.Getenv("NEXTGEN_PLATFORM_ROOT_USER_ID"))
}

func TestPrepareServerNamesNoRootWithoutABootstrapAdmin(t *testing.T) {
	setLauncherEnv(t, t.TempDir())

	_, err := prepareServer(nil)
	require.NoError(t, err)
	assert.Empty(t, os.Getenv("NEXTGEN_PLATFORM_ROOT_USER_ID"))
}

func TestPrepareServerLocallyKeepsTheConfiguredDatabase(t *testing.T) {
	setLauncherEnv(t, t.TempDir())
	t.Setenv("NEXTGEN_DATABASE_POSTGRES", "postgres://local/db")

	_, err := prepareServer(nil)
	require.NoError(t, err)

	assert.Equal(t, "postgres://local/db", os.Getenv("NEXTGEN_DATABASE_POSTGRES"), "without CLOUD_DATABASE_URL a local run keeps its own database")
}

// Only a local run serving its own database migrates when it starts: no build
// step ran for it. A deployment, or a local run against a cloud database,
// never changes a schema by starting.
func TestPrepareServerMigratesOnlyALocalRunsOwnDatabase(t *testing.T) {
	for _, tc := range []struct {
		name, env, databaseURL string
		migrates               bool
	}{
		{name: "by hand", env: "", migrates: true},
		{name: "vercel dev", env: "development", migrates: true},
		{name: "local against a cloud database", env: "", databaseURL: pooledURL},
		{name: "preview", env: "preview", databaseURL: pooledURL},
		{name: "production", env: "production", databaseURL: pooledURL},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setLauncherEnv(t, t.TempDir())
			t.Setenv("VERCEL_ENV", tc.env)
			t.Setenv("VERCEL_GIT_COMMIT_REF", branch)
			t.Setenv("CLOUD_DATABASE_URL", tc.databaseURL)

			args, err := prepareServer(nil)
			require.NoError(t, err)

			assert.Equal(t, tc.migrates, slices.Contains(args, "--migrate"), "args: %q", args)
		})
	}
}

func TestPrepareServerRefusesBadInput(t *testing.T) {
	cases := map[string]func(t *testing.T){
		"--migrate so a serving function can never change the schema": func(t *testing.T) {
			_, err := prepareServer([]string{"--migrate"})
			assert.ErrorContains(t, err, "refusing --migrate")
			_, err = prepareServer([]string{"--migrate=true"})
			assert.ErrorContains(t, err, "refusing --migrate")
		},
		"a missing master key": func(t *testing.T) {
			t.Setenv("MASTER_KEY_PEM_B64", "")
			_, err := prepareServer(nil)
			assert.ErrorContains(t, err, "MASTER_KEY_PEM_B64 must be set")
		},
		"a key that is not a PEM block": func(t *testing.T) {
			t.Setenv("MASTER_KEY_PEM_B64", base64.StdEncoding.EncodeToString([]byte("not a key")))
			_, err := prepareServer(nil)
			assert.ErrorContains(t, err, "is neither an AES-256 JSON Web Key nor an RSA private key")
		},
		"a missing key id, which would orphan the wrapped keys on the next change": func(t *testing.T) {
			t.Setenv("MASTER_KEY_ID", "")
			_, err := prepareServer(nil)
			assert.ErrorContains(t, err, "MASTER_KEY_ID must be set")
		},
		"an invalid key id": func(t *testing.T) {
			t.Setenv("MASTER_KEY_ID", "bad id:")
			_, err := prepareServer(nil)
			assert.ErrorContains(t, err, "MASTER_KEY_ID must be set and match")
		},
		"a deployment without a database, which would silently serve from SQLite in /tmp": func(t *testing.T) {
			for _, env := range []string{"production", "preview"} {
				t.Setenv("VERCEL_ENV", env)
				_, err := prepareServer(nil)
				assert.ErrorContains(t, err, "CLOUD_DATABASE_URL must be set for a "+env+" deployment")
			}
		},
		"a preview that does not know its branch": func(t *testing.T) {
			t.Setenv("VERCEL_ENV", "preview")
			t.Setenv("CLOUD_DATABASE_URL", pooledURL)
			_, err := prepareServer(nil)
			assert.ErrorContains(t, err, "needs its Git branch")
		},
		"a bootstrap admin document without a user id, which would start the cloud without an operator": func(t *testing.T) {
			t.Setenv("BOOTSTRAP_ADMIN_USER_JSON_B64", base64.StdEncoding.EncodeToString([]byte(`{"header":{"version":1},"authenticators":{}}`)))
			_, err := prepareServer(nil)
			assert.ErrorContains(t, err, "names no user id")
		},
		"a bootstrap admin document that does not decode": func(t *testing.T) {
			t.Setenv("BOOTSTRAP_ADMIN_USER_JSON_B64", base64.StdEncoding.EncodeToString([]byte(`{"header":"x","authenticators":{}}`)))
			_, err := prepareServer(nil)
			assert.ErrorContains(t, err, "does not decode to a bootstrap user document")
		},
		"a database URL that is not a postgres URL": func(t *testing.T) {
			t.Setenv("CLOUD_DATABASE_URL", "host=db user=u")
			_, err := prepareServer(nil)
			assert.ErrorContains(t, err, "must be postgres:// or postgresql:// URLs")
		},
		"a previous key without its id, or the reverse": func(t *testing.T) {
			t.Setenv("MASTER_KEY_PREVIOUS_PEM_B64", base64.StdEncoding.EncodeToString([]byte(testPEM)))
			_, err := prepareServer(nil)
			assert.ErrorContains(t, err, "MASTER_KEY_PREVIOUS_PEM_B64 and MASTER_KEY_PREVIOUS_ID go together")
			t.Setenv("MASTER_KEY_PREVIOUS_PEM_B64", "")
			t.Setenv("MASTER_KEY_PREVIOUS_ID", "cloud-2026-09")
			_, err = prepareServer(nil)
			assert.ErrorContains(t, err, "go together")
		},
		"a previous key that is the current one": func(t *testing.T) {
			t.Setenv("MASTER_KEY_PREVIOUS_PEM_B64", base64.StdEncoding.EncodeToString([]byte(testPEM)))
			t.Setenv("MASTER_KEY_PREVIOUS_ID", "cloud-2026-10")
			_, err := prepareServer(nil)
			assert.ErrorContains(t, err, `MASTER_KEY_PREVIOUS_ID "cloud-2026-10" is the current key's id`)
		},
		"a previous key that is not a PEM block": func(t *testing.T) {
			t.Setenv("MASTER_KEY_PREVIOUS_PEM_B64", base64.StdEncoding.EncodeToString([]byte("not a key")))
			t.Setenv("MASTER_KEY_PREVIOUS_ID", "cloud-2026-09")
			_, err := prepareServer(nil)
			assert.ErrorContains(t, err, "MASTER_KEY_PREVIOUS_PEM_B64 is neither an AES-256 JSON Web Key nor an RSA private key")
		},
		"a bootstrap document that is not one": func(t *testing.T) {
			t.Setenv("BOOTSTRAP_ADMIN_USER_JSON_B64", base64.StdEncoding.EncodeToString([]byte(`{"user":"x"}`)))
			_, err := prepareServer(nil)
			assert.ErrorContains(t, err, "does not decode to a bootstrap user document")
		},
		"a deployment without a cron secret, which would never purge expired audit events": func(t *testing.T) {
			t.Setenv("CLOUD_DATABASE_URL", pooledURL)
			t.Setenv("VERCEL_GIT_COMMIT_REF", branch)
			t.Setenv("CRON_SECRET", "")
			for _, env := range []string{"production", "preview"} {
				t.Setenv("VERCEL_ENV", env)
				_, err := prepareServer(nil)
				assert.ErrorContains(t, err, "CRON_SECRET must be set for a "+env+" deployment")
			}
		},
		"a cron secret short enough to guess": func(t *testing.T) {
			t.Setenv("CRON_SECRET", "0123456789")
			_, err := prepareServer(nil)
			assert.ErrorContains(t, err, "CRON_SECRET must be at least 16 printable ASCII characters")
		},
	}
	for name, check := range cases {
		t.Run(name, func(t *testing.T) {
			setLauncherEnv(t, t.TempDir())
			check(t)
		})
	}
}

// A deployment's build seeded its database, so its function starts with
// --seed=false and gets no copy of the admin document. A local run has no
// build step and seeds when it starts.
func TestPrepareServerSeedsOnlyALocalRun(t *testing.T) {
	for _, tc := range []struct {
		name, env, databaseURL string
		seeds                  bool
	}{
		{name: "by hand", env: "", seeds: true},
		{name: "vercel dev", env: "development", seeds: true},
		{name: "local against a cloud database", env: "", databaseURL: pooledURL, seeds: true},
		{name: "preview", env: "preview", databaseURL: pooledURL},
		{name: "production", env: "production", databaseURL: pooledURL},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dataDir := t.TempDir()
			setLauncherEnv(t, dataDir)
			t.Setenv("VERCEL_ENV", tc.env)
			t.Setenv("VERCEL_GIT_COMMIT_REF", branch)
			t.Setenv("CLOUD_DATABASE_URL", tc.databaseURL)
			t.Setenv("BOOTSTRAP_ADMIN_USER_JSON_B64", base64.StdEncoding.EncodeToString([]byte(testAdminDocument)))

			args, err := prepareServer(nil)
			require.NoError(t, err)

			assert.Equal(t, !tc.seeds, slices.Contains(args, "--seed=false"), "args: %q", args)
			assert.Equal(t, tc.seeds, slices.Contains(args, "--user-file"), "args: %q", args)
			assert.NotContains(t, args, "--require-schema", "a Vercel function's build migrated; a cold start skips the check")
			adminPath := filepath.Join(dataDir, adminFile)
			if tc.seeds {
				assert.FileExists(t, adminPath)
			} else {
				assert.NoFileExists(t, adminPath)
			}
			assert.Empty(t, os.Getenv("BOOTSTRAP_ADMIN_USER_JSON_B64"), "the server process never carries the document")
			assert.Equal(t, "user_platformadmin", os.Getenv("NEXTGEN_PLATFORM_ROOT_USER_ID"))
		})
	}
}

const testAdminDocument = `{"header":{"version":1,"id":"user_platformadmin"},"authenticators":{}}`

// stubSeedLock records the databases the launcher locks to seed and runs the
// seeding without connecting anywhere.
func stubSeedLock(t *testing.T) *[]string {
	t.Helper()
	locked := &[]string{}
	previous := withSeedLock
	withSeedLock = func(_ context.Context, dsn string, seed func() error) error {
		*locked = append(*locked, dsn)
		return seed()
	}
	t.Cleanup(func() { withSeedLock = previous })
	return locked
}

// stubExecuteServer records the server commands the launcher runs.
func stubExecuteServer(t *testing.T, run func(args []string) error) *[][]string {
	t.Helper()
	executed := &[][]string{}
	previous := executeServer
	executeServer = func(args []string) error {
		*executed = append(*executed, args)
		if run == nil {
			return nil
		}
		return run(args)
	}
	t.Cleanup(func() { executeServer = previous })
	return executed
}

// The build seeds with the function's own configuration: the same master key,
// admin and public base, through the pooled URL the function serves from, so
// what it seeds is what the function then serves. Only the lock needs the
// direct URL.
func TestRunSeedSeedsAPreviewWithTheFunctionsConfiguration(t *testing.T) {
	dataDir := t.TempDir()
	configPath, adminPath := filepath.Join(dataDir, configFile), filepath.Join(dataDir, adminFile)
	locked := stubSeedLock(t)
	var seeded string
	executed := stubExecuteServer(t, func([]string) error {
		seeded = os.Getenv("NEXTGEN_DATABASE_POSTGRES")
		assert.FileExists(t, configPath, "the seeding reads the master key from the config file")
		assert.FileExists(t, adminPath)
		return nil
	})
	setLauncherEnv(t, dataDir)
	t.Setenv("VERCEL_ENV", "preview")
	t.Setenv("VERCEL_GIT_COMMIT_REF", branch)
	t.Setenv("VERCEL_BRANCH_URL", "cloud-git-feature-zitadel.vercel.app")
	t.Setenv("VERCEL_URL", "cloud-abc1234de-zitadel.vercel.app")
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)
	t.Setenv("BOOTSTRAP_ADMIN_USER_JSON_B64", base64.StdEncoding.EncodeToString([]byte(testAdminDocument)))

	require.NoError(t, runSeed())

	assert.Equal(t, [][]string{{"seed", "--config", configPath, "--user-file", adminPath}}, *executed)
	require.Len(t, *locked, 1)
	lockedURL, err := url.Parse((*locked)[0])
	require.NoError(t, err)
	assert.Equal(t, "eu-central.pg.psdb.cloud:5432", lockedURL.Host, "the lock is a session's, which the pooler cannot hold")
	assert.Equal(t, "/"+previewName(t), lockedURL.Path)
	seededURL, err := url.Parse(seeded)
	require.NoError(t, err)
	assert.Equal(t, "eu-central.pg.psdb.cloud:6432", seededURL.Host, "seeded the way the function serves")
	assert.Equal(t, "/"+previewName(t), seededURL.Path)
	assert.Equal(t, "https://cloud-git-feature-zitadel.vercel.app", os.Getenv("NEXTGEN_SERVER_PUBLIC_BASE"),
		"the platform project's primary origin is where the function will be reached")
	assert.Equal(t, "true", os.Getenv("NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT"))
	assert.Equal(t, "user_platformadmin", os.Getenv("NEXTGEN_PLATFORM_ROOT_USER_ID"))
	assert.NoFileExists(t, configPath, "the build machine keeps no copy of the master key")
	assert.NoFileExists(t, adminPath)
}

func TestRunSeedSeedsProductionInPlace(t *testing.T) {
	dataDir := t.TempDir()
	locked := stubSeedLock(t)
	executed := stubExecuteServer(t, nil)
	setLauncherEnv(t, dataDir)
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("VERCEL_GIT_COMMIT_REF", "main")
	t.Setenv("VERCEL_PROJECT_PRODUCTION_URL", "zitadel.example")
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)

	require.NoError(t, runSeed())

	assert.Equal(t, [][]string{{"seed", "--config", filepath.Join(dataDir, configFile)}}, *executed)
	assert.Equal(t, []string{migratorURL}, *locked)
	assert.Equal(t, "https://zitadel.example", os.Getenv("NEXTGEN_SERVER_PUBLIC_BASE"))
}

// The seeding runs on a build machine. With an OTLP backend named, the server
// exports to it; the seeding, like the migration, sends it nothing, and so
// cannot fail or stall a build on a backend that does not answer.
func TestRunSeedExportsNoTelemetry(t *testing.T) {
	stubSeedLock(t)
	stubExecuteServer(t, nil)
	setLauncherEnv(t, t.TempDir())
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("VERCEL_GIT_COMMIT_REF", "main")
	t.Setenv("VERCEL_PROJECT_PRODUCTION_URL", "zitadel.example")
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "https://otlp.example/otlp")

	require.NoError(t, runSeed())

	for _, key := range []string{
		"NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_TYPE",
		"NEXTGEN_INSTRUMENTATION_METRIC_EXPORTER_TYPE",
		"NEXTGEN_INSTRUMENTATION_LOG_EXPORTER_TYPE",
	} {
		assert.Empty(t, os.Getenv(key), key)
	}
}

// A failed seeding fails the build, so the deployment that serves keeps
// serving; the files are removed all the same.
func TestRunSeedFailsTheBuildWhenTheSeedingFails(t *testing.T) {
	dataDir := t.TempDir()
	stubSeedLock(t)
	stubExecuteServer(t, func([]string) error { return fmt.Errorf("failed to deploy the platform project") })
	setLauncherEnv(t, dataDir)
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("VERCEL_GIT_COMMIT_REF", "main")
	t.Setenv("VERCEL_PROJECT_PRODUCTION_URL", "zitadel.example")
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)

	err := runSeed()
	require.ErrorContains(t, err, "failed to deploy the platform project")
	assert.NotErrorIs(t, err, errPrepareFailed)
	assert.NoFileExists(t, filepath.Join(dataDir, configFile))
}

// The seeding makes the public base the platform project's primary origin. A
// build that cannot tell where the deployment is served would seed the
// server's built-in default, and the console could not sign anyone in.
func TestRunSeedRefusesABuildThatDoesNotKnowItsURL(t *testing.T) {
	dataDir := t.TempDir()
	locked := stubSeedLock(t)
	executed := stubExecuteServer(t, nil)
	setLauncherEnv(t, dataDir)
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("VERCEL_GIT_COMMIT_REF", "main")
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)

	err := runSeed()
	require.ErrorIs(t, err, errPrepareFailed)
	assert.ErrorContains(t, err, "does not know the deployment's URL")
	assert.Empty(t, *executed)
	assert.Empty(t, *locked)
	assert.NoFileExists(t, filepath.Join(dataDir, configFile))
}

func TestRunSeedSeedsProductionOnlyFromItsBranch(t *testing.T) {
	locked := stubSeedLock(t)
	executed := stubExecuteServer(t, nil)
	setLauncherEnv(t, t.TempDir())
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("VERCEL_GIT_COMMIT_REF", branch)
	t.Setenv("VERCEL_PROJECT_PRODUCTION_URL", "zitadel.example")
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)

	err := runSeed()
	require.ErrorIs(t, err, errPrepareFailed)
	assert.ErrorContains(t, err, "refusing to change production")
	assert.Empty(t, *executed)
	assert.Empty(t, *locked)
}

// A local run has no build step: its server seeds when it starts
// (TestPrepareServerSeedsOnlyALocalRun).
func TestRunSeedLeavesALocalRunToItsStart(t *testing.T) {
	locked := stubSeedLock(t)
	executed := stubExecuteServer(t, nil)
	setLauncherEnv(t, t.TempDir())

	require.NoError(t, runSeed())
	assert.Empty(t, *executed)
	assert.Empty(t, *locked)
}

// setCellEnv is the environment a service of the cells trial starts with: every
// cell's variables, whichever cell it serves.
func setCellEnv(t *testing.T, dataDir string) {
	t.Helper()
	setLauncherEnv(t, dataDir)
	for _, key := range []string{"NEXTGEN_ROLE", "NEXTGEN_CELL_ID", "NEXTGEN_CELL_JURISDICTION", "NEXTGEN_CELL_PLATFORM_URL"} {
		t.Setenv(key, "")
		require.NoError(t, os.Unsetenv(key))
	}
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("VERCEL_GIT_COMMIT_REF", "main")
	t.Setenv("VERCEL_PROJECT_PRODUCTION_URL", "cells.example")
	t.Setenv("CELL_EU1_NEXTGEN_ROLE", "platform")
	t.Setenv("CELL_EU1_CLOUD_DATABASE_URL", "postgresql://eu1")
	t.Setenv("CELL_US1_NEXTGEN_ROLE", "cell")
	t.Setenv("CELL_US1_CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("CELL_US1_CLOUD_MIGRATOR_DATABASE_URL", migratorURL)
	t.Setenv("CELL_US1_NEXTGEN_CELL_PLATFORM_URL", "http://platform.internal")
}

func TestEnterCellKeepsOnlyTheCellsOwnVariables(t *testing.T) {
	setCellEnv(t, t.TempDir())

	require.NoError(t, enterCell("us1"))

	assert.Equal(t, "us1", os.Getenv("NEXTGEN_CELL_ID"))
	assert.Equal(t, "cell", os.Getenv("NEXTGEN_ROLE"))
	assert.Equal(t, pooledURL, os.Getenv("CLOUD_DATABASE_URL"))
	assert.Equal(t, "http://platform.internal", os.Getenv("NEXTGEN_CELL_PLATFORM_URL"))
	for _, entry := range os.Environ() {
		assert.False(t, strings.HasPrefix(entry, cellVarPrefix), "%s is left", entry)
		assert.NotContains(t, entry, "postgresql://eu1", "another cell's login")
	}
}

func TestEnterCellRefusesACellItHasNoVariablesOf(t *testing.T) {
	setCellEnv(t, t.TempDir())
	assert.ErrorContains(t, enterCell("US-1"), "not a cell id")
	assert.ErrorContains(t, enterCell("jp1"), "no variable of the cell jp1")
}

func TestPrepareServerGivesACellNoPlatformSettings(t *testing.T) {
	setCellEnv(t, t.TempDir())
	require.NoError(t, enterCell("us1"))

	_, err := prepareServer(nil)
	require.NoError(t, err)

	for _, key := range []string{"NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT", "NEXTGEN_PLATFORM_ROOT_USER_ID"} {
		_, set := os.LookupEnv(key)
		assert.False(t, set, "the server refuses a cell with %s", key)
	}
	assert.Equal(t, "https://cells.example", os.Getenv("NEXTGEN_SERVER_PUBLIC_BASE"))
}

func TestRunSeedSeedsNoCell(t *testing.T) {
	locked := stubSeedLock(t)
	executed := stubExecuteServer(t, nil)
	setCellEnv(t, t.TempDir())
	require.NoError(t, enterCell("us1"))

	require.NoError(t, runSeed())
	assert.Empty(t, *executed)
	assert.Empty(t, *locked)
}

func TestPrepareMigrationMigratesACellWithoutItsRole(t *testing.T) {
	setCellEnv(t, t.TempDir())
	require.NoError(t, enterCell("us1"))

	_, err := prepareMigration(nil)
	require.NoError(t, err)

	assert.Equal(t, migratorURL, os.Getenv("NEXTGEN_DATABASE_POSTGRES"))
	_, set := os.LookupEnv("NEXTGEN_ROLE")
	assert.False(t, set, "a build has no platform URL, which the server requires of a cell")
}

func TestPrepareMigrationCreatesAndMigratesAPreviewDatabase(t *testing.T) {
	calls := stubEnsureDatabase(t)
	setLauncherEnv(t, "")
	t.Setenv("VERCEL_ENV", "preview")
	t.Setenv("VERCEL_GIT_COMMIT_REF", branch)
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)

	args, err := prepareMigration(nil)
	require.NoError(t, err)

	assert.Equal(t, []string{"migrate"}, args)
	assert.Equal(t, []ensureCall{{migratorURL, previewName(t), branch}}, *calls,
		"the database is created through the base database of the preview cluster")
	migrated, err := url.Parse(os.Getenv("NEXTGEN_DATABASE_POSTGRES"))
	require.NoError(t, err)
	assert.Equal(t, "eu-central.pg.psdb.cloud:5432", migrated.Host, "the migration lock needs a session, which the pooler cannot hold")
	assert.Equal(t, "/"+previewName(t), migrated.Path)
	assert.Equal(t, defaultDataDir, os.Getenv("NEXTGEN_SERVER_DATA_DIR"))
}

func TestShouldRecreatePreviewOnMigrateError(t *testing.T) {
	assert.False(t, shouldRecreatePreviewOnMigrateError(nil))
	assert.False(t, shouldRecreatePreviewOnMigrateError(assert.AnError))
	assert.True(t, shouldRecreatePreviewOnMigrateError(fmt.Errorf(
		"unknown database error: detected 2 missing (out-of-order) migrations lower than database version (37): versions 34,35")))
	assert.True(t, shouldRecreatePreviewOnMigrateError(fmt.Errorf(
		"detected 1 missing (out-of-order) migration lower than database version (3): version 2")))
	assert.True(t, shouldRecreatePreviewOnMigrateError(fmt.Errorf(
		`launcher: unknown database error: ERROR: column "deployment_id" of relation "auth_attempts" already exists (SQLSTATE 42701)`)))
	assert.True(t, shouldRecreatePreviewOnMigrateError(fmt.Errorf(
		`launcher: unknown database error: ERROR: relation "jobs" already exists (SQLSTATE 42P07)`)))
}

func TestRunMigrateRecreatesPreviewOnOutOfOrder(t *testing.T) {
	ensureCalls := stubEnsureDatabase(t)
	var dropped []string
	previousDrop := dropDatabase
	dropDatabase = func(_ context.Context, _ string, idleBefore time.Time, names ...string) error {
		assert.True(t, idleBefore.IsZero(), "a recreate drops whatever the stamp says")
		dropped = append(dropped, names...)
		return nil
	}
	t.Cleanup(func() { dropDatabase = previousDrop })

	attempts := 0
	previousExec := executeServer
	executeServer = func([]string) error {
		attempts++
		if attempts == 1 {
			return fmt.Errorf("detected 2 missing (out-of-order) migrations lower than database version (37): versions 34,35")
		}
		return nil
	}
	t.Cleanup(func() { executeServer = previousExec })

	setLauncherEnv(t, "")
	t.Setenv("VERCEL_ENV", "preview")
	t.Setenv("VERCEL_GIT_COMMIT_REF", branch)
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)

	require.NoError(t, runMigrate(nil))
	assert.Equal(t, 2, attempts)
	assert.Equal(t, []string{previewName(t)}, dropped)
	assert.Len(t, *ensureCalls, 2, "ensure runs before each migrate attempt")
}

func TestRunMigrateRecreatesPreviewOnDuplicateColumn(t *testing.T) {
	ensureCalls := stubEnsureDatabase(t)
	var dropped []string
	previousDrop := dropDatabase
	dropDatabase = func(_ context.Context, _ string, idleBefore time.Time, names ...string) error {
		assert.True(t, idleBefore.IsZero(), "a recreate drops whatever the stamp says")
		dropped = append(dropped, names...)
		return nil
	}
	t.Cleanup(func() { dropDatabase = previousDrop })

	attempts := 0
	previousExec := executeServer
	executeServer = func([]string) error {
		attempts++
		if attempts == 1 {
			return fmt.Errorf(`unknown database error: ERROR: column "deployment_id" of relation "auth_attempts" already exists (SQLSTATE 42701)`)
		}
		return nil
	}
	t.Cleanup(func() { executeServer = previousExec })

	setLauncherEnv(t, "")
	t.Setenv("VERCEL_ENV", "preview")
	t.Setenv("VERCEL_GIT_COMMIT_REF", branch)
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)

	require.NoError(t, runMigrate(nil))
	assert.Equal(t, 2, attempts)
	assert.Equal(t, []string{previewName(t)}, dropped)
	assert.Len(t, *ensureCalls, 2)
}

func TestRunMigrateDoesNotDropProductionOnOutOfOrder(t *testing.T) {
	ensureCalls := stubEnsureDatabase(t)
	var dropped int
	previousDrop := dropDatabase
	dropDatabase = func(context.Context, string, time.Time, ...string) error {
		dropped++
		return nil
	}
	t.Cleanup(func() { dropDatabase = previousDrop })

	previousExec := executeServer
	executeServer = func([]string) error {
		return fmt.Errorf("detected 1 missing (out-of-order) migration lower than database version (3): version 2")
	}
	t.Cleanup(func() { executeServer = previousExec })

	setLauncherEnv(t, t.TempDir())
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("VERCEL_GIT_COMMIT_REF", "main")
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)

	err := runMigrate(nil)
	require.Error(t, err)
	assert.Zero(t, dropped)
	assert.Empty(t, *ensureCalls, "production creates no preview database")
}

// stubDropDatabase records what runDropPreview drops, through which URL and
// with which cutoff.
func stubDropDatabase(t *testing.T) (dsns, dropped *[]string, idleBefore *[]time.Time) {
	t.Helper()
	dsns, dropped, idleBefore = new([]string), new([]string), new([]time.Time)
	previousDrop := dropDatabase
	dropDatabase = func(_ context.Context, dsn string, cutoff time.Time, names ...string) error {
		*dsns = append(*dsns, dsn)
		*idleBefore = append(*idleBefore, cutoff)
		*dropped = append(*dropped, names...)
		return nil
	}
	t.Cleanup(func() { dropDatabase = previousDrop })
	return dsns, dropped, idleBefore
}

// stubListDatabases makes the preview cluster hold databases.
func stubListDatabases(t *testing.T, databases ...previewDatabase) {
	t.Helper()
	previousList := listDatabases
	listDatabases = func(_ context.Context, dsn string) ([]previewDatabase, error) {
		assert.Equal(t, migratorURL, dsn)
		return databases, nil
	}
	t.Cleanup(func() { listDatabases = previousList })
}

func stamped(t *testing.T, name, ref string, deployedAt time.Time) previewDatabase {
	t.Helper()
	stamp, err := json.Marshal(map[string]string{"branch": ref, "deployed_at": deployedAt.UTC().Format(time.RFC3339)})
	require.NoError(t, err)
	return previewDatabase{name: name, stamp: string(stamp)}
}

func TestRunDropPreviewDropsTheBranchesDatabases(t *testing.T) {
	dsns, dropped, idleBefore := stubDropDatabase(t)
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)

	require.NoError(t, runDropPreview([]string{"--", branch, "feature/other"}))
	other, err := previewDatabaseName("feature/other")
	require.NoError(t, err)
	assert.Equal(t, []string{previewName(t), other}, *dropped, "the name each branch's build gives its database")
	assert.Equal(t, []string{migratorURL}, *dsns, "through the direct URL, in one call")
	assert.Equal(t, []time.Time{{}}, *idleBefore, "a merged branch goes whatever its stamp says")
}

func TestRunDropPreviewDropsIdleDatabases(t *testing.T) {
	dsns, dropped, idleBefore := stubDropDatabase(t)
	now := time.Now()
	stubListDatabases(t,
		stamped(t, "preview_recent", "recent", now.Add(-24*time.Hour)),
		stamped(t, "preview_idle", "idle", now.Add(-40*24*time.Hour)),
		stamped(t, "preview_older", "older", now.Add(-60*24*time.Hour)),
		previewDatabase{name: "preview_unstamped"},
	)
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)

	require.NoError(t, runDropPreview([]string{"--idle-days", "30"}))
	assert.Equal(t, []string{"preview_older", "preview_idle"}, *dropped, "oldest first; recent and undated ones kept")
	assert.Equal(t, []string{migratorURL}, *dsns)
	require.Len(t, *idleBefore, 1)
	assert.WithinDuration(t, now.Add(-30*24*time.Hour), (*idleBefore)[0], time.Minute,
		"the drop rechecks each stamp against the same cutoff")
}

func TestRunDropPreviewDryRunDropsNothing(t *testing.T) {
	_, dropped, _ := stubDropDatabase(t)
	stubListDatabases(t, stamped(t, "preview_idle", "idle", time.Now().Add(-40*24*time.Hour)))
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)

	require.NoError(t, runDropPreview([]string{"--dry-run", "--idle-days", "30"}))
	require.NoError(t, runDropPreview([]string{"--dry-run", branch}))
	assert.Empty(t, *dropped)
}

func TestRunDropPreviewDropsClosedBranchesSooner(t *testing.T) {
	dsns, dropped, idleBefore := stubDropDatabase(t)
	now := time.Now()
	stubListDatabases(t,
		stamped(t, "preview_open_recent", "feature/open", now.Add(-10*24*time.Hour)),
		stamped(t, "preview_open_idle", "feature/open-idle", now.Add(-40*24*time.Hour)),
		stamped(t, "preview_closed_recent", "feature/closed-today", now.Add(-time.Hour)),
		stamped(t, "preview_closed", "feature/closed", now.Add(-5*24*time.Hour)),
		stamped(t, "preview_closed_old", "feature/closed-old", now.Add(-50*24*time.Hour)),
		previewDatabase{name: "preview_unstamped"},
	)
	open := filepath.Join(t.TempDir(), "open")
	require.NoError(t, os.WriteFile(open, []byte("feature/open\nfeature/open-idle\n\n"), 0o600))
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)

	require.NoError(t, runDropPreview([]string{"--idle-days", "30", "--open-branches", open, "--closed-idle-days", "3"}))
	assert.Equal(t, []string{"preview_open_idle", "preview_closed_old", "preview_closed"}, *dropped,
		"an open pull request's database after 30 days, any other after 3; recent and undated ones kept")
	assert.Equal(t, []string{migratorURL, migratorURL}, *dsns, "one drop per cutoff")
	require.Len(t, *idleBefore, 2)
	assert.WithinDuration(t, now.Add(-30*24*time.Hour), (*idleBefore)[0], time.Minute)
	assert.WithinDuration(t, now.Add(-3*24*time.Hour), (*idleBefore)[1], time.Minute,
		"the drop rechecks a closed branch's stamp against the shorter cutoff")
}

func TestRunDropPreviewRefusesAnEmptyOpenBranchList(t *testing.T) {
	_, dropped, _ := stubDropDatabase(t)
	stubListDatabases(t, stamped(t, "preview_closed", "feature/closed", time.Now().Add(-5*24*time.Hour)))
	empty := filepath.Join(t.TempDir(), "open")
	require.NoError(t, os.WriteFile(empty, []byte("\n"), 0o600))
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)

	assert.ErrorContains(t, runDropPreview([]string{"--idle-days", "30", "--open-branches", empty, "--closed-idle-days", "3"}), "names no open pull request")
	assert.ErrorContains(t, runDropPreview([]string{"--idle-days", "30", "--open-branches", filepath.Join(t.TempDir(), "missing"), "--closed-idle-days", "3"}), "read open branches")
	assert.Empty(t, *dropped)
}

func TestIdlePreviewDatabases(t *testing.T) {
	cutoff := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	idle, undated := idlePreviewDatabases([]previewDatabase{
		stamped(t, "preview_at_cutoff", "a", cutoff),
		stamped(t, "preview_before", "feature/it's", cutoff.Add(-time.Second)),
		{name: "preview_unstamped"},
		{name: "preview_garbled", stamp: "not json"},
		{name: "preview_branch_only", stamp: `{"branch":"b"}`},
	}, cutoff)
	assert.Equal(t, []idlePreview{{name: "preview_before", branch: "feature/it's", deployedAt: cutoff.Add(-time.Second)}}, idle)
	assert.Equal(t, []string{"preview_unstamped", "preview_garbled", "preview_branch_only"}, undated)
}

func TestRunDropPreviewRefusesBadInput(t *testing.T) {
	previousDrop := dropDatabase
	dropDatabase = func(context.Context, string, time.Time, ...string) error {
		t.Fatal("nothing may be dropped")
		return nil
	}
	t.Cleanup(func() { dropDatabase = previousDrop })

	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)
	assert.ErrorContains(t, runDropPreview(nil), "usage")
	assert.ErrorContains(t, runDropPreview([]string{"--idle-days", "30", branch}), "usage", "one mode at a time")
	assert.ErrorContains(t, runDropPreview([]string{"--idle-days", "-1"}), "usage")
	assert.ErrorContains(t, runDropPreview([]string{"--idle", "30"}), "usage")
	assert.ErrorContains(t, runDropPreview([]string{""}), "Git branch")
	assert.ErrorContains(t, runDropPreview([]string{"--idle-days", "30", "--closed-idle-days", "3"}), "go together")
	assert.ErrorContains(t, runDropPreview([]string{"--idle-days", "30", "--open-branches", "f"}), "go together")
	assert.ErrorContains(t, runDropPreview([]string{"--idle-days", "3", "--open-branches", "f", "--closed-idle-days", "30"}), "no longer than open ones")
	assert.ErrorContains(t, runDropPreview([]string{"--open-branches", "f", "--closed-idle-days", "3", branch}), "go together", "only with an idle sweep")

	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", "")
	assert.ErrorContains(t, runDropPreview([]string{branch}), "CLOUD_MIGRATOR_DATABASE_URL")
}

func TestPrepareMigrationMigratesProductionInPlace(t *testing.T) {
	calls := stubEnsureDatabase(t)
	setLauncherEnv(t, t.TempDir())
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("VERCEL_GIT_COMMIT_REF", "main")
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)

	_, err := prepareMigration(nil)
	require.NoError(t, err)

	assert.Empty(t, *calls, "production creates no database")
	assert.Equal(t, migratorURL, os.Getenv("NEXTGEN_DATABASE_POSTGRES"))
	assert.NoFileExists(t, filepath.Join(os.Getenv("NEXTGEN_SERVER_DATA_DIR"), "nextgen.yaml"), "the build only parses the function's configuration")
}

func TestPrepareMigrationRefusesWhatTheFunctionWouldRefuse(t *testing.T) {
	cases := map[string]struct {
		set    map[string]string
		reason string
	}{
		"a missing master key":                  {map[string]string{"MASTER_KEY_PEM_B64": ""}, "MASTER_KEY_PEM_B64 must be set"},
		"a garbled master key":                  {map[string]string{"MASTER_KEY_PEM_B64": base64.StdEncoding.EncodeToString([]byte("not a key"))}, "is neither an AES-256 JSON Web Key nor an RSA private key"},
		"a PEM envelope containing invalid DER": {map[string]string{"MASTER_KEY_PEM_B64": base64.StdEncoding.EncodeToString([]byte("-----BEGIN RSA PRIVATE KEY-----\nZm9v\n-----END RSA PRIVATE KEY-----\n"))}, "MASTER_KEY_PEM_B64 is neither an AES-256 JSON Web Key nor an RSA private key"},
		"an invalid previous key":               {map[string]string{"MASTER_KEY_PREVIOUS_ID": "old", "MASTER_KEY_PREVIOUS_PEM_B64": base64.StdEncoding.EncodeToString([]byte("-----BEGIN RSA PRIVATE KEY-----\nZm9v\n-----END RSA PRIVATE KEY-----\n"))}, "MASTER_KEY_PREVIOUS_PEM_B64 is neither an AES-256 JSON Web Key nor an RSA private key"},
		"a bad key id":                          {map[string]string{"MASTER_KEY_ID": "bad id:"}, "MASTER_KEY_ID must be set and match"},
		"no database to serve":                  {map[string]string{"CLOUD_DATABASE_URL": ""}, "CLOUD_DATABASE_URL must be set"},
		"a broken admin document":               {map[string]string{"BOOTSTRAP_ADMIN_USER_JSON_B64": "%%%"}, "BOOTSTRAP_ADMIN_USER_JSON_B64 is not base64"},
		"a previous key without its id":         {map[string]string{"MASTER_KEY_PREVIOUS_PEM_B64": base64.StdEncoding.EncodeToString([]byte(testPEM))}, "go together"},
		"no cron secret":                        {map[string]string{"CRON_SECRET": ""}, "CRON_SECRET must be set"},
	}
	for _, env := range []string{"production", "preview"} {
		for name, tc := range cases {
			t.Run(env+"/"+name, func(t *testing.T) {
				calls := stubEnsureDatabase(t)
				setLauncherEnv(t, t.TempDir())
				t.Setenv("VERCEL_ENV", env)
				t.Setenv("VERCEL_GIT_COMMIT_REF", "main")
				t.Setenv("CLOUD_DATABASE_URL", pooledURL)
				t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)
				for key, value := range tc.set {
					t.Setenv(key, value)
				}

				_, err := prepareMigration(nil)
				assert.ErrorContains(t, err, "the serving function would refuse to start", "the build fails, the serving deployment stays")
				assert.ErrorContains(t, err, tc.reason)
				assert.Empty(t, *calls, "bad configuration is rejected before preview database creation")
			})
		}
	}

	t.Run("a local migration needs no master key", func(t *testing.T) {
		setLauncherEnv(t, t.TempDir())
		t.Setenv("MASTER_KEY_PEM_B64", "")
		t.Setenv("NEXTGEN_DATABASE_POSTGRES", "postgres://local/db")

		_, err := prepareMigration(nil)
		require.NoError(t, err)
	})
}

func TestPrepareMigrationMigratesProductionOnlyFromItsBranch(t *testing.T) {
	setLauncherEnv(t, t.TempDir())
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)

	t.Setenv("VERCEL_GIT_COMMIT_REF", "feature")
	_, err := prepareMigration(nil)
	assert.ErrorContains(t, err, `refusing to change production from "feature": production deploys from "main"`)

	t.Setenv("VERCEL_GIT_COMMIT_REF", "")
	_, err = prepareMigration(nil)
	assert.ErrorContains(t, err, "refusing to change production", "a CLI deploy carries no branch")

	t.Setenv("VERCEL_GIT_COMMIT_REF", "main")
	_, err = prepareMigration(nil)
	assert.NoError(t, err)
}

func TestPrepareMigrationFollowsATestedProductionBranch(t *testing.T) {
	setLauncherEnv(t, t.TempDir())
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)
	t.Setenv("CLOUD_PRODUCTION_BRANCH", "feature")

	t.Setenv("VERCEL_GIT_COMMIT_REF", "feature")
	_, err := prepareMigration(nil)
	assert.NoError(t, err, "the pull request under test deploys production")

	t.Setenv("VERCEL_GIT_COMMIT_REF", "main")
	_, err = prepareMigration(nil)
	assert.ErrorContains(t, err, `production deploys from "feature"`, "only one branch migrates production at a time")
}

func TestPrepareMigrationNeedsTheDirectURLWhenDeployed(t *testing.T) {
	stubEnsureDatabase(t)
	setLauncherEnv(t, t.TempDir())
	t.Setenv("VERCEL_ENV", "preview")
	t.Setenv("VERCEL_GIT_COMMIT_REF", branch)
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)

	_, err := prepareMigration(nil)
	assert.ErrorContains(t, err, "CLOUD_MIGRATOR_DATABASE_URL must be set for a preview deployment")

	t.Setenv("VERCEL_ENV", "")
	t.Setenv("NEXTGEN_DATABASE_POSTGRES", "postgres://local/db")
	_, err = prepareMigration(nil)
	require.NoError(t, err, "a local run migrates whatever it is configured with")
	assert.Equal(t, "postgres://local/db", os.Getenv("NEXTGEN_DATABASE_POSTGRES"))
}

func TestDescribeDatabaseNamesTheHostAndDatabaseOnly(t *testing.T) {
	assert.Equal(t, " at eu-central.pg.psdb.cloud:5432/postgres", describeDatabase(migratorURL))
	assert.NotContains(t, describeDatabase(migratorURL), "secret", "credentials stay out of the logs")
	assert.Empty(t, describeDatabase(""))
	assert.Empty(t, describeDatabase("host=db user=u"))
}

func TestQuoteLiteral(t *testing.T) {
	assert.Equal(t, `'{"branch":"it''s"}'`, quoteLiteral(`{"branch":"it's"}`))
}

func TestPrepareMigrationRefusesToServeThroughTheDirectPort(t *testing.T) {
	stubEnsureDatabase(t)
	for _, env := range []string{"production", "preview"} {
		t.Run(env, func(t *testing.T) {
			setLauncherEnv(t, t.TempDir())
			t.Setenv("VERCEL_ENV", env)
			t.Setenv("VERCEL_GIT_COMMIT_REF", "main")
			t.Setenv("CLOUD_MIGRATOR_DATABASE_URL", migratorURL)
			t.Setenv("CLOUD_DATABASE_URL", strings.Replace(pooledURL, ":6432", ":5432", 1))

			_, err := prepareMigration(nil)
			assert.ErrorContains(t, err, "serve through PgBouncer", "the build fails before a deployment that cannot hold a burst goes live")

			t.Setenv("CLOUD_DATABASE_URL", pooledURL)
			_, err = prepareMigration(nil)
			assert.NoError(t, err)
		})
	}
}

func TestPrepareServerPreservesStringKeyIDs(t *testing.T) {
	for _, id := range []string{"true", "0123", "null"} {
		t.Run(id, func(t *testing.T) {
			dataDir := t.TempDir()
			setLauncherEnv(t, dataDir)
			t.Setenv("MASTER_KEY_ID", id)
			_, err := prepareServer(nil)
			require.NoError(t, err)
			raw, err := os.ReadFile(filepath.Join(dataDir, "nextgen.yaml"))
			require.NoError(t, err)
			var decoded map[string]any
			require.NoError(t, yaml.Unmarshal(raw, &decoded))
			keys := decoded["server"].(map[string]any)["master_keys"].(map[string]any)
			assert.Contains(t, keys, id)
		})
	}
}
