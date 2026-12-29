-- +goose Up
-- See the postgres peer (000091_team_names_not_unique.sql).
-- +goose StatementBegin
DROP INDEX idx_teams_project_name;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE UNIQUE INDEX idx_teams_project_name ON teams (project_id, name_lower);
-- +goose StatementEnd
