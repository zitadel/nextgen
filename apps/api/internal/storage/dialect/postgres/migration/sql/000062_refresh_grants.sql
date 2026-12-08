-- +goose Up
-- A grant a client renews with refresh tokens (ADR 037, ADR 082 §2): one row
-- per authorization, whatever number of tokens it has issued. token_id is the
-- id of the current token, and previous_token_id the one it replaced at
-- rotated_at, which is answered once more for a moment and after that is a
-- stolen token's. What the grant is for is sealed in the token; the row holds
-- what a grant is found and ended by. client_id and session_id have no FK: a
-- declared client has no row, and a session that ended is read, not cascaded.
CREATE TABLE zitadel_nextgen.refresh_grants (
    project_id TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , id TEXT COLLATE "C" NOT NULL CHECK (id <> '')
    , token_id TEXT COLLATE "C" NOT NULL CHECK (token_id <> '')
    , previous_token_id TEXT COLLATE "C"
    , rotated_at TIMESTAMPTZ
    , client_id TEXT COLLATE "C" NOT NULL
    , user_id TEXT COLLATE "C" NOT NULL
    , session_id TEXT COLLATE "C" NOT NULL
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()
    , expires_at TIMESTAMPTZ NOT NULL

    , PRIMARY KEY (project_id, id)
    , FOREIGN KEY (project_id, user_id)
        REFERENCES zitadel_nextgen.users (project_id, id)
        ON DELETE CASCADE
);

-- Ending a session ends its grants.
CREATE INDEX idx_refresh_grants_session
    ON zitadel_nextgen.refresh_grants (project_id, session_id);

-- +goose Down
DROP TABLE IF EXISTS zitadel_nextgen.refresh_grants;
