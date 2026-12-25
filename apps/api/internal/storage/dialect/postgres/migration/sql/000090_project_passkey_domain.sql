-- +goose Up
-- The domain a project's passkeys belong to (ADR 103 §7). NULL means the
-- hostname of the page a passkey is made on.
ALTER TABLE zitadel_nextgen.projects ADD COLUMN passkey_domain TEXT;

-- +goose Down
ALTER TABLE zitadel_nextgen.projects DROP COLUMN passkey_domain;
