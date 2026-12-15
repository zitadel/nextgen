//go:build postgres_integration

package migration

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestCheckCurrent: a database short of the build's migrations fails the
// check, a migrated one passes, and so does one a newer build migrated
// further: the previous release serves on it while the next one rolls. The
// check creates nothing, not even goose's version table.
func TestCheckCurrent(t *testing.T) {
	ctx := t.Context()
	db := roundTripDB(t)

	require.ErrorIs(t, CheckCurrent(ctx, db), ErrBehind, "a database nothing migrated")
	var schemas int
	require.NoError(t, db.QueryRowContext(ctx, "SELECT count(*) FROM pg_namespace WHERE nspname = $1", SchemaName).Scan(&schemas))
	require.Zero(t, schemas, "the check created the schema")

	require.NoError(t, createSchema(ctx, db, migrationSessionLocker{}))
	require.ErrorIs(t, CheckCurrent(ctx, db), ErrBehind, "a schema without goose's table")
	var table bool
	require.NoError(t, db.QueryRowContext(ctx, "SELECT to_regclass($1) IS NOT NULL", SchemaName+".goose_db_version").Scan(&table))
	require.False(t, table, "the check created goose's version table")

	p, err := newProvider(db)
	require.NoError(t, err)
	_, target, err := p.GetVersions(ctx)
	require.NoError(t, err)
	_, err = p.UpTo(ctx, target-1)
	require.NoError(t, err)
	require.ErrorIs(t, CheckCurrent(ctx, db), ErrBehind)

	require.NoError(t, Migrate(ctx, db))
	require.NoError(t, CheckCurrent(ctx, db))

	_, err = db.ExecContext(ctx, "INSERT INTO "+SchemaName+".goose_db_version (version_id, is_applied) VALUES ($1, true)", target+1)
	require.NoError(t, err)
	require.NoError(t, CheckCurrent(ctx, db), "a newer release's migration")

	_, err = db.ExecContext(ctx, "DELETE FROM "+SchemaName+".goose_db_version WHERE version_id = $1", target-1)
	require.NoError(t, err)
	require.ErrorIs(t, CheckCurrent(ctx, db), ErrBehind, "a gap below the newest")
}
