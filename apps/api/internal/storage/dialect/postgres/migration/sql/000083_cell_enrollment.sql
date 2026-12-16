-- +goose Up
-- ADR 103 §7: the cells the platform knows. A platform admin adds a cell,
-- which is pending until it joins with its one-time token and its public key;
-- then it is active, later draining, and at last retired.
CREATE TABLE IF NOT EXISTS zitadel_nextgen.cells(
    id TEXT COLLATE "C" NOT NULL CHECK (id <> '')
    , jurisdiction TEXT COLLATE "C" NOT NULL CHECK (jurisdiction <> '')
    , url TEXT NOT NULL CHECK (url <> '')
    , state TEXT COLLATE "C" NOT NULL CHECK (state IN ('pending', 'active', 'draining', 'retired'))
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()
    , updated_at TIMESTAMPTZ NOT NULL DEFAULT now()

    , PRIMARY KEY (id)
);

-- A cell's one-time join token: its SHA-256 (hex), never the token. Good for
-- 15 minutes and used once.
CREATE TABLE IF NOT EXISTS zitadel_nextgen.cell_join_tokens(
    cell_id TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.cells (id) ON DELETE CASCADE
    , token_hash TEXT COLLATE "C" NOT NULL CHECK (length(token_hash) = 64)
    , expires_at TIMESTAMPTZ NOT NULL
    , used_at TIMESTAMPTZ
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()

    , PRIMARY KEY (cell_id)
);

-- The Ed25519 public keys a cell signs its calls with. key_id is the key's
-- RFC 7638 thumbprint. A key is accepted from not_before until retire_after,
-- which a newer key sets when it replaces it.
CREATE TABLE IF NOT EXISTS zitadel_nextgen.cell_keys(
    cell_id TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.cells (id) ON DELETE CASCADE
    , key_id TEXT COLLATE "C" NOT NULL CHECK (key_id <> '')
    , public_key BYTEA NOT NULL CHECK (length(public_key) = 32)
    , not_before TIMESTAMPTZ NOT NULL
    , retire_after TIMESTAMPTZ
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()

    , PRIMARY KEY (cell_id, key_id)
);

-- The jti of each assertion a cell sent, as its SHA-256 (hex), kept until the
-- assertion expires: a jti is accepted once. Recording one deletes the cell's
-- records that have expired.
CREATE TABLE IF NOT EXISTS zitadel_nextgen.cell_assertion_jtis(
    cell_id TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.cells (id) ON DELETE CASCADE
    , jti_hash TEXT COLLATE "C" NOT NULL CHECK (length(jti_hash) = 64)
    , expires_at TIMESTAMPTZ NOT NULL

    , PRIMARY KEY (cell_id, jti_hash)
);

-- A cell's own signing keys, on the cell: the Ed25519 seed encrypted with a
-- master key (a JWE), as a project's key encryption key is.
CREATE TABLE IF NOT EXISTS zitadel_nextgen.cell_signing_keys(
    cell_id TEXT COLLATE "C" NOT NULL CHECK (cell_id <> '')
    , key_id TEXT COLLATE "C" NOT NULL CHECK (key_id <> '')
    , key TEXT NOT NULL CHECK (key <> '')
    , state TEXT COLLATE "C" NOT NULL CHECK (state IN ('pending', 'active', 'retired'))
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()

    , PRIMARY KEY (cell_id, key_id)
);

-- +goose Down
DROP TABLE IF EXISTS zitadel_nextgen.cell_signing_keys;
DROP TABLE IF EXISTS zitadel_nextgen.cell_assertion_jtis;
DROP TABLE IF EXISTS zitadel_nextgen.cell_keys;
DROP TABLE IF EXISTS zitadel_nextgen.cell_join_tokens;
DROP TABLE IF EXISTS zitadel_nextgen.cells;
