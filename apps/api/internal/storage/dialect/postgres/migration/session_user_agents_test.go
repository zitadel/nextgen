//go:build postgres_integration

package migration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A user agent, with the person's IP address, goes with its session however
// the session ends, and those left from before the migration go with it.
func TestSessionUserAgentsAreDeleted(t *testing.T) {
	ctx := t.Context()
	db := roundTripDB(t)
	require.NoError(t, createSchema(ctx, db, migrationSessionLocker{}))
	p, err := newProvider(db)
	require.NoError(t, err)
	_, err = p.UpTo(ctx, 86)
	require.NoError(t, err)

	exec := func(query string) {
		t.Helper()
		_, err := db.ExecContext(ctx, query)
		require.NoError(t, err)
	}
	exec(`INSERT INTO zitadel_nextgen.projects (id, name) VALUES ('p', 'p')`)
	exec(`INSERT INTO zitadel_nextgen.json_schemas (project_id, url, kind, payload) VALUES ('p', 'https://example.com/schema.json', 'user-schema', '{}'::json)`)
	exec(`INSERT INTO zitadel_nextgen.users (project_id, id, schema_url) VALUES ('p', 'u', 'https://example.com/schema.json')`)
	exec(`INSERT INTO zitadel_nextgen.user_agents (project_id, id, info) VALUES ('p', 'orphan', '{}'), ('p', 'signed-out', '{}'), ('p', 'user-deleted', '{}'), ('p', 'kept', '{}')`)
	exec(`INSERT INTO zitadel_nextgen.sessions (project_id, id, user_agent_id, user_id, time_to_live) VALUES
		('p', 's1', 'signed-out', NULL, interval '1 hour'),
		('p', 's2', 'user-deleted', 'u', interval '1 hour'),
		('p', 's3', 'kept', NULL, interval '1 hour')`)

	left := func() []string {
		t.Helper()
		rows, err := db.QueryContext(ctx, `SELECT id FROM zitadel_nextgen.user_agents ORDER BY id`)
		require.NoError(t, err)
		defer func() { _ = rows.Close() }()
		var ids []string
		for rows.Next() {
			var id string
			require.NoError(t, rows.Scan(&id))
			ids = append(ids, id)
		}
		require.NoError(t, rows.Err())
		return ids
	}

	// To the newest: a later migration that rebuilds sessions must keep the
	// trigger.
	_, err = p.Up(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"kept", "signed-out", "user-deleted"}, left(), "the migration deletes the orphan")

	exec(`DELETE FROM zitadel_nextgen.sessions WHERE id = 's1'`)
	assert.Equal(t, []string{"kept", "user-deleted"}, left())
	exec(`DELETE FROM zitadel_nextgen.users WHERE id = 'u'`)
	assert.Equal(t, []string{"kept"}, left(), "the cascade from the user")
	exec(`DELETE FROM zitadel_nextgen.projects WHERE id = 'p'`)
	assert.Empty(t, left())
}
