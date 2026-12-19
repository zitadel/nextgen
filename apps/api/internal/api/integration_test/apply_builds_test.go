//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	api "go.zitadel.com/zitadel/v5/api"
)

// TestApplyBuilds applies bundles one after another to one project: what
// each apply builds, and when it reuses a revision.
func TestApplyBuilds(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), []domain.Origin{primaryOriginFixture()}, true)
	require.NoError(t, err)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	params := api.PublishConfigurationParams{ProjectID: api.ProjectID(project.ID)}
	template := `<zl-page-shell>{% mandatory_gates %}</zl-page-shell>`

	t.Run("builds branding and reuses its revision on the same content", func(t *testing.T) {
		req := &api.ApplyRequest{
			Bundle: api.ConfigurationBundle{
				Branding: api.NewOptBranding(api.Branding{
					Layout:         api.NewOptBrandingLayout(api.BrandingLayoutCentered),
					LiquidTemplate: api.NewOptString(template),
				}),
			},
			Message: api.NewOptString("branding only"),
		}
		resp, err := client.PublishConfiguration(t.Context(), req, params)
		require.NoError(t, err)
		requireApplied(t, resp, true)
		created := served(t, client, project.ID)
		assert.NotEmpty(t, created.ID, "what is live has a version")
		require.Len(t, created.Pointers, 1)
		assert.Equal(t, api.ReleasePointerKindBranding, created.Pointers[0].Kind)
		assert.Equal(t, "default", created.Pointers[0].Handle)

		again, err := client.PublishConfiguration(t.Context(), &api.ApplyRequest{
			Bundle:  req.Bundle,
			Message: api.NewOptString("different message"),
		}, params)
		require.NoError(t, err)
		requireApplied(t, again, false)
		reused := served(t, client, project.ID)
		assert.Equal(t, created.ID, reused.ID)
		assert.Equal(t, "branding only", reused.Message.Value)
	})

	t.Run("builds schemas and flows, auto-pinning the project schema", func(t *testing.T) {
		flow := newFlowDefinitionFixture("build-login", "human-user")
		resp, err := client.PublishConfiguration(t.Context(), &api.ApplyRequest{
			Bundle: api.ConfigurationBundle{
				FlowDefinitions: []api.FlowDefinition{flow},
			},
			Message: api.NewOptString("flow with auto-pin"),
		}, params)
		require.NoError(t, err)
		requireApplied(t, resp, true)
		created := served(t, client, project.ID)

		kinds := map[api.ReleasePointerKind]string{}
		for _, pointer := range created.Pointers {
			kinds[pointer.Kind] = pointer.Handle
		}
		assert.Equal(t, "build-login", kinds[api.ReleasePointerKindFlowDefinition])
		assert.Equal(t, "human-user", kinds[api.ReleasePointerKindSchema])
		assert.Equal(t, apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL),
			created.Pointers[indexOfKind(created.Pointers, api.ReleasePointerKindSchema)].RevisionID)
	})

	t.Run("reuses a flow whose gate declares no config", func(t *testing.T) {
		own, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), []domain.Origin{primaryOriginFixture()}, true)
		require.NoError(t, err)
		ownClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, ownClient, own)
		ownParams := api.PublishConfigurationParams{ProjectID: api.ProjectID(own.ID)}

		flow := newFlowDefinitionFixture("gated-login", "human-user")
		flow.Steps[0].Gates = api.NewOptFlowDefinitionStepGates(api.FlowDefinitionStepGates{
			"bot_check": {Kind: api.GateKindCaptcha, Provider: "example"},
		})
		bundle := api.ConfigurationBundle{FlowDefinitions: []api.FlowDefinition{flow}}

		first, err := ownClient.PublishConfiguration(t.Context(), &api.ApplyRequest{Bundle: bundle}, ownParams)
		require.NoError(t, err)
		requireApplied(t, first, true)
		created := served(t, ownClient, own.ID)

		again, err := ownClient.PublishConfiguration(t.Context(), &api.ApplyRequest{Bundle: bundle}, ownParams)
		require.NoError(t, err)
		requireApplied(t, again, false)
		assert.Equal(t, created.ID, served(t, ownClient, own.ID).ID)
	})

	t.Run("reports every failing resource at once", func(t *testing.T) {
		// Designation fails: x-identifier without x-unique:project.
		badSchema := fmt.Sprintf(`{
			"$schema": "https://json-schema.org/draft/2020-12/schema",
			"kind": "user-schema",
			"metaSchema": "%s/user-schema.json",
			"objectType": "build-bad-schema",
			"x-auth-methods": {"password": {"enabled": true}},
			"x-identifier": "email",
			"properties": {"email": {"type": "string", "format": "email"}}
		}`, helpers.BuiltinSchemaBaseURL)
		var userSchema api.UserSchema
		require.NoError(t, userSchema.UnmarshalJSON([]byte(badSchema)))

		// Wire-valid; entry step for login is missing.
		badFlow := api.FlowDefinition{
			Name:       "build-bad-flow",
			UserSchema: "human-user",
			Purposes:   map[string]string{"login": "missing-step"},
			Steps: []api.FlowDefinitionStep{{
				Name:     "done",
				Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteRedirect),
			}},
		}

		resp, err := client.PublishConfiguration(t.Context(), &api.ApplyRequest{
			Bundle: api.ConfigurationBundle{
				Schemas: []api.ConfigurationBundleSchemasItem{{
					Type:       api.UserSchemaConfigurationBundleSchemasItem,
					UserSchema: userSchema,
				}},
				FlowDefinitions: []api.FlowDefinition{badFlow},
			},
		}, params)
		require.NoError(t, err)
		resources := map[string]bool{}
		for _, failure := range refusedFailures(t, resp) {
			resources[failure.Resource] = true
		}
		assert.Equal(t, map[string]bool{"schema/build-bad-schema": true, "flow_definition/build-bad-flow": true}, resources)
	})

	t.Run("refuses a flow whose user_schema is missing", func(t *testing.T) {
		resp, err := client.PublishConfiguration(t.Context(), &api.ApplyRequest{
			Bundle: api.ConfigurationBundle{
				FlowDefinitions: []api.FlowDefinition{
					newFlowDefinitionFixture("missing-schema-flow", "does-not-exist"),
				},
			},
		}, params)
		require.NoError(t, err)
		failures := refusedFailures(t, resp)
		require.NotEmpty(t, failures)
		assert.Equal(t, "flow_definition/missing-schema-flow", failures[0].Resource)
		assert.Equal(t, domain.IntegrityRuleUnresolvedReference, failures[0].Rule, failures[0].Message)
	})

	t.Run("allocates a new branding revision only when content changes", func(t *testing.T) {
		own, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), []domain.Origin{primaryOriginFixture()}, true)
		require.NoError(t, err)
		ownClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, ownClient, own)
		ownParams := api.PublishConfigurationParams{ProjectID: api.ProjectID(own.ID)}

		first, err := ownClient.PublishConfiguration(t.Context(), &api.ApplyRequest{
			Bundle: api.ConfigurationBundle{
				Branding: api.NewOptBranding(api.Branding{
					Layout:         api.NewOptBrandingLayout(api.BrandingLayoutCentered),
					LiquidTemplate: api.NewOptString(template),
				}),
			},
			Message: api.NewOptString("branding v1"),
		}, ownParams)
		require.NoError(t, err)
		requireApplied(t, first, true)
		v1 := served(t, ownClient, own.ID)
		brndV1 := v1.Pointers[indexOfKind(v1.Pointers, api.ReleasePointerKindBranding)].RevisionID

		changed, err := ownClient.PublishConfiguration(t.Context(), &api.ApplyRequest{
			Bundle: api.ConfigurationBundle{
				Branding: api.NewOptBranding(api.Branding{
					Layout:         api.NewOptBrandingLayout(api.BrandingLayoutSplit),
					LiquidTemplate: api.NewOptString(template),
				}),
			},
			Message: api.NewOptString("branding v2"),
		}, ownParams)
		require.NoError(t, err)
		requireApplied(t, changed, true)
		v2 := served(t, ownClient, own.ID)
		brndV2 := v2.Pointers[indexOfKind(v2.Pointers, api.ReleasePointerKindBranding)].RevisionID
		assert.NotEqual(t, v1.ID, v2.ID)
		assert.NotEqual(t, brndV1, brndV2)

		// A→B→A: applying the original branding again reuses the first
		// revision and allocates no new branding revision.
		again, err := ownClient.PublishConfiguration(t.Context(), &api.ApplyRequest{
			Bundle: api.ConfigurationBundle{
				Branding: api.NewOptBranding(api.Branding{
					Layout:         api.NewOptBrandingLayout(api.BrandingLayoutCentered),
					LiquidTemplate: api.NewOptString(template),
				}),
			},
			Message: api.NewOptString("branding v1 again"),
		}, ownParams)
		require.NoError(t, err)
		requireApplied(t, again, true)
		reused := served(t, ownClient, own.ID)
		assert.NotEqual(t, v2.ID, reused.ID, "the apply goes live as a new version")
		assert.Equal(t, brndV1, reused.Pointers[indexOfKind(reused.Pointers, api.ReleasePointerKindBranding)].RevisionID)
	})

	t.Run("allocates a new idp revision only when content changes", func(t *testing.T) {
		own, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), []domain.Origin{primaryOriginFixture()}, true)
		require.NoError(t, err)
		ownClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, ownClient, own)
		ownParams := api.PublishConfigurationParams{ProjectID: api.ProjectID(own.ID)}

		setOIDCClientSecret(t, ownClient, own.ID)
		original := helpers.OIDCConnection("google")
		edited := helpers.OIDCConnection("google")
		edited.DisplayName = "Google Workspace"
		build := func(t *testing.T, connection api.Connection) api.PublishConfigurationRes {
			t.Helper()
			resp, err := ownClient.PublishConfiguration(t.Context(), &api.ApplyRequest{
				Bundle: api.ConfigurationBundle{Connections: []api.Connection{connection}},
			}, ownParams)
			require.NoError(t, err)
			return resp
		}

		first := build(t, original)
		requireApplied(t, first, true)
		v1 := served(t, ownClient, own.ID)
		idpV1 := v1.Pointers[indexOfKind(v1.Pointers, api.ReleasePointerKindIdp)].RevisionID

		changed := build(t, edited)
		requireApplied(t, changed, true)
		v2 := served(t, ownClient, own.ID)
		assert.NotEqual(t, idpV1, v2.Pointers[indexOfKind(v2.Pointers, api.ReleasePointerKindIdp)].RevisionID)

		// A→B→A walks the connection's revision history to reuse the first one.
		again := build(t, original)
		requireApplied(t, again, true)
		reused := served(t, ownClient, own.ID)
		assert.NotEqual(t, v2.ID, reused.ID, "the apply goes live as a new version")
		assert.Equal(t, idpV1, reused.Pointers[indexOfKind(reused.Pointers, api.ReleasePointerKindIdp)].RevisionID)

		// The issuer is fixed for the life of the connection, down to its
		// trailing slash. The refusal names the field.
		slashed := helpers.OIDCConnection("google")
		oidc := slashed.Oidc.Value
		oidc.Issuer += "/"
		slashed.Oidc = api.NewOptConnectionOidc(oidc)
		failures := refusedFailures(t, build(t, slashed))
		require.Len(t, failures, 1, "%+v", failures)
		assert.True(t, strings.HasSuffix(failures[0].Resource, "/google"), failures[0].Resource)
		assert.Equal(t, "oidc.issuer", failures[0].Field)
		assert.Equal(t, domain.ErrIDPConnectionFieldImmutable(nil).Message, failures[0].Message)
	})

	t.Run("publishes a bundled policy, revising it only when its config changes", func(t *testing.T) {
		own, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), []domain.Origin{primaryOriginFixture()}, true)
		require.NoError(t, err)
		ownClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, ownClient, own)
		ownParams := api.PublishConfigurationParams{ProjectID: api.ProjectID(own.ID)}

		build := func(t *testing.T, minLength int) api.PublishConfigurationRes {
			t.Helper()
			resp, err := ownClient.PublishConfiguration(t.Context(), &api.ApplyRequest{
				Bundle: api.ConfigurationBundle{Policies: []api.PublishPolicyRequest{
					passwordPolicyRequest(api.PasswordSetConfig{MinLength: api.NewOptInt(minLength)}),
				}},
			}, ownParams)
			require.NoError(t, err)
			return resp
		}
		applied := func(t *testing.T) int {
			t.Helper()
			resp, err := ownClient.ListPolicies(t.Context(), api.ListPoliciesParams{ProjectID: api.ProjectID(own.ID)})
			require.NoError(t, err)
			require.IsType(t, &api.ListPoliciesResponse{}, resp, helpers.MustMarshal(t, resp))
			items := resp.(*api.ListPoliciesResponse).Policies
			require.Len(t, items, 1)
			policy, ok := items[0].GetPasswordSetPolicy()
			require.True(t, ok)
			return policy.Config.MinLength.Value
		}

		first := build(t, 12)
		requireApplied(t, first, true)
		v1 := served(t, ownClient, own.ID)
		pointer := v1.Pointers[indexOfKind(v1.Pointers, api.ReleasePointerKindPolicy)]
		assert.Equal(t, api.ReleasePointerKindPolicy, pointer.Kind)
		assert.Equal(t, passwordPolicyName, pointer.Handle)
		assert.True(t, domain.PrefixPolicyRevision.Matches(pointer.RevisionID), pointer.RevisionID)
		assert.Equal(t, 12, applied(t))

		same := build(t, 12)
		requireApplied(t, same, false)
		assert.Equal(t, v1.ID, served(t, ownClient, own.ID).ID)

		changed := build(t, 14)
		requireApplied(t, changed, true)
		v2 := served(t, ownClient, own.ID)
		assert.NotEqual(t, pointer.RevisionID, v2.Pointers[indexOfKind(v2.Pointers, api.ReleasePointerKindPolicy)].RevisionID)
		assert.Equal(t, 14, applied(t))

		// Back to 12: the newest policy revision is what applies, so going
		// back appends one rather than reusing the first, and 12 applies
		// again.
		back := build(t, 12)
		requireApplied(t, back, true)
		v3 := served(t, ownClient, own.ID)
		assert.NotEqual(t, pointer.RevisionID, v3.Pointers[indexOfKind(v3.Pointers, api.ReleasePointerKindPolicy)].RevisionID)
		assert.Equal(t, 12, applied(t))
	})

	t.Run("warns about mfa_enabled for a schema without passkeys, and strict refuses it", func(t *testing.T) {
		own, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), []domain.Origin{primaryOriginFixture()}, true)
		require.NoError(t, err)
		ownClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, ownClient, own)

		var userSchema api.UserSchema
		require.NoError(t, userSchema.UnmarshalJSON(fmt.Appendf(nil, `{
			"$schema": "https://json-schema.org/draft/2020-12/schema",
			"kind": "user-schema",
			"metaSchema": "%s/user-schema.json",
			"objectType": "password-user",
			"x-auth-methods": {"password": {"enabled": true}},
			"x-identifier": "email",
			"properties": {"email": {"type": "string", "format": "email", "x-unique": "project"}}
		}`, helpers.BuiltinSchemaBaseURL)))
		bundle := api.ConfigurationBundle{
			Schemas: []api.ConfigurationBundleSchemasItem{{
				Type:       api.UserSchemaConfigurationBundleSchemasItem,
				UserSchema: userSchema,
			}},
			Policies: []api.PublishPolicyRequest{
				api.NewAuthenticationPolicyInputPublishPolicyRequest(api.AuthenticationPolicyInput{
					Policy: api.AuthenticationPolicyNameAuthentication,
					Config: api.AuthenticationConfig{MfaEnabled: api.NewOptBool(true)},
				}),
				api.NewFactorEnrollmentPolicyInputPublishPolicyRequest(api.FactorEnrollmentPolicyInput{
					Policy: api.FactorEnrollmentPolicyNameFactorEnrollment,
					Config: api.FactorEnrollmentConfig{
						FirstEnrollment: api.NewOptFactorEnrollmentConfigFirstEnrollment(api.FactorEnrollmentConfigFirstEnrollmentNone),
					},
				}),
			},
		}
		params := api.PublishConfigurationParams{ProjectID: api.ProjectID(own.ID)}

		strict, err := ownClient.PublishConfiguration(t.Context(), &api.ApplyRequest{Bundle: bundle, Strict: api.NewOptBool(true)}, params)
		require.NoError(t, err)
		failures := refusedFailures(t, strict)
		require.NotEmpty(t, failures)
		for _, failure := range failures {
			assert.Equal(t, domain.IntegrityRuleSecondFactorMissing, failure.Rule, failure.Message)
		}

		saved, err := ownClient.PublishConfiguration(t.Context(), &api.ApplyRequest{Bundle: bundle}, params)
		require.NoError(t, err)
		requireApplied(t, saved, true)
		warnings := saved.(*api.ApplyResponse).Warnings
		require.NotEmpty(t, warnings)
		for _, warning := range warnings {
			assert.Equal(t, domain.IntegrityRuleSecondFactorMissing, warning.Rule, warning.Message)
		}
	})

	t.Run("refuses a policy its template refuses, and two for one operation", func(t *testing.T) {
		resp, err := client.PublishConfiguration(t.Context(), &api.ApplyRequest{
			Bundle: api.ConfigurationBundle{Policies: []api.PublishPolicyRequest{
				passwordPolicyRequest(api.PasswordSetConfig{MinLength: api.NewOptInt(20), MaxLength: api.NewOptInt(10)}),
			}},
		}, params)
		require.NoError(t, err)
		failures := refusedFailures(t, resp)
		require.Len(t, failures, 1, "%+v", failures)
		assert.Equal(t, "policy/"+passwordPolicyName, failures[0].Resource)

		twice := passwordPolicyRequest(api.PasswordSetConfig{MinLength: api.NewOptInt(12)})
		resp, err = client.PublishConfiguration(t.Context(), &api.ApplyRequest{
			Bundle: api.ConfigurationBundle{Policies: []api.PublishPolicyRequest{twice, twice}},
		}, params)
		require.NoError(t, err)
		failures = refusedFailures(t, resp)
		require.NotEmpty(t, failures)
		for _, failure := range failures {
			assert.Equal(t, "policy/"+passwordPolicyName, failure.Resource)
			assert.Contains(t, failure.Message, "appears twice")
		}
	})
}

// passwordPolicyRequest is a bundled password policy with config.
func passwordPolicyRequest(config api.PasswordSetConfig) api.PublishPolicyRequest {
	return api.NewPasswordSetPolicyInputPublishPolicyRequest(api.PasswordSetPolicyInput{
		Policy: api.PasswordPolicyNamePassword,
		Config: config,
	})
}

func indexOfKind(pointers []api.ServedResource, kind api.ReleasePointerKind) int {
	for i, pointer := range pointers {
		if pointer.Kind == kind {
			return i
		}
	}
	return 0
}

// servedConfiguration is what a project serves: its version, its resources
// and the message of the save that made it live.
type servedConfiguration struct {
	ID       string
	Pointers []api.ServedResource
	Message  api.NilString
}

// requireApplied asserts an apply succeeded and whether it changed what the
// project serves.
func requireApplied(t *testing.T, resp api.PublishConfigurationRes, changed bool) {
	t.Helper()
	require.IsType(t, &api.ApplyResponse{}, resp, helpers.MustMarshal(t, resp))
	require.Equal(t, changed, resp.(*api.ApplyResponse).Changed, helpers.MustMarshal(t, resp))
}

// served reads what the project serves.
func served(t *testing.T, client *helpers.ApiClient, projectID string) servedConfiguration {
	t.Helper()
	resp, err := client.GetConfiguration(t.Context(), api.GetConfigurationParams{ProjectID: api.ProjectID(projectID)})
	require.NoError(t, err)
	require.IsType(t, &api.Configuration{}, resp, helpers.MustMarshal(t, resp))
	live := resp.(*api.Configuration)
	return servedConfiguration{ID: live.Version.Value, Pointers: live.Resources, Message: api.NilString{Value: live.Message.Value, Null: live.Message.Null}}
}

// setOIDCClientSecret gives the variable helpers.OIDCConnection's client
// secret names a value, so an apply of the connection can freeze it.
func setOIDCClientSecret(t *testing.T, client *helpers.ApiClient, projectID string) {
	t.Helper()
	res, err := client.SetVariables(t.Context(), api.UpdateVariablesRequest{
		"GOOGLE_CLIENT_SECRET": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{
			Value:  api.NewStringVariableScalar("google-s3cr3t"),
			Secret: true,
		}),
	}, api.SetVariablesParams{ProjectID: api.ProjectID(projectID), Kind: api.NewOptVariableKind(api.VariableKindPrimary)})
	require.NoError(t, err)
	require.IsType(t, &api.VariablesByKind{}, res, helpers.MustMarshal(t, res))
}
