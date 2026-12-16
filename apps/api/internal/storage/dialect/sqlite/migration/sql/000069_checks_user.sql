-- +goose Up
-- Removing a passkey deletes the auth attempts of its user, which only the
-- user check of an attempt names.
CREATE INDEX idx_checks_user
    ON checks (project_id, type, json_extract(factor_payload, '$.UserID'))
    WHERE auth_attempt_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_checks_user;
