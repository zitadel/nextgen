package migration

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A user agent, with the person's IP address, goes with its session however
// the session ends, and those left from before the migration go with it.
func TestSessionUserAgentsAreDeleted(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", FileURI(filepath.ToSlash(filepath.Join(t.TempDir(), "user_agents.db"))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	p, err := newProvider(db)
	require.NoError(t, err)
	_, err = p.UpTo(ctx, 74)
	require.NoError(t, err)

	exec := func(query string) {
		t.Helper()
		_, err := db.ExecContext(ctx, query)
		require.NoError(t, err)
	}
	exec(`INSERT INTO projects (id, name, created_at, updated_at) VALUES ('p', 'p', 1, 1)`)
	exec(`INSERT INTO json_schemas (project_id, url, kind, created_at, payload) VALUES ('p', 'https://example.com/schema.json', 'user-schema', 1, '{}')`)
	exec(`INSERT INTO users (project_id, id, schema_url, created_at, updated_at) VALUES ('p', 'u', 'https://example.com/schema.json', 1, 1)`)
	exec(`INSERT INTO user_agents (project_id, id, info, created_at, updated_at) VALUES ('p', 'orphan', '{}', 1, 1), ('p', 'signed-out', '{}', 1, 1), ('p', 'user-deleted', '{}', 1, 1), ('p', 'kept', '{}', 1, 1)`)
	exec(`INSERT INTO sessions (project_id, id, user_agent_id, user_id, time_to_live, created_at, updated_at) VALUES
		('p', 's1', 'signed-out', NULL, 1, 1, 1),
		('p', 's2', 'user-deleted', 'u', 1, 1, 1),
		('p', 's3', 'kept', NULL, 1, 1, 1)`)

	left := func() []string {
		t.Helper()
		rows, err := db.QueryContext(ctx, `SELECT id FROM user_agents ORDER BY id`)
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

	exec(`DELETE FROM sessions WHERE id = 's1'`)
	assert.Equal(t, []string{"kept", "user-deleted"}, left())
	exec(`DELETE FROM users WHERE id = 'u'`)
	assert.Equal(t, []string{"kept"}, left(), "the cascade from the user")
	exec(`DELETE FROM projects WHERE id = 'p'`)
	assert.Empty(t, left())
}
