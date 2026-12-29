-- +goose Up
-- See the postgres peer (000083_refresh_grant_key.sql).
-- +goose StatementBegin
ALTER TABLE refresh_grants ADD COLUMN key_thumbprint TEXT;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE refresh_grants DROP COLUMN key_thumbprint;
-- +goose StatementEnd
