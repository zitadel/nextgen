package server

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/passwap/argon2"
	"github.com/zitadel/passwap/bcrypt"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/oauth"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func TestLoadConfigReadsPostgresDatabaseEnv(t *testing.T) {
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
	t.Setenv("NEXTGEN_DATABASE_POSTGRES", "postgresql://postgres@localhost:5432/nextgen?sslmode=disable")

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)

	postgresConfig, ok := cfg.Database.Raw["postgres"]
	require.True(t, ok)

	assert.Equal(t, "postgresql://postgres@localhost:5432/nextgen?sslmode=disable", postgresConfig)
}

// A deployment configured for Spanner only through the environment fails at
// startup, as one configured in the file does, rather than falling back to
// the local SQLite default.
func TestLoadConfigRejectsRetiredSpannerEnv(t *testing.T) {
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
	t.Setenv("NEXTGEN_DATABASE_SPANNER", "projects/p/instances/i/databases/d")

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)
	require.Contains(t, cfg.Database.Raw, "spanner")

	_, err = buildDatabaseDialect(cfg)
	require.ErrorIs(t, err, database.ErrUnsupportedDialect("spanner"))
}

func TestConsoleBaseURL(t *testing.T) {
	tests := []struct {
		name        string
		publicBase  string
		consolePath string
		want        string
		wantErr     bool
	}{
		{name: "plain origin", publicBase: "http://localhost:8080", want: "http://localhost:8080/ui/console"},
		{name: "trailing slash trimmed", publicBase: "https://nextgen.zitadel.cloud/", want: "https://nextgen.zitadel.cloud/ui/console"},
		{name: "path prefix kept", publicBase: "https://proxy.example.com/nextgen", want: "https://proxy.example.com/nextgen/ui/console"},
		{name: "console path trailing slash trimmed", publicBase: "http://localhost:8080", consolePath: "/ui/console/", want: "http://localhost:8080/ui/console"},
		{name: "missing scheme", publicBase: "localhost:8080", wantErr: true},
		{name: "empty", publicBase: "", wantErr: true},
		{name: "non-http scheme", publicBase: "ftp://example.com", wantErr: true},
		{name: "query rejected", publicBase: "https://example.com?x=y", wantErr: true},
		{name: "fragment rejected", publicBase: "https://example.com#frag", wantErr: true},
		{name: "userinfo rejected", publicBase: "https://user:pass@example.com", wantErr: true},
		{name: "console path without leading slash", publicBase: "http://localhost:8080", consolePath: "ui/console", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			consolePath := tt.consolePath
			if consolePath == "" {
				consolePath = "/ui/console"
			}
			got, err := consoleBaseURL(tt.publicBase, consolePath)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestConsoleOrigins(t *testing.T) {
	got, err := consoleOrigins("https://zitadel.example.com/nextgen", []string{" https://Console.Example.com:443 ", ""})
	require.NoError(t, err)
	assert.Equal(t, []string{"https://zitadel.example.com", "https://console.example.com"}, got,
		"the public base's origin first, then each configured one as a browser sends it")

	// A browser never sends these as an Origin, so they would never match.
	for _, entry := range []string{
		"console.example.com",
		"https://console.example.com/path",
		"https://console.example.com?q",
		"https://user:pass@console.example.com",
		"https://*.vercel.app",
		"https://console.example.com:",
		"https://bücher.example",
	} {
		_, err = consoleOrigins("https://zitadel.example.com", []string{entry})
		require.ErrorContains(t, err, "server.console_origins", entry)
	}
}

func TestPublicOrigin(t *testing.T) {
	tests := []struct {
		name       string
		publicBase string
		want       string
		wantErr    bool
	}{
		{name: "plain origin", publicBase: "http://localhost:8080", want: "http://localhost:8080"},
		{name: "trailing slash dropped", publicBase: "https://preview.zitadel.com/", want: "https://preview.zitadel.com"},
		{name: "path prefix dropped", publicBase: "https://proxy.example.com/nextgen", want: "https://proxy.example.com"},
		{name: "host lowercased", publicBase: "https://Zitadel.Example.com", want: "https://zitadel.example.com"},
		{name: "default port dropped", publicBase: "https://zitadel.example.com:443", want: "https://zitadel.example.com"},
		{name: "other port kept", publicBase: "https://zitadel.example.com:8443", want: "https://zitadel.example.com:8443"},
		{name: "empty", publicBase: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := publicOrigin(tt.publicBase)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// A remote cell sorts the platform's access tokens by the issuer the
// platform signs them as, on the public origin both share.
func TestPlatformIssuerAt(t *testing.T) {
	for publicBase, want := range map[string]string{
		"http://localhost:8080":                  "http://localhost:8080" + oauth.Prefix,
		"https://Zitadel.Example.com:443/":       "https://zitadel.example.com" + oauth.Prefix,
		"https://proxy.example.com/nextgen":      "https://proxy.example.com/nextgen" + oauth.Prefix,
		"https://zitadel.example.com:8443/base/": "https://zitadel.example.com:8443/base" + oauth.Prefix,
	} {
		t.Run(publicBase, func(t *testing.T) {
			got, err := platformIssuerAt(publicBase)
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}
	_, err := platformIssuerAt("")
	require.Error(t, err)
}

func TestLoadConfigServerPublicBase(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, "https://nextgen.zitadel.cloud", cfg.Server.PublicBase)

	t.Setenv("NEXTGEN_SERVER_PUBLIC_BASE", "http://localhost:9999")
	cfg, err = loadConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, "http://localhost:9999", cfg.Server.PublicBase)
}

// TestLoadConfigSessionDefaults pins the session lifetimes of a server started
// with no session settings. session.default_ttl used to default to the
// anonymous shell's 10 minutes, which signed every user out 10 minutes after
// they signed in.
func TestLoadConfigSessionDefaults(t *testing.T) {
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, domain.SessionDefaultTTL, cfg.Session.DefaultTTL)
	assert.Equal(t, 720*time.Hour, cfg.Session.MaxTTL)
	assert.Greater(t, cfg.Session.DefaultTTL, domain.SessionAnonymousTTL,
		"a signed-in session must outlive an anonymous shell")

	t.Setenv("NEXTGEN_SESSION_DEFAULT_TTL", "168h")
	cfg, err = loadConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, 168*time.Hour, cfg.Session.DefaultTTL)
}

// TestLoadConfigEventRetention pins the purge a server runs with no retention
// settings, its own hourly loop, and the trigger secret that hands the
// schedule to something outside the process: the key the cloud's launcher
// renders, or the environment, which outranks it.
func TestLoadConfigEventRetention(t *testing.T) {
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
	t.Setenv("NEXTGEN_EVENTS_RETENTION_TRIGGER_SECRET", "")
	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, audit.RetentionConfig{Retention: 720 * time.Hour, Interval: time.Hour, Enabled: true}, cfg.Events.Retention)

	require.NoError(t, os.WriteFile(configPath, []byte("events:\n  retention:\n    trigger_secret: '0123456789abcdef-file'\n"), 0o600))
	cfg, err = loadConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, "0123456789abcdef-file", cfg.Events.Retention.TriggerSecret)

	t.Setenv("NEXTGEN_EVENTS_RETENTION_TRIGGER_SECRET", "0123456789abcdef-env")
	cfg, err = loadConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, "0123456789abcdef-env", cfg.Events.Retention.TriggerSecret)

	t.Setenv("NEXTGEN_EVENTS_RETENTION_TRIGGER_SECRET", "too short")
	_, err = loadConfig(configPath)
	assert.ErrorContains(t, err, "events.retention.trigger_secret must be at least 16 printable ASCII characters")
}

// The two settings the cloud's launcher makes for a server that runs only
// while it serves a request, read as it writes them into the environment.
func TestLoadConfigForAServerThatRunsOnlyWhileItServes(t *testing.T) {
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
	t.Setenv("NEXTGEN_SERVER_IDLE_TIMEOUT", "")
	t.Setenv("NEXTGEN_EVENTS_REQUEST_FLUSH_WAIT", "")
	t.Setenv("NEXTGEN_INSTRUMENTATION_IDLE_FLUSH", "")
	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, time.Minute, cfg.Server.IdleTimeout)
	assert.Equal(t, time.Minute, idleTimeout(cfg.Server.IdleTimeout))
	assert.Zero(t, cfg.Events.Request.FlushWait, "a request does not wait for its event")
	assert.Zero(t, cfg.Instrumentation.IdleFlush, "no request starts an export")

	t.Setenv("NEXTGEN_SERVER_IDLE_TIMEOUT", "0")
	t.Setenv("NEXTGEN_EVENTS_REQUEST_FLUSH_WAIT", "2s")
	t.Setenv("NEXTGEN_INSTRUMENTATION_IDLE_FLUSH", "1s")
	cfg, err = loadConfig(configPath)
	require.NoError(t, err)
	assert.Zero(t, cfg.Server.IdleTimeout)
	// net/http reads zero as "as long as ReadTimeout"; only a negative
	// timeout never closes an idle connection.
	assert.Negative(t, idleTimeout(cfg.Server.IdleTimeout))
	assert.Equal(t, 2*time.Second, cfg.Events.Request.FlushWait)
	assert.Equal(t, time.Second, cfg.Instrumentation.IdleFlush)
}

// TLS is off by default, and its settings read from the environment and the
// file, so plain HTTP behaves as it always has until a certificate is named.
func TestLoadConfigTLSDefaultsAndEnvironment(t *testing.T) {
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
	t.Setenv("NEXTGEN_SERVER_TLS_CERT_FILE", "")
	t.Setenv("NEXTGEN_SERVER_TLS_KEY_FILE", "")
	t.Setenv("NEXTGEN_SERVER_TLS_MIN_VERSION", "")
	t.Setenv("TLS_CERT_FILE", "")
	t.Setenv("TLS_KEY_FILE", "")
	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)
	assert.False(t, cfg.Server.TLS.Enabled())
	assert.False(t, cfg.Server.TLS.PlainDisabled)
	assert.Equal(t, ":8443", cfg.Server.TLS.Address)
	assert.Equal(t, "1.2", cfg.Server.TLS.MinVersion)

	t.Setenv("NEXTGEN_SERVER_TLS_CERT_FILE", "/etc/tls/tls.crt")
	t.Setenv("NEXTGEN_SERVER_TLS_KEY_FILE", "/etc/tls/tls.key")
	t.Setenv("NEXTGEN_SERVER_TLS_MIN_VERSION", "1.3")
	cfg, err = loadConfig(configPath)
	require.NoError(t, err)
	assert.True(t, cfg.Server.TLS.Enabled())
	assert.Equal(t, "/etc/tls/tls.crt", cfg.Server.TLS.CertFile)
	assert.Equal(t, "/etc/tls/tls.key", cfg.Server.TLS.KeyFile)
	assert.Equal(t, "1.3", cfg.Server.TLS.MinVersion)
}

// The unprefixed names many tools use are read when the prefixed ones are not
// set, and the prefixed ones win when both are.
func TestLoadConfigTLSUnprefixedEnvironment(t *testing.T) {
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
	t.Setenv("NEXTGEN_SERVER_TLS_CERT_FILE", "")
	t.Setenv("NEXTGEN_SERVER_TLS_KEY_FILE", "")
	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))
	t.Setenv("TLS_CERT_FILE", "/run/tls/tls.crt")
	t.Setenv("TLS_KEY_FILE", "/run/tls/tls.key")

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, "/run/tls/tls.crt", cfg.Server.TLS.CertFile)
	assert.Equal(t, "/run/tls/tls.key", cfg.Server.TLS.KeyFile)

	t.Setenv("NEXTGEN_SERVER_TLS_CERT_FILE", "/etc/tls/tls.crt")
	t.Setenv("NEXTGEN_SERVER_TLS_KEY_FILE", "/etc/tls/tls.key")
	cfg, err = loadConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, "/etc/tls/tls.crt", cfg.Server.TLS.CertFile)
	assert.Equal(t, "/etc/tls/tls.key", cfg.Server.TLS.KeyFile)
}

// TestLoadConfigErrorDefaults pins the error capture defaults of ADR 030
// Decision 5: the report location is on and the stack trace is off.
func TestLoadConfigErrorDefaults(t *testing.T) {
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
	t.Setenv("NEXTGEN_INSTRUMENTATION_LOG_ERRORS_REPORT_LOCATION", "")
	t.Setenv("NEXTGEN_INSTRUMENTATION_LOG_ERRORS_STACK_TRACE", "")
	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)
	assert.True(t, cfg.Instrumentation.Log.Errors.ReportLocation)
	assert.False(t, cfg.Instrumentation.Log.Errors.StackTrace)
}

// TestLoadConfigDefaultsToArgon2id locks in the ADR 029 default: with no
// password_hasher overrides, the built hasher produces argon2id hashes while
// still verifying (and rehashing) pre-existing bcrypt hashes.
func TestLoadConfigDefaultsToArgon2id(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)

	hasher, err := cfg.PasswordHasher.NewHasher()
	require.NoError(t, err)

	const password = "Passw0rd!"
	encoded, err := hasher.Hash(t.Context(), password)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(encoded, argon2.Prefix), "default hasher should produce argon2id, got %q", encoded)

	// Pre-existing bcrypt hash still verifies and is rehashed to argon2id.
	legacy, err := bcrypt.New(10, nil).Hash(password)
	require.NoError(t, err)
	rehashed, err := hasher.VerifyAndRehash(t.Context(), legacy, password)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(rehashed, argon2.Prefix), "bcrypt hash should rehash to argon2id, got %q", rehashed)
}

// What a project may choose for its passwords ends where one hash takes about a
// second of one CPU and 128 MiB. An operator who moves one limit keeps the
// others.
func TestLoadConfigBoundsAProjectsHashingCost(t *testing.T) {
	type choice = crypto.HasherConfig
	argon2id := func(time, memory int) choice {
		return choice{Algorithm: crypto.HashNameArgon2id, Params: map[string]any{"time": time, "memory": memory, "threads": 4}}
	}
	bcrypt := func(cost int) choice {
		return choice{Algorithm: crypto.HashNameBcrypt, Params: map[string]any{"cost": cost}}
	}
	scrypt := func(cost int) choice {
		return choice{Algorithm: crypto.HashNameScrypt, Params: map[string]any{"cost": cost}}
	}
	rounds := func(algorithm crypto.HashName, rounds int) choice {
		return choice{Algorithm: algorithm, Params: map[string]any{"rounds": rounds, "hash": "sha512"}}
	}
	within := []choice{argon2id(4, 128*1024), bcrypt(14), scrypt(17), rounds(crypto.HashNamePBKDF2, 1_500_000), rounds(crypto.HashNameSha2, 656_000)}
	above := []choice{argon2id(5, 64*1024), argon2id(3, 128*1024+1), scrypt(18), rounds(crypto.HashNamePBKDF2, 1_500_001), rounds(crypto.HashNameSha2, 656_001)}
	withinRaised, aboveRaised := append(within, bcrypt(15)), append(above, bcrypt(16), bcrypt(9))

	for name, tt := range map[string]struct {
		config, env   string
		within, above []choice
	}{
		"default":                       {within: within, above: append(above, bcrypt(15))},
		"one raised in the file":        {config: "password_hasher:\n  limits:\n    bcrypt:\n      max_cost: 15\n", within: withinRaised, above: aboveRaised},
		"one raised in the environment": {env: "15", within: withinRaised, above: aboveRaised},
	} {
		t.Run(name, func(t *testing.T) {
			if tt.env != "" {
				t.Setenv("NEXTGEN_PASSWORD_HASHER_LIMITS_BCRYPT_MAX_COST", tt.env)
			}
			configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
			require.NoError(t, os.WriteFile(configPath, []byte(tt.config), 0o600))
			cfg, err := loadConfig(configPath)
			require.NoError(t, err)
			hashers, err := cfg.PasswordHasher.NewHasherFactory()
			require.NoError(t, err)
			for _, choice := range tt.within {
				require.NoError(t, hashers.Check(choice), choice)
			}
			for _, choice := range tt.above {
				require.ErrorIs(t, hashers.Check(choice), crypto.ErrBoundsError, choice)
			}
		})
	}
}

// TestLoadConfigAcceptsDocumentedStringValues covers #1102: the enumer-generated
// types under instrumentation.log used to decode from integers only, because
// viper's decode hook has no encoding.TextUnmarshaler support by default. It
// also pins the regression that fix would otherwise reintroduce: viper.DecodeHook
// overrides rather than extends viper's own default hooks, so any decode hook
// wiring for the string enums has to keep the time.Duration and slice hooks too.
func TestLoadConfigAcceptsDocumentedStringValues(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, []byte(`
instrumentation:
  log:
    level: debug
    format: json
    streams: [request, service]
session:
  default_ttl: 30m
  max_ttl: 48h
`), 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)

	assert.Equal(t, zlog.LevelDebug, cfg.Instrumentation.Log.Level)
	assert.Equal(t, instrumentation.LogFormatJSON, cfg.Instrumentation.Log.Format)
	assert.Equal(t, []zlog.Stream{zlog.StreamRequest, zlog.StreamService}, cfg.Instrumentation.Log.Streams)

	// time.Duration fields must still parse from duration strings — this is
	// what a hand-rolled decode hook silently breaks if it doesn't also
	// restate viper's default StringToTimeDurationHookFunc.
	assert.Equal(t, 30*time.Minute, cfg.Session.DefaultTTL)
	assert.Equal(t, 48*time.Hour, cfg.Session.MaxTTL)
}

// TestLoadConfigAcceptsStreamsFromEnv pins a narrower regression than the
// duration/slice check above: mapstructure.StringToSliceHookFunc (unlike
// viper's own unexported stringToWeakSliceHookFunc it would otherwise
// replace) only splits a string into a slice when the target element type
// is string, so a naive substitution silently stops a comma-separated
// NEXTGEN_INSTRUMENTATION_LOG_STREAMS env var from reaching []zlog.Stream.
func TestLoadConfigAcceptsStreamsFromEnv(t *testing.T) {
	t.Setenv("NEXTGEN_INSTRUMENTATION_LOG_STREAMS", "request,service")

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)

	assert.Equal(t, []zlog.Stream{zlog.StreamRequest, zlog.StreamService}, cfg.Instrumentation.Log.Streams)
}

// The cloud launcher names the instruments to drop in one comma-separated
// variable; it must reach the config as a list, not one name with commas.
func TestLoadConfigReadsMetricDropFromEnv(t *testing.T) {
	t.Setenv("NEXTGEN_INSTRUMENTATION_METRIC_DROP", "db.client.operation.duration,ogen.server.duration")

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)

	assert.Equal(t, []string{"db.client.operation.duration", "ogen.server.duration"}, cfg.Instrumentation.Metric.Drop)
}

func TestLoadConfigReadsServiceVersionFromEnv(t *testing.T) {
	t.Setenv("NEXTGEN_INSTRUMENTATION_SERVICE_VERSION", "0123456789ab")

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)

	assert.Equal(t, "0123456789ab", cfg.Instrumentation.ServiceVersion)
}

func TestLoadConfigReadsPlatformAdminsFromEnv(t *testing.T) {
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
	t.Setenv("NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT", "true")
	t.Setenv("NEXTGEN_PLATFORM_OPERATORS", "user_platformadmin,user_01H0000000000000000000000")

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)

	assert.Equal(t, []string{"user_platformadmin", "user_01H0000000000000000000000"}, cfg.Platform.Operators)
}

func TestLoadConfigReadsConsoleOriginsFromEnv(t *testing.T) {
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
	t.Setenv("NEXTGEN_SERVER_CONSOLE_ORIGINS", "https://a.example.com,https://b.example.com")

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)

	assert.Equal(t, []string{"https://a.example.com", "https://b.example.com"}, cfg.Server.ConsoleOrigins)
}

// TestRunLogsTheErrorItReturns pins #1409. run's deferred "run error" record
// did not fire for the early returns that declare err in an if's scope, among
// them the cell binding's return this test drives, so such a failed start was only
// visible through main's log.Fatal, which slog.SetDefault bridges in at INFO.
// The failure here is the report's own, a data dir that was never migrated,
// and the record has to come out at ERROR, past a warn level, carrying the
// error run returns.
func TestRunLogsTheErrorItReturns(t *testing.T) {
	_, configPath := tempServerConfig(t)
	cfg, err := loadConfig(configPath)
	require.NoError(t, err)
	// Fails at a return that shadows err: binding the server's cell, the
	// first step that needs the tables nothing created in this data dir.
	cfg.Platform.BootstrapProject = true
	cfg.Instrumentation.Log.Level = zlog.LevelWarning
	// With no format, setUpLogging builds on the slog default installed when
	// run starts, which is how its records land in the buffer below instead of
	// on stderr.
	cfg.Instrumentation.Log.Format = instrumentation.LogFormatUnspecified

	var records bytes.Buffer
	previous, previousOutput, previousFlags := slog.Default(), log.Writer(), log.Flags()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&records, nil)))
	// slog.SetDefault also points the log package at the new handler, and
	// reinstating a stdlib default does not point it back.
	t.Cleanup(func() {
		slog.SetDefault(previous)
		log.SetOutput(previousOutput)
		log.SetFlags(previousFlags)
	})

	// Bounded so that a start which no longer fails is reported instead of
	// waited on until go test's own timeout.
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	err = run(ctx, cfg, nil, phases{seed: true, serve: true})
	require.ErrorContains(t, err, "bind the server's cell")

	var runError map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(records.String()), "\n") {
		var record map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &record), line)
		if record["msg"] == "run error" {
			runError = record
		}
	}
	require.NotNil(t, runError, "no \"run error\" record in:\n%s", records.String())
	assert.Equal(t, "ERROR", runError["level"])
	assert.Equal(t, err.Error(), runError["err"])
}

// oauth.enabled is off unless the environment or the file turns it on.
func TestLoadConfigOAuthEnabled(t *testing.T) {
	emptyConfig := func(t *testing.T) string {
		t.Helper()
		configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
		require.NoError(t, os.WriteFile(configPath, nil, 0o600))
		return configPath
	}

	t.Run("defaults to off", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		cfg, err := loadConfig(emptyConfig(t))
		require.NoError(t, err)
		assert.False(t, cfg.OAuth.Enabled)
	})

	t.Run("is set from the environment", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		t.Setenv("NEXTGEN_OAUTH_ENABLED", "true")
		cfg, err := loadConfig(emptyConfig(t))
		require.NoError(t, err)
		assert.True(t, cfg.OAuth.Enabled)
	})

	t.Run("is set from yaml", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
		require.NoError(t, os.WriteFile(configPath, []byte("oauth:\n  enabled: true\n"), 0o600))
		cfg, err := loadConfig(configPath)
		require.NoError(t, err)
		assert.True(t, cfg.OAuth.Enabled)
	})
}

// oauth.client_documents is on unless the environment or the file turns it
// off: with the authorization server on, the platform project's issuer
// admits a client that presents its metadata document (ADR 082 §9).
// hostList is n distinct hosts, separated by commas.
func hostList(n int) string {
	hosts := make([]string, n)
	for i := range hosts {
		hosts[i] = "host-" + strconv.Itoa(i) + ".example"
	}
	return strings.Join(hosts, ",")
}

func TestLoadConfigOAuthClientDocuments(t *testing.T) {
	emptyConfig := func(t *testing.T) string {
		t.Helper()
		configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
		require.NoError(t, os.WriteFile(configPath, nil, 0o600))
		return configPath
	}

	t.Run("defaults to on", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		cfg, err := loadConfig(emptyConfig(t))
		require.NoError(t, err)
		assert.True(t, cfg.OAuth.ClientDocuments)
		assert.False(t, cfg.OAuth.Enabled, "which admits nobody while the authorization server is off")
	})

	t.Run("is turned off from the environment", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		t.Setenv("NEXTGEN_OAUTH_CLIENT_DOCUMENTS", "false")
		cfg, err := loadConfig(emptyConfig(t))
		require.NoError(t, err)
		assert.False(t, cfg.OAuth.ClientDocuments)
	})

	t.Run("is turned off from yaml", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
		require.NoError(t, os.WriteFile(configPath, []byte("oauth:\n  enabled: true\n  client_documents: false\n"), 0o600))
		cfg, err := loadConfig(configPath)
		require.NoError(t, err)
		assert.True(t, cfg.OAuth.Enabled)
		assert.False(t, cfg.OAuth.ClientDocuments)
	})

	t.Run("names no host by default", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		cfg, err := loadConfig(emptyConfig(t))
		require.NoError(t, err)
		assert.Empty(t, cfg.OAuth.ClientDocumentHosts)
	})

	t.Run("names the admitted hosts from the environment", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		t.Setenv("NEXTGEN_OAUTH_CLIENT_DOCUMENT_HOSTS", "claude.ai,chatgpt.com")
		cfg, err := loadConfig(emptyConfig(t))
		require.NoError(t, err)
		assert.Equal(t, []string{"claude.ai", "chatgpt.com"}, cfg.OAuth.ClientDocumentHosts)
	})

	// The start makes a policy of the hosts, so what the policy refuses is
	// refused when the configuration loads, by the setting's name.
	for name, hosts := range map[string]string{
		"a URL":            "https://claude.ai",
		"upper case":       "Claude.ai",
		"a pattern":        "*.claude.ai",
		"a host twice":     "claude.ai,claude.ai",
		"a host too long":  strings.Repeat("a", 65),
		"a path":           "claude.ai/oauth",
		"a space":          "claude.ai chatgpt.com",
		"sixty-five hosts": hostList(65),
	} {
		t.Run("refuses "+name, func(t *testing.T) {
			t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
			t.Setenv("NEXTGEN_OAUTH_CLIENT_DOCUMENT_HOSTS", hosts)
			_, err := loadConfig(emptyConfig(t))
			require.ErrorContains(t, err, "oauth.client_document_hosts")
		})
	}

	t.Run("takes as many hosts as the policy does", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		t.Setenv("NEXTGEN_OAUTH_CLIENT_DOCUMENT_HOSTS", hostList(64))
		cfg, err := loadConfig(emptyConfig(t))
		require.NoError(t, err)
		assert.Len(t, cfg.OAuth.ClientDocumentHosts, 64)
	})

	t.Run("names the admitted hosts from yaml", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
		require.NoError(t, os.WriteFile(configPath, []byte("oauth:\n  enabled: true\n  client_document_hosts:\n    - claude.ai\n    - vscode.dev\n"), 0o600))
		cfg, err := loadConfig(configPath)
		require.NoError(t, err)
		assert.Equal(t, []string{"claude.ai", "vscode.dev"}, cfg.OAuth.ClientDocumentHosts)
	})
}

// The MCP endpoint is on unless the environment or the file says otherwise
// (ADR 092). What a caller is shown follows its credential, not a setting.
func TestLoadConfigMCP(t *testing.T) {
	emptyConfig := func(t *testing.T) string {
		t.Helper()
		configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
		require.NoError(t, os.WriteFile(configPath, nil, 0o600))
		return configPath
	}

	t.Run("defaults to on", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		cfg, err := loadConfig(emptyConfig(t))
		require.NoError(t, err)
		assert.Equal(t, MCPConfig{Enabled: true}, cfg.MCP)
	})

	t.Run("is turned off from the environment", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		t.Setenv("NEXTGEN_MCP_ENABLED", "false")
		cfg, err := loadConfig(emptyConfig(t))
		require.NoError(t, err)
		assert.Equal(t, MCPConfig{}, cfg.MCP)
	})

	t.Run("is turned off from yaml", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
		require.NoError(t, os.WriteFile(configPath, []byte("mcp:\n  enabled: false\n"), 0o600))
		cfg, err := loadConfig(configPath)
		require.NoError(t, err)
		assert.Equal(t, MCPConfig{}, cfg.MCP)
	})
}

func TestLoadConfigPolicyDecisions(t *testing.T) {
	emptyConfig := func(t *testing.T) string {
		t.Helper()
		configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
		require.NoError(t, os.WriteFile(configPath, nil, 0o600))
		return configPath
	}

	t.Run("defaults to denials", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		cfg, err := loadConfig(emptyConfig(t))
		require.NoError(t, err)
		assert.Equal(t, service.PolicyDecisionsDeny, cfg.Events.Policy.Decisions)
		require.NoError(t, cfg.Validate())
	})

	t.Run("is set from the environment", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		t.Setenv("NEXTGEN_EVENTS_POLICY_DECISIONS", "all")
		cfg, err := loadConfig(emptyConfig(t))
		require.NoError(t, err)
		assert.Equal(t, service.PolicyDecisionsAll, cfg.Events.Policy.Decisions)
	})

	t.Run("refuses a value that names no selection", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		t.Setenv("NEXTGEN_EVENTS_POLICY_DECISIONS", "denied")
		cfg, err := loadConfig(emptyConfig(t))
		if err == nil {
			err = cfg.Validate()
		}
		require.ErrorContains(t, err, "events.policy.decisions")
	})
}

// oauth.jwks_max_age is ADR 039's default propagation window and
// oauth.dpop_proof_window a minute unless the environment or the file sets
// them, and one out of its range fails the start.
func TestLoadConfigOAuthDurations(t *testing.T) {
	emptyConfig := func(t *testing.T) string {
		t.Helper()
		configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
		require.NoError(t, os.WriteFile(configPath, nil, 0o600))
		return configPath
	}

	t.Run("defaults to five minutes", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		cfg, err := loadConfig(emptyConfig(t))
		require.NoError(t, err)
		assert.Equal(t, 5*time.Minute, cfg.OAuth.JWKSMaxAge)
		assert.Equal(t, time.Minute, cfg.OAuth.DPoPProofWindow)
	})

	t.Run("is set from the environment", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		t.Setenv("NEXTGEN_OAUTH_JWKS_MAX_AGE", "90s")
		t.Setenv("NEXTGEN_OAUTH_DPOP_PROOF_WINDOW", "2m")
		cfg, err := loadConfig(emptyConfig(t))
		require.NoError(t, err)
		assert.Equal(t, 90*time.Second, cfg.OAuth.JWKSMaxAge)
		assert.Equal(t, 2*time.Minute, cfg.OAuth.DPoPProofWindow)
	})

	t.Run("is set from yaml", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
		require.NoError(t, os.WriteFile(configPath, []byte("oauth:\n  jwks_max_age: 1h\n"), 0o600))
		cfg, err := loadConfig(configPath)
		require.NoError(t, err)
		assert.Equal(t, time.Hour, cfg.OAuth.JWKSMaxAge)
	})
}

func TestOAuthConfigValidate(t *testing.T) {
	assert.NoError(t, OAuthConfig{JWKSMaxAge: 0}.Validate(), "zero: verifiers revalidate every time")
	assert.NoError(t, OAuthConfig{JWKSMaxAge: time.Minute}.Validate())
	assert.NoError(t, OAuthConfig{JWKSMaxAge: time.Second}.Validate())
	for _, maxAge := range []time.Duration{-time.Second, 300, 999 * time.Millisecond} {
		err := OAuthConfig{JWKSMaxAge: maxAge}.Validate()
		require.Error(t, err, "%s", maxAge)
		assert.Contains(t, err.Error(), "oauth.jwks_max_age")
	}
	for _, window := range []time.Duration{time.Second, time.Minute, 5 * time.Minute} {
		assert.NoError(t, OAuthConfig{Enabled: true, DPoPProofWindow: window}.Validate(), "%s", window)
	}
	for _, window := range []time.Duration{0, -time.Minute, 60, 5*time.Minute + time.Second} {
		err := OAuthConfig{Enabled: true, DPoPProofWindow: window}.Validate()
		assert.ErrorContains(t, err, "oauth.dpop_proof_window", "%s", window)
	}
}

// The hashing bound is on by default and every field is left at zero, which
// the limiter resolves itself: one hash per CPU, a budget from the process's
// memory limit, a second's wait before a refusal.
func TestLoadConfigDefaultsHashConcurrency(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)

	assert.Equal(t, crypto.HashConcurrencyConfig{}, cfg.PasswordHasher.Concurrency)
}

// The keys are multi-word and reach the struct through their mapstructure
// tags, from a file and from the environment alike.
func TestLoadConfigHashConcurrencyOverrides(t *testing.T) {
	t.Setenv("NEXTGEN_PASSWORD_HASHER_CONCURRENCY_MAX_WAIT", "250ms")
	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, []byte("password_hasher:\n  concurrency:\n    max_operations: 3\n    memory_budget: 1048576\n"), 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)

	assert.Equal(t, 3, cfg.PasswordHasher.Concurrency.MaxOperations)
	assert.Equal(t, int64(1<<20), cfg.PasswordHasher.Concurrency.MemoryBudget)
	assert.Equal(t, 250*time.Millisecond, cfg.PasswordHasher.Concurrency.MaxWait)
}

// oauth.first_party_clients names the clients the platform project's issuer
// asks no consent (ADR 094 §8). Empty by default, so that issuer asks every
// client until the deployment names its own.
func TestLoadConfigOAuthFirstPartyClients(t *testing.T) {
	emptyConfig := func(t *testing.T) string {
		t.Helper()
		configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
		require.NoError(t, os.WriteFile(configPath, nil, 0o600))
		return configPath
	}

	t.Run("defaults to none", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		cfg, err := loadConfig(emptyConfig(t))
		require.NoError(t, err)
		assert.Empty(t, cfg.OAuth.FirstPartyClients)
	})

	t.Run("names clients from the environment", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		t.Setenv("NEXTGEN_OAUTH_FIRST_PARTY_CLIENTS", "console,cli")
		cfg, err := loadConfig(emptyConfig(t))
		require.NoError(t, err)
		assert.Equal(t, []string{"console", "cli"}, cfg.OAuth.FirstPartyClients)
	})

	t.Run("names clients from yaml", func(t *testing.T) {
		t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
		configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
		require.NoError(t, os.WriteFile(configPath, []byte("oauth:\n  first_party_clients:\n    - console\n"), 0o600))
		cfg, err := loadConfig(configPath)
		require.NoError(t, err)
		assert.Equal(t, []string{"console"}, cfg.OAuth.FirstPartyClients)
	})

	for name, clients := range map[string]string{
		"a client with a metadata document": "https://client.example/oauth/client.json",
		"a client named twice":              "console,console",
		"an empty entry":                    "console,",
	} {
		t.Run("refuses "+name, func(t *testing.T) {
			t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
			t.Setenv("NEXTGEN_OAUTH_FIRST_PARTY_CLIENTS", clients)
			_, err := loadConfig(emptyConfig(t))
			require.ErrorContains(t, err, "oauth.first_party_clients")
		})
	}
}
