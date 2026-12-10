-- +goose Up
-- The jti of each identity assertion (ID-JAG) exchanged with the jwt-bearer
-- grant: an issuer's jti is accepted once, and remembered until the
-- assertion's exp plus the clock skew allowed, after which the assertion
-- fails on its exp anyway. jti_hash is the hex SHA-256 of the jti, so a
-- caller's text of any length is stored in 64 characters. Recording an
-- assertion deletes the issuer's records that have expired.
CREATE TABLE zitadel_nextgen.assertion_jtis (
    project_id TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , issuer TEXT COLLATE "C" NOT NULL CHECK (issuer <> '')
    , jti_hash TEXT COLLATE "C" NOT NULL CHECK (length(jti_hash) = 64)
    , expires_at TIMESTAMPTZ NOT NULL

    , PRIMARY KEY (project_id, issuer, jti_hash)
);

-- +goose Down
DROP TABLE IF EXISTS zitadel_nextgen.assertion_jtis;
