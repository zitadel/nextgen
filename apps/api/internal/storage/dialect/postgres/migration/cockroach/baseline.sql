--
-- PostgreSQL database dump
--


-- Dumped from database version 18.3 (Debian 18.3-1.pgdg13+1)
-- Dumped by pg_dump version 18.3 (Debian 18.3-1.pgdg13+1)


--
-- Name: zitadel_nextgen; Type: SCHEMA; Schema: -; Owner: -
--




--
-- Name: flow_definition_purposes; Type: TYPE; Schema: zitadel_nextgen; Owner: -
--

CREATE TYPE zitadel_nextgen.flow_definition_purposes AS ENUM (
    'login',
    'register',
    'recovery',
    'profiling',
    'reauth',
    'link_account'
);


--
-- Name: uniqueness_scope; Type: TYPE; Schema: zitadel_nextgen; Owner: -
--

CREATE TYPE zitadel_nextgen.uniqueness_scope AS ENUM (
    'unspecified',
    'team',
    'project'
);


--
-- Name: incoming_user_attribute; Type: TYPE; Schema: zitadel_nextgen; Owner: -
--

CREATE TYPE zitadel_nextgen.incoming_user_attribute AS (
	key text,
	value jsonb,
	value_hash bytea,
	unique_scope text
);


--
-- Name: token_types; Type: TYPE; Schema: zitadel_nextgen; Owner: -
--

CREATE TYPE zitadel_nextgen.token_types AS ENUM (
    'session_token',
    'oidc_access_token',
    'saml_assertion',
    'personal_access_token',
    'project_token',
    'project_preview'
);


--
-- Name: set_session_expires_at(); Type: FUNCTION; Schema: zitadel_nextgen; Owner: -
--

CREATE FUNCTION zitadel_nextgen.set_session_expires_at() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    NEW.expires_at := (NEW).updated_at + (NEW).time_to_live;
    RETURN NEW;
END;
$$;




--
-- Name: application_client_secrets; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.application_client_secrets (
    project_id text NOT NULL,
    id text NOT NULL,
    application_client_id text NOT NULL,
    secret_hash text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT application_client_secrets_id_check CHECK ((id <> ''::text))
);


--
-- Name: application_clients; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.application_clients (
    project_id text NOT NULL,
    id text NOT NULL,
    application_id text NOT NULL,
    slug text NOT NULL,
    client_id text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT application_clients_client_id_check CHECK ((client_id <> ''::text)),
    CONSTRAINT application_clients_id_check CHECK ((id <> ''::text)),
    CONSTRAINT application_clients_slug_check CHECK ((slug <> ''::text))
);


--
-- Name: application_idempotency_keys; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.application_idempotency_keys (
    project_id text NOT NULL,
    key_hash text NOT NULL,
    request_hash text NOT NULL,
    application_id text NOT NULL,
    created boolean NOT NULL,
    client_ids text[] NOT NULL,
    created_at timestamp with time zone NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    CONSTRAINT application_idempotency_keys_key_hash_check CHECK ((key_hash <> ''::text))
);


--
-- Name: application_revisions; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.application_revisions (
    project_id text NOT NULL,
    id text NOT NULL,
    application_id text NOT NULL,
    document jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT application_revisions_document_check CHECK ((jsonb_typeof(document) = 'object'::text)),
    CONSTRAINT application_revisions_id_check CHECK ((id <> ''::text))
);


--
-- Name: application_secret_variables; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.application_secret_variables (
    project_id text NOT NULL,
    name text NOT NULL,
    application_client_id text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT application_secret_variables_name_check CHECK ((name <> ''::text))
);


--
-- Name: applications; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.applications (
    project_id text NOT NULL,
    id text NOT NULL,
    slug text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    declared boolean DEFAULT false NOT NULL,
    CONSTRAINT applications_id_check CHECK ((id <> ''::text)),
    CONSTRAINT applications_slug_check CHECK ((slug <> ''::text))
);


--
-- Name: auth_attempts; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.auth_attempts (
    project_id text NOT NULL,
    id text NOT NULL,
    handoff_token bytea,
    handed_off_at timestamp with time zone,
    session_id text,
    required_checks smallint[],
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    time_to_live interval,
    internal boolean DEFAULT false NOT NULL,
    deployment_id text,
    release_id text,
    flow_id text,
    correlation_id text,
    CONSTRAINT auth_attempts_id_check CHECK ((id <> ''::text))
);


--
-- Name: auth_requests; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.auth_requests (
    project_id text NOT NULL,
    id text NOT NULL,
    client_id text NOT NULL,
    redirect_uri text NOT NULL,
    state text NOT NULL,
    scopes text[] NOT NULL,
    code_challenge text NOT NULL,
    issuer text NOT NULL,
    deployment_id text NOT NULL,
    release_id text NOT NULL,
    binding_hash text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    code_hash text,
    user_id text,
    session_id text,
    code_expires_at timestamp with time zone,
    correlation_id text,
    resource text,
    prompt text,
    max_age bigint,
    login_hint text,
    CONSTRAINT auth_requests_id_check CHECK ((id <> ''::text))
);


--
-- Name: authz_assignments; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.authz_assignments (
    id text NOT NULL,
    project_id text NOT NULL,
    catalog_id text NOT NULL,
    principal_type text NOT NULL,
    principal_id text NOT NULL,
    object_type text NOT NULL,
    relation text NOT NULL,
    scope_kind text NOT NULL,
    scope_team_id text,
    scope_resource_id text,
    grantor_type text,
    grantor_id text,
    delegation_id text,
    expires_at timestamp with time zone,
    revoked_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT authz_assignments_check CHECK ((((scope_kind = 'project'::text) AND (scope_team_id IS NULL) AND (scope_resource_id IS NULL)) OR ((scope_kind = 'team'::text) AND (scope_team_id IS NOT NULL) AND (scope_resource_id IS NULL)) OR ((scope_kind = 'resource'::text) AND (scope_resource_id IS NOT NULL)))),
    CONSTRAINT authz_assignments_check1 CHECK ((((delegation_id IS NULL) AND (grantor_id IS NULL)) OR ((delegation_id IS NOT NULL) AND (grantor_id IS NOT NULL)))),
    CONSTRAINT authz_assignments_check2 CHECK ((NOT ((object_type = 'project'::text) AND (relation = 'team'::text) AND (expires_at IS NOT NULL)))),
    CONSTRAINT authz_assignments_id_check CHECK ((id <> ''::text)),
    CONSTRAINT authz_assignments_object_type_check CHECK ((object_type <> ''::text)),
    CONSTRAINT authz_assignments_principal_type_check CHECK ((principal_type = ANY (ARRAY['user'::text, 'team'::text, 'agent'::text, 'sk_proj'::text, 'sk_team'::text]))),
    CONSTRAINT authz_assignments_relation_check CHECK ((relation <> ''::text)),
    CONSTRAINT authz_assignments_scope_kind_check CHECK ((scope_kind = ANY (ARRAY['project'::text, 'team'::text, 'resource'::text])))
);


--
-- Name: authz_bundle_members; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.authz_bundle_members (
    catalog_id text NOT NULL,
    bundle text NOT NULL,
    object_type text NOT NULL,
    relation text NOT NULL
);


--
-- Name: authz_bundles; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.authz_bundles (
    catalog_id text NOT NULL,
    bundle text NOT NULL
);


--
-- Name: authz_catalogs; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.authz_catalogs (
    id text NOT NULL,
    catalog_kind text NOT NULL,
    owner_id text NOT NULL,
    version integer NOT NULL,
    status text NOT NULL,
    source_hash text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT authz_catalogs_catalog_kind_check CHECK ((catalog_kind = ANY (ARRAY['system'::text, 'app_group'::text]))),
    CONSTRAINT authz_catalogs_id_check CHECK ((id <> ''::text)),
    CONSTRAINT authz_catalogs_status_check CHECK ((status = ANY (ARRAY['draft'::text, 'active'::text, 'retired'::text]))),
    CONSTRAINT authz_catalogs_version_check CHECK ((version >= 1))
);


--
-- Name: authz_expression_edges; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.authz_expression_edges (
    catalog_id text NOT NULL,
    object_type text NOT NULL,
    relation text NOT NULL,
    kind text NOT NULL,
    source_object_type text,
    source_relation text,
    tupleset_object_type text,
    tupleset_relation text,
    "position" integer NOT NULL,
    CONSTRAINT authz_expression_edges_kind_check CHECK ((kind = ANY (ARRAY['direct'::text, 'computed_userset'::text, 'tuple_to_userset'::text]))),
    CONSTRAINT authz_expression_edges_position_check CHECK (("position" >= 0))
);


--
-- Name: authz_membership_edges; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.authz_membership_edges (
    project_id text NOT NULL,
    member_type text NOT NULL,
    member_id text NOT NULL,
    set_type text NOT NULL,
    set_id text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT authz_membership_edges_check CHECK (((member_type = 'user'::text) AND (set_type = 'team'::text)))
);


--
-- Name: authz_relation_closure; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.authz_relation_closure (
    catalog_id text NOT NULL,
    from_object_type text NOT NULL,
    from_relation text NOT NULL,
    to_object_type text NOT NULL,
    to_relation text NOT NULL,
    depth integer NOT NULL,
    CONSTRAINT authz_relation_closure_depth_check CHECK ((depth >= 0))
);


--
-- Name: authz_relation_references; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.authz_relation_references (
    catalog_id text NOT NULL,
    object_type text NOT NULL,
    relation text NOT NULL,
    ref_type text NOT NULL,
    ref_relation text DEFAULT ''::text NOT NULL,
    wildcard boolean DEFAULT false NOT NULL,
    condition text DEFAULT ''::text NOT NULL,
    "position" integer NOT NULL,
    CONSTRAINT authz_relation_references_position_check CHECK (("position" >= 0)),
    CONSTRAINT authz_relation_references_ref_type_check CHECK ((ref_type <> ''::text))
);


--
-- Name: authz_relations; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.authz_relations (
    catalog_id text NOT NULL,
    object_type text NOT NULL,
    relation text NOT NULL,
    kind text NOT NULL,
    CONSTRAINT authz_relations_kind_check CHECK ((kind = ANY (ARRAY['permission'::text, 'relation'::text]))),
    CONSTRAINT authz_relations_object_type_check CHECK ((object_type <> ''::text)),
    CONSTRAINT authz_relations_relation_check CHECK ((relation <> ''::text))
);


--
-- Name: branding; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.branding (
    project_id text NOT NULL,
    id text NOT NULL,
    definition jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT branding_id_check CHECK ((id <> ''::text))
);


--
-- Name: checks; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.checks (
    project_id text NOT NULL,
    id text NOT NULL,
    auth_attempt_id text,
    session_id text,
    type smallint NOT NULL,
    last_challenged_at timestamp with time zone,
    last_verified_at timestamp with time zone,
    last_failed_at timestamp with time zone,
    failure_count smallint DEFAULT 0 NOT NULL,
    challenge_payload jsonb,
    factor_payload jsonb,
    lookup_hash text,
    CONSTRAINT checks_failure_count_check CHECK ((failure_count >= 0)),
    CONSTRAINT checks_id_check CHECK ((id <> ''::text)),
    CONSTRAINT checks_type_check CHECK ((type > 0))
);


--
-- Name: claim_challenges; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.claim_challenges (
    id text NOT NULL,
    project_id text NOT NULL,
    initiating_secret_hash text NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    correlation_id text,
    CONSTRAINT claim_challenges_id_check CHECK ((id <> ''::text)),
    CONSTRAINT claim_challenges_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'completed'::text])))
);


--
-- Name: consents; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.consents (
    project_id text NOT NULL,
    id text NOT NULL,
    user_id text NOT NULL,
    client_id text NOT NULL,
    resource text NOT NULL,
    scopes text[] NOT NULL,
    declined_scopes text[] NOT NULL,
    client_digest text NOT NULL,
    session_id text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    CONSTRAINT consents_client_id_check CHECK ((client_id <> ''::text)),
    CONSTRAINT consents_id_check CHECK ((id <> ''::text))
);


--
-- Name: deployment_origins; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.deployment_origins (
    project_id text NOT NULL,
    deployment_id text NOT NULL,
    origin text NOT NULL,
    release_id text NOT NULL,
    origin_kind text NOT NULL,
    deployed_at timestamp with time zone NOT NULL,
    seq bigint NOT NULL,
    CONSTRAINT deployment_origins_origin_check CHECK ((origin <> ''::text)),
    CONSTRAINT deployment_origins_origin_kind_check CHECK ((origin_kind = ANY (ARRAY['primary'::text, 'preview'::text]))),
    CONSTRAINT deployment_origins_seq_check CHECK ((seq > 0))
);


--
-- Name: deployment_variable_sets; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.deployment_variable_sets (
    project_id text NOT NULL,
    deployment_id text NOT NULL,
    set_hash text NOT NULL
);


--
-- Name: deployments; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.deployments (
    project_id text NOT NULL,
    id text NOT NULL,
    release_id text NOT NULL,
    origin_kind text NOT NULL,
    metadata jsonb NOT NULL,
    deployed_at timestamp with time zone NOT NULL,
    CONSTRAINT deployments_id_check CHECK ((id <> ''::text)),
    CONSTRAINT deployments_metadata_check CHECK ((jsonb_typeof(metadata) = 'object'::text)),
    CONSTRAINT deployments_origin_kind_check CHECK ((origin_kind = ANY (ARRAY['primary'::text, 'preview'::text])))
);


--
-- Name: encryption_keys; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.encryption_keys (
    project_id text NOT NULL,
    id text NOT NULL,
    key text NOT NULL,
    algorithm text NOT NULL,
    state text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    activated_at timestamp with time zone,
    retired_at timestamp with time zone,
    purpose text NOT NULL,
    CONSTRAINT encryption_keys_algorithm_check CHECK ((algorithm <> ''::text)),
    CONSTRAINT encryption_keys_id_check CHECK ((id <> ''::text)),
    CONSTRAINT encryption_keys_key_check CHECK ((key <> ''::text)),
    CONSTRAINT encryption_keys_purpose_check CHECK ((purpose <> ''::text)),
    CONSTRAINT encryption_keys_state_check CHECK ((state <> ''::text))
);


--
-- Name: event_sink_cursors; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.event_sink_cursors (
    sink_id text NOT NULL,
    project_id text NOT NULL,
    last_created_at timestamp with time zone NOT NULL,
    last_event_id text NOT NULL
);


--
-- Name: event_sinks; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.event_sinks (
    id text NOT NULL,
    type text NOT NULL,
    scope text NOT NULL,
    project_id text,
    url text DEFAULT ''::text NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    CONSTRAINT event_sinks_id_check CHECK ((id <> ''::text))
);


--
-- Name: events; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.events (
    project_id text NOT NULL,
    id text NOT NULL,
    event_type text NOT NULL,
    category text NOT NULL,
    occurred_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    team_id text,
    actor_id text,
    actor_type text,
    entity_type text,
    entity_id text,
    client_id text DEFAULT ''::text NOT NULL,
    token_id text DEFAULT ''::text NOT NULL,
    delegation_type text DEFAULT ''::text NOT NULL,
    delegation_id text DEFAULT ''::text NOT NULL,
    grantor text DEFAULT ''::text NOT NULL,
    fingerprint text DEFAULT ''::text NOT NULL,
    request_id text,
    session_id text,
    flow_id text,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    operation_status text,
    status_class text,
    user_id text,
    correlation_id text,
    CONSTRAINT events_id_check CHECK ((id <> ''::text))
);


--
-- Name: flow_definitions; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.flow_definitions (
    project_id text NOT NULL,
    id text NOT NULL,
    name text NOT NULL,
    schema_version text NOT NULL,
    purposes zitadel_nextgen.flow_definition_purposes[] NOT NULL,
    definition jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT flow_definitions_id_check CHECK ((id <> ''::text)),
    CONSTRAINT flow_definitions_name_check CHECK ((name <> ''::text)),
    CONSTRAINT flow_definitions_schema_version_check CHECK ((schema_version <> ''::text))
);


--
-- Name: goose_db_version; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.goose_db_version (
    id integer GENERATED BY DEFAULT AS IDENTITY NOT NULL,
    version_id bigint NOT NULL,
    is_applied boolean NOT NULL,
    tstamp timestamp without time zone DEFAULT now() NOT NULL
);


--
-- Name: goose_db_version_id_seq; Type: SEQUENCE; Schema: zitadel_nextgen; Owner: -
--



--
-- Name: idp_connection_revisions; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.idp_connection_revisions (
    project_id text NOT NULL,
    id text NOT NULL,
    connection_id text NOT NULL,
    document jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT idp_connection_revisions_document_check CHECK ((jsonb_typeof(document) = 'object'::text)),
    CONSTRAINT idp_connection_revisions_id_check CHECK ((id <> ''::text))
);


--
-- Name: idp_connections; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.idp_connections (
    project_id text NOT NULL,
    id text NOT NULL,
    slug text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT idp_connections_id_check CHECK ((id <> ''::text)),
    CONSTRAINT idp_connections_slug_check CHECK ((slug <> ''::text))
);


--
-- Name: idp_identity_links; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.idp_identity_links (
    project_id text NOT NULL,
    id text NOT NULL,
    connection_id text NOT NULL,
    subject text NOT NULL,
    user_id text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT idp_identity_links_id_check CHECK ((id <> ''::text)),
    CONSTRAINT idp_identity_links_subject_check CHECK ((subject <> ''::text))
);


--
-- Name: invitations; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.invitations (
    project_id text NOT NULL,
    id text NOT NULL,
    type text NOT NULL,
    payload jsonb NOT NULL,
    metadata text,
    status text DEFAULT 'pending'::text NOT NULL,
    created_by text,
    created_by_type text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    journey_id text NOT NULL,
    token_hash text NOT NULL,
    responded_by text,
    responded_at timestamp with time zone,
    CONSTRAINT chk_invitations_responded CHECK (((status <> 'pending'::text) = ((responded_by IS NOT NULL) AND (responded_at IS NOT NULL)))),
    CONSTRAINT invitations_id_check CHECK ((id <> ''::text)),
    CONSTRAINT invitations_journey_id_check CHECK ((journey_id <> ''::text)),
    CONSTRAINT invitations_payload_check CHECK ((jsonb_typeof(payload) = 'object'::text)),
    CONSTRAINT invitations_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'accepted'::text, 'rejected'::text]))),
    CONSTRAINT invitations_token_hash_check CHECK ((length(token_hash) = 64)),
    CONSTRAINT invitations_type_check CHECK ((type = 'project_member'::text))
);


--
-- Name: json_schemas; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.json_schemas (
    project_id text NOT NULL,
    url text NOT NULL,
    object_type text,
    kind text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    payload json NOT NULL
);


--
-- Name: oauth_settings; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.oauth_settings (
    project_id text NOT NULL,
    id text NOT NULL,
    definition jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT oauth_settings_id_check CHECK ((id <> ''::text))
);


--
-- Name: policies; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.policies (
    project_id text NOT NULL,
    id text NOT NULL,
    operation text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT policies_id_check CHECK ((id <> ''::text)),
    CONSTRAINT policies_operation_check CHECK ((operation <> ''::text))
);


--
-- Name: policy_revisions; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.policy_revisions (
    project_id text NOT NULL,
    id text NOT NULL,
    policy_id text NOT NULL,
    config jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT policy_revisions_config_check CHECK ((jsonb_typeof(config) = 'object'::text)),
    CONSTRAINT policy_revisions_id_check CHECK ((id <> ''::text))
);


--
-- Name: previews; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.previews (
    project_id text NOT NULL,
    origin text NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone NOT NULL,
    CONSTRAINT previews_origin_check CHECK ((origin <> ''::text))
);


--
-- Name: project_origins; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.project_origins (
    project_id text NOT NULL,
    pattern text NOT NULL,
    kind text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT project_origins_kind_check CHECK ((kind = ANY (ARRAY['primary'::text, 'preview'::text]))),
    CONSTRAINT project_origins_pattern_check CHECK ((pattern <> ''::text))
);


--
-- Name: projects; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.projects (
    id text NOT NULL,
    name text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    password_hash_policy jsonb,
    CONSTRAINT projects_id_check CHECK ((id <> ''::text)),
    CONSTRAINT projects_password_hash_policy_check CHECK (((password_hash_policy IS NULL) OR (jsonb_typeof(password_hash_policy) = 'object'::text)))
);


--
-- Name: refresh_grants; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.refresh_grants (
    project_id text NOT NULL,
    id text NOT NULL,
    token_id text NOT NULL,
    previous_token_id text,
    rotated_at timestamp with time zone,
    client_id text NOT NULL,
    user_id text NOT NULL,
    session_id text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    CONSTRAINT refresh_grants_id_check CHECK ((id <> ''::text)),
    CONSTRAINT refresh_grants_token_id_check CHECK ((token_id <> ''::text))
);


--
-- Name: releases; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.releases (
    project_id text NOT NULL,
    id text NOT NULL,
    content_hash text NOT NULL,
    pointers jsonb NOT NULL,
    metadata jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    revoked_at timestamp with time zone,
    CONSTRAINT releases_content_hash_check CHECK ((length(content_hash) = 64)),
    CONSTRAINT releases_id_check CHECK ((id <> ''::text)),
    CONSTRAINT releases_metadata_check CHECK ((jsonb_typeof(metadata) = 'object'::text)),
    CONSTRAINT releases_pointers_check CHECK (((jsonb_typeof(pointers) = 'array'::text) AND (jsonb_array_length(pointers) > 0)))
);


--
-- Name: resource_scope_index; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.resource_scope_index (
    resource_id text NOT NULL,
    resource_kind text NOT NULL,
    project_id text NOT NULL,
    team_id text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT resource_scope_index_resource_id_check CHECK ((resource_id <> ''::text)),
    CONSTRAINT resource_scope_index_resource_kind_check CHECK ((resource_kind <> ''::text))
);


--
-- Name: search_entries; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.search_entries (
    project_id text NOT NULL,
    resource_kind text NOT NULL,
    search_text text NOT NULL,
    resource_key text NOT NULL,
    resource_id text NOT NULL,
    name_start boolean NOT NULL,
    title text NOT NULL,
    subtitle text DEFAULT ''::text NOT NULL,
    CONSTRAINT search_entries_resource_id_check CHECK ((resource_id <> ''::text)),
    CONSTRAINT search_entries_resource_key_check CHECK ((resource_key <> ''::text)),
    CONSTRAINT search_entries_resource_kind_check CHECK ((resource_kind <> ''::text)),
    CONSTRAINT search_entries_search_text_check CHECK ((search_text <> ''::text))
);


--
-- Name: sessions; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.sessions (
    project_id text NOT NULL,
    id text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    time_to_live interval NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    token_id text,
    user_id text,
    user_agent_id text,
    CONSTRAINT sessions_id_check CHECK ((id <> ''::text))
);


--
-- Name: signing_keys; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.signing_keys (
    project_id text NOT NULL,
    id text NOT NULL,
    key text NOT NULL,
    algorithm text NOT NULL,
    state text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    activated_at timestamp with time zone,
    retired_at timestamp with time zone,
    purpose text NOT NULL,
    CONSTRAINT signing_keys_algorithm_check CHECK ((algorithm <> ''::text)),
    CONSTRAINT signing_keys_id_check CHECK ((id <> ''::text)),
    CONSTRAINT signing_keys_key_check CHECK ((key <> ''::text)),
    CONSTRAINT signing_keys_purpose_check CHECK ((purpose <> ''::text)),
    CONSTRAINT signing_keys_state_check CHECK ((state <> ''::text))
);


--
-- Name: signup_challenges; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.signup_challenges (
    project_id text NOT NULL,
    flow_id text NOT NULL,
    id text NOT NULL,
    expires_at bigint NOT NULL,
    payload text NOT NULL,
    public text NOT NULL
);


--
-- Name: signup_limits; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.signup_limits (
    project_id text NOT NULL,
    flow_id text NOT NULL,
    window_start bigint NOT NULL,
    issued bigint NOT NULL,
    verified bigint NOT NULL
);


--
-- Name: team_memberships; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.team_memberships (
    project_id text NOT NULL,
    team_id text NOT NULL,
    user_id text NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT team_memberships_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'active'::text, 'inactive'::text, 'removed'::text])))
);


--
-- Name: teams; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.teams (
    project_id text NOT NULL,
    id text NOT NULL,
    name text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    CONSTRAINT teams_id_check CHECK ((id <> ''::text)),
    CONSTRAINT teams_name_check CHECK (((name <> ''::text) AND (length(name) <= 200))),
    CONSTRAINT teams_status_check CHECK ((status = ANY (ARRAY['active'::text, 'deactivated'::text, 'pending_purge'::text])))
);


--
-- Name: tokens; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.tokens (
    project_id text NOT NULL,
    token_id text NOT NULL,
    user_id text,
    token_type zitadel_nextgen.token_types NOT NULL,
    session_id text,
    oidc_session_id text,
    saml_session_id text,
    scope text[] NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone,
    name text,
    secret_hash text,
    client_id text,
    CONSTRAINT chk_tokens_type_identifiers CHECK ((((token_type = 'session_token'::zitadel_nextgen.token_types) AND (session_id IS NOT NULL) AND (oidc_session_id IS NULL) AND (saml_session_id IS NULL)) OR ((token_type = 'oidc_access_token'::zitadel_nextgen.token_types) AND (oidc_session_id IS NOT NULL) AND (session_id IS NULL) AND (saml_session_id IS NULL)) OR ((token_type = 'saml_assertion'::zitadel_nextgen.token_types) AND (saml_session_id IS NOT NULL) AND (session_id IS NULL) AND (oidc_session_id IS NULL)) OR ((token_type = 'personal_access_token'::zitadel_nextgen.token_types) AND (session_id IS NULL) AND (oidc_session_id IS NULL) AND (saml_session_id IS NULL)) OR ((token_type = ANY (ARRAY['project_token'::zitadel_nextgen.token_types, 'project_preview'::zitadel_nextgen.token_types])) AND (user_id IS NULL) AND (session_id IS NULL) AND (oidc_session_id IS NULL) AND (saml_session_id IS NULL)))),
    CONSTRAINT tokens_token_id_check CHECK ((token_id <> ''::text))
);


--
-- Name: user_agents; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.user_agents (
    project_id text NOT NULL,
    id text NOT NULL,
    info jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT user_agents_id_check CHECK ((id <> ''::text))
);


--
-- Name: user_attributes; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.user_attributes (
    project_id text CONSTRAINT user_attributes_project_id_not_null1 NOT NULL,
    user_id text CONSTRAINT user_attributes_user_id_not_null1 NOT NULL,
    key text CONSTRAINT user_attributes_key_not_null1 NOT NULL,
    value jsonb CONSTRAINT user_attributes_value_not_null1 NOT NULL,
    unique_team_id text,
    value_hash bytea,
    search_text text,
    CONSTRAINT user_attributes_key_check1 CHECK ((key <> ''::text)),
    CONSTRAINT user_attributes_unique_team_id_check CHECK (((value_hash IS NULL) OR (unique_team_id IS NOT NULL))),
    CONSTRAINT user_attributes_value_check1 CHECK ((jsonb_typeof(value) <> 'null'::text))
);


--
-- Name: user_passkeys; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.user_passkeys (
    project_id text NOT NULL,
    id text NOT NULL,
    user_id text NOT NULL,
    credential_id text NOT NULL,
    public_key bytea NOT NULL,
    aaguid bytea,
    attestation_type text,
    transports text[] NOT NULL,
    sign_count bigint DEFAULT 0 NOT NULL,
    backup_eligible boolean DEFAULT false NOT NULL,
    backup_state boolean DEFAULT false NOT NULL,
    name text,
    verified_at timestamp with time zone,
    last_used_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT user_passkeys_credential_id_check CHECK ((credential_id <> ''::text)),
    CONSTRAINT user_passkeys_id_check CHECK ((id <> ''::text)),
    CONSTRAINT user_passkeys_sign_count_check CHECK ((sign_count >= 0))
);


--
-- Name: user_passwords; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.user_passwords (
    project_id text NOT NULL,
    id text NOT NULL,
    user_id text NOT NULL,
    encoded_hash text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT user_passwords_encoded_hash_check CHECK ((encoded_hash <> ''::text)),
    CONSTRAINT user_passwords_id_check CHECK ((id <> ''::text))
);


--
-- Name: user_recovery_codes; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.user_recovery_codes (
    project_id text NOT NULL,
    id text NOT NULL,
    user_id text NOT NULL,
    recovery_codes text[] NOT NULL,
    last_successful_check timestamp with time zone,
    failed_attempts smallint DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT user_recovery_codes_failed_attempts_check CHECK ((failed_attempts >= 0)),
    CONSTRAINT user_recovery_codes_id_check CHECK ((id <> ''::text)),
    CONSTRAINT user_recovery_codes_recovery_codes_check CHECK ((cardinality(recovery_codes) > 0))
);


--
-- Name: user_totp; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.user_totp (
    project_id text NOT NULL,
    id text NOT NULL,
    user_id text NOT NULL,
    secret bytea NOT NULL,
    verified_at timestamp with time zone,
    last_successful_check timestamp with time zone,
    failed_attempts smallint DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT user_totp_failed_attempts_check CHECK ((failed_attempts >= 0)),
    CONSTRAINT user_totp_id_check CHECK ((id <> ''::text))
);


--
-- Name: users; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.users (
    project_id text CONSTRAINT users_project_id_not_null1 NOT NULL,
    schema_url text CONSTRAINT users_schema_url_not_null1 NOT NULL,
    id text CONSTRAINT users_id_not_null1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() CONSTRAINT users_created_at_not_null1 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() CONSTRAINT users_updated_at_not_null1 NOT NULL,
    lifecycle_owner_team_id text,
    status text DEFAULT 'active'::text CONSTRAINT users_status_not_null1 NOT NULL,
    CONSTRAINT users_id_check1 CHECK ((id <> ''::text)),
    CONSTRAINT users_status_check1 CHECK ((status = ANY (ARRAY['active'::text, 'suspended'::text, 'deactivated'::text, 'pending_purge'::text])))
);


--
-- Name: variable_sets; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.variable_sets (
    project_id text NOT NULL,
    content_hash text NOT NULL,
    entries jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT variable_sets_content_hash_check CHECK ((length(content_hash) = 64)),
    CONSTRAINT variable_sets_entries_check CHECK ((jsonb_typeof(entries) = 'object'::text))
);


--
-- Name: variables; Type: TABLE; Schema: zitadel_nextgen; Owner: -
--

CREATE TABLE zitadel_nextgen.variables (
    project_id text NOT NULL,
    name text NOT NULL,
    kind text NOT NULL,
    value jsonb NOT NULL,
    is_secret boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    modified_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT variables_kind_check CHECK ((kind = ANY (ARRAY['primary'::text, 'preview'::text]))),
    CONSTRAINT variables_name_check CHECK ((name <> ''::text)),
    CONSTRAINT variables_project_id_check CHECK ((project_id <> ''::text))
);


--
-- Name: application_client_secrets application_client_secrets_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.application_client_secrets
    ADD CONSTRAINT application_client_secrets_pkey PRIMARY KEY (project_id, id);


--
-- Name: application_clients application_clients_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.application_clients
    ADD CONSTRAINT application_clients_pkey PRIMARY KEY (project_id, id);


--
-- Name: application_idempotency_keys application_idempotency_keys_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.application_idempotency_keys
    ADD CONSTRAINT application_idempotency_keys_pkey PRIMARY KEY (project_id, key_hash);


--
-- Name: application_revisions application_revisions_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.application_revisions
    ADD CONSTRAINT application_revisions_pkey PRIMARY KEY (project_id, id);


--
-- Name: application_secret_variables application_secret_variables_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.application_secret_variables
    ADD CONSTRAINT application_secret_variables_pkey PRIMARY KEY (project_id, name);


--
-- Name: applications applications_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.applications
    ADD CONSTRAINT applications_pkey PRIMARY KEY (project_id, id);


--
-- Name: auth_attempts auth_attempts_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.auth_attempts
    ADD CONSTRAINT auth_attempts_pkey PRIMARY KEY (project_id, id);


--
-- Name: auth_attempts auth_attempts_project_id_handoff_token_key; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.auth_attempts
    ADD CONSTRAINT auth_attempts_project_id_handoff_token_key UNIQUE (project_id, handoff_token);


--
-- Name: auth_requests auth_requests_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.auth_requests
    ADD CONSTRAINT auth_requests_pkey PRIMARY KEY (project_id, id);


--
-- Name: authz_assignments authz_assignments_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_assignments
    ADD CONSTRAINT authz_assignments_pkey PRIMARY KEY (project_id, id);


--
-- Name: authz_bundle_members authz_bundle_members_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_bundle_members
    ADD CONSTRAINT authz_bundle_members_pkey PRIMARY KEY (catalog_id, bundle, object_type, relation);


--
-- Name: authz_bundles authz_bundles_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_bundles
    ADD CONSTRAINT authz_bundles_pkey PRIMARY KEY (catalog_id, bundle);


--
-- Name: authz_catalogs authz_catalogs_catalog_kind_owner_id_version_key; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_catalogs
    ADD CONSTRAINT authz_catalogs_catalog_kind_owner_id_version_key UNIQUE (catalog_kind, owner_id, version);


--
-- Name: authz_catalogs authz_catalogs_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_catalogs
    ADD CONSTRAINT authz_catalogs_pkey PRIMARY KEY (id);


--
-- Name: authz_expression_edges authz_expression_edges_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_expression_edges
    ADD CONSTRAINT authz_expression_edges_pkey PRIMARY KEY (catalog_id, object_type, relation, "position");


--
-- Name: authz_membership_edges authz_membership_edges_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_membership_edges
    ADD CONSTRAINT authz_membership_edges_pkey PRIMARY KEY (project_id, set_type, set_id, member_type, member_id);


--
-- Name: authz_relation_closure authz_relation_closure_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_relation_closure
    ADD CONSTRAINT authz_relation_closure_pkey PRIMARY KEY (catalog_id, from_object_type, from_relation, to_object_type, to_relation);


--
-- Name: authz_relation_references authz_relation_references_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_relation_references
    ADD CONSTRAINT authz_relation_references_pkey PRIMARY KEY (catalog_id, object_type, relation, "position");


--
-- Name: authz_relations authz_relations_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_relations
    ADD CONSTRAINT authz_relations_pkey PRIMARY KEY (catalog_id, object_type, relation);


--
-- Name: branding branding_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.branding
    ADD CONSTRAINT branding_pkey PRIMARY KEY (project_id, id);


--
-- Name: checks checks_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.checks
    ADD CONSTRAINT checks_pkey PRIMARY KEY (project_id, id);


--
-- Name: claim_challenges claim_challenges_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.claim_challenges
    ADD CONSTRAINT claim_challenges_pkey PRIMARY KEY (id);


--
-- Name: consents consents_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.consents
    ADD CONSTRAINT consents_pkey PRIMARY KEY (project_id, id);


--
-- Name: deployment_origins deployment_origins_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.deployment_origins
    ADD CONSTRAINT deployment_origins_pkey PRIMARY KEY (project_id, deployment_id, origin);


--
-- Name: deployment_variable_sets deployment_variable_sets_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.deployment_variable_sets
    ADD CONSTRAINT deployment_variable_sets_pkey PRIMARY KEY (project_id, deployment_id);


--
-- Name: deployments deployments_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.deployments
    ADD CONSTRAINT deployments_pkey PRIMARY KEY (project_id, id);


--
-- Name: encryption_keys encryption_keys_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.encryption_keys
    ADD CONSTRAINT encryption_keys_pkey PRIMARY KEY (project_id, id);


--
-- Name: event_sink_cursors event_sink_cursors_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.event_sink_cursors
    ADD CONSTRAINT event_sink_cursors_pkey PRIMARY KEY (sink_id, project_id);


--
-- Name: event_sinks event_sinks_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.event_sinks
    ADD CONSTRAINT event_sinks_pkey PRIMARY KEY (id);


--
-- Name: event_sinks event_sinks_type_scope_url_key; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.event_sinks
    ADD CONSTRAINT event_sinks_type_scope_url_key UNIQUE (type, scope, url);


--
-- Name: events events_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.events
    ADD CONSTRAINT events_pkey PRIMARY KEY (project_id, id);


--
-- Name: flow_definitions flow_definitions_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.flow_definitions
    ADD CONSTRAINT flow_definitions_pkey PRIMARY KEY (project_id, id);


--
-- Name: goose_db_version goose_db_version_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.goose_db_version
    ADD CONSTRAINT goose_db_version_pkey PRIMARY KEY (id);


--
-- Name: idp_connection_revisions idp_connection_revisions_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.idp_connection_revisions
    ADD CONSTRAINT idp_connection_revisions_pkey PRIMARY KEY (project_id, id);


--
-- Name: idp_connections idp_connections_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.idp_connections
    ADD CONSTRAINT idp_connections_pkey PRIMARY KEY (project_id, id);


--
-- Name: idp_identity_links idp_identity_links_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.idp_identity_links
    ADD CONSTRAINT idp_identity_links_pkey PRIMARY KEY (project_id, id);


--
-- Name: invitations invitations_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.invitations
    ADD CONSTRAINT invitations_pkey PRIMARY KEY (project_id, id);


--
-- Name: json_schemas json_schemas_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.json_schemas
    ADD CONSTRAINT json_schemas_pkey PRIMARY KEY (project_id, url);


--
-- Name: oauth_settings oauth_settings_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.oauth_settings
    ADD CONSTRAINT oauth_settings_pkey PRIMARY KEY (project_id, id);


--
-- Name: policies policies_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.policies
    ADD CONSTRAINT policies_pkey PRIMARY KEY (project_id, id);


--
-- Name: policy_revisions policy_revisions_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.policy_revisions
    ADD CONSTRAINT policy_revisions_pkey PRIMARY KEY (project_id, id);


--
-- Name: previews previews_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.previews
    ADD CONSTRAINT previews_pkey PRIMARY KEY (project_id, origin);


--
-- Name: project_origins project_origins_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.project_origins
    ADD CONSTRAINT project_origins_pkey PRIMARY KEY (project_id, pattern);


--
-- Name: projects projects_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.projects
    ADD CONSTRAINT projects_pkey PRIMARY KEY (id);


--
-- Name: refresh_grants refresh_grants_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.refresh_grants
    ADD CONSTRAINT refresh_grants_pkey PRIMARY KEY (project_id, id);


--
-- Name: releases releases_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.releases
    ADD CONSTRAINT releases_pkey PRIMARY KEY (project_id, id);


--
-- Name: resource_scope_index resource_scope_index_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.resource_scope_index
    ADD CONSTRAINT resource_scope_index_pkey PRIMARY KEY (resource_kind, project_id, resource_id);


--
-- Name: search_entries search_entries_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.search_entries
    ADD CONSTRAINT search_entries_pkey PRIMARY KEY (project_id, resource_kind, search_text, resource_key);


--
-- Name: sessions sessions_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.sessions
    ADD CONSTRAINT sessions_pkey PRIMARY KEY (project_id, id);


--
-- Name: signing_keys signing_keys_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.signing_keys
    ADD CONSTRAINT signing_keys_pkey PRIMARY KEY (project_id, id);


--
-- Name: signup_challenges signup_challenges_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.signup_challenges
    ADD CONSTRAINT signup_challenges_pkey PRIMARY KEY (project_id, flow_id);


--
-- Name: signup_limits signup_limits_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.signup_limits
    ADD CONSTRAINT signup_limits_pkey PRIMARY KEY (project_id, flow_id);


--
-- Name: team_memberships team_memberships_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.team_memberships
    ADD CONSTRAINT team_memberships_pkey PRIMARY KEY (project_id, team_id, user_id);


--
-- Name: teams teams_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.teams
    ADD CONSTRAINT teams_pkey PRIMARY KEY (project_id, id);


--
-- Name: tokens tokens_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.tokens
    ADD CONSTRAINT tokens_pkey PRIMARY KEY (project_id, token_id);


--
-- Name: user_agents user_agents_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.user_agents
    ADD CONSTRAINT user_agents_pkey PRIMARY KEY (project_id, id);


--
-- Name: user_attributes user_attributes_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.user_attributes
    ADD CONSTRAINT user_attributes_pkey PRIMARY KEY (project_id, user_id, key);


--
-- Name: user_passkeys user_passkeys_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.user_passkeys
    ADD CONSTRAINT user_passkeys_pkey PRIMARY KEY (project_id, id);


--
-- Name: user_passkeys user_passkeys_project_id_user_id_credential_id_key; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.user_passkeys
    ADD CONSTRAINT user_passkeys_project_id_user_id_credential_id_key UNIQUE (project_id, user_id, credential_id);


--
-- Name: user_passwords user_passwords_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.user_passwords
    ADD CONSTRAINT user_passwords_pkey PRIMARY KEY (project_id, id);


--
-- Name: user_recovery_codes user_recovery_codes_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.user_recovery_codes
    ADD CONSTRAINT user_recovery_codes_pkey PRIMARY KEY (project_id, id);


--
-- Name: user_recovery_codes user_recovery_codes_project_id_user_id_key; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.user_recovery_codes
    ADD CONSTRAINT user_recovery_codes_project_id_user_id_key UNIQUE (project_id, user_id);


--
-- Name: user_totp user_totp_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.user_totp
    ADD CONSTRAINT user_totp_pkey PRIMARY KEY (project_id, id);


--
-- Name: user_totp user_totp_project_id_user_id_key; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.user_totp
    ADD CONSTRAINT user_totp_project_id_user_id_key UNIQUE (project_id, user_id);


--
-- Name: users users_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (project_id, id);


--
-- Name: variable_sets variable_sets_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.variable_sets
    ADD CONSTRAINT variable_sets_pkey PRIMARY KEY (project_id, content_hash);


--
-- Name: variables variables_pkey; Type: CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.variables
    ADD CONSTRAINT variables_pkey PRIMARY KEY (project_id, name, kind);


--
-- Name: authz_assignments_one_owning_team; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX authz_assignments_one_owning_team ON zitadel_nextgen.authz_assignments USING btree (project_id) WHERE ((object_type = 'project'::text) AND (relation = 'team'::text) AND (revoked_at IS NULL));


--
-- Name: authz_assignments_unique_active; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX authz_assignments_unique_active ON zitadel_nextgen.authz_assignments USING btree (project_id, catalog_id, principal_type, principal_id, object_type, relation, scope_kind, COALESCE(scope_team_id, ''::text), COALESCE(scope_resource_id, ''::text)) WHERE ((revoked_at IS NULL) AND (delegation_id IS NULL));


--
-- Name: authz_catalogs_one_active; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX authz_catalogs_one_active ON zitadel_nextgen.authz_catalogs USING btree (catalog_kind, owner_id) WHERE (status = 'active'::text);


--
-- Name: checks_auth_attempt_type; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX checks_auth_attempt_type ON zitadel_nextgen.checks USING btree (project_id, auth_attempt_id, type);


--
-- Name: checks_lookup_hash; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX checks_lookup_hash ON zitadel_nextgen.checks USING btree (project_id, lookup_hash) WHERE (lookup_hash IS NOT NULL);


--
-- Name: checks_session; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX checks_session ON zitadel_nextgen.checks USING btree (project_id, session_id) WHERE (session_id IS NOT NULL);


--
-- Name: idx_application_client_secrets_client; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_application_client_secrets_client ON zitadel_nextgen.application_client_secrets USING btree (project_id, application_client_id, created_at);


--
-- Name: idx_authz_assignments_delegation; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_authz_assignments_delegation ON zitadel_nextgen.authz_assignments USING btree (project_id, delegation_id) WHERE (delegation_id IS NOT NULL);


--
-- Name: idx_authz_assignments_principal; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_authz_assignments_principal ON zitadel_nextgen.authz_assignments USING btree (principal_type, principal_id, project_id) WHERE (revoked_at IS NULL);


--
-- Name: idx_authz_assignments_principal_project; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_authz_assignments_principal_project ON zitadel_nextgen.authz_assignments USING btree (project_id, principal_type, principal_id) WHERE (revoked_at IS NULL);


--
-- Name: idx_authz_closure_to; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_authz_closure_to ON zitadel_nextgen.authz_relation_closure USING btree (catalog_id, to_object_type, to_relation);


--
-- Name: idx_authz_membership_edges_member; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_authz_membership_edges_member ON zitadel_nextgen.authz_membership_edges USING btree (project_id, member_type, member_id);


--
-- Name: idx_branding_project_created_at; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_branding_project_created_at ON zitadel_nextgen.branding USING btree (project_id, created_at DESC, id DESC);


--
-- Name: idx_claim_challenges_expires_at; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_claim_challenges_expires_at ON zitadel_nextgen.claim_challenges USING btree (expires_at);


--
-- Name: idx_claim_challenges_project_id; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_claim_challenges_project_id ON zitadel_nextgen.claim_challenges USING btree (project_id);


--
-- Name: idx_deployment_variable_sets_set; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_deployment_variable_sets_set ON zitadel_nextgen.deployment_variable_sets USING btree (project_id, set_hash);


--
-- Name: idx_deployments_project_deployed_at; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_deployments_project_deployed_at ON zitadel_nextgen.deployments USING btree (project_id, deployed_at DESC, id DESC);


--
-- Name: idx_deployments_project_release_deployed_at; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_deployments_project_release_deployed_at ON zitadel_nextgen.deployments USING btree (project_id, release_id, deployed_at DESC, id DESC);


--
-- Name: idx_events_project_actor_category; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_events_project_actor_category ON zitadel_nextgen.events USING btree (project_id, actor_id, category, created_at, id) WHERE (actor_id IS NOT NULL);


--
-- Name: idx_events_project_category; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_events_project_category ON zitadel_nextgen.events USING btree (project_id, category, created_at, id);


--
-- Name: idx_events_project_correlation; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_events_project_correlation ON zitadel_nextgen.events USING btree (project_id, correlation_id, created_at, id) WHERE (correlation_id IS NOT NULL);


--
-- Name: idx_events_project_created_at_id; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_events_project_created_at_id ON zitadel_nextgen.events USING btree (project_id, created_at, id);


--
-- Name: idx_events_project_entity_category; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_events_project_entity_category ON zitadel_nextgen.events USING btree (project_id, entity_id, category, created_at, id) WHERE (entity_id IS NOT NULL);


--
-- Name: idx_events_project_entity_type_category; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_events_project_entity_type_category ON zitadel_nextgen.events USING btree (project_id, entity_type, category, created_at, id) WHERE (entity_type IS NOT NULL);


--
-- Name: idx_events_project_flow; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_events_project_flow ON zitadel_nextgen.events USING btree (project_id, flow_id, created_at, id) WHERE (flow_id IS NOT NULL);


--
-- Name: idx_events_project_operation_status; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_events_project_operation_status ON zitadel_nextgen.events USING btree (project_id, operation_status, created_at, id) WHERE (operation_status IS NOT NULL);


--
-- Name: idx_events_project_request; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_events_project_request ON zitadel_nextgen.events USING btree (project_id, request_id, created_at, id) WHERE (request_id IS NOT NULL);


--
-- Name: idx_events_project_session_category; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_events_project_session_category ON zitadel_nextgen.events USING btree (project_id, session_id, category, created_at, id) WHERE (session_id IS NOT NULL);


--
-- Name: idx_events_project_status; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_events_project_status ON zitadel_nextgen.events USING btree (project_id, status_class, created_at, id) WHERE (status_class IS NOT NULL);


--
-- Name: idx_events_project_type; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_events_project_type ON zitadel_nextgen.events USING btree (project_id, event_type, created_at, id);


--
-- Name: idx_events_project_user_category; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_events_project_user_category ON zitadel_nextgen.events USING btree (project_id, user_id, category, created_at, id) WHERE (user_id IS NOT NULL);


--
-- Name: idx_flow_definitions_name_revision; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX idx_flow_definitions_name_revision ON zitadel_nextgen.flow_definitions USING btree (project_id, name, created_at);


--
-- Name: idx_flow_definitions_project_purposes; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_flow_definitions_project_purposes ON zitadel_nextgen.flow_definitions USING gin (purposes);


--
-- Name: idx_idp_connections_project_created_at; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_idp_connections_project_created_at ON zitadel_nextgen.idp_connections USING btree (project_id, created_at, id);


--
-- Name: idx_idp_identity_links_project_user; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_idp_identity_links_project_user ON zitadel_nextgen.idp_identity_links USING btree (project_id, user_id);


--
-- Name: idx_invitations_project_created_at; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_invitations_project_created_at ON zitadel_nextgen.invitations USING btree (project_id, created_at DESC, id DESC);


--
-- Name: idx_invitations_project_status_expires_at; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_invitations_project_status_expires_at ON zitadel_nextgen.invitations USING btree (project_id, status, expires_at);


--
-- Name: idx_json_schemas_object_type_revision; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX idx_json_schemas_object_type_revision ON zitadel_nextgen.json_schemas USING btree (project_id, object_type, created_at);


--
-- Name: idx_oauth_settings_project_created_at; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_oauth_settings_project_created_at ON zitadel_nextgen.oauth_settings USING btree (project_id, created_at DESC, id DESC);


--
-- Name: idx_previews_project_created_at; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_previews_project_created_at ON zitadel_nextgen.previews USING btree (project_id, created_at DESC, origin DESC);


--
-- Name: idx_previews_project_expires_at; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_previews_project_expires_at ON zitadel_nextgen.previews USING btree (project_id, expires_at, origin);


--
-- Name: idx_projects_created_at; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_projects_created_at ON zitadel_nextgen.projects USING btree (created_at, id);


--
-- Name: idx_refresh_grants_session; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_refresh_grants_session ON zitadel_nextgen.refresh_grants USING btree (project_id, session_id);


--
-- Name: idx_refresh_grants_user_client; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_refresh_grants_user_client ON zitadel_nextgen.refresh_grants USING btree (project_id, user_id, client_id);


--
-- Name: idx_releases_project_created_at; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_releases_project_created_at ON zitadel_nextgen.releases USING btree (project_id, created_at DESC, id DESC);


--
-- Name: idx_resource_scope_index_project; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_resource_scope_index_project ON zitadel_nextgen.resource_scope_index USING btree (project_id);


--
-- Name: idx_resource_scope_index_resource; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_resource_scope_index_resource ON zitadel_nextgen.resource_scope_index USING btree (resource_id);


--
-- Name: idx_search_entries_key; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_search_entries_key ON zitadel_nextgen.search_entries USING btree (project_id, resource_kind, resource_key);


--
-- Name: idx_sessions_created_at; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_sessions_created_at ON zitadel_nextgen.sessions USING btree (project_id, created_at, id);


--
-- Name: idx_sessions_token; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX idx_sessions_token ON zitadel_nextgen.sessions USING btree (project_id, token_id) WHERE (token_id IS NOT NULL);


--
-- Name: idx_sessions_user; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_sessions_user ON zitadel_nextgen.sessions USING btree (project_id, user_id);


--
-- Name: idx_signup_challenges_project_expires_at; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_signup_challenges_project_expires_at ON zitadel_nextgen.signup_challenges USING btree (project_id, expires_at);


--
-- Name: idx_signup_limits_project_window_start; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_signup_limits_project_window_start ON zitadel_nextgen.signup_limits USING btree (project_id, window_start);


--
-- Name: idx_team_memberships_user; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_team_memberships_user ON zitadel_nextgen.team_memberships USING btree (project_id, user_id);


--
-- Name: idx_tokens_session; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_tokens_session ON zitadel_nextgen.tokens USING btree (project_id, session_id) WHERE (session_id IS NOT NULL);


--
-- Name: idx_tokens_user; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_tokens_user ON zitadel_nextgen.tokens USING btree (project_id, user_id) WHERE (user_id IS NOT NULL);


--
-- Name: idx_user_attributes_array_search; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_user_attributes_array_search ON zitadel_nextgen.user_attributes USING gin (project_id, key, value) WHERE (jsonb_typeof(value) = 'array'::text);


--
-- Name: idx_user_attributes_scalar; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_user_attributes_scalar ON zitadel_nextgen.user_attributes USING btree (project_id, key, value, user_id) WHERE (jsonb_typeof(value) = ANY (ARRAY['string'::text, 'number'::text, 'boolean'::text]));


--
-- Name: idx_user_attributes_search; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_user_attributes_search ON zitadel_nextgen.user_attributes USING btree (project_id, key, search_text, user_id) WHERE (search_text IS NOT NULL);


--
-- Name: idx_user_attributes_unique; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX idx_user_attributes_unique ON zitadel_nextgen.user_attributes USING btree (project_id, key, value_hash, unique_team_id) WHERE (value_hash IS NOT NULL);


--
-- Name: idx_users_lifecycle_owner_team_id; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_users_lifecycle_owner_team_id ON zitadel_nextgen.users USING btree (project_id, lifecycle_owner_team_id) WHERE (lifecycle_owner_team_id IS NOT NULL);


--
-- Name: idx_users_schema_url; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE INDEX idx_users_schema_url ON zitadel_nextgen.users USING btree (project_id, schema_url);


--
-- Name: uq_application_clients_application_slug; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_application_clients_application_slug ON zitadel_nextgen.application_clients USING btree (project_id, application_id, slug);


--
-- Name: uq_application_clients_project_client_id; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_application_clients_project_client_id ON zitadel_nextgen.application_clients USING btree (project_id, client_id);


--
-- Name: uq_application_revisions_application_created_at; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_application_revisions_application_created_at ON zitadel_nextgen.application_revisions USING btree (project_id, application_id, created_at);


--
-- Name: uq_applications_project_slug; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_applications_project_slug ON zitadel_nextgen.applications USING btree (project_id, slug);


--
-- Name: uq_auth_requests_code_hash; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_auth_requests_code_hash ON zitadel_nextgen.auth_requests USING btree (project_id, code_hash);


--
-- Name: uq_consents_user_client_resource; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_consents_user_client_resource ON zitadel_nextgen.consents USING btree (project_id, user_id, client_id, resource);


--
-- Name: uq_cookie_encryption_keys_active_per_project; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_cookie_encryption_keys_active_per_project ON zitadel_nextgen.encryption_keys USING btree (project_id) WHERE ((state = 'active'::text) AND (purpose = 'cookie'::text));


--
-- Name: uq_deployment_origins_seq; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_deployment_origins_seq ON zitadel_nextgen.deployment_origins USING btree (project_id, origin, seq);


--
-- Name: uq_idp_connection_revisions_connection_created_at; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_idp_connection_revisions_connection_created_at ON zitadel_nextgen.idp_connection_revisions USING btree (project_id, connection_id, created_at);


--
-- Name: uq_idp_connections_project_slug; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_idp_connections_project_slug ON zitadel_nextgen.idp_connections USING btree (project_id, slug);


--
-- Name: uq_idp_identity_links_connection_subject; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_idp_identity_links_connection_subject ON zitadel_nextgen.idp_identity_links USING btree (project_id, connection_id, subject);


--
-- Name: uq_invitations_token_hash; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_invitations_token_hash ON zitadel_nextgen.invitations USING btree (token_hash);


--
-- Name: uq_keks_active_per_project; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_keks_active_per_project ON zitadel_nextgen.encryption_keys USING btree (project_id) WHERE ((state = 'active'::text) AND (purpose = 'kek'::text));


--
-- Name: uq_policies_project_operation; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_policies_project_operation ON zitadel_nextgen.policies USING btree (project_id, operation);


--
-- Name: uq_policy_revisions_policy_created_at; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_policy_revisions_policy_created_at ON zitadel_nextgen.policy_revisions USING btree (project_id, policy_id, created_at);


--
-- Name: uq_releases_project_content_hash; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_releases_project_content_hash ON zitadel_nextgen.releases USING btree (project_id, content_hash);


--
-- Name: uq_secret_encryption_keys_active_per_project; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_secret_encryption_keys_active_per_project ON zitadel_nextgen.encryption_keys USING btree (project_id) WHERE ((state = 'active'::text) AND (purpose = 'secret'::text));


--
-- Name: uq_teams_project_name; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_teams_project_name ON zitadel_nextgen.teams USING btree (project_id, lower(name));


--
-- Name: uq_token_encryption_keys_active_per_project; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_token_encryption_keys_active_per_project ON zitadel_nextgen.encryption_keys USING btree (project_id) WHERE ((state = 'active'::text) AND (purpose = 'token'::text));


--
-- Name: uq_token_signing_keys_active_per_project; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_token_signing_keys_active_per_project ON zitadel_nextgen.signing_keys USING btree (project_id) WHERE ((state = 'active'::text) AND (purpose = 'token'::text));


--
-- Name: uq_user_passwords_user_created_at; Type: INDEX; Schema: zitadel_nextgen; Owner: -
--

CREATE UNIQUE INDEX uq_user_passwords_user_created_at ON zitadel_nextgen.user_passwords USING btree (project_id, user_id, created_at);


--
-- Name: sessions trg_sessions_set_expires_at; Type: TRIGGER; Schema: zitadel_nextgen; Owner: -
--

CREATE TRIGGER trg_sessions_set_expires_at BEFORE INSERT OR UPDATE ON zitadel_nextgen.sessions FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.set_session_expires_at();


--
-- Name: applications applications_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.applications
    ADD CONSTRAINT applications_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: auth_attempts auth_attempts_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.auth_attempts
    ADD CONSTRAINT auth_attempts_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: auth_requests auth_requests_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.auth_requests
    ADD CONSTRAINT auth_requests_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: authz_assignments authz_assignments_catalog_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_assignments
    ADD CONSTRAINT authz_assignments_catalog_id_fkey FOREIGN KEY (catalog_id) REFERENCES zitadel_nextgen.authz_catalogs(id) ON DELETE RESTRICT;


--
-- Name: authz_assignments authz_assignments_catalog_id_object_type_relation_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_assignments
    ADD CONSTRAINT authz_assignments_catalog_id_object_type_relation_fkey FOREIGN KEY (catalog_id, object_type, relation) REFERENCES zitadel_nextgen.authz_relations(catalog_id, object_type, relation);


--
-- Name: authz_assignments authz_assignments_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_assignments
    ADD CONSTRAINT authz_assignments_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: authz_assignments authz_assignments_project_id_scope_team_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_assignments
    ADD CONSTRAINT authz_assignments_project_id_scope_team_id_fkey FOREIGN KEY (project_id, scope_team_id) REFERENCES zitadel_nextgen.teams(project_id, id) ON DELETE CASCADE;


--
-- Name: authz_bundle_members authz_bundle_members_catalog_id_bundle_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_bundle_members
    ADD CONSTRAINT authz_bundle_members_catalog_id_bundle_fkey FOREIGN KEY (catalog_id, bundle) REFERENCES zitadel_nextgen.authz_bundles(catalog_id, bundle) ON DELETE CASCADE;


--
-- Name: authz_bundle_members authz_bundle_members_catalog_id_object_type_relation_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_bundle_members
    ADD CONSTRAINT authz_bundle_members_catalog_id_object_type_relation_fkey FOREIGN KEY (catalog_id, object_type, relation) REFERENCES zitadel_nextgen.authz_relations(catalog_id, object_type, relation);


--
-- Name: authz_bundles authz_bundles_catalog_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_bundles
    ADD CONSTRAINT authz_bundles_catalog_id_fkey FOREIGN KEY (catalog_id) REFERENCES zitadel_nextgen.authz_catalogs(id) ON DELETE CASCADE;


--
-- Name: authz_expression_edges authz_expression_edges_catalog_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_expression_edges
    ADD CONSTRAINT authz_expression_edges_catalog_id_fkey FOREIGN KEY (catalog_id) REFERENCES zitadel_nextgen.authz_catalogs(id) ON DELETE CASCADE;


--
-- Name: authz_expression_edges authz_expression_edges_catalog_id_object_type_relation_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_expression_edges
    ADD CONSTRAINT authz_expression_edges_catalog_id_object_type_relation_fkey FOREIGN KEY (catalog_id, object_type, relation) REFERENCES zitadel_nextgen.authz_relations(catalog_id, object_type, relation) ON DELETE CASCADE;


--
-- Name: authz_membership_edges authz_membership_edges_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_membership_edges
    ADD CONSTRAINT authz_membership_edges_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: authz_membership_edges authz_membership_edges_project_id_set_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_membership_edges
    ADD CONSTRAINT authz_membership_edges_project_id_set_id_fkey FOREIGN KEY (project_id, set_id) REFERENCES zitadel_nextgen.teams(project_id, id) ON DELETE CASCADE;


--
-- Name: authz_relation_closure authz_relation_closure_catalog_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_relation_closure
    ADD CONSTRAINT authz_relation_closure_catalog_id_fkey FOREIGN KEY (catalog_id) REFERENCES zitadel_nextgen.authz_catalogs(id) ON DELETE CASCADE;


--
-- Name: authz_relation_closure authz_relation_closure_catalog_id_from_object_type_from_re_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_relation_closure
    ADD CONSTRAINT authz_relation_closure_catalog_id_from_object_type_from_re_fkey FOREIGN KEY (catalog_id, from_object_type, from_relation) REFERENCES zitadel_nextgen.authz_relations(catalog_id, object_type, relation);


--
-- Name: authz_relation_closure authz_relation_closure_catalog_id_to_object_type_to_relati_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_relation_closure
    ADD CONSTRAINT authz_relation_closure_catalog_id_to_object_type_to_relati_fkey FOREIGN KEY (catalog_id, to_object_type, to_relation) REFERENCES zitadel_nextgen.authz_relations(catalog_id, object_type, relation);


--
-- Name: authz_relation_references authz_relation_references_catalog_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_relation_references
    ADD CONSTRAINT authz_relation_references_catalog_id_fkey FOREIGN KEY (catalog_id) REFERENCES zitadel_nextgen.authz_catalogs(id) ON DELETE CASCADE;


--
-- Name: authz_relation_references authz_relation_references_catalog_id_object_type_relation_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_relation_references
    ADD CONSTRAINT authz_relation_references_catalog_id_object_type_relation_fkey FOREIGN KEY (catalog_id, object_type, relation) REFERENCES zitadel_nextgen.authz_relations(catalog_id, object_type, relation) ON DELETE CASCADE;


--
-- Name: authz_relations authz_relations_catalog_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.authz_relations
    ADD CONSTRAINT authz_relations_catalog_id_fkey FOREIGN KEY (catalog_id) REFERENCES zitadel_nextgen.authz_catalogs(id) ON DELETE CASCADE;


--
-- Name: branding branding_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.branding
    ADD CONSTRAINT branding_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: checks checks_project_id_auth_attempt_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.checks
    ADD CONSTRAINT checks_project_id_auth_attempt_id_fkey FOREIGN KEY (project_id, auth_attempt_id) REFERENCES zitadel_nextgen.auth_attempts(project_id, id) ON DELETE CASCADE;


--
-- Name: checks checks_project_id_session_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.checks
    ADD CONSTRAINT checks_project_id_session_id_fkey FOREIGN KEY (project_id, session_id) REFERENCES zitadel_nextgen.sessions(project_id, id) ON DELETE CASCADE;


--
-- Name: claim_challenges claim_challenges_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.claim_challenges
    ADD CONSTRAINT claim_challenges_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: consents consents_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.consents
    ADD CONSTRAINT consents_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: consents consents_project_id_user_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.consents
    ADD CONSTRAINT consents_project_id_user_id_fkey FOREIGN KEY (project_id, user_id) REFERENCES zitadel_nextgen.users(project_id, id) ON DELETE CASCADE;


--
-- Name: deployment_origins deployment_origins_project_id_deployment_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.deployment_origins
    ADD CONSTRAINT deployment_origins_project_id_deployment_id_fkey FOREIGN KEY (project_id, deployment_id) REFERENCES zitadel_nextgen.deployments(project_id, id) ON DELETE CASCADE;


--
-- Name: deployments deployments_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.deployments
    ADD CONSTRAINT deployments_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: deployments deployments_project_id_release_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.deployments
    ADD CONSTRAINT deployments_project_id_release_id_fkey FOREIGN KEY (project_id, release_id) REFERENCES zitadel_nextgen.releases(project_id, id);


--
-- Name: encryption_keys encryption_keys_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.encryption_keys
    ADD CONSTRAINT encryption_keys_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: event_sink_cursors event_sink_cursors_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.event_sink_cursors
    ADD CONSTRAINT event_sink_cursors_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: event_sink_cursors event_sink_cursors_sink_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.event_sink_cursors
    ADD CONSTRAINT event_sink_cursors_sink_id_fkey FOREIGN KEY (sink_id) REFERENCES zitadel_nextgen.event_sinks(id);


--
-- Name: application_client_secrets fk_application_client_secrets_client; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.application_client_secrets
    ADD CONSTRAINT fk_application_client_secrets_client FOREIGN KEY (project_id, application_client_id) REFERENCES zitadel_nextgen.application_clients(project_id, id) ON DELETE CASCADE;


--
-- Name: application_clients fk_application_clients_application; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.application_clients
    ADD CONSTRAINT fk_application_clients_application FOREIGN KEY (project_id, application_id) REFERENCES zitadel_nextgen.applications(project_id, id) ON DELETE CASCADE;


--
-- Name: application_idempotency_keys fk_application_idempotency_keys_application; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.application_idempotency_keys
    ADD CONSTRAINT fk_application_idempotency_keys_application FOREIGN KEY (project_id, application_id) REFERENCES zitadel_nextgen.applications(project_id, id) ON DELETE CASCADE;


--
-- Name: application_revisions fk_application_revisions_application; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.application_revisions
    ADD CONSTRAINT fk_application_revisions_application FOREIGN KEY (project_id, application_id) REFERENCES zitadel_nextgen.applications(project_id, id) ON DELETE CASCADE;


--
-- Name: application_secret_variables fk_application_secret_variables_client; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.application_secret_variables
    ADD CONSTRAINT fk_application_secret_variables_client FOREIGN KEY (project_id, application_client_id) REFERENCES zitadel_nextgen.application_clients(project_id, id) ON DELETE CASCADE;


--
-- Name: deployment_variable_sets fk_deployment_variable_sets_deployment; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.deployment_variable_sets
    ADD CONSTRAINT fk_deployment_variable_sets_deployment FOREIGN KEY (project_id, deployment_id) REFERENCES zitadel_nextgen.deployments(project_id, id) ON DELETE CASCADE;


--
-- Name: deployment_variable_sets fk_deployment_variable_sets_project; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.deployment_variable_sets
    ADD CONSTRAINT fk_deployment_variable_sets_project FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: deployment_variable_sets fk_deployment_variable_sets_set; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.deployment_variable_sets
    ADD CONSTRAINT fk_deployment_variable_sets_set FOREIGN KEY (project_id, set_hash) REFERENCES zitadel_nextgen.variable_sets(project_id, content_hash);


--
-- Name: flow_definitions fk_flow_definitions_project; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.flow_definitions
    ADD CONSTRAINT fk_flow_definitions_project FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: idp_connection_revisions fk_idp_connection_revisions_connection; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.idp_connection_revisions
    ADD CONSTRAINT fk_idp_connection_revisions_connection FOREIGN KEY (project_id, connection_id) REFERENCES zitadel_nextgen.idp_connections(project_id, id) ON DELETE CASCADE;


--
-- Name: idp_identity_links fk_idp_identity_links_connection; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.idp_identity_links
    ADD CONSTRAINT fk_idp_identity_links_connection FOREIGN KEY (project_id, connection_id) REFERENCES zitadel_nextgen.idp_connections(project_id, id);


--
-- Name: idp_identity_links fk_idp_identity_links_user; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.idp_identity_links
    ADD CONSTRAINT fk_idp_identity_links_user FOREIGN KEY (project_id, user_id) REFERENCES zitadel_nextgen.users(project_id, id) ON DELETE CASCADE;


--
-- Name: policy_revisions fk_policy_revisions_policy; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.policy_revisions
    ADD CONSTRAINT fk_policy_revisions_policy FOREIGN KEY (project_id, policy_id) REFERENCES zitadel_nextgen.policies(project_id, id) ON DELETE CASCADE;


--
-- Name: sessions fk_sessions_user; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.sessions
    ADD CONSTRAINT fk_sessions_user FOREIGN KEY (project_id, user_id) REFERENCES zitadel_nextgen.users(project_id, id) ON DELETE CASCADE;


--
-- Name: signup_challenges fk_signup_challenges_project; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.signup_challenges
    ADD CONSTRAINT fk_signup_challenges_project FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: signup_limits fk_signup_limits_project; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.signup_limits
    ADD CONSTRAINT fk_signup_limits_project FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: team_memberships fk_team_memberships_project; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.team_memberships
    ADD CONSTRAINT fk_team_memberships_project FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: users fk_users_project; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.users
    ADD CONSTRAINT fk_users_project FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: idp_connections idp_connections_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.idp_connections
    ADD CONSTRAINT idp_connections_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: invitations invitations_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.invitations
    ADD CONSTRAINT invitations_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: json_schemas json_schemas_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.json_schemas
    ADD CONSTRAINT json_schemas_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: oauth_settings oauth_settings_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.oauth_settings
    ADD CONSTRAINT oauth_settings_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: policies policies_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.policies
    ADD CONSTRAINT policies_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: previews previews_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.previews
    ADD CONSTRAINT previews_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: project_origins project_origins_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.project_origins
    ADD CONSTRAINT project_origins_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: refresh_grants refresh_grants_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.refresh_grants
    ADD CONSTRAINT refresh_grants_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: refresh_grants refresh_grants_project_id_user_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.refresh_grants
    ADD CONSTRAINT refresh_grants_project_id_user_id_fkey FOREIGN KEY (project_id, user_id) REFERENCES zitadel_nextgen.users(project_id, id) ON DELETE CASCADE;


--
-- Name: releases releases_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.releases
    ADD CONSTRAINT releases_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: resource_scope_index resource_scope_index_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.resource_scope_index
    ADD CONSTRAINT resource_scope_index_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: resource_scope_index resource_scope_index_project_id_team_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.resource_scope_index
    ADD CONSTRAINT resource_scope_index_project_id_team_id_fkey FOREIGN KEY (project_id, team_id) REFERENCES zitadel_nextgen.teams(project_id, id) ON DELETE CASCADE;


--
-- Name: search_entries search_entries_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.search_entries
    ADD CONSTRAINT search_entries_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: sessions sessions_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.sessions
    ADD CONSTRAINT sessions_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: sessions sessions_project_id_user_agent_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.sessions
    ADD CONSTRAINT sessions_project_id_user_agent_id_fkey FOREIGN KEY (project_id, user_agent_id) REFERENCES zitadel_nextgen.user_agents(project_id, id);


--
-- Name: signing_keys signing_keys_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.signing_keys
    ADD CONSTRAINT signing_keys_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: team_memberships team_memberships_project_id_team_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.team_memberships
    ADD CONSTRAINT team_memberships_project_id_team_id_fkey FOREIGN KEY (project_id, team_id) REFERENCES zitadel_nextgen.teams(project_id, id) ON DELETE RESTRICT;


--
-- Name: team_memberships team_memberships_project_id_user_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.team_memberships
    ADD CONSTRAINT team_memberships_project_id_user_id_fkey FOREIGN KEY (project_id, user_id) REFERENCES zitadel_nextgen.users(project_id, id) ON DELETE RESTRICT;


--
-- Name: teams teams_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.teams
    ADD CONSTRAINT teams_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: tokens tokens_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.tokens
    ADD CONSTRAINT tokens_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: tokens tokens_project_id_user_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.tokens
    ADD CONSTRAINT tokens_project_id_user_id_fkey FOREIGN KEY (project_id, user_id) REFERENCES zitadel_nextgen.users(project_id, id) ON DELETE CASCADE;


--
-- Name: user_agents user_agents_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.user_agents
    ADD CONSTRAINT user_agents_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: user_attributes user_attributes_project_id_user_id_fkey1; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.user_attributes
    ADD CONSTRAINT user_attributes_project_id_user_id_fkey1 FOREIGN KEY (project_id, user_id) REFERENCES zitadel_nextgen.users(project_id, id) ON DELETE CASCADE;


--
-- Name: user_passkeys user_passkeys_project_id_user_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.user_passkeys
    ADD CONSTRAINT user_passkeys_project_id_user_id_fkey FOREIGN KEY (project_id, user_id) REFERENCES zitadel_nextgen.users(project_id, id) ON DELETE CASCADE;


--
-- Name: user_passwords user_passwords_project_id_user_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.user_passwords
    ADD CONSTRAINT user_passwords_project_id_user_id_fkey FOREIGN KEY (project_id, user_id) REFERENCES zitadel_nextgen.users(project_id, id) ON DELETE CASCADE;


--
-- Name: user_recovery_codes user_recovery_codes_project_id_user_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.user_recovery_codes
    ADD CONSTRAINT user_recovery_codes_project_id_user_id_fkey FOREIGN KEY (project_id, user_id) REFERENCES zitadel_nextgen.users(project_id, id) ON DELETE CASCADE;


--
-- Name: user_totp user_totp_project_id_user_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.user_totp
    ADD CONSTRAINT user_totp_project_id_user_id_fkey FOREIGN KEY (project_id, user_id) REFERENCES zitadel_nextgen.users(project_id, id) ON DELETE CASCADE;


--
-- Name: users users_lifecycle_owner_team_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.users
    ADD CONSTRAINT users_lifecycle_owner_team_fkey FOREIGN KEY (project_id, lifecycle_owner_team_id) REFERENCES zitadel_nextgen.teams(project_id, id) ON DELETE RESTRICT;


--
-- Name: users users_project_id_schema_url_fkey1; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.users
    ADD CONSTRAINT users_project_id_schema_url_fkey1 FOREIGN KEY (project_id, schema_url) REFERENCES zitadel_nextgen.json_schemas(project_id, url) ON DELETE RESTRICT;


--
-- Name: variable_sets variable_sets_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.variable_sets
    ADD CONSTRAINT variable_sets_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- Name: variables variables_project_id_fkey; Type: FK CONSTRAINT; Schema: zitadel_nextgen; Owner: -
--

ALTER TABLE ONLY zitadel_nextgen.variables
    ADD CONSTRAINT variables_project_id_fkey FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects(id) ON DELETE CASCADE;


--
-- PostgreSQL database dump complete
--


--
-- PostgreSQL database dump
--


-- Dumped from database version 18.3 (Debian 18.3-1.pgdg13+1)
-- Dumped by pg_dump version 18.3 (Debian 18.3-1.pgdg13+1)


--
-- Data for Name: projects; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: applications; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: application_clients; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: application_client_secrets; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: application_idempotency_keys; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: application_revisions; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: application_secret_variables; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: auth_attempts; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: auth_requests; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: authz_catalogs; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--

INSERT INTO zitadel_nextgen.authz_catalogs (id, catalog_kind, owner_id, version, status, source_hash, created_at) VALUES ('cat_sys_1', 'system', 'system', 1, 'active', NULL, '2026-12-03 18:26:28.390685+00');


--
-- Data for Name: authz_relations; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--

INSERT INTO zitadel_nextgen.authz_relations (catalog_id, object_type, relation, kind) VALUES ('cat_sys_1', 'team', 'member', 'relation');
INSERT INTO zitadel_nextgen.authz_relations (catalog_id, object_type, relation, kind) VALUES ('cat_sys_1', 'project', 'team', 'relation');
INSERT INTO zitadel_nextgen.authz_relations (catalog_id, object_type, relation, kind) VALUES ('cat_sys_1', 'project', 'viewer', 'relation');
INSERT INTO zitadel_nextgen.authz_relations (catalog_id, object_type, relation, kind) VALUES ('cat_sys_1', 'project', 'editor', 'relation');
INSERT INTO zitadel_nextgen.authz_relations (catalog_id, object_type, relation, kind) VALUES ('cat_sys_1', 'project', 'admin', 'relation');
INSERT INTO zitadel_nextgen.authz_relations (catalog_id, object_type, relation, kind) VALUES ('cat_sys_1', 'platform', 'operator', 'relation');
INSERT INTO zitadel_nextgen.authz_relations (catalog_id, object_type, relation, kind) VALUES ('cat_sys_1', 'project', 'platform', 'relation');
INSERT INTO zitadel_nextgen.authz_relations (catalog_id, object_type, relation, kind) VALUES ('cat_sys_1', 'session', 'project', 'relation');
INSERT INTO zitadel_nextgen.authz_relations (catalog_id, object_type, relation, kind) VALUES ('cat_sys_1', 'session', 'user', 'relation');
INSERT INTO zitadel_nextgen.authz_relations (catalog_id, object_type, relation, kind) VALUES ('cat_sys_1', 'session', 'reader', 'relation');
INSERT INTO zitadel_nextgen.authz_relations (catalog_id, object_type, relation, kind) VALUES ('cat_sys_1', 'session', 'revoker', 'relation');


--
-- Data for Name: teams; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: authz_assignments; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: authz_bundles; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: authz_bundle_members; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: authz_expression_edges; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--

INSERT INTO zitadel_nextgen.authz_expression_edges (catalog_id, object_type, relation, kind, source_object_type, source_relation, tupleset_object_type, tupleset_relation, "position") VALUES ('cat_sys_1', 'team', 'member', 'direct', NULL, NULL, NULL, NULL, 0);
INSERT INTO zitadel_nextgen.authz_expression_edges (catalog_id, object_type, relation, kind, source_object_type, source_relation, tupleset_object_type, tupleset_relation, "position") VALUES ('cat_sys_1', 'project', 'team', 'direct', NULL, NULL, NULL, NULL, 0);
INSERT INTO zitadel_nextgen.authz_expression_edges (catalog_id, object_type, relation, kind, source_object_type, source_relation, tupleset_object_type, tupleset_relation, "position") VALUES ('cat_sys_1', 'project', 'viewer', 'direct', NULL, NULL, NULL, NULL, 0);
INSERT INTO zitadel_nextgen.authz_expression_edges (catalog_id, object_type, relation, kind, source_object_type, source_relation, tupleset_object_type, tupleset_relation, "position") VALUES ('cat_sys_1', 'project', 'viewer', 'computed_userset', 'project', 'editor', NULL, NULL, 1);
INSERT INTO zitadel_nextgen.authz_expression_edges (catalog_id, object_type, relation, kind, source_object_type, source_relation, tupleset_object_type, tupleset_relation, "position") VALUES ('cat_sys_1', 'project', 'editor', 'direct', NULL, NULL, NULL, NULL, 0);
INSERT INTO zitadel_nextgen.authz_expression_edges (catalog_id, object_type, relation, kind, source_object_type, source_relation, tupleset_object_type, tupleset_relation, "position") VALUES ('cat_sys_1', 'project', 'editor', 'computed_userset', 'project', 'admin', NULL, NULL, 1);
INSERT INTO zitadel_nextgen.authz_expression_edges (catalog_id, object_type, relation, kind, source_object_type, source_relation, tupleset_object_type, tupleset_relation, "position") VALUES ('cat_sys_1', 'project', 'admin', 'direct', NULL, NULL, NULL, NULL, 0);
INSERT INTO zitadel_nextgen.authz_expression_edges (catalog_id, object_type, relation, kind, source_object_type, source_relation, tupleset_object_type, tupleset_relation, "position") VALUES ('cat_sys_1', 'project', 'admin', 'tuple_to_userset', 'team', 'member', 'project', 'team', 1);
INSERT INTO zitadel_nextgen.authz_expression_edges (catalog_id, object_type, relation, kind, source_object_type, source_relation, tupleset_object_type, tupleset_relation, "position") VALUES ('cat_sys_1', 'platform', 'operator', 'direct', NULL, NULL, NULL, NULL, 0);
INSERT INTO zitadel_nextgen.authz_expression_edges (catalog_id, object_type, relation, kind, source_object_type, source_relation, tupleset_object_type, tupleset_relation, "position") VALUES ('cat_sys_1', 'project', 'platform', 'direct', NULL, NULL, NULL, NULL, 0);
INSERT INTO zitadel_nextgen.authz_expression_edges (catalog_id, object_type, relation, kind, source_object_type, source_relation, tupleset_object_type, tupleset_relation, "position") VALUES ('cat_sys_1', 'project', 'admin', 'tuple_to_userset', 'platform', 'operator', 'project', 'platform', 2);
INSERT INTO zitadel_nextgen.authz_expression_edges (catalog_id, object_type, relation, kind, source_object_type, source_relation, tupleset_object_type, tupleset_relation, "position") VALUES ('cat_sys_1', 'session', 'project', 'direct', NULL, NULL, NULL, NULL, 0);
INSERT INTO zitadel_nextgen.authz_expression_edges (catalog_id, object_type, relation, kind, source_object_type, source_relation, tupleset_object_type, tupleset_relation, "position") VALUES ('cat_sys_1', 'session', 'user', 'direct', NULL, NULL, NULL, NULL, 0);
INSERT INTO zitadel_nextgen.authz_expression_edges (catalog_id, object_type, relation, kind, source_object_type, source_relation, tupleset_object_type, tupleset_relation, "position") VALUES ('cat_sys_1', 'session', 'reader', 'computed_userset', 'session', 'user', NULL, NULL, 0);
INSERT INTO zitadel_nextgen.authz_expression_edges (catalog_id, object_type, relation, kind, source_object_type, source_relation, tupleset_object_type, tupleset_relation, "position") VALUES ('cat_sys_1', 'session', 'reader', 'tuple_to_userset', 'project', 'admin', 'session', 'project', 1);
INSERT INTO zitadel_nextgen.authz_expression_edges (catalog_id, object_type, relation, kind, source_object_type, source_relation, tupleset_object_type, tupleset_relation, "position") VALUES ('cat_sys_1', 'session', 'revoker', 'computed_userset', 'session', 'user', NULL, NULL, 0);
INSERT INTO zitadel_nextgen.authz_expression_edges (catalog_id, object_type, relation, kind, source_object_type, source_relation, tupleset_object_type, tupleset_relation, "position") VALUES ('cat_sys_1', 'session', 'revoker', 'tuple_to_userset', 'project', 'admin', 'session', 'project', 1);


--
-- Data for Name: authz_membership_edges; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: authz_relation_closure; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--

INSERT INTO zitadel_nextgen.authz_relation_closure (catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth) VALUES ('cat_sys_1', 'team', 'member', 'team', 'member', 0);
INSERT INTO zitadel_nextgen.authz_relation_closure (catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth) VALUES ('cat_sys_1', 'project', 'team', 'project', 'team', 0);
INSERT INTO zitadel_nextgen.authz_relation_closure (catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth) VALUES ('cat_sys_1', 'project', 'viewer', 'project', 'viewer', 0);
INSERT INTO zitadel_nextgen.authz_relation_closure (catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth) VALUES ('cat_sys_1', 'project', 'editor', 'project', 'editor', 0);
INSERT INTO zitadel_nextgen.authz_relation_closure (catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth) VALUES ('cat_sys_1', 'project', 'editor', 'project', 'viewer', 1);
INSERT INTO zitadel_nextgen.authz_relation_closure (catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth) VALUES ('cat_sys_1', 'project', 'admin', 'project', 'admin', 0);
INSERT INTO zitadel_nextgen.authz_relation_closure (catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth) VALUES ('cat_sys_1', 'project', 'admin', 'project', 'editor', 1);
INSERT INTO zitadel_nextgen.authz_relation_closure (catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth) VALUES ('cat_sys_1', 'project', 'admin', 'project', 'viewer', 2);
INSERT INTO zitadel_nextgen.authz_relation_closure (catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth) VALUES ('cat_sys_1', 'platform', 'operator', 'platform', 'operator', 0);
INSERT INTO zitadel_nextgen.authz_relation_closure (catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth) VALUES ('cat_sys_1', 'project', 'platform', 'project', 'platform', 0);
INSERT INTO zitadel_nextgen.authz_relation_closure (catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth) VALUES ('cat_sys_1', 'session', 'project', 'session', 'project', 0);
INSERT INTO zitadel_nextgen.authz_relation_closure (catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth) VALUES ('cat_sys_1', 'session', 'user', 'session', 'user', 0);
INSERT INTO zitadel_nextgen.authz_relation_closure (catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth) VALUES ('cat_sys_1', 'session', 'user', 'session', 'reader', 1);
INSERT INTO zitadel_nextgen.authz_relation_closure (catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth) VALUES ('cat_sys_1', 'session', 'user', 'session', 'revoker', 1);
INSERT INTO zitadel_nextgen.authz_relation_closure (catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth) VALUES ('cat_sys_1', 'session', 'reader', 'session', 'reader', 0);
INSERT INTO zitadel_nextgen.authz_relation_closure (catalog_id, from_object_type, from_relation, to_object_type, to_relation, depth) VALUES ('cat_sys_1', 'session', 'revoker', 'session', 'revoker', 0);


--
-- Data for Name: authz_relation_references; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--

INSERT INTO zitadel_nextgen.authz_relation_references (catalog_id, object_type, relation, ref_type, ref_relation, wildcard, condition, "position") VALUES ('cat_sys_1', 'team', 'member', 'user', '', false, '', 0);
INSERT INTO zitadel_nextgen.authz_relation_references (catalog_id, object_type, relation, ref_type, ref_relation, wildcard, condition, "position") VALUES ('cat_sys_1', 'project', 'team', 'team', '', false, '', 0);
INSERT INTO zitadel_nextgen.authz_relation_references (catalog_id, object_type, relation, ref_type, ref_relation, wildcard, condition, "position") VALUES ('cat_sys_1', 'project', 'viewer', 'team', 'member', false, '', 0);
INSERT INTO zitadel_nextgen.authz_relation_references (catalog_id, object_type, relation, ref_type, ref_relation, wildcard, condition, "position") VALUES ('cat_sys_1', 'project', 'viewer', 'user', '', false, '', 1);
INSERT INTO zitadel_nextgen.authz_relation_references (catalog_id, object_type, relation, ref_type, ref_relation, wildcard, condition, "position") VALUES ('cat_sys_1', 'project', 'editor', 'team', 'member', false, '', 0);
INSERT INTO zitadel_nextgen.authz_relation_references (catalog_id, object_type, relation, ref_type, ref_relation, wildcard, condition, "position") VALUES ('cat_sys_1', 'project', 'editor', 'user', '', false, '', 1);
INSERT INTO zitadel_nextgen.authz_relation_references (catalog_id, object_type, relation, ref_type, ref_relation, wildcard, condition, "position") VALUES ('cat_sys_1', 'project', 'admin', 'team', 'member', false, '', 0);
INSERT INTO zitadel_nextgen.authz_relation_references (catalog_id, object_type, relation, ref_type, ref_relation, wildcard, condition, "position") VALUES ('cat_sys_1', 'project', 'admin', 'user', '', false, '', 1);
INSERT INTO zitadel_nextgen.authz_relation_references (catalog_id, object_type, relation, ref_type, ref_relation, wildcard, condition, "position") VALUES ('cat_sys_1', 'platform', 'operator', 'user', '', false, '', 0);
INSERT INTO zitadel_nextgen.authz_relation_references (catalog_id, object_type, relation, ref_type, ref_relation, wildcard, condition, "position") VALUES ('cat_sys_1', 'project', 'platform', 'platform', '', false, '', 0);
INSERT INTO zitadel_nextgen.authz_relation_references (catalog_id, object_type, relation, ref_type, ref_relation, wildcard, condition, "position") VALUES ('cat_sys_1', 'session', 'project', 'project', '', false, '', 0);
INSERT INTO zitadel_nextgen.authz_relation_references (catalog_id, object_type, relation, ref_type, ref_relation, wildcard, condition, "position") VALUES ('cat_sys_1', 'session', 'user', 'user', '', false, '', 0);


--
-- Data for Name: branding; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: json_schemas; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: user_agents; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: users; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: sessions; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: checks; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: claim_challenges; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: consents; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: releases; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: deployments; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: deployment_origins; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: variable_sets; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: deployment_variable_sets; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: encryption_keys; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: event_sinks; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: event_sink_cursors; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: events; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: flow_definitions; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: idp_connections; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: idp_connection_revisions; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: idp_identity_links; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: invitations; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: oauth_settings; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: policies; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: policy_revisions; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: previews; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: project_origins; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: refresh_grants; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: resource_scope_index; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: search_entries; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: signing_keys; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: signup_challenges; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: signup_limits; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: team_memberships; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: tokens; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: user_attributes; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: user_passkeys; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: user_passwords; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: user_recovery_codes; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: user_totp; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- Data for Name: variables; Type: TABLE DATA; Schema: zitadel_nextgen; Owner: postgres
--



--
-- PostgreSQL database dump complete
--

