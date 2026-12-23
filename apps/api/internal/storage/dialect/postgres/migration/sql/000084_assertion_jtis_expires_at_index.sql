-- +goose Up
-- Recording a jti deletes its issuer's expired records. The DPoP proofs of a
-- project's token requests are all kept under one issuer, so without this
-- index each request reads every proof of the last minutes to find those.
CREATE INDEX IF NOT EXISTS idx_assertion_jtis_expires_at
    ON zitadel_nextgen.assertion_jtis (project_id, issuer, expires_at);

-- +goose Down
DROP INDEX IF EXISTS zitadel_nextgen.idx_assertion_jtis_expires_at;
