-- +goose Up
-- ID-JAG moves from a team's trusted issuer to an identity provider
-- connection of protocol id_jag; see the postgres migration
-- (000074_idjag_connections.sql). scopes is a JSON array; times are unix
-- nanos set in Go, revoked_at NULL while the delegation is not revoked.

-- +goose StatementBegin
DROP TABLE IF EXISTS delegations;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS team_trusted_issuers;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE delegations (
    project_id        TEXT    NOT NULL,
    id                TEXT    NOT NULL,
    type              TEXT    NOT NULL,
    user_id           TEXT    NOT NULL,
    client_id         TEXT    NOT NULL,
    grantor           TEXT    NOT NULL,
    idp_connection_id TEXT    NOT NULL,
    resource          TEXT    NOT NULL,
    scopes            TEXT    NOT NULL,
    issuer            TEXT    NOT NULL,
    created_at        INTEGER NOT NULL,
    expires_at        INTEGER NOT NULL,
    revoked_at        INTEGER,
    revoked_reason    TEXT    NOT NULL DEFAULT '',
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_delegations_id CHECK (id <> ''),
    CONSTRAINT chk_delegations_type CHECK (type IN ('id_jag')),
    CONSTRAINT chk_delegations_client_id CHECK (client_id <> ''),
    CONSTRAINT fk_delegations_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE,
    CONSTRAINT fk_delegations_user
        FOREIGN KEY (project_id, user_id) REFERENCES users (project_id, id) ON DELETE CASCADE,
    CONSTRAINT fk_delegations_idp_connection
        FOREIGN KEY (project_id, idp_connection_id) REFERENCES idp_connections (project_id, id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_delegations_user ON delegations (project_id, user_id);
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX idx_delegations_client ON delegations (project_id, client_id);
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX idx_delegations_idp_connection ON delegations (project_id, idp_connection_id);
-- +goose StatementEnd

-- +goose Down
-- Back to the teams' trusted issuers, empty, as 000059 made them.
-- +goose StatementBegin
DROP TABLE IF EXISTS delegations;
-- +goose StatementEnd

-- Teams' trusted issuers and the delegations granted on their assertions;
-- see the postgres migration (000072_trusted_issuers_delegations.sql).
-- scopes is a JSON array; times are unix nanos set in Go, revoked_at NULL
-- while the delegation is not revoked.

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
CREATE UNIQUE INDEX uq_team_trusted_issuers_issuer ON team_trusted_issuers (project_id, issuer) WHERE enabled = 1;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE delegations (
    project_id     TEXT    NOT NULL,
    id             TEXT    NOT NULL,
    type           TEXT    NOT NULL,
    user_id        TEXT    NOT NULL,
    client_id      TEXT    NOT NULL,
    grantor        TEXT    NOT NULL,
    team_id        TEXT    NOT NULL,
    resource       TEXT    NOT NULL,
    scopes         TEXT    NOT NULL,
    issuer         TEXT    NOT NULL,
    created_at     INTEGER NOT NULL,
    expires_at     INTEGER NOT NULL,
    revoked_at     INTEGER,
    revoked_reason TEXT    NOT NULL DEFAULT '',
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_delegations_id CHECK (id <> ''),
    CONSTRAINT chk_delegations_type CHECK (type IN ('id_jag')),
    CONSTRAINT chk_delegations_client_id CHECK (client_id <> ''),
    CONSTRAINT fk_delegations_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE,
    CONSTRAINT fk_delegations_user
        FOREIGN KEY (project_id, user_id) REFERENCES users (project_id, id) ON DELETE CASCADE,
    CONSTRAINT fk_delegations_team
        FOREIGN KEY (project_id, team_id) REFERENCES teams (project_id, id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_delegations_user ON delegations (project_id, user_id);
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX idx_delegations_client ON delegations (project_id, client_id);
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX idx_delegations_team ON delegations (project_id, team_id, user_id);
-- +goose StatementEnd
