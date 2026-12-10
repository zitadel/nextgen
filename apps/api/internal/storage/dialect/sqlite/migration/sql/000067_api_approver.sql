-- +goose Up
-- docs/design/api/agent-authority.md §3: who may approve an API's decisions;
-- see the postgres migration for the model these rows add to cat_sys_1.
-- +goose StatementBegin
INSERT INTO authz_relations (catalog_id, object_type, relation, kind) VALUES
    ('cat_sys_1', 'api', 'approver', 'relation');
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO authz_relation_references (
    catalog_id, object_type, relation, ref_type, ref_relation, wildcard, condition, position
) VALUES
    ('cat_sys_1', 'api', 'approver', 'team', 'member', 0, '', 0),
    ('cat_sys_1', 'api', 'approver', 'user', '', 0, '', 1);
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO authz_expression_edges (
    catalog_id, object_type, relation, kind,
    source_object_type, source_relation,
    tupleset_object_type, tupleset_relation, position
) VALUES
    ('cat_sys_1', 'api', 'approver', 'direct', NULL, NULL, NULL, NULL, 0);
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO authz_relation_closure (
    catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth
) VALUES
    ('cat_sys_1', 'api', 'approver', 'api', 'approver', 0);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM authz_assignments WHERE catalog_id = 'cat_sys_1' AND object_type = 'api';
-- +goose StatementEnd
-- +goose StatementBegin
DELETE FROM authz_relation_closure WHERE catalog_id = 'cat_sys_1' AND from_object_type = 'api';
-- +goose StatementEnd
-- +goose StatementBegin
DELETE FROM authz_expression_edges WHERE catalog_id = 'cat_sys_1' AND object_type = 'api';
-- +goose StatementEnd
-- +goose StatementBegin
DELETE FROM authz_relation_references WHERE catalog_id = 'cat_sys_1' AND object_type = 'api';
-- +goose StatementEnd
-- +goose StatementBegin
DELETE FROM authz_relations WHERE catalog_id = 'cat_sys_1' AND object_type = 'api';
-- +goose StatementEnd
