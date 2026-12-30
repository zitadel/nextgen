-- +goose NO TRANSACTION
-- +goose Up
-- The event shipper asks on every tick which deleted projects it still has
-- events of, over all projects, and few events are project.deleted.
-- CONCURRENTLY: requests write the table (see 000034).
-- DROP before CREATE so a rerun after a failed CONCURRENTLY build converges.

DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_events_project_deleted;
CREATE INDEX CONCURRENTLY idx_events_project_deleted
    ON zitadel_nextgen.events (project_id)
    WHERE event_type = 'project.deleted';

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_events_project_deleted;
