-- +goose Up
-- ADR 102 §11: a team of the platform keeps the cell a project it comes to
-- hold on create goes to when the create names no residency. NULL is the
-- platform's built-in cell.
ALTER TABLE zitadel_nextgen.teams
    ADD COLUMN IF NOT EXISTS default_residency TEXT COLLATE "C" CHECK (default_residency <> '');

-- +goose Down
ALTER TABLE zitadel_nextgen.teams DROP COLUMN IF EXISTS default_residency;
