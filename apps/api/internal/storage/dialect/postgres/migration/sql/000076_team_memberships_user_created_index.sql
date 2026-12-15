-- +goose NO TRANSACTION
-- +goose Up
-- GetEarliestTeamMembership queries WHERE project_id = $1 AND user_id = $2
-- ORDER BY created_at ASC, team_id ASC LIMIT 1. Extending idx_team_memberships_user
-- to (project_id, user_id, created_at, team_id) serves both (project_id, user_id)
-- lookups and earliest-membership lookups via an ordered top-1 scan without sorting.
DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_team_memberships_user_created;
CREATE INDEX CONCURRENTLY idx_team_memberships_user_created
    ON zitadel_nextgen.team_memberships (project_id, user_id, created_at, team_id);
DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_team_memberships_user;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_team_memberships_user;
CREATE INDEX CONCURRENTLY idx_team_memberships_user
    ON zitadel_nextgen.team_memberships (project_id, user_id);
DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_team_memberships_user_created;
