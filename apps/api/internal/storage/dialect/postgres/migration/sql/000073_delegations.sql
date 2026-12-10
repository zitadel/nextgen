-- +goose Up
-- A delegation is one client's authority to act for one user: a person's
-- consent, or a token exchange (agent-authority contracts §2). Every token
-- issued under it names its id, and ends when it is revoked. parent_id is the
-- delegation of an exchange's subject token ('' when it had none); revoking
-- a delegation revokes every delegation whose parent chain leads to it.
-- grantor is the user who allowed it. client_id, parent_id and session_id
-- have no FK: a declared client has no row, a parent is read, not cascaded,
-- and a session that ended is read. login_config_version is the login config
-- version (release) it was given under, which an undo of that version ends
-- ('' for none). issuer is the issuer of the identity assertion an id_jag
-- delegation was given on, and idp_id its team connection when it has one
-- ('' for the other types): turning the issuer off revokes them.
CREATE TABLE zitadel_nextgen.delegations (
    project_id TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , id TEXT COLLATE "C" NOT NULL CHECK (id <> '')
    , type TEXT COLLATE "C" NOT NULL CHECK (type IN ('consent', 'exchange', 'id_jag'))
    , user_id TEXT COLLATE "C" NOT NULL
    , client_id TEXT COLLATE "C" NOT NULL CHECK (client_id <> '')
    , grantor TEXT COLLATE "C" NOT NULL
    , parent_id TEXT COLLATE "C" NOT NULL
    , resource TEXT COLLATE "C" NOT NULL
    , scopes TEXT[] NOT NULL
    , session_id TEXT COLLATE "C" NOT NULL
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()
    , expires_at TIMESTAMPTZ NOT NULL
    , revoked_at TIMESTAMPTZ
    , revoked_reason TEXT COLLATE "C" NOT NULL DEFAULT ''
    , login_config_version TEXT COLLATE "C" NOT NULL DEFAULT ''
    , issuer TEXT COLLATE "C" NOT NULL DEFAULT ''
    , idp_id TEXT COLLATE "C" NOT NULL DEFAULT ''

    , PRIMARY KEY (project_id, id)
    , FOREIGN KEY (project_id, user_id)
        REFERENCES zitadel_nextgen.users (project_id, id)
        ON DELETE CASCADE
);

-- A revoke walks a delegation's children.
CREATE INDEX idx_delegations_parent
    ON zitadel_nextgen.delegations (project_id, parent_id);

-- listDelegations filters a project's delegations by user or by client.
CREATE INDEX idx_delegations_user
    ON zitadel_nextgen.delegations (project_id, user_id, id);
CREATE INDEX idx_delegations_client
    ON zitadel_nextgen.delegations (project_id, client_id, id);

-- An undo ends the delegations given under the version it undoes.
CREATE INDEX idx_delegations_login_config_version
    ON zitadel_nextgen.delegations (project_id, login_config_version)
    WHERE login_config_version <> '';

-- A consent is a delegation: the tokens issued under it name its id.
ALTER TABLE zitadel_nextgen.consents
    ADD COLUMN delegation_id TEXT COLLATE "C" NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE zitadel_nextgen.consents DROP COLUMN IF EXISTS delegation_id;
DROP TABLE IF EXISTS zitadel_nextgen.delegations;
