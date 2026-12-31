-- +goose NO TRANSACTION
-- +goose Up
-- Serves the default order of POST /users/query, newest first with id as the
-- tiebreaker. Without it every page reads and sorts all users of the project.
-- SQLite has no peer: without statistics its planner prefers this order over
-- the lookup of a unique attribute, and walks every user to find one.
-- CONCURRENTLY: requests write the table (see 000034).
-- DROP before CREATE so a rerun after a failed CONCURRENTLY build converges.

DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_users_created_at;
CREATE INDEX CONCURRENTLY idx_users_created_at
    ON zitadel_nextgen.users (project_id, created_at, id);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_users_created_at;
