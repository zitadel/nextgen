-- +goose NO TRANSACTION
-- +goose Up
-- The identity assertions the token endpoint accepted; see the postgres peer
-- (000070_assertion_jtis.sql).
-- +goose StatementBegin
CREATE TABLE assertion_jtis (
    project_id STRING(MAX) NOT NULL,
    issuer     STRING(MAX) NOT NULL,
    jti_hash   STRING(64)  NOT NULL,
    expires_at TIMESTAMP   NOT NULL,
    CONSTRAINT chk_assertion_jtis_issuer CHECK (issuer <> ''),
    CONSTRAINT chk_assertion_jtis_jti_hash CHECK (CHAR_LENGTH(jti_hash) = 64),
    CONSTRAINT fk_assertion_jtis_project
        FOREIGN KEY (project_id)
        REFERENCES projects (id)
        ON DELETE CASCADE,
) PRIMARY KEY (project_id, issuer, jti_hash)
-- +goose StatementEnd

-- +goose Down
-- +goose NO TRANSACTION
-- +goose StatementBegin
DROP TABLE IF EXISTS assertion_jtis
-- +goose StatementEnd
