-- +goose Up
-- See the postgres peer (000063_personal_access_tokens.sql).
-- +goose StatementBegin
ALTER TABLE tokens ADD COLUMN name TEXT;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE tokens ADD COLUMN secret_hash TEXT;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE tokens ADD COLUMN client_id TEXT;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE tokens DROP COLUMN client_id;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE tokens DROP COLUMN secret_hash;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE tokens DROP COLUMN name;
-- +goose StatementEnd
