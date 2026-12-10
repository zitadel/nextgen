-- +goose Up
-- See the postgres peer (000072_login_config_version.sql).

-- +goose StatementBegin
ALTER TABLE sessions ADD COLUMN login_config_version TEXT;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE refresh_grants ADD COLUMN login_config_version TEXT;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX idx_sessions_login_config_version ON sessions (project_id, login_config_version) WHERE login_config_version IS NOT NULL;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX idx_refresh_grants_login_config_version ON refresh_grants (project_id, login_config_version) WHERE login_config_version IS NOT NULL;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX idx_auth_attempts_release ON auth_attempts (project_id, release_id) WHERE release_id IS NOT NULL;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX idx_auth_requests_release ON auth_requests (project_id, release_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_auth_requests_release;
-- +goose StatementEnd
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_auth_attempts_release;
-- +goose StatementEnd
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_refresh_grants_login_config_version;
-- +goose StatementEnd
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_sessions_login_config_version;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE refresh_grants DROP COLUMN login_config_version;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE sessions DROP COLUMN login_config_version;
-- +goose StatementEnd
