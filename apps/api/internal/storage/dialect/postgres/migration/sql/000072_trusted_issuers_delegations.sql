-- +goose Up
-- A team's trusted issuer: an issuer of identity assertions (ID-JAG), such as
-- a Claude organization's, whose assertions get tokens for the team's
-- members by the JWT bearer grant. One per team; an issuer is enabled by at
-- most one team of a project. A team's deactivation deletes its row.
CREATE TABLE zitadel_nextgen.team_trusted_issuers (
    project_id TEXT COLLATE "C" NOT NULL
    , team_id TEXT COLLATE "C" NOT NULL
    , issuer TEXT COLLATE "C" NOT NULL CHECK (issuer <> '')
    , enabled BOOLEAN NOT NULL
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()
    , updated_at TIMESTAMPTZ NOT NULL DEFAULT now()

    , PRIMARY KEY (project_id, team_id)
    -- No direct project FK: the cascade reaches the row through its team.
    , CONSTRAINT fk_team_trusted_issuers_team
        FOREIGN KEY (project_id, team_id)
        REFERENCES zitadel_nextgen.teams (project_id, id)
        ON DELETE CASCADE
);

-- The grant finds the team by the assertion's issuer. A team that turned
-- its issuer off does not hold it from another.
CREATE UNIQUE INDEX uq_team_trusted_issuers_issuer
    ON zitadel_nextgen.team_trusted_issuers (project_id, issuer)
    WHERE enabled;

-- A delegation is one client's authority to act for one user, given by an
-- identity assertion of a trusted issuer. Every token issued under it names
-- its id, and ends when it is revoked. grantor is the user who allowed it.
-- client_id has no FK: a client known by its metadata document has no row.
-- team_id is the team whose trusted issuer signed the assertion: turning the
-- issuer off or replacing it, deactivating the team and removing the user
-- from it revoke the delegation. issuer is the assertion's issuer.
CREATE TABLE zitadel_nextgen.delegations (
    project_id TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , id TEXT COLLATE "C" NOT NULL CHECK (id <> '')
    , type TEXT COLLATE "C" NOT NULL CHECK (type IN ('id_jag'))
    , user_id TEXT COLLATE "C" NOT NULL
    , client_id TEXT COLLATE "C" NOT NULL CHECK (client_id <> '')
    , grantor TEXT COLLATE "C" NOT NULL
    , team_id TEXT COLLATE "C" NOT NULL
    , resource TEXT COLLATE "C" NOT NULL
    , scopes TEXT[] NOT NULL
    , issuer TEXT COLLATE "C" NOT NULL
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()
    , expires_at TIMESTAMPTZ NOT NULL
    , revoked_at TIMESTAMPTZ
    , revoked_reason TEXT COLLATE "C" NOT NULL DEFAULT ''

    , PRIMARY KEY (project_id, id)
    , FOREIGN KEY (project_id, user_id)
        REFERENCES zitadel_nextgen.users (project_id, id)
        ON DELETE CASCADE
    , FOREIGN KEY (project_id, team_id)
        REFERENCES zitadel_nextgen.teams (project_id, id)
        ON DELETE CASCADE
);

-- queryDelegations filters a project's delegations by user or by client.
CREATE INDEX idx_delegations_user
    ON zitadel_nextgen.delegations (project_id, user_id);
CREATE INDEX idx_delegations_client
    ON zitadel_nextgen.delegations (project_id, client_id);

-- What ends a team's trust revokes the team's delegations, or a member's.
CREATE INDEX idx_delegations_team
    ON zitadel_nextgen.delegations (project_id, team_id, user_id);

-- +goose Down
DROP TABLE IF EXISTS zitadel_nextgen.delegations;
DROP TABLE IF EXISTS zitadel_nextgen.team_trusted_issuers;
