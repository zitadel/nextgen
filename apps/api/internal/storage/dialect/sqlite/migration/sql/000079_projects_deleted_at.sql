-- +goose Up
-- See the postgres peer (000092_projects_deleted_at.sql).
-- +goose StatementBegin
ALTER TABLE projects ADD COLUMN deleted_at INTEGER;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX idx_projects_deleted
    ON projects (deleted_at)
    WHERE deleted_at IS NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_projects_deleted;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE projects DROP COLUMN deleted_at;
-- +goose StatementEnd
