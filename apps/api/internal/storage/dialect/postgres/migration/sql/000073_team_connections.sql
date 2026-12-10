-- +goose Up
-- A team's own sign-in: the OIDC connection a B2B customer's people sign in
-- through, written at runtime through the API. The document is an ordinary
-- identity provider connection (idp_connections and its revisions), so
-- sign-ins pin it and identity links key on it. This row holds what changes in
-- place: whether it is on and its client secret, encrypted with the project's
-- secret key. One connection per team.
CREATE TABLE zitadel_nextgen.team_connections (
    project_id TEXT COLLATE "C" NOT NULL
    , team_id TEXT COLLATE "C" NOT NULL
    , connection_id TEXT COLLATE "C" NOT NULL
    , enabled BOOLEAN NOT NULL
    , client_secret TEXT NOT NULL CHECK (client_secret <> '')
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()
    , updated_at TIMESTAMPTZ NOT NULL DEFAULT now()

    , PRIMARY KEY (project_id, team_id)
    -- No direct project FK: the cascade reaches the row through its team.
    , CONSTRAINT fk_team_connections_team
        FOREIGN KEY (project_id, team_id)
        REFERENCES zitadel_nextgen.teams (project_id, id)
        ON DELETE CASCADE
    , CONSTRAINT fk_team_connections_connection
        FOREIGN KEY (project_id, connection_id)
        REFERENCES zitadel_nextgen.idp_connections (project_id, id)
        ON DELETE CASCADE
);

-- A connection belongs to one team; the callback finds the team by it.
CREATE UNIQUE INDEX uq_team_connections_connection
    ON zitadel_nextgen.team_connections (project_id, connection_id);

-- The email domains a team's connection answers for. Sign-in finds the
-- connection by the domain of an email, so a domain leads to one team of a
-- project: the primary key is the constraint a write is expected to trip.
CREATE TABLE zitadel_nextgen.team_connection_domains (
    project_id TEXT COLLATE "C" NOT NULL
    , domain TEXT COLLATE "C" NOT NULL CHECK (domain <> '')
    , team_id TEXT COLLATE "C" NOT NULL

    , PRIMARY KEY (project_id, domain)
    , CONSTRAINT fk_team_connection_domains_connection
        FOREIGN KEY (project_id, team_id)
        REFERENCES zitadel_nextgen.team_connections (project_id, team_id)
        ON DELETE CASCADE
);

-- A write replaces a team's domains, and a read lists them.
CREATE INDEX idx_team_connection_domains_team
    ON zitadel_nextgen.team_connection_domains (project_id, team_id);

-- +goose Down
DROP INDEX IF EXISTS zitadel_nextgen.idx_team_connection_domains_team;
DROP TABLE IF EXISTS zitadel_nextgen.team_connection_domains;
DROP INDEX IF EXISTS zitadel_nextgen.uq_team_connections_connection;
DROP TABLE IF EXISTS zitadel_nextgen.team_connections;
