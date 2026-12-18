-- +goose Up
-- See the postgres migration 000082_logins.sql.
-- +goose StatementBegin
CREATE TABLE logins (
    project_id  TEXT    NOT NULL,
    slug        TEXT    NOT NULL,
    name        TEXT    NOT NULL,
    created_at  INTEGER NOT NULL,
    PRIMARY KEY (project_id, slug),
    CONSTRAINT chk_logins_slug CHECK (slug <> ''),
    CONSTRAINT fk_logins_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE login_versions (
    project_id    TEXT    NOT NULL,
    id            TEXT    NOT NULL,
    login         TEXT    NOT NULL,
    release_id    TEXT    NOT NULL,
    deployment_id TEXT    NOT NULL,
    created_at    INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_login_versions_id CHECK (id <> ''),
    CONSTRAINT fk_login_versions_login
        FOREIGN KEY (project_id, login) REFERENCES logins (project_id, slug) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_login_versions_newest
    ON login_versions (project_id, login, created_at DESC, id DESC);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE application_logins (
    project_id     TEXT NOT NULL,
    application_id TEXT NOT NULL,
    login          TEXT NOT NULL,
    origins        TEXT NOT NULL,
    PRIMARY KEY (project_id, application_id),
    CONSTRAINT fk_application_logins_application
        FOREIGN KEY (project_id, application_id) REFERENCES applications (project_id, id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS application_logins;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS login_versions;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS logins;
-- +goose StatementEnd
