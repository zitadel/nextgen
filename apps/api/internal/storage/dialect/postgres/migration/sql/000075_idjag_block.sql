-- +goose Up
-- `id_jag` is no longer a protocol but a block any identity provider
-- connection may carry: a connection that only trusts an issuer for Cross App
-- Access has no `protocol`. Revisions are otherwise never updated; this drops
-- the one value the schema no longer allows, which changes what no reader
-- sees: the grant read the block already, and nothing signs in with it.
UPDATE zitadel_nextgen.idp_connection_revisions
SET document = document - 'protocol'
WHERE document ->> 'protocol' = 'id_jag';

-- +goose Down
UPDATE zitadel_nextgen.idp_connection_revisions
SET document = document || '{"protocol":"id_jag"}'::jsonb
WHERE NOT document ? 'protocol' AND document ? 'id_jag';
