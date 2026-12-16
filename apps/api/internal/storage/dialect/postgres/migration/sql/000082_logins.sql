-- +goose Up
-- A Login is a named set of a project's primary origins and the flow
-- definitions it serves. Projects in the pinned_logins integrity mode serve
-- an origin through the Login that lists it.
CREATE TABLE zitadel_nextgen.logins (
    project_id TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , slug TEXT COLLATE "C" NOT NULL CHECK (slug <> '')
    -- Sorted JSON arrays of strings.
    , origins JSONB NOT NULL CHECK (jsonb_typeof(origins) = 'array')
    , flows JSONB NOT NULL CHECK (jsonb_typeof(flows) = 'array')
    , created_at TIMESTAMPTZ NOT NULL

    , PRIMARY KEY (project_id, slug)
);

-- +goose Down
DROP TABLE IF EXISTS zitadel_nextgen.logins;
