-- +goose Up
-- user_activation invitations bind to an existing user; invitation_login_url
-- is the app login page used when minting their links (ADR 086 amendment).
ALTER TABLE zitadel_nextgen.projects
    ADD COLUMN invitation_login_url TEXT
        CHECK (invitation_login_url IS NULL OR invitation_login_url <> '');

ALTER TABLE zitadel_nextgen.invitations
    DROP CONSTRAINT IF EXISTS invitations_type_check;

ALTER TABLE zitadel_nextgen.invitations
    ADD CONSTRAINT invitations_type_check
        CHECK (type IN ('project_member', 'user_activation'));

-- Pending activation invites for a given user (console detail / list).
CREATE INDEX idx_invitations_project_type_user
    ON zitadel_nextgen.invitations (project_id, type, ((payload->>'user_id')))
    WHERE type = 'user_activation' AND status = 'pending';

-- +goose Down
DROP INDEX IF EXISTS zitadel_nextgen.idx_invitations_project_type_user;

-- Remove rows the restored CHECK would reject.
DELETE FROM zitadel_nextgen.invitations WHERE type = 'user_activation';

ALTER TABLE zitadel_nextgen.invitations
    DROP CONSTRAINT invitations_type_check;

ALTER TABLE zitadel_nextgen.invitations
    ADD CONSTRAINT invitations_type_check
        CHECK (type IN ('project_member'));

ALTER TABLE zitadel_nextgen.projects DROP COLUMN invitation_login_url;
