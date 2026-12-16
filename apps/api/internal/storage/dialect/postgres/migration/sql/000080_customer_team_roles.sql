-- +goose Up
-- ADR 099 §5, ADR 101: team roles are the platform's. A team of a customer
-- project is one of that project's tenants and holds no team.admin, editor or
-- viewer. Rows an older server wrote there (the migration to team roles, a
-- bootstrap user file naming a customer team, the role operations that served
-- any project) are revoked, so nothing resolves through them any more. The
-- rows stay, revoked, as the record of what was held.
UPDATE zitadel_nextgen.authz_assignments
SET revoked_at = now(), updated_at = now()
WHERE catalog_id = 'cat_sys_1' AND object_type = 'team'
  AND relation IN ('admin', 'editor', 'viewer')
  AND project_id <> 'proj_platform' AND revoked_at IS NULL;

-- +goose Down
-- Revoked rows are not given back: which ones this migration revoked is not
-- recorded, and the server no longer writes or reads them.
SELECT 1;
