-- +goose Up
-- The thumbprint of the key a grant's current refresh token is bound to (RFC
-- 9449 §5, ADR 082, amendment of 2026-12-22), NULL for none. The grant holds
-- it and not the token, so a token from before the grant was bound cannot be
-- used around it.
--
-- A nullable column without a default changes only the catalog.
ALTER TABLE zitadel_nextgen.refresh_grants
    ADD COLUMN IF NOT EXISTS key_thumbprint TEXT COLLATE "C";

-- +goose Down
ALTER TABLE zitadel_nextgen.refresh_grants
    DROP COLUMN IF EXISTS key_thumbprint;
