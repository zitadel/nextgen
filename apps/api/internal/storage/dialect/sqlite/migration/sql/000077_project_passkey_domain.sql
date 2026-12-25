-- +goose Up
-- +goose StatementBegin
-- The domain a project's passkeys belong to (ADR 103 §7). NULL means the
-- hostname of the page a passkey is made on.
ALTER TABLE projects ADD COLUMN passkey_domain TEXT;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE projects DROP COLUMN passkey_domain;
-- +goose StatementEnd
