//go:build postgres_integration

package migration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 000077 gives teams roles (ADR 099). Whoever membership or a stand-in row
// made a team's manager before must hold team.admin after it, or a team that
// holds a project is left without an admin.
func TestTeamRolesMigration(t *testing.T) {
	ctx := t.Context()
	db := roundTripDB(t)

	require.NoError(t, createSchema(ctx, db, migrationSessionLocker{}))
	p, err := newProvider(db)
	require.NoError(t, err)
	_, err = p.UpTo(ctx, 76)
	require.NoError(t, err)

	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO zitadel_nextgen.projects (id, name) VALUES ('plat', 'plat'), ('cust', 'cust'), ('proj_platform', 'Platform')`)
	exec(`INSERT INTO zitadel_nextgen.json_schemas (project_id, url, kind, payload) VALUES
		('plat', 'https://example.com/schema.json', 'user-schema', '{}'::json),
		('proj_platform', 'https://example.com/schema.json', 'user-schema', '{}'::json)`)
	// A team the bootstrap made in the platform project: its admin is only a
	// member, with no stand-in row, and must still end up its team admin.
	exec(`INSERT INTO zitadel_nextgen.users (project_id, id, schema_url) VALUES ('proj_platform', 'bootadmin', 'https://example.com/schema.json')`)
	exec(`INSERT INTO zitadel_nextgen.teams (project_id, id, name) VALUES ('proj_platform', 'boot', 'Local')`)
	exec(`INSERT INTO zitadel_nextgen.team_memberships (project_id, team_id, user_id, status) VALUES ('proj_platform', 'boot', 'bootadmin', 'active')`)
	for _, u := range []string{"owner", "colleague", "gone", "solo", "creator", "op", "leaver", "mover"} {
		exec(`INSERT INTO zitadel_nextgen.users (project_id, id, schema_url) VALUES ('plat', $1, 'https://example.com/schema.json')`, u)
	}
	// holding: holds cust; renamed: a personal team its owner renamed;
	// created: a platform team its creator made.
	exec(`INSERT INTO zitadel_nextgen.teams (project_id, id, name) VALUES
		('plat', 'holding', 'Acme'), ('plat', 'renamed', 'My team'), ('plat', 'created', 'Ops')`)
	exec(`INSERT INTO zitadel_nextgen.team_memberships (project_id, team_id, user_id, status) VALUES
		('plat', 'holding', 'owner', 'active'), ('plat', 'holding', 'colleague', 'active'),
		('plat', 'holding', 'gone', 'removed'),
		('plat', 'renamed', 'solo', 'active'), ('plat', 'created', 'creator', 'active')`)
	exec(`INSERT INTO zitadel_nextgen.authz_assignments
		(id, project_id, catalog_id, principal_type, principal_id, object_type, relation, scope_kind, scope_team_id) VALUES
		('a_hold', 'cust', 'cat_sys_1', 'team', 'holding', 'project', 'team', 'project', NULL),
		('a_owner', 'plat', 'cat_sys_1', 'user', 'owner', 'project', 'editor', 'team', 'holding'),
		('a_solo', 'plat', 'cat_sys_1', 'user', 'solo', 'project', 'editor', 'team', 'renamed'),
		('a_creator', 'plat', 'cat_sys_1', 'user', 'creator', 'project', 'admin', 'team', 'created'),
		('a_op', 'plat', 'cat_sys_1', 'user', 'op', 'platform', 'operator', 'project', NULL)`)
	// left: a personal team its owner was taken out of, whose owner row was
	// revoked with the membership. It stays theirs.
	exec(`INSERT INTO zitadel_nextgen.teams (project_id, id, name) VALUES ('plat', 'left', 'Left')`)
	exec(`INSERT INTO zitadel_nextgen.team_memberships (project_id, team_id, user_id, status) VALUES ('plat', 'left', 'leaver', 'removed')`)
	exec(`INSERT INTO zitadel_nextgen.authz_assignments
		(id, project_id, catalog_id, principal_type, principal_id, object_type, relation, scope_kind, scope_team_id, revoked_at) VALUES
		('a_leaver', 'plat', 'cat_sys_1', 'user', 'leaver', 'project', 'editor', 'team', 'left', now())`)

	// moved: an older personal team whose owner row was revoked, and a later
	// one with a live owner row. The live one is theirs.
	exec(`INSERT INTO zitadel_nextgen.teams (project_id, id, name) VALUES ('plat', 'moved-old', 'Old'), ('plat', 'moved-new', 'New')`)
	exec(`INSERT INTO zitadel_nextgen.team_memberships (project_id, team_id, user_id, status) VALUES
		('plat', 'moved-old', 'mover', 'removed'), ('plat', 'moved-new', 'mover', 'active')`)
	exec(`INSERT INTO zitadel_nextgen.authz_assignments
		(id, project_id, catalog_id, principal_type, principal_id, object_type, relation, scope_kind, scope_team_id, revoked_at, created_at) VALUES
		('a_mover_old', 'plat', 'cat_sys_1', 'user', 'mover', 'project', 'editor', 'team', 'moved-old', now(), '2020-01-01'),
		('a_mover_new', 'plat', 'cat_sys_1', 'user', 'mover', 'project', 'editor', 'team', 'moved-new', NULL, '2021-01-01')`)

	_, err = p.UpTo(ctx, 77)
	require.NoError(t, err)

	rows, err := db.QueryContext(ctx, `
		SELECT principal_id, object_type, relation, coalesce(scope_team_id, '')
		FROM zitadel_nextgen.authz_assignments
		WHERE principal_type = 'user' AND revoked_at IS NULL
		ORDER BY principal_id, object_type, relation, scope_team_id`)
	require.NoError(t, err)
	var got []string
	for rows.Next() {
		var principal, objectType, relation, team string
		require.NoError(t, rows.Scan(&principal, &objectType, &relation, &team))
		got = append(got, principal+" "+objectType+"."+relation+" "+team)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []string{
		"bootadmin team.admin boot",
		"colleague team.admin holding",
		"creator team.admin created",
		"mover team.admin moved-new",
		"op platform.admin ",
		"owner team.admin holding", // once, though membership and the owner row both give it
		"solo team.admin renamed",
	}, got, "the removed member gets nothing; the stand-in rows are replaced")

	// The personal teams are the teams of the owner rows, renamed or not; a
	// team that holds a project or that its creator made is no one's.
	owners, err := db.QueryContext(ctx, `
		SELECT id, coalesce(personal_owner_user_id, '') FROM zitadel_nextgen.teams ORDER BY id`)
	require.NoError(t, err)
	var personal []string
	for owners.Next() {
		var team, owner string
		require.NoError(t, owners.Scan(&team, &owner))
		personal = append(personal, team+" "+owner)
	}
	require.NoError(t, owners.Err())
	assert.Equal(t, []string{"boot ", "created ", "holding owner", "left leaver", "moved-new mover", "moved-old ", "renamed solo"}, personal)

	_, err = p.DownTo(ctx, 76)
	require.NoError(t, err)
	var operators int
	require.NoError(t, db.QueryRowContext(ctx, `
		SELECT count(*) FROM zitadel_nextgen.authz_assignments
		WHERE object_type = 'platform' AND relation = 'operator' AND principal_id = 'op'`).Scan(&operators))
	assert.Equal(t, 1, operators, "down turns platform.admin back into platform.operator")
	var teamRows int
	require.NoError(t, db.QueryRowContext(ctx, `
		SELECT count(*) FROM zitadel_nextgen.authz_assignments WHERE object_type = 'team'`).Scan(&teamRows))
	assert.Zero(t, teamRows)
}
