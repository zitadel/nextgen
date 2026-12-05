-- +goose Up
-- The identity assertions the token endpoint accepted; see the postgres peer
-- (000070_assertion_jtis.sql). Times are unix nanos set in Go.
-- +goose StatementBegin
CREATE TABLE assertion_jtis (
    project_id TEXT    NOT NULL,
    issuer     TEXT    NOT NULL,
    jti_hash   TEXT    NOT NULL,
    expires_at INTEGER NOT NULL,
    PRIMARY KEY (project_id, issuer, jti_hash),
    CONSTRAINT chk_assertion_jtis_issuer CHECK (issuer <> ''),
    CONSTRAINT chk_assertion_jtis_jti_hash CHECK (length(jti_hash) = 64),
    CONSTRAINT fk_assertion_jtis_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS assertion_jtis;
-- +goose StatementEnd
