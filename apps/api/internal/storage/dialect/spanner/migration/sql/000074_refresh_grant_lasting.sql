-- +goose NO TRANSACTION
-- +goose Up
-- See the postgres peer (000069_refresh_grant_lasting.sql).
-- +goose StatementBegin
ALTER TABLE refresh_grants ADD COLUMN lasting BOOL NOT NULL DEFAULT (FALSE)
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE refresh_grants DROP COLUMN lasting
-- +goose StatementEnd
