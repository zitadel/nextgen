-- +goose Up
-- How a project keeps its sign-in configuration consistent. 'off' leaves
-- releases and deployments to the caller.
ALTER TABLE zitadel_nextgen.projects
    ADD COLUMN integrity_mode TEXT NOT NULL DEFAULT 'off'
        CHECK (integrity_mode IN ('off', 'validate_on_save', 'pinned_logins'));

-- +goose Down
ALTER TABLE zitadel_nextgen.projects DROP COLUMN integrity_mode;
