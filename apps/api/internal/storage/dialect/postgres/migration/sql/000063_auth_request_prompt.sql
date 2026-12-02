-- +goose Up
-- What an authorization request asks of the sign-in (ADR 081 §8.5):
-- `prompt`, the OpenID Connect values the server knows, NULL for none;
-- `max_age`, in seconds, how long ago the person may last have signed in,
-- which `prompt=login` sets to 0, NULL for no limit; and `login_hint`, the
-- identifier the login pre-fills, NULL for none.
--
-- Nullable columns without a default change only the catalog.
ALTER TABLE zitadel_nextgen.auth_requests
    ADD COLUMN IF NOT EXISTS prompt TEXT[],
    ADD COLUMN IF NOT EXISTS max_age BIGINT,
    ADD COLUMN IF NOT EXISTS login_hint TEXT;

-- +goose Down
ALTER TABLE zitadel_nextgen.auth_requests
    DROP COLUMN IF EXISTS prompt,
    DROP COLUMN IF EXISTS max_age,
    DROP COLUMN IF EXISTS login_hint;
