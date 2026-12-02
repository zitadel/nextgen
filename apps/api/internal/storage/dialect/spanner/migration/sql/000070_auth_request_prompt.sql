-- +goose NO TRANSACTION
-- +goose Up
-- See the postgres peer (000065_auth_request_prompt.sql).
-- +goose StatementBegin
ALTER TABLE auth_requests ADD COLUMN prompt STRING(MAX)
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE auth_requests DROP COLUMN prompt
-- +goose StatementEnd
