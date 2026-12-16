-- +goose Up
-- See the postgres migration 000083_cell_enrollment.sql. Times are unix nanos
-- set in Go.

-- +goose StatementBegin
CREATE TABLE cells (
    id           TEXT    NOT NULL,
    jurisdiction TEXT    NOT NULL,
    url          TEXT    NOT NULL,
    state        TEXT    NOT NULL,
    created_at   INTEGER NOT NULL,
    updated_at   INTEGER NOT NULL,
    PRIMARY KEY (id),
    CONSTRAINT chk_cells_id CHECK (id <> ''),
    CONSTRAINT chk_cells_jurisdiction CHECK (jurisdiction <> ''),
    CONSTRAINT chk_cells_url CHECK (url <> ''),
    CONSTRAINT chk_cells_state CHECK (state IN ('pending', 'active', 'draining', 'retired'))
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE cell_join_tokens (
    cell_id    TEXT    NOT NULL,
    token_hash TEXT    NOT NULL,
    expires_at INTEGER NOT NULL,
    used_at    INTEGER,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (cell_id),
    CONSTRAINT chk_cell_join_tokens_hash CHECK (length(token_hash) = 64),
    CONSTRAINT fk_cell_join_tokens_cell
        FOREIGN KEY (cell_id) REFERENCES cells (id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE cell_keys (
    cell_id      TEXT    NOT NULL,
    key_id       TEXT    NOT NULL,
    public_key   BLOB    NOT NULL,
    not_before   INTEGER NOT NULL,
    retire_after INTEGER,
    created_at   INTEGER NOT NULL,
    PRIMARY KEY (cell_id, key_id),
    CONSTRAINT chk_cell_keys_key_id CHECK (key_id <> ''),
    CONSTRAINT chk_cell_keys_public_key CHECK (length(public_key) = 32),
    CONSTRAINT fk_cell_keys_cell
        FOREIGN KEY (cell_id) REFERENCES cells (id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE cell_assertion_jtis (
    cell_id    TEXT    NOT NULL,
    jti_hash   TEXT    NOT NULL,
    expires_at INTEGER NOT NULL,
    PRIMARY KEY (cell_id, jti_hash),
    CONSTRAINT chk_cell_assertion_jtis_hash CHECK (length(jti_hash) = 64),
    CONSTRAINT fk_cell_assertion_jtis_cell
        FOREIGN KEY (cell_id) REFERENCES cells (id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE cell_signing_keys (
    cell_id    TEXT    NOT NULL,
    key_id     TEXT    NOT NULL,
    key        TEXT    NOT NULL,
    state      TEXT    NOT NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (cell_id, key_id),
    CONSTRAINT chk_cell_signing_keys_cell_id CHECK (cell_id <> ''),
    CONSTRAINT chk_cell_signing_keys_key_id CHECK (key_id <> ''),
    CONSTRAINT chk_cell_signing_keys_key CHECK (key <> ''),
    CONSTRAINT chk_cell_signing_keys_state CHECK (state IN ('pending', 'active', 'retired'))
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS cell_signing_keys;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS cell_assertion_jtis;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS cell_keys;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS cell_join_tokens;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS cells;
-- +goose StatementEnd
