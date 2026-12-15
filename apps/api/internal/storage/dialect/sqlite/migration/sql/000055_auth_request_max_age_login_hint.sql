-- +goose Up
-- See the postgres peer (000068_auth_request_max_age_login_hint.sql).
-- +goose StatementBegin
ALTER TABLE auth_requests ADD COLUMN max_age INTEGER;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE auth_requests ADD COLUMN login_hint TEXT;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE auth_requests DROP COLUMN login_hint;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE auth_requests DROP COLUMN max_age;
-- +goose StatementEnd
