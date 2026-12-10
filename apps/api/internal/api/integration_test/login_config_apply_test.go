//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	api "go.zitadel.com/zitadel/v5/api"
)

// TestApplyLoginConfigRefusals pins the 400 applyLoginConfig answers: every
// resource that fails its checks is listed at once, and nothing goes live.
func TestApplyLoginConfigRefusals(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	params := api.ApplyLoginConfigParams{ProjectID: api.ProjectID(project.ID)}

	refused := func(t *testing.T, set api.ConfigurationBundle) *api.LoginConfigBadRequest {
		t.Helper()
		resp, err := client.ApplyLoginConfig(t.Context(), &api.ApplyLoginConfigRequest{Set: api.NewOptConfigurationBundle(set)}, params)
		require.NoError(t, err)
		require.IsType(t, &api.LoginConfigBadRequest{}, resp, helpers.MustMarshal(t, resp))
		body := resp.(*api.LoginConfigBadRequest)
		assert.Equal(t, api.ErrorCode(domain.ErrReleaseInvalid(nil, nil).Code), body.Code)
		require.True(t, body.Details.Set)
		return body
	}

	t.Run("reports every failing resource at once", func(t *testing.T) {
		// Designation fails: x-identifier without x-unique:project.
		badSchema := fmt.Sprintf(`{
			"$schema": "https://json-schema.org/draft/2020-12/schema",
			"kind": "user-schema",
			"metaSchema": "%s/user-schema.json",
			"objectType": "apply-bad-schema",
			"x-auth-methods": {"password": {"enabled": true}},
			"x-identifier": "email",
			"properties": {"email": {"type": "string", "format": "email"}}
		}`, helpers.BuiltinSchemaBaseURL)
		var userSchema api.UserSchema
		require.NoError(t, userSchema.UnmarshalJSON([]byte(badSchema)))

		// Wire-valid; entry step for login is missing.
		badFlow := api.FlowDefinition{
			Name:       "apply-bad-flow",
			UserSchema: "human-user",
			Purposes:   map[string]string{"login": "missing-step"},
			Steps: []api.FlowDefinitionStep{{
				Name:     "done",
				Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteRedirect),
			}},
		}

		body := refused(t, api.ConfigurationBundle{
			Schemas: []api.ConfigurationBundleSchemasItem{{
				Type:       api.UserSchemaConfigurationBundleSchemasItem,
				UserSchema: userSchema,
			}},
			FlowDefinitions: []api.FlowDefinition{badFlow},
		})
		require.Len(t, body.Details.Value.Resources, 2)
		codes := map[api.ReleasePointerKind]api.ErrorCode{}
		for _, resource := range body.Details.Value.Resources {
			codes[resource.Kind] = resource.Code
		}
		assert.Equal(t, api.ErrorCode(domain.ErrJSONSchemaInvalid().Code), codes[api.ReleasePointerKindSchema])
		assert.Equal(t, api.ErrorCode(domain.ErrFlowDefinitionInvalid("", nil).Code), codes[api.ReleasePointerKindFlowDefinition])
	})

	t.Run("refuses a flow whose user_schema is missing", func(t *testing.T) {
		body := refused(t, api.ConfigurationBundle{
			FlowDefinitions: []api.FlowDefinition{newFlowDefinitionFixture("missing-schema-flow", "does-not-exist")},
		})
		require.NotEmpty(t, body.Details.Value.Resources)
		assert.Equal(t, api.ReleasePointerKindFlowDefinition, body.Details.Value.Resources[0].Kind)
		assert.Equal(t, api.ErrorCode(domain.ErrReleaseUnresolvedReference().Code), body.Details.Value.Resources[0].Code)
	})

	t.Run("refuses a policy its template refuses, and two for one operation", func(t *testing.T) {
		body := refused(t, api.ConfigurationBundle{Policies: []api.PublishPolicyRequest{
			passwordPolicyRequest(api.PasswordSetConfig{MinLength: api.NewOptInt(20), MaxLength: api.NewOptInt(10)}),
		}})
		resources := body.Details.Value.Resources
		require.Len(t, resources, 1)
		assert.Equal(t, api.ReleasePointerKindPolicy, resources[0].Kind)
		assert.Equal(t, api.ErrorCode(domain.ErrPolicyInvalid(nil, nil).Code), resources[0].Code)
		assert.Equal(t, passwordPolicyName, resources[0].Handle.Value)

		twice := passwordPolicyRequest(api.PasswordSetConfig{MinLength: api.NewOptInt(12)})
		resources = refused(t, api.ConfigurationBundle{Policies: []api.PublishPolicyRequest{twice, twice}}).Details.Value.Resources
		require.Len(t, resources, 2)
		for _, resource := range resources {
			assert.Equal(t, api.ReleasePointerKindPolicy, resource.Kind)
			assert.Equal(t, api.ErrorCode(domain.ErrReleaseInvalid(nil, nil).Code), resource.Code)
		}
	})

	t.Run("refuses mfa_enabled that the live login config cannot meet", func(t *testing.T) {
		mfa := api.NewAuthenticationPolicyInputPublishPolicyRequest(api.AuthenticationPolicyInput{
			Policy: api.AuthenticationPolicyNameAuthentication,
			Config: api.AuthenticationConfig{MfaEnabled: api.NewOptBool(true)},
		})
		body := refused(t, api.ConfigurationBundle{Policies: []api.PublishPolicyRequest{mfa}})
		assert.Empty(t, body.Details.Value.Resources)
		assert.Equal(t, "policy factor_enrollment: invalid", body.Message)
		assert.Contains(t, string(body.Details.Value.AdditionalProps["details"]), "first_enrollment")

		// The default login flow, live on a new project, offers no passkey.
		body = refused(t, api.ConfigurationBundle{Policies: []api.PublishPolicyRequest{
			mfa,
			api.NewFactorEnrollmentPolicyInputPublishPolicyRequest(api.FactorEnrollmentPolicyInput{
				Policy: api.FactorEnrollmentPolicyNameFactorEnrollment,
				Config: api.FactorEnrollmentConfig{
					FirstEnrollment: api.NewOptFactorEnrollmentConfigFirstEnrollment(api.FactorEnrollmentConfigFirstEnrollmentNone),
				},
			}),
		}})
		assert.Empty(t, body.Details.Value.Resources)
		assert.Equal(t, "flow_definition default-login: invalid", body.Message)
		assert.Contains(t, string(body.Details.Value.AdditionalProps["details"]), "passkey")
	})

	t.Run("a flow set alone pins the project's schema it names", func(t *testing.T) {
		config := helpers.ApplyLoginConfig(t, client, api.ProjectID(project.ID), api.ConfigurationBundle{
			FlowDefinitions: []api.FlowDefinition{newFlowDefinitionFixture("apply-login", "human-user")},
		})
		helpers.LiveRevision(t, config, api.ReleasePointerKindFlowDefinition, "apply-login")
		assert.Equal(t, apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL),
			helpers.LiveRevision(t, config, api.ReleasePointerKindSchema, "human-user"))
	})
}

// passwordPolicyRequest is a password policy for a login config, with config.
func passwordPolicyRequest(config api.PasswordSetConfig) api.PublishPolicyRequest {
	return api.NewPasswordSetPolicyInputPublishPolicyRequest(api.PasswordSetPolicyInput{
		Policy: api.PasswordPolicyNamePassword,
		Config: config,
	})
}
