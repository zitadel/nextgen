-- +goose NO TRANSACTION
-- +goose Up
-- deleteProject marks the project and answers; the projects.purge job deletes
-- its rows afterwards. A marked project is unknown to every read of projects.
-- CONCURRENTLY: requests read and write the table (see 000034).
-- IF NOT EXISTS and DROP before CREATE, so a rerun after a failed build
-- converges.
ALTER TABLE zitadel_nextgen.projects ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_projects_deleted;
CREATE INDEX CONCURRENTLY idx_projects_deleted
    ON zitadel_nextgen.projects (deleted_at)
    WHERE deleted_at IS NOT NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_projects_deleted;
ALTER TABLE zitadel_nextgen.projects DROP COLUMN IF EXISTS deleted_at;
