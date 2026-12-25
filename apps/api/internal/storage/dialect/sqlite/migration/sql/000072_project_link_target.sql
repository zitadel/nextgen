-- +goose Up
-- See the postgres peer (000085_project_link_target.sql).
-- +goose StatementBegin
ALTER TABLE projects ADD COLUMN link_target_origin TEXT;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE projects ADD COLUMN link_target_path TEXT;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE projects DROP COLUMN link_target_path;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE projects DROP COLUMN link_target_origin;
-- +goose StatementEnd
