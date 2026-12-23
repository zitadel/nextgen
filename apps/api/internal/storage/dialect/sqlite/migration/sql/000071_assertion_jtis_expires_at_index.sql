-- +goose Up
-- See the postgres peer (000084_assertion_jtis_expires_at_index.sql).
-- +goose StatementBegin
CREATE INDEX idx_assertion_jtis_expires_at
    ON assertion_jtis (project_id, issuer, expires_at);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX idx_assertion_jtis_expires_at;
-- +goose StatementEnd
