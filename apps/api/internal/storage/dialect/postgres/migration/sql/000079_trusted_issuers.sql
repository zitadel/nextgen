-- +goose Up
-- A team's trusted issuer (agent-authority contracts §10): an issuer of
-- identity assertions, such as a Claude organization's, whose assertions
-- reach the project's APIs for the team's members (ID-JAG, §2). One per
-- team; an issuer is trusted at most once in a project, by a trusted issuer
-- or a team connection, which the service checks across both.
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

-- The grant finds the team by the assertion's issuer.
CREATE UNIQUE INDEX uq_team_trusted_issuers_issuer
    ON zitadel_nextgen.team_trusted_issuers (project_id, issuer);

-- The identity assertions the token endpoint accepted (RFC 7523 §3): each
-- jti of an issuer is accepted once, and remembered until the assertion's
-- exp plus the clock skew allowed. jti_hash is the hex SHA-256 of the jti,
-- so a caller's text of any length is stored in 64 characters. Recording an
-- assertion deletes the issuer's records that have expired.
CREATE TABLE zitadel_nextgen.assertion_jtis (
    project_id TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , issuer TEXT COLLATE "C" NOT NULL CHECK (issuer <> '')
    , jti_hash TEXT COLLATE "C" NOT NULL CHECK (length(jti_hash) = 64)
    , expires_at TIMESTAMPTZ NOT NULL

    , PRIMARY KEY (project_id, issuer, jti_hash)
);

-- Turning an issuer off revokes the id_jag delegations from it.
CREATE INDEX idx_delegations_issuer
    ON zitadel_nextgen.delegations (project_id, issuer) WHERE issuer <> '';

-- +goose Down
DROP INDEX IF EXISTS zitadel_nextgen.idx_delegations_issuer;
DROP TABLE IF EXISTS zitadel_nextgen.assertion_jtis;
DROP INDEX IF EXISTS zitadel_nextgen.uq_team_trusted_issuers_issuer;
DROP TABLE IF EXISTS zitadel_nextgen.team_trusted_issuers;
