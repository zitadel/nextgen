-- +goose Up
-- The API an authorization request asks a token for: the `resource` parameter
-- of RFC 8707, which becomes the token's audience. NULL for a request that
-- names none, whose token is for the client.
--
-- A nullable column without a default changes only the catalog.
ALTER TABLE zitadel_nextgen.auth_requests
    ADD COLUMN IF NOT EXISTS resource TEXT;

-- +goose Down
ALTER TABLE zitadel_nextgen.auth_requests
    DROP COLUMN IF EXISTS resource;
