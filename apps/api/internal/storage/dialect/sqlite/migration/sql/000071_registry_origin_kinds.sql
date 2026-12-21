-- +goose Up
-- See the postgres migration 000082_registry_origin_kinds.sql.
-- +goose StatementBegin
ALTER TABLE project_registry ADD COLUMN origin_kinds TEXT NOT NULL DEFAULT ('[]');
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE project_registry DROP COLUMN origin_kinds;
-- +goose StatementEnd
