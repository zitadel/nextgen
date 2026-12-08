package main

import (
	"encoding/base64"
	"os"
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/cell"
)

// regionEnv clears every variable a region's secrets touch, for cell us1
// and eu1, so a case sets only what it is about.
func regionEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"NEXTGEN_CELL_ID", "NEXTGEN_CELLS", "NEXTGEN_CELL_HOP_SECRET", hopKeyVar,
		"NEXTGEN_CELL_PLATFORM_DSN", "NEXTGEN_CELL_PLATFORM_PRIMARY_DSN",
		launcherRoleVar, platformLeadVar,
		"MASTER_KEY_PEM_B64", "MASTER_KEY_ID", "MASTER_KEY_PREVIOUS_PEM_B64", "MASTER_KEY_PREVIOUS_ID",
	} {
		t.Setenv(key, "")
		require.NoError(t, os.Unsetenv(key))
	}
	for _, c := range []string{"US1", "EU1"} {
		for _, suffix := range []string{
			"_DATABASE_URL", "_MIGRATOR_DATABASE_URL", "_PLATFORM_DSN", "_PLATFORM_PRIMARY_DSN", "_HOP_KEY",
			"_MASTER_KEY_PEM_B64", "_MASTER_KEY_ID", "_MASTER_KEY_PREVIOUS_PEM_B64", "_MASTER_KEY_PREVIOUS_ID",
		} {
			t.Setenv("CLOUD_"+c+suffix, "")
			require.NoError(t, os.Unsetenv("CLOUD_"+c+suffix))
		}
	}
	t.Setenv("NEXTGEN_CELLS", "eu1,us1")
	t.Setenv("CLOUD_US1_DATABASE_URL", "postgres://us1")
	t.Setenv("CLOUD_US1_MIGRATOR_DATABASE_URL", "postgres://us1-migrator")
	t.Setenv("CLOUD_EU1_DATABASE_URL", "postgres://eu1")
	t.Setenv("CLOUD_EU1_MIGRATOR_DATABASE_URL", "postgres://eu1-migrator")
	t.Setenv(platformLeadVar, "eu1")
}

func unset(t *testing.T, key string) {
	t.Helper()
	_, ok := os.LookupEnv(key)
	assert.False(t, ok, "%s is still set", key)
}

// TestACellTakesItsOwnMasterKeyAsASet: a cell with a master key of its own
// takes it, its id and its previous key, and nothing of the shared key, not
// even the shared previous one.
func TestACellTakesItsOwnMasterKeyAsASet(t *testing.T) {
	regionEnv(t)
	stampCell(t, "us1")
	t.Setenv("MASTER_KEY_PEM_B64", "shared-pem")
	t.Setenv("MASTER_KEY_ID", "shared")
	t.Setenv("MASTER_KEY_PREVIOUS_PEM_B64", "shared-old-pem")
	t.Setenv("MASTER_KEY_PREVIOUS_ID", "shared-old")
	t.Setenv("CLOUD_US1_MASTER_KEY_PEM_B64", "us1-pem")
	t.Setenv("CLOUD_US1_MASTER_KEY_ID", "us1")

	require.NoError(t, applyCell())
	assert.Equal(t, "us1-pem", os.Getenv("MASTER_KEY_PEM_B64"))
	assert.Equal(t, "us1", os.Getenv("MASTER_KEY_ID"))
	unset(t, "MASTER_KEY_PREVIOUS_PEM_B64")
	unset(t, "MASTER_KEY_PREVIOUS_ID")
}

// TestACellMovesToItsOwnMasterKeyByRotation: the shared key becomes the
// cell's previous one, named for the cell.
func TestACellMovesToItsOwnMasterKeyByRotation(t *testing.T) {
	regionEnv(t)
	stampCell(t, "us1")
	t.Setenv("MASTER_KEY_PEM_B64", "shared-pem")
	t.Setenv("MASTER_KEY_ID", "shared")
	t.Setenv("CLOUD_US1_MASTER_KEY_PEM_B64", "us1-pem")
	t.Setenv("CLOUD_US1_MASTER_KEY_ID", "us1")
	t.Setenv("CLOUD_US1_MASTER_KEY_PREVIOUS_PEM_B64", "shared-pem")
	t.Setenv("CLOUD_US1_MASTER_KEY_PREVIOUS_ID", "shared")

	require.NoError(t, applyCell())
	assert.Equal(t, "us1-pem", os.Getenv("MASTER_KEY_PEM_B64"))
	assert.Equal(t, "us1", os.Getenv("MASTER_KEY_ID"))
	assert.Equal(t, "shared-pem", os.Getenv("MASTER_KEY_PREVIOUS_PEM_B64"))
	assert.Equal(t, "shared", os.Getenv("MASTER_KEY_PREVIOUS_ID"))
}

// TestACellWithoutItsOwnSecretsKeepsTheSharedOnes: today's deployments.
func TestACellWithoutItsOwnSecretsKeepsTheSharedOnes(t *testing.T) {
	regionEnv(t)
	stampCell(t, "us1")
	t.Setenv("MASTER_KEY_PEM_B64", "shared-pem")
	t.Setenv("MASTER_KEY_ID", "shared")
	t.Setenv("MASTER_KEY_PREVIOUS_PEM_B64", "shared-old-pem")
	t.Setenv("MASTER_KEY_PREVIOUS_ID", "shared-old")
	t.Setenv("NEXTGEN_CELL_HOP_SECRET", "hop-secret")
	t.Setenv("NEXTGEN_CELL_PLATFORM_PRIMARY_DSN", "postgres://cp-writer")
	// Another region's own values are not this cell's.
	t.Setenv("CLOUD_EU1_MASTER_KEY_PEM_B64", "eu1-pem")
	t.Setenv("CLOUD_EU1_MASTER_KEY_ID", "eu1")
	t.Setenv("CLOUD_EU1_PLATFORM_PRIMARY_DSN", "postgres://cp-writer-as-eu1")

	require.NoError(t, applyCell())
	assert.Equal(t, "shared-pem", os.Getenv("MASTER_KEY_PEM_B64"))
	assert.Equal(t, "shared", os.Getenv("MASTER_KEY_ID"))
	assert.Equal(t, "shared-old-pem", os.Getenv("MASTER_KEY_PREVIOUS_PEM_B64"))
	assert.Equal(t, "shared-old", os.Getenv("MASTER_KEY_PREVIOUS_ID"))
	assert.Equal(t, "hop-secret", os.Getenv("NEXTGEN_CELL_HOP_SECRET"))
	unset(t, hopKeyVar)
	assert.Equal(t, "postgres://cp-writer", os.Getenv("NEXTGEN_CELL_PLATFORM_PRIMARY_DSN"))
}

// TestHalfACellsMasterKeyIsRefused: an id or previous key without the key
// would otherwise pair the cell's id with the shared key.
func TestHalfACellsMasterKeyIsRefused(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"an id without the key":          {"CLOUD_US1_MASTER_KEY_ID": "us1"},
		"a previous key without the key": {"CLOUD_US1_MASTER_KEY_PREVIOUS_PEM_B64": "old", "CLOUD_US1_MASTER_KEY_PREVIOUS_ID": "old"},
		"the key without its id":         {"CLOUD_US1_MASTER_KEY_PEM_B64": "us1-pem"},
	} {
		t.Run(name, func(t *testing.T) {
			regionEnv(t)
			stampCell(t, "us1")
			t.Setenv("MASTER_KEY_PEM_B64", "shared-pem")
			t.Setenv("MASTER_KEY_ID", "shared")
			for k, v := range vars {
				t.Setenv(k, v)
			}
			assert.ErrorContains(t, applyCell(), "cell us1: CLOUD_US1_MASTER_KEY")
		})
	}
}

// TestACellTakesItsOwnHopKeyAndLoginToTheWriter: the hop key the secret
// derives for the cell, and the cell's own login to the control plane's
// writer.
func TestACellTakesItsOwnHopKeyAndLoginToTheWriter(t *testing.T) {
	regionEnv(t)
	stampCell(t, "us1")
	key := base64.StdEncoding.EncodeToString(cell.DeriveHopKey([]byte("hop-secret"), "us1"))
	t.Setenv("CLOUD_US1_HOP_KEY", key)
	t.Setenv("NEXTGEN_CELL_PLATFORM_PRIMARY_DSN", "postgres://cp-writer")
	t.Setenv("CLOUD_US1_PLATFORM_PRIMARY_DSN", "postgres://cp-writer-as-us1")

	require.NoError(t, applyCell())
	assert.Equal(t, key, os.Getenv(hopKeyVar))
	assert.Equal(t, "postgres://cp-writer-as-us1", os.Getenv("NEXTGEN_CELL_PLATFORM_PRIMARY_DSN"))
	cfg := cell.FromEnv()
	assert.Equal(t, cell.DeriveHopKey([]byte("hop-secret"), "us1"), cfg.HopKey)
	assert.Empty(t, cfg.Secret, "a region with its own environment holds no hop secret")

	// Beside the shared secret, the key must be the one it derives.
	t.Setenv("NEXTGEN_CELL_HOP_SECRET", "hop-secret")
	require.NoError(t, applyCell())
	t.Setenv("CLOUD_US1_HOP_KEY", base64.StdEncoding.EncodeToString(cell.DeriveHopKey([]byte("hop-secret"), "eu1")))
	assert.ErrorContains(t, applyCell(), "is not the key NEXTGEN_CELL_HOP_SECRET derives for cell us1")
	t.Setenv("CLOUD_US1_HOP_KEY", "not a key")
	assert.ErrorContains(t, applyCell(), "a hop key is base64")
}

// TestTheLeadKeepsThePlatformsKeyBesideItsCells: the lead's function holds
// the platform's master key and its cell's side by side. The control plane
// beside the cell is rendered with the shared key, the cell with its own.
func TestTheLeadKeepsThePlatformsKeyBesideItsCells(t *testing.T) {
	original := systemMemory
	runtimeLimit := debug.SetMemoryLimit(-1)
	t.Cleanup(func() {
		systemMemory = original
		debug.SetMemoryLimit(runtimeLimit)
	})
	systemMemory = func() (uint64, error) { return 2 << 30, nil }

	setLauncherEnv(t, t.TempDir())
	regionEnv(t)
	pem := base64.StdEncoding.EncodeToString([]byte(testPEM))
	t.Setenv("MASTER_KEY_PEM_B64", pem)
	t.Setenv("MASTER_KEY_ID", "platform-2026-12")
	t.Setenv("CLOUD_EU1_MASTER_KEY_PEM_B64", pem)
	t.Setenv("CLOUD_EU1_MASTER_KEY_ID", "eu1-2026-12")
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("CLOUD_DATABASE_URL", pooledURL)
	t.Setenv("CLOUD_EU1_DATABASE_URL", pooledURL)
	t.Setenv("PORT", "4100")
	stampCell(t, "eu1")

	start := os.Environ()
	b, err := prepareBeside(start)
	require.NoError(t, err)
	config, err := os.ReadFile(b.ConfigPath)
	require.NoError(t, err)
	assert.Contains(t, string(config), "platform-2026-12")
	assert.NotContains(t, string(config), "eu1-2026-12")

	require.NoError(t, settleCell())
	s, err := parseServing("production")
	require.NoError(t, err)
	assert.Equal(t, "eu1-2026-12", s.keyID)
}
