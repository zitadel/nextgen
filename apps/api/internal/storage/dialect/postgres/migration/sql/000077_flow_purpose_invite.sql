-- +goose Up
-- Invite purpose redeems user_activation invitations in the login flow
-- (ADR 086 amendment).
ALTER TYPE zitadel_nextgen.flow_definition_purposes ADD VALUE IF NOT EXISTS 'invite';

-- +goose Down
-- Postgres cannot drop a single enum label; recreate the type without invite.
-- Strip invite from both the enum[] column and the JSONB definition so a
-- previous binary can decode rolled-back rows.
UPDATE zitadel_nextgen.flow_definitions
SET
    purposes = array_remove(purposes, 'invite'::zitadel_nextgen.flow_definition_purposes),
    definition = jsonb_set(
        definition,
        '{purposes}',
        COALESCE(
            (
                SELECT jsonb_agg(value)
                FROM jsonb_array_elements_text(COALESCE(definition->'purposes', '[]'::jsonb)) AS value
                WHERE value <> 'invite'
            ),
            '[]'::jsonb
        )
    )
WHERE 'invite'::zitadel_nextgen.flow_definition_purposes = ANY (purposes)
   OR definition->'purposes' ? 'invite';

ALTER TYPE zitadel_nextgen.flow_definition_purposes RENAME TO flow_definition_purposes_old;

CREATE TYPE zitadel_nextgen.flow_definition_purposes AS ENUM (
    'login'
    , 'register'
    , 'recovery'
    , 'profiling'
    , 'reauth'
    , 'link_account'
);

ALTER TABLE zitadel_nextgen.flow_definitions
    ALTER COLUMN purposes TYPE zitadel_nextgen.flow_definition_purposes[]
    USING purposes::text[]::zitadel_nextgen.flow_definition_purposes[];

DROP TYPE zitadel_nextgen.flow_definition_purposes_old;
