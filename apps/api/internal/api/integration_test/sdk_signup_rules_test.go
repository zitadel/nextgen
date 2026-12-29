//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	configdefaults "github.com/zitadel/nextgen/packages/config/defaults"
	"go.zitadel.com/zitadel/v5"
	api "go.zitadel.com/zitadel/v5/api"
)

// The SDK changes what a project's sign-up asks for and its password rules on
// the server as it is: nothing about either is compiled in.
func TestSDKChangesSignupRules(t *testing.T) {
	t.Parallel()

	created, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	_, err = harness.EnsureProjectService(t).AddOrigin(t.Context(), created.ID, domain.Origin{Pattern: "https://signup-rules.example.com", Kind: domain.OriginKindPrimary})
	require.NoError(t, err)
	server := harness.EnsureTestServer(t).URL
	client, err := helpers.NewApiClient(server)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, created)
	sdk, err := zitadel.New(server, harness.ProjectSecret(t, created))
	require.NoError(t, err)
	project := zitadel.Project{ID: created.ID}

	_, err = sdk.Signup.Get(t.Context(), project)
	require.ErrorContains(t, err, "nothing is deployed")

	var flow api.FlowDefinition
	require.NoError(t, flow.UnmarshalJSON(configdefaults.DefaultLoginFlowDefinition()))
	built, err := client.BuildRelease(t.Context(), &api.BuildReleaseRequest{
		Bundle: api.ConfigurationBundle{FlowDefinitions: []api.FlowDefinition{flow}},
	}, api.BuildReleaseParams{ProjectID: api.ProjectID(created.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.BuildReleaseCreated{}, built, helpers.MustMarshal(t, built))
	deployed, err := client.CreateDeployment(t.Context(), &api.CreateDeploymentRequest{
		ReleaseID: api.NewOptReleaseID(built.(*api.BuildReleaseCreated).ID),
		Targets:   api.NewDeploymentPrimaryTargetDeploymentTargetsRequest(api.DeploymentPrimaryTargetPrimary),
	}, api.CreateDeploymentParams{ProjectID: api.ProjectID(created.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.CreateDeploymentCreated{}, deployed, helpers.MustMarshal(t, deployed))

	before, err := sdk.Signup.Get(t.Context(), project)
	require.NoError(t, err)
	assert.Zero(t, before.Password.MinLength)
	assert.NotContains(t, before.Ask, "company_name")

	company := &zitadel.SignupField{Type: "string", Title: "Company", Required: true}
	require.NoError(t, sdk.Signup.Update(t.Context(), project, zitadel.SignupRules{
		Ask:      map[string]*zitadel.SignupField{"company_name": company},
		Password: zitadel.PasswordRules{MinLength: 12},
	}))
	after, err := sdk.Signup.Get(t.Context(), project)
	require.NoError(t, err)
	assert.Equal(t, 12, after.Password.MinLength)
	assert.Equal(t, company, after.Ask["company_name"])
	assert.Equal(t, before.Ask["email"], after.Ask["email"])

	require.NoError(t, sdk.Signup.Update(t.Context(), project, zitadel.SignupRules{
		Ask: map[string]*zitadel.SignupField{"company_name": nil},
	}))
	after, err = sdk.Signup.Get(t.Context(), project)
	require.NoError(t, err)
	assert.Equal(t, before.Ask, after.Ask)
	assert.Equal(t, 12, after.Password.MinLength)

	// What a person signs in with can't be taken off the form.
	err = sdk.Signup.Update(t.Context(), project, zitadel.SignupRules{Ask: map[string]*zitadel.SignupField{"email": nil}})
	require.ErrorContains(t, err, "people sign in with it")
}
