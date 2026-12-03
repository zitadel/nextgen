-- +goose Up
-- Whether a grant outlives the session it was given in, fixed when it starts
-- (ADR 082, amendment of 2026-12-03): true when a consent of the person for
-- the client stood then, so the person can see and revoke the grant, and
-- false for any other grant, which ends with its session. Grants stored
-- before are session-bound, as they were.
ALTER TABLE zitadel_nextgen.refresh_grants
    ADD COLUMN IF NOT EXISTS lasting BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE zitadel_nextgen.refresh_grants
    DROP COLUMN IF EXISTS lasting;
