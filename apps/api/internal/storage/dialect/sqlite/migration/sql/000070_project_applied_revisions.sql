-- +goose Up
-- See the postgres migration 000083_project_applied_revisions.sql.
-- +goose StatementBegin
ALTER TABLE projects ADD COLUMN applied_revisions TEXT NOT NULL DEFAULT '[]';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE projects DROP COLUMN applied_revisions;
-- +goose StatementEnd
