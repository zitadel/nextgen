-- +goose Up
-- Logins (POC: logins instead of releases); see the postgres migration.
-- +goose StatementBegin
CREATE TABLE logins (
    project_id  TEXT    NOT NULL,
    id          TEXT    NOT NULL,
    slug        TEXT    NOT NULL,
    created_at  INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_logins_id CHECK (id <> ''),
    CONSTRAINT chk_logins_slug CHECK (slug <> ''),
    CONSTRAINT fk_logins_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE UNIQUE INDEX uq_logins_project_slug
    ON logins (project_id, slug);
-- +goose StatementEnd

-- +goose StatementBegin
-- One revision of one login; rows are never updated.
CREATE TABLE login_revisions (
    project_id       TEXT    NOT NULL,
    id               TEXT    NOT NULL,
    login_id         TEXT    NOT NULL,
    body             TEXT    NOT NULL,
    created_by       TEXT,
    created_by_type  TEXT,
    created_at       INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_login_revisions_id CHECK (id <> ''),
    CONSTRAINT chk_login_revisions_body CHECK (json_type(body) = 'object'),
    CONSTRAINT fk_login_revisions_login
        FOREIGN KEY (project_id, login_id)
        REFERENCES logins (project_id, id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
-- Two revisions of one login stamped at the same instant have no newest; see
-- the postgres migration.
CREATE UNIQUE INDEX uq_login_revisions_login_created_at
    ON login_revisions (project_id, login_id, created_at);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS uq_login_revisions_login_created_at;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS login_revisions;
-- +goose StatementEnd
-- +goose StatementBegin
DROP INDEX IF EXISTS uq_logins_project_slug;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS logins;
-- +goose StatementEnd
