-- +goose Up
-- See the postgres peer (000063_auth_request_prompt.sql). prompt is a JSON
-- array of strings, as scopes is.
-- +goose StatementBegin
ALTER TABLE auth_requests ADD COLUMN prompt TEXT;
-- +goose StatementEnd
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
-- +goose StatementBegin
ALTER TABLE auth_requests DROP COLUMN prompt;
-- +goose StatementEnd
