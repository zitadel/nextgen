-- +goose Up
-- See the postgres migration 000081_cells.sql.
-- +goose StatementBegin
CREATE TABLE cell_identity (
    singleton  INTEGER NOT NULL CHECK (singleton = 1),
    cell_id    TEXT    NOT NULL CHECK (cell_id <> ''),
    created_at INTEGER NOT NULL,
    PRIMARY KEY (singleton)
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE project_registry (
    project_id      TEXT    NOT NULL CHECK (project_id <> ''),
    cell_id         TEXT    NOT NULL CHECK (cell_id <> ''),
    holding_team_id TEXT,
    name            TEXT    NOT NULL,
    origins         TEXT    NOT NULL DEFAULT ('[]'),
    created_at      INTEGER NOT NULL,
    updated_at      INTEGER NOT NULL,
    claimed_at      INTEGER,
    PRIMARY KEY (project_id)
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX project_registry_holding_team
    ON project_registry (holding_team_id)
    WHERE holding_team_id IS NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS project_registry;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS cell_identity;
-- +goose StatementEnd
