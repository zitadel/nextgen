package migration_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/dialect/sqlite"
	"github.com/zitadel/nextgen/internal/storage/dialect/sqlite/migration"
	"github.com/zitadel/nextgen/internal/storage/migrationtest"
)

// See the postgres peer.
func TestCarriedUsersMigrate(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "carried.db")
	db, err := sql.Open("sqlite", migration.FileURI(filepath.ToSlash(path)))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)

	p, err := migration.NewProvider(db)
	require.NoError(t, err)
	_, err = p.UpTo(ctx, 69)
	require.NoError(t, err)

	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO projects (id, name, created_at, updated_at) VALUES (?, 'p', 1, 1)`, migrationtest.CarriedProjectID)
	for i, schema := range migrationtest.CarriedSchemas() {
		exec(`INSERT INTO json_schemas (project_id, url, object_type, kind, created_at, payload) VALUES (?, ?, ?, 'user-schema', ?, ?)`,
			migrationtest.CarriedProjectID, schema.ID, schema.ObjectType, i+1, schema.Document)
	}
	for userID, schemaID := range migrationtest.CarriedUsers() {
		exec(`INSERT INTO users (project_id, id, schema_url, created_at, updated_at) VALUES (?, ?, ?, 1, 1)`,
			migrationtest.CarriedProjectID, userID, schemaID)
		exec(`INSERT INTO user_attributes (project_id, user_id, key, value) VALUES (?, ?, 'email', '"before@example.com"')`,
			migrationtest.CarriedProjectID, userID)
	}
	_, err = p.Up(ctx)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	pool, err := sqlite.Config{Path: path}.Connect(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close(context.Background()) })
	migrationtest.CarriedUsersMigrate(t, pool.(service.Pool))
}
