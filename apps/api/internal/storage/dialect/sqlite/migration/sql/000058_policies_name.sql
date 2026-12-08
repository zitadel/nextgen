-- +goose Up
-- See the postgres peer (000071_policies_name.sql). The CHECK keeps its name,
-- chk_policies_operation: SQLite renames a constraint only by rebuilding the
-- table.

-- +goose StatementBegin
ALTER TABLE policies RENAME COLUMN operation TO name;
-- +goose StatementEnd
-- +goose StatementBegin
DROP INDEX uq_policies_project_operation;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE UNIQUE INDEX uq_policies_project_name ON policies (project_id, name);
-- +goose StatementEnd

-- +goose StatementBegin
UPDATE policies
SET name = CASE name
    WHEN 'auth.factor.password.set' THEN 'password'
    WHEN 'user.create' THEN 'sign_up'
    WHEN 'auth.client.admit' THEN 'client_admission'
END
WHERE name IN ('auth.factor.password.set', 'user.create', 'auth.client.admit');
-- +goose StatementEnd

-- +goose StatementBegin
UPDATE releases
SET pointers = (
    SELECT json_group_array(json(
        CASE WHEN e.value ->> 'kind' = 'policy' THEN json_set(e.value, '$.handle',
            CASE e.value ->> 'handle'
                WHEN 'auth.factor.password.set' THEN 'password'
                WHEN 'user.create' THEN 'sign_up'
                WHEN 'auth.client.admit' THEN 'client_admission'
                ELSE e.value ->> 'handle'
            END)
        ELSE e.value END) ORDER BY e.key)
    FROM json_each(releases.pointers) AS e
)
WHERE EXISTS (SELECT 1 FROM json_each(releases.pointers) AS e WHERE e.value ->> 'kind' = 'policy');
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE releases
SET pointers = (
    SELECT json_group_array(json(
        CASE WHEN e.value ->> 'kind' = 'policy' THEN json_set(e.value, '$.handle',
            CASE e.value ->> 'handle'
                WHEN 'password' THEN 'auth.factor.password.set'
                WHEN 'sign_up' THEN 'user.create'
                WHEN 'client_admission' THEN 'auth.client.admit'
                ELSE e.value ->> 'handle'
            END)
        ELSE e.value END) ORDER BY e.key)
    FROM json_each(releases.pointers) AS e
)
WHERE EXISTS (SELECT 1 FROM json_each(releases.pointers) AS e WHERE e.value ->> 'kind' = 'policy');
-- +goose StatementEnd

-- +goose StatementBegin
UPDATE policies
SET name = CASE name
    WHEN 'password' THEN 'auth.factor.password.set'
    WHEN 'sign_up' THEN 'user.create'
    WHEN 'client_admission' THEN 'auth.client.admit'
END
WHERE name IN ('password', 'sign_up', 'client_admission');
-- +goose StatementEnd

-- +goose StatementBegin
DROP INDEX uq_policies_project_name;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE UNIQUE INDEX uq_policies_project_operation ON policies (project_id, name);
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE policies RENAME COLUMN name TO operation;
-- +goose StatementEnd
