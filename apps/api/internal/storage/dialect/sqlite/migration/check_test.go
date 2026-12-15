package migration

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestCheckCurrent: a database short of the build's migrations fails the
// check, a migrated one passes, and so does one a newer build migrated
// further: the previous release serves on it while the next one rolls. The
// check creates nothing, not even goose's version table.
func TestCheckCurrent(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", FileURI(filepath.ToSlash(filepath.Join(t.TempDir(), "check.db"))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)

	require.ErrorIs(t, CheckCurrent(ctx, db), ErrBehind, "a database nothing migrated")
	var tables int
	require.NoError(t, db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE name = 'goose_db_version'").Scan(&tables))
	require.Zero(t, tables, "the check created goose's version table")

	p, err := newProvider(db)
	require.NoError(t, err)
	_, target, err := p.GetVersions(ctx)
	require.NoError(t, err)
	_, err = p.UpTo(ctx, target-1)
	require.NoError(t, err)
	require.ErrorIs(t, CheckCurrent(ctx, db), ErrBehind)

	require.NoError(t, Migrate(ctx, db))
	require.NoError(t, CheckCurrent(ctx, db))

	_, err = db.ExecContext(ctx, "INSERT INTO goose_db_version (version_id, is_applied) VALUES (?, true)", target+1)
	require.NoError(t, err)
	require.NoError(t, CheckCurrent(ctx, db), "a newer release's migration")

	_, err = db.ExecContext(ctx, "DELETE FROM goose_db_version WHERE version_id = ?", target-1)
	require.NoError(t, err)
	require.ErrorIs(t, CheckCurrent(ctx, db), ErrBehind, "a gap below the newest")
}
