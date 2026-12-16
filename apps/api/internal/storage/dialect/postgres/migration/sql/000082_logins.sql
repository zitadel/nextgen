-- +goose Up
-- A Login names the flow definitions it serves and has versions. A project in
-- the pinned_logins integrity mode serves an application through the Login
-- the application chose, at that Login's newest version.
CREATE TABLE zitadel_nextgen.logins (
    project_id TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , slug TEXT COLLATE "C" NOT NULL CHECK (slug <> '')
    -- A sorted JSON array of strings.
    , flows JSONB NOT NULL CHECK (jsonb_typeof(flows) = 'array')
    , created_at TIMESTAMPTZ NOT NULL

    , PRIMARY KEY (project_id, slug)
);

-- One row per update or revert of a Login: the newest is what it serves.
CREATE TABLE zitadel_nextgen.login_versions (
    project_id TEXT COLLATE "C" NOT NULL
    , id TEXT COLLATE "C" NOT NULL CHECK (id <> '')
    , login TEXT COLLATE "C" NOT NULL
    , release_id TEXT COLLATE "C" NOT NULL
    , deployment_id TEXT COLLATE "C" NOT NULL
    , created_at TIMESTAMPTZ NOT NULL

    , PRIMARY KEY (project_id, id)
    , FOREIGN KEY (project_id, login)
        REFERENCES zitadel_nextgen.logins (project_id, slug) ON DELETE CASCADE
);

CREATE INDEX idx_login_versions_newest
    ON zitadel_nextgen.login_versions (project_id, login, created_at DESC, id DESC);

-- The live settings of an application: the Login it chose and the origins
-- that belong to it. They apply when saved, outside any revision.
CREATE TABLE zitadel_nextgen.application_logins (
    project_id TEXT COLLATE "C" NOT NULL
    , application_id TEXT COLLATE "C" NOT NULL
    -- Empty when the application chose no Login.
    , login TEXT COLLATE "C" NOT NULL
    -- A sorted JSON array of strings.
    , origins JSONB NOT NULL CHECK (jsonb_typeof(origins) = 'array')

    , PRIMARY KEY (project_id, application_id)
    , FOREIGN KEY (project_id, application_id)
        REFERENCES zitadel_nextgen.applications (project_id, id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE IF EXISTS zitadel_nextgen.application_logins;
DROP TABLE IF EXISTS zitadel_nextgen.login_versions;
DROP TABLE IF EXISTS zitadel_nextgen.logins;
