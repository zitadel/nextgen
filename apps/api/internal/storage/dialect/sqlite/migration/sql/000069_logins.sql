-- +goose Up
-- See the postgres migration 000082_logins.sql.
-- +goose StatementBegin
CREATE TABLE logins (
    project_id  TEXT    NOT NULL,
    slug        TEXT    NOT NULL,
    origins     TEXT    NOT NULL,
    flows       TEXT    NOT NULL,
    created_at  INTEGER NOT NULL,
    PRIMARY KEY (project_id, slug),
    CONSTRAINT chk_logins_slug CHECK (slug <> ''),
    CONSTRAINT fk_logins_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS logins;
-- +goose StatementEnd
