-- +goose Up
-- See the postgres peer (000061_auth_request_resource.sql).
-- +goose StatementBegin
ALTER TABLE auth_requests ADD COLUMN resource TEXT;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE auth_requests DROP COLUMN resource;
-- +goose StatementEnd
