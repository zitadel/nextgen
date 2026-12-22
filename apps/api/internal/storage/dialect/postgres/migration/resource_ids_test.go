//go:build postgres_integration

package migration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Rows stored before 000083 become the revisions, under the id of the oldest
// row of their handle; a schema without an object type is its own resource,
// branding revisions of one instant are moved apart without meeting the next,
// and search answers with the resource. The way down keeps every revision.
func TestResourceIDsBackfill(t *testing.T) {
	ctx := t.Context()
	db := roundTripDB(t)

	require.NoError(t, createSchema(ctx, db, migrationSessionLocker{}))
	p, err := newProvider(db)
	require.NoError(t, err)
	_, err = p.UpTo(ctx, 82)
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
	flowRow := `INSERT INTO zitadel_nextgen.flow_definitions (project_id, id, name, schema_version, purposes, definition, created_at)
		VALUES ('p', $1, $2, '1.0.0', ARRAY['login']::zitadel_nextgen.flow_definition_purposes[], '{}', $3)`
	exec(`INSERT INTO zitadel_nextgen.projects (id, name) VALUES ('p', 'p')`)
	exec(flowRow, "f_old", "sign-in", "2026-01-01")
	exec(flowRow, "f_new", "sign-in", "2026-01-02")
	exec(flowRow, "f_other", "register", "2026-01-01")
	exec(`INSERT INTO zitadel_nextgen.json_schemas (project_id, url, object_type, kind, created_at, payload)
		VALUES ('p', 's_old', 'human', 'user-schema', '2026-01-01', '{"title":"Human"}'),
		       ('p', 's_new', 'human', 'user-schema', '2026-01-02', '{"title":"Human"}'),
		       ('p', 's_ref', NULL, 'unknown', '2026-01-02', '{}')`)
	exec(`INSERT INTO zitadel_nextgen.users (project_id, id, schema_url) VALUES ('p', 'u', 's_new')`)
	exec(`INSERT INTO zitadel_nextgen.branding (project_id, id, definition, created_at)
		VALUES ('p', 'b_1', '{}', '2026-01-01Z'), ('p', 'b_2', '{}', '2026-01-01Z'),
		       ('p', 'b_3', '{}', '2026-01-01 00:00:00.000001Z'), ('p', 'b_5', '{}', '2026-01-02Z')`)
	exec(`INSERT INTO zitadel_nextgen.search_entries (project_id, resource_kind, search_text, resource_key, resource_id, name_start, title)
		VALUES ('p', 'flow_definition', 'sign-in', 'sign-in', 'f_new', true, 'sign-in'),
		       ('p', 'schema', 'human', 'human', 's_new', true, 'Human')`)
	// The oldest revisions of these handles predate the index.
	exec(`INSERT INTO zitadel_nextgen.resource_scope_index (resource_id, resource_kind, project_id)
		VALUES ('f_new', 'flow_definition', 'p'), ('s_new', 'schema', 'p'), ('b_5', 'branding', 'p')`)

	_, err = p.UpTo(ctx, 83)
	require.NoError(t, err)

	assert.ElementsMatch(t, []string{"f_old|sign-in", "f_other|register"},
		pairs(`SELECT id || '|' || name FROM zitadel_nextgen.flow_definitions`))
	assert.ElementsMatch(t, []string{"s_old|human", "s_ref|"},
		pairs(`SELECT id || '|' || COALESCE(object_type, '') FROM zitadel_nextgen.json_schemas`))
	assert.Equal(t, []string{"b_1"}, pairs(`SELECT id FROM zitadel_nextgen.branding`))
	assert.ElementsMatch(t, []string{"f_old|f_old", "f_new|f_old", "f_other|f_other"},
		pairs(`SELECT id || '|' || flow_definition_id FROM zitadel_nextgen.flow_definition_revisions WHERE project_id = 'p'`))
	assert.ElementsMatch(t, []string{"s_old|s_old", "s_new|s_old", "s_ref|s_ref"},
		pairs(`SELECT id || '|' || schema_id FROM zitadel_nextgen.json_schema_revisions WHERE project_id = 'p'`))
	assert.Equal(t, []string{"b_1|b_1", "b_2|b_1", "b_3|b_1", "b_5|b_1"},
		pairs(`SELECT id || '|' || branding_id FROM zitadel_nextgen.branding_revisions WHERE project_id = 'p' ORDER BY created_at`))
	assert.Equal(t, []string{
		"b_1|2026-01-01 00:00:00", "b_2|2026-01-01 00:00:00.000001",
		"b_3|2026-01-01 00:00:00.000002", "b_5|2026-01-02 00:00:00",
	},
		pairs(`SELECT id || '|' || (created_at AT TIME ZONE 'UTC')::text FROM zitadel_nextgen.branding_revisions WHERE project_id = 'p' ORDER BY created_at`))
	assert.ElementsMatch(t, []string{"flow_definition|f_old", "schema|s_old"},
		pairs(`SELECT resource_kind || '|' || resource_id FROM zitadel_nextgen.search_entries WHERE project_id = 'p'`))

	// The user stays on the revision, and the foreign key still covers it.
	assert.Equal(t, []string{"u|s_new|s_old"},
		pairs(`SELECT u.id || '|' || r.id || '|' || r.schema_id FROM zitadel_nextgen.users u
			JOIN zitadel_nextgen.json_schema_revisions r ON r.project_id = u.project_id AND r.id = u.schema_url`))
	_, err = db.ExecContext(ctx, `DELETE FROM zitadel_nextgen.json_schema_revisions WHERE id = 's_new'`)
	require.Error(t, err)

	assert.ElementsMatch(t, []string{
		"flow_definition|f_old", "flow_definition|f_other", "schema|s_old", "schema|s_ref", "branding|b_1",
	},
		pairs(`SELECT resource_kind || '|' || resource_id FROM zitadel_nextgen.resource_scope_index WHERE resource_kind IN ('flow_definition', 'schema', 'branding')`))

	// Published after the way up: a resource whose id is no revision's.
	exec(`INSERT INTO zitadel_nextgen.json_schemas (project_id, id) VALUES ('p', 's_late')`)
	exec(`INSERT INTO zitadel_nextgen.json_schema_revisions (project_id, id, schema_id, kind, payload, created_at)
		VALUES ('p', 's_late_1', 's_late', 'user-schema', '{"title":"Late"}', '2026-01-03')`)
	exec(`INSERT INTO zitadel_nextgen.search_entries (project_id, resource_kind, search_text, resource_key, resource_id, name_start, title)
		VALUES ('p', 'schema', 'late', 's_late', 's_late', true, 'Late')`)
	exec(`INSERT INTO zitadel_nextgen.resource_scope_index (resource_id, resource_kind, project_id) VALUES ('s_late', 'schema', 'p')`)

	_, err = p.DownTo(ctx, 82)
	require.NoError(t, err)
	// The alias keeps these texts apart from the ones above, whose cached
	// plans the rename outdated.
	assert.ElementsMatch(t, []string{"f_old|sign-in", "f_new|sign-in", "f_other|register"},
		pairs(`SELECT id || '|' || name AS carried FROM zitadel_nextgen.flow_definitions`))
	assert.ElementsMatch(t, []string{"s_old|human", "s_new|human", "s_ref|", "s_late_1|"},
		pairs(`SELECT url || '|' || COALESCE(object_type, '') FROM zitadel_nextgen.json_schemas`))
	assert.Len(t, pairs(`SELECT id AS carried FROM zitadel_nextgen.branding`), 4)
	assert.ElementsMatch(t, []string{"flow_definition|sign-in|f_new", "schema|human|s_new", "schema|s_late_1|s_late_1"},
		pairs(`SELECT resource_kind || '|' || resource_key || '|' || resource_id FROM zitadel_nextgen.search_entries WHERE project_id = 'p'`))
	assert.ElementsMatch(t, []string{
		"flow_definition|f_old", "flow_definition|f_new", "flow_definition|f_other",
		"schema|s_old", "schema|s_new", "schema|s_ref", "schema|s_late_1",
		"branding|b_1", "branding|b_2", "branding|b_3", "branding|b_5",
	},
		pairs(`SELECT resource_kind || '|' || resource_id AS carried FROM zitadel_nextgen.resource_scope_index WHERE resource_kind IN ('flow_definition', 'schema', 'branding')`))
}
