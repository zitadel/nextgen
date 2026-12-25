-- +goose Up
-- See the postgres peer (000087_sign_in_cleanup_indexes.sql).
-- +goose StatementBegin
CREATE INDEX idx_auth_requests_expires_at ON auth_requests (expires_at);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_refresh_grants_expires_at ON refresh_grants (expires_at);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_sessions_user_agent ON sessions (project_id, user_agent_id)
    WHERE user_agent_id IS NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX idx_sessions_user_agent;
-- +goose StatementEnd

-- +goose StatementBegin
DROP INDEX idx_refresh_grants_expires_at;
-- +goose StatementEnd

-- +goose StatementBegin
DROP INDEX idx_auth_requests_expires_at;
-- +goose StatementEnd
