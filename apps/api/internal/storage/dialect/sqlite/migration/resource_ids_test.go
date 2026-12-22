package migration

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// See the postgres peer.
func TestResourceIDsBackfill(t *testing.T) {
	ctx := context.Background()
	dsn := FileURI(filepath.ToSlash(filepath.Join(t.TempDir(), "backfill.db")))
	db, err := sql.Open("sqlite", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)

	p, err := newProvider(db)
	require.NoError(t, err)
	_, err = p.UpTo(ctx, 69)
	require.NoError(t, err)

	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	pairs := func(query string) []string {
		t.Helper()
		rows, err := db.QueryContext(ctx, query)
		require.NoError(t, err)
		defer rows.Close()
		var got []string
		for rows.Next() {
			var pair string
			require.NoError(t, rows.Scan(&pair))
			got = append(got, pair)
		}
		require.NoError(t, rows.Err())
		return got
	}
	exec(`INSERT INTO projects (id, name, created_at, updated_at) VALUES ('p', 'p', 1, 1)`)
	exec(`INSERT INTO flow_definitions (project_id, id, name, schema_version, purposes, definition, created_at, updated_at)
		VALUES ('p', 'f_old', 'sign-in', '1.0.0', '["login"]', '{}', 1, 1),
		       ('p', 'f_new', 'sign-in', '1.0.0', '["login"]', '{}', 2, 2),
		       ('p', 'f_other', 'register', '1.0.0', '["register"]', '{}', 1, 1)`)
	exec(`INSERT INTO json_schemas (project_id, url, object_type, kind, created_at, payload)
		VALUES ('p', 's_old', 'human', 'user-schema', 1, '{"title":"Human"}'),
		       ('p', 's_new', 'human', 'user-schema', 2, '{"title":"Human"}'),
		       ('p', 's_ref', NULL, 'unknown', 2, '{}')`)
	exec(`INSERT INTO branding (project_id, id, definition, created_at)
		VALUES ('p', 'b_1', '{}', 10), ('p', 'b_2', '{}', 10), ('p', 'b_3', '{}', 11), ('p', 'b_5', '{}', 20)`)
	exec(`INSERT INTO search_entries (project_id, resource_kind, search_text, resource_key, resource_id, name_start, title)
		VALUES ('p', 'flow_definition', 'sign-in', 'sign-in', 'f_new', 1, 'sign-in'),
		       ('p', 'schema', 'human', 'human', 's_new', 1, 'Human')`)

	_, err = p.UpTo(ctx, 70)
	require.NoError(t, err)

	assert.ElementsMatch(t, []string{"f_old|sign-in", "f_other|register"},
		pairs(`SELECT id || '|' || name FROM flow_definitions`))
	assert.ElementsMatch(t, []string{"s_old|human", "s_ref|"},
		pairs(`SELECT id || '|' || COALESCE(object_type, '') FROM json_schemas`))
	assert.Equal(t, []string{"b_1"}, pairs(`SELECT id FROM branding`))
	assert.ElementsMatch(t, []string{"f_old|f_old", "f_new|f_old", "f_other|f_other"},
		pairs(`SELECT id || '|' || flow_definition_id FROM flow_definition_revisions WHERE project_id = 'p'`))
	assert.ElementsMatch(t, []string{"s_old|s_old", "s_new|s_old", "s_ref|s_ref"},
		pairs(`SELECT id || '|' || schema_id FROM json_schema_revisions WHERE project_id = 'p'`))
	assert.Equal(t, []string{"b_1|b_1|10", "b_2|b_1|11", "b_3|b_1|12", "b_5|b_1|20"},
		pairs(`SELECT id || '|' || branding_id || '|' || created_at FROM branding_revisions WHERE project_id = 'p' ORDER BY created_at`))
	assert.ElementsMatch(t, []string{"flow_definition|f_old", "schema|s_old"},
		pairs(`SELECT resource_kind || '|' || resource_id FROM search_entries WHERE project_id = 'p'`))

	_, err = p.DownTo(ctx, 69)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"f_old|sign-in", "f_new|sign-in", "f_other|register"},
		pairs(`SELECT id || '|' || name FROM flow_definitions`))
	assert.ElementsMatch(t, []string{"s_old|human", "s_new|human", "s_ref|"},
		pairs(`SELECT url || '|' || COALESCE(object_type, '') FROM json_schemas`))
	assert.Len(t, pairs(`SELECT id FROM branding`), 4)
}
