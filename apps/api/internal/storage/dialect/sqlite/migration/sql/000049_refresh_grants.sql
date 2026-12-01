-- +goose Up
-- +goose StatementBegin
-- A grant a client renews with refresh tokens; see the postgres migration.
-- Times are unix nanos set in Go.
CREATE TABLE refresh_grants (
    project_id        TEXT    NOT NULL,
    id                TEXT    NOT NULL,
    token_id          TEXT    NOT NULL,
    previous_token_id TEXT,
    rotated_at        INTEGER,
    client_id         TEXT    NOT NULL,
    user_id           TEXT    NOT NULL,
    session_id        TEXT    NOT NULL,
    created_at        INTEGER NOT NULL,
    expires_at        INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_refresh_grants_id CHECK (id <> ''),
    CONSTRAINT chk_refresh_grants_token_id CHECK (token_id <> ''),
    CONSTRAINT fk_refresh_grants_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE,
    CONSTRAINT fk_refresh_grants_user
        FOREIGN KEY (project_id, user_id) REFERENCES users (project_id, id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_refresh_grants_session ON refresh_grants (project_id, session_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_refresh_grants_session;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS refresh_grants;
-- +goose StatementEnd
