-- +goose Up
-- ADR 094 §2: the session, the catalog's first type below a project. Extends
-- cat_sys_1 with:
--   type session
--     relations
--       define project: [project]
--       define user: [user]
--       define reader: user or admin from project
--       define revoker: user or admin from project
--
-- session.project and session.user hold no rows: a session's project and user
-- are read from its own row (resource_scope_index and sessions.user_id), and
-- the resolver answers both. No assignment can name a session
-- (ValidateAssignment), so the closure rows added here match nothing stored.
-- The rows are additive; no existing relation's closure changes.
INSERT INTO zitadel_nextgen.authz_relations (catalog_id, object_type, relation, kind) VALUES
    ('cat_sys_1', 'session', 'project', 'relation'),
    ('cat_sys_1', 'session', 'user', 'relation'),
    ('cat_sys_1', 'session', 'reader', 'relation'),
    ('cat_sys_1', 'session', 'revoker', 'relation');

INSERT INTO zitadel_nextgen.authz_relation_references (
    catalog_id, object_type, relation, ref_type, ref_relation, wildcard, condition, position
) VALUES
    ('cat_sys_1', 'session', 'project', 'project', '', FALSE, '', 0),
    ('cat_sys_1', 'session', 'user', 'user', '', FALSE, '', 0);

INSERT INTO zitadel_nextgen.authz_expression_edges (
    catalog_id, object_type, relation, kind,
    source_object_type, source_relation,
    tupleset_object_type, tupleset_relation, position
) VALUES
    ('cat_sys_1', 'session', 'project', 'direct', NULL, NULL, NULL, NULL, 0),
    ('cat_sys_1', 'session', 'user', 'direct', NULL, NULL, NULL, NULL, 0),
    ('cat_sys_1', 'session', 'reader', 'computed_userset', 'session', 'user', NULL, NULL, 0),
    ('cat_sys_1', 'session', 'reader', 'tuple_to_userset', 'project', 'admin', 'session', 'project', 1),
    ('cat_sys_1', 'session', 'revoker', 'computed_userset', 'session', 'user', NULL, NULL, 0),
    ('cat_sys_1', 'session', 'revoker', 'tuple_to_userset', 'project', 'admin', 'session', 'project', 1);

INSERT INTO zitadel_nextgen.authz_relation_closure (
    catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth
) VALUES
    ('cat_sys_1', 'session', 'project', 'session', 'project', 0),
    ('cat_sys_1', 'session', 'user', 'session', 'user', 0),
    ('cat_sys_1', 'session', 'user', 'session', 'reader', 1),
    ('cat_sys_1', 'session', 'user', 'session', 'revoker', 1),
    ('cat_sys_1', 'session', 'reader', 'session', 'reader', 0),
    ('cat_sys_1', 'session', 'revoker', 'session', 'revoker', 0);

-- +goose Down
DELETE FROM zitadel_nextgen.authz_relation_closure
WHERE catalog_id = 'cat_sys_1' AND from_object_type = 'session';

DELETE FROM zitadel_nextgen.authz_expression_edges
WHERE catalog_id = 'cat_sys_1' AND object_type = 'session';

DELETE FROM zitadel_nextgen.authz_relation_references
WHERE catalog_id = 'cat_sys_1' AND object_type = 'session';

DELETE FROM zitadel_nextgen.authz_relations
WHERE catalog_id = 'cat_sys_1' AND object_type = 'session';
