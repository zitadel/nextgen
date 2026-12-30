-- +goose Up
-- See the postgres peer (000090_project_delete_indexes.sql).
-- +goose StatementBegin
CREATE INDEX idx_events_project_deleted
    ON events (project_id)
    WHERE event_type = 'project.deleted';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_events_project_deleted;
-- +goose StatementEnd
