-- +goose NO TRANSACTION
-- +goose Up
-- sessions.gc deletes WHERE expires_at < now ORDER BY expires_at, id LIMIT n.
-- expires_at is a STORED generated column; Spanner can index it. See the
-- postgres peer (000069_sessions_expires_at_index.sql).

-- +goose StatementBegin
CREATE INDEX idx_sessions_expires_at
    ON sessions (expires_at, id)
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_sessions_expires_at
-- +goose StatementEnd
