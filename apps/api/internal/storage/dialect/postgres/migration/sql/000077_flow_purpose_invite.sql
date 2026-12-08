-- +goose Up
-- Invite purpose redeems user_activation invitations in the login flow
-- (ADR 086 amendment).
ALTER TYPE zitadel_nextgen.flow_definition_purposes ADD VALUE IF NOT EXISTS 'invite';

-- +goose Down
-- Postgres cannot drop a single enum value; leave invite in place on down.
SELECT 1;
