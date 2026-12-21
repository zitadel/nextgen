-- +goose Up
-- See the postgres migration 000084_cell_outbox.sql. Times are unix nanos
-- set in Go.

-- +goose StatementBegin
CREATE TABLE cell_outbox (
    seq             INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    kind            TEXT    NOT NULL,
    item_key        TEXT    NOT NULL,
    project_id      TEXT    NOT NULL,
    payload         TEXT    NOT NULL,
    revision        INTEGER NOT NULL DEFAULT 1,
    attempts        INTEGER NOT NULL DEFAULT 0,
    next_attempt_at INTEGER NOT NULL,
    last_error      TEXT,
    created_at      INTEGER NOT NULL,
    CONSTRAINT uq_cell_outbox_item_key UNIQUE (item_key),
    CONSTRAINT chk_cell_outbox_kind CHECK (kind IN ('summary', 'deletion', 'event')),
    CONSTRAINT chk_cell_outbox_item_key CHECK (item_key <> ''),
    CONSTRAINT chk_cell_outbox_project_id CHECK (project_id <> '')
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_cell_outbox_due ON cell_outbox (next_attempt_at, seq);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS cell_outbox;
-- +goose StatementEnd
