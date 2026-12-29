//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/descope/virtualwebauthn"
	"github.com/go-faster/jx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// A passkey created in a flow that collected no identifier value is labeled
// with the user's designated identifier; a typed value keeps labelling it.

func TestPasskeyRegisterLabel_AfterProviderSignIn(t *testing.T) {
	f := newSSOResolutionFixture(t, helpers.OIDCConnection("google"))
	definition := ssoLoginFlowDefinition(defaultSchemaURL())
	definition.Name = "sso-passkey-label"
	definition.Steps[0].Transitions.Value["sso_authenticated"] = api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("enroll")}
	definition.Steps = append(definition.Steps, passkeyRegisterEnrollStep())
	resp, err := f.client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: definition,
	}, api.PublishFlowDefinitionParams{ProjectID: f.projectID()})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, resp, helpers.MustMarshal(t, resp))
	f.definitionName = definition.Name

	const email = "a@example.com"
	userID := "user_" + helpers.RandString(8)
	createAttemptUser(t, f.project, f.team, defaultSchemaURL(), userID, map[string]string{"email": email})
	f.link(t, f.connection.ID, "sub-1", userID)

	flow := f.startFlow(t, nil)
	parkSSOResult(t, f.project.ID, flow.attemptID, f.connection.RevisionID, "sub-1", emailClaims(), map[string]bool{"email": true})
	enroll := advance(t, &flow, f.getStep(t, flow))
	require.Equal(t, "enroll", enroll.Step.Name)

	name, displayName := issuePasskeyRegisterLabels(t, f.client, flow.id, flow.zflow)
	assert.Equal(t, email, name)
	assert.Equal(t, email, displayName)
}

func TestPasskeyRegisterLabel_AfterPasskeySignIn(t *testing.T) {
	project, team := passkeyLabelProject(t)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	defResp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: passkeyThenPasskeyRegisterFlowDefinition(defaultSchemaURL()),
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, defResp, helpers.MustMarshal(t, defResp))
	deployPrimary(t, project.ID)

	email := helpers.RandString(10) + "@example.com"
	userID := "user_" + helpers.RandString(10)
	createAttemptUser(t, project, team, defaultSchemaURL(), userID, map[string]string{"email": email})

	flowID, zflow := signInWithPasskey(t, client, project.ID, userID)
	name, displayName := issuePasskeyRegisterLabels(t, client, flowID, zflow)
	assert.Equal(t, email, name)
	assert.Equal(t, email, displayName)
}

func TestPasskeyRegisterLabel_TypedIdentifier(t *testing.T) {
	project, team := passkeyLabelProject(t)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	defResp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: passwordThenPasskeyRegisterFlowDefinition(defaultSchemaURL()),
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, defResp, helpers.MustMarshal(t, defResp))
	deployPrimary(t, project.ID)

	const (
		email    = "b@example.com"
		password = "correct-horse-battery-staple"
	)
	userID := "user_" + helpers.RandString(10)
	createAttemptUser(t, project, team, defaultSchemaURL(), userID, map[string]string{"email": email})
	setAttemptPassword(t, project, userID, password)

	created, err := client.CreateFlow(t.Context(), &api.CreateFlowRequest{
		Purpose: api.CreateFlowRequestPurposeLogin,
	}, api.CreateFlowParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, created, helpers.MustMarshal(t, created))
	flow := ssoFlow{id: created.(*api.FlowResponseHeaders).Response.ID, zflow: mustExtractZflow(t, created.(*api.FlowResponseHeaders).SetCookie)}

	for _, submit := range []struct{ field, value, next string }{
		{"email", email, "password"},
		{"x-auth-methods#password", password, "enroll"},
	} {
		resp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), flow.zflow), &api.FlowSubmitRequest{
			Action: "submit",
			Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
				submit.field: jx.Raw(helpers.MustMarshal(t, submit.value)),
			}),
		}, api.SubmitFlowStepParams{ProjectID: api.ProjectID(project.ID), FlowID: flow.id})
		require.NoError(t, err)
		require.Equal(t, submit.next, advance(t, &flow, resp).Step.Name)
	}

	name, displayName := issuePasskeyRegisterLabels(t, client, flow.id, flow.zflow)
	assert.Equal(t, email, name)
	assert.Equal(t, email, displayName)
}

func TestPasskeyRegisterLabel_SchemaWithoutIdentifier(t *testing.T) {
	project, team := uvProject(t)
	const objectType = "passkey-label-user"
	show := domain.FlowStepCompleteShow
	built, err := harness.EnsureReleaseService(t).Build(t.Context(), service.BuildReleaseInput{
		ProjectID: project.ID,
		Schemas: []service.BuildSchema{{Document: fmt.Appendf(nil, `{
			"$schema": "https://json-schema.org/draft/2020-12/schema",
			"kind": "user-schema",
			"metaSchema": "%s/user-schema.json",
			"objectType": %q,
			"type": "object",
			"x-auth-methods": {"passkey": {"enabled": true}},
			"properties": {"email": {"type": "string", "format": "email"}}
		}`, helpers.BuiltinSchemaBaseURL, objectType)}},
		FlowDefinitions: []service.BuildFlowDefinition{{Request: service.FlowDefinitionRequest{
			ProjectID:     project.ID,
			Name:          "passkey-label-login",
			SchemaVersion: "1.0.0",
			UserSchema:    objectType,
			Purposes:      map[string]string{"login": "identifier"},
			Steps: []domain.FlowDefinitionStep{
				{
					Name:        "identifier",
					Actions:     []domain.FlowStepAction{{Name: "passkey", Kind: domain.FlowActionKindPasskey, Primary: true}},
					Transitions: map[string]domain.FlowStepTransition{"passkey": {Target: "enroll"}},
				},
				{
					Name:        "enroll",
					Actions:     []domain.FlowStepAction{{Name: "passkey_register", Kind: domain.FlowActionKindPasskeyRegister, Primary: true}},
					Transitions: map[string]domain.FlowStepTransition{"passkey_register": {Target: "done"}},
				},
				{Name: "done", Complete: &show},
			},
		}}},
	})
	require.NoError(t, err)
	_, err = harness.EnsureDeploymentService(t).Deploy(t.Context(), service.DeployInput{
		ProjectID: project.ID,
		ReleaseID: built.Release.ID,
		To:        domain.DeployToPrimary(),
		Reason:    domain.DeploymentReasonDeploy,
	})
	require.NoError(t, err)
	pin, ok := built.Release.Pins(domain.ReleasePointerKindSchema)[objectType]
	require.True(t, ok, "the release pins the user schema")

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	userID := "user_" + helpers.RandString(10)
	createAttemptUser(t, project, team, pin.RevisionID, userID, map[string]string{"email": helpers.RandString(10) + "@example.com"})

	flowID, zflow := signInWithPasskey(t, client, project.ID, userID)
	name, displayName := issuePasskeyRegisterLabels(t, client, flowID, zflow)
	assert.Equal(t, "Passkey account", name)
	assert.Empty(t, displayName)
}

// passkeyLabelProject is a project without origins, for deployPrimary, and a
// team for its users.
func passkeyLabelProject(t *testing.T) (*domain.Project, *domain.Team) {
	t.Helper()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: project.ID, Name: helpers.TeamName()})
	require.NoError(t, err)
	return project, team
}

// signInWithPasskey seeds a passkey for userID, starts a flow and signs
// in with it, with user verification, on the first step. It returns the flow
// on the enroll step.
func signInWithPasskey(t *testing.T, client *helpers.ApiClient, projectID, userID string) (string, string) {
	t.Helper()
	origin := passkeyOrigin(t, harness.EnsureTestServer(t).URL)
	rp := virtualwebauthn.RelyingParty{ID: origin.Hostname(), Name: origin.Hostname(), Origin: origin.String()}
	authenticator := virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserHandle: []byte(userID)})
	credential := virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
	// An ASCII credential id keeps string(credential.ID) valid for a TEXT column.
	credential.ID = []byte("pk-label-" + helpers.RandString(10))
	authenticator.AddCredential(credential)
	require.NoError(t, harness.EnsureUserPasskeyFixture(t).Create(t.Context(), &domain.CreateUserPasskey{
		ProjectID:    projectID,
		UserID:       userID,
		CredentialID: base64.RawURLEncoding.EncodeToString(credential.ID),
		PublicKey:    credential.Key.AttestationData(),
		AAGUID:       authenticator.Aaguid[:],
		Transports:   []string{},
	}))

	created, err := client.CreateFlow(t.Context(), &api.CreateFlowRequest{
		Purpose: api.CreateFlowRequestPurposeLogin,
	}, api.CreateFlowParams{ProjectID: api.ProjectID(projectID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, created, helpers.MustMarshal(t, created))
	flow := ssoFlow{id: created.(*api.FlowResponseHeaders).Response.ID, zflow: mustExtractZflow(t, created.(*api.FlowResponseHeaders).SetCookie)}

	issued, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), flow.zflow), &api.FlowSubmitRequest{
		Action: "passkey",
	}, api.SubmitFlowStepParams{ProjectID: api.ProjectID(projectID), FlowID: flow.id, Origin: api.NewOptURI(*origin)})
	require.NoError(t, err)
	challenge := advance(t, &flow, issued).Step.Challenge
	require.True(t, challenge.Set && challenge.Value.Options.Set, "expected an assertion challenge: %s", helpers.MustMarshal(t, issued))
	challengeID, _ := challenge.Value.ChallengeID.Get()
	options, err := json.Marshal(challenge.Value.Options.Value)
	require.NoError(t, err)
	assertionOptions, err := virtualwebauthn.ParseAssertionOptions(string(options))
	require.NoError(t, err)
	var proof api.FlowSubmitRequestChallengeResponseProof
	require.NoError(t, json.Unmarshal([]byte(virtualwebauthn.CreateAssertionResponse(rp, authenticator, credential, *assertionOptions)), &proof))

	verified, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), flow.zflow), &api.FlowSubmitRequest{
		Action: "passkey",
		ChallengeResponse: api.NewOptFlowSubmitRequestChallengeResponse(api.FlowSubmitRequestChallengeResponse{
			ChallengeID: api.NewOptString(challengeID),
			Method:      api.NewOptString("passkey"),
			Proof:       api.NewOptFlowSubmitRequestChallengeResponseProof(proof),
		}),
	}, api.SubmitFlowStepParams{ProjectID: api.ProjectID(projectID), FlowID: flow.id})
	require.NoError(t, err)
	require.Equal(t, "enroll", advance(t, &flow, verified).Step.Name)
	return flow.id, flow.zflow
}

// issuePasskeyRegisterLabels takes the passkey_register action and returns the
// user.name and user.displayName of the creation options.
func issuePasskeyRegisterLabels(t *testing.T, client *helpers.ApiClient, flowID, zflow string) (string, string) {
	t.Helper()
	origin := passkeyOrigin(t, harness.EnsureTestServer(t).URL)
	resp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		Action: "passkey_register",
	}, api.SubmitFlowStepParams{ProjectID: client.ProjectID(t), FlowID: flowID, Origin: api.NewOptURI(*origin)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, resp, helpers.MustMarshal(t, resp))
	challenge := resp.(*api.FlowResponseHeaders).Response.Step.Challenge
	require.True(t, challenge.Set && challenge.Value.Options.Set, "expected creation options: %s", helpers.MustMarshal(t, resp))
	var options struct {
		User struct {
			Name        string `json:"name"`
			DisplayName string `json:"displayName"`
		} `json:"user"`
	}
	require.NoError(t, json.Unmarshal([]byte(helpers.MustMarshal(t, challenge.Value.Options.Value)), &options))
	return options.User.Name, options.User.DisplayName
}

func passkeyRegisterEnrollStep() api.FlowDefinitionStep {
	return api.FlowDefinitionStep{
		Name: "enroll",
		Actions: []api.StepAction{
			{Name: "passkey_register", Kind: api.StepActionKindPasskeyRegister, Primary: api.NewOptBool(true)},
		},
		Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
			"passkey_register": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
		}),
	}
}

// passkeyThenPasskeyRegisterFlowDefinition signs in with a passkey on the
// identifier step and then offers passkey enrollment.
func passkeyThenPasskeyRegisterFlowDefinition(userSchema string) api.FlowDefinition {
	return api.FlowDefinition{
		Name:       "passkey-then-passkey-register",
		UserSchema: userSchema,
		Purposes:   api.FlowDefinitionPurposes{"login": "identifier"},
		Steps: []api.FlowDefinitionStep{
			{
				Name:   "identifier",
				Fields: []string{"email"},
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
					{Name: "passkey", Kind: api.StepActionKindPasskey},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit":  api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
					"passkey": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("enroll")},
				}),
			},
			passkeyRegisterEnrollStep(),
			{Name: "done", Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow)},
		},
	}
}

// passwordThenPasskeyRegisterFlowDefinition signs in with an identifier and a
// password and then offers passkey enrollment.
func passwordThenPasskeyRegisterFlowDefinition(userSchema string) api.FlowDefinition {
	return api.FlowDefinition{
		Name:       "password-then-passkey-register",
		UserSchema: userSchema,
		Purposes:   api.FlowDefinitionPurposes{"login": "identifier"},
		Steps: []api.FlowDefinitionStep{
			{
				Name:   "identifier",
				Fields: []string{"email"},
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("password")},
				}),
			},
			{
				Name:   "password",
				Fields: []string{"x-auth-methods#password"},
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("enroll")},
				}),
			},
			passkeyRegisterEnrollStep(),
			{Name: "done", Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow)},
		},
	}
}
