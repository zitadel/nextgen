-- +goose NO TRANSACTION
-- +goose Up
-- A person's tokens, for the delete that ends their personal access tokens
-- when their password is set (ADR 095 §3): the delete forces this index, so
-- it locks that person's rows and not the project's other tokens. The
-- foreign key to users has a managed index on the same columns, which a
-- statement cannot name. Postgres and SQLite have idx_tokens_user already.
-- +goose StatementBegin
CREATE INDEX idx_tokens_user ON tokens (project_id, user_id)
-- +goose StatementEnd

-- +goose Down
-- +goose NO TRANSACTION
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_tokens_user
-- +goose StatementEnd
