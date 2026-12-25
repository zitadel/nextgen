-- +goose Up
-- See the postgres peer (000085_auth_requests_expires_at_index.sql).
-- +goose StatementBegin
CREATE INDEX idx_auth_requests_expires_at
    ON auth_requests (project_id, expires_at);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX idx_auth_requests_expires_at;
-- +goose StatementEnd
