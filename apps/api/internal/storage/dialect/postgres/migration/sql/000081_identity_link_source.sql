-- +goose Up
-- docs/design/api/on-ramp.md §2-3: an application links its own users by its
-- own id. Such a link names a source ("app:<application slug>") instead of a
-- connection, so a row holds exactly one of the two. The connection FK stays:
-- a NULL connection_id is not checked (MATCH SIMPLE).
ALTER TABLE zitadel_nextgen.idp_identity_links
    ALTER COLUMN connection_id DROP NOT NULL
    , ADD COLUMN source TEXT COLLATE "C"
    , ADD CONSTRAINT chk_idp_identity_links_connection_or_source
        CHECK ((connection_id IS NULL) <> (source IS NULL))
    , ADD CONSTRAINT chk_idp_identity_links_source
        CHECK (source IS NULL OR source LIKE 'app:_%');

-- One user per (source, subject): the app's id finds one user, as a provider
-- subject does on a connection.
CREATE UNIQUE INDEX uq_idp_identity_links_source_subject
    ON zitadel_nextgen.idp_identity_links (project_id, source, subject)
    WHERE source IS NOT NULL;

-- One link per (source, user): a token's app_sub reads the user's one id in
-- that application.
CREATE UNIQUE INDEX uq_idp_identity_links_source_user
    ON zitadel_nextgen.idp_identity_links (project_id, source, user_id)
    WHERE source IS NOT NULL;

-- +goose Down
DELETE FROM zitadel_nextgen.idp_identity_links WHERE source IS NOT NULL;
DROP INDEX IF EXISTS zitadel_nextgen.uq_idp_identity_links_source_user;
DROP INDEX IF EXISTS zitadel_nextgen.uq_idp_identity_links_source_subject;
ALTER TABLE zitadel_nextgen.idp_identity_links
    DROP CONSTRAINT IF EXISTS chk_idp_identity_links_source
    , DROP CONSTRAINT IF EXISTS chk_idp_identity_links_connection_or_source
    , DROP COLUMN IF EXISTS source
    , ALTER COLUMN connection_id SET NOT NULL;
