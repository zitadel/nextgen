-- +goose Up
-- See the postgres migration. SQLite can't drop NOT NULL or add a CHECK, so
-- the table is rebuilt. Nothing references it, so the drop needs no pause of
-- foreign keys.
-- +goose StatementBegin
CREATE TABLE idp_identity_links_source (
    project_id      TEXT    NOT NULL,
    id              TEXT    NOT NULL,
    connection_id   TEXT,
    source          TEXT,
    subject         TEXT    NOT NULL,
    user_id         TEXT    NOT NULL,
    created_at      INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_idp_identity_links_id CHECK (id <> ''),
    CONSTRAINT chk_idp_identity_links_subject CHECK (subject <> ''),
    CONSTRAINT chk_idp_identity_links_connection_or_source
        CHECK ((connection_id IS NULL) <> (source IS NULL)),
    CONSTRAINT chk_idp_identity_links_source
        CHECK (source IS NULL OR source LIKE 'app:_%'),
    CONSTRAINT fk_idp_identity_links_connection
        FOREIGN KEY (project_id, connection_id)
        REFERENCES idp_connections (project_id, id) ON DELETE NO ACTION,
    CONSTRAINT fk_idp_identity_links_user
        FOREIGN KEY (project_id, user_id)
        REFERENCES users (project_id, id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO idp_identity_links_source (project_id, id, connection_id, subject, user_id, created_at)
SELECT project_id, id, connection_id, subject, user_id, created_at FROM idp_identity_links;
-- +goose StatementEnd

-- +goose StatementBegin
DROP TABLE idp_identity_links;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE idp_identity_links_source RENAME TO idp_identity_links;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE UNIQUE INDEX uq_idp_identity_links_connection_subject
    ON idp_identity_links (project_id, connection_id, subject);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE UNIQUE INDEX uq_idp_identity_links_source_subject
    ON idp_identity_links (project_id, source, subject)
    WHERE source IS NOT NULL;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE UNIQUE INDEX uq_idp_identity_links_source_user
    ON idp_identity_links (project_id, source, user_id)
    WHERE source IS NOT NULL;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_idp_identity_links_project_user
    ON idp_identity_links (project_id, user_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE TABLE idp_identity_links_connection (
    project_id      TEXT    NOT NULL,
    id              TEXT    NOT NULL,
    connection_id   TEXT    NOT NULL,
    subject         TEXT    NOT NULL,
    user_id         TEXT    NOT NULL,
    created_at      INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_idp_identity_links_id CHECK (id <> ''),
    CONSTRAINT chk_idp_identity_links_subject CHECK (subject <> ''),
    CONSTRAINT fk_idp_identity_links_connection
        FOREIGN KEY (project_id, connection_id)
        REFERENCES idp_connections (project_id, id) ON DELETE NO ACTION,
    CONSTRAINT fk_idp_identity_links_user
        FOREIGN KEY (project_id, user_id)
        REFERENCES users (project_id, id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO idp_identity_links_connection (project_id, id, connection_id, subject, user_id, created_at)
SELECT project_id, id, connection_id, subject, user_id, created_at FROM idp_identity_links
WHERE connection_id IS NOT NULL;
-- +goose StatementEnd

-- +goose StatementBegin
DROP TABLE idp_identity_links;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE idp_identity_links_connection RENAME TO idp_identity_links;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE UNIQUE INDEX uq_idp_identity_links_connection_subject
    ON idp_identity_links (project_id, connection_id, subject);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_idp_identity_links_project_user
    ON idp_identity_links (project_id, user_id);
-- +goose StatementEnd
