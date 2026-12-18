-- +goose Up
-- The revision of each resource that configuration files (`zitadel apply`)
-- last saved, as [{kind, handle, revision_id}]. A save of files that would
-- change a resource whose live revision is not the one listed here was
-- changed through the API or the console since, and is refused unless forced.
ALTER TABLE zitadel_nextgen.projects
    ADD COLUMN applied_revisions JSONB NOT NULL DEFAULT '[]';

-- +goose Down
ALTER TABLE zitadel_nextgen.projects DROP COLUMN applied_revisions;
