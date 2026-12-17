//go:build postgres_integration

package migration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The role assignment events and the scopes that exist when 000076 runs get
// the new names. An event the migration misses has a type the API cannot
// answer, and a scope it misses is access its holder loses.
func TestRoleAssignmentsRename(t *testing.T) {
	ctx := t.Context()
	db := roundTripDB(t)

	require.NoError(t, createSchema(ctx, db, migrationSessionLocker{}))
	p, err := newProvider(db)
	require.NoError(t, err)
	_, err = p.UpTo(ctx, 75)
	require.NoError(t, err)

	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO zitadel_nextgen.projects (id, name) VALUES ('p', 'p')`)
	exec(`INSERT INTO zitadel_nextgen.json_schemas (project_id, url, kind, payload) VALUES ('p', 'https://example.com/schema.json', 'user-schema', '{}'::json)`)
	exec(`INSERT INTO zitadel_nextgen.users (project_id, id, schema_url) VALUES ('p', 'u1', 'https://example.com/schema.json')`)
	exec(`INSERT INTO zitadel_nextgen.idp_connections (project_id, id, slug) VALUES ('p', 'c1', 'partner-sso')`)
	exec(`INSERT INTO zitadel_nextgen.events (project_id, id, event_type, category, occurred_at, payload) VALUES
		('p', 'e1', 'authz.granted', 'authz', now(), '{"principal_type":"user","principal_id":"u1","relation":"admin"}'),
		('p', 'e2', 'authz.revoked', 'authz', now(), '{"principal_type":"user","principal_id":"u1","relation":"admin"}'),
		('p', 'e3', 'invitation.created', 'invitation', now(), '{"type":"project_member","project_member":{"relation":"viewer"},"journey_id":"j1"}'),
		('p', 'e4', 'invitation.created', 'invitation', now(), '{"type":"team_member","team_member":{"team_id":"t1","role":"member"},"journey_id":"j2"}'),
		('p', 'e5', 'auth.token.issued', 'auth', now(), '{"scope":"grant.read","relation":"kept"}')`)
	exec(`INSERT INTO zitadel_nextgen.tokens (project_id, token_id, token_type, scope) VALUES
		('p', 'tok1', 'project_token', ARRAY['grant.read','user.read','grant.create','grant.delete']),
		('p', 'tok2', 'project_token', ARRAY['user.read'])`)
	exec(`INSERT INTO zitadel_nextgen.consents (project_id, id, user_id, client_id, resource, scopes, declined_scopes, client_digest, session_id, expires_at)
		VALUES ('p', 'con1', 'u1', 'client', 'https://example.com', ARRAY['openid','grant.create'], ARRAY['grant.delete'], 'digest', 's1', now() + interval '1 hour')`)
	exec(`INSERT INTO zitadel_nextgen.auth_requests (project_id, id, client_id, redirect_uri, state, scopes, code_challenge, issuer, deployment_id, release_id, binding_hash, expires_at)
		VALUES ('p', 'ar1', 'client', 'https://example.com/cb', 'state', ARRAY['openid','grant.read'], 'challenge', 'https://example.com', 'd1', 'r1', 'hash', now() + interval '1 hour')`)
	exec(`INSERT INTO zitadel_nextgen.delegations (project_id, id, type, user_id, client_id, grantor, idp_connection_id, resource, scopes, issuer, expires_at)
		VALUES ('p', 'del1', 'id_jag', 'u1', 'client', 'u1', 'c1', 'https://example.com', ARRAY['grant.delete','user.read'], 'https://issuer.example.com', now() + interval '1 hour')`)

	// jsonb keeps no key order, so a payload is read as the keys the
	// migration moves a value between.
	state := func() map[string]string {
		t.Helper()
		got := map[string]string{}
		for name, query := range map[string]string{
			"events": `SELECT id, concat_ws(' ', event_type,
					'relation=' || (payload ->> 'relation'), 'role=' || (payload ->> 'role'),
					'member.relation=' || (payload -> 'project_member' ->> 'relation'),
					'member.role=' || (payload -> 'project_member' ->> 'role'),
					'team.role=' || (payload -> 'team_member' ->> 'role'))
				FROM zitadel_nextgen.events ORDER BY id`,
			"tokens":        `SELECT token_id, array_to_string(scope, ' ') FROM zitadel_nextgen.tokens ORDER BY token_id`,
			"consents":      `SELECT id, array_to_string(scopes, ' ') || ' | ' || array_to_string(declined_scopes, ' ') FROM zitadel_nextgen.consents ORDER BY id`,
			"auth_requests": `SELECT id, array_to_string(scopes, ' ') FROM zitadel_nextgen.auth_requests ORDER BY id`,
			"delegations":   `SELECT id, array_to_string(scopes, ' ') FROM zitadel_nextgen.delegations ORDER BY id`,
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
	assert.Equal(t, "authz.granted relation=admin", before["e1"])
	assert.Equal(t, "invitation.created member.relation=viewer", before["e3"])

	_, err = p.UpTo(ctx, 76)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		"e1":   "role_assignment.created role=admin",
		"e2":   "role_assignment.deleted role=admin",
		"e3":   "invitation.created member.role=viewer",
		"e4":   "invitation.created team.role=member",
		"e5":   "auth.token.issued relation=kept",
		"tok1": "role_assignment.read user.read role_assignment.create role_assignment.delete",
		"tok2": "user.read",
		"con1": "openid role_assignment.create | role_assignment.delete",
		"ar1":  "openid role_assignment.read",
		"del1": "role_assignment.delete user.read",
	}, state())

	_, err = p.DownTo(ctx, 75)
	require.NoError(t, err)
	assert.Equal(t, before, state())
}
