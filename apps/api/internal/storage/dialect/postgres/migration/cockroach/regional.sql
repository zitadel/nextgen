-- CockroachDB POC: data placement for a multi-region nextgen database.
--
-- Run once, after the baseline, on a database that already has its regions:
--
--   ALTER DATABASE <db> SET PRIMARY REGION "<home>";
--   ALTER DATABASE <db> ADD REGION "<cell>";   -- once per cell
--   ALTER DATABASE <db> PLACEMENT RESTRICTED;  -- keep a row's replicas in its region
--
-- Placement rule: a row of end-user data (users, their credentials, sessions,
-- tokens, consents, audit events, ...) is homed in the region of the gateway
-- that wrote it, so data follows the user: whoever signs up through the US
-- cell is stored in the US. A project can override that with a policy,
-- projects.data_region: when it is set, every such row of the project is homed
-- there, wherever it was written. Everything else (projects, configuration,
-- schemas, keys, the authz catalog) is GLOBAL: replicated to every region and
-- read locally everywhere, at the cost of slower writes.
--
-- New tables are schema_locked in v26.1, which blocks a locality change.
--
-- Rows already written keep their region; changing a project's policy does not
-- move them (an UPDATE of crdb_region would).

ALTER TABLE zitadel_nextgen.projects ADD COLUMN IF NOT EXISTS data_region public.crdb_internal_region NULL;

-- Configuration and catalogs: read everywhere, written rarely.
ALTER TABLE zitadel_nextgen.application_client_secrets SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.application_client_secrets SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.application_clients SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.application_clients SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.application_idempotency_keys SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.application_revisions SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.application_revisions SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.application_secret_variables SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.application_secret_variables SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.applications SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.applications SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.authz_bundle_members SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.authz_bundle_members SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.authz_bundles SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.authz_bundles SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.authz_catalogs SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.authz_catalogs SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.authz_expression_edges SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.authz_expression_edges SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.authz_relation_closure SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.authz_relation_closure SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.authz_relation_references SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.authz_relation_references SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.authz_relations SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.authz_relations SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.branding SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.branding SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.deployment_origins SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.deployment_origins SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.deployment_variable_sets SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.deployment_variable_sets SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.deployments SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.deployments SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.encryption_keys SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.encryption_keys SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.event_sink_cursors SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.event_sink_cursors SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.event_sinks SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.event_sinks SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.flow_definitions SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.flow_definitions SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.idp_connection_revisions SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.idp_connection_revisions SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.idp_connections SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.idp_connections SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.json_schemas SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.json_schemas SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.oauth_settings SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.oauth_settings SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.policies SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.policies SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.policy_revisions SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.policy_revisions SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.previews SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.previews SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.project_origins SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.project_origins SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.projects SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.projects SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.releases SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.releases SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.resource_scope_index SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.resource_scope_index SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.signing_keys SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.signing_keys SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.teams SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.teams SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.variable_sets SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.variable_sets SET LOCALITY GLOBAL;
ALTER TABLE zitadel_nextgen.variables SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.variables SET LOCALITY GLOBAL;

-- End-user data: homed per row.
ALTER TABLE zitadel_nextgen.auth_attempts SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.auth_attempts SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.auth_requests SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.auth_requests SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.checks SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.checks SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.claim_challenges SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.claim_challenges SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.consents SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.consents SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.events SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.events SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.idp_identity_links SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.idp_identity_links SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.invitations SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.invitations SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.refresh_grants SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.refresh_grants SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.search_entries SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.search_entries SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.sessions SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.sessions SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.signup_challenges SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.signup_challenges SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.signup_limits SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.signup_limits SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.team_memberships SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.team_memberships SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.tokens SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.tokens SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.user_agents SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.user_agents SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.user_attributes SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.user_attributes SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.user_passkeys SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.user_passkeys SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.user_passwords SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.user_passwords SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.user_recovery_codes SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.user_recovery_codes SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.user_totp SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.user_totp SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.users SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.users SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.authz_assignments SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.authz_assignments SET LOCALITY REGIONAL BY ROW;
ALTER TABLE zitadel_nextgen.authz_membership_edges SET (schema_locked = false);
ALTER TABLE zitadel_nextgen.authz_membership_edges SET LOCALITY REGIONAL BY ROW;
-- Written on every idempotent write, which runs in the project's home region.
ALTER TABLE zitadel_nextgen.application_idempotency_keys SET LOCALITY REGIONAL BY ROW;

-- The policy override. home_region defaults to the gateway's region; a
-- project with data_region set replaces it. projects is GLOBAL, so the lookup
-- is a local read in every region.
CREATE OR REPLACE FUNCTION zitadel_nextgen.place_by_policy() RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    pinned public.crdb_internal_region;
BEGIN
    SELECT p.data_region INTO pinned FROM zitadel_nextgen.projects p WHERE p.id = (NEW).project_id;
    IF pinned IS NOT NULL THEN
        NEW.home_region := pinned;
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.auth_attempts FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.auth_requests FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.checks FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.claim_challenges FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.consents FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.events FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.idp_identity_links FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.invitations FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.refresh_grants FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.search_entries FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.sessions FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.signup_challenges FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.signup_limits FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.team_memberships FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.tokens FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.user_agents FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.user_attributes FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.user_passkeys FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.user_passwords FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.user_recovery_codes FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.user_totp FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.users FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.authz_assignments FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
CREATE TRIGGER place_by_policy BEFORE INSERT ON zitadel_nextgen.authz_membership_edges FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.place_by_policy();
