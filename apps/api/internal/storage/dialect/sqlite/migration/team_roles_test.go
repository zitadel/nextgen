package migration

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 000064 gives teams roles (ADR 099). Whoever membership or a stand-in row
// made a team's manager before must hold team.admin after it, or a team that
// holds a project is left without an admin.
func TestTeamRolesMigration(t *testing.T) {
	ctx := context.Background()
	dsn := FileURI(filepath.ToSlash(filepath.Join(t.TempDir(), "team_roles.db")))
	db, err := sql.Open("sqlite", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)

	p, err := newProvider(db)
	require.NoError(t, err)
	_, err = p.UpTo(ctx, 63)
	require.NoError(t, err)

	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO projects (id, name, created_at, updated_at) VALUES ('plat', 'plat', 1, 1), ('cust', 'cust', 1, 1), ('proj_platform', 'Platform', 1, 1)`)
	exec(`INSERT INTO json_schemas (project_id, url, kind, created_at, payload) VALUES
		('plat', 'https://example.com/schema.json', 'user-schema', 1, '{}'),
		('proj_platform', 'https://example.com/schema.json', 'user-schema', 1, '{}')`)
	// A team the bootstrap made in the platform project: its admin is only a
	// member, with no stand-in row, and must still end up its team admin.
	exec(`INSERT INTO users (project_id, id, schema_url, created_at, updated_at) VALUES ('proj_platform', 'bootadmin', 'https://example.com/schema.json', 1, 1)`)
	exec(`INSERT INTO teams (project_id, id, name, created_at, updated_at) VALUES ('proj_platform', 'boot', 'Local', 1, 1)`)
	exec(`INSERT INTO team_memberships (project_id, team_id, user_id, status, created_at, updated_at) VALUES ('proj_platform', 'boot', 'bootadmin', 'active', 1, 1)`)
	for _, u := range []string{"owner", "colleague", "gone", "solo", "creator", "op", "leaver", "mover"} {
		exec(`INSERT INTO users (project_id, id, schema_url, created_at, updated_at) VALUES ('plat', ?, 'https://example.com/schema.json', 1, 1)`, u)
	}
	exec(`INSERT INTO teams (project_id, id, name, created_at, updated_at) VALUES
		('plat', 'holding', 'Acme', 1, 1), ('plat', 'renamed', 'My team', 1, 1), ('plat', 'created', 'Ops', 1, 1)`)
	exec(`INSERT INTO team_memberships (project_id, team_id, user_id, status, created_at, updated_at) VALUES
		('plat', 'holding', 'owner', 'active', 1, 1), ('plat', 'holding', 'colleague', 'active', 1, 1),
		('plat', 'holding', 'gone', 'removed', 1, 1),
		('plat', 'renamed', 'solo', 'active', 1, 1), ('plat', 'created', 'creator', 'active', 1, 1)`)
	exec(`INSERT INTO authz_assignments
		(id, project_id, catalog_id, principal_type, principal_id, object_type, relation, scope_kind, scope_team_id, created_at, updated_at) VALUES
		('a_hold', 'cust', 'cat_sys_1', 'team', 'holding', 'project', 'team', 'project', NULL, 1, 1),
		('a_owner', 'plat', 'cat_sys_1', 'user', 'owner', 'project', 'editor', 'team', 'holding', 1, 1),
		('a_solo', 'plat', 'cat_sys_1', 'user', 'solo', 'project', 'editor', 'team', 'renamed', 1, 1),
		('a_creator', 'plat', 'cat_sys_1', 'user', 'creator', 'project', 'admin', 'team', 'created', 1, 1),
		('a_op', 'plat', 'cat_sys_1', 'user', 'op', 'platform', 'operator', 'project', NULL, 1, 1)`)
	// left: a personal team its owner was taken out of, whose owner row was
	// revoked with the membership. It stays theirs.
	exec(`INSERT INTO teams (project_id, id, name, created_at, updated_at) VALUES ('plat', 'left', 'Left', 1, 1)`)
	exec(`INSERT INTO team_memberships (project_id, team_id, user_id, status, created_at, updated_at) VALUES ('plat', 'left', 'leaver', 'removed', 1, 1)`)
	exec(`INSERT INTO authz_assignments
		(id, project_id, catalog_id, principal_type, principal_id, object_type, relation, scope_kind, scope_team_id, revoked_at, created_at, updated_at) VALUES
		('a_leaver', 'plat', 'cat_sys_1', 'user', 'leaver', 'project', 'editor', 'team', 'left', 2, 1, 1)`)

	// moved: an older personal team whose owner row was revoked, and a later
	// one with a live owner row. The live one is theirs.
	exec(`INSERT INTO teams (project_id, id, name, created_at, updated_at) VALUES ('plat', 'moved-old', 'Old', 1, 1), ('plat', 'moved-new', 'New', 1, 1)`)
	exec(`INSERT INTO team_memberships (project_id, team_id, user_id, status, created_at, updated_at) VALUES
		('plat', 'moved-old', 'mover', 'removed', 1, 1), ('plat', 'moved-new', 'mover', 'active', 1, 1)`)
	exec(`INSERT INTO authz_assignments
		(id, project_id, catalog_id, principal_type, principal_id, object_type, relation, scope_kind, scope_team_id, revoked_at, created_at, updated_at) VALUES
		('a_mover_old', 'plat', 'cat_sys_1', 'user', 'mover', 'project', 'editor', 'team', 'moved-old', 2, 1, 1),
		('a_mover_new', 'plat', 'cat_sys_1', 'user', 'mover', 'project', 'editor', 'team', 'moved-new', NULL, 3, 3)`)

	_, err = p.UpTo(ctx, 64)
	require.NoError(t, err)

	rows, err := db.QueryContext(ctx, `
		SELECT principal_id, object_type, relation, coalesce(scope_team_id, '')
		FROM authz_assignments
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
		SELECT id, coalesce(personal_owner_user_id, '') FROM teams ORDER BY id`)
	require.NoError(t, err)
	var personal []string
	for owners.Next() {
		var team, owner string
		require.NoError(t, owners.Scan(&team, &owner))
		personal = append(personal, team+" "+owner)
	}
	require.NoError(t, owners.Err())
	assert.Equal(t, []string{"boot ", "created ", "holding owner", "left leaver", "moved-new mover", "moved-old ", "renamed solo"}, personal)

	_, err = p.DownTo(ctx, 63)
	require.NoError(t, err)
	var operators, teamRows int
	require.NoError(t, db.QueryRowContext(ctx, `
		SELECT count(*) FROM authz_assignments
		WHERE object_type = 'platform' AND relation = 'operator' AND principal_id = 'op'`).Scan(&operators))
	assert.Equal(t, 1, operators, "down turns platform.admin back into platform.operator")
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM authz_assignments WHERE object_type = 'team'`).Scan(&teamRows))
	assert.Zero(t, teamRows)
}
