//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"testing"

	"github.com/descope/virtualwebauthn"
	"github.com/go-faster/jx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	api "go.zitadel.com/zitadel/v5/api"
)

// A session signed in before mfa_enforced was deployed is reused: its checks
// count toward the policy, the missing ones are completed in the same
// session, and an enrollment takes a check completed afresh in the flow
// (#3483, ADR 097 §4.1 and §4.3).

const (
	reuseEmail    = "reuse@example.com"
	reusePassword = "correct-horse-battery-staple"
)

// reuseFixture is a user who signed in before the project deployed
// mfa_enforced, with a password and, when withPasskey is set, a passkey.
type reuseFixture struct {
	project *domain.Project
	client  *helpers.ApiClient
	userID  string
	origin  *url.URL
	rp      virtualwebauthn.RelyingParty
	// authenticator holds the user's passkey; nil without one.
	authenticator *virtualwebauthn.Authenticator
	credential    virtualwebauthn.Credential
}

// reusedSession is a session and the token that proves it.
type reusedSession struct {
	id    api.SessionID
	token string
}

func newReuseFixture(t *testing.T, withPasskey bool) *reuseFixture {
	t.Helper()
	project, team := attemptProject(t)
	f := &reuseFixture{
		project: project,
		client:  attemptClient(t, project),
		userID:  "user_" + helpers.RandString(10),
		origin:  passkeyOrigin(t, harness.EnsureTestServer(t).URL),
	}
	f.rp = virtualwebauthn.RelyingParty{ID: f.origin.Hostname(), Name: f.origin.Hostname(), Origin: f.origin.String()}
	createAttemptUser(t, project, team, defaultSchemaURL(), f.userID, map[string]string{"email": reuseEmail})
	setAttemptPassword(t, project, f.userID, reusePassword)
	if withPasskey {
		authenticator := virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserHandle: []byte(f.userID)})
		f.credential = virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
		f.credential.ID = []byte("reuse-cred-" + helpers.RandString(10))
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
	}
	return f
}

// deployMFAEnforced deploys mfa_enforced and the flow that serves a session.
func (f *reuseFixture) deployMFAEnforced(t *testing.T) {
	t.Helper()
	publishMFAEnforced(t, f.project)
	def, err := f.client.PublishFlowDefinition(t.Context(), &api.CreateFlowDefinitionRequest{
		FlowDefinition: sessionEnrollFlowDefinition(defaultSchemaURL()),
	}, api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionResponse{}, def, helpers.MustMarshal(t, def))
	deployPrimary(t, f.project.ID)
}

// signIn signs the user in through the attempt API with each method, in
// order, and exchanges the handoff for a new session.
func (f *reuseFixture) signIn(t *testing.T, methods ...api.ChallengeMethod) reusedSession {
	t.Helper()
	attemptID := newAttempt(t, f.client, f.project)
	verifyAttemptProof(t, f.client, attemptID, api.ChallengeMethodIdentifier, identifierProof(reuseEmail))
	for _, method := range methods {
		f.verify(t, attemptID, method)
	}
	exchanged := f.exchange(t, attemptID)
	return reusedSession{id: exchanged.Session.SessionID, token: exchanged.SessionToken}
}

// verify completes a password or a passkey check on the attempt.
func (f *reuseFixture) verify(t *testing.T, attemptID api.AttemptID, method api.ChallengeMethod) *api.AuthAttemptResponse {
	t.Helper()
	if method == api.ChallengeMethodPassword {
		return verifyAttemptProof(t, f.client, attemptID, method, &api.VerifyChallengeRequest{
			OneOf: api.NewPasswordProofVerifyChallengeRequestSum(api.PasswordProof{Password: reusePassword}),
		})
	}
	require.Equal(t, api.ChallengeMethodPasskey, method)
	require.NotNil(t, f.authenticator, "the user has no passkey")
	issued, err := f.client.CreateAuthAttemptChallenge(t.Context(), &api.IssueChallengeRequest{
		Method: api.ChallengeMethodPasskey,
		PasskeyOptions: api.NewOptIssueChallengeRequestPasskeyOptions(api.IssueChallengeRequestPasskeyOptions{
			RpID:      api.NewOptString(f.rp.ID),
			RpOrigins: []url.URL{*f.origin},
		}),
	}, api.CreateAuthAttemptChallengeParams{ProjectID: api.ProjectID(f.project.ID), AttemptID: attemptID})
	require.NoError(t, err)
	require.IsType(t, &api.ChallengeResponse{}, issued, helpers.MustMarshal(t, issued))
	challenge := issued.(*api.ChallengeResponse)
	payload, ok := challenge.Payload.Get()
	require.True(t, ok, "a passkey challenge carries its options")
	rawChallenge, err := base64.RawURLEncoding.DecodeString(payload.PasskeyChallengePayload.PublicKey.Challenge)
	require.NoError(t, err)
	assertion := virtualwebauthn.CreateAssertionResponse(f.rp, *f.authenticator, f.credential,
		virtualwebauthn.AssertionOptions{Challenge: rawChallenge, RelyingPartyID: f.rp.ID})
	var raw api.PasskeyProofPasskeyAssertion
	require.NoError(t, json.Unmarshal([]byte(assertion), &raw))
	verified, err := f.client.VerifyAuthAttemptChallenge(t.Context(), &api.VerifyChallengeRequest{
		OneOf: api.NewPasskeyProofVerifyChallengeRequestSum(api.PasskeyProof{
			Passkey: api.PasskeyProofPasskey{Assertion: raw},
		}),
	}, api.VerifyAuthAttemptChallengeParams{ProjectID: api.ProjectID(f.project.ID), AttemptID: attemptID, ChallengeID: challenge.ChallengeID})
	require.NoError(t, err)
	require.IsType(t, &api.AuthAttemptResponse{}, verified, helpers.MustMarshal(t, verified))
	return verified.(*api.AuthAttemptResponse)
}

// exchange hands the attempt off and exchanges the token.
func (f *reuseFixture) exchange(t *testing.T, attemptID api.AttemptID) api.SessionWithTokenResponse {
	t.Helper()
	handoff, err := f.client.CreateAuthAttemptHandoff(t.Context(), api.CreateAuthAttemptHandoffParams{ProjectID: api.ProjectID(f.project.ID), AttemptID: attemptID})
	require.NoError(t, err)
	require.IsType(t, &api.HandoffResponse{}, handoff, helpers.MustMarshal(t, handoff))
	exchanged, err := f.client.ExchangeHandoff(t.Context(), &api.ExchangeRequest{HandoffToken: handoff.(*api.HandoffResponse).HandoffToken},
		api.ExchangeHandoffParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.SessionWithTokenResponseHeaders{}, exchanged, helpers.MustMarshal(t, exchanged))
	return exchanged.(*api.SessionWithTokenResponseHeaders).Response
}

// attemptFor starts an attempt for the session.
func (f *reuseFixture) attemptFor(t *testing.T, session reusedSession) *api.AuthAttemptResponse {
	t.Helper()
	created, err := f.client.CreateAuthAttempt(t.Context(), &api.CreateAuthAttemptRequest{
		SessionID:    api.NewOptNilSessionID(session.id),
		SessionToken: api.NewOptSessionProofToken(api.SessionProofToken(session.token)),
	}, api.CreateAuthAttemptParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.AuthAttemptResponse{}, created, helpers.MustMarshal(t, created))
	return created.(*api.AuthAttemptResponse)
}

// sessionMethods reads the session with the project's secret and returns
// the methods of its factors.
func (f *reuseFixture) sessionMethods(t *testing.T, session reusedSession) []api.FactorMethod {
	t.Helper()
	read, err := f.client.GetSession(t.Context(), api.GetSessionParams{ProjectID: api.ProjectID(f.project.ID), SessionID: session.id})
	require.NoError(t, err)
	require.IsType(t, &api.SessionResponse{}, read, helpers.MustMarshal(t, read))
	methods := make([]api.FactorMethod, 0)
	for _, factor := range read.(*api.SessionResponse).Factors {
		methods = append(methods, factor.Method)
	}
	return methods
}

func TestSessionReuseMFA_Attempt(t *testing.T) {
	t.Run("a passkey with user verification completes the attempt at creation", func(t *testing.T) {
		f := newReuseFixture(t, true)
		session := f.signIn(t, api.ChallengeMethodPasskey)
		f.deployMFAEnforced(t)

		attempt := f.attemptFor(t, session)
		assert.Equal(t, api.AuthAttemptResponseStateCompleted, attempt.State)
		handoff, err := f.client.CreateAuthAttemptHandoff(t.Context(), api.CreateAuthAttemptHandoffParams{ProjectID: api.ProjectID(f.project.ID), AttemptID: attempt.AttemptID})
		require.NoError(t, err)
		require.IsType(t, &api.HandoffResponse{}, handoff, helpers.MustMarshal(t, handoff))
		assert.NotEmpty(t, handoff.(*api.HandoffResponse).HandoffToken)
	})

	t.Run("a password and a passkey complete the attempt at creation", func(t *testing.T) {
		f := newReuseFixture(t, true)
		session := f.signIn(t, api.ChallengeMethodPassword, api.ChallengeMethodPasskey)
		f.deployMFAEnforced(t)

		assert.Equal(t, api.AuthAttemptResponseStateCompleted, f.attemptFor(t, session).State)
	})

	t.Run("a password alone is completed with a passkey in the same session", func(t *testing.T) {
		f := newReuseFixture(t, true)
		session := f.signIn(t, api.ChallengeMethodPassword)
		f.deployMFAEnforced(t)

		attempt := f.attemptFor(t, session)
		require.Equal(t, api.AuthAttemptResponseStateInProgress, attempt.State)
		verified := f.verify(t, attempt.AttemptID, api.ChallengeMethodPasskey)
		require.Equal(t, api.AuthAttemptResponseStateCompleted, verified.State)

		exchanged := f.exchange(t, attempt.AttemptID)
		assert.Equal(t, session.id, exchanged.Session.SessionID, "the user is not signed out")
		assert.ElementsMatch(t, []api.FactorMethod{api.FactorMethodIdentifier, api.FactorMethodPassword, api.FactorMethodPasskey},
			f.sessionMethods(t, session))
	})

	t.Run("a password alone completes the attempt without the policy", func(t *testing.T) {
		f := newReuseFixture(t, false)
		session := f.signIn(t, api.ChallengeMethodPassword)

		assert.Equal(t, api.AuthAttemptResponseStateCompleted, f.attemptFor(t, session).State)
	})
}

// A deployment with mfa_enforced does not interrupt a signed-in user: the
// session is still read with a password alone.
func TestSessionReuseMFA_SessionReadKeepsWorking(t *testing.T) {
	f := newReuseFixture(t, false)
	session := f.signIn(t, api.ChallengeMethodPassword)
	f.deployMFAEnforced(t)

	assert.ElementsMatch(t, []api.FactorMethod{api.FactorMethodIdentifier, api.FactorMethodPassword}, f.sessionMethods(t, session))

	own, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	own.SetSessionToken(session.token)
	mine, err := own.GetMySession(t.Context(), api.GetMySessionParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.SessionResponseHeaders{}, mine, helpers.MustMarshal(t, mine))
	assert.Equal(t, session.id, mine.(*api.SessionResponseHeaders).Response.SessionID)
}

// An enrollment in a flow started for a session takes a check completed in
// that flow: the checks the session brings do not count (ADR 097 §4.3, rule
// 1).
func TestSessionReuseMFA_EnrollmentInFlow(t *testing.T) {
	for name, tc := range map[string]struct {
		withPasskey bool
		// signIn is how the session was signed in before mfa_enforced.
		signIn api.ChallengeMethod
		// check is what the user completes in the flow before the enrollment:
		// "registration" enters the password with the registration itself.
		check string
	}{
		"a password sign-in enters the password again":                 {signIn: api.ChallengeMethodPassword, check: "submit"},
		"a password sign-in enters the password with the registration": {signIn: api.ChallengeMethodPassword, check: "registration"},
		"a passkey sign-in completes a passkey check again":            {withPasskey: true, signIn: api.ChallengeMethodPasskey, check: "passkey"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newReuseFixture(t, tc.withPasskey)
			session := f.signIn(t, tc.signIn)
			other := f.signIn(t, tc.signIn)
			f.deployMFAEnforced(t)
			before, err := harness.EnsureUserPasskeyFixture(t).ListByUser(t.Context(), f.project.ID, f.userID)
			require.NoError(t, err)

			flow := f.startSessionFlow(t, session)
			enroll := flow.submit(t, &api.FlowSubmitRequest{Action: "enroll"})
			require.Equal(t, "enroll", enroll.Step.Name, helpers.MustMarshal(t, enroll))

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
			afterRefusal, err := harness.EnsureUserPasskeyFixture(t).ListByUser(t.Context(), f.project.ID, f.userID)
			require.NoError(t, err)
			assert.Len(t, afterRefusal, len(before), "a refused enrollment stores no passkey")

			verifyStep := flow.submit(t, &api.FlowSubmitRequest{Action: "verify"})
			require.Equal(t, "verify", verifyStep.Step.Name, helpers.MustMarshal(t, verifyStep))
			password := api.FlowSubmitRequestFields{"x-auth-methods#password": jx.Raw(`"` + reusePassword + `"`)}
			var done *api.FlowResponse
			switch tc.check {
			case "registration":
				// The entry step asks for the password next to the
				// registration, which checks it first.
				done = flow.registerPasskey(t, f, password)
			case "passkey":
				enroll = flow.assertPasskey(t, f)
			default:
				enroll = flow.submit(t, &api.FlowSubmitRequest{Action: "submit", Fields: api.NewOptFlowSubmitRequestFields(password)})
			}
			if done == nil {
				require.Equal(t, "enroll", enroll.Step.Name, helpers.MustMarshal(t, enroll))
				require.False(t, enroll.Step.Error.Set, helpers.MustMarshal(t, enroll))
				done = flow.registerPasskey(t, f, nil)
			}
			require.Equal(t, "done", done.Step.Name, helpers.MustMarshal(t, done))
			require.True(t, done.HandoffToken.Set, "the flow hands off")

			exchanged, err := f.client.ExchangeHandoff(t.Context(), &api.ExchangeRequest{HandoffToken: done.HandoffToken.Value},
				api.ExchangeHandoffParams{ProjectID: api.ProjectID(f.project.ID)})
			require.NoError(t, err)
			require.IsType(t, &api.SessionWithTokenResponseHeaders{}, exchanged, helpers.MustMarshal(t, exchanged))
			assert.Equal(t, session.id, exchanged.(*api.SessionWithTokenResponseHeaders).Response.Session.SessionID, "the session keeps its ID")

			mine, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
			require.NoError(t, err)
			mine.SetSessionToken(exchanged.(*api.SessionWithTokenResponseHeaders).Response.SessionToken)
			listed, err := mine.ListMyPasskeys(t.Context(), api.ListMyPasskeysParams{ProjectID: api.ProjectID(f.project.ID)})
			require.NoError(t, err)
			require.IsType(t, &api.ListUserPasskeysResponseHeaders{}, listed, helpers.MustMarshal(t, listed))
			assert.Len(t, listed.(*api.ListUserPasskeysResponseHeaders).Response.Passkeys, len(before)+1, "the new passkey is stored")

			// The enrollment ends none of the user's other sessions.
			assert.NotEmpty(t, f.sessionMethods(t, other))
		})
	}
}

// sessionFlow is a flow started for a session, driven step by step.
type sessionFlow struct {
	client  *helpers.ApiClient
	project api.ProjectID
	origin  *url.URL
	id      string
	zflow   string
}

func (f *reuseFixture) startSessionFlow(t *testing.T, session reusedSession) *sessionFlow {
	t.Helper()
	created, err := f.client.CreateFlow(t.Context(), &api.CreateFlowRequest{
		Purpose:            api.CreateFlowRequestPurposeLogin,
		FlowDefinitionName: api.NewOptString("session-enroll"),
		SessionID:          api.NewOptString(string(session.id)),
		SessionToken:       api.NewOptSessionProofToken(api.SessionProofToken(session.token)),
	}, api.CreateFlowParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowResponseHeaders{}, created, helpers.MustMarshal(t, created))
	headers := created.(*api.FlowResponseHeaders)
	require.Equal(t, "verify", headers.Response.Step.Name)
	return &sessionFlow{
		client:  f.client,
		project: api.ProjectID(f.project.ID),
		origin:  f.origin,
		id:      headers.Response.ID,
		zflow:   mustExtractZflow(t, headers.SetCookie),
	}
}

// submit sends one submission and returns the step, also a step error's.
func (s *sessionFlow) submit(t *testing.T, req *api.FlowSubmitRequest) *api.FlowResponse {
	t.Helper()
	resp, err := s.client.SubmitFlowStep(helpers.WithFlowCookie(t.Context(), s.zflow), req,
		api.SubmitFlowStepParams{ProjectID: s.project, FlowID: s.id, Origin: api.NewOptURI(*s.origin)})
	require.NoError(t, err)
	if bad, ok := resp.(*api.SubmitFlowStepBadRequestHeaders); ok {
		s.zflow = mustExtractZflow(t, bad.SetCookie)
		step := badRequestStep(t, resp)
		return &step
	}
	require.IsType(t, &api.FlowResponseHeaders{}, resp, helpers.MustMarshal(t, resp))
	ok := resp.(*api.FlowResponseHeaders)
	// The terminal response clears the cookie.
	if !ok.Response.HandoffToken.Set {
		s.zflow = mustExtractZflow(t, ok.SetCookie)
	}
	return &ok.Response
}

// assertPasskey completes the passkey check of the current step.
func (s *sessionFlow) assertPasskey(t *testing.T, f *reuseFixture) *api.FlowResponse {
	t.Helper()
	issued := s.submit(t, &api.FlowSubmitRequest{Action: "passkey"})
	challenge, ok := issued.Step.Challenge.Get()
	require.True(t, ok, "the passkey action issues a challenge: %s", helpers.MustMarshal(t, issued))
	optionsJSON, err := json.Marshal(challenge.Options.Value)
	require.NoError(t, err)
	options, err := virtualwebauthn.ParseAssertionOptions(string(optionsJSON))
	require.NoError(t, err)
	var proof api.FlowSubmitRequestChallengeResponseProof
	require.NoError(t, json.Unmarshal([]byte(virtualwebauthn.CreateAssertionResponse(f.rp, *f.authenticator, f.credential, *options)), &proof))
	return s.submit(t, &api.FlowSubmitRequest{
		Action: "passkey",
		ChallengeResponse: api.NewOptFlowSubmitRequestChallengeResponse(api.FlowSubmitRequestChallengeResponse{
			ChallengeID: challenge.ChallengeID,
			Method:      api.NewOptString("passkey"),
			Proof:       api.NewOptFlowSubmitRequestChallengeResponseProof(proof),
		}),
	})
}

// registerPasskey enrolls a passkey on a new authenticator, sending fields
// with the request that starts the ceremony.
func (s *sessionFlow) registerPasskey(t *testing.T, f *reuseFixture, fields api.FlowSubmitRequestFields) *api.FlowResponse {
	t.Helper()
	start := &api.FlowSubmitRequest{Action: "passkey_register"}
	if fields != nil {
		start.Fields = api.NewOptFlowSubmitRequestFields(fields)
	}
	issued := s.submit(t, start)
	challenge, ok := issued.Step.Challenge.Get()
	require.True(t, ok, "the registration issues a challenge: %s", helpers.MustMarshal(t, issued))
	optionsJSON, err := json.Marshal(challenge.Options.Value)
	require.NoError(t, err)
	options, err := virtualwebauthn.ParseAttestationOptions(string(optionsJSON))
	require.NoError(t, err)
	attestation := virtualwebauthn.CreateAttestationResponse(f.rp, virtualwebauthn.NewAuthenticator(),
		virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2), *options)
	var proof api.FlowSubmitRequestChallengeResponseProof
	require.NoError(t, json.Unmarshal([]byte(attestation), &proof))
	return s.submit(t, &api.FlowSubmitRequest{
		Action: "passkey_register",
		ChallengeResponse: api.NewOptFlowSubmitRequestChallengeResponse(api.FlowSubmitRequestChallengeResponse{
			ChallengeID: challenge.ChallengeID,
			Method:      api.NewOptString("passkey_register"),
			Proof:       api.NewOptFlowSubmitRequestChallengeResponseProof(proof),
		}),
	})
}

// sessionEnrollFlowDefinition serves a session that enrolls a passkey: its
// entry step takes the password, a passkey, or the password with a passkey
// registration, or goes to an enrollment step without the password. A shipped
// login flow starts with the identifier, which an attempt for a signed-in
// session refuses. The identify step collects the email, which a definition
// on the default schema must.
func sessionEnrollFlowDefinition(userSchema string) api.FlowDefinition {
	target := func(step string) api.FlowDefinitionStepTransitionsItem {
		return api.FlowDefinitionStepTransitionsItem{Target: api.NewOptString(step)}
	}
	return api.FlowDefinition{
		Name:       "session-enroll",
		UserSchema: userSchema,
		Purposes:   api.FlowDefinitionPurposes{"login": "verify"},
		Steps: []api.FlowDefinitionStep{
			{
				Name:   "verify",
				Fields: []string{"x-auth-methods#password"},
				Actions: []api.StepAction{
					{Name: "submit", Kind: api.StepActionKindSubmit, Primary: api.NewOptBool(true)},
					{Name: "passkey", Kind: api.StepActionKindPasskey},
					{Name: "passkey_register", Kind: api.StepActionKindPasskeyRegister},
					{Name: "enroll", Kind: api.StepActionKindNavigate},
					{Name: "other_account", Kind: api.StepActionKindNavigate},
				},
				Transitions: api.NewOptFlowDefinitionStepTransitions(api.FlowDefinitionStepTransitions{
					"submit":           target("enroll"),
					"passkey":          target("enroll"),
					"passkey_register": target("done"),
					"enroll":           target("enroll"),
					"other_account":    target("identify"),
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
			{Name: "done", Complete: api.NewOptFlowDefinitionStepComplete(api.FlowDefinitionStepCompleteShow)},
		},
	}
}
