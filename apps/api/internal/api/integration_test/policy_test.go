//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-faster/jx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/api/integration_test/test_data"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/events"
	api "go.zitadel.com/zitadel/v5/api"
)

const passwordPolicyName = "password"

func publishPolicy(t *testing.T, client *helpers.ApiClient, projectID string, config api.PasswordSetConfig) api.PublishPolicyRes {
	t.Helper()
	resp, err := client.PublishPolicy(t.Context(), api.NewPasswordSetPolicyInputPublishPolicyRequest(api.PasswordSetPolicyInput{
		Policy: api.PasswordPolicyNamePassword,
		Config: config,
	}), api.PublishPolicyParams{ProjectID: api.ProjectID(projectID)})
	require.NoError(t, err)
	return resp
}

// passwordSetPolicy unwraps a password policy from a policy response.
func passwordSetPolicy(t *testing.T, resp any) api.PasswordSetPolicy {
	t.Helper()
	require.IsType(t, &api.Policy{}, resp, helpers.MustMarshal(t, resp))
	policy, ok := resp.(*api.Policy).GetPasswordSetPolicy()
	require.True(t, ok, helpers.MustMarshal(t, resp))
	return policy
}

// publishRawPolicy posts a body the typed client cannot build and returns
// the status and the error code.
func publishRawPolicy(t *testing.T, token, projectID, body string) (int, api.ErrorCode) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		harness.APIBaseURL(t)+"/projects/"+url.QueryEscape(projectID)+"/policies",
		strings.NewReader(body),
	)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := harness.EnsureHttpClient(t).Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, helpers.MustUnmarshal[api.ErrorDetails](t, raw).Code
}

// TestPolicies covers publishing a policy and reading it back: by id, in the
// list and through its revisions (ADR 066, ADR 063).
func TestPolicies(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	deployPrimary(t, project.ID)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	rev1 := passwordSetPolicy(t, publishPolicy(t, client, project.ID, api.PasswordSetConfig{MinLength: api.NewOptInt(12)}))
	assert.True(t, strings.HasPrefix(string(rev1.ID), "pol_"))
	assert.True(t, strings.HasPrefix(string(rev1.RevisionID), "polrev_"))
	assert.Equal(t, api.PasswordPolicyNamePassword, rev1.Policy)
	assert.Equal(t, api.PasswordSetConfig{MinLength: api.NewOptInt(12)}, rev1.Config)
	assert.True(t, rev1.CreatedAt.Equal(rev1.UpdatedAt))

	rev2 := passwordSetPolicy(t, publishPolicy(t, client, project.ID,
		api.PasswordSetConfig{MinLength: api.NewOptInt(15), HistoryDepth: api.NewOptInt(4)}))
	assert.Equal(t, rev1.ID, rev2.ID, "a project has one policy of each name")
	assert.NotEqual(t, rev1.RevisionID, rev2.RevisionID)
	assert.True(t, rev2.CreatedAt.Equal(rev1.CreatedAt))
	assert.False(t, rev2.UpdatedAt.Before(rev1.UpdatedAt))

	t.Run("an older revision stays readable", func(t *testing.T) {
		resp, err := client.GetPolicyRevision(t.Context(), api.GetPolicyRevisionParams{
			ProjectID:  api.ProjectID(project.ID),
			RevisionID: rev1.RevisionID,
		})
		require.NoError(t, err)
		got := passwordSetPolicy(t, resp)
		assert.Equal(t, rev1.RevisionID, got.RevisionID)
		assert.Equal(t, api.PasswordSetConfig{MinLength: api.NewOptInt(12)}, got.Config,
			"a setting the revision left out stays out")
	})

	t.Run("a config outside the typed request is malformed", func(t *testing.T) {
		for name, config := range map[string]string{
			"below the bound":    `{"min_length": 0}`,
			"unknown setting":    `{"min_lenght": 12}`,
			"not an integer":     `{"min_length": "12"}`,
			"history above four": `{"history_depth": 5}`,
		} {
			t.Run(name, func(t *testing.T) {
				status, code := publishRawPolicy(t, client.Token(), project.ID,
					`{"policy": "password", "config": `+config+`}`)
				assert.Equal(t, http.StatusBadRequest, status)
				assert.Equal(t, api.ErrorCode("req.invalid"), code)
			})
		}
	})

	t.Run("an unknown policy is malformed", func(t *testing.T) {
		status, code := publishRawPolicy(t, client.Token(), project.ID,
			`{"policy": "passkey", "config": {}}`)
		assert.Equal(t, http.StatusBadRequest, status)
		assert.Equal(t, api.ErrorCode("req.invalid"), code)
	})

	t.Run("contradicting settings fail the template", func(t *testing.T) {
		resp := publishPolicy(t, client, project.ID, api.PasswordSetConfig{MinLength: api.NewOptInt(20), MaxLength: api.NewOptInt(10)})
		require.IsType(t, &api.PublishPolicyBadRequest{}, resp, helpers.MustMarshal(t, resp))
		denied := resp.(*api.PublishPolicyBadRequest)
		assert.True(t, denied.IsPolInvalid(), helpers.MustMarshal(t, resp))
		details, ok := denied.PolInvalid.Details.Get()
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assert.JSONEq(t, `{"violations": [
			{"config_rule": "min_length_not_above_max_length", "settings": ["max_length", "min_length"]}
		]}`, string(details["details"]), "the details name the rule and the settings it reads")
	})

	t.Run("the policy reads at its newest revision", func(t *testing.T) {
		resp, err := client.GetPolicy(t.Context(), api.GetPolicyParams{ProjectID: api.ProjectID(project.ID), PolicyID: rev1.ID})
		require.NoError(t, err)
		got := passwordSetPolicy(t, resp)
		assert.Equal(t, rev2.RevisionID, got.RevisionID)
		assert.Equal(t, rev2.Config, got.Config)
	})

	t.Run("the list holds each policy at its newest revision", func(t *testing.T) {
		resp, err := client.ListPolicies(t.Context(), api.ListPoliciesParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.ListPoliciesResponse{}, resp, helpers.MustMarshal(t, resp))
		list := resp.(*api.ListPoliciesResponse)
		require.Len(t, list.Policies, 1)
		assert.Equal(t, rev2.RevisionID, passwordSetPolicy(t, &list.Policies[0]).RevisionID)
		assert.False(t, list.NextPageToken.Set)

		resp, err = client.ListPolicies(t.Context(), api.ListPoliciesParams{
			ProjectID: api.ProjectID(project.ID),
			Policy:    api.NewOptPolicyName(api.PolicyName(passwordPolicyName)),
		})
		require.NoError(t, err)
		require.IsType(t, &api.ListPoliciesResponse{}, resp, helpers.MustMarshal(t, resp))
		assert.Len(t, resp.(*api.ListPoliciesResponse).Policies, 1, "the policy filter keeps the policy of that name")
	})

	t.Run("a project without a policy lists none", func(t *testing.T) {
		empty, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		deployPrimary(t, empty.ID)
		emptyClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, emptyClient, empty)

		resp, err := emptyClient.ListPolicies(t.Context(), api.ListPoliciesParams{ProjectID: api.ProjectID(empty.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.ListPoliciesResponse{}, resp, helpers.MustMarshal(t, resp))
		assert.Empty(t, resp.(*api.ListPoliciesResponse).Policies)
	})

	t.Run("the revisions page newest first", func(t *testing.T) {
		list := func(token api.OptPageToken) *api.ListPolicyRevisionsResponse {
			t.Helper()
			resp, err := client.ListPolicyRevisions(t.Context(), api.ListPolicyRevisionsParams{
				ProjectID: api.ProjectID(project.ID),
				PolicyID:  rev1.ID,
				Limit:     api.NewOptLimit(1),
				PageToken: token,
			})
			require.NoError(t, err)
			require.IsType(t, &api.ListPolicyRevisionsResponse{}, resp, helpers.MustMarshal(t, resp))
			return resp.(*api.ListPolicyRevisionsResponse)
		}
		first := list(api.OptPageToken{})
		require.Len(t, first.Revisions, 1)
		assert.Equal(t, rev2.RevisionID, passwordSetPolicy(t, &first.Revisions[0]).RevisionID)
		token, ok := first.NextPageToken.Get()
		require.True(t, ok, "a full page carries a token")

		second := list(api.NewOptPageToken(token))
		require.Len(t, second.Revisions, 1)
		assert.Equal(t, rev1.RevisionID, passwordSetPolicy(t, &second.Revisions[0]).RevisionID)
		assert.Equal(t, api.PasswordSetConfig{MinLength: api.NewOptInt(12)}, passwordSetPolicy(t, &second.Revisions[0]).Config)
	})

	t.Run("an unknown policy is not found", func(t *testing.T) {
		resp, err := client.GetPolicy(t.Context(), api.GetPolicyParams{ProjectID: api.ProjectID(project.ID), PolicyID: "pol_unknown"})
		require.NoError(t, err)
		require.IsType(t, &api.GetPolicyNotFound{}, resp, helpers.MustMarshal(t, resp))

		revisions, err := client.ListPolicyRevisions(t.Context(), api.ListPolicyRevisionsParams{ProjectID: api.ProjectID(project.ID), PolicyID: "pol_unknown"})
		require.NoError(t, err)
		require.IsType(t, &api.ListPolicyRevisionsNotFound{}, revisions, helpers.MustMarshal(t, revisions))
		notFound := revisions.(*api.ListPolicyRevisionsNotFound)
		assert.True(t, notFound.IsPolNotFound(), "not an empty page")
	})

	t.Run("another project's credentials cannot publish", func(t *testing.T) {
		other, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		deployPrimary(t, other.ID)
		otherClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, otherClient, other)

		// Project B's secret, project A's path: a weaker policy for A must not
		// land. The secret is for another project than the path names, so the
		// write is refused before anything is looked up.
		resp := publishPolicy(t, otherClient, project.ID, api.PasswordSetConfig{MinLength: api.NewOptInt(1)})
		assertProjectMismatch(t, resp)

		policies, err := harness.EnsurePolicyService(t).List(service.WithAuthzListUnrestricted(t.Context()), service.ListPoliciesInput{ProjectID: project.ID, Limit: 1})
		require.NoError(t, err)
		require.Len(t, policies.Items, 1)
		assert.JSONEq(t, `{"min_length":15,"history_depth":4}`, string(policies.Items[0].Config), "project A's policy is unchanged")
	})

	t.Run("a revision of another project is not found", func(t *testing.T) {
		other, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		deployPrimary(t, other.ID)
		otherClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, otherClient, other)

		resp, err := otherClient.GetPolicyRevision(t.Context(), api.GetPolicyRevisionParams{
			ProjectID:  api.ProjectID(other.ID),
			RevisionID: rev1.RevisionID,
		})
		require.NoError(t, err)
		require.IsType(t, &api.GetPolicyRevisionNotFound{}, resp, helpers.MustMarshal(t, resp))
		notFound := resp.(*api.GetPolicyRevisionNotFound)
		assert.True(t, notFound.IsPolNotFound())
	})

	t.Run("the project's own credentials naming another project are refused", func(t *testing.T) {
		other, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		deployPrimary(t, other.ID)

		for name, projectID := range map[string]string{"another project": other.ID, "an unknown project": "proj_unknown"} {
			t.Run(name, func(t *testing.T) {
				resp, err := client.GetPolicy(t.Context(), api.GetPolicyParams{ProjectID: api.ProjectID(projectID), PolicyID: rev1.ID})
				require.NoError(t, err)
				assertProjectMismatch(t, resp)

				revisions, err := client.ListPolicyRevisions(t.Context(), api.ListPolicyRevisionsParams{ProjectID: api.ProjectID(projectID), PolicyID: rev1.ID})
				require.NoError(t, err)
				assertProjectMismatch(t, revisions)
			})
		}
	})

	t.Run("a policy of another project is not found", func(t *testing.T) {
		other, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		deployPrimary(t, other.ID)
		otherClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, otherClient, other)

		resp, err := otherClient.GetPolicy(t.Context(), api.GetPolicyParams{ProjectID: api.ProjectID(other.ID), PolicyID: rev1.ID})
		require.NoError(t, err)
		require.IsType(t, &api.GetPolicyNotFound{}, resp, helpers.MustMarshal(t, resp))
		notFound := resp.(*api.GetPolicyNotFound)
		assert.True(t, notFound.IsPolNotFound())

		revisions, err := otherClient.ListPolicyRevisions(t.Context(), api.ListPolicyRevisionsParams{ProjectID: api.ProjectID(other.ID), PolicyID: rev1.ID})
		require.NoError(t, err)
		require.IsType(t, &api.ListPolicyRevisionsNotFound{}, revisions, helpers.MustMarshal(t, revisions))

		list, err := otherClient.ListPolicies(t.Context(), api.ListPoliciesParams{ProjectID: api.ProjectID(other.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.ListPoliciesResponse{}, list, helpers.MustMarshal(t, list))
		assert.Empty(t, list.(*api.ListPoliciesResponse).Policies)
	})

	// The earlier subtests count this project's policies, so these publish
	// last.
	t.Run("the authentication and factor enrollment policies publish and read back", func(t *testing.T) {
		readBack := func(t *testing.T, id api.PolicyID) *api.Policy {
			t.Helper()
			resp, err := client.GetPolicy(t.Context(), api.GetPolicyParams{ProjectID: api.ProjectID(project.ID), PolicyID: id})
			require.NoError(t, err)
			require.IsType(t, &api.Policy{}, resp, helpers.MustMarshal(t, resp))
			return resp.(*api.Policy)
		}
		params := api.PublishPolicyParams{ProjectID: api.ProjectID(project.ID)}

		authenticationConfig := api.AuthenticationConfig{MfaEnabled: api.NewOptBool(true)}
		resp, err := client.PublishPolicy(t.Context(), api.NewAuthenticationPolicyInputPublishPolicyRequest(api.AuthenticationPolicyInput{
			Policy: api.AuthenticationPolicyNameAuthentication,
			Config: authenticationConfig,
		}), params)
		require.NoError(t, err)
		require.IsType(t, &api.Policy{}, resp, helpers.MustMarshal(t, resp))
		authentication, ok := resp.(*api.Policy).GetAuthenticationPolicy()
		require.True(t, ok, helpers.MustMarshal(t, resp))
		readAuthentication, ok := readBack(t, authentication.ID).GetAuthenticationPolicy()
		require.True(t, ok)
		assert.Equal(t, authenticationConfig, readAuthentication.Config)

		enrollmentConfig := api.FactorEnrollmentConfig{
			FirstEnrollment:             api.NewOptFactorEnrollmentConfigFirstEnrollment(api.FactorEnrollmentConfigFirstEnrollmentNone),
			FactorEnrollmentLinkSeconds: api.NewOptInt(86400),
		}
		resp, err = client.PublishPolicy(t.Context(), api.NewFactorEnrollmentPolicyInputPublishPolicyRequest(api.FactorEnrollmentPolicyInput{
			Policy: api.FactorEnrollmentPolicyNameFactorEnrollment,
			Config: enrollmentConfig,
		}), params)
		require.NoError(t, err)
		require.IsType(t, &api.Policy{}, resp, helpers.MustMarshal(t, resp))
		enrollment, ok := resp.(*api.Policy).GetFactorEnrollmentPolicy()
		require.True(t, ok, helpers.MustMarshal(t, resp))
		readEnrollment, ok := readBack(t, enrollment.ID).GetFactorEnrollmentPolicy()
		require.True(t, ok)
		assert.Equal(t, enrollmentConfig, readEnrollment.Config)
	})
}

// TestPasswordPolicyEnforced publishes a password policy over the API and
// checks the gate applies it everywhere a password is set: the admin API and
// registration.
func TestPasswordPolicyEnforced(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	deployPrimary(t, project.ID)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	passwordSetPolicy(t, publishPolicy(t, client, project.ID, api.PasswordSetConfig{MinLength: api.NewOptInt(12)}))
	// Publishing does not change the password gate. A primary deployment has
	// to pin the revision before setUserPassword or registration serves it.
	deployPrimary(t, project.ID)

	t.Run("admin API", func(t *testing.T) {
		user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
			ProjectID:  project.ID,
			SchemaURL:  test_data.UserSchemaURL,
			Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "policy.enforced@example.com"),
		})
		require.NoError(t, err)
		params := api.SetUserPasswordParams{ProjectID: api.ProjectID(project.ID), UserID: api.UserID(user.ID)}

		resp, err := client.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: "short-pass"}, params)
		require.NoError(t, err)
		require.IsType(t, &api.SetUserPasswordBadRequest{}, resp, helpers.MustMarshal(t, resp))
		body := resp.(*api.SetUserPasswordBadRequest)
		assert.Equal(t, domain.ErrUserPasswordPolicyViolation(nil).Code, string(body.Type))
		assert.JSONEq(t, `{"policy":"password","operation":"auth.factor.password.set","violations":{"min_length":12}}`, string(body.UserPasswordPolicyViolation.Details.Value["details"]))

		resp, err = client.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: "a-long-enough-password"}, params)
		require.NoError(t, err)
		assert.IsType(t, &api.SetUserPasswordNoContent{}, resp, helpers.MustMarshal(t, resp))
	})

	t.Run("registration", func(t *testing.T) {
		schemaURL := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)
		defResp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
			FlowDefinition: passwordRegisterFlowDefinition(schemaURL),
		}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.FlowDefinitionResponse{}, defResp)

		deployPrimary(t, project.ID)
		createResp, err := client.CreateFlow(t.Context(), &api.CreateFlowRequest{
			Purpose: api.CreateFlowRequestPurposeRegister,
		}, api.CreateFlowParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.FlowResponseHeaders{}, createResp, helpers.MustMarshal(t, createResp))
		flowHeaders := createResp.(*api.FlowResponseHeaders)

		// The step that sets the password shows the policy's bounds, with the
		// cap as the maximum the policy leaves unset.
		var shown api.FieldValidation
		for _, f := range flowHeaders.Response.Step.Fields {
			if f.Name == "x-auth-methods#password" {
				shown = f.Validation.Or(api.FieldValidation{})
			}
		}
		assert.Equal(t, api.NewOptInt(12), shown.MinLength)
		assert.Equal(t, api.NewOptInt(domain.MaxPasswordLength), shown.MaxLength)

		// Ten characters are refused on the step that collects them.
		submitResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), mustExtractZflow(t, flowHeaders.SetCookie)), &api.FlowSubmitRequest{
			Action: "submit",
			Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
				"email":                   jx.Raw(`"policy-register@example.com"`),
				"x-auth-methods#password": jx.Raw(`"short-pass"`),
			}),
		}, api.SubmitFlowStepParams{ProjectID: api.ProjectID(project.ID), FlowID: flowHeaders.Response.ID})
		require.NoError(t, err)
		require.IsType(t, &api.SubmitFlowStepBadRequestHeaders{}, submitResp, helpers.MustMarshal(t, submitResp))
		badStep := badRequestStep(t, submitResp)
		errVal, errSet := badStep.Step.Error.Get()
		require.True(t, errSet)
		assert.Equal(t, "error.x-auth-methods#password_min_length", errVal)
	})
}

// TestPasswordPolicyFollowsTheConfiguration runs register flows the way a
// browser on the project's origin does, so each resolves the configuration
// applied there, and reads the minimum the password step shows, which comes
// from the same resolver the gate uses.
func TestPasswordPolicyFollowsTheConfiguration(t *testing.T) {
	t.Parallel()

	const origin = "https://policy.acme.test"
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	deployPrimary(t, project.ID)
	_, err = harness.EnsureProjectService(t).AddOrigin(t.Context(), project.ID, domain.Origin{Pattern: origin, Kind: domain.OriginKindPrimary})
	require.NoError(t, err)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	deploy := func(t *testing.T, policies ...api.PublishPolicyRequest) {
		t.Helper()
		deployPolicies(t, client, project.ID, policies...)
	}
	// shownMinimum opens a register flow at the origin and returns the minimum
	// its password step shows, 0 without a policy.
	shownMinimum := func(t *testing.T) int {
		t.Helper()
		body, err := json.Marshal(map[string]string{"project_id": project.ID, "purpose": "register"})
		require.NoError(t, err)
		resp, raw := postFlow(t, "/projects/"+project.ID+"/flows", body, origin, nil)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
		var opened api.FlowResponse
		require.NoError(t, opened.UnmarshalJSON(raw), string(raw))
		for _, field := range opened.Step.Fields {
			if field.Name == "x-auth-methods#password" {
				return field.Validation.Or(api.FieldValidation{}).MinLength.Or(0)
			}
		}
		require.Fail(t, "no password field", string(raw))
		return 0
	}
	minimum := func(n int) api.PublishPolicyRequest {
		return passwordPolicyRequest(api.PasswordSetConfig{MinLength: api.NewOptInt(n)})
	}

	deploy(t, minimum(12))
	assert.Equal(t, 12, shownMinimum(t), "the applied configuration's policy applies")

	// Publishing the policy is a save, and a save is live.
	passwordSetPolicy(t, publishPolicy(t, client, project.ID, api.PasswordSetConfig{MinLength: api.NewOptInt(20)}))
	assert.Equal(t, 20, shownMinimum(t), "a published policy applies at once")

	deploy(t)
	assert.Equal(t, 20, shownMinimum(t), "an apply never removes what it leaves out")

	// The files would overwrite the policy published through the API, so
	// the apply is refused until it is forced.
	refused := applyPolicies(t, client, project.ID, false, minimum(12))
	require.IsType(t, &api.PublishConfigurationConflict{}, refused, helpers.MustMarshal(t, refused))
	assert.Equal(t, api.IntegrityWouldOverwritePublishConfigurationConflict, refused.(*api.PublishConfigurationConflict).Type)
	assert.Equal(t, 20, shownMinimum(t), "a refused apply changes nothing")
	require.IsType(t, &api.ApplyResponse{}, applyPolicies(t, client, project.ID, true, minimum(12)))
	assert.Equal(t, 12, shownMinimum(t), "a forced apply brings it back")
}

// TestPasswordPolicyFollowsTheNewestPrimaryDeployment applies a configuration
// with a strict policy and then one with a lenient one. A password set through
// the API follows the newest.
func TestPasswordPolicyFollowsTheNewestPrimaryDeployment(t *testing.T) {
	t.Parallel()

	const origin = "https://password-default.acme.test"
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	_, err = harness.EnsureProjectService(t).AddOrigin(t.Context(), project.ID, domain.Origin{Pattern: origin, Kind: domain.OriginKindPrimary})
	require.NoError(t, err)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	deployPolicies(t, client, project.ID, passwordPolicyRequest(api.PasswordSetConfig{MinLength: api.NewOptInt(12)}))
	deployPolicies(t, client, project.ID, passwordPolicyRequest(api.PasswordSetConfig{MinLength: api.NewOptInt(8)}))

	user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
		ProjectID:  project.ID,
		SchemaURL:  test_data.UserSchemaURL,
		Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "newest-primary-policy@example.com"),
	})
	require.NoError(t, err)
	set, err := client.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: "short-pass"}, api.SetUserPasswordParams{ProjectID: api.ProjectID(project.ID), UserID: api.UserID(user.ID)})
	require.NoError(t, err)
	assert.IsType(t, &api.SetUserPasswordNoContent{}, set, helpers.MustMarshal(t, set))
}

// TestPasswordPolicyFollowsTheCallersOrigin deploys a release with a lenient
// policy to primary and one with a strict policy to a preview URL. A password set from the
// preview follows the preview's release; one with no Origin, or from the
// console, follows the newest primary deployment.
func TestPasswordPolicyFollowsTheCallersOrigin(t *testing.T) {
	t.Parallel()

	const primaryOrigin = "https://password-origin.acme.test"
	const previewURL = "https://password-git-sso-acmeinc.vercel.app"
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	for _, origin := range []domain.Origin{
		{Pattern: primaryOrigin, Kind: domain.OriginKindPrimary},
		{Pattern: "https://*-acmeinc.vercel.app", Kind: domain.OriginKindPreview},
	} {
		_, err = harness.EnsureProjectService(t).AddOrigin(t.Context(), project.ID, origin)
		require.NoError(t, err)
	}
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	// The strict configuration goes to the preview and the lenient one to
	// primary: the apply serves primary only, so the strict one is applied
	// first and its release deployed to the preview by hand.
	deployPolicies(t, client, project.ID, passwordPolicyRequest(api.PasswordSetConfig{MinLength: api.NewOptInt(12)}))
	strict, _, err := harness.EnsureServiceDB(t).Statements().GetLiveDeploymentWithRelease(t.Context(), project.ID, primaryOrigin, time.Now())
	require.NoError(t, err)
	deployPolicies(t, client, project.ID, passwordPolicyRequest(api.PasswordSetConfig{MinLength: api.NewOptInt(8)}))
	_, err = service.NewDeploymentService(harness.EnsureServiceDB(t), harness.EnsureVariableService(t)).Create(t.Context(), service.CreateDeploymentInput{
		ProjectID:  project.ID,
		ReleaseID:  strict.ReleaseID,
		OriginKind: domain.DeploymentOriginKindPreview,
		Origins:    []string{previewURL},
		Reason:     domain.DeploymentReasonDeploy,
		PreviewTTL: time.Hour,
	})
	require.NoError(t, err)

	user, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
		ProjectID:  project.ID,
		SchemaURL:  test_data.UserSchemaURL,
		Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "origin-policy@example.com"),
	})
	require.NoError(t, err)
	setFrom := func(origin string) api.SetUserPasswordRes {
		params := api.SetUserPasswordParams{ProjectID: api.ProjectID(project.ID), UserID: api.UserID(user.ID)}
		if origin != "" {
			parsed, err := url.Parse(origin)
			require.NoError(t, err)
			params.Origin = api.NewOptURI(*parsed)
		}
		resp, err := client.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: "short-pass"}, params)
		require.NoError(t, err)
		return resp
	}

	refused := setFrom(previewURL)
	require.IsType(t, &api.SetUserPasswordBadRequest{}, refused, helpers.MustMarshal(t, refused))
	assert.Equal(t, domain.ErrUserPasswordPolicyViolation(nil).Code, string(refused.(*api.SetUserPasswordBadRequest).Type))

	// The refusal is on record as the policy's decision: the revision, the
	// failed rule, and the user the call was about, who exists.
	listed, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), events.ListOptions(project.ID, 100))
	require.NoError(t, err)
	var denials []*domain.Event
	for _, ev := range listed.Items {
		if ev.EventType == domain.EventTypePolicyEvaluateDenied {
			denials = append(denials, ev)
		}
	}
	require.Len(t, denials, 1)
	assert.Equal(t, domain.EventCategoryPolicy, denials[0].Category)
	require.NotNil(t, denials[0].UserID)
	assert.Equal(t, user.ID, *denials[0].UserID)
	var decision domain.PolicyDecisionPayload
	require.NoError(t, json.Unmarshal(denials[0].Payload, &decision))
	assert.Equal(t, domain.OperationPasswordSet, decision.Operation)
	assert.NotEmpty(t, decision.RevisionID)
	assert.EqualValues(t, 12, decision.Violations["min_length"])

	for _, origin := range []string{"", helpers.ConsoleOrigin, primaryOrigin} {
		assert.IsType(t, &api.SetUserPasswordNoContent{}, setFrom(origin), "Origin %q", origin)
	}
	unlisted := setFrom("https://elsewhere.acme.test")
	require.IsType(t, &api.SetUserPasswordForbidden{}, unlisted, helpers.MustMarshal(t, unlisted))
}

// deployPolicies applies a configuration of the register flow and policies,
// which the primary origins then serve.
func deployPolicies(t *testing.T, client *helpers.ApiClient, projectID string, policies ...api.PublishPolicyRequest) {
	t.Helper()
	resp := applyPolicies(t, client, projectID, false, policies...)
	require.IsType(t, &api.ApplyResponse{}, resp, helpers.MustMarshal(t, resp))
}

// applyPolicies applies the register flow and policies, forced if force.
func applyPolicies(t *testing.T, client *helpers.ApiClient, projectID string, force bool, policies ...api.PublishPolicyRequest) api.PublishConfigurationRes {
	t.Helper()
	resp, err := client.PublishConfiguration(t.Context(), &api.ApplyRequest{
		Bundle: api.ConfigurationBundle{
			FlowDefinitions: []api.FlowDefinition{passwordRegisterFlowDefinition("human-user")},
			Policies:        policies,
		},
		Force: api.NewOptBool(force),
	}, api.PublishConfigurationParams{ProjectID: api.ProjectID(projectID)})
	require.NoError(t, err)
	return resp
}

func evaluatePasswordPolicy(t *testing.T, client *helpers.ApiClient, projectID string, config api.PasswordSetConfig, password string, facts api.OptPasswordSetEvaluateFacts) api.EvaluatePolicyRes {
	t.Helper()
	resp, err := client.EvaluatePolicy(t.Context(), api.NewPasswordSetEvaluateRequestEvaluatePolicyRequest(api.PasswordSetEvaluateRequest{
		Policy: api.PasswordPolicyNamePassword,
		Config: config,
		Input:  api.PasswordSetEvaluateInput{Password: password},
		Facts:  facts,
	}), api.EvaluatePolicyParams{ProjectID: api.ProjectID(projectID)})
	require.NoError(t, err)
	return resp
}

// TestEvaluatePolicy covers the dry run: it answers what a password set would,
// in the live error's terms, and stores nothing (ADR 066, #1445).
func TestEvaluatePolicy(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	config := api.PasswordSetConfig{MinLength: api.NewOptInt(12), HistoryDepth: api.NewOptInt(2)}

	decision := func(t *testing.T, resp api.EvaluatePolicyRes) *api.EvaluatePolicyResponse {
		t.Helper()
		require.IsType(t, &api.EvaluatePolicyResponse{}, resp, helpers.MustMarshal(t, resp))
		return resp.(*api.EvaluatePolicyResponse)
	}

	t.Run("allowed", func(t *testing.T) {
		got := decision(t, evaluatePasswordPolicy(t, client, project.ID, config, "a-long-enough-one", api.OptPasswordSetEvaluateFacts{}))
		assert.True(t, got.Allowed)
		assert.False(t, got.Code.IsSet())
		assert.False(t, got.Violations.IsSet())
	})

	t.Run("refused with the live code and violations", func(t *testing.T) {
		got := decision(t, evaluatePasswordPolicy(t, client, project.ID, config, "short1", api.OptPasswordSetEvaluateFacts{}))
		assert.False(t, got.Allowed)
		assert.Equal(t, "user.password_policy_violation", got.Code.Or(""))
		violations, ok := got.Violations.Get()
		require.True(t, ok)
		assert.JSONEq(t, `12`, string(violations["min_length"]))
	})

	t.Run("the stated history counts for a user's own set", func(t *testing.T) {
		facts := api.NewOptPasswordSetEvaluateFacts(api.PasswordSetEvaluateFacts{HistoryMatches: []bool{false, true}})
		got := decision(t, evaluatePasswordPolicy(t, client, project.ID, config, "a-long-enough-one", facts))
		assert.False(t, got.Allowed)
		violations, _ := got.Violations.Get()
		assert.Contains(t, violations, "history_depth")
	})

	t.Run("an empty password answers the live guard", func(t *testing.T) {
		got := decision(t, evaluatePasswordPolicy(t, client, project.ID, config, "", api.OptPasswordSetEvaluateFacts{}))
		assert.False(t, got.Allowed)
		assert.Equal(t, "user.password_empty", got.Code.Or(""))
	})

	t.Run("an invalid config is refused as a publish refuses it", func(t *testing.T) {
		resp := evaluatePasswordPolicy(t, client, project.ID,
			api.PasswordSetConfig{MinLength: api.NewOptInt(20), MaxLength: api.NewOptInt(10)}, "x", api.OptPasswordSetEvaluateFacts{})
		require.IsType(t, &api.EvaluatePolicyBadRequest{}, resp, helpers.MustMarshal(t, resp))
		denied := resp.(*api.EvaluatePolicyBadRequest)
		assert.True(t, denied.IsPolInvalid(), helpers.MustMarshal(t, resp))
	})

	t.Run("the authentication policy answers for the stated checks", func(t *testing.T) {
		evaluate := func(t *testing.T, factor api.CompletedFactor) *api.EvaluatePolicyResponse {
			t.Helper()
			factor.VerifiedAt = time.Now()
			resp, err := client.EvaluatePolicy(t.Context(), api.NewAuthenticationEvaluateRequestEvaluatePolicyRequest(api.AuthenticationEvaluateRequest{
				Policy:    api.AuthenticationPolicyNameAuthentication,
				Config:    api.AuthenticationConfig{MfaEnabled: api.NewOptBool(true)},
				Operation: api.AuthenticationEvaluateOperationAuthAttemptHandOff,
				Facts:     api.NewOptAuthenticationEvaluateFacts(api.AuthenticationEvaluateFacts{CompletedFactors: []api.CompletedFactor{factor}}),
			}), api.EvaluatePolicyParams{ProjectID: api.ProjectID(project.ID)})
			require.NoError(t, err)
			return decision(t, resp)
		}

		got := evaluate(t, api.CompletedFactor{Method: api.FactorMethodPassword})
		assert.False(t, got.Allowed)
		assert.Equal(t, domain.ErrAuthAttemptUnmetAuthenticationRequirements().Code, got.Code.Or(""))
		violations, _ := got.Violations.Get()
		assert.JSONEq(t, `true`, string(violations["mfa"]))

		got = evaluate(t, api.CompletedFactor{Method: api.FactorMethodPasskey, Payload: api.NewOptCompletedFactorPayload(api.CompletedFactorPayload{
			Type: api.PasskeyFactorPayloadCompletedFactorPayload,
			PasskeyFactorPayload: api.PasskeyFactorPayload{
				Method:       api.PasskeyFactorPayloadMethodPasskey,
				CredentialID: "Y3JlZGVudGlhbDE",
				UserVerified: true,
			},
		})})
		assert.True(t, got.Allowed)
		assert.False(t, got.Violations.IsSet())
	})

	t.Run("an oversized body is refused before evaluating", func(t *testing.T) {
		for name, req := range map[string]api.PasswordSetEvaluateRequest{
			"a password above 4096 characters": {Input: api.PasswordSetEvaluateInput{Password: strings.Repeat("a", 4097)}},
			"more history than any depth reads": {
				Input: api.PasswordSetEvaluateInput{Password: "x"},
				Facts: api.NewOptPasswordSetEvaluateFacts(api.PasswordSetEvaluateFacts{HistoryMatches: make([]bool, 5)}),
			},
		} {
			t.Run(name, func(t *testing.T) {
				req.Policy = api.PasswordPolicyNamePassword
				req.Config = config
				_, err := client.EvaluatePolicy(t.Context(), api.NewPasswordSetEvaluateRequestEvaluatePolicyRequest(req), api.EvaluatePolicyParams{ProjectID: api.ProjectID(project.ID)})
				// The generated client validates its own request, so the bound
				// is part of the contract both sides read.
				require.Error(t, err)
			})
		}
	})

	t.Run("nothing is stored", func(t *testing.T) {
		resp, err := client.ListPolicies(t.Context(), api.ListPoliciesParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.ListPoliciesResponse{}, resp, helpers.MustMarshal(t, resp))
		assert.Empty(t, resp.(*api.ListPoliciesResponse).Policies)
	})
}
