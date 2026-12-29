//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"testing"

	"github.com/descope/virtualwebauthn"
	"github.com/go-faster/jx"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/domain/domaintest"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/service"
)

// TestPasskeyRegisterAfterIdentifierOnlyIsRefused pins that naming an
// existing account is not enough to enrol a passkey on it. A customer's flow
// may offer passkey_register on the sign-in path right after the identifier
// step; the identifier pins the user on the attempt, but it proves nothing, so
// the enrolment must be refused, no credential stored and the sign-in left
// incomplete. Otherwise anyone who knows an email address could add their own
// passkey to that account and be signed in as its owner.
func TestPasskeyRegisterAfterIdentifierOnlyIsRefused(t *testing.T) {
	testServer := harness.EnsureTestServer(t)

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: project.ID, Name: helpers.TeamName()})
	require.NoError(t, err)

	schemaURL := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)

	// The victim: an existing account with a password and no passkey.
	victimID := "user_" + helpers.RandString(10)
	victimEmail := helpers.RandString(10) + "@example.com"
	email, err := domain.NewCreateAttribute("email", victimEmail, domain.AttributeUniquenessProject)
	require.NoError(t, err)
	users := harness.EnsureUserFixture(t)
	require.NoError(t, users.Create(t.Context(), &domain.CreateUser{
		ProjectID:               project.ID,
		SchemaURL:               schemaURL,
		ID:                      victimID,
		InitialMembershipTeamID: &team.ID,
		Attributes:              domain.CreateAttributes{*email},
	}))
	hash, err := harness.EnsureHasher(t).Hash(t.Context(), "correct-horse-battery-staple")
	require.NoError(t, err)
	require.NoError(t, users.SetPassword(t.Context(), &domain.SetUserPassword{
		ProjectID: project.ID, UserID: victimID, EncodedHash: domaintest.Hashed(t, hash),
	}))

	client, err := helpers.NewApiClient(testServer.URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	// The definition validates today: passkey is enabled on the default
	// schema, and nothing restricts where passkey_register may appear.
	defResp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: identifierThenPasskeyRegisterFlowDefinition(schemaURL),
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, defResp, "create flow definition: %s", helpers.MustMarshal(t, defResp))

	deployPrimary(t, project.ID)
	createResp, err := client.CreateFlow(t.Context(), &api.CreateFlowRequest{
		Purpose: api.CreateFlowRequestPurposeLogin,
	}, api.CreateFlowParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, createResp, helpers.MustMarshal(t, createResp))
	flowHeaders := createResp.(*api.FlowResponseHeaders)
	flowID := flowHeaders.Response.ID
	require.Equal(t, "identifier", flowHeaders.Response.Step.Name)
	zflow := mustExtractZflow(t, flowHeaders.SetCookie)

	// Only the victim's email: no password, no passkey, no SSO.
	idResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		Action: "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"email": jx.Raw(`"` + victimEmail + `"`),
		}),
	}, api.SubmitFlowStepParams{ProjectID: api.ProjectID(project.ID), FlowID: flowID})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, idResp, helpers.MustMarshal(t, idResp))
	idOK := idResp.(*api.FlowResponseHeaders)
	require.Equal(t, "enrol", idOK.Response.Step.Name)
	zflow = mustExtractZflow(t, idOK.SetCookie)

	rpOriginURL := passkeyOrigin(t, testServer.URL)
	issueResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		Action: "passkey_register",
	}, api.SubmitFlowStepParams{ProjectID: api.ProjectID(project.ID), FlowID: flowID, Origin: api.NewOptURI(*rpOriginURL)})
	require.NoError(t, err)

	if issueOK, issued := issueResp.(*api.FlowResponseHeaders); issued && issueOK.Response.Step.Challenge.Set {
		// The challenge was issued: finish the ceremony with an attacker's
		// authenticator to show what it would have led to.
		zflow = mustExtractZflow(t, issueOK.SetCookie)
		challenge := issueOK.Response.Step.Challenge.Value
		challengeID, _ := challenge.ChallengeID.Get()
		optionsJSON, err := json.Marshal(challenge.Options.Value)
		require.NoError(t, err)
		attestOpts, err := virtualwebauthn.ParseAttestationOptions(string(optionsJSON))
		require.NoError(t, err)
		rp := virtualwebauthn.RelyingParty{ID: rpOriginURL.Hostname(), Name: rpOriginURL.Hostname(), Origin: rpOriginURL.String()}
		attestation := virtualwebauthn.CreateAttestationResponse(rp, virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2), *attestOpts)
		var proof api.FlowSubmitRequestChallengeResponseProof
		require.NoError(t, json.Unmarshal([]byte(attestation), &proof))

		verifyResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
			Action: "passkey_register",
			ChallengeResponse: api.NewOptFlowSubmitRequestChallengeResponse(api.FlowSubmitRequestChallengeResponse{
				ChallengeID: api.NewOptString(challengeID),
				Method:      api.NewOptString("passkey_register"),
				Proof:       api.NewOptFlowSubmitRequestChallengeResponseProof(proof),
			}),
		}, api.SubmitFlowStepParams{ProjectID: api.ProjectID(project.ID), FlowID: flowID})
		require.NoError(t, err)
		enrolled, err := harness.EnsureUserPasskeyFixture(t).ListByUser(t.Context(), project.ID, victimID)
		require.NoError(t, err)
		handedOff := false
		if verifyOK, ok := verifyResp.(*api.FlowResponseHeaders); ok {
			_, handedOff = verifyOK.Response.HandoffToken.Get()
		}
		t.Fatalf("an identifier alone let a passkey enrol on the existing account: %d passkey(s) enrolled, sign-in handed off: %t",
			len(enrolled), handedOff)
	}

	// The refusal is a step error, a 400 that holds the step, so the user
	// can complete a check on the same step and ask again.
	bad, ok := issueResp.(*api.SubmitFlowStepBadRequestHeaders)
	require.True(t, ok, "the enrolment must be refused with a step error: %s", helpers.MustMarshal(t, issueResp))
	refused := badRequestStep(t, issueResp)
	require.Equal(t, "enrol", refused.Step.Name)
	require.Equal(t, flowengine.StepErrorUnmetAuthenticationRequirements, refused.Step.Error.Or(""))
	require.False(t, refused.Step.Challenge.Set, "no registration challenge may be issued")
	require.False(t, refused.HandoffToken.Set)
	read, err := client.GetFlowStep(helpers.WithFlowCookie(t.Context(), mustExtractZflow(t, bad.SetCookie)),
		api.GetFlowStepParams{ProjectID: api.ProjectID(project.ID), FlowID: flowID})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, read, helpers.MustMarshal(t, read))
	require.Equal(t, "enrol", read.(*api.FlowResponseHeaders).Response.Step.Name)

	passkeys, err := harness.EnsureUserPasskeyFixture(t).ListByUser(t.Context(), project.ID, victimID)
	require.NoError(t, err)
	require.Empty(t, passkeys, "no passkey may be enrolled on the existing account")
}

// identifierThenPasskeyRegisterFlowDefinition is a sign-in flow that offers
// passkey enrolment right after the identifier, before any credential.
func identifierThenPasskeyRegisterFlowDefinition(userSchema string) api.FlowDefinition {
	return api.FlowDefinition{
		Name:       "identifier-then-passkey-register",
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
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("enrol")},
				}),
			},
			{
				Name: "enrol",
				Actions: []api.StepAction{
					{Name: "passkey_register", Kind: api.StepActionKindPasskeyRegister, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"passkey_register": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
				}),
			},
			{Name: "done", Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow)},
		},
	}
}
