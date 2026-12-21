-- +goose Up
-- ADR 046, amendment of 2026-12-16: the cell.unclaimed_deletion job reads a
-- cell's projects that no team holds, oldest first.
CREATE INDEX IF NOT EXISTS project_registry_unclaimed
    ON zitadel_nextgen.project_registry (cell_id, created_at, project_id)
    WHERE holding_team_id IS NULL;

-- +goose Down
DROP INDEX IF EXISTS zitadel_nextgen.project_registry_unclaimed;
