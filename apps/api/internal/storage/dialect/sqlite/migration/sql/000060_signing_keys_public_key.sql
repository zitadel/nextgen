-- +goose Up
-- See the postgres peer (000073_signing_keys_public_key.sql).

-- +goose StatementBegin
ALTER TABLE signing_keys ADD COLUMN public_key TEXT;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE signing_keys DROP COLUMN public_key;
-- +goose StatementEnd
