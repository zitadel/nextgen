-- +goose Up
-- GetEarliestTeamMembership queries WHERE project_id = ? AND user_id = ?
-- ORDER BY created_at ASC, team_id ASC LIMIT 1. See Postgres 000076.

-- +goose StatementBegin
CREATE INDEX idx_team_memberships_user_created ON team_memberships (project_id, user_id, created_at, team_id);
DROP INDEX IF EXISTS idx_team_memberships_user;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE INDEX idx_team_memberships_user ON team_memberships (project_id, user_id);
DROP INDEX IF EXISTS idx_team_memberships_user_created;
-- +goose StatementEnd
