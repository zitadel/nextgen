-- +goose Up
-- See the postgres peer (000090_project_delete_indexes.sql).
-- +goose StatementBegin
CREATE INDEX idx_resource_scope_index_team
    ON resource_scope_index (project_id, team_id)
    WHERE team_id IS NOT NULL;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX idx_events_project_deleted
    ON events (project_id)
    WHERE event_type = 'project.deleted';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_events_project_deleted;
-- +goose StatementEnd
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_resource_scope_index_team;
-- +goose StatementEnd
