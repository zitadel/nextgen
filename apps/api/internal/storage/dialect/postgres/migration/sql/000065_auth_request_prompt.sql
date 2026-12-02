-- +goose Up
-- The `prompt` parameter of an authorization request, space-separated as the
-- client sent it, for the flow to read: `prompt=consent` shows the consent
-- step to a client a remembered consent would let skip it (ADR 082,
-- amendment of 2026-12-02). NULL for a request that sent none.
--
-- A nullable column without a default changes only the catalog.
ALTER TABLE zitadel_nextgen.auth_requests
    ADD COLUMN IF NOT EXISTS prompt TEXT;

-- +goose Down
ALTER TABLE zitadel_nextgen.auth_requests
    DROP COLUMN IF EXISTS prompt;
