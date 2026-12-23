-- +goose Up
-- sessions.gc deletes WHERE created_at < an hour ago ORDER BY created_at LIMIT n.
-- See the postgres peer (000086_auth_attempts_created_at_index.sql).

-- +goose StatementBegin
CREATE INDEX idx_auth_attempts_created_at ON auth_attempts (created_at);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_auth_attempts_created_at;
-- +goose StatementEnd
