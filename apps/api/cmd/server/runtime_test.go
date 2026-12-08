package server

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
)

// clearDefaultDataDir removes the data dir beside the test binary so an earlier
// loadConfig test cannot make these assertions order-dependent. Safe to call:
// the parallel tests in this package never touch the default data dir.
func clearDefaultDataDir(t *testing.T) string {
	t.Helper()
	path, err := defaultServerDataDir()
	require.NoError(t, err)
	require.NotEmpty(t, path)
	require.NoError(t, os.RemoveAll(path))
	return path
}

// The container entrypoint lives in root-owned /usr/local/bin, so deriving the
// default must not touch the filesystem: an eager mkdir there aborted startup
// for the image's own non-root user even when data_dir pointed elsewhere.
func TestDefaultServerDataDirHasNoSideEffects(t *testing.T) {
	path := clearDefaultDataDir(t)

	_, err := defaultServerDataDir()
	require.NoError(t, err)

	assert.NoDirExists(t, path, "computing the default data dir must not create it")
}

func TestLoadConfigCreatesOnlyTheConfiguredDataDir(t *testing.T) {
	defaultDir := clearDefaultDataDir(t)
	dataDir := filepath.Join(t.TempDir(), "configured")
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", dataDir)

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)

	assert.Equal(t, dataDir, cfg.Server.DataDir)
	assert.DirExists(t, dataDir)
	assert.NoDirExists(t, defaultDir, "the unused default data dir must not be created")
}

func TestEnsureServerDataDirReportsAnUnwritableParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows does not enforce the POSIX mode bits this test makes the parent unwritable with")
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	parent := t.TempDir()
	require.NoError(t, os.Chmod(parent, 0o500))
	t.Cleanup(func() { _ = os.Chmod(parent, 0o700) })

	err := ensureServerDataDir(filepath.Join(parent, "nextgen-data"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to create server data dir")
}

func TestLoadConfigCreatesAndReusesMasterKeyFile(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", dataDir)

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)

	keyDir := filepath.Join(dataDir, defaultMasterKeyDirName)
	assert.DirExists(t, keyDir)

	entries, err := os.ReadDir(keyDir)
	require.NoError(t, err)
	var keyFilePath string
	for _, e := range entries {
		if !e.IsDir() {
			keyFilePath = filepath.Join(keyDir, e.Name())
			break
		}
	}
	assert.NotEmpty(t, keyFilePath)
	assert.FileExists(t, keyFilePath)

	if assert.Contains(t, cfg.Server.MasterKeys, masterKeyFileName) {
		assert.Equal(t, &MasterKeyConfig{
			File:             keyFilePath,
			UseForEncryption: true,
		}, cfg.Server.MasterKeys[masterKeyFileName])
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(keyFilePath)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}

	// A generated key is an AES-256 key, safe against a quantum computer.
	raw, err := os.ReadFile(keyFilePath)
	require.NoError(t, err)
	material, err := crypto.ParseMasterKey(string(raw))
	require.NoError(t, err)
	assert.Len(t, material.AES, crypto.AESMasterKeySize)
	assert.Nil(t, material.RSA)

	cfg2, err := loadConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, cfg.Server.MasterKeys, cfg2.Server.MasterKeys)
}

func TestLoadConfigDoesNotCreateMasterKeyFileWhenKeyConfigured(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", dataDir)

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, []byte(`
server:
  master_keys:
    configured-master-key: 
      use_for_encryption: true
      private_key: configured-private-key
`), 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)

	// A configured key means ensureServerMasterKey generates nothing: the master
	// key directory is created but no key file is written into it.
	require.Len(t, cfg.Server.MasterKeys, 1)
	if assert.Contains(t, cfg.Server.MasterKeys, "configured-master-key") {
		assert.Equal(t, &MasterKeyConfig{
			UseForEncryption: true,
			PrivateKey:       "configured-private-key",
		}, cfg.Server.MasterKeys["configured-master-key"])
	}

	// The directory exists, but no key file was generated.
	entries, err := os.ReadDir(filepath.Join(dataDir, defaultMasterKeyDirName))
	require.NoError(t, err)
	assert.Empty(t, entries, "no key file should be generated when a key is configured")
}

// Generation off is the production posture: on ephemeral storage a generated
// key is minted per instance, and project KEKs wrapped by one instance cannot be
// unwrapped by the next. Failing the start is the recoverable failure.
func TestLoadConfigFailsWhenMasterKeyGenerationIsDisabled(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", dataDir)
	t.Setenv("NEXTGEN_SERVER_GENERATE_MASTER_KEY", "false")

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	_, err := loadConfig(configPath)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no master key")
	assert.Contains(t, err.Error(), flagDisableMasterKeyGeneration, "the error has to name the way back")

	entries, err := os.ReadDir(filepath.Join(dataDir, defaultMasterKeyDirName))
	require.NoError(t, err)
	assert.Empty(t, entries, "a refused start must not leave a key behind")
}

func TestLoadConfigUsesTheKeyDirectoryWhenGenerationIsDisabled(t *testing.T) {
	dataDir := t.TempDir()
	masterKeyDir := filepath.Join(dataDir, defaultMasterKeyDirName)
	require.NoError(t, os.MkdirAll(masterKeyDir, 0o700))
	keyPath := writeMasterKeyFile(t, masterKeyDir, "mounted-key.pem", time.Now())

	t.Setenv("NEXTGEN_SERVER_DATA_DIR", dataDir)
	t.Setenv("NEXTGEN_SERVER_GENERATE_MASTER_KEY", "false")

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err, "a key that is present is still discovered with generation off")

	// This is how a container gets its key: mounted into the directory, which
	// is discovered by file name, with generation off as the guard.
	if assert.Contains(t, cfg.Server.MasterKeys, "mounted-key.pem") {
		assert.Equal(t, &MasterKeyConfig{File: keyPath, UseForEncryption: true},
			cfg.Server.MasterKeys["mounted-key.pem"])
	}
}

// The flag is the operator's last word: it has to beat a config file that says
// the opposite, which is what makes it usable as a deployment-wide guard.
func TestDisableMasterKeyGenerationFlagOutranksTheConfigFile(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", dataDir)

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, []byte(`
server:
  generate_master_key: true
`), 0o600))

	// Without the flag the config file wins and a key is generated.
	cfg, err := loadConfig(configPath)
	require.NoError(t, err)
	require.Len(t, cfg.Server.MasterKeys, 1)

	cmd := NewCommand()
	require.NoError(t, cmd.Flags().Set(flagDisableMasterKeyGeneration, "true"))
	overrides, err := flagOverrides(cmd.Flags())
	require.NoError(t, err)
	require.Len(t, overrides, 1)

	// A fresh data dir, so the key generated above is not the one found.
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", t.TempDir())

	_, err = loadConfig(configPath, overrides...)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no master key")
}

// The other half of the newest-file rule: a directory key is decrypt-only when
// the config already carries keys, since the config is what names the key to
// encrypt with. loadMasterKeysFromFileSystem decides that from one boolean, so
// both of its answers need a test.
func TestEnsureServerMasterKeyLeavesDirectoryKeysDecryptOnlyWhenKeysAreConfigured(t *testing.T) {
	dataDir := t.TempDir()
	masterKeyDir := filepath.Join(dataDir, defaultMasterKeyDirName)
	require.NoError(t, os.MkdirAll(masterKeyDir, 0o700))
	fromDir := writeMasterKeyFile(t, masterKeyDir, "rotated-out.pem", time.Now())

	cfg := &ServerConfig{
		DataDir: dataDir,
		MasterKeys: map[string]*MasterKeyConfig{
			"configured": {PrivateKey: "configured-private-key", UseForEncryption: true},
		},
	}
	require.NoError(t, ensureServerMasterKey(cfg))

	require.Len(t, cfg.MasterKeys, 2)
	assert.Equal(t, &MasterKeyConfig{File: fromDir}, cfg.MasterKeys["rotated-out.pem"],
		"a directory key must not take over encryption from the configured one")
	assert.Equal(t, &MasterKeyConfig{PrivateKey: "configured-private-key", UseForEncryption: true},
		cfg.MasterKeys["configured"])
}

func TestDefaultSQLitePathUsesDataDir(t *testing.T) {
	dataDir := t.TempDir()
	assert.Equal(t, filepath.Join(dataDir, "zitadel.db"), defaultSQLitePath(dataDir))
}

// writeMasterKeyFile writes a master key file with a specific modification time
// so tests can control which key is considered the newest.
func writeMasterKeyFile(t *testing.T, masterKeyDir, name string, modTime time.Time) string {
	t.Helper()
	path := filepath.Join(masterKeyDir, name)
	require.NoError(t, os.WriteFile(path, []byte(name), 0o600))
	require.NoError(t, os.Chtimes(path, modTime, modTime))
	return path
}

func TestEnsureServerMasterKeyLoadsAllKeysAndMarksNewestForEncryption(t *testing.T) {
	dataDir := t.TempDir()
	masterKeyDir := filepath.Join(dataDir, defaultMasterKeyDirName)
	require.NoError(t, os.MkdirAll(masterKeyDir, 0o700))

	// Three keys with increasing modification times; the last is the newest.
	base := time.Now()
	oldest := writeMasterKeyFile(t, masterKeyDir, "master-key-1.pem", base.Add(-2*time.Hour))
	middle := writeMasterKeyFile(t, masterKeyDir, "master-key-2.pem", base.Add(-1*time.Hour))
	newest := writeMasterKeyFile(t, masterKeyDir, "master-key-3.pem", base)

	cfg := &ServerConfig{DataDir: dataDir}
	require.NoError(t, ensureServerMasterKey(cfg))

	// Every key file is loaded as a file-backed entry.
	require.Len(t, cfg.MasterKeys, 3)
	if assert.Contains(t, cfg.MasterKeys, "master-key-1.pem") {
		assert.Equal(t, cfg.MasterKeys["master-key-1.pem"], &MasterKeyConfig{File: oldest})
	}
	if assert.Contains(t, cfg.MasterKeys, "master-key-2.pem") {
		assert.Equal(t, cfg.MasterKeys["master-key-2.pem"], &MasterKeyConfig{File: middle})
	}
	if assert.Contains(t, cfg.MasterKeys, "master-key-3.pem") {
		assert.Equal(t, cfg.MasterKeys["master-key-3.pem"], &MasterKeyConfig{File: newest, UseForEncryption: true})
	}

	// Exactly one key is marked for encryption, and it is the newest.
	var forEncryption []*MasterKeyConfig
	for _, k := range cfg.MasterKeys {
		if k.UseForEncryption {
			forEncryption = append(forEncryption, k)
		}
	}
	require.Len(t, forEncryption, 1)
	assert.Equal(t, newest, forEncryption[0].File)
}

// The variables this reports are the ones viper drops in silence: master_keys
// is a map keyed by key id, and AutomaticEnv cannot discover a map key.
func TestIgnoredMasterKeyEnv(t *testing.T) {
	got := ignoredMasterKeyEnv([]string{
		"NEXTGEN_SERVER_MASTER_KEYS_PRIMARY_USE_FOR_ENCRYPTION=true",
		"NEXTGEN_SERVER_DATA_DIR=/var/lib/nextgen",
		"NEXTGEN_SERVER_MASTER_KEYS_PRIMARY_PRIVATE_KEY=secret",
		"PATH=/usr/bin",
		"NEXTGEN_SERVER_MASTER_KEYSNOTAKEY=x",
	})

	assert.Equal(t, []string{
		"NEXTGEN_SERVER_MASTER_KEYS_PRIMARY_PRIVATE_KEY",
		"NEXTGEN_SERVER_MASTER_KEYS_PRIMARY_USE_FOR_ENCRYPTION",
	}, got, "only the master key variables, named without their values, in a stable order")
}

func TestIgnoredMasterKeyEnvReportsNothingWhenNoneAreSet(t *testing.T) {
	assert.Empty(t, ignoredMasterKeyEnv([]string{"NEXTGEN_SERVER_DATA_DIR=/tmp", "HOME=/root"}))
}

// TestEnsureServerMasterKeyIgnoresProjectedVolumeMetadata reproduces the layout
// a Kubernetes-style projected secret volume creates — the shape Cloud Run and
// GKE both mount secrets with:
//
//	..2026_09_05_12_00_00.123456/master-key.jwk   the real file
//	..data -> ..2026_09_05_12_00_00.123456        symlink to the timestamped dir
//	master-key.jwk -> ..data/master-key.jwk       symlink to the key
//
// `..data` is a symlink, so DirEntry.IsDir() reports false for it and a scan
// that only skips directories adopts it as a key named "..data". Startup then
// fails in buildMasterKey with "is a directory".
func TestEnsureServerMasterKeyIgnoresProjectedVolumeMetadata(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows needs elevated privileges or Developer Mode to create the symlinks this layout is made of")
	}
	dataDir := t.TempDir()
	masterKeyDir := filepath.Join(dataDir, defaultMasterKeyDirName)
	timestampedDir := filepath.Join(masterKeyDir, "..2026_09_05_12_00_00.123456")
	require.NoError(t, os.MkdirAll(timestampedDir, 0o700))

	require.NoError(t, os.WriteFile(filepath.Join(timestampedDir, masterKeyFileName), []byte("key-material"), 0o600))
	require.NoError(t, os.Symlink("..2026_09_05_12_00_00.123456", filepath.Join(masterKeyDir, "..data")))
	require.NoError(t, os.Symlink(filepath.Join("..data", masterKeyFileName), filepath.Join(masterKeyDir, masterKeyFileName)))

	cfg := &ServerConfig{DataDir: dataDir}
	require.NoError(t, ensureServerMasterKey(cfg))

	// Only the key itself is picked up: the "..data" symlink and the
	// timestamped directory behind it are both ignored.
	require.Len(t, cfg.MasterKeys, 1)
	require.Contains(t, cfg.MasterKeys, masterKeyFileName)
	assert.NotContains(t, cfg.MasterKeys, "..data")
	assert.Equal(t, &MasterKeyConfig{
		File:             filepath.Join(masterKeyDir, masterKeyFileName),
		UseForEncryption: true,
	}, cfg.MasterKeys[masterKeyFileName])

	// The mounted key was adopted rather than generated over: the directory
	// still holds exactly what the projection put there, and master-key.jwk is
	// still the symlink, not a regular file createMasterKey wrote.
	entries, err := os.ReadDir(masterKeyDir)
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	assert.ElementsMatch(t, []string{"..2026_09_05_12_00_00.123456", "..data", masterKeyFileName}, names)

	info, err := os.Lstat(filepath.Join(masterKeyDir, masterKeyFileName))
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink, "the mounted key should still be the projection's symlink")
}

// A symlink to a directory is not a key even without a dot prefix: DirEntry
// reports on the link, so only following it tells the two apart.
func TestEnsureServerMasterKeyIgnoresSymlinkedDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows needs elevated privileges or Developer Mode to create the symlinks this layout is made of")
	}
	dataDir := t.TempDir()
	masterKeyDir := filepath.Join(dataDir, defaultMasterKeyDirName)
	realDir := filepath.Join(masterKeyDir, "nested")
	require.NoError(t, os.MkdirAll(realDir, 0o700))
	require.NoError(t, os.Symlink("nested", filepath.Join(masterKeyDir, "linked-dir")))

	key := writeMasterKeyFile(t, masterKeyDir, masterKeyFileName, time.Now())

	cfg := &ServerConfig{DataDir: dataDir}
	require.NoError(t, ensureServerMasterKey(cfg))

	require.Len(t, cfg.MasterKeys, 1)
	assert.NotContains(t, cfg.MasterKeys, "linked-dir")
	assert.Equal(t, &MasterKeyConfig{File: key, UseForEncryption: true}, cfg.MasterKeys[masterKeyFileName])
}

// A stray dotfile — an editor swap file, .DS_Store — must not become a key, and
// must not suppress generation when it is the only thing in the directory.
func TestEnsureServerMasterKeyIgnoresStrayDotfile(t *testing.T) {
	dataDir := t.TempDir()
	masterKeyDir := filepath.Join(dataDir, defaultMasterKeyDirName)
	require.NoError(t, os.MkdirAll(masterKeyDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(masterKeyDir, ".DS_Store"), []byte("not a key"), 0o600))

	cfg := &ServerConfig{DataDir: dataDir, GenerateMasterKey: true}
	require.NoError(t, ensureServerMasterKey(cfg))

	// The dotfile is not a key, so the directory counts as empty and a key is
	// generated — under the generated name, not the dotfile's.
	require.Len(t, cfg.MasterKeys, 1)
	require.Contains(t, cfg.MasterKeys, masterKeyFileName)
	assert.NotContains(t, cfg.MasterKeys, ".DS_Store")
	assert.FileExists(t, filepath.Join(masterKeyDir, masterKeyFileName))
}

func TestLoadConfigHTTPClientDefaultsAndEnvOverride(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", dataDir)
	t.Setenv("NEXTGEN_HTTPCLIENT_ALLOW_LIST", "localhost,127.0.0.0/8")

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)

	assert.Equal(t, httputil.DefaultDenyList, cfg.HTTPClient.DenyList)
	assert.Equal(t, 10*time.Second, cfg.HTTPClient.Timeout)
	assert.Equal(t, int64(1<<20), cfg.HTTPClient.MaxBodySize)
	assert.Equal(t, 5, cfg.HTTPClient.MaxRedirects)
	assert.False(t, cfg.HTTPClient.AllowHTTPSDowngrade)
	assert.Equal(t, []string{"localhost", "127.0.0.0/8"}, cfg.HTTPClient.AllowList,
		"comma-separated env override must split into entries")
	assert.Equal(t, 30*time.Second, cfg.Schema.ResolveTimeout)
	assertSharedHostsEqual(t, domain.DefaultSharedHosts, cfg.Origins.SharedHosts)

	client, err := cfg.HTTPClient.NewClient()
	require.NoError(t, err)
	require.NotNil(t, client)
}

func TestLoadConfigOriginsSharedHostsReplace(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", dataDir)

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, []byte(`
origins:
  shared_hosts:
    pages.dev: '^\*\.[^*]+\.pages\.dev$'
`), 0o600))

	cfg, err := loadConfig(configPath)
	require.NoError(t, err)
	require.Len(t, cfg.Origins.SharedHosts, 1,
		"origins.shared_hosts replaces the default map rather than merging")
	require.Contains(t, cfg.Origins.SharedHosts, "pages.dev")
	assert.Equal(t, domain.DefaultSharedHostPatterns["pages.dev"], cfg.Origins.SharedHosts["pages.dev"].String())
}

func TestLoadConfigOriginsSharedHostsBadRegexp(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", dataDir)

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, []byte(`
origins:
  shared_hosts:
    bad.host: '['
`), 0o600))

	_, err := loadConfig(configPath)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "decode config")
}

func assertSharedHostsEqual(t *testing.T, want, got map[string]*regexp.Regexp) {
	t.Helper()
	require.Equal(t, len(want), len(got))
	for host, pattern := range want {
		gotPattern, ok := got[host]
		require.True(t, ok, "missing shared host %q", host)
		require.NotNil(t, gotPattern)
		assert.Equal(t, pattern.String(), gotPattern.String(), host)
	}
}

func TestLoadConfigRejectsMalformedDenyListEntry(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", dataDir)
	t.Setenv("NEXTGEN_HTTPCLIENT_DENY_LIST", "10.0.0.0/99")

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	_, err := loadConfig(configPath)
	require.ErrorContains(t, err, "invalid CIDR entry")
}

func TestLoadConfigRejectsNegativeResolveTimeout(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("NEXTGEN_SERVER_DATA_DIR", dataDir)
	t.Setenv("NEXTGEN_SCHEMA_RESOLVE_TIMEOUT", "-5s")

	configPath := filepath.Join(t.TempDir(), "nextgen.yaml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	_, err := loadConfig(configPath)
	require.ErrorContains(t, err, "schema.resolve_timeout must not be negative")
}

// A data dir from before AES master keys holds master-key.pem (RSA). It keeps
// being the key: the server must not generate a master-key.jwk beside it,
// which would become the encryption key and leave nothing to rotate from.
func TestEnsureServerMasterKeyKeepsLegacyPEM(t *testing.T) {
	dataDir := t.TempDir()
	masterKeyDir := filepath.Join(dataDir, defaultMasterKeyDirName)
	require.NoError(t, os.MkdirAll(masterKeyDir, 0o700))
	pemPath := filepath.Join(masterKeyDir, "master-key.pem")
	require.NoError(t, os.WriteFile(pemPath, []byte("legacy-rsa-pem"), 0o600))

	cfg := &ServerConfig{DataDir: dataDir, GenerateMasterKey: true}
	require.NoError(t, ensureServerMasterKey(cfg))

	assert.Equal(t, map[string]*MasterKeyConfig{
		"master-key.pem": {File: pemPath, UseForEncryption: true},
	}, cfg.MasterKeys)
	_, err := os.Stat(filepath.Join(masterKeyDir, masterKeyFileName))
	assert.ErrorIs(t, err, os.ErrNotExist, "no AES key is generated beside the legacy one")
}
