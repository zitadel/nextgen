-- +goose Up
-- See the postgres peer (000069_release_retention.sql). retained_deployments is JSON text.
-- +goose StatementBegin
ALTER TABLE releases ADD COLUMN retention_keep INTEGER;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE deployment_origins ADD COLUMN retained_deployments TEXT;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE deployment_origins DROP COLUMN retained_deployments;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE releases DROP COLUMN retention_keep;
-- +goose StatementEnd
