-- +goose NO TRANSACTION
-- +goose Up
-- Deleting a project deletes its teams, and each team's cascade looks its
-- rows up by (project_id, team_id): without an index on both, every team reads
-- all the scope rows of its project.
-- The event shipper asks on every tick which deleted projects it still has
-- events of, over all projects, and few events are project.deleted.
-- CONCURRENTLY: requests write both tables (see 000034).
-- DROP before CREATE so a rerun after a failed CONCURRENTLY build converges.

DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_resource_scope_index_team;
CREATE INDEX CONCURRENTLY idx_resource_scope_index_team
    ON zitadel_nextgen.resource_scope_index (project_id, team_id)
    WHERE team_id IS NOT NULL;

DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_events_project_deleted;
CREATE INDEX CONCURRENTLY idx_events_project_deleted
    ON zitadel_nextgen.events (project_id)
    WHERE event_type = 'project.deleted';

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_events_project_deleted;
DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_resource_scope_index_team;
