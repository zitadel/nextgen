-- +goose Up
-- See the postgres peer (000061_release_pinning.sql). pin_list is JSON text.
-- +goose StatementBegin
ALTER TABLE releases ADD COLUMN pinning_keep INTEGER;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE deployment_origins ADD COLUMN pin_list TEXT;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE deployment_origins DROP COLUMN pin_list;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE releases DROP COLUMN pinning_keep;
-- +goose StatementEnd
