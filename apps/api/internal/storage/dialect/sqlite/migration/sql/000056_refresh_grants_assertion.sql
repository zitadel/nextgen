-- +goose Up
-- A grant given on an identity assertion; see the postgres peer
-- (000069_refresh_grants_assertion.sql). SQLite cannot drop a NOT NULL or add
-- a CHECK to a table, so the table is rebuilt.
-- +goose StatementBegin
CREATE TABLE refresh_grants_assertion (
    project_id        TEXT    NOT NULL,
    id                TEXT    NOT NULL,
    token_id          TEXT,
    previous_token_id TEXT,
    rotated_at        INTEGER,
    client_id         TEXT    NOT NULL,
    user_id           TEXT    NOT NULL,
    session_id        TEXT,
    created_at        INTEGER NOT NULL,
    expires_at        INTEGER NOT NULL,
    assertion_issuer  TEXT,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_refresh_grants_id CHECK (id <> ''),
    CONSTRAINT chk_refresh_grants_token_id CHECK (token_id <> ''),
    CONSTRAINT chk_refresh_grants_kind CHECK (
        (assertion_issuer IS NULL AND session_id IS NOT NULL AND token_id IS NOT NULL)
        OR (assertion_issuer IS NOT NULL AND assertion_issuer <> '' AND session_id IS NULL AND token_id IS NULL)
    ),
    CONSTRAINT fk_refresh_grants_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE,
    CONSTRAINT fk_refresh_grants_user
        FOREIGN KEY (project_id, user_id) REFERENCES users (project_id, id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO refresh_grants_assertion
    (project_id, id, token_id, previous_token_id, rotated_at, client_id, user_id, session_id, created_at, expires_at)
SELECT project_id, id, token_id, previous_token_id, rotated_at, client_id, user_id, session_id, created_at, expires_at
FROM refresh_grants;
-- +goose StatementEnd

-- +goose StatementBegin
DROP TABLE refresh_grants;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE refresh_grants_assertion RENAME TO refresh_grants;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_refresh_grants_session ON refresh_grants (project_id, session_id);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_refresh_grants_user_client ON refresh_grants (project_id, user_id, client_id);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE UNIQUE INDEX uq_refresh_grants_assertion
    ON refresh_grants (project_id, user_id, client_id, assertion_issuer)
    WHERE assertion_issuer IS NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE TABLE refresh_grants_session (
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
INSERT INTO refresh_grants_session
    (project_id, id, token_id, previous_token_id, rotated_at, client_id, user_id, session_id, created_at, expires_at)
SELECT project_id, id, token_id, previous_token_id, rotated_at, client_id, user_id, session_id, created_at, expires_at
FROM refresh_grants
WHERE assertion_issuer IS NULL;
-- +goose StatementEnd

-- +goose StatementBegin
DROP TABLE refresh_grants;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE refresh_grants_session RENAME TO refresh_grants;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_refresh_grants_session ON refresh_grants (project_id, session_id);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_refresh_grants_user_client ON refresh_grants (project_id, user_id, client_id);
-- +goose StatementEnd
