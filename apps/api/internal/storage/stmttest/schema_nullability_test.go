//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/storage/application"
	"github.com/zitadel/nextgen/internal/storage/branding"
	"github.com/zitadel/nextgen/internal/storage/deployment"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
	"github.com/zitadel/nextgen/internal/storage/dialect/schematest"
	"github.com/zitadel/nextgen/internal/storage/events"
	"github.com/zitadel/nextgen/internal/storage/flowdefinition"
	"github.com/zitadel/nextgen/internal/storage/idpconnection"
	"github.com/zitadel/nextgen/internal/storage/idpidentitylink"
	"github.com/zitadel/nextgen/internal/storage/invitation"
	"github.com/zitadel/nextgen/internal/storage/oauthsettings"
	"github.com/zitadel/nextgen/internal/storage/policystore"
	"github.com/zitadel/nextgen/internal/storage/preview"
	"github.com/zitadel/nextgen/internal/storage/release"
	"github.com/zitadel/nextgen/internal/storage/teammembership"
	"github.com/zitadel/nextgen/internal/storage/user"
	"github.com/zitadel/nextgen/internal/storage/userpasskey"
	"github.com/zitadel/nextgen/internal/storage/userpassword"
	"github.com/zitadel/nextgen/internal/storage/userrecoverycodes"
	"github.com/zitadel/nextgen/internal/storage/userteam"
	"github.com/zitadel/nextgen/internal/storage/usertotp"
	"github.com/zitadel/nextgen/internal/storage/variable"
)

func sharedSchemaColumns(t *testing.T) []schematest.ColumnNullability {
	t.Helper()
	var cols []schematest.ColumnNullability
	cols = append(cols, schematest.ColumnNullability{Table: "signup_challenges", Column: "project_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "signup_challenges", Column: "flow_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "signup_challenges", Column: "id"})
	cols = append(cols, schematest.ColumnNullability{Table: "signup_challenges", Column: "expires_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "signup_challenges", Column: "payload"})
	cols = append(cols, schematest.ColumnNullability{Table: "signup_challenges", Column: "public"})
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "project_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "id"})
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "client_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "redirect_uri"})
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "state"})
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "scopes"})
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "code_challenge"})
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "issuer"})
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "deployment_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "release_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "binding_hash"})
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "created_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "expires_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "code_hash", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "user_id", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "session_id", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "code_expires_at", Nullable: true})
	// The chain a carrier holds; NULL on a row stored before chains.
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "correlation_id", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "auth_attempts", Column: "correlation_id", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "claim_challenges", Column: "correlation_id", Nullable: true})
	// ADR 104 §11: the database's cell and the registry of projects.
	cols = append(cols, schematest.ColumnNullability{Table: "cell_identity", Column: "singleton"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_identity", Column: "cell_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_identity", Column: "created_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "project_registry", Column: "project_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "project_registry", Column: "cell_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "project_registry", Column: "holding_team_id", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "project_registry", Column: "name"})
	cols = append(cols, schematest.ColumnNullability{Table: "project_registry", Column: "origins"})
	cols = append(cols, schematest.ColumnNullability{Table: "project_registry", Column: "origin_kinds"})
	cols = append(cols, schematest.ColumnNullability{Table: "project_registry", Column: "created_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "project_registry", Column: "updated_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "project_registry", Column: "claimed_at", Nullable: true})
	// ADR 104 §7: the platform's cells, and a cell's own signing keys.
	cols = append(cols, schematest.ColumnNullability{Table: "cells", Column: "id"})
	cols = append(cols, schematest.ColumnNullability{Table: "cells", Column: "jurisdiction"})
	cols = append(cols, schematest.ColumnNullability{Table: "cells", Column: "url"})
	cols = append(cols, schematest.ColumnNullability{Table: "cells", Column: "state"})
	cols = append(cols, schematest.ColumnNullability{Table: "cells", Column: "created_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "cells", Column: "updated_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_join_tokens", Column: "cell_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_join_tokens", Column: "token_hash"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_join_tokens", Column: "expires_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_join_tokens", Column: "used_at", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_join_tokens", Column: "created_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_keys", Column: "cell_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_keys", Column: "key_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_keys", Column: "public_key"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_keys", Column: "not_before"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_keys", Column: "retire_after", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_keys", Column: "created_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_assertion_jtis", Column: "cell_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_assertion_jtis", Column: "jti_hash"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_assertion_jtis", Column: "expires_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_signing_keys", Column: "cell_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_signing_keys", Column: "key_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_signing_keys", Column: "key"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_signing_keys", Column: "state"})
	cols = append(cols, schematest.ColumnNullability{Table: "cell_signing_keys", Column: "created_at"})
	// ADR 104 §4: a cell's outbox.
	for _, column := range []string{"seq", "kind", "item_key", "project_id", "payload", "revision", "attempts", "next_attempt_at", "created_at"} {
		cols = append(cols, schematest.ColumnNullability{Table: "cell_outbox", Column: column})
	}
	cols = append(cols, schematest.ColumnNullability{Table: "cell_outbox", Column: "last_error", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "refresh_grants", Column: "project_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "refresh_grants", Column: "id"})
	cols = append(cols, schematest.ColumnNullability{Table: "refresh_grants", Column: "token_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "refresh_grants", Column: "previous_token_id", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "tokens", Column: "name", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "refresh_grants", Column: "rotated_at", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "refresh_grants", Column: "client_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "refresh_grants", Column: "user_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "refresh_grants", Column: "session_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "refresh_grants", Column: "created_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "refresh_grants", Column: "expires_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "refresh_grants", Column: "key_thumbprint", Nullable: true})
	// The request's prompt; NULL when it sent none.
	cols = append(cols, schematest.ColumnNullability{Table: "auth_requests", Column: "prompt", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "consents", Column: "project_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "consents", Column: "id"})
	cols = append(cols, schematest.ColumnNullability{Table: "consents", Column: "user_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "consents", Column: "client_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "consents", Column: "resource"})
	cols = append(cols, schematest.ColumnNullability{Table: "consents", Column: "scopes"})
	cols = append(cols, schematest.ColumnNullability{Table: "consents", Column: "declined_scopes"})
	cols = append(cols, schematest.ColumnNullability{Table: "consents", Column: "client_digest"})
	cols = append(cols, schematest.ColumnNullability{Table: "consents", Column: "session_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "consents", Column: "created_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "consents", Column: "updated_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "consents", Column: "expires_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "application_idempotency_keys", Column: "project_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "application_idempotency_keys", Column: "key_hash"})
	cols = append(cols, schematest.ColumnNullability{Table: "application_idempotency_keys", Column: "request_hash"})
	cols = append(cols, schematest.ColumnNullability{Table: "application_idempotency_keys", Column: "application_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "application_idempotency_keys", Column: "created"})
	cols = append(cols, schematest.ColumnNullability{Table: "application_idempotency_keys", Column: "client_ids"})
	cols = append(cols, schematest.ColumnNullability{Table: "application_idempotency_keys", Column: "created_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "application_idempotency_keys", Column: "expires_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "signup_limits", Column: "project_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "signup_limits", Column: "flow_id"})
	cols = append(cols, schematest.ColumnNullability{Table: "signup_limits", Column: "window_start"})
	cols = append(cols, schematest.ColumnNullability{Table: "signup_limits", Column: "issued"})
	cols = append(cols, schematest.ColumnNullability{Table: "signup_limits", Column: "verified"})

	cols = append(cols, schematest.ColumnNullability{Table: "jobs", Column: "id"})
	cols = append(cols, schematest.ColumnNullability{Table: "jobs", Column: "name"})
	cols = append(cols, schematest.ColumnNullability{Table: "jobs", Column: "payload"})
	cols = append(cols, schematest.ColumnNullability{Table: "jobs", Column: "unique_key", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "jobs", Column: "run_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "jobs", Column: "not_after", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "jobs", Column: "lease_until", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "jobs", Column: "lease_by", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "jobs", Column: "lease_token", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "jobs", Column: "attempt"})
	cols = append(cols, schematest.ColumnNullability{Table: "jobs", Column: "max_attempts"})
	cols = append(cols, schematest.ColumnNullability{Table: "jobs", Column: "last_error", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "jobs", Column: "status"})
	cols = append(cols, schematest.ColumnNullability{Table: "jobs", Column: "completed_at", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "job_schedules", Column: "id"})
	cols = append(cols, schematest.ColumnNullability{Table: "job_schedules", Column: "name"})
	cols = append(cols, schematest.ColumnNullability{Table: "job_schedules", Column: "period"})
	cols = append(cols, schematest.ColumnNullability{Table: "job_schedules", Column: "run_at"})
	cols = append(cols, schematest.ColumnNullability{Table: "job_schedules", Column: "lease_until", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "job_schedules", Column: "lease_by", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "job_schedules", Column: "lease_token", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "job_schedules", Column: "last_error", Nullable: true})
	cols = append(cols, schematest.ColumnNullability{Table: "job_schedules", Column: "attempt"})

	cols = append(cols, schematest.Columns("users", user.NewSchema(user.SchemaSQL{}))...)
	cols = append(cols, schematest.Columns("user_passkeys", userpasskey.Schema)...)
	cols = append(cols, schematest.Columns("user_passwords", userpassword.Schema)...)
	cols = append(cols, schematest.Columns("user_recovery_codes", userrecoverycodes.Schema)...)
	cols = append(cols, schematest.Columns("user_totp", usertotp.Schema)...)
	cols = append(cols, schematest.Columns("team_memberships", teammembership.Schema)...)
	cols = append(cols, schematest.Columns("branding", branding.Schema)...)
	cols = append(cols, schematest.Columns("oauth_settings", oauthsettings.Schema)...)
	cols = append(cols, schematest.Columns("releases", release.Schema)...)
	cols = append(cols, schematest.Columns("invitations", invitation.Schema)...)
	cols = append(cols, schematest.Columns("variables", variable.Schema)...)
	cols = append(cols, schematest.Columns("deployments", deployment.NewSchema(deployment.Tables{Deployments: "deployments", Origins: "deployment_origins", Previews: "previews", ProjectOrigins: "project_origins"}))...)
	cols = append(cols, schematest.Columns("previews", preview.Schema)...)
	cols = append(cols, schematest.Columns("flow_definitions", flowdefinition.Schema)...)
	cols = append(cols, schematest.Columns("authz_membership_edges", authz.MembershipEdgeSchema)...)
	cols = append(cols, schematest.Columns("authz_assignments", authz.AuthzAssignmentSchema)...)
	cols = append(cols, schematest.Columns("idp_identity_links", idpidentitylink.Schema)...)
	cols = append(cols, schematest.Columns("events", events.Schema)...)
	joined, err := schematest.JoinColumns(map[string]string{"m": "team_memberships", "t": "teams"}, userteam.Schema)
	require.NoError(t, err)
	cols = append(cols, joined...)
	joined, err = schematest.JoinColumns(map[string]string{"c": "idp_connections", "r": "idp_connection_revisions"}, idpconnection.Schema)
	require.NoError(t, err)
	cols = append(cols, joined...)
	joined, err = schematest.JoinColumns(map[string]string{"p": "policies", "r": "policy_revisions"}, policystore.Schema)
	require.NoError(t, err)
	cols = append(cols, joined...)
	joined, err = schematest.JoinColumns(map[string]string{"a": "applications", "r": "application_revisions"}, application.Schema)
	require.NoError(t, err)
	return append(cols, joined...)
}

// A nullable column whose binding misses the Nullable flag silently drops its
// NULL rows once it becomes a sort column (#766), so every bound column's flag
// must match the DDL the dialect actually runs against.
func TestSchemaNullabilityMatchesDDL(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		live, err := d.liveNullability(t.Context())
		require.NoError(t, err)
		for _, col := range append(d.schemaNullability, sharedSchemaColumns(t)...) {
			columns, ok := live[col.Table]
			if !assert.True(t, ok, "table %s missing from live schema", col.Table) {
				continue
			}
			nullable, ok := columns[col.Column]
			if !assert.True(t, ok, "column %s.%s missing from live schema", col.Table, col.Column) {
				continue
			}
			assert.Equal(t, col.Nullable, nullable, "%s.%s: Nullable flag vs DDL", col.Table, col.Column)
		}
	})
}
