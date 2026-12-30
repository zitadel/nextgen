-- +goose NO TRANSACTION
-- +goose Up
-- sessions.gc deletes WHERE created_at < an hour ago ORDER BY created_at LIMIT n.
-- Without an index it scans and sorts the all-tenant auth_attempts table on
-- every run. CONCURRENTLY: every sign-in writes the table (see 000070).
-- DROP before CREATE so a rerun after a failed CONCURRENTLY build converges.

DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_auth_attempts_created_at;
CREATE INDEX CONCURRENTLY idx_auth_attempts_created_at
    ON zitadel_nextgen.auth_attempts (created_at);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_auth_attempts_created_at;
