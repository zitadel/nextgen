-- +goose Up
-- docs/design/api/agent-authority.md §3: who may approve an API's decisions.
-- Extends cat_sys_1 with:
--   type api
--     relations
--       define approver: [user, team#member]
--
-- An approver grant is resource-scoped: scope_resource_id is the API's
-- identifier, and its principals are users and teams of the project itself.
INSERT INTO zitadel_nextgen.authz_relations (catalog_id, object_type, relation, kind) VALUES
    ('cat_sys_1', 'api', 'approver', 'relation');

INSERT INTO zitadel_nextgen.authz_relation_references (
    catalog_id, object_type, relation, ref_type, ref_relation, wildcard, condition, position
) VALUES
    ('cat_sys_1', 'api', 'approver', 'team', 'member', FALSE, '', 0),
    ('cat_sys_1', 'api', 'approver', 'user', '', FALSE, '', 1);

INSERT INTO zitadel_nextgen.authz_expression_edges (
    catalog_id, object_type, relation, kind,
    source_object_type, source_relation,
    tupleset_object_type, tupleset_relation, position
) VALUES
    ('cat_sys_1', 'api', 'approver', 'direct', NULL, NULL, NULL, NULL, 0);

INSERT INTO zitadel_nextgen.authz_relation_closure (
    catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth
) VALUES
    ('cat_sys_1', 'api', 'approver', 'api', 'approver', 0);

-- +goose Down
DELETE FROM zitadel_nextgen.authz_assignments
WHERE catalog_id = 'cat_sys_1' AND object_type = 'api';
DELETE FROM zitadel_nextgen.authz_relation_closure
WHERE catalog_id = 'cat_sys_1' AND from_object_type = 'api';
DELETE FROM zitadel_nextgen.authz_expression_edges
WHERE catalog_id = 'cat_sys_1' AND object_type = 'api';
DELETE FROM zitadel_nextgen.authz_relation_references
WHERE catalog_id = 'cat_sys_1' AND object_type = 'api';
DELETE FROM zitadel_nextgen.authz_relations
WHERE catalog_id = 'cat_sys_1' AND object_type = 'api';
