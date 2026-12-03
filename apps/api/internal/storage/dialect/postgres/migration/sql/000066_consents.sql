-- +goose Up
-- What a person consented to a client doing with an API (ADR 082 §8 and its
-- amendment of 2026-12-02): one row per person, client and API, the API
-- named by the request's `resource` ('' for a request that names none).
-- scopes are the ones the person granted and declined_scopes the ones they
-- were offered and left unticked: both are answers, so a request for no
-- other scope can skip the step. Neither holds a scope never remembered.
-- client_digest is the client as the server read it when the person
-- answered: a changed client is asked again. session_id is the session the
-- person last answered in, and updated_at when; expires_at ends the row's
-- use, and skipping the step does not move it. client_id and session_id
-- have no FK: a declared client has no row, and a session that ended is
-- read, not cascaded.
CREATE TABLE zitadel_nextgen.consents (
    project_id TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , id TEXT COLLATE "C" NOT NULL CHECK (id <> '')
    , user_id TEXT COLLATE "C" NOT NULL
    , client_id TEXT COLLATE "C" NOT NULL CHECK (client_id <> '')
    , resource TEXT COLLATE "C" NOT NULL
    , scopes TEXT[] NOT NULL
    , declined_scopes TEXT[] NOT NULL
    , client_digest TEXT COLLATE "C" NOT NULL
    , session_id TEXT COLLATE "C" NOT NULL
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()
    , updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
    , expires_at TIMESTAMPTZ NOT NULL

    , PRIMARY KEY (project_id, id)
    , FOREIGN KEY (project_id, user_id)
        REFERENCES zitadel_nextgen.users (project_id, id)
        ON DELETE CASCADE
);

-- One consent per person, client and API.
CREATE UNIQUE INDEX uq_consents_user_client_resource
    ON zitadel_nextgen.consents (project_id, user_id, client_id, resource);

-- Revoking a consent ends the client's refresh grants for the person.
CREATE INDEX idx_refresh_grants_user_client
    ON zitadel_nextgen.refresh_grants (project_id, user_id, client_id);

-- +goose Down
DROP INDEX IF EXISTS zitadel_nextgen.idx_refresh_grants_user_client;
DROP TABLE IF EXISTS zitadel_nextgen.consents;
