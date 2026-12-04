-- +goose Up
-- Requested releases (ADR 091). releases.retention_keep is the keep of the
-- release's release retention settings, NULL when it carries none. A
-- deployment keeps, per target, the earlier deployments whose release a flow
-- start may still request: deployment_origins.retained_deployments is that
-- target's list, a JSON array of {deployment_id, release_id} newest first,
-- NULL when empty.
--
-- Nullable columns without a default change only the catalog.
ALTER TABLE zitadel_nextgen.releases
    ADD COLUMN IF NOT EXISTS retention_keep INTEGER;
ALTER TABLE zitadel_nextgen.deployment_origins
    ADD COLUMN IF NOT EXISTS retained_deployments JSONB;

-- +goose Down
ALTER TABLE zitadel_nextgen.deployment_origins
    DROP COLUMN IF EXISTS retained_deployments;
ALTER TABLE zitadel_nextgen.releases
    DROP COLUMN IF EXISTS retention_keep;
