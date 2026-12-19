package server

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

func TestServiceSessionConfigValidate(t *testing.T) {
	t.Parallel()
	t.Run("valid", func(t *testing.T) {
		t.Parallel()
		err := (service.SessionConfig{DefaultTTL: time.Hour, MaxTTL: 24 * time.Hour}).Validate()
		require.NoError(t, err)
	})

	t.Run("default exceeds max", func(t *testing.T) {
		t.Parallel()
		err := (service.SessionConfig{DefaultTTL: 2 * time.Hour, MaxTTL: time.Hour}).Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "default_ttl")
	})

	t.Run("non-positive default", func(t *testing.T) {
		t.Parallel()
		err := (service.SessionConfig{DefaultTTL: 0, MaxTTL: time.Hour}).Validate()
		require.Error(t, err)
	})

	t.Run("non-positive max", func(t *testing.T) {
		t.Parallel()
		err := (service.SessionConfig{DefaultTTL: time.Hour, MaxTTL: 0}).Validate()
		require.Error(t, err)
	})
}

func TestPlatformConfigValidate(t *testing.T) {
	t.Parallel()
	t.Run("zero value validates (bootstrap off by default)", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, PlatformConfig{}.Validate())
	})

	t.Run("bootstrap enabled without project id validates (server owns the id)", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, PlatformConfig{BootstrapProject: true}.Validate())
	})

	t.Run("bootstrap enabled with the built-in project id validates", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, PlatformConfig{BootstrapProject: true, ProjectID: "proj_platform"}.Validate())
	})

	t.Run("bootstrap enabled with a diverging project id errors", func(t *testing.T) {
		t.Parallel()
		err := PlatformConfig{BootstrapProject: true, ProjectID: "proj_other"}.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "platform.bootstrap_project")
		assert.Contains(t, err.Error(), "proj_platform")
	})

	// A platform project's users can be granted any project, so an ordinary
	// project, whose editors write its sign-in configuration, is never one.
	t.Run("an ordinary project is not a platform project", func(t *testing.T) {
		t.Parallel()
		err := PlatformConfig{ProjectID: "proj_01H0000000000000000000000"}.Validate()
		require.ErrorContains(t, err, "only the built-in platform project")
		require.ErrorContains(t, err, "platform.bootstrap_project")
	})

	t.Run("the built-in id without bootstrap validates", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, PlatformConfig{ProjectID: "proj_platform"}.Validate())
	})

	t.Run("project id without the proj_ prefix errors", func(t *testing.T) {
		t.Parallel()
		err := PlatformConfig{ProjectID: "platform"}.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "platform.project_id")
	})

	t.Run("project id with an empty body errors", func(t *testing.T) {
		t.Parallel()
		require.Error(t, PlatformConfig{ProjectID: "proj_"}.Validate())
	})

	t.Run("project id with the wrong prefix errors", func(t *testing.T) {
		t.Parallel()
		require.Error(t, PlatformConfig{ProjectID: "user_01H0000000000000000000000"}.Validate())
	})

	t.Run("operators with a platform project are valid", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, PlatformConfig{BootstrapProject: true, Operators: []string{"user_platformadmin"}}.Validate())
		require.NoError(t, PlatformConfig{ProjectID: "proj_platform", Operators: []string{"user_01H0000000000000000000000"}}.Validate())
	})

	t.Run("operators without a platform project error", func(t *testing.T) {
		t.Parallel()
		err := PlatformConfig{Operators: []string{"user_platformadmin"}}.Validate()
		require.ErrorContains(t, err, "platform.operators needs a platform project")
	})

	t.Run("a root account names a user of the platform project", func(t *testing.T) {
		t.Parallel()
		c := PlatformConfig{BootstrapProject: true, RootUserID: "user_platformadmin"}
		require.NoError(t, c.Validate())
		assert.Equal(t, domain.RootAccount{ProjectID: domain.PlatformProjectID, UserID: "user_platformadmin"}, c.RootAccount())
		assert.Equal(t, domain.RootAccount{}, PlatformConfig{BootstrapProject: true}.RootAccount(), "none configured")
		assert.Equal(t, []string{"user_ops", "user_platformadmin"},
			PlatformConfig{BootstrapProject: true, Operators: []string{"user_ops"}, RootUserID: "user_platformadmin"}.Admins(),
			"configuration makes the root account a platform admin")
		assert.Equal(t, []string{"user_platformadmin"},
			PlatformConfig{BootstrapProject: true, Operators: []string{"user_platformadmin"}, RootUserID: "user_platformadmin"}.Admins(), "once")

		err := PlatformConfig{RootUserID: "user_platformadmin"}.Validate()
		require.ErrorContains(t, err, "platform.root_user_id needs a platform project")
		for _, id := range []string{"team_ops", "ffo@zitadel.com", " user_platformadmin"} {
			err := PlatformConfig{BootstrapProject: true, RootUserID: id}.Validate()
			require.ErrorContains(t, err, "platform.root_user_id", "%q", id)
		}
	})

	t.Run("an operator that is not a user id errors", func(t *testing.T) {
		t.Parallel()
		for _, id := range []string{"team_ops", "ffo@zitadel.com", " user_platformadmin", ""} {
			err := PlatformConfig{BootstrapProject: true, Operators: []string{id}}.Validate()
			require.ErrorContains(t, err, "platform.operators", "%q", id)
		}
	})
}

func TestPlatformConfigResolvedProjectID(t *testing.T) {
	t.Parallel()
	t.Run("bootstrap resolves to the built-in id", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, "proj_platform", PlatformConfig{BootstrapProject: true}.ResolvedProjectID())
	})

	t.Run("bootstrap wins over an explicit pin", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, "proj_platform", PlatformConfig{BootstrapProject: true, ProjectID: "proj_platform"}.ResolvedProjectID())
	})

	t.Run("no bootstrap returns the built-in id platform.project_id names", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, "proj_platform", PlatformConfig{ProjectID: "proj_platform"}.ResolvedProjectID())
	})

	t.Run("no bootstrap and no pin is empty", func(t *testing.T) {
		t.Parallel()
		assert.Empty(t, PlatformConfig{}.ResolvedProjectID())
	})
}

func TestPlatformConfigProvisioningProjectID(t *testing.T) {
	t.Parallel()
	t.Run("bootstrap opts into platform provisioning", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, "proj_platform", PlatformConfig{BootstrapProject: true}.ProvisioningProjectID())
	})

	// The doctrine under test: platform.project_id alone keeps a platform
	// project that predates seeding as it was (#527); it does not opt the
	// deployment into provisioning, so registrations mint no personal teams
	// (#605, #736).
	t.Run("platform.project_id alone does NOT opt in", func(t *testing.T) {
		t.Parallel()
		assert.Empty(t, PlatformConfig{ProjectID: "proj_platform"}.ProvisioningProjectID())
	})

	t.Run("no bootstrap and no pin is empty", func(t *testing.T) {
		t.Parallel()
		assert.Empty(t, PlatformConfig{}.ProvisioningProjectID())
	})
}

// A console path at or under the IdP callback's routes would overlap the
// callback pattern, which ServeMux answers with a panic at boot.
func TestServerConfigValidate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		cfg     ServerConfig
		wantKey string
	}{
		{name: "the default path validates", cfg: ServerConfig{ConsoleEnabled: true, ConsolePath: "/ui/console"}},
		{name: "a console path under /idp errors", cfg: ServerConfig{ConsoleEnabled: true, ConsolePath: "/idp/console"}, wantKey: "server.console_path"},
		{name: "a console path of /idp itself errors", cfg: ServerConfig{ConsoleEnabled: true, ConsolePath: "/idp"}, wantKey: "server.console_path"},
		{name: "a console path under /__nextgen/idp errors", cfg: ServerConfig{ConsoleEnabled: true, ConsolePath: "/__nextgen/idp/admin"}, wantKey: "server.console_path"},
		{name: "a path that only shares the prefix's letters validates", cfg: ServerConfig{ConsoleEnabled: true, ConsolePath: "/idps"}},
		{name: "a console path of /oauth errors", cfg: ServerConfig{ConsoleEnabled: true, ConsolePath: "/oauth"}, wantKey: "server.console_path"},
		{name: "a console path under /.well-known errors", cfg: ServerConfig{ConsoleEnabled: true, ConsolePath: "/.well-known/console"}, wantKey: "server.console_path"},
		{name: "a disabled console is not checked", cfg: ServerConfig{ConsoleEnabled: false, ConsolePath: "/idp/console"}},
		{name: "a console origin validates", cfg: ServerConfig{ConsoleOrigins: []string{"https://console.example.com"}}},
		// The hosted cloud serves the console apart from the server, so its
		// origins are checked with the embedded console off.
		{name: "a console origin with no scheme errors", cfg: ServerConfig{ConsoleOrigins: []string{"console.example.com"}}, wantKey: "server.console_origins"},
		{name: "trusted proxy hops validate", cfg: ServerConfig{TrustedProxyHops: 2}},
		{name: "negative trusted proxy hops error", cfg: ServerConfig{TrustedProxyHops: -1}, wantKey: "server.trusted_proxy_hops"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.cfg.Validate()
			if tt.wantKey == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantKey)
		})
	}
}

// Personal access tokens are off unless a deployment switches them on, as
// the OAuth server is: off, no person's bearer reaches the API through one
// (ADR 095).
func TestLoadConfigPersonalAccessTokens(t *testing.T) {
	t.Setenv("NEXTGEN_SERVER_ENCRYPTION_KEY", "4D61737465726B65794E65656473546F48617665333243686172616374657273")
	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)
	assert.False(t, cfg.PersonalAccessTokens.Enabled, "off by default")

	t.Setenv("NEXTGEN_PERSONAL_ACCESS_TOKENS_ENABLED", "true")
	cfg, err = loadConfig(configPath)
	require.NoError(t, err)
	assert.True(t, cfg.PersonalAccessTokens.Enabled)
}

func TestLoadConfigConsoleAnalyticsIsOnUnlessTurnedOff(t *testing.T) {
	t.Setenv("NEXTGEN_SERVER_ENCRYPTION_KEY", "4D61737465726B65794E65656473546F48617665333243686172616374657273")
	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)
	assert.True(t, cfg.Console.Analytics.Enabled)

	t.Setenv("NEXTGEN_CONSOLE_ANALYTICS_ENABLED", "false")
	cfg, err = loadConfig(configPath)
	require.NoError(t, err)
	assert.False(t, cfg.Console.Analytics.Enabled)
}

// ADR 103 §11: every server has a cell, `all` included, and `local` is the
// one it takes when NEXTGEN_CELL_ID names none.
func TestLoadConfigCellID(t *testing.T) {
	t.Setenv("NEXTGEN_SERVER_ENCRYPTION_KEY", "4D61737465726B65794E65656473546F48617665333243686172616374657273")
	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := readConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, domain.DefaultCellID, cfg.Cell.ID)

	t.Setenv("NEXTGEN_CELL_ID", "eu1")
	cfg, err = readConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, "eu1", cfg.Cell.ID)

	for _, invalid := range []string{"eu_1", "EU1", "1eu", "e", "a-cell", "averyveryverylongcell"} {
		t.Setenv("NEXTGEN_CELL_ID", invalid)
		_, err = readConfig(configPath)
		require.ErrorContains(t, err, "NEXTGEN_CELL_ID", invalid)
	}
}

func TestCellConfigValidate(t *testing.T) {
	t.Parallel()
	for _, valid := range []string{"local", "eu1", "us1", "ab", "a234567890123456"} {
		require.NoError(t, CellConfig{ID: valid}.Validate(), valid)
	}
	for _, invalid := range []string{"", "a", "a2345678901234567", "eu_1", "Eu1", "1eu", "eu-1", "eu 1"} {
		require.Error(t, CellConfig{ID: invalid}.Validate(), invalid)
	}
}

// ADR 103 §1: NEXTGEN_ROLE says what a server is, `all` unless it names
// another; a platform's cell is its built-in one, eu1 unless named.
func TestLoadConfigRole(t *testing.T) {
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())
	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := readConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, RoleAll, cfg.Role)

	t.Setenv("NEXTGEN_ROLE", "platform")
	_, err = readConfig(configPath)
	require.ErrorContains(t, err, "platform.bootstrap_project", "a platform holds the platform project")
	t.Setenv("NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT", "true")
	cfg, err = readConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, RolePlatform, cfg.Role)
	assert.Equal(t, DefaultBuiltinCellID, cfg.Cell.ID)
	t.Setenv("NEXTGEN_CELL_ID", "de1")
	t.Setenv("NEXTGEN_CELL_JURISDICTION", "de")
	cfg, err = readConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, "de1", cfg.Cell.ID)
	assert.Equal(t, "de", cfg.Cell.Jurisdiction)
	t.Setenv("NEXTGEN_CELL_JURISDICTION", "DE")
	_, err = readConfig(configPath)
	require.ErrorContains(t, err, "NEXTGEN_CELL_JURISDICTION")

	t.Setenv("NEXTGEN_ROLE", "cell")
	t.Setenv("NEXTGEN_CELL_ID", "us1")
	t.Setenv("NEXTGEN_CELL_JURISDICTION", "")
	t.Setenv("NEXTGEN_CELL_PLATFORM_URL", "https://platform.internal")
	_, err = readConfig(configPath)
	require.ErrorContains(t, err, "holds no platform project")
	t.Setenv("NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT", "false")
	t.Setenv("NEXTGEN_CELL_JOIN_TOKEN", "zcjt_secret")
	cfg, err = readConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, CellConfig{
		ID: "us1", PlatformURL: "https://platform.internal", JoinToken: "zcjt_secret",
		UnclaimedDeletion: service.DefaultUnclaimedDeletionConfig(),
	}, cfg.Cell)
	t.Setenv("NEXTGEN_CELL_UNCLAIMED_DELETION_WINDOW", "720h")
	t.Setenv("NEXTGEN_CELL_UNCLAIMED_DELETION_DRY_RUN", "true")
	cfg, err = readConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, 720*time.Hour, cfg.Cell.UnclaimedDeletion.Window)
	assert.True(t, cfg.Cell.UnclaimedDeletion.DryRun)
	t.Setenv("NEXTGEN_CELL_UNCLAIMED_DELETION_WINDOW", "24h")
	_, err = readConfig(configPath)
	require.ErrorContains(t, err, "NEXTGEN_CELL_UNCLAIMED_DELETION_WINDOW", "never shorter than the claim window")
	t.Setenv("NEXTGEN_CELL_UNCLAIMED_DELETION_WINDOW", "")
	t.Setenv("NEXTGEN_CELL_UNCLAIMED_DELETION_DRY_RUN", "")
	t.Setenv("NEXTGEN_CELL_PLATFORM_AUTH", "google")
	cfg, err = readConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, "google", cfg.Cell.PlatformAuth)
	t.Setenv("NEXTGEN_CELL_PLATFORM_AUTH", "aws")
	_, err = readConfig(configPath)
	require.ErrorContains(t, err, "NEXTGEN_CELL_PLATFORM_AUTH")
	t.Setenv("NEXTGEN_CELL_PLATFORM_AUTH", "")
	t.Setenv("NEXTGEN_CELL_PLATFORM_URL", "platform.internal/x")
	_, err = readConfig(configPath)
	require.ErrorContains(t, err, "NEXTGEN_CELL_PLATFORM_URL")

	t.Setenv("NEXTGEN_ROLE", "edge")
	_, err = readConfig(configPath)
	require.ErrorContains(t, err, "NEXTGEN_ROLE")
}
