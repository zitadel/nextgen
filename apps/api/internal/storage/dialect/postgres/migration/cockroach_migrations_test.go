package migration

import (
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every Postgres migration after the baseline says what it does on
// CockroachDB, and every CockroachDB migration keeps to the rules.
func TestCockroachMigrationsAreDecided(t *testing.T) {
	migrations, err := cockroachMigrations()
	require.NoError(t, err)

	crdb, err := fs.Sub(cockroachFiles, "cockroach/sql")
	require.NoError(t, err)
	entries, err := fs.ReadDir(crdb, ".")
	require.NoError(t, err)
	for _, e := range entries {
		if migrationVersionRE.MatchString(e.Name()) {
			body, err := fs.ReadFile(crdb, e.Name())
			require.NoError(t, err)
			assert.Empty(t, lintCockroachMigration(e.Name(), string(body)))
		}
	}

	// The baseline's versions are all in the history.
	names, err := fs.Glob(migrations, "*.sql")
	require.NoError(t, err)
	assert.NotEmpty(t, names)
}

func TestLintCockroachMigration(t *testing.T) {
	ok := "-- +goose NO TRANSACTION\n-- +goose Up\nCREATE TABLE IF NOT EXISTS zitadel_nextgen.t (\n    id text PRIMARY KEY\n) LOCALITY GLOBAL;\n-- +goose Down\nDROP TABLE IF EXISTS zitadel_nextgen.t;\n"
	assert.Empty(t, lintCockroachMigration("ok.sql", ok))

	assert.Len(t, lintCockroachMigration("tx.sql", "-- +goose Up\nCREATE INDEX IF NOT EXISTS i ON zitadel_nextgen.t (a);\n"), 1)
	assert.Len(t, lintCockroachMigration("two.sql", "-- +goose NO TRANSACTION\n-- +goose Up\nALTER TABLE zitadel_nextgen.t ADD COLUMN IF NOT EXISTS a text;\nALTER TABLE zitadel_nextgen.t ADD COLUMN IF NOT EXISTS b text;\n"), 1)
	assert.Len(t, lintCockroachMigration("loc.sql", "-- +goose NO TRANSACTION\n-- +goose Up\nALTER TABLE zitadel_nextgen.t SET LOCALITY GLOBAL;\n"), 1)
	assert.Empty(t, lintCockroachMigration("loc.sql", "-- +goose NO TRANSACTION\n-- crdb: rewrite-ok: empty table, nothing reads it yet\n-- +goose Up\nALTER TABLE zitadel_nextgen.t SET LOCALITY GLOBAL;\n"))
	assert.Len(t, lintCockroachMigration("noloc.sql", "-- +goose NO TRANSACTION\n-- +goose Up\nCREATE TABLE IF NOT EXISTS zitadel_nextgen.t (\n    id text PRIMARY KEY\n);\n"), 1)
}
