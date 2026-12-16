-- +goose Up
-- ADR 102 §11: every server has a cell, and its database remembers which.
-- The server writes its cell on first start and refuses to start when the
-- configuration names another: every project id in the database names it.
-- One row at most, held by the constant key.
CREATE TABLE IF NOT EXISTS zitadel_nextgen.cell_identity(
    singleton BOOLEAN NOT NULL DEFAULT TRUE CHECK (singleton)
    , cell_id TEXT COLLATE "C" NOT NULL CHECK (cell_id <> '')
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()

    , PRIMARY KEY (singleton)
);

-- ADR 102 §1: the registry of projects, which cell holds each and which team
-- holds it. `all` writes it in the transaction that writes the project, so a
-- server can later serve as the platform with cells beside it. No foreign key
-- to projects: on the platform it lists projects other cells hold.
CREATE TABLE IF NOT EXISTS zitadel_nextgen.project_registry(
    project_id TEXT COLLATE "C" NOT NULL CHECK (project_id <> '')
    , cell_id TEXT COLLATE "C" NOT NULL CHECK (cell_id <> '')
    , holding_team_id TEXT COLLATE "C"
    , name TEXT NOT NULL
    , origins TEXT[] NOT NULL DEFAULT '{}'
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()
    , updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
    , claimed_at TIMESTAMPTZ

    , PRIMARY KEY (project_id)
);

CREATE INDEX IF NOT EXISTS project_registry_holding_team
    ON zitadel_nextgen.project_registry (holding_team_id)
    WHERE holding_team_id IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS zitadel_nextgen.project_registry;
DROP TABLE IF EXISTS zitadel_nextgen.cell_identity;
