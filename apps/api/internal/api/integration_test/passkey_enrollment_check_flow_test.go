//go:build postgres_integration || spanner_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"testing"

	"github.com/descope/virtualwebauthn"
	"github.com/go-faster/jx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// These tests run sequentially, like the SSO resolution tests they share
// fixtures with: each one creates a project and users.

const passkeyEnrollmentCheckPassword = "correct-horse-battery-staple"

// passkeyEnrollmentCheckFlowDefinition offers a passkey enrollment both after
// the password and, through enroll_passkey, before it: the second link is the
// path a person who only typed an email takes.
func passkeyEnrollmentCheckFlowDefinition(userSchemaURL string) api.FlowDefinition {
	return api.FlowDefinition{
		Name:       "passkey-enrollment-check",
		UserSchema: userSchemaURL,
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
					{Name: "passkey", Kind: api.StepActionKindPasskey},
					{Name: "enroll_passkey", Kind: api.StepActionKindNavigate},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit":         api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("passkey-enroll")},
					"passkey":        api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
					"enroll_passkey": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("passkey-enroll")},
				}),
			},
			{
				Name: "passkey-enroll",
				Actions: []api.StepAction{
					{Name: "passkey_register", Kind: api.StepActionKindPasskeyRegister, Primary: api.NewOptBool(true)},
					{Name: "skip", Kind: api.StepActionKindSubmit},
					{Name: "use_password", Kind: api.StepActionKindNavigate},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"passkey_register": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
					"skip":             api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
					"use_password":     api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("password")},
				}),
			},
			{
				Name:     "done",
				Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow),
			},
		},
	}
}

// passkeyEnrollmentSSOFlowDefinition offers a passkey enrollment after a
// provider sign-in, and on the step a provider collision binds its owner to.
const passkeyEnrollmentSSOFlowDefinition = `{
	"name": "passkey-enrollment-sso",
	"user_schema": %q,
	"purposes": {"login": "identifier"},
	"steps": [
		{
			"name": "identifier",
			"fields": ["email"],
			"sso_providers": ["google"],
			"actions": [{"name": "submit", "kind": "submit", "primary": true}],
			"transitions": {
				"submit": {"target": "done"},
				"sso_authenticated": {"target": "passkey-enroll"},
				"user_already_exists": {"target": "sso-conflict"}
			}
		},
		{
			"name": "passkey-enroll",
			"actions": [{"name": "passkey_register", "kind": "passkey_register", "primary": true}],
			"transitions": {"passkey_register": {"target": "done"}}
		},
		{
			"name": "sso-conflict",
			"actions": [{"name": "passkey_register", "kind": "passkey_register", "primary": true}],
			"transitions": {"passkey_register": {"target": "done"}}
		},
		{"name": "done", "complete": "show"}
	]
}`

// passkeyEnrollmentFlow is a started flow the helpers below advance.
type passkeyEnrollmentFlow struct {
	client *helpers.ApiClient
	origin *url.URL
	id     string
	zflow  string
}

// submit submits action with fields and, for a passkey ceremony, the origin a
// browser sends.
func (f *passkeyEnrollmentFlow) submit(t *testing.T, req *api.FlowSubmitRequest) api.SubmitFlowStepRes {
	t.Helper()
	resp, err := f.client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), f.zflow), req, api.SubmitFlowStepParams{
		FlowID: f.id,
		Origin: api.NewOptURI(*f.origin),
	})
	require.NoError(t, err)
	return resp
}

// step requires a step response, carries its cookie over and returns it.
func (f *passkeyEnrollmentFlow) step(t *testing.T, resp any) api.FlowResponse {
	t.Helper()
	flow := ssoFlow{id: f.id, zflow: f.zflow}
	got := advance(t, &flow, resp)
	f.zflow = flow.zflow
	return got
}

func (f *passkeyEnrollmentFlow) submitFields(t *testing.T, action string, fields map[string]string) api.FlowResponse {
	t.Helper()
	raw := api.FlowSubmitRequestFields{}
	for name, value := range fields {
		raw[name] = jx.Raw(helpers.MustMarshal(t, value))
	}
	req := &api.FlowSubmitRequest{Action: action}
	if len(raw) > 0 {
		req.Fields = api.NewOptFlowSubmitRequestFields(raw)
	}
	return f.step(t, f.submit(t, req))
}

// enrollPasskey runs both legs of passkey_register on the current step with a
// new credential and returns the step it lands on and the credential.
func (f *passkeyEnrollmentFlow) enrollPasskey(t *testing.T, auth virtualwebauthn.Authenticator) (api.FlowResponse, virtualwebauthn.Credential) {
	t.Helper()
	issued := f.step(t, f.submit(t, &api.FlowSubmitRequest{Action: "passkey_register"}))
	require.True(t, issued.Step.Challenge.Set, "expected a registration challenge: %s", helpers.MustMarshal(t, issued))
	challengeID, ok := issued.Step.Challenge.Value.ChallengeID.Get()
	require.True(t, ok)
	optionsJSON, err := json.Marshal(issued.Step.Challenge.Value.Options.Value)
	require.NoError(t, err)
	attestOpts, err := virtualwebauthn.ParseAttestationOptions(string(optionsJSON))
	require.NoError(t, err)
	cred := virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
	attestation := virtualwebauthn.CreateAttestationResponse(f.rp(), auth, cred, *attestOpts)
	var proof api.FlowSubmitRequestChallengeResponseProof
	require.NoError(t, json.Unmarshal([]byte(attestation), &proof))

	verified := f.step(t, f.submit(t, &api.FlowSubmitRequest{
		Action: "passkey_register",
		ChallengeResponse: api.NewOptFlowSubmitRequestChallengeResponse(api.FlowSubmitRequestChallengeResponse{
			ChallengeID: api.NewOptString(challengeID),
			Method:      api.NewOptString("passkey_register"),
			Proof:       api.NewOptFlowSubmitRequestChallengeResponseProof(proof),
		}),
	}))
	return verified, cred
}

func (f *passkeyEnrollmentFlow) rp() virtualwebauthn.RelyingParty {
	return virtualwebauthn.RelyingParty{ID: f.origin.Hostname(), Name: f.origin.Hostname(), Origin: f.origin.String()}
}

// requireEnrollmentRefused requires the 400 that echoes step with the
// unmet-requirements error, no ceremony and no handoff.
func requireEnrollmentRefused(t *testing.T, resp api.SubmitFlowStepRes, step string) {
	t.Helper()
	got := badRequestStep(t, resp)
	assert.Equal(t, step, got.Step.Name)
	assert.Equal(t, "error.unmet_authentication_requirements", got.Step.Error.Value)
	assert.False(t, got.Step.Challenge.Set, "a refused enrollment issues no challenge")
	assert.False(t, got.Step.Complete.Set)
	assert.False(t, got.HandoffToken.Set)
}

func requirePasskeyCount(t *testing.T, projectID, userID string, want int) {
	t.Helper()
	pks, err := harness.EnsureUserPasskeyFixture(t).ListByUser(t.Context(), projectID, userID)
	require.NoError(t, err)
	require.Len(t, pks, want)
}

// A login flow that offers a passkey enrollment before any check refuses it
// for a user named only by the identifier. Once the password checks, the same
// flow enrolls a passkey, and that passkey signs the user in on a new flow.
func TestPasskeyEnrollmentRequiresACheckInTheFlow(t *testing.T) {
	testServer := harness.EnsureTestServer(t)
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: project.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)

	email := helpers.RandString(8) + "@example.com"
	userID := "user_" + helpers.RandString(8)
	createAttemptUser(t, project, team, defaultSchemaURL(), userID, map[string]string{"email": email})
	setAttemptPassword(t, project, userID, passkeyEnrollmentCheckPassword)

	client, err := helpers.NewApiClient(testServer.URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	defResp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		ProjectID:      api.ProjectID(project.ID),
		FlowDefinition: passkeyEnrollmentCheckFlowDefinition(defaultSchemaURL()),
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, defResp, helpers.MustMarshal(t, defResp))
	deployPrimary(t, project.ID)

	origin := passkeyOrigin(t, testServer.URL)
	startFlow := func(t *testing.T) *passkeyEnrollmentFlow {
		t.Helper()
		resp, err := client.CreateFlow(t.Context(), &api.CreateFlowRequest{
			ProjectID: api.ProjectID(project.ID),
			Purpose:   api.CreateFlowRequestPurposeLogin,
		}, api.CreateFlowParams{})
		require.NoError(t, err)
		require.IsType(t, &api.FlowResponseHeaders{}, resp, helpers.MustMarshal(t, resp))
		created := resp.(*api.FlowResponseHeaders)
		require.Equal(t, "identifier", created.Response.Step.Name)
		return &passkeyEnrollmentFlow{client: client, origin: origin, id: created.Response.ID, zflow: mustExtractZflow(t, created.SetCookie)}
	}
	auth := virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserHandle: []byte(userID)})

	flow := startFlow(t)
	require.Equal(t, "password", flow.submitFields(t, "submit", map[string]string{"email": email}).Step.Name)
	require.Equal(t, "passkey-enroll", flow.submitFields(t, "enroll_passkey", nil).Step.Name)

	// The identifier alone does not let anyone enroll a passkey for its user.
	resp := flow.submit(t, &api.FlowSubmitRequest{Action: "passkey_register"})
	requireEnrollmentRefused(t, resp, "passkey-enroll")
	flow.step(t, resp)
	requirePasskeyCount(t, project.ID, userID, 0)
	reloaded, err := client.GetFlowStep(helpers.WithFlowCookie(t.Context(), flow.zflow), api.GetFlowStepParams{FlowID: flow.id})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, reloaded, helpers.MustMarshal(t, reloaded))
	assert.Equal(t, "passkey-enroll", reloaded.(*api.FlowResponseHeaders).Response.Step.Name)
	assert.False(t, reloaded.(*api.FlowResponseHeaders).Response.Step.Challenge.Set)

	// After the password, the same flow enrolls the passkey.
	require.Equal(t, "password", flow.submitFields(t, "use_password", nil).Step.Name)
	require.Equal(t, "passkey-enroll", flow.submitFields(t, "submit", map[string]string{"x-auth-methods#password": passkeyEnrollmentCheckPassword}).Step.Name)
	done, cred := flow.enrollPasskey(t, auth)
	assert.Equal(t, "done", done.Step.Name)
	assert.True(t, done.HandoffToken.Set)
	requirePasskeyCount(t, project.ID, userID, 1)

	// The enrolled passkey signs the user in on a new flow.
	next := startFlow(t)
	require.Equal(t, "password", next.submitFields(t, "submit", map[string]string{"email": email}).Step.Name)
	issued := next.step(t, next.submit(t, &api.FlowSubmitRequest{Action: "passkey"}))
	require.True(t, issued.Step.Challenge.Set, helpers.MustMarshal(t, issued))
	challengeID, ok := issued.Step.Challenge.Value.ChallengeID.Get()
	require.True(t, ok)
	optionsJSON, err := json.Marshal(issued.Step.Challenge.Value.Options.Value)
	require.NoError(t, err)
	assertionOpts, err := virtualwebauthn.ParseAssertionOptions(string(optionsJSON))
	require.NoError(t, err)
	auth.AddCredential(cred)
	assertion := virtualwebauthn.CreateAssertionResponse(next.rp(), auth, cred, *assertionOpts)
	var proof api.FlowSubmitRequestChallengeResponseProof
	require.NoError(t, json.Unmarshal([]byte(assertion), &proof))
	signedIn := next.step(t, next.submit(t, &api.FlowSubmitRequest{
		Action: "passkey",
		ChallengeResponse: api.NewOptFlowSubmitRequestChallengeResponse(api.FlowSubmitRequestChallengeResponse{
			ChallengeID: api.NewOptString(challengeID),
			Method:      api.NewOptString("passkey"),
			Proof:       api.NewOptFlowSubmitRequestChallengeResponseProof(proof),
		}),
	}))
	assert.Equal(t, "done", signedIn.Step.Name)
	assert.True(t, signedIn.HandoffToken.Set)
}

func newPasskeyEnrollmentSSOFixture(t *testing.T) *ssoResolutionFixture {
	t.Helper()
	f := newSSOResolutionFixture(t, helpers.OIDCConnection("google"))
	var def api.FlowDefinition
	require.NoError(t, def.UnmarshalJSON(fmt.Appendf(nil, passkeyEnrollmentSSOFlowDefinition, defaultSchemaURL())))
	resp, err := f.client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		ProjectID:      f.projectID(),
		FlowDefinition: def,
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, resp, helpers.MustMarshal(t, resp))
	f.definitionName = "passkey-enrollment-sso"
	return f
}

// A sign-in through an identity linked to the user is a check: the same flow
// enrolls a passkey for that user.
func TestPasskeyEnrollmentAfterLinkedSSOSignIn(t *testing.T) {
	f := newPasskeyEnrollmentSSOFixture(t)
	userID := f.createUser(t, defaultSchemaURL())
	f.link(t, f.connection.ID, "sub-"+userID, userID)
	started := f.startFlow(t, nil)
	parkSSOResult(t, f.project.ID, started.attemptID, f.connection.RevisionID, "sub-"+userID, emailClaims(), map[string]bool{"email": true})

	flow := &passkeyEnrollmentFlow{client: f.client, origin: passkeyOrigin(t, harness.EnsureTestServer(t).URL), id: started.id, zflow: started.zflow}
	require.Equal(t, "passkey-enroll", flow.step(t, f.getStep(t, started)).Step.Name)

	auth := virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserHandle: []byte(userID)})
	done, _ := flow.enrollPasskey(t, auth)
	assert.Equal(t, "done", done.Step.Name)
	assert.True(t, done.HandoffToken.Set)
	requirePasskeyCount(t, f.project.ID, userID, 1)
}

// A provider identity that only matches a user's email binds that user without
// proving anything about them: the flow refuses to enroll a passkey for them.
func TestPasskeyEnrollmentRefusedAfterSSOEmailCollision(t *testing.T) {
	f := newPasskeyEnrollmentSSOFixture(t)
	started, _, ownerID, _ := f.toConflict(t)

	flow := &passkeyEnrollmentFlow{client: f.client, origin: passkeyOrigin(t, harness.EnsureTestServer(t).URL), id: started.id, zflow: started.zflow}
	requireEnrollmentRefused(t, flow.submit(t, &api.FlowSubmitRequest{Action: "passkey_register"}), "sso-conflict")
	requirePasskeyCount(t, f.project.ID, ownerID, 0)
}
