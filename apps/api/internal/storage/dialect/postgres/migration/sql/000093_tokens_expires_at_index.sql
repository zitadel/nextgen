-- +goose NO TRANSACTION
-- +goose Up
-- sessions.gc deletes expired tokens WHERE expires_at < t ORDER BY expires_at
-- LIMIT n, over all projects. Project secrets have no expiry and stay out.
-- CONCURRENTLY: every sign-in writes this table (see 000019).
-- DROP before CREATE so a rerun after a failed CONCURRENTLY build converges.

DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_tokens_expires_at;
CREATE INDEX CONCURRENTLY idx_tokens_expires_at
    ON zitadel_nextgen.tokens (expires_at)
    WHERE expires_at IS NOT NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.idx_tokens_expires_at;
