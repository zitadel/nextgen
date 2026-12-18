-- +goose Up
-- ADR 099 §3: the platform project has no roles of its own; its admins are the
-- platform admins. Role assignments on the platform project object that an
-- older server wrote (its project secret's setup row, admin grants, a team
-- holding it) are revoked, so nothing resolves through them any more. The
-- rows stay, revoked, as the record of what was held.
UPDATE zitadel_nextgen.authz_assignments
SET revoked_at = now(), updated_at = now()
WHERE catalog_id = 'cat_sys_1' AND object_type = 'project'
  AND project_id = 'proj_platform' AND revoked_at IS NULL;

-- +goose Down
-- Revoked rows are not given back: which ones this migration revoked is not
-- recorded, and the server no longer writes or reads them.
SELECT 1;
