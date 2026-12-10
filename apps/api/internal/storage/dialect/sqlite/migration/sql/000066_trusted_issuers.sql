-- +goose Up
-- A team's trusted issuer and the identity assertions accepted; see the
-- postgres migration (000079_trusted_issuers.sql). Times are unix nanos set
-- in Go.
-- +goose StatementBegin
CREATE TABLE team_trusted_issuers (
    project_id  TEXT    NOT NULL,
    team_id     TEXT    NOT NULL,
    issuer      TEXT    NOT NULL,
    enabled     INTEGER NOT NULL,
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL,
    PRIMARY KEY (project_id, team_id),
    CONSTRAINT chk_team_trusted_issuers_issuer CHECK (issuer <> ''),
    CONSTRAINT fk_team_trusted_issuers_team
        FOREIGN KEY (project_id, team_id) REFERENCES teams (project_id, id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE UNIQUE INDEX uq_team_trusted_issuers_issuer ON team_trusted_issuers (project_id, issuer);
-- +goose StatementEnd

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

-- +goose StatementBegin
CREATE INDEX idx_delegations_issuer ON delegations (project_id, issuer) WHERE issuer <> '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_delegations_issuer;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS assertion_jtis;
-- +goose StatementEnd
-- +goose StatementBegin
DROP INDEX IF EXISTS uq_team_trusted_issuers_issuer;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS team_trusted_issuers;
-- +goose StatementEnd
