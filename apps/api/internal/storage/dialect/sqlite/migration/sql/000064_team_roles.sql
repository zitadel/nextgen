-- +goose Up
-- See the postgres migration 000077_team_roles.sql for the model.
-- ADR 099 §1, §2 and §6 step 2: the same three roles at every level, and
-- membership gives nothing by itself. Extends cat_sys_1 to:
--   type platform
--     relations
--       define admin: [user]
--       define editor: [user] or admin
--       define viewer: [user] or editor
--   type team
--     relations
--       define member: [user]
--       define platform: [platform]
--       define admin: [user] or admin from platform
--       define editor: [user] or admin or editor from platform
--       define viewer: [user] or editor or viewer from platform
--   type project
--     relations
--       define team: [team]
--       define platform: [platform]
--       define admin: [user, team#member] or admin from team or admin from platform
--       define editor: [user, team#member] or admin or editor from team or editor from platform
--       define viewer: [user, team#member] or editor or viewer from team or viewer from platform
--
-- platform.operator becomes platform.admin. A team's role assignments live in
-- the team's own project, scoped to the team (scope_kind 'team'). team.platform,
-- like project.platform, holds no rows: the resolver reads it as implied.
--
-- Rows: stored operator assignments become admin ones; every active member of
-- a team that holds a project becomes that team's admin, so nobody loses the
-- access membership gave them; a personal team's owner row (editor scoped to
-- the team) becomes team admin.

-- +goose StatementBegin
INSERT INTO authz_relations (catalog_id, object_type, relation, kind) VALUES
    ('cat_sys_1', 'platform', 'admin', 'relation'),
    ('cat_sys_1', 'platform', 'editor', 'relation'),
    ('cat_sys_1', 'platform', 'viewer', 'relation'),
    ('cat_sys_1', 'team', 'platform', 'relation'),
    ('cat_sys_1', 'team', 'admin', 'relation'),
    ('cat_sys_1', 'team', 'editor', 'relation'),
    ('cat_sys_1', 'team', 'viewer', 'relation');
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO authz_relation_references (
    catalog_id, object_type, relation, ref_type, ref_relation, wildcard, condition, position
) VALUES
    ('cat_sys_1', 'platform', 'admin', 'user', '', 0, '', 0),
    ('cat_sys_1', 'platform', 'editor', 'user', '', 0, '', 0),
    ('cat_sys_1', 'platform', 'viewer', 'user', '', 0, '', 0),
    ('cat_sys_1', 'team', 'platform', 'platform', '', 0, '', 0),
    ('cat_sys_1', 'team', 'admin', 'user', '', 0, '', 0),
    ('cat_sys_1', 'team', 'editor', 'user', '', 0, '', 0),
    ('cat_sys_1', 'team', 'viewer', 'user', '', 0, '', 0);
-- +goose StatementEnd

-- +goose StatementBegin
DELETE FROM authz_expression_edges
WHERE catalog_id = 'cat_sys_1' AND object_type = 'project' AND relation = 'admin'
  AND kind = 'tuple_to_userset';
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO authz_expression_edges (
    catalog_id, object_type, relation, kind,
    source_object_type, source_relation,
    tupleset_object_type, tupleset_relation, position
) VALUES
    ('cat_sys_1', 'platform', 'admin', 'direct', NULL, NULL, NULL, NULL, 0),
    ('cat_sys_1', 'platform', 'editor', 'direct', NULL, NULL, NULL, NULL, 0),
    ('cat_sys_1', 'platform', 'editor', 'computed_userset', 'platform', 'admin', NULL, NULL, 1),
    ('cat_sys_1', 'platform', 'viewer', 'direct', NULL, NULL, NULL, NULL, 0),
    ('cat_sys_1', 'platform', 'viewer', 'computed_userset', 'platform', 'editor', NULL, NULL, 1),
    ('cat_sys_1', 'team', 'platform', 'direct', NULL, NULL, NULL, NULL, 0),
    ('cat_sys_1', 'team', 'admin', 'direct', NULL, NULL, NULL, NULL, 0),
    ('cat_sys_1', 'team', 'admin', 'tuple_to_userset', 'platform', 'admin', 'team', 'platform', 1),
    ('cat_sys_1', 'team', 'editor', 'direct', NULL, NULL, NULL, NULL, 0),
    ('cat_sys_1', 'team', 'editor', 'computed_userset', 'team', 'admin', NULL, NULL, 1),
    ('cat_sys_1', 'team', 'editor', 'tuple_to_userset', 'platform', 'editor', 'team', 'platform', 2),
    ('cat_sys_1', 'team', 'viewer', 'direct', NULL, NULL, NULL, NULL, 0),
    ('cat_sys_1', 'team', 'viewer', 'computed_userset', 'team', 'editor', NULL, NULL, 1),
    ('cat_sys_1', 'team', 'viewer', 'tuple_to_userset', 'platform', 'viewer', 'team', 'platform', 2),
    ('cat_sys_1', 'project', 'admin', 'tuple_to_userset', 'team', 'admin', 'project', 'team', 1),
    ('cat_sys_1', 'project', 'admin', 'tuple_to_userset', 'platform', 'admin', 'project', 'platform', 2),
    ('cat_sys_1', 'project', 'editor', 'tuple_to_userset', 'team', 'editor', 'project', 'team', 2),
    ('cat_sys_1', 'project', 'editor', 'tuple_to_userset', 'platform', 'editor', 'project', 'platform', 3),
    ('cat_sys_1', 'project', 'viewer', 'tuple_to_userset', 'team', 'viewer', 'project', 'team', 2),
    ('cat_sys_1', 'project', 'viewer', 'tuple_to_userset', 'platform', 'viewer', 'project', 'platform', 3);
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO authz_relation_closure (
    catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth
) VALUES
    ('cat_sys_1', 'platform', 'admin', 'platform', 'admin', 0),
    ('cat_sys_1', 'platform', 'admin', 'platform', 'editor', 1),
    ('cat_sys_1', 'platform', 'admin', 'platform', 'viewer', 2),
    ('cat_sys_1', 'platform', 'editor', 'platform', 'editor', 0),
    ('cat_sys_1', 'platform', 'editor', 'platform', 'viewer', 1),
    ('cat_sys_1', 'platform', 'viewer', 'platform', 'viewer', 0),
    ('cat_sys_1', 'team', 'platform', 'team', 'platform', 0),
    ('cat_sys_1', 'team', 'admin', 'team', 'admin', 0),
    ('cat_sys_1', 'team', 'admin', 'team', 'editor', 1),
    ('cat_sys_1', 'team', 'admin', 'team', 'viewer', 2),
    ('cat_sys_1', 'team', 'editor', 'team', 'editor', 0),
    ('cat_sys_1', 'team', 'editor', 'team', 'viewer', 1),
    ('cat_sys_1', 'team', 'viewer', 'team', 'viewer', 0);
-- +goose StatementEnd

-- platform.operator -> platform.admin.
-- +goose StatementBegin
UPDATE authz_assignments
SET relation = 'admin'
WHERE catalog_id = 'cat_sys_1' AND object_type = 'platform' AND relation = 'operator';
-- +goose StatementEnd

-- +goose StatementBegin
DELETE FROM authz_expression_edges
WHERE catalog_id = 'cat_sys_1' AND object_type = 'platform' AND relation = 'operator';
-- +goose StatementEnd
-- +goose StatementBegin
DELETE FROM authz_relation_closure
WHERE catalog_id = 'cat_sys_1' AND from_object_type = 'platform' AND from_relation = 'operator';
-- +goose StatementEnd
-- +goose StatementBegin
DELETE FROM authz_relation_references
WHERE catalog_id = 'cat_sys_1' AND object_type = 'platform' AND relation = 'operator';
-- +goose StatementEnd
-- +goose StatementBegin
DELETE FROM authz_relations
WHERE catalog_id = 'cat_sys_1' AND object_type = 'platform' AND relation = 'operator';
-- +goose StatementEnd

-- Active members of a team that holds a project keep what membership gave
-- them, as the team's admins. team_memberships, not the membership edges,
-- so a member deactivated now is an admin again once reactivated.
-- +goose StatementBegin
INSERT OR IGNORE INTO authz_assignments (
    id, project_id, catalog_id, principal_type, principal_id,
    object_type, relation, scope_kind, scope_team_id, created_at, updated_at
)
SELECT 'asgn_' || lower(hex(randomblob(16))),
       m.project_id, 'cat_sys_1', 'user', m.user_id,
       'team', 'admin', 'team', m.team_id, m.created_at, m.created_at
FROM team_memberships m
WHERE m.status = 'active'
  AND EXISTS (
      SELECT 1 FROM authz_assignments ts
      WHERE ts.catalog_id = 'cat_sys_1'
        AND ts.object_type = 'project' AND ts.relation = 'team'
        AND ts.principal_type = 'team' AND ts.principal_id = m.team_id
        AND ts.revoked_at IS NULL
  );
-- +goose StatementEnd

-- A personal team is the team sign-in made for its user, and the team says
-- so itself: roles on it may change, whose it is may not. One per user and
-- project. Existing personal teams are found by their owner row (editor on
-- the project, scoped to the team, with no grantor), the earliest live one
-- per user, before the step below replaces those rows. A revoked owner row
-- counts when the user has no live one: the team stays theirs, and sign-in
-- reports it as not active rather than making a second one. Personal teams
-- made before owner rows existed are adopted by their reserved name on the
-- owner's next sign-in; one of those renamed since stays an ordinary team,
-- and its owner gets a new personal team. The column has no foreign key:
-- deleting a user clears it, and the team becomes an ordinary one.
-- +goose StatementBegin
ALTER TABLE teams ADD COLUMN personal_owner_user_id TEXT CHECK (personal_owner_user_id <> '');
-- +goose StatementEnd
-- +goose StatementBegin
CREATE UNIQUE INDEX uq_teams_personal_owner
    ON teams (project_id, personal_owner_user_id)
    WHERE personal_owner_user_id IS NOT NULL;
-- +goose StatementEnd
-- +goose StatementBegin
WITH o AS (
    SELECT a.project_id, a.principal_id, a.scope_team_id,
           ROW_NUMBER() OVER (
               PARTITION BY a.project_id, a.principal_id
               ORDER BY (a.revoked_at IS NOT NULL), a.created_at, a.scope_team_id
           ) AS rn
    FROM authz_assignments a
    WHERE a.catalog_id = 'cat_sys_1' AND a.principal_type = 'user'
      AND a.object_type = 'project' AND a.relation = 'editor' AND a.scope_kind = 'team'
      AND a.delegation_id IS NULL AND a.grantor_type IS NULL
)
UPDATE teams
SET personal_owner_user_id = (
    SELECT o.principal_id FROM o
    WHERE o.rn = 1 AND o.project_id = teams.project_id AND o.scope_team_id = teams.id
    ORDER BY o.principal_id LIMIT 1
)
WHERE personal_owner_user_id IS NULL
  AND EXISTS (
      SELECT 1 FROM o WHERE o.rn = 1 AND o.project_id = teams.project_id AND o.scope_team_id = teams.id
  );
-- +goose StatementEnd

-- The team-scoped rows that stood in for team.admin become it: a personal
-- team's owner row (editor, whatever the team is now called) and a platform
-- team creator's row (admin). Only those two writers made team-scoped user
-- rows without a grantor.
-- +goose StatementBegin
INSERT OR IGNORE INTO authz_assignments (
    id, project_id, catalog_id, principal_type, principal_id,
    object_type, relation, scope_kind, scope_team_id, expires_at, created_at, updated_at
)
SELECT 'asgn_' || lower(hex(randomblob(16))),
       a.project_id, 'cat_sys_1', 'user', a.principal_id,
       'team', 'admin', 'team', a.scope_team_id, a.expires_at, a.created_at, a.created_at
FROM authz_assignments a
WHERE a.catalog_id = 'cat_sys_1' AND a.principal_type = 'user'
  AND a.object_type = 'project' AND a.relation IN ('editor', 'admin') AND a.scope_kind = 'team'
  AND a.revoked_at IS NULL AND a.delegation_id IS NULL AND a.grantor_type IS NULL;
-- +goose StatementEnd

-- +goose StatementBegin
DELETE FROM authz_assignments
WHERE catalog_id = 'cat_sys_1' AND principal_type = 'user'
  AND object_type = 'project' AND relation IN ('editor', 'admin') AND scope_kind = 'team'
  AND revoked_at IS NULL AND delegation_id IS NULL AND grantor_type IS NULL;
-- +goose StatementEnd

-- A platform team left with no admin by the steps above, such as the header
-- team a bootstrap user file made before it gave its user team.admin, keeps
-- what membership gave: its active members become its admins, so nobody
-- loses the changes they could make to it.
-- +goose StatementBegin
INSERT OR IGNORE INTO authz_assignments (
    id, project_id, catalog_id, principal_type, principal_id,
    object_type, relation, scope_kind, scope_team_id, created_at, updated_at
)
SELECT 'asgn_' || lower(hex(randomblob(16))),
       m.project_id, 'cat_sys_1', 'user', m.user_id,
       'team', 'admin', 'team', m.team_id, m.created_at, m.created_at
FROM team_memberships m
WHERE m.status = 'active' AND m.project_id = 'proj_platform'
  AND NOT EXISTS (
      SELECT 1 FROM authz_assignments ta
      WHERE ta.catalog_id = 'cat_sys_1' AND ta.principal_type = 'user'
        AND ta.object_type = 'team' AND ta.relation = 'admin'
        AND ta.scope_kind = 'team' AND ta.scope_team_id = m.team_id
        AND ta.revoked_at IS NULL
  );
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX uq_teams_personal_owner;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE teams DROP COLUMN personal_owner_user_id;
-- +goose StatementEnd
-- Team role rows go (membership gives admin again through the old edge), and
-- platform.admin turns back into platform.operator. Personal teams' owner rows
-- are not restored: their owners stay project admins through the old edge.
-- +goose StatementBegin
DELETE FROM authz_assignments
WHERE catalog_id = 'cat_sys_1' AND object_type = 'team';
-- +goose StatementEnd
-- +goose StatementBegin
DELETE FROM authz_assignments
WHERE catalog_id = 'cat_sys_1' AND object_type = 'platform' AND relation IN ('editor', 'viewer');
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO authz_relations (catalog_id, object_type, relation, kind) VALUES
    ('cat_sys_1', 'platform', 'operator', 'relation');
-- +goose StatementEnd
-- +goose StatementBegin
INSERT INTO authz_relation_references (
    catalog_id, object_type, relation, ref_type, ref_relation, wildcard, condition, position
) VALUES ('cat_sys_1', 'platform', 'operator', 'user', '', 0, '', 0);
-- +goose StatementEnd
-- +goose StatementBegin
INSERT INTO authz_relation_closure (
    catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth
) VALUES ('cat_sys_1', 'platform', 'operator', 'platform', 'operator', 0);
-- +goose StatementEnd
-- +goose StatementBegin
UPDATE authz_assignments
SET relation = 'operator'
WHERE catalog_id = 'cat_sys_1' AND object_type = 'platform' AND relation = 'admin';
-- +goose StatementEnd

-- +goose StatementBegin
DELETE FROM authz_expression_edges
WHERE catalog_id = 'cat_sys_1'
  AND (object_type IN ('platform', 'team') AND relation IN ('admin', 'editor', 'viewer', 'platform')
       OR (object_type = 'project' AND kind = 'tuple_to_userset'));
-- +goose StatementEnd
-- +goose StatementBegin
INSERT INTO authz_expression_edges (
    catalog_id, object_type, relation, kind,
    source_object_type, source_relation,
    tupleset_object_type, tupleset_relation, position
) VALUES
    ('cat_sys_1', 'platform', 'operator', 'direct', NULL, NULL, NULL, NULL, 0),
    ('cat_sys_1', 'project', 'admin', 'tuple_to_userset', 'team', 'member', 'project', 'team', 1),
    ('cat_sys_1', 'project', 'admin', 'tuple_to_userset', 'platform', 'operator', 'project', 'platform', 2);
-- +goose StatementEnd

-- +goose StatementBegin
DELETE FROM authz_relation_closure
WHERE catalog_id = 'cat_sys_1'
  AND from_object_type IN ('platform', 'team') AND from_relation IN ('admin', 'editor', 'viewer', 'platform');
-- +goose StatementEnd
-- +goose StatementBegin
DELETE FROM authz_relation_references
WHERE catalog_id = 'cat_sys_1'
  AND object_type IN ('platform', 'team') AND relation IN ('admin', 'editor', 'viewer', 'platform');
-- +goose StatementEnd
-- +goose StatementBegin
DELETE FROM authz_relations
WHERE catalog_id = 'cat_sys_1'
  AND object_type IN ('platform', 'team') AND relation IN ('admin', 'editor', 'viewer', 'platform');
-- +goose StatementEnd
