-- +goose NO TRANSACTION
-- +goose Up
-- See the postgres peer (000061_release_pinning.sql).
-- +goose StatementBegin
ALTER TABLE releases ADD COLUMN pinning_keep INT64
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE deployment_origins ADD COLUMN pin_list JSON
-- +goose StatementEnd

-- +goose Down
-- +goose NO TRANSACTION
-- +goose StatementBegin
ALTER TABLE deployment_origins DROP COLUMN pin_list
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE releases DROP COLUMN pinning_keep
-- +goose StatementEnd
