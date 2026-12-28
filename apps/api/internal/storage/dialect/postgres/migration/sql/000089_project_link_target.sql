-- +goose Up
-- The link target set on a project (ADR 081 §4): the URL of its login page.
-- NULL is "none was set".
--
-- A nullable column without a default changes only the catalog.
ALTER TABLE zitadel_nextgen.projects
    ADD COLUMN IF NOT EXISTS link_target TEXT;

-- +goose Down
ALTER TABLE zitadel_nextgen.projects
    DROP COLUMN IF EXISTS link_target;
