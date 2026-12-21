-- +goose Up
-- See the postgres migration 000086_project_registry_unclaimed.sql.

-- +goose StatementBegin
CREATE INDEX project_registry_unclaimed
    ON project_registry (cell_id, created_at, project_id)
    WHERE holding_team_id IS NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS project_registry_unclaimed;
-- +goose StatementEnd
