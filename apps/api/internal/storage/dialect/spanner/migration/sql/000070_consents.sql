-- +goose NO TRANSACTION
-- +goose Up
-- +goose StatementBegin
-- What a person consented to a client doing with an API; see the postgres
-- migration (000064_consents.sql).
CREATE TABLE consents (
    project_id    STRING(MAX)        NOT NULL,
    id            STRING(MAX)        NOT NULL,
    user_id       STRING(MAX)        NOT NULL,
    client_id     STRING(MAX)        NOT NULL,
    resource      STRING(MAX)        NOT NULL,
    scopes          ARRAY<STRING(MAX)> NOT NULL,
    declined_scopes ARRAY<STRING(MAX)> NOT NULL,
    client_digest STRING(MAX)        NOT NULL,
    session_id    STRING(MAX)        NOT NULL,
    created_at    TIMESTAMP          NOT NULL DEFAULT (CURRENT_TIMESTAMP()),
    updated_at    TIMESTAMP          NOT NULL DEFAULT (CURRENT_TIMESTAMP()),
    expires_at    TIMESTAMP          NOT NULL,
    CONSTRAINT chk_consents_id CHECK (id <> ''),
    CONSTRAINT chk_consents_client_id CHECK (client_id <> ''),
    CONSTRAINT fk_consents_project
        FOREIGN KEY (project_id)
        REFERENCES projects (id)
        ON DELETE CASCADE,
    CONSTRAINT fk_consents_user
        FOREIGN KEY (project_id, user_id)
        REFERENCES users (project_id, id)
        ON DELETE CASCADE,
) PRIMARY KEY (project_id, id)
-- +goose StatementEnd

-- +goose StatementBegin
CREATE UNIQUE INDEX uq_consents_user_client_resource ON consents (project_id, user_id, client_id, resource)
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_refresh_grants_user_client ON refresh_grants (project_id, user_id, client_id)
-- +goose StatementEnd

-- +goose Down
-- +goose NO TRANSACTION
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_refresh_grants_user_client
-- +goose StatementEnd
-- +goose StatementBegin
DROP INDEX IF EXISTS uq_consents_user_client_resource
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS consents
-- +goose StatementEnd
