package migration

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The policies and the release pointers that exist when 000058 runs get the
// policy names. A handle the migration misses would pin no policy, so the
// release would enforce none.
func TestPoliciesNameRewrite(t *testing.T) {
	ctx := context.Background()
	dsn := FileURI(filepath.ToSlash(filepath.Join(t.TempDir(), "policies.db")))
	db, err := sql.Open("sqlite", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)

	p, err := newProvider(db)
	require.NoError(t, err)
	_, err = p.UpTo(ctx, 57)
	require.NoError(t, err)

	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO projects (id, name, created_at, updated_at) VALUES ('p', 'p', 1, 1)`)
	exec(`INSERT INTO policies (project_id, id, operation, created_at)
		VALUES ('p', 'pol1', 'auth.factor.password.set', 1), ('p', 'pol2', 'user.create', 1), ('p', 'pol3', 'auth.client.admit', 1)`)
	exec(`INSERT INTO releases (project_id, id, content_hash, pointers, metadata, created_at) VALUES ('p', 'rel1', ?, ?, '{}', 1)`,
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
		rows, err := db.QueryContext(ctx, `SELECT `+column+` FROM policies ORDER BY id`)
		require.NoError(t, err)
		defer rows.Close()
		for rows.Next() {
			var name string
			require.NoError(t, rows.Scan(&name))
			names = append(names, name)
		}
		require.NoError(t, rows.Err())
		var raw string
		require.NoError(t, db.QueryRowContext(ctx, `SELECT pointers FROM releases WHERE id = 'rel1'`).Scan(&raw))
		require.NoError(t, json.Unmarshal([]byte(raw), &pointers))
		return names, pointers
	}

	_, err = p.UpTo(ctx, 58)
	require.NoError(t, err)
	names, pointers := state("name")
	assert.Equal(t, []string{"password", "sign_up", "client_admission"}, names)
	assert.Equal(t, []pointer{
		{"policy", "sign_up", "r1"},
		{"flow_definition", "user.create", "r2"},
		{"policy", "password", "r3"},
		{"policy", "client_admission", "r4"},
	}, pointers)

	_, err = p.DownTo(ctx, 57)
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
