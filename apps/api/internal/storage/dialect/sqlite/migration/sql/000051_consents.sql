-- +goose Up
-- +goose StatementBegin
-- What a person consented to a client doing with an API; see the postgres
-- migration (000064_consents.sql). scopes and declined_scopes are JSON
-- arrays; times are unix
-- nanos set in Go.
CREATE TABLE consents (
    project_id    TEXT    NOT NULL,
    id            TEXT    NOT NULL,
    user_id       TEXT    NOT NULL,
    client_id     TEXT    NOT NULL,
    resource      TEXT    NOT NULL,
    scopes          TEXT    NOT NULL,
    declined_scopes TEXT    NOT NULL,
    client_digest TEXT    NOT NULL,
    session_id    TEXT    NOT NULL,
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL,
    expires_at    INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_consents_id CHECK (id <> ''),
    CONSTRAINT chk_consents_client_id CHECK (client_id <> ''),
    CONSTRAINT fk_consents_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE,
    CONSTRAINT fk_consents_user
        FOREIGN KEY (project_id, user_id) REFERENCES users (project_id, id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE UNIQUE INDEX uq_consents_user_client_resource ON consents (project_id, user_id, client_id, resource);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_refresh_grants_user_client ON refresh_grants (project_id, user_id, client_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_refresh_grants_user_client;
-- +goose StatementEnd
-- +goose StatementBegin
DROP INDEX IF EXISTS uq_consents_user_client_resource;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS consents;
-- +goose StatementEnd
