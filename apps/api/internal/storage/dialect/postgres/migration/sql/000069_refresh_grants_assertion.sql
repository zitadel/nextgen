-- +goose Up
-- A grant given on an identity assertion of a trusted issuer (ADR 082,
-- amendment of 2026-12-04): no session, and no refresh token. Its
-- assertion_issuer names the issuer, and session_id and token_id are NULL. A
-- grant given at a sign-in has a session and a refresh token and no issuer.
-- One such grant per person, client and issuer, which every later assertion
-- reuses, so revoking it ends the client's tokens the way any grant's end.
ALTER TABLE zitadel_nextgen.refresh_grants
    ALTER COLUMN session_id DROP NOT NULL
    , ALTER COLUMN token_id DROP NOT NULL
    , ADD COLUMN assertion_issuer TEXT COLLATE "C"
    , ADD CONSTRAINT chk_refresh_grants_kind CHECK (
        (assertion_issuer IS NULL AND session_id IS NOT NULL AND token_id IS NOT NULL)
        OR (assertion_issuer IS NOT NULL AND assertion_issuer <> '' AND session_id IS NULL AND token_id IS NULL)
    );

CREATE UNIQUE INDEX uq_refresh_grants_assertion
    ON zitadel_nextgen.refresh_grants (project_id, user_id, client_id, assertion_issuer)
    WHERE assertion_issuer IS NOT NULL;

-- +goose Down
DELETE FROM zitadel_nextgen.refresh_grants WHERE assertion_issuer IS NOT NULL;
DROP INDEX IF EXISTS zitadel_nextgen.uq_refresh_grants_assertion;
ALTER TABLE zitadel_nextgen.refresh_grants
    DROP CONSTRAINT IF EXISTS chk_refresh_grants_kind
    , DROP COLUMN IF EXISTS assertion_issuer
    , ALTER COLUMN token_id SET NOT NULL
    , ALTER COLUMN session_id SET NOT NULL;
