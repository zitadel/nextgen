-- +goose Up
-- Release pinning (ADR 091). releases.pinning_keep is the keep of the
-- release's pinning settings, NULL when it carries none. A deployment keeps,
-- per target, the earlier deployments a pin may still reach:
-- deployment_origins.pin_list is that target's list, a JSON array of
-- {deployment_id, release_id} newest first, NULL when empty.
--
-- Nullable columns without a default change only the catalog.
ALTER TABLE zitadel_nextgen.releases
    ADD COLUMN IF NOT EXISTS pinning_keep INTEGER;
ALTER TABLE zitadel_nextgen.deployment_origins
    ADD COLUMN IF NOT EXISTS pin_list JSONB;

-- +goose Down
ALTER TABLE zitadel_nextgen.deployment_origins
    DROP COLUMN IF EXISTS pin_list;
ALTER TABLE zitadel_nextgen.releases
    DROP COLUMN IF EXISTS pinning_keep;
