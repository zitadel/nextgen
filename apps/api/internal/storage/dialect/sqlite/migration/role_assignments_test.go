package migration

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The role assignment events and the scopes that exist when 000063 runs get
// the new names. An event the migration misses has a type the API cannot
// answer, and a scope it misses is access its holder loses.
func TestRoleAssignmentsRename(t *testing.T) {
	ctx := context.Background()
	dsn := FileURI(filepath.ToSlash(filepath.Join(t.TempDir(), "role_assignments.db")))
	db, err := sql.Open("sqlite", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)

	p, err := newProvider(db)
	require.NoError(t, err)
	_, err = p.UpTo(ctx, 62)
	require.NoError(t, err)

	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO projects (id, name, created_at, updated_at) VALUES ('p', 'p', 1, 1)`)
	exec(`INSERT INTO json_schemas (project_id, url, kind, created_at, payload) VALUES ('p', 'https://example.com/schema.json', 'user-schema', 1, '{}')`)
	exec(`INSERT INTO users (project_id, id, schema_url, created_at, updated_at) VALUES ('p', 'u1', 'https://example.com/schema.json', 1, 1)`)
	exec(`INSERT INTO idp_connections (project_id, id, slug, created_at) VALUES ('p', 'c1', 'partner-sso', 1)`)
	exec(`INSERT INTO events (project_id, id, event_type, category, occurred_at, created_at, payload) VALUES
		('p', 'e1', 'authz.granted', 'authz', 1, 1, '{"principal_type":"user","principal_id":"u1","relation":"admin"}'),
		('p', 'e2', 'authz.revoked', 'authz', 2, 2, '{"principal_type":"user","principal_id":"u1","relation":"admin"}'),
		('p', 'e3', 'invitation.created', 'invitation', 3, 3, '{"type":"project_member","project_member":{"relation":"viewer"},"journey_id":"j1"}'),
		('p', 'e4', 'invitation.created', 'invitation', 4, 4, '{"type":"team_member","team_member":{"team_id":"t1","role":"member"},"journey_id":"j2"}'),
		('p', 'e5', 'auth.token.issued', 'auth', 5, 5, '{"scope":"grant.read","relation":"kept"}')`)
	exec(`INSERT INTO tokens (project_id, token_id, token_type, scope, created_at) VALUES
		('p', 'tok1', 'project_token', '["grant.read","user.read","grant.create","grant.delete"]', 1),
		('p', 'tok2', 'project_token', '["user.read"]', 1)`)
	exec(`INSERT INTO consents (project_id, id, user_id, client_id, resource, scopes, declined_scopes, client_digest, session_id, created_at, updated_at, expires_at)
		VALUES ('p', 'con1', 'u1', 'client', 'https://example.com', '["openid","grant.create"]', '["grant.delete"]', 'digest', 's1', 1, 1, 2)`)
	exec(`INSERT INTO auth_requests (project_id, id, client_id, redirect_uri, state, scopes, code_challenge, issuer, deployment_id, release_id, binding_hash, created_at, expires_at)
		VALUES ('p', 'ar1', 'client', 'https://example.com/cb', 'state', '["openid","grant.read"]', 'challenge', 'https://example.com', 'd1', 'r1', 'hash', 1, 2)`)
	exec(`INSERT INTO delegations (project_id, id, type, user_id, client_id, grantor, idp_connection_id, resource, scopes, issuer, created_at, expires_at)
		VALUES ('p', 'del1', 'id_jag', 'u1', 'client', 'u1', 'c1', 'https://example.com', '["grant.delete","user.read"]', 'https://issuer.example.com', 1, 2)`)

	state := func() map[string]string {
		t.Helper()
		got := map[string]string{}
		for name, query := range map[string]string{
			"events":        `SELECT id, event_type || ' ' || payload FROM events ORDER BY id`,
			"tokens":        `SELECT token_id, scope FROM tokens ORDER BY token_id`,
			"consents":      `SELECT id, scopes || ' ' || declined_scopes FROM consents ORDER BY id`,
			"auth_requests": `SELECT id, scopes FROM auth_requests ORDER BY id`,
			"delegations":   `SELECT id, scopes FROM delegations ORDER BY id`,
		} {
			rows, err := db.QueryContext(ctx, query)
			require.NoError(t, err, name)
			for rows.Next() {
				var id, value string
				require.NoError(t, rows.Scan(&id, &value))
				got[id] = value
			}
			require.NoError(t, rows.Err())
			require.NoError(t, rows.Close())
		}
		return got
	}
	before := state()

	_, err = p.UpTo(ctx, 63)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		"e1":   `role_assignment.created {"principal_type":"user","principal_id":"u1","role":"admin"}`,
		"e2":   `role_assignment.deleted {"principal_type":"user","principal_id":"u1","role":"admin"}`,
		"e3":   `invitation.created {"type":"project_member","project_member":{"role":"viewer"},"journey_id":"j1"}`,
		"e4":   `invitation.created {"type":"team_member","team_member":{"team_id":"t1","role":"member"},"journey_id":"j2"}`,
		"e5":   `auth.token.issued {"scope":"grant.read","relation":"kept"}`,
		"tok1": `["role_assignment.read","user.read","role_assignment.create","role_assignment.delete"]`,
		"tok2": `["user.read"]`,
		"con1": `["openid","role_assignment.create"] ["role_assignment.delete"]`,
		"ar1":  `["openid","role_assignment.read"]`,
		"del1": `["role_assignment.delete","user.read"]`,
	}, state())

	_, err = p.DownTo(ctx, 62)
	require.NoError(t, err)
	assert.Equal(t, before, state())
}
