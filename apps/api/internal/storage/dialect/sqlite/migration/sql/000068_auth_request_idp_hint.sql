-- +goose Up
-- See the postgres peer (000081_auth_request_idp_hint.sql).
-- +goose StatementBegin
ALTER TABLE auth_requests ADD COLUMN idp_hint TEXT;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE auth_requests DROP COLUMN idp_hint;
-- +goose StatementEnd
