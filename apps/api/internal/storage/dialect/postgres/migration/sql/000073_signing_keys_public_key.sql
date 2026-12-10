-- +goose Up
-- A signing key's public half as a JSON Web Key, stored in the clear beside
-- the sealed seed (D95), so whatever reads the row verifies a signature
-- without a key to unseal the seed: a cell checks the platform's access
-- tokens in its copy of the control plane's database. NULL on a key stored
-- before it until the server fills it in at start.
--
-- A nullable column without a default changes only the catalog.
ALTER TABLE zitadel_nextgen.signing_keys
    ADD COLUMN IF NOT EXISTS public_key TEXT;

-- +goose Down
ALTER TABLE zitadel_nextgen.signing_keys
    DROP COLUMN IF EXISTS public_key;
