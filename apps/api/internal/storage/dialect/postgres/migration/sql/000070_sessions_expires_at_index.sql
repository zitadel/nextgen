-- +goose NO TRANSACTION
-- +goose Up
-- sessions.gc deletes WHERE expires_at < now ORDER BY expires_at, id LIMIT n.
-- Without an index the reaper scans and sorts the all-tenant sessions table
-- on every run. CONCURRENTLY: sessions is a hot write path (see 000019).
-- DROP before CREATE so a rerun after a failed CONCURRENTLY build converges.

DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_sessions_expires_at;
CREATE INDEX CONCURRENTLY idx_sessions_expires_at
    ON zitadel_nextgen.sessions (expires_at, id);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_sessions_expires_at;
