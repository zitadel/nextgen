-- +goose Up
-- `idp_hint`: the sign-in an authorization request asks the login to start
-- without a click, a connection's slug or catalog template such as `claude`,
-- NULL for none. Claude sends `idp_hint=claude` and ChatGPT
-- `target_flow=chatgpt_siwc` when a person adds a connector.
--
-- A nullable column without a default changes only the catalog.
ALTER TABLE zitadel_nextgen.auth_requests
    ADD COLUMN IF NOT EXISTS idp_hint TEXT;

-- +goose Down
ALTER TABLE zitadel_nextgen.auth_requests
    DROP COLUMN IF EXISTS idp_hint;
