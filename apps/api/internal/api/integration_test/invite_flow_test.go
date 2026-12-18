//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/descope/virtualwebauthn"
	"github.com/go-faster/jx"
	"github.com/stretchr/testify/require"
	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// TestInviteActivationFlow redeems a user_activation invitation through the
// invite purpose: token → set password → session, and refuses a bad token.
func TestInviteActivationFlow(t *testing.T) {
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	claimProject(t, project.ID)

	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: project.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)

	schemaURL := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)

	const (
		userID    = "user_invite01"
		userEmail = "invite-activate@example.com"
		newPass   = "invite-activation-password-1"
	)

	emailAttr, err := domain.NewCreateAttribute("email", userEmail, domain.AttributeUniquenessProject)
	require.NoError(t, err)

	users := harness.EnsureUserFixture(t)
	require.NoError(t, users.Create(t.Context(), &domain.CreateUser{
		ProjectID:               project.ID,
		SchemaURL:               schemaURL,
		ID:                      userID,
		InitialMembershipTeamID: &team.ID,
		Attributes:              domain.CreateAttributes{*emailAttr},
	}))

	server := harness.EnsureTestServer(t)
	client, err := helpers.NewApiClient(server.URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	_, err = client.UpdateProject(t.Context(), &api.PatchProjectRequest{
		InvitationLoginURL: api.NewOptNilURI(url.URL{Scheme: "http", Host: "127.0.0.1:3000", Path: "/login"}),
	}, api.UpdateProjectParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)

	defResp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: inviteActivationFlowDefinition(schemaURL),
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, defResp, "create flow definition: %s", helpers.MustMarshal(t, defResp))

	deployPrimary(t, project.ID)

	invResp, err := client.CreateInvitation(t.Context(),
		api.NewCreateInvitationUserActivationRequestCreateInvitationRequest(api.CreateInvitationUserActivationRequest{
			Type: "user_activation",
			UserActivation: api.InvitationUserActivationPayload{
				UserID: api.UserID(userID),
			},
		}),
		api.CreateInvitationParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	created, ok := invResp.(*api.CreateInvitationResponse)
	require.True(t, ok, helpers.MustMarshal(t, invResp))
	activation, ok := created.GetCreateInvitationUserActivationResponse()
	require.True(t, ok)
	token := invitationTokenFromLink(t, activation.Link)
	invitationID := string(activation.ID)

	createResp, err := client.CreateFlow(t.Context(), &api.CreateFlowRequest{
		Purpose: api.CreateFlowRequestPurposeInvite,
	}, api.CreateFlowParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, createResp, helpers.MustMarshal(t, createResp))
	flowHeaders := createResp.(*api.FlowResponseHeaders)
	flowID := flowHeaders.Response.ID
	require.Equal(t, "invite", flowHeaders.Response.Step.Name)
	zflow := mustExtractZflow(t, flowHeaders.SetCookie)

	// Bad token stays on the redeem step.
	badResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		Action: "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"x-auth-methods#invitation": jx.Raw(`"not-a-real-token"`),
		}),
	}, api.SubmitFlowStepParams{ProjectID: api.ProjectID(project.ID), FlowID: flowID})
	require.NoError(t, err)
	require.IsType(t, &api.SubmitFlowStepBadRequestHeaders{}, badResp, helpers.MustMarshal(t, badResp))
	badStep := badRequestStep(t, badResp)
	require.Equal(t, "invite", badStep.Step.Name)
	errVal, errSet := badStep.Step.Error.Get()
	require.True(t, errSet)
	require.Equal(t, flowengine.StepErrorInvalidInvitation, errVal)
	zflow = mustExtractZflow(t, badResp.(*api.SubmitFlowStepBadRequestHeaders).SetCookie)

	// Valid token pins the user and advances to the password step.
	tokenResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		Action: "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"x-auth-methods#invitation": jx.Raw(`"` + token + `"`),
		}),
	}, api.SubmitFlowStepParams{ProjectID: api.ProjectID(project.ID), FlowID: flowID})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, tokenResp, helpers.MustMarshal(t, tokenResp))
	tokenOK := tokenResp.(*api.FlowResponseHeaders)
	require.Equal(t, "invite-password", tokenOK.Response.Step.Name)
	zflow = mustExtractZflow(t, tokenOK.SetCookie)

	// Invitation is still pending until the password is set.
	inv, err := harness.EnsureServiceDB(t).Statements().GetInvitationByID(t.Context(), project.ID, invitationID)
	require.NoError(t, err)
	require.Equal(t, domain.InvitationStatusPending, inv.Status)

	pwResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		Action: "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"x-auth-methods#password": jx.Raw(`"` + newPass + `"`),
		}),
	}, api.SubmitFlowStepParams{ProjectID: api.ProjectID(project.ID), FlowID: flowID})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, pwResp, helpers.MustMarshal(t, pwResp))
	pwOK := pwResp.(*api.FlowResponseHeaders)
	require.Equal(t, "done", pwOK.Response.Step.Name)
	require.True(t, pwOK.Response.Step.Complete.Set)

	handoffToken, hasToken := pwOK.Response.HandoffToken.Get()
	require.True(t, hasToken)
	require.NotEmpty(t, handoffToken)

	exchanged, err := client.ExchangeHandoff(t.Context(), &api.ExchangeRequest{HandoffToken: handoffToken},
		api.ExchangeHandoffParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.SessionWithTokenResponseHeaders{}, exchanged, "the exchange was refused: %s", helpers.MustMarshal(t, exchanged))

	pw, err := harness.EnsureUserFixture(t).GetPasswordByUserID(t.Context(), project.ID, userID)
	require.NoError(t, err)
	_, err = pw.Verify(t.Context(), newPass, harness.EnsureHasherFactory(t).Default())
	require.NoError(t, err)

	inv, err = harness.EnsureServiceDB(t).Statements().GetInvitationByID(t.Context(), project.ID, invitationID)
	require.NoError(t, err)
	require.Equal(t, domain.InvitationStatusAccepted, inv.Status)
}

// TestInviteActivationPasskeyFlow redeems a user_activation invitation by
// enrolling a passkey: token → passkey_register → accepted invitation + session.
func TestInviteActivationPasskeyFlow(t *testing.T) {
	testServer := harness.EnsureTestServer(t)

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	claimProject(t, project.ID)

	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: project.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)

	schemaURL := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)

	const (
		userID    = "user_invite_pk01"
		userEmail = "invite-passkey@example.com"
	)

	emailAttr, err := domain.NewCreateAttribute("email", userEmail, domain.AttributeUniquenessProject)
	require.NoError(t, err)

	users := harness.EnsureUserFixture(t)
	require.NoError(t, users.Create(t.Context(), &domain.CreateUser{
		ProjectID:               project.ID,
		SchemaURL:               schemaURL,
		ID:                      userID,
		InitialMembershipTeamID: &team.ID,
		Attributes:              domain.CreateAttributes{*emailAttr},
	}))

	rpOriginURL := passkeyOrigin(t, testServer.URL)
	rpIDStr := rpOriginURL.Hostname()
	rp := virtualwebauthn.RelyingParty{ID: rpIDStr, Name: rpIDStr, Origin: rpOriginURL.String()}
	auth := virtualwebauthn.NewAuthenticator()
	cred := virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)

	client, err := helpers.NewApiClient(testServer.URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	_, err = client.UpdateProject(t.Context(), &api.PatchProjectRequest{
		InvitationLoginURL: api.NewOptNilURI(url.URL{Scheme: "http", Host: "127.0.0.1:3000", Path: "/login"}),
	}, api.UpdateProjectParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)

	defResp, err := client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: inviteActivationPasskeyFlowDefinition(schemaURL),
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, defResp, "create flow definition: %s", helpers.MustMarshal(t, defResp))

	deployPrimary(t, project.ID)

	invResp, err := client.CreateInvitation(t.Context(),
		api.NewCreateInvitationUserActivationRequestCreateInvitationRequest(api.CreateInvitationUserActivationRequest{
			Type: "user_activation",
			UserActivation: api.InvitationUserActivationPayload{
				UserID: api.UserID(userID),
			},
		}),
		api.CreateInvitationParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	created, ok := invResp.(*api.CreateInvitationResponse)
	require.True(t, ok, helpers.MustMarshal(t, invResp))
	activation, ok := created.GetCreateInvitationUserActivationResponse()
	require.True(t, ok)
	token := invitationTokenFromLink(t, activation.Link)
	invitationID := string(activation.ID)

	createResp, err := client.CreateFlow(t.Context(), &api.CreateFlowRequest{
		Purpose: api.CreateFlowRequestPurposeInvite,
	}, api.CreateFlowParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, createResp, helpers.MustMarshal(t, createResp))
	flowHeaders := createResp.(*api.FlowResponseHeaders)
	flowID := flowHeaders.Response.ID
	require.Equal(t, "invite", flowHeaders.Response.Step.Name)
	zflow := mustExtractZflow(t, flowHeaders.SetCookie)

	tokenResp, err := client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), zflow), &api.FlowSubmitRequest{
		Action: "submit",
		Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
			"x-auth-methods#invitation": jx.Raw(`"` + token + `"`),
		}),
	}, api.SubmitFlowStepParams{ProjectID: api.ProjectID(project.ID), FlowID: flowID})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, tokenResp, helpers.MustMarshal(t, tokenResp))
	tokenOK := tokenResp.(*api.FlowResponseHeaders)
	require.Equal(t, "invite-passkey", tokenOK.Response.Step.Name)
	zflow = mustExtractZflow(t, tokenOK.SetCookie)

	inv, err := harness.EnsureServiceDB(t).Statements().GetInvitationByID(t.Context(), project.ID, invitationID)
	require.NoError(t, err)
	require.Equal(t, domain.InvitationStatusPending, inv.Status)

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
	attestOpts, err := virtualwebauthn.ParseAttestationOptions(string(creationOptionsJSON))
	require.NoError(t, err)
	attestationJSON := virtualwebauthn.CreateAttestationResponse(rp, auth, cred, *attestOpts)

	var attestProof api.FlowSubmitRequestChallengeResponseProof
	require.NoError(t, json.Unmarshal([]byte(attestationJSON), &attestProof))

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
		Origin:    api.NewOptURI(*rpOriginURL),
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, verifyResp, helpers.MustMarshal(t, verifyResp))
	verifyOK := verifyResp.(*api.FlowResponseHeaders)
	require.Equal(t, "done", verifyOK.Response.Step.Name)
	require.True(t, verifyOK.Response.Step.Complete.Set)

	handoffToken, hasToken := verifyOK.Response.HandoffToken.Get()
	require.True(t, hasToken)
	require.NotEmpty(t, handoffToken)

	exchanged, err := client.ExchangeHandoff(t.Context(), &api.ExchangeRequest{HandoffToken: handoffToken},
		api.ExchangeHandoffParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.SessionWithTokenResponseHeaders{}, exchanged, "the exchange was refused: %s", helpers.MustMarshal(t, exchanged))

	passkeys, err := harness.EnsureUserPasskeyFixture(t).ListByUser(t.Context(), project.ID, userID)
	require.NoError(t, err)
	require.Len(t, passkeys, 1)

	inv, err = harness.EnsureServiceDB(t).Statements().GetInvitationByID(t.Context(), project.ID, invitationID)
	require.NoError(t, err)
	require.Equal(t, domain.InvitationStatusAccepted, inv.Status)
}

func inviteActivationPasskeyFlowDefinition(userSchemaURL string) api.FlowDefinition {
	return api.FlowDefinition{
		Name:       "invite-activation-passkey",
		UserSchema: userSchemaURL,
		Purposes:   api.FlowDefinitionPurposes{"login": "identifier", "invite": "invite"},
		Steps: []api.FlowDefinitionStep{
			{
				Name:   "identifier",
				Fields: []string{"email"},
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
				}),
			},
			{
				Name:   "invite",
				Fields: []string{"x-auth-methods#invitation"},
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("invite-passkey")},
				}),
			},
			{
				Name:   "invite-passkey",
				Fields: []string{},
				Actions: []api.StepAction{
					{Name: "passkey_register", Kind: api.StepActionKindPasskeyRegister, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"passkey_register": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
				}),
			},
			{
				Name:     "done",
				Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow),
			},
		},
	}
}

func inviteActivationFlowDefinition(userSchemaURL string) api.FlowDefinition {
	resetCredential := api.FlowDefinitionStepOnSuccessResetCredential
	return api.FlowDefinition{
		Name:       "invite-activation",
		UserSchema: userSchemaURL,
		// Login is present so the user schema's required email appears in a
		// step; the test exercises only purpose=invite.
		Purposes: api.FlowDefinitionPurposes{"login": "identifier", "invite": "invite"},
		Steps: []api.FlowDefinitionStep{
			{
				Name:   "identifier",
				Fields: []string{"email"},
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
				}),
			},
			{
				Name:   "invite",
				Fields: []string{"x-auth-methods#invitation"},
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("invite-password")},
				}),
			},
			{
				Name:      "invite-password",
				Fields:    []string{"x-auth-methods#password"},
				OnSuccess: api.NewOptFlowDefinitionStepOnSuccess(resetCredential),
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString("done")},
				}),
			},
			{
				Name:     "done",
				Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow),
			},
		},
	}
}

func invitationTokenFromLink(t *testing.T, link string) string {
	t.Helper()
	u, err := url.Parse(link)
	require.NoError(t, err)
	require.Equal(t, "invite", u.Query().Get("purpose"))
	frag := u.Fragment
	require.True(t, strings.HasPrefix(frag, "token="), "link fragment %q", frag)
	token := strings.TrimPrefix(frag, "token=")
	require.NotEmpty(t, token)
	return token
}
