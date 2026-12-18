-- +goose NO TRANSACTION
-- +goose Up
-- Removing a passkey deletes the auth attempts of its user, which only the
-- user check of an attempt names. CONCURRENTLY: checks is a hot write path.
-- DROP before CREATE so a rerun after a failed CONCURRENTLY build converges.

DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.checks_user;
CREATE INDEX CONCURRENTLY checks_user
    ON zitadel_nextgen.checks (project_id, type, (factor_payload->>'UserID'))
    WHERE auth_attempt_id IS NOT NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS zitadel_nextgen.checks_user;
