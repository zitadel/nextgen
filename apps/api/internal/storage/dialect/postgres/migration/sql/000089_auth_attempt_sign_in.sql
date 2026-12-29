-- +goose Up
-- `sign_in`: what the sign-in calls keep about an attempt between two calls
-- (ADR 103, ADR 104), NULL for an attempt another surface started.
--
-- A nullable column without a default changes only the catalog.
ALTER TABLE zitadel_nextgen.auth_attempts
    ADD COLUMN IF NOT EXISTS sign_in JSONB;

-- +goose Down
ALTER TABLE zitadel_nextgen.auth_attempts
    DROP COLUMN IF EXISTS sign_in;
