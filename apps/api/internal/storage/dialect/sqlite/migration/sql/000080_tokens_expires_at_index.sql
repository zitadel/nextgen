-- +goose Up
-- See the postgres peer (000093_tokens_expires_at_index.sql).
-- +goose StatementBegin
CREATE INDEX idx_tokens_expires_at ON tokens (expires_at)
    WHERE expires_at IS NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX idx_tokens_expires_at;
-- +goose StatementEnd
