//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"testing"

	"github.com/descope/virtualwebauthn"
	"github.com/go-faster/jx"
	"github.com/stretchr/testify/require"
	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	api "go.zitadel.com/zitadel/v5/api"
)

// TestPostCreateUserPasskeyUpsell exercises the example 06 distinguishing
// seam: register-with-password → create_user fires → same session enrolls
// a passkey via passkey_register on the freshly-created user.
//
// The existing registration_flow_test enrolls a passkey on a *pre-seeded*
// user; the seam this test covers is whether the session/_user_id pinned
// by create_user is correctly threaded into the next step's
// passkey_register challenge, which can only break at runtime.
func TestPostCreateUserPasskeyUpsell(t *testing.T) {
	testServer := harness.EnsureTestServer(t)

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	schemaURL := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)

	rpOriginURL := passkeyOrigin(t, testServer.URL)
	rpIDStr := rpOriginURL.Hostname()

	rp := virtualwebauthn.RelyingParty{ID: rpIDStr, Name: rpIDStr, Origin: rpOriginURL.String()}
	// UserHandle is ignored for passkey_register: the engine derives it from
	// the session's pinned _user_id, not the authenticator.
	auth := virtualwebauthn.NewAuthenticator()
	cred := virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)

	client, err := helpers.NewApiClient(testServer.URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	defResp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: passkeyUpsellFlowDefinition(schemaURL),
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, defResp, "create flow definition: %s", helpers.MustMarshal(t, defResp))

	deployPrimary(t, project.ID)
	createResp, err := client.CreateFlow(t.Context(), &api.CreateFlowRequest{
		Purpose: api.CreateFlowRequestPurposeRegister,
	}, api.CreateFlowParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, createResp, helpers.MustMarshal(t, createResp))
	flowHeaders := createResp.(*api.FlowResponseHeaders)
	flowID := flowHeaders.Response.ID
	require.Equal(t, "register", flowHeaders.Response.Step.Name)
	zflow := mustExtractZflow(t, flowHeaders.SetCookie)

	const (
		newEmail = "passkey-upsell@example.com"
		newPass  = "very-good-password-1"
	)

	// register → register-password
	regResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		Action: "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"email": jx.Raw(`"` + newEmail + `"`),
		}),
	}, api.SubmitFlowStepParams{
		ProjectID: api.ProjectID(project.ID),
		FlowID:    flowID,
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, regResp, helpers.MustMarshal(t, regResp))
	regOK := regResp.(*api.FlowResponseHeaders)
	require.Equal(t, "register-password", regOK.Response.Step.Name)
	zflow = mustExtractZflow(t, regOK.SetCookie)

	// register-password → passkey-upsell (create_user fires here)
	proof := currentSignupProofs(t, client, flowID, zflow)
	pwResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		GateProofs: proof,
		Action:     "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"x-auth-methods#password": jx.Raw(`"` + newPass + `"`),
		}),
	}, api.SubmitFlowStepParams{
		ProjectID: api.ProjectID(project.ID),
		FlowID:    flowID,
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, pwResp, helpers.MustMarshal(t, pwResp))
	pwOK := pwResp.(*api.FlowResponseHeaders)
	require.Equal(t, "passkey-upsell", pwOK.Response.Step.Name,
		"after create_user the session must be threaded into the passkey-upsell step")
	// Replay the solved proof with the pre-signup cookie while the attempt is
	// still live at the password step, before handoff.
	replay, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		Action: "submit", GateProofs: proof,
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"x-auth-methods#password": jx.Raw(`"` + newPass + `"`),
		}),
	}, api.SubmitFlowStepParams{ProjectID: api.ProjectID(project.ID), FlowID: flowID})
	require.NoError(t, err)
	require.IsType(t, &api.SubmitFlowStepForbidden{}, replay, helpers.MustMarshal(t, replay))
	require.EqualValues(t, "flow.proof_invalid", replay.(*api.SubmitFlowStepForbidden).FlowProofInvalid.Code)
	zflow = mustExtractZflow(t, pwOK.SetCookie)

	// User is now in the DB (create_user fired).
	users := harness.EnsureUserFixture(t)
	user, err := users.GetByAttributes(t.Context(), project.ID, []domain.Attribute{{Key: "email", Value: newEmail}})
	require.NoError(t, err, "create_user must persist exactly one user before the upsell")

	// passkey-upsell: issue passkey_register challenge for the just-created user.
	issueResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		Action: "passkey_register",
	}, api.SubmitFlowStepParams{
		ProjectID: api.ProjectID(project.ID),
		FlowID:    flowID,
		Origin:    api.NewOptURI(*rpOriginURL),
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, issueResp, helpers.MustMarshal(t, issueResp))
	issueOK := issueResp.(*api.FlowResponseHeaders)
	zflow = mustExtractZflow(t, issueOK.SetCookie)

	require.True(t, issueOK.Response.Step.Challenge.Set, "expected challenge on passkey_register issue")
	challenge := issueOK.Response.Step.Challenge.Value
	method, methodSet := challenge.Method.Get()
	require.True(t, methodSet)
	require.Equal(t, api.FlowStepChallengeMethodPasskeyRegister, method)
	challengeID, challengeIDSet := challenge.ChallengeID.Get()
	require.True(t, challengeIDSet)
	require.True(t, challenge.Options.Set, "expected creation options on passkey_register issue")

	creationOptionsJSON, err := json.Marshal(challenge.Options.Value)
	require.NoError(t, err)
	var creationOptions struct {
		User struct {
			Name        string `json:"name"`
			DisplayName string `json:"displayName"`
		} `json:"user"`
	}
	require.NoError(t, json.Unmarshal(creationOptionsJSON, &creationOptions))
	require.Equal(t, newEmail, creationOptions.User.Name)
	require.Equal(t, newEmail, creationOptions.User.DisplayName)
	attestOpts, err := virtualwebauthn.ParseAttestationOptions(string(creationOptionsJSON))
	require.NoError(t, err)
	attestationJSON := virtualwebauthn.CreateAttestationResponse(rp, auth, cred, *attestOpts)

	var attestProof api.FlowSubmitRequestChallengeResponseProof
	require.NoError(t, json.Unmarshal([]byte(attestationJSON), &attestProof))

	// Verify passkey_register → done.
	verifyResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		Action: "passkey_register",
		ChallengeResponse: api.NewOptFlowSubmitRequestChallengeResponse(api.FlowSubmitRequestChallengeResponse{
			ChallengeID: api.NewOptString(challengeID),
			Method:      api.NewOptString("passkey_register"),
			Proof:       api.NewOptFlowSubmitRequestChallengeResponseProof(attestProof),
		}),
	}, api.SubmitFlowStepParams{
		ProjectID: api.ProjectID(project.ID),
		FlowID:    flowID,
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, verifyResp, helpers.MustMarshal(t, verifyResp))
	verifyOK := verifyResp.(*api.FlowResponseHeaders)
	require.Equal(t, "done", verifyOK.Response.Step.Name)
	require.True(t, verifyOK.Response.Step.Complete.Set, "expected terminal step")

	// Passkey row exists for the freshly-created user — the seam works.
	passkeys := harness.EnsureUserPasskeyFixture(t)
	pks, err := passkeys.ListByUser(t.Context(), project.ID, user.ID)
	require.NoError(t, err, "passkey_register must enroll exactly one credential against the create_user-pinned ID")
	require.Len(t, pks, 1)
}

// TestPostCreateUserPasskeyUpsell_SkipsToDone confirms the skip branch of
// the upsell still terminates cleanly: after create_user, action=skip
// transitions to `done` without enrolling a passkey.
func TestPostCreateUserPasskeyUpsell_SkipsToDone(t *testing.T) {
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	schemaURL := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)

	server := harness.EnsureTestServer(t)
	client, err := helpers.NewApiClient(server.URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	defResp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: passkeyUpsellFlowDefinition(schemaURL),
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
	flowID := flowHeaders.Response.ID
	zflow := mustExtractZflow(t, flowHeaders.SetCookie)

	const (
		newEmail = "passkey-skip@example.com"
		newPass  = "very-good-password-2"
	)

	regResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		Action: "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"email": jx.Raw(`"` + newEmail + `"`),
		}),
	}, api.SubmitFlowStepParams{ProjectID: api.ProjectID(project.ID), FlowID: flowID})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, regResp, helpers.MustMarshal(t, regResp))
	regOK := regResp.(*api.FlowResponseHeaders)
	zflow = mustExtractZflow(t, regOK.SetCookie)

	pwResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		GateProofs: currentSignupProofs(t, client, flowID, mustExtractZflow(t, regOK.SetCookie)),
		Action:     "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"x-auth-methods#password": jx.Raw(`"` + newPass + `"`),
		}),
	}, api.SubmitFlowStepParams{ProjectID: api.ProjectID(project.ID), FlowID: flowID})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, pwResp, helpers.MustMarshal(t, pwResp))
	pwOK := pwResp.(*api.FlowResponseHeaders)
	require.Equal(t, "passkey-upsell", pwOK.Response.Step.Name)
	zflow = mustExtractZflow(t, pwOK.SetCookie)

	skipResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		Action: "skip",
	}, api.SubmitFlowStepParams{ProjectID: api.ProjectID(project.ID), FlowID: flowID})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, skipResp, helpers.MustMarshal(t, skipResp))
	skipOK := skipResp.(*api.FlowResponseHeaders)
	require.Equal(t, "done", skipOK.Response.Step.Name)
	require.True(t, skipOK.Response.Step.Complete.Set, "expected terminal step")
}

// passkeyUpsellFlowDefinition mirrors examples/06-combined-password-passkey's
// register sub-flow trimmed to the register → register-password → passkey-upsell
// → done path, using fields available on the default-human-user schema.
func passkeyUpsellFlowDefinition(userSchemaURL string) api.FlowDefinition {
	createUser := api.FlowDefinitionStepOnSuccessCreateUser
	return api.FlowDefinition{
		Name:       "register-with-passkey-upsell",
		UserSchema: userSchemaURL,
		Purposes:   api.FlowDefinitionPurposes{"register": "register"},
		Steps: []api.FlowDefinitionStep{
			{
				Name:   "register",
				Fields: []string{"email"},
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("register-password")},
				}),
			},
			{
				Name:      "register-password",
				Fields:    []string{"x-auth-methods#password"},
				OnSuccess: api.NewOptFlowDefinitionStepOnSuccess(createUser),
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("passkey-upsell")},
				}),
			},
			{
				Name: "passkey-upsell",
				Actions: []api.StepAction{
					{Name: "passkey_register", Kind: api.StepActionKindPasskeyRegister, Primary: api.NewOptBool(true)},
					{Name: "skip", Kind: api.StepActionKindSubmit},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"passkey_register": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
					"skip":             api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
				}),
			},
			{
				Name:     "done",
				Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow),
			},
		},
	}
}
