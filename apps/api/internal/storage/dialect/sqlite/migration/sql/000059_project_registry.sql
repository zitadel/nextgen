-- +goose Up
-- See the postgres peer (000072_project_registry.sql). A SQLite server holds
-- every project it knows itself, so its entries name no cell, and nothing
-- here hangs off them: SQLite adds a foreign key only by rebuilding a table,
-- so the statements remove an entry with its project.

-- +goose StatementBegin
CREATE TABLE project_registry (
    project_id   TEXT    NOT NULL PRIMARY KEY CHECK (project_id <> ''),
    name         TEXT    NOT NULL,
    origins      TEXT    NOT NULL DEFAULT '[]' CHECK (json_type(origins) = 'array'),
    cell         TEXT    NOT NULL DEFAULT '',
    jurisdiction TEXT    NOT NULL DEFAULT '',
    edge_cache   TEXT    NOT NULL DEFAULT 'jurisdiction',
    state        TEXT    NOT NULL DEFAULT 'active'
        CHECK (state IN ('reserving', 'abandoning', 'active')),
    created_by   TEXT,
    created_at   INTEGER NOT NULL,
    updated_at   INTEGER NOT NULL
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_project_registry_unsettled ON project_registry (created_at) WHERE state <> 'active';
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO project_registry (project_id, name, created_at, updated_at)
SELECT id, name, created_at, updated_at FROM projects;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE project_registry;
-- +goose StatementEnd
