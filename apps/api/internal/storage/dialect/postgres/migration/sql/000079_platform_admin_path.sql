-- +goose Up
-- ADR 099 §6 step 3: the platform operator is the platform admin. Stored
-- events name the authorization path the API now answers with, so the events
-- list keeps decoding them.
UPDATE zitadel_nextgen.events
SET metadata = jsonb_set(metadata, '{authorization,path}', '"platform_admin"')
WHERE metadata -> 'authorization' ->> 'path' = 'platform_operator';

-- +goose Down
UPDATE zitadel_nextgen.events
SET metadata = jsonb_set(metadata, '{authorization,path}', '"platform_operator"')
WHERE metadata -> 'authorization' ->> 'path' = 'platform_admin';
