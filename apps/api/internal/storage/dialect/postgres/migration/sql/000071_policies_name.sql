-- +goose Up
-- A policy is named after what it configures, not after one operation
-- (ADR 066, amendment of 2026-12-07). A stored content_hash keeps the old
-- handles in its preimage, so a rebuild of an unchanged bundle makes a new
-- release once instead of reusing the old one.
ALTER TABLE zitadel_nextgen.policies RENAME COLUMN operation TO name;
ALTER TABLE zitadel_nextgen.policies RENAME CONSTRAINT policies_operation_check TO policies_name_check;
ALTER INDEX zitadel_nextgen.uq_policies_project_operation RENAME TO uq_policies_project_name;

UPDATE zitadel_nextgen.policies
SET name = CASE name
    WHEN 'auth.factor.password.set' THEN 'password'
    WHEN 'user.create' THEN 'sign_up'
    WHEN 'auth.client.admit' THEN 'client_admission'
END
WHERE name IN ('auth.factor.password.set', 'user.create', 'auth.client.admit');

-- The name is the handle a release pins a policy by.
UPDATE zitadel_nextgen.releases
SET pointers = (
    SELECT jsonb_agg(
        CASE WHEN e ->> 'kind' = 'policy' THEN jsonb_set(e, '{handle}', to_jsonb(
            CASE e ->> 'handle'
                WHEN 'auth.factor.password.set' THEN 'password'
                WHEN 'user.create' THEN 'sign_up'
                WHEN 'auth.client.admit' THEN 'client_admission'
                ELSE e ->> 'handle'
            END))
        ELSE e END
        ORDER BY ord)
    FROM jsonb_array_elements(pointers) WITH ORDINALITY AS t (e, ord)
)
WHERE pointers @> '[{"kind": "policy"}]';

-- +goose Down
UPDATE zitadel_nextgen.releases
SET pointers = (
    SELECT jsonb_agg(
        CASE WHEN e ->> 'kind' = 'policy' THEN jsonb_set(e, '{handle}', to_jsonb(
            CASE e ->> 'handle'
                WHEN 'password' THEN 'auth.factor.password.set'
                WHEN 'sign_up' THEN 'user.create'
                WHEN 'client_admission' THEN 'auth.client.admit'
                ELSE e ->> 'handle'
            END))
        ELSE e END
        ORDER BY ord)
    FROM jsonb_array_elements(pointers) WITH ORDINALITY AS t (e, ord)
)
WHERE pointers @> '[{"kind": "policy"}]';

UPDATE zitadel_nextgen.policies
SET name = CASE name
    WHEN 'password' THEN 'auth.factor.password.set'
    WHEN 'sign_up' THEN 'user.create'
    WHEN 'client_admission' THEN 'auth.client.admit'
END
WHERE name IN ('password', 'sign_up', 'client_admission');

ALTER INDEX zitadel_nextgen.uq_policies_project_name RENAME TO uq_policies_project_operation;
ALTER TABLE zitadel_nextgen.policies RENAME CONSTRAINT policies_name_check TO policies_operation_check;
ALTER TABLE zitadel_nextgen.policies RENAME COLUMN name TO operation;
