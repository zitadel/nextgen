-- +goose Up
-- ADR 103 §4: listMyProjects answers from the registry of projects, and an
-- origin there is a pattern and its kind (primary or preview), as the project
-- holds it. origin_kinds[i] is the kind of origins[i]; an entry written
-- before it was added has none, and its origins read as primary.
ALTER TABLE zitadel_nextgen.project_registry
    ADD COLUMN IF NOT EXISTS origin_kinds TEXT[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE zitadel_nextgen.project_registry DROP COLUMN IF EXISTS origin_kinds;
