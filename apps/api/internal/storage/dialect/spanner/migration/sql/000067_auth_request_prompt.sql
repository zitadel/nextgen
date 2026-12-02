-- +goose NO TRANSACTION
-- +goose Up
-- See the postgres peer (000063_auth_request_prompt.sql).
-- +goose StatementBegin
ALTER TABLE auth_requests ADD COLUMN prompt ARRAY<STRING(MAX)>
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE auth_requests ADD COLUMN max_age INT64
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE auth_requests ADD COLUMN login_hint STRING(MAX)
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE auth_requests DROP COLUMN login_hint
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE auth_requests DROP COLUMN max_age
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE auth_requests DROP COLUMN prompt
-- +goose StatementEnd
