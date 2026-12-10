-- +goose Up
-- A deployment sink exports every project's events, including the ones a
-- control plane records for a project a cell holds (its role assignments,
-- invitations and claim). The shipper's place in such a project hangs off the
-- project's registry entry like the rest of what the control plane keeps for
-- it (000072); against the projects table the cursor could not be saved, and
-- the shipper sent the same events again on every run.
ALTER TABLE zitadel_nextgen.event_sink_cursors
    DROP CONSTRAINT event_sink_cursors_project_id_fkey,
    ADD CONSTRAINT event_sink_cursors_project_id_fkey FOREIGN KEY (project_id)
        REFERENCES zitadel_nextgen.project_registry (project_id) ON DELETE CASCADE;

-- +goose Down
-- A control plane's cursors for projects a cell holds name no project row.
DELETE FROM zitadel_nextgen.event_sink_cursors c
WHERE NOT EXISTS (SELECT 1 FROM zitadel_nextgen.projects p WHERE p.id = c.project_id);
ALTER TABLE zitadel_nextgen.event_sink_cursors
    DROP CONSTRAINT event_sink_cursors_project_id_fkey,
    ADD CONSTRAINT event_sink_cursors_project_id_fkey FOREIGN KEY (project_id)
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE;
