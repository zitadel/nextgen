-- +goose Up
-- Invite purpose redeems user_activation invitations in the login flow
-- (ADR 086 amendment).
ALTER TYPE zitadel_nextgen.flow_definition_purposes ADD VALUE IF NOT EXISTS 'invite';

-- +goose Down
-- Postgres cannot drop a single enum label; recreate the type without invite.
UPDATE zitadel_nextgen.flow_definitions
SET purposes = array_remove(purposes, 'invite'::zitadel_nextgen.flow_definition_purposes)
WHERE 'invite'::zitadel_nextgen.flow_definition_purposes = ANY (purposes);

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
