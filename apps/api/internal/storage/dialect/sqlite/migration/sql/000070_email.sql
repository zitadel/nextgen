-- +goose Up
-- +goose StatementBegin
-- How a project sends mail, and its dev inbox; see the postgres migration.
-- created_at is unix nanos stamped in Go, as everywhere else in this dialect.
CREATE TABLE email_settings (
    project_id  TEXT    NOT NULL,
    id          TEXT    NOT NULL,
    definition  TEXT    NOT NULL,
    created_at  INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_email_settings_id CHECK (id <> ''),
    CONSTRAINT chk_email_settings_definition CHECK (json_type(definition) = 'object'),
    CONSTRAINT fk_email_settings_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_email_settings_project_created_at
    ON email_settings (project_id, created_at DESC, id DESC);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE dev_inbox_messages (
    project_id  TEXT    NOT NULL,
    id          TEXT    NOT NULL,
    user_id     TEXT    NOT NULL DEFAULT '',
    template    TEXT    NOT NULL,
    sender      TEXT    NOT NULL,
    recipient   TEXT    NOT NULL,
    subject     TEXT    NOT NULL,
    text_body   TEXT    NOT NULL,
    html_body   TEXT    NOT NULL,
    code        TEXT    NOT NULL DEFAULT '',
    link        TEXT    NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_dev_inbox_messages_id CHECK (id <> ''),
    CONSTRAINT fk_dev_inbox_messages_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_dev_inbox_messages_project_created_at
    ON dev_inbox_messages (project_id, created_at DESC, id DESC);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE user_verified_emails (
    project_id   TEXT    NOT NULL,
    user_id      TEXT    NOT NULL,
    email        TEXT    NOT NULL,
    verified_at  INTEGER NOT NULL,
    PRIMARY KEY (project_id, user_id),
    CONSTRAINT fk_user_verified_emails_user
        FOREIGN KEY (project_id, user_id) REFERENCES users (project_id, id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS user_verified_emails;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS dev_inbox_messages;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS email_settings;
-- +goose StatementEnd
