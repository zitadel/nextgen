-- +goose Up
-- See the postgres migration 000078_platform_project_roles.sql.
-- +goose StatementBegin
UPDATE authz_assignments
SET revoked_at = CAST(strftime('%s','now') AS INTEGER) * 1000000000,
    updated_at = CAST(strftime('%s','now') AS INTEGER) * 1000000000
WHERE catalog_id = 'cat_sys_1' AND object_type = 'project'
  AND project_id = 'proj_platform' AND revoked_at IS NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
SELECT 1;
-- +goose StatementEnd
