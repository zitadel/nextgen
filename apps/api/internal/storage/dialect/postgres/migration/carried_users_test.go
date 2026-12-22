//go:build postgres_integration

package migration_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/dialect/postgres"
	"github.com/zitadel/nextgen/internal/storage/dialect/postgres/migration"
	"github.com/zitadel/nextgen/internal/storage/migrationtest"
)

// Users stored before 000083 stay on the revision they name, and move between
// the revisions of their schema, carried or published later.
func TestCarriedUsersMigrate(t *testing.T) {
	ctx := t.Context()
	db, p := migration.NewThrowawayDB(t)
	_, err := p.UpTo(ctx, 82)
	require.NoError(t, err)

	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO zitadel_nextgen.projects (id, name) VALUES ($1, 'p')`, migrationtest.CarriedProjectID)
	createdAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, schema := range migrationtest.CarriedSchemas() {
		exec(`INSERT INTO zitadel_nextgen.json_schemas (project_id, url, object_type, kind, created_at, payload) VALUES ($1, $2, $3, 'user-schema', $4, $5)`,
			migrationtest.CarriedProjectID, schema.ID, schema.ObjectType, createdAt.Add(time.Duration(i)*time.Hour), schema.Document)
	}
	for userID, schemaID := range migrationtest.CarriedUsers() {
		exec(`INSERT INTO zitadel_nextgen.users (project_id, id, schema_url) VALUES ($1, $2, $3)`,
			migrationtest.CarriedProjectID, userID, schemaID)
		exec(`INSERT INTO zitadel_nextgen.user_attributes (project_id, user_id, key, value) VALUES ($1, $2, 'email', '"before@example.com"')`,
			migrationtest.CarriedProjectID, userID)
	}
	_, err = p.Up(ctx)
	require.NoError(t, err)

	config, err := pgxpool.ParseConfig("")
	require.NoError(t, err)
	conn, err := db.Conn(ctx)
	require.NoError(t, err)
	require.NoError(t, conn.Raw(func(driverConn any) error {
		config.ConnConfig = driverConn.(*stdlib.Conn).Conn().Config()
		return nil
	}))
	require.NoError(t, conn.Close())
	pool, err := postgres.Config{Config: config}.Connect(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close(context.Background()) })
	migrationtest.CarriedUsersMigrate(t, pool.(service.Pool))

	stmts := pool.(service.Pool).Statements()
	require.Error(t, stmts.DeleteJSONSchemaRevision(ctx, migrationtest.CarriedProjectID, "sch_carried_human_2"),
		"a revision a user is on cannot be deleted")
	_, err = stmts.GetJSONSchemaRevision(ctx, migrationtest.CarriedProjectID, "sch_carried_human_2")
	require.NoError(t, err)
	require.NoError(t, stmts.DeleteJSONSchemaRevision(ctx, migrationtest.CarriedProjectID, "sch_carried_human_3"),
		"a revision no user is on can")
}
