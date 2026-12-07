-- +goose Up
-- Logins (POC: logins instead of releases). A login is the sign-in
-- experience some URLs of a project serve. Every save appends a revision and
-- makes it live; the slug is the login's handle in the project.
CREATE TABLE zitadel_nextgen.logins (
    project_id TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , id TEXT COLLATE "C" NOT NULL CHECK (id <> '')
    , slug TEXT COLLATE "C" NOT NULL CHECK (slug <> '')
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()

    , PRIMARY KEY (project_id, id)
);

-- Two concurrent first saves of one slug: the second saves on top of the
-- first instead.
CREATE UNIQUE INDEX uq_logins_project_slug
    ON zitadel_nextgen.logins (project_id, slug);

-- One revision of one login; rows are never updated. The body is opaque to
-- storage: domain.LoginBody owns its shape.
CREATE TABLE zitadel_nextgen.login_revisions (
    project_id TEXT COLLATE "C" NOT NULL
    , id TEXT COLLATE "C" NOT NULL CHECK (id <> '')
    , login_id TEXT COLLATE "C" NOT NULL
    , body JSONB NOT NULL CHECK (jsonb_typeof(body) = 'object')
    , created_by TEXT COLLATE "C"
    , created_by_type TEXT COLLATE "C"
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()

    , PRIMARY KEY (project_id, id)
    , CONSTRAINT fk_login_revisions_login
        FOREIGN KEY (project_id, login_id)
        REFERENCES zitadel_nextgen.logins (project_id, id)
        ON DELETE CASCADE
);

-- Two revisions of one login stamped at the same instant have no newest
-- (ADR 063 section 7), so the second write fails.
CREATE UNIQUE INDEX uq_login_revisions_login_created_at
    ON zitadel_nextgen.login_revisions (project_id, login_id, created_at);

-- +goose Down
DROP INDEX IF EXISTS zitadel_nextgen.uq_login_revisions_login_created_at;
DROP TABLE IF EXISTS zitadel_nextgen.login_revisions;
DROP INDEX IF EXISTS zitadel_nextgen.uq_logins_project_slug;
DROP TABLE IF EXISTS zitadel_nextgen.logins;
