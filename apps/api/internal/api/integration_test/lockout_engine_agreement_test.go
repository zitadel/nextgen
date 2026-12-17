//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/descope/virtualwebauthn"
	"github.com/go-faster/jx"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/lockout"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

const (
	agreementObjectType = "agreement-user"
	agreementPassword   = "very-good-password-1"
)

var agreementIdentifyRegister = []domain.FlowStepAction{
	{Name: "passkey", Kind: domain.FlowActionKindPasskey},
	{Name: "passkey_register", Kind: domain.FlowActionKindPasskeyRegister},
}

// agreementContent loads the content a release pins the way the deploy's
// lockout check does.
func agreementContent(t *testing.T, ctx context.Context, projectID string, release *domain.Release) domain.ReleaseContent {
	t.Helper()
	stmts := harness.EnsureServiceDB(t).Statements()
	var content domain.ReleaseContent
	for _, pointer := range release.Pointers {
		switch pointer.Kind {
		case domain.ReleasePointerKindSchema:
			schema, err := stmts.GetJSONSchemaByID(ctx, projectID, pointer.RevisionID)
			require.NoError(t, err)
			content.Schemas = append(content.Schemas, schema)
		case domain.ReleasePointerKindFlowDefinition:
			definition, err := stmts.GetFlowDefinitionByID(ctx, projectID, pointer.RevisionID)
			require.NoError(t, err)
			content.FlowDefinitions = append(content.FlowDefinitions, definition)
		case domain.ReleasePointerKindPolicy:
			policy, err := stmts.GetPolicyRevision(ctx, projectID, pointer.RevisionID)
			require.NoError(t, err)
			content.Policies = append(content.Policies, policy)
		}
	}
	return content
}

// agreementDriver signs one user in through the flow API, always making a move
// the user can make.
type agreementDriver struct {
	t          *testing.T
	client     *helpers.ApiClient
	projectID  string
	email      string
	password   bool
	passkey    bool
	authn      virtualwebauthn.Authenticator
	credential virtualwebauthn.Credential
	// registerFirst makes the user try passkey_register before an identifier.
	registerFirst bool
	flowID        string
	cookie        string
	trail         []string

	// userID is the user signing in; a handoff to anyone else is no sign-in.
	userID    string
	attemptID string
	// sso is whether the user has provider identities. Whatever connection a
	// step offers, the user presents their own subject there, and the engine
	// decides whether that is them.
	sso         bool
	ssoSubject  string
	connections map[string]string
	triedSSO    map[string]bool
	// ssoPick is which of the offered connections the user goes to first: a
	// person with an account at one provider does not try the others.
	ssoPick int
}

// nextSSO is the connection the user goes to on the step, unless they have
// tried it there already.
func (d *agreementDriver) nextSSO(step api.FlowStep) string {
	if !d.sso {
		return ""
	}
	if d.ssoPick >= len(step.SSOProviders) {
		return ""
	}
	provider := step.SSOProviders[d.ssoPick].ID
	if d.triedSSO[step.Name+"/"+provider] {
		return ""
	}
	return provider
}

// provider signs in through a connection the step offers: the provider's
// result is parked on the attempt as the callback would, and the flow is
// rendered again to resolve it.
func (d *agreementDriver) provider(step api.FlowStep, slug string) *api.FlowResponseHeaders {
	d.t.Helper()
	d.triedSSO[step.Name+"/"+slug] = true
	parkSSOResultOn(d.t, d.projectID, d.attemptID, slug, d.connections[slug], d.ssoSubject,
		map[string]any{"email": "provider-" + d.userID + "@other.example.com"}, nil)
	resp, err := d.client.GetFlowStep(helpers.WithFlowCookie(d.t.Context(), d.cookie), api.GetFlowStepParams{ProjectID: api.ProjectID(d.projectID), FlowID: d.flowID})
	require.NoError(d.t, err)
	ok, is := resp.(*api.FlowResponseHeaders)
	if !is {
		d.trail = append(d.trail, "sso "+slug+" refused: "+helpers.MustMarshal(d.t, resp))
		return nil
	}
	if len(ok.SetCookie) > 0 {
		d.cookie = mustExtractZflow(d.t, ok.SetCookie)
	}
	d.trail = append(d.trail, "sso "+slug+" -> "+ok.Response.Step.Name)
	return ok
}

// handedOffToUser is whether the attempt that reached a handoff belongs to
// the user: a provider identity nobody linked can create someone else.
func (d *agreementDriver) handedOffToUser() bool {
	d.t.Helper()
	attempt, err := harness.EnsureServiceDB(d.t).Statements().GetAuthAttemptByID(d.t.Context(), d.projectID, d.attemptID)
	require.NoError(d.t, err)
	factor, ok := domain.CheckAs[*domain.AuthFactorUser](attempt, domain.AuthCheckTypeUser)
	if !ok || factor.UserID != d.userID {
		d.trail = append(d.trail, "handed off to another user")
		return false
	}
	return true
}

func (d *agreementDriver) submit(request *api.FlowSubmitRequest, withOrigin bool) api.SubmitFlowStepRes {
	d.t.Helper()
	params := api.SubmitFlowStepParams{ProjectID: api.ProjectID(d.projectID), FlowID: d.flowID}
	if withOrigin {
		params.Origin = api.NewOptURI(*passkeyOrigin(d.t, harness.EnsureTestServer(d.t).URL))
	}
	resp, err := d.client.SubmitFlowStep(helpers.WithFlowCookie(d.t.Context(), d.cookie), request, params)
	require.NoError(d.t, err)
	return resp
}

// advance applies a response: it keeps the cookie and answers the flow
// response, or nil when the engine refused.
func (d *agreementDriver) advance(resp api.SubmitFlowStepRes, move string) *api.FlowResponseHeaders {
	d.t.Helper()
	ok, is := resp.(*api.FlowResponseHeaders)
	if !is {
		d.trail = append(d.trail, move+" refused: "+helpers.MustMarshal(d.t, resp))
		return nil
	}
	d.cookie = mustExtractZflow(d.t, ok.SetCookie)
	d.trail = append(d.trail, move+" -> "+ok.Response.Step.Name)
	return ok
}

// ceremony runs the issue and verify halves of a passkey action. It answers
// the flow response after verifying, or nil when the engine refused.
func (d *agreementDriver) ceremony(action string, register bool) *api.FlowResponseHeaders {
	d.t.Helper()
	issued := d.advance(d.submit(&api.FlowSubmitRequest{Action: action}, true), action+" (issue)")
	if issued == nil || !issued.Response.Step.Challenge.Set {
		return nil
	}
	challenge := issued.Response.Step.Challenge.Value
	challengeID, _ := challenge.ChallengeID.Get()
	options, err := json.Marshal(challenge.Options.Value)
	require.NoError(d.t, err)
	origin := passkeyOrigin(d.t, harness.EnsureTestServer(d.t).URL)
	rp := virtualwebauthn.RelyingParty{ID: origin.Hostname(), Name: origin.Hostname(), Origin: origin.String()}
	method := "passkey"
	var proofJSON string
	if register {
		method = "passkey_register"
		parsed, err := virtualwebauthn.ParseAttestationOptions(string(options))
		require.NoError(d.t, err)
		proofJSON = virtualwebauthn.CreateAttestationResponse(rp, virtualwebauthn.NewAuthenticator(), virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2), *parsed)
	} else {
		parsed, err := virtualwebauthn.ParseAssertionOptions(string(options))
		require.NoError(d.t, err)
		proofJSON = virtualwebauthn.CreateAssertionResponse(rp, d.authn, d.credential, *parsed)
	}
	var proof api.FlowSubmitRequestChallengeResponseProof
	require.NoError(d.t, json.Unmarshal([]byte(proofJSON), &proof))
	return d.advance(d.submit(&api.FlowSubmitRequest{
		Action: action,
		ChallengeResponse: api.NewOptFlowSubmitRequestChallengeResponse(api.FlowSubmitRequestChallengeResponse{
			ChallengeID: api.NewOptString(challengeID),
			Method:      api.NewOptString(method),
			Proof:       api.NewOptFlowSubmitRequestChallengeResponseProof(proof),
		}),
	}, false), action+" (verify)")
}

// signIn is whether the user reaches a handoff token, trying each order of
// moves, and each provider they may go to first, on a fresh flow.
func (d *agreementDriver) signIn() bool {
	d.t.Helper()
	picks := 1
	if d.sso {
		picks = 2
	}
	for pick := range picks {
		d.ssoPick = pick
		for _, registerFirst := range []bool{false, true} {
			d.registerFirst = registerFirst
			if d.attempt() {
				return true
			}
		}
	}
	return false
}

// attempt is one flow, ending at a handoff token or stuck.
func (d *agreementDriver) attempt() bool {
	d.t.Helper()
	created, err := d.client.CreateFlow(d.t.Context(), &api.CreateFlowRequest{
		Purpose: api.CreateFlowRequestPurposeLogin,
	}, api.CreateFlowParams{ProjectID: api.ProjectID(d.projectID)})
	require.NoError(d.t, err)
	start, ok := created.(*api.FlowResponseHeaders)
	require.True(d.t, ok, helpers.MustMarshal(d.t, created))
	d.flowID = start.Response.ID
	d.cookie = mustExtractZflow(d.t, start.SetCookie)
	d.attemptID = openFlowState(d.t, d.projectID, d.cookie).AuthAttemptID
	d.triedSSO = map[string]bool{}
	current := start
	for range 8 {
		if token, ok := current.Response.HandoffToken.Get(); ok && token != "" {
			return d.handedOffToUser()
		}
		if current.Response.Step.Complete.Set {
			d.trail = append(d.trail, "finished at "+current.Response.Step.Name+" without a handoff token")
			return false
		}
		step := current.Response.Step
		var next *api.FlowResponseHeaders
		kinds := map[api.FlowStepActionKind]string{}
		for _, action := range step.Actions {
			kinds[action.Kind] = action.Name
		}
		hasField := func(name string) bool {
			return slices.ContainsFunc(step.Fields, func(field api.Field) bool { return field.Name == name })
		}
		passkeyAction, hasPasskey := kinds[api.FlowStepActionKindPasskey]
		submitAction, hasSubmit := kinds[api.FlowStepActionKindSubmit]
		registerAction, hasRegister := kinds[api.FlowStepActionKindPasskeyRegister]
		provider := d.nextSSO(step)
		switch {
		case provider != "":
			next = d.provider(step, provider)
		case hasRegister && d.registerFirst:
			next = d.ceremony(registerAction, true)
		case hasPasskey && d.passkey:
			next = d.ceremony(passkeyAction, false)
		case hasSubmit && hasField("x-auth-methods#password") && d.password:
			next = d.advance(d.submit(&api.FlowSubmitRequest{
				Action: submitAction,
				Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
					"x-auth-methods#password": jx.Raw(fmt.Sprintf("%q", agreementPassword)),
				}),
			}, false), "submit password")
		case hasSubmit && !hasField("x-auth-methods#password") && hasField("email"):
			next = d.advance(d.submit(&api.FlowSubmitRequest{
				Action: submitAction,
				Fields: api.NewOptFlowSubmitRequestFields(api.FlowSubmitRequestFields{
					"email": jx.Raw(fmt.Sprintf("%q", d.email)),
				}),
			}, false), "submit identifier")
		case hasRegister:
			next = d.ceremony(registerAction, true)
		default:
			d.trail = append(d.trail, "no move the user can make at "+step.Name)
			return false
		}
		if next == nil {
			return false
		}
		current = next
	}
	d.trail = append(d.trail, "did not finish in 8 moves")
	return false
}

// TestLockoutRulesAgreeWithEngine runs each scenario twice: the lockout rules
// predict whether one user can still sign in, then the flow engine is driven
// as that user. Both must say the same, so the rules cannot drift from the
// engine unnoticed.
func TestLockoutRulesAgreeWithEngine(t *testing.T) {
	t.Parallel()

	both := lockoutConfig{objectType: agreementObjectType, authMethods: lockoutBoth, identifyActions: identifyPasskey}
	tests := []struct {
		name string
		// config is the configuration the user meets; the user is created
		// under a permissive one first.
		config            lockoutConfig
		password, passkey bool
		// userNotVerified makes the user's authenticator skip user
		// verification when it asserts.
		userNotVerified bool
		// sso are the connections the user is linked to.
		sso []string
	}{
		{
			name:     "password-only user on a password flow signs in",
			config:   lockoutConfig{objectType: agreementObjectType, authMethods: lockoutBoth},
			password: true,
		},
		{
			name:    "passkey-only user on a flow with a passkey option signs in",
			config:  both,
			passkey: true,
		},
		{
			name:     "password-only user facing a passkey step that cannot register one under MFA is locked out",
			config:   lockoutConfig{objectType: agreementObjectType, authMethods: lockoutBoth, mfa: true, passkeyActions: passkeyOnly},
			password: true,
		},
		{
			name:     "the same step offering passkey_register lets a password-only user in",
			config:   lockoutConfig{objectType: agreementObjectType, authMethods: lockoutBoth, mfa: true, passkeyActions: passkeyOrRegister},
			password: true,
		},
		{
			name:    "passkeys disabled on the schema lock out a passkey-only user",
			config:  lockoutConfig{objectType: agreementObjectType, authMethods: lockoutPassword},
			passkey: true,
		},
		{
			name:    "a passkey-only user on a flow with no passkey option is locked out",
			config:  lockoutConfig{objectType: agreementObjectType, authMethods: lockoutBoth},
			passkey: true,
		},
		{
			name:     "a user with both signs in through the passkey step under MFA",
			config:   lockoutConfig{objectType: agreementObjectType, authMethods: lockoutBoth, mfa: true, passkeyActions: passkeyOnly},
			password: true,
			passkey:  true,
		},
		{
			name:    "a passkey-only user signs in under MFA through the passkey option",
			config:  lockoutConfig{objectType: agreementObjectType, authMethods: lockoutBoth, mfa: true, identifyActions: identifyPasskey},
			passkey: true,
		},
		{
			name:     "a password-only user passes a flow that also offers a passkey option",
			config:   both,
			password: true,
		},
		{
			name:     "a password-only user under MFA is locked out when passkey_register follows only the identifier",
			config:   lockoutConfig{objectType: agreementObjectType, authMethods: lockoutBoth, mfa: true, identifyActions: agreementIdentifyRegister},
			password: true,
		},
		{
			name:            "a passkey-only user whose authenticator does not verify the user is refused under MFA",
			config:          lockoutConfig{objectType: agreementObjectType, authMethods: lockoutBoth, mfa: true, identifyActions: identifyPasskey},
			passkey:         true,
			userNotVerified: true,
		},
		{
			name:            "a password and a passkey meet MFA although the authenticator does not verify the user",
			config:          lockoutConfig{objectType: agreementObjectType, authMethods: lockoutBoth, mfa: true, passkeyActions: passkeyOnly},
			password:        true,
			passkey:         true,
			userNotVerified: true,
		},
		{
			name:    "a passkey on a schema without a password verifies the user and meets MFA",
			config:  lockoutConfig{objectType: agreementObjectType, authMethods: lockoutPasskeyOnly, mfa: true, identifyActions: identifyPasskey, noPassword: true},
			passkey: true,
		},
		{
			name:   "a user on a step offering their provider signs in",
			config: lockoutConfig{objectType: agreementObjectType, authMethods: lockoutBothSSO, ssoProviders: []string{"google"}},
			sso:    []string{"google"},
		},
		{
			name:   "the same user on a step offering only another provider is locked out",
			config: lockoutConfig{objectType: agreementObjectType, authMethods: lockoutBothSSO, ssoProviders: []string{"okta"}},
			sso:    []string{"google"},
		},
		{
			name:   "a user linked to both providers signs in on a step offering one of them",
			config: lockoutConfig{objectType: agreementObjectType, authMethods: lockoutBothSSO, ssoProviders: []string{"okta"}},
			sso:    []string{"google", "okta"},
		},
		{
			name:   "a user linked to one provider signs in on a step offering both",
			config: lockoutConfig{objectType: agreementObjectType, authMethods: lockoutBothSSO, ssoProviders: []string{"google", "okta"}},
			sso:    []string{"okta"},
		},
		{
			name:   "under MFA a user with only a provider identity is refused",
			config: lockoutConfig{objectType: agreementObjectType, authMethods: lockoutBothSSO, mfa: true, ssoProviders: []string{"google"}, passkeyActions: passkeyOnly, ssoToDone: true},
			sso:    []string{"google"},
		},
		{
			name:    "a provider sign-in then a passkey that verifies the user meets MFA",
			config:  lockoutConfig{objectType: agreementObjectType, authMethods: lockoutBothSSO, mfa: true, ssoProviders: []string{"google"}, passkeyActions: passkeyOnly},
			passkey: true,
			sso:     []string{"google"},
		},
		{
			name:            "a provider sign-in then a passkey that does not verify the user is refused under MFA",
			config:          lockoutConfig{objectType: agreementObjectType, authMethods: lockoutBothSSO, mfa: true, ssoProviders: []string{"google"}, passkeyActions: passkeyOnly},
			passkey:         true,
			userNotVerified: true,
			sso:             []string{"google"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			project, team := uvProject(t)
			client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
			require.NoError(t, err)
			harness.SetProjectSecretOnApiClient(t, client, project)

			connections := map[string]string{}
			links := map[string]string{}
			if len(tt.sso) > 0 || len(tt.config.ssoProviders) > 0 {
				// A deployment refuses a connection whose variables have no value.
				require.NoError(t, harness.EnsureVariableService(t).SetVariables(t.Context(),
					domain.VariableOwner{ProjectID: project.ID},
					nil,
					[]service.VariableToSet{{Name: "GOOGLE_CLIENT_SECRET", Value: "client-secret", IsSecret: true}}))
				fixture := idpFixture{project: project, client: client}
				for _, slug := range []string{"google", "okta"} {
					created := fixture.create(t, helpers.OIDCConnection(slug))
					connections[slug] = created.RevisionID
					links[slug] = created.ID
				}
			}

			// The user is created under a configuration that lets them in.
			permissive := lockoutConfig{objectType: agreementObjectType, authMethods: lockoutBoth}
			firstID, schemaURL := lockoutRelease(t, project.ID, permissive)
			assertLockoutAccepted(t, lockoutDeploy(t, client, project.ID, firstID))
			const userID = "user_agree01"
			createAttemptUser(t, project, team, schemaURL, userID, map[string]string{"email": userID + "@example.com"})
			driver := &agreementDriver{
				t: t, client: client, projectID: project.ID, email: userID + "@example.com", userID: userID,
				password: tt.password, passkey: tt.passkey,
				sso: len(tt.sso) > 0, ssoSubject: "subject-" + userID, connections: connections,
			}
			var held []string
			if tt.password {
				setAttemptPassword(t, project, userID, agreementPassword)
				held = append(held, lockout.CredentialPassword)
			}
			if tt.passkey {
				driver.authn, driver.credential = harness.RegisterPasskeyCredential(t, project.ID, userID, "laptop")
				driver.authn.Options.UserNotVerified = tt.userNotVerified
				held = append(held, lockout.CredentialPasskey)
			}
			for _, slug := range tt.sso {
				require.NoError(t, harness.EnsureServiceDB(t).Statements().CreateIDPIdentityLink(t.Context(), &domain.IDPIdentityLink{
					ProjectID: project.ID, ConnectionID: links[slug], Subject: driver.ssoSubject, UserID: userID,
				}))
				held = append(held, lockout.SSOCredential(slug))
			}

			// Prediction: the rules over the release the user then meets.
			built, err := harness.EnsureReleaseService(t).Build(t.Context(), tt.config.build(project.ID))
			require.NoError(t, err)
			input, err := lockout.FromRelease(agreementContent(t, t.Context(), project.ID, built.Release))
			require.NoError(t, err)
			input.UserKinds = []lockout.UserKind{{Schema: agreementObjectType, Has: held, Count: 1}}
			findings, err := lockout.Check(t.Context(), input)
			require.NoError(t, err)
			// A conditional finding is a user who signs in only if their
			// passkey verifies them: the authenticator decides.
			predicted := true
			for _, finding := range findings {
				if finding.Conditional == lockout.ConditionalPasskeyUserVerification && !tt.userNotVerified {
					continue
				}
				predicted = false
			}

			// Reality: deploy it with the check bypassed and sign in.
			_, err = harness.EnsureDeploymentService(t).Deploy(service.WithLockoutAccepted(t.Context()), service.DeployInput{
				ProjectID: project.ID,
				ReleaseID: built.Release.ID,
				To:        domain.DeployToPrimary(),
				Reason:    domain.DeploymentReasonDeploy,
			})
			require.NoError(t, err)
			actual := driver.signIn()

			require.Equal(t, predicted, actual,
				"row %q: the rules say the user signs in = %t (findings %v), the engine says %t; moves: %v",
				tt.name, predicted, findings, actual, driver.trail)
		})
	}
}
