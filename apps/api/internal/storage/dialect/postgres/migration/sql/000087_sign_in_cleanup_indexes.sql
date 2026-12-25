-- +goose NO TRANSACTION
-- +goose Up
-- sessions.gc deletes expired authorization requests and refresh grants
-- WHERE expires_at < t ORDER BY expires_at LIMIT n, over all projects, and
-- deleting a user agent looks for sessions that still name it.
-- CONCURRENTLY: every sign-in writes these tables (see 000019).
-- DROP before CREATE so a rerun after a failed CONCURRENTLY build converges.

DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_auth_requests_expires_at;
CREATE INDEX CONCURRENTLY idx_auth_requests_expires_at
    ON zitadel_nextgen.auth_requests (expires_at);

DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_refresh_grants_expires_at;
CREATE INDEX CONCURRENTLY idx_refresh_grants_expires_at
    ON zitadel_nextgen.refresh_grants (expires_at);

DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_sessions_user_agent;
CREATE INDEX CONCURRENTLY idx_sessions_user_agent
    ON zitadel_nextgen.sessions (project_id, user_agent_id)
    WHERE user_agent_id IS NOT NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_sessions_user_agent;
DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_refresh_grants_expires_at;
DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_auth_requests_expires_at;
