-- +goose Up
-- See the postgres peer (000073_destinations.sql).

-- +goose StatementBegin
CREATE TABLE destinations (
    project_id        TEXT NOT NULL,
    id                TEXT NOT NULL CHECK (id <> ''),
    name              TEXT NOT NULL CHECK (name <> ''),
    type              TEXT NOT NULL CHECK (type IN ('webhook', 'otlp')),
    url               TEXT NOT NULL CHECK (url <> ''),
    encrypted_secret  TEXT,
    created_at        INTEGER NOT NULL,
    cursor_created_at INTEGER NOT NULL,
    cursor_event_id   TEXT NOT NULL DEFAULT '',
    last_delivered_at INTEGER,
    last_error        TEXT,
    last_error_at     INTEGER,
    failing_since     INTEGER,
    attempts          INTEGER NOT NULL DEFAULT 0,
    next_attempt_at   INTEGER,
    paused_at         INTEGER,
    PRIMARY KEY (project_id, id),
    UNIQUE (project_id, name),
    FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_destinations_due ON destinations (next_attempt_at) WHERE paused_at IS NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS destinations;
-- +goose StatementEnd
