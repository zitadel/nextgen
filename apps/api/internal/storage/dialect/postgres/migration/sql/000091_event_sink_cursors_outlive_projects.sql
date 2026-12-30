-- +goose Up
-- A deleted project's events stay until their retention ends, and a sink still
-- has to get the last of them, project.deleted among them. Its cursor stays as
-- long: the retention purge deletes it with the project's last event.
ALTER TABLE zitadel_nextgen.event_sink_cursors
    DROP CONSTRAINT IF EXISTS event_sink_cursors_project_id_fkey;

-- +goose Down
DELETE FROM zitadel_nextgen.event_sink_cursors c
WHERE NOT EXISTS (SELECT 1 FROM zitadel_nextgen.projects p WHERE p.id = c.project_id);
ALTER TABLE zitadel_nextgen.event_sink_cursors
    ADD CONSTRAINT event_sink_cursors_project_id_fkey
    FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE;
