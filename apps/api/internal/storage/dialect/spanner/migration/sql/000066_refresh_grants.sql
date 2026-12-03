-- +goose NO TRANSACTION
-- +goose Up
-- +goose StatementBegin
-- A grant a client renews with refresh tokens; see the postgres migration.
CREATE TABLE refresh_grants (
    project_id        STRING(MAX) NOT NULL,
    id                STRING(MAX) NOT NULL,
    token_id          STRING(MAX) NOT NULL,
    previous_token_id STRING(MAX),
    rotated_at        TIMESTAMP,
    client_id         STRING(MAX) NOT NULL,
    user_id           STRING(MAX) NOT NULL,
    session_id        STRING(MAX) NOT NULL,
    created_at        TIMESTAMP   NOT NULL DEFAULT (CURRENT_TIMESTAMP()),
    expires_at        TIMESTAMP   NOT NULL,
    CONSTRAINT chk_refresh_grants_id CHECK (id <> ''),
    CONSTRAINT chk_refresh_grants_token_id CHECK (token_id <> ''),
    CONSTRAINT fk_refresh_grants_project
        FOREIGN KEY (project_id)
        REFERENCES projects (id)
        ON DELETE CASCADE,
    CONSTRAINT fk_refresh_grants_user
        FOREIGN KEY (project_id, user_id)
        REFERENCES users (project_id, id)
        ON DELETE CASCADE,
) PRIMARY KEY (project_id, id)
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_refresh_grants_session ON refresh_grants (project_id, session_id)
-- +goose StatementEnd

-- +goose Down
-- +goose NO TRANSACTION
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_refresh_grants_session
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS refresh_grants
-- +goose StatementEnd
