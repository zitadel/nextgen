//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/descope/virtualwebauthn"
	"github.com/go-faster/jx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/events"
	api "go.zitadel.com/zitadel/v5/api"
)

// A user who has a passkey adds another only after a passkey check with user
// verification in the same flow; a user without one adds it after the
// password (#3479, ADR 097 §4.3, rule 1). The results are the same with no
// policy deployed and with mfa_enforced.
func TestPasskeyEnrollmentCheck(t *testing.T) {
	const (
		password    = "password"
		passkey     = "passkey"
		passkeyNoUV = "passkey without user verification"
	)
	for _, mfa := range []bool{false, true} {
		for name, tc := range map[string]struct {
			withPasskey bool
			// checks are completed in the flow, in order, before the enrollment.
			checks  []string
			allowed bool
		}{
			"1 a user with a passkey is refused after the password":                                         {withPasskey: true, checks: []string{password}},
			"2 a user with a passkey is refused after a passkey without user verification":                  {withPasskey: true, checks: []string{passkeyNoUV}},
			"3 a user with a passkey enrolls after a passkey with user verification":                        {withPasskey: true, checks: []string{passkey}, allowed: true},
			"4 a user without a passkey enrolls after the password":                                         {checks: []string{password}, allowed: true},
			"5 a user with a passkey is refused after the password and a passkey without user verification": {withPasskey: true, checks: []string{password, passkeyNoUV}},
		} {
			if mfa {
				name = "mfa_enforced " + name
			}
			t.Run(name, func(t *testing.T) {
				f := newReuseFixture(t, tc.withPasskey)
				if mfa {
					publishMFAEnforced(t, f.project)
				}
				def, err := f.client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
					FlowDefinition: enrollmentCheckFlowDefinition(defaultSchemaURL()),
				}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(f.project.ID)})
				require.NoError(t, err)
				require.IsType(t, &api.FlowDefinitionResponse{}, def, helpers.MustMarshal(t, def))
				deployPrimary(t, f.project.ID)
				before, err := harness.EnsureUserPasskeyFixture(t).ListByUser(t.Context(), f.project.ID, f.userID)
				require.NoError(t, err)

				flow := f.startEnrollmentCheckFlow(t)
				var enroll *api.FlowResponse
				for i, check := range tc.checks {
					if i > 0 {
						back := flow.submit(t, &api.FlowSubmitRequest{Action: "verify"})
						require.Equal(t, "verify", back.Step.Name, helpers.MustMarshal(t, back))
					}
					switch check {
					case password:
						enroll = flow.submit(t, &api.FlowSubmitRequest{Action: "submit", Fields: api.NewOptFlowSubmitRequestFields(
							api.FlowSubmitRequestFields{"x-auth-methods#password": jx.Raw(`"` + reusePassword + `"`)})})
					default:
						f.authenticator.Options.UserNotVerified = check == passkeyNoUV
						enroll = flow.assertPasskey(t, f)
						f.authenticator.Options.UserNotVerified = false
					}
					require.Equal(t, "enroll", enroll.Step.Name, helpers.MustMarshal(t, enroll))
					require.False(t, enroll.Step.Error.Set, helpers.MustMarshal(t, enroll))
				}

				if !tc.allowed {
					refused := flow.submit(t, &api.FlowSubmitRequest{Action: "passkey_register"})
					assert.Equal(t, "enroll", refused.Step.Name)
					assert.Equal(t, flowengine.StepErrorUnmetAuthenticationRequirements, refused.Step.Error.Or(""))
					assert.False(t, refused.Step.Challenge.Set, "no registration challenge is issued")
					assert.False(t, refused.HandoffToken.Set)
					shown, err := f.client.GetFlowStep(helpers.WithFlowCookie(t.Context(), flow.zflow),
						api.GetFlowStepParams{ProjectID: api.ProjectID(f.project.ID), FlowID: flow.id})
					require.NoError(t, err)
					require.IsType(t, &api.FlowResponseHeaders{}, shown, helpers.MustMarshal(t, shown))
					assert.Equal(t, "enroll", shown.(*api.FlowResponseHeaders).Response.Step.Name)
					stored, err := harness.EnsureUserPasskeyFixture(t).ListByUser(t.Context(), f.project.ID, f.userID)
					require.NoError(t, err)
					assert.Len(t, stored, len(before), "a refused enrollment stores no passkey")

					refusals := enrollmentRefusals(t, f.project.ID)
					require.Len(t, refusals, 1)
					require.NotNil(t, refusals[0].UserID)
					assert.Equal(t, f.userID, *refusals[0].UserID)
					require.NotNil(t, refusals[0].EntityID)
					assert.Equal(t, f.userID, *refusals[0].EntityID)
					var payload domain.AuthFactorPasskeyEnrollmentRefusedPayload
					require.NoError(t, json.Unmarshal(refusals[0].Payload, &payload))
					assert.Equal(t, domain.PasskeyEnrollmentRefusedNoUserVerifiedPasskey, payload.Reason)

					// The user completes the passkey check in the same flow
					// and enrolls.
					back := flow.submit(t, &api.FlowSubmitRequest{Action: "verify"})
					require.Equal(t, "verify", back.Step.Name, helpers.MustMarshal(t, back))
					enroll = flow.assertPasskey(t, f)
					require.Equal(t, "enroll", enroll.Step.Name, helpers.MustMarshal(t, enroll))
				}

				if mfa {
					// The default schema enables password: the registration
					// prefers user verification.
					issued := flow.submit(t, &api.FlowSubmitRequest{Action: "passkey_register"})
					assert.Equal(t, "preferred", registrationUserVerification(t, issued))
				}
				done := flow.registerPasskey(t, f, nil)
				require.Equal(t, "done", done.Step.Name, helpers.MustMarshal(t, done))
				assert.True(t, done.HandoffToken.Set, "the flow hands off")
				stored, err := harness.EnsureUserPasskeyFixture(t).ListByUser(t.Context(), f.project.ID, f.userID)
				require.NoError(t, err)
				assert.Len(t, stored, len(before)+1, "the new passkey is stored")
			})
		}
	}
}

// Under mfa_enforced a registration for a user of a schema without password
// requires user verification.
func TestPasskeyEnrollmentCheck_RequiredUserVerification(t *testing.T) {
	project, team := uvProject(t)
	show := domain.FlowStepCompleteShow
	schemaURL := uvDeploy(t, project.ID, uvPasskeyOnly, true, []service.BuildFlowDefinition{{Request: service.FlowDefinitionRequest{
		ProjectID:     project.ID,
		Name:          "uv-enroll",
		SchemaVersion: "1.0.0",
		UserSchema:    uvObjectType,
		Purposes:      map[string]string{"login": "identify"},
		Steps: []domain.FlowDefinitionStep{
			{
				Name:        "identify",
				Fields:      []domain.Field{"email"},
				Actions:     []domain.FlowStepAction{{Name: "submit", Kind: domain.FlowActionKindSubmit, Primary: true}},
				Transitions: map[string]domain.FlowStepTransition{"submit": {Target: "verify"}},
			},
			{
				Name:        "verify",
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
	}}})

	// attemptClient would deploy the project's defaults over this release.
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)
	f := &reuseFixture{
		project: project,
		client:  client,
		userID:  "user_" + helpers.RandString(10),
		origin:  passkeyOrigin(t, harness.EnsureTestServer(t).URL),
	}
	f.rp = virtualwebauthn.RelyingParty{ID: f.origin.Hostname(), Name: f.origin.Hostname(), Origin: f.origin.String()}
	createAttemptUser(t, project, team, schemaURL, f.userID, map[string]string{"email": reuseEmail})
	authenticator := virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserHandle: []byte(f.userID)})
	f.credential = virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
	authenticator.AddCredential(f.credential)
	f.authenticator = &authenticator
	require.NoError(t, harness.EnsureUserPasskeyFixture(t).Create(t.Context(), &domain.CreateUserPasskey{
		ProjectID:    project.ID,
		UserID:       f.userID,
		CredentialID: base64.RawURLEncoding.EncodeToString(f.credential.ID),
		PublicKey:    f.credential.Key.AttestationData(),
		AAGUID:       authenticator.Aaguid[:],
		Transports:   []string{},
		UserVerified: true,
	}))

	flow := f.startEnrollmentCheckFlow(t)
	enroll := flow.assertPasskey(t, f)
	require.Equal(t, "enroll", enroll.Step.Name, helpers.MustMarshal(t, enroll))
	issued := flow.submit(t, &api.FlowSubmitRequest{Action: "passkey_register"})
	assert.Equal(t, "required", registrationUserVerification(t, issued))
}

// startEnrollmentCheckFlow starts the project's login flow and identifies the
// fixture's user on its first step.
func (f *reuseFixture) startEnrollmentCheckFlow(t *testing.T) *sessionFlow {
	t.Helper()
	created, err := f.client.CreateFlow(t.Context(), &api.CreateFlowRequest{
		Purpose: api.CreateFlowRequestPurposeLogin,
	}, api.CreateFlowParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, created, helpers.MustMarshal(t, created))
	headers := created.(*api.FlowResponseHeaders)
	require.Equal(t, "identify", headers.Response.Step.Name)
	flow := &sessionFlow{
		client:  f.client,
		project: api.ProjectID(f.project.ID),
		origin:  f.origin,
		id:      headers.Response.ID,
		zflow:   mustExtractZflow(t, headers.SetCookie),
	}
	verify := flow.submit(t, &api.FlowSubmitRequest{Action: "submit", Fields: api.NewOptFlowSubmitRequestFields(
		api.FlowSubmitRequestFields{"email": jx.Raw(`"` + reuseEmail + `"`)})})
	require.Equal(t, "verify", verify.Step.Name, helpers.MustMarshal(t, verify))
	return flow
}

// enrollmentRefusals returns the project's
// auth.factor.passkey.enrollment_refused events.
func enrollmentRefusals(t *testing.T, projectID string) []*domain.Event {
	t.Helper()
	listed, err := harness.EnsureServiceDB(t).Statements().ListEvents(t.Context(), events.ListOptions(projectID, 100))
	require.NoError(t, err)
	var refusals []*domain.Event
	for _, ev := range listed.Items {
		if ev.EventType == domain.EventTypeAuthFactorPasskeyEnrollmentRefused {
			refusals = append(refusals, ev)
		}
	}
	return refusals
}

// registrationUserVerification reads the user verification of the
// registration challenge a step issued.
func registrationUserVerification(t *testing.T, issued *api.FlowResponse) string {
	t.Helper()
	challenge, ok := issued.Step.Challenge.Get()
	require.True(t, ok, "the registration issues a challenge: %s", helpers.MustMarshal(t, issued))
	var options struct {
		AuthenticatorSelection struct {
			UserVerification string `json:"userVerification"`
		} `json:"authenticatorSelection"`
	}
	require.NoError(t, json.Unmarshal([]byte(helpers.MustMarshal(t, challenge.Options.Value)), &options))
	return options.AuthenticatorSelection.UserVerification
}

// enrollmentCheckFlowDefinition identifies the user, then takes the password
// or a passkey on its verify step and goes to an enrollment step that offers
// passkey_register. No shipped flow offers passkey_register after a passkey
// check, and the enrollment step goes back to verify so a refused user can
// complete another check in the same flow.
func enrollmentCheckFlowDefinition(userSchema string) api.FlowDefinition {
	target := func(step string) api.FlowDefinitionStepTransitionsItem {
		return api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString(step)}
	}
	return api.FlowDefinition{
		Name:       "enrollment-check",
		UserSchema: userSchema,
		Purposes:   api.FlowDefinitionPurposes{"login": "identify"},
		Steps: []api.FlowDefinitionStep{
			{
				Name:   "identify",
				Fields: []string{"email"},
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit": target("verify"),
				}),
			},
			{
				Name:   "verify",
				Fields: []string{"x-auth-methods#password"},
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
					{Name: "passkey", Kind: api.StepActionKindPasskey},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit":  target("enroll"),
					"passkey": target("enroll"),
				}),
			},
			{
				Name: "enroll",
				Actions: []api.StepAction{
					{Name: "passkey_register", Kind: api.StepActionKindPasskeyRegister, Primary: api.NewOptBool(true)},
					{Name: "verify", Kind: api.StepActionKindNavigate},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"passkey_register": target("done"),
					"verify":           target("verify"),
				}),
			},
			{Name: "done", Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow)},
		},
	}
}
