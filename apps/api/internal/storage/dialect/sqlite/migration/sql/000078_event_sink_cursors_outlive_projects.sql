-- +goose Up
-- See the postgres peer (000091_event_sink_cursors_outlive_projects.sql).
-- SQLite cannot drop a foreign key, so the table is built again without it.
-- +goose StatementBegin
CREATE TABLE event_sink_cursors_new (
    sink_id          TEXT NOT NULL,
    project_id       TEXT NOT NULL,
    last_created_at  INTEGER NOT NULL,
    last_event_id    TEXT NOT NULL,
    PRIMARY KEY (sink_id, project_id),
    FOREIGN KEY (sink_id) REFERENCES event_sinks (id)
);
-- +goose StatementEnd
-- +goose StatementBegin
INSERT INTO event_sink_cursors_new (sink_id, project_id, last_created_at, last_event_id)
SELECT sink_id, project_id, last_created_at, last_event_id FROM event_sink_cursors;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE event_sink_cursors;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE event_sink_cursors_new RENAME TO event_sink_cursors;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE TABLE event_sink_cursors_new (
    sink_id          TEXT NOT NULL,
    project_id       TEXT NOT NULL,
    last_created_at  INTEGER NOT NULL,
    last_event_id    TEXT NOT NULL,
    PRIMARY KEY (sink_id, project_id),
    FOREIGN KEY (sink_id) REFERENCES event_sinks (id),
    FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
-- +goose StatementEnd
-- +goose StatementBegin
INSERT INTO event_sink_cursors_new (sink_id, project_id, last_created_at, last_event_id)
SELECT sink_id, project_id, last_created_at, last_event_id FROM event_sink_cursors
WHERE project_id IN (SELECT id FROM projects);
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE event_sink_cursors;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE event_sink_cursors_new RENAME TO event_sink_cursors;
-- +goose StatementEnd
