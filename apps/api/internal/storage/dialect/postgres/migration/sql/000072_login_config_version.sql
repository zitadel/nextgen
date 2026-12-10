-- +goose Up
-- The login config version (the live release) a session was signed in under
-- and a refresh grant was given under. Undoing a version that let more in
-- ends what it issued (agent-authority.md §7). NULL for what no login config
-- issued: an anonymous shell, a project token. No backfill (pre-1.x).
ALTER TABLE zitadel_nextgen.sessions ADD COLUMN login_config_version TEXT COLLATE "C";
ALTER TABLE zitadel_nextgen.refresh_grants ADD COLUMN login_config_version TEXT COLLATE "C";

CREATE INDEX idx_sessions_login_config_version
    ON zitadel_nextgen.sessions (project_id, login_config_version)
    WHERE login_config_version IS NOT NULL;
CREATE INDEX idx_refresh_grants_login_config_version
    ON zitadel_nextgen.refresh_grants (project_id, login_config_version)
    WHERE login_config_version IS NOT NULL;
CREATE INDEX idx_auth_attempts_release
    ON zitadel_nextgen.auth_attempts (project_id, release_id)
    WHERE release_id IS NOT NULL;
CREATE INDEX idx_auth_requests_release
    ON zitadel_nextgen.auth_requests (project_id, release_id);

-- +goose Down
DROP INDEX IF EXISTS zitadel_nextgen.idx_auth_requests_release;
DROP INDEX IF EXISTS zitadel_nextgen.idx_auth_attempts_release;
DROP INDEX IF EXISTS zitadel_nextgen.idx_refresh_grants_login_config_version;
DROP INDEX IF EXISTS zitadel_nextgen.idx_sessions_login_config_version;
ALTER TABLE zitadel_nextgen.refresh_grants DROP COLUMN IF EXISTS login_config_version;
ALTER TABLE zitadel_nextgen.sessions DROP COLUMN IF EXISTS login_config_version;
