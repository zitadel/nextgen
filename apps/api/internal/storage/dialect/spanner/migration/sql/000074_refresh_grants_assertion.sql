-- +goose NO TRANSACTION
-- +goose Up
-- A grant given on an identity assertion; see the postgres peer
-- (000069_refresh_grants_assertion.sql). Spanner changes a column's
-- nullability with ALTER COLUMN; the check and the index that name the two
-- columns are dropped first and made again after.
-- +goose StatementBegin
ALTER TABLE refresh_grants DROP CONSTRAINT chk_refresh_grants_token_id
-- +goose StatementEnd
-- +goose StatementBegin
DROP INDEX idx_refresh_grants_session
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE refresh_grants ALTER COLUMN token_id STRING(MAX)
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE refresh_grants ALTER COLUMN session_id STRING(MAX)
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE refresh_grants ADD CONSTRAINT chk_refresh_grants_token_id CHECK (token_id <> '')
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX idx_refresh_grants_session ON refresh_grants (project_id, session_id)
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE refresh_grants ADD COLUMN assertion_issuer STRING(MAX)
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE refresh_grants ADD CONSTRAINT chk_refresh_grants_kind CHECK (
    (assertion_issuer IS NULL AND session_id IS NOT NULL AND token_id IS NOT NULL)
    OR (assertion_issuer IS NOT NULL AND assertion_issuer <> '' AND session_id IS NULL AND token_id IS NULL)
)
-- +goose StatementEnd
-- +goose StatementBegin
CREATE UNIQUE NULL_FILTERED INDEX uq_refresh_grants_assertion
    ON refresh_grants (project_id, user_id, client_id, assertion_issuer)
-- +goose StatementEnd

-- +goose Down
-- +goose NO TRANSACTION
-- +goose StatementBegin
DELETE FROM refresh_grants WHERE assertion_issuer IS NOT NULL
-- +goose StatementEnd
-- +goose StatementBegin
DROP INDEX IF EXISTS uq_refresh_grants_assertion
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE refresh_grants DROP CONSTRAINT chk_refresh_grants_kind
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE refresh_grants DROP COLUMN assertion_issuer
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE refresh_grants DROP CONSTRAINT chk_refresh_grants_token_id
-- +goose StatementEnd
-- +goose StatementBegin
DROP INDEX idx_refresh_grants_session
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE refresh_grants ALTER COLUMN token_id STRING(MAX) NOT NULL
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE refresh_grants ALTER COLUMN session_id STRING(MAX) NOT NULL
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE refresh_grants ADD CONSTRAINT chk_refresh_grants_token_id CHECK (token_id <> '')
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX idx_refresh_grants_session ON refresh_grants (project_id, session_id)
-- +goose StatementEnd
