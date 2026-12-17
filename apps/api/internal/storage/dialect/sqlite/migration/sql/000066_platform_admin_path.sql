-- +goose Up
-- See the postgres migration 000079_platform_admin_path.sql.
-- +goose StatementBegin
UPDATE events
SET metadata = json_set(metadata, '$.authorization.path', 'platform_admin')
WHERE json_extract(metadata, '$.authorization.path') = 'platform_operator';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE events
SET metadata = json_set(metadata, '$.authorization.path', 'platform_operator')
WHERE json_extract(metadata, '$.authorization.path') = 'platform_admin';
-- +goose StatementEnd
