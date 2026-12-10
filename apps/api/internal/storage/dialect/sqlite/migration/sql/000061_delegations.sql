-- +goose Up
-- A client's authority to act for a user; see the postgres migration
-- (000074_delegations.sql). scopes is a JSON array; times are unix nanos set
-- in Go, revoked_at NULL while the delegation is not revoked.

-- +goose StatementBegin
CREATE TABLE delegations (
    project_id     TEXT    NOT NULL,
    id             TEXT    NOT NULL,
    type           TEXT    NOT NULL,
    user_id        TEXT    NOT NULL,
    client_id      TEXT    NOT NULL,
    grantor        TEXT    NOT NULL,
    parent_id      TEXT    NOT NULL,
    resource       TEXT    NOT NULL,
    scopes         TEXT    NOT NULL,
    session_id     TEXT    NOT NULL,
    created_at     INTEGER NOT NULL,
    expires_at     INTEGER NOT NULL,
    revoked_at     INTEGER,
    revoked_reason TEXT    NOT NULL DEFAULT '',
    login_config_version TEXT NOT NULL DEFAULT '',
    issuer         TEXT    NOT NULL DEFAULT '',
    idp_id         TEXT    NOT NULL DEFAULT '',
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_delegations_id CHECK (id <> ''),
    CONSTRAINT chk_delegations_type CHECK (type IN ('consent', 'exchange', 'id_jag')),
    CONSTRAINT chk_delegations_client_id CHECK (client_id <> ''),
    CONSTRAINT fk_delegations_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE,
    CONSTRAINT fk_delegations_user
        FOREIGN KEY (project_id, user_id) REFERENCES users (project_id, id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_delegations_parent ON delegations (project_id, parent_id);
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX idx_delegations_user ON delegations (project_id, user_id, id);
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX idx_delegations_client ON delegations (project_id, client_id, id);
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX idx_delegations_login_config_version ON delegations (project_id, login_config_version)
    WHERE login_config_version <> '';
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE consents ADD COLUMN delegation_id TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE consents DROP COLUMN delegation_id;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS delegations;
-- +goose StatementEnd
