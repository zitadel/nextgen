-- +goose Up
-- See the postgres peer (000085_auth_attempt_sign_in.sql).
-- +goose StatementBegin
ALTER TABLE auth_attempts ADD COLUMN sign_in TEXT;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE auth_attempts DROP COLUMN sign_in;
-- +goose StatementEnd
