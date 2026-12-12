//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	api "go.zitadel.com/zitadel/v5/api"
)

// TestFlowStepRendersSSOProvidersFromConnection covers a step whose
// sso_providers name connection slugs: the rendered step carries the
// connection's display name and template at its newest revision, a slug with
// no connection is dropped, and the stored definition keeps the raw slugs.
func TestFlowStepRendersSSOProvidersFromConnection(t *testing.T) {
	t.Parallel()
	f := newIdpFixture(t)
	f.create(t, helpers.OIDCConnection("google"))

	f.enableSSO(t)
	defResp, err := f.client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: ssoLoginFlowDefinition(apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)),
	}, api.PublishFlowDefinitionParams{ProjectID: f.projectID()})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, defResp, "create flow definition: %s", helpers.MustMarshal(t, defResp))
	definitionID := defResp.(*api.FlowDefinitionResponse).ID

	deployPrimary(t, string(f.projectID()))
	createResp, err := f.client.CreateFlow(t.Context(), &api.CreateFlowRequest{
		Purpose: api.CreateFlowRequestPurposeLogin,
	}, api.CreateFlowParams{ProjectID: f.projectID()})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, createResp, helpers.MustMarshal(t, createResp))
	flowHeaders := createResp.(*api.FlowResponseHeaders)
	require.Equal(t, "identifier", flowHeaders.Response.Step.Name)
	require.Equal(t, []api.SSOProvider{{ID: "google", Name: "Google", Template: ""}}, flowHeaders.Response.Step.SSOProviders,
		"a connection without template renders an empty one")

	renamed := helpers.OIDCConnection("google")
	renamed.DisplayName = "Google Workspace"
	renamed.Template = api.NewOptString("google")
	f.revise(t, renamed)

	stepResp, err := f.client.GetFlowStep(helpers.WithFlowCookie(t.Context(), mustExtractZflow(t, flowHeaders.SetCookie)), api.GetFlowStepParams{
		ProjectID: f.projectID(),
		FlowID:    flowHeaders.Response.ID,
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, stepResp, helpers.MustMarshal(t, stepResp))
	require.Equal(t, []api.SSOProvider{{ID: "google", Name: "Google", Template: ""}}, stepResp.(*api.FlowResponseHeaders).Response.Step.SSOProviders,
		"a revision reaches a flow only through a deployed release")

	getResp, err := f.client.GetFlowDefinition(t.Context(), api.GetFlowDefinitionParams{ProjectID: f.projectID(), FlowDefinitionID: definitionID})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, getResp, helpers.MustMarshal(t, getResp))
	require.Equal(t, []string{"google"}, getResp.(*api.FlowDefinitionResponse).FlowDefinition.Steps[0].SSOProviders,
		"the definition stores slugs, not the rendered providers")
}

func ssoLoginFlowDefinition(userSchema string) api.FlowDefinition {
	return api.FlowDefinition{
		Name:       "sso-login",
		UserSchema: userSchema,
		Purposes:   api.FlowDefinitionPurposes{"login": "identifier"},
		Steps: []api.FlowDefinitionStep{
			{
				Name:         "identifier",
				Fields:       []string{"email"},
				SSOProviders: []string{"google"},
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit":            api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
					"sso_authenticated": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
					// An SSO collision binds the owner only when the step
					// routes this outcome; the owner then signs in here.
					"user_already_exists": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("identifier")},
				}),
			},
			{
				Name:     "done",
				Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow),
			},
		},
	}
}
