-- +goose Up
-- The link target set on a project (ADR 081 §4): one of its primary origins
-- and a login path. The two are written together. NULL in both is "none was
-- set", which is what makes the default apply.
--
-- A nullable column without a default changes only the catalog.
ALTER TABLE zitadel_nextgen.projects
    ADD COLUMN IF NOT EXISTS link_target_origin TEXT,
    ADD COLUMN IF NOT EXISTS link_target_path TEXT;

-- +goose Down
ALTER TABLE zitadel_nextgen.projects
    DROP COLUMN IF EXISTS link_target_origin,
    DROP COLUMN IF EXISTS link_target_path;
