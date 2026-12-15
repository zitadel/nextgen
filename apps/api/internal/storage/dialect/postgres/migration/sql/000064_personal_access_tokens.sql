-- +goose Up
-- What a personal access token's record keeps besides a token's (ADR 095):
-- the name its owner gave it, the SHA-256 of its secret, and the client of
-- the token that created it. NULL for every other kind of token.
--
-- Nullable columns without a default change only the catalog.
ALTER TABLE zitadel_nextgen.tokens
    ADD COLUMN IF NOT EXISTS name TEXT,
    ADD COLUMN IF NOT EXISTS secret_hash TEXT,
    ADD COLUMN IF NOT EXISTS client_id TEXT;

-- +goose Down
ALTER TABLE zitadel_nextgen.tokens
    DROP COLUMN IF EXISTS client_id,
    DROP COLUMN IF EXISTS secret_hash,
    DROP COLUMN IF EXISTS name;
