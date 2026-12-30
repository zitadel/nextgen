-- +goose Up
-- See the postgres peer (000089_project_link_target.sql).
-- +goose StatementBegin
ALTER TABLE projects ADD COLUMN link_target TEXT;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE projects DROP COLUMN link_target;
-- +goose StatementEnd
