//go:build postgres_integration

package migration

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The policies and the release pointers that exist when 000071 runs get the
// policy names. A handle the migration misses would pin no policy, so the
// release would enforce none.
func TestPoliciesNameRewrite(t *testing.T) {
	ctx := t.Context()
	db := roundTripDB(t)

	require.NoError(t, createSchema(ctx, db, migrationSessionLocker{}))
	p, err := newProvider(db)
	require.NoError(t, err)
	_, err = p.UpTo(ctx, 70)
	require.NoError(t, err)

	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO zitadel_nextgen.projects (id, name) VALUES ('p', 'p')`)
	exec(`INSERT INTO zitadel_nextgen.policies (project_id, id, operation)
		VALUES ('p', 'pol1', 'auth.factor.password.set'), ('p', 'pol2', 'user.create'), ('p', 'pol3', 'auth.client.admit')`)
	exec(`INSERT INTO zitadel_nextgen.releases (project_id, id, content_hash, pointers, metadata) VALUES ('p', 'rel1', $1, $2::jsonb, '{}')`,
		strings.Repeat("a", 64),
		`[{"kind":"policy","handle":"user.create","revision_id":"r1"},`+
			`{"kind":"flow_definition","handle":"user.create","revision_id":"r2"},`+
			`{"kind":"policy","handle":"auth.factor.password.set","revision_id":"r3"},`+
			`{"kind":"policy","handle":"auth.client.admit","revision_id":"r4"}]`)

	type pointer struct {
		Kind       string `json:"kind"`
		Handle     string `json:"handle"`
		RevisionID string `json:"revision_id"`
	}
	state := func(column string) (names []string, pointers []pointer) {
		t.Helper()
		rows, err := db.QueryContext(ctx, `SELECT `+column+` FROM zitadel_nextgen.policies ORDER BY id`)
		require.NoError(t, err)
		defer rows.Close()
		for rows.Next() {
			var name string
			require.NoError(t, rows.Scan(&name))
			names = append(names, name)
		}
		require.NoError(t, rows.Err())
		var raw string
		require.NoError(t, db.QueryRowContext(ctx, `SELECT pointers::text FROM zitadel_nextgen.releases WHERE id = 'rel1'`).Scan(&raw))
		require.NoError(t, json.Unmarshal([]byte(raw), &pointers))
		return names, pointers
	}

	_, err = p.UpTo(ctx, 71)
	require.NoError(t, err)
	names, pointers := state("name")
	assert.Equal(t, []string{"password", "sign_up", "client_admission"}, names)
	assert.Equal(t, []pointer{
		{"policy", "sign_up", "r1"},
		{"flow_definition", "user.create", "r2"},
		{"policy", "password", "r3"},
		{"policy", "client_admission", "r4"},
	}, pointers)

	_, err = p.DownTo(ctx, 70)
	require.NoError(t, err)
	names, pointers = state("operation")
	assert.Equal(t, []string{"auth.factor.password.set", "user.create", "auth.client.admit"}, names)
	assert.Equal(t, []pointer{
		{"policy", "user.create", "r1"},
		{"flow_definition", "user.create", "r2"},
		{"policy", "auth.factor.password.set", "r3"},
		{"policy", "auth.client.admit", "r4"},
	}, pointers)
}
