-- +goose NO TRANSACTION
-- +goose Up
-- ADR 094 §2: the session type; see the postgres peer
-- (000063_authz_session.sql) for the model these rows add to cat_sys_1.
-- +goose StatementBegin
INSERT INTO authz_relations (catalog_id, object_type, relation, kind) VALUES
    ('cat_sys_1', 'session', 'project', 'relation'),
    ('cat_sys_1', 'session', 'user', 'relation'),
    ('cat_sys_1', 'session', 'reader', 'relation'),
    ('cat_sys_1', 'session', 'revoker', 'relation')
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO authz_relation_references (
    catalog_id, object_type, relation, ref_type, ref_relation, wildcard, condition, position
) VALUES
    ('cat_sys_1', 'session', 'project', 'project', '', FALSE, '', 0),
    ('cat_sys_1', 'session', 'user', 'user', '', FALSE, '', 0)
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO authz_expression_edges (
    catalog_id, object_type, relation, kind,
    source_object_type, source_relation,
    tupleset_object_type, tupleset_relation, position
) VALUES
    ('cat_sys_1', 'session', 'project', 'direct', NULL, NULL, NULL, NULL, 0),
    ('cat_sys_1', 'session', 'user', 'direct', NULL, NULL, NULL, NULL, 0),
    ('cat_sys_1', 'session', 'reader', 'computed_userset', 'session', 'user', NULL, NULL, 0),
    ('cat_sys_1', 'session', 'reader', 'tuple_to_userset', 'project', 'admin', 'session', 'project', 1),
    ('cat_sys_1', 'session', 'revoker', 'computed_userset', 'session', 'user', NULL, NULL, 0),
    ('cat_sys_1', 'session', 'revoker', 'tuple_to_userset', 'project', 'admin', 'session', 'project', 1)
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO authz_relation_closure (
    catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth
) VALUES
    ('cat_sys_1', 'session', 'project', 'session', 'project', 0),
    ('cat_sys_1', 'session', 'user', 'session', 'user', 0),
    ('cat_sys_1', 'session', 'user', 'session', 'reader', 1),
    ('cat_sys_1', 'session', 'user', 'session', 'revoker', 1),
    ('cat_sys_1', 'session', 'reader', 'session', 'reader', 0),
    ('cat_sys_1', 'session', 'revoker', 'session', 'revoker', 0)
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM authz_relation_closure
WHERE catalog_id = 'cat_sys_1' AND from_object_type = 'session'
-- +goose StatementEnd

-- +goose StatementBegin
DELETE FROM authz_expression_edges
WHERE catalog_id = 'cat_sys_1' AND object_type = 'session'
-- +goose StatementEnd

-- +goose StatementBegin
DELETE FROM authz_relation_references
WHERE catalog_id = 'cat_sys_1' AND object_type = 'session'
-- +goose StatementEnd

-- +goose StatementBegin
DELETE FROM authz_relations
WHERE catalog_id = 'cat_sys_1' AND object_type = 'session'
-- +goose StatementEnd
