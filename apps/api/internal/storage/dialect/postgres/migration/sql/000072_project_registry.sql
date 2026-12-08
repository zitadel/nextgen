-- +goose Up
-- The project registry (design decision D94): every project this database
-- knows, whether it holds the project's data or not. A server that holds its
-- projects itself, alone or as a cell, has an entry for each one, written in
-- the transaction that creates the project. A control plane holds the data of
-- the platform alone and has an entry for every project: one a cell holds
-- names the cell, and the control plane keeps that project's members,
-- invitations and claims against the entry.
CREATE TABLE zitadel_nextgen.project_registry (
    project_id     TEXT COLLATE "C" NOT NULL PRIMARY KEY CHECK (project_id <> '')
    -- The name and origins the project is listed with where another database
    -- holds it. Where this one does, the project's own row says, and origins
    -- stays empty.
    , name         TEXT NOT NULL
    , origins      JSONB NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(origins) = 'array')
    -- The cell that holds the project, empty where this database does, with
    -- where the cell is and where the project's answers may be cached
    -- (internal/cell/edgecache.go).
    , cell         TEXT COLLATE "C" NOT NULL DEFAULT ''
    , jurisdiction TEXT COLLATE "C" NOT NULL DEFAULT ''
    , edge_cache   TEXT COLLATE "C" NOT NULL DEFAULT 'jurisdiction'
    -- reserving: the control plane named the id and asked the cell to create
    -- the project, and has not heard back. Nothing routes to it, lists it or
    -- grants on it. abandoning: a sweeper found the reservation old and is
    -- asking the cell to remove what it may have created; the entry goes
    -- once the cell answers.
    , state        TEXT COLLATE "C" NOT NULL DEFAULT 'active'
        CHECK (state IN ('reserving', 'abandoning', 'active'))
    -- The person who created the project, where one did.
    , created_by   TEXT COLLATE "C"
    , created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
    , updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The sweeper's read: the reservations older than a bound, oldest first.
CREATE INDEX idx_project_registry_unsettled
    ON zitadel_nextgen.project_registry (created_at) WHERE state <> 'active';

INSERT INTO zitadel_nextgen.project_registry (project_id, name, created_at, updated_at)
SELECT id, name, created_at, updated_at FROM zitadel_nextgen.projects;

-- A project's data hangs off its entry: removing the entry removes the project.
ALTER TABLE zitadel_nextgen.projects
    ADD CONSTRAINT projects_registry_fkey FOREIGN KEY (id)
        REFERENCES zitadel_nextgen.project_registry (project_id) ON DELETE CASCADE;

-- What a control plane keeps for a project a cell holds hangs off the entry,
-- not off a project row it does not have: the project's place in the
-- authorization index, who may act on it, who is invited to it, and its claim.
ALTER TABLE zitadel_nextgen.resource_scope_index
    DROP CONSTRAINT resource_scope_index_project_id_fkey,
    ADD CONSTRAINT resource_scope_index_project_id_fkey FOREIGN KEY (project_id)
        REFERENCES zitadel_nextgen.project_registry (project_id) ON DELETE CASCADE;
ALTER TABLE zitadel_nextgen.authz_assignments
    DROP CONSTRAINT authz_assignments_project_id_fkey,
    ADD CONSTRAINT authz_assignments_project_id_fkey FOREIGN KEY (project_id)
        REFERENCES zitadel_nextgen.project_registry (project_id) ON DELETE CASCADE;
ALTER TABLE zitadel_nextgen.invitations
    DROP CONSTRAINT invitations_project_id_fkey,
    ADD CONSTRAINT invitations_project_id_fkey FOREIGN KEY (project_id)
        REFERENCES zitadel_nextgen.project_registry (project_id) ON DELETE CASCADE;
ALTER TABLE zitadel_nextgen.claim_challenges
    DROP CONSTRAINT claim_challenges_project_id_fkey,
    ADD CONSTRAINT claim_challenges_project_id_fkey FOREIGN KEY (project_id)
        REFERENCES zitadel_nextgen.project_registry (project_id) ON DELETE CASCADE;

-- +goose Down
-- A control plane that has entries for cells' projects cannot go down: their
-- members, invitations and claims name no project row.
ALTER TABLE zitadel_nextgen.claim_challenges
    DROP CONSTRAINT claim_challenges_project_id_fkey,
    ADD CONSTRAINT claim_challenges_project_id_fkey FOREIGN KEY (project_id)
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE;
ALTER TABLE zitadel_nextgen.invitations
    DROP CONSTRAINT invitations_project_id_fkey,
    ADD CONSTRAINT invitations_project_id_fkey FOREIGN KEY (project_id)
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE;
ALTER TABLE zitadel_nextgen.authz_assignments
    DROP CONSTRAINT authz_assignments_project_id_fkey,
    ADD CONSTRAINT authz_assignments_project_id_fkey FOREIGN KEY (project_id)
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE;
ALTER TABLE zitadel_nextgen.resource_scope_index
    DROP CONSTRAINT resource_scope_index_project_id_fkey,
    ADD CONSTRAINT resource_scope_index_project_id_fkey FOREIGN KEY (project_id)
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE;
ALTER TABLE zitadel_nextgen.projects DROP CONSTRAINT projects_registry_fkey;
DROP TABLE zitadel_nextgen.project_registry;
