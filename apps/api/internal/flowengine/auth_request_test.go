package flowengine_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ianlancetaylor/jsonschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	flowenginemock "github.com/zitadel/nextgen/internal/flowengine/mock"
)

const (
	authRequestID      = "authreq_01TEST"
	authRequestSession = "sess-1"
	authRequestUser    = "user_alice"
	authRequestAttempt = "att_01TEST"
	authRequestAnswer  = "https://client.example.test/callback?code=c&state=s&iss=i"
	authRequestRefusal = "https://client.example.test/callback?error=access_denied&state=s&iss=i"
)

// authRequestWorld is a login flow started for an authorization request, with
// the collaborators that answer it.
type authRequestWorld struct {
	*flowTestWorld
	requests *flowenginemock.MockAuthRequestService
	sm       *flowengine.Runtime
	def      *domain.FlowDefinition
}

func newAuthRequestWorld(t *testing.T) *authRequestWorld {
	t.Helper()
	w := newFlowTestWorld(t)
	requests := flowenginemock.NewMockAuthRequestService(w.mock)
	deps := w.deps
	deps.AuthRequests = requests

	w.schemaResolver.EXPECT().
		Resolve(gomock.Any(), gomock.Any(), gomock.Any(), defaultSchemaURL, gomock.Any()).
		Return(mustUnmarshal[jsonschema.Schema](t, defaultSchemaContent), nil).
		AnyTimes()
	w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return(authRequestAttempt, "", nil)
	w.authAttemptService.EXPECT().SubmitIdentifier(gomock.Any(), gomock.Any()).Return(authRequestUser, nil).AnyTimes()
	w.authAttemptService.EXPECT().SubmitPassword(gomock.Any(), gomock.Any()).AnyTimes()
	return &authRequestWorld{flowTestWorld: w, requests: requests, sm: flowengine.New(deps), def: loginDefinition()}
}

// signIn starts the flow for the request and submits the credentials: the
// submission that reaches the definition's terminal step.
func (w *authRequestWorld) signIn(t *testing.T) (flowengine.StepResult, error) {
	t.Helper()
	start, err := w.sm.Start(t.Context(), flowengine.StartInput{
		Definition:    w.def,
		Purpose:       domain.FlowDefinitionPurposeLogin,
		Session:       flowengine.SessionRef{ID: authRequestSession, Version: 1},
		AuthRequest:   &flowengine.AuthRequestRef{ID: authRequestID},
		UserSchemaURL: defaultSchemaURL,
	})
	require.NoError(t, err)
	return w.sm.Process(t.Context(), served(w.def), start.State, flowengine.SubmitInput{
		Action: flowengine.ActionSubmit,
		Fields: map[string]any{"email": "alice@example.com", "x-auth-methods#password": "correct-horse-battery-staple"},
	})
}

// forTheRequest matches the input every call about the request carries.
func forTheRequest(t *testing.T) gomock.Matcher {
	return grantingScopes(t, nil)
}

// grantingScopes matches the input of a call made after the person granted
// scopes on the consent step.
func grantingScopes(t *testing.T, scopes []string) gomock.Matcher {
	return gomock.Cond(func(in flowengine.AuthRequestInput) bool {
		return assert.Equal(t, flowengine.AuthRequestInput{
			ProjectID: testProjectID,
			RequestID: authRequestID,
			UserID:    authRequestUser,
			SessionID: authRequestSession,
			Scopes:    scopes,
			// The person answered the step when they granted scopes on it.
			Answered: scopes != nil,
		}, in)
	})
}

func (w *authRequestWorld) completed(completed bool) *flowenginemock.MockAuthAttemptServiceCompletedCall {
	return w.authAttemptService.EXPECT().Completed(gomock.Any(), testProjectID, authRequestAttempt).Return(completed, nil)
}

func (w *authRequestWorld) handsOff() *flowenginemock.MockAuthAttemptServiceHandoffCall {
	return w.authAttemptService.EXPECT().Handoff(gomock.Any(), gomock.Any()).
		Return(flowengine.HandoffOutput{Token: "handoff_01TEST", ExpiresAt: time.Unix(1700000060, 0).UTC()}, nil)
}

func thirdPartyConsent() *flowengine.Consent {
	return &flowengine.Consent{
		Client:   flowengine.ConsentClient{ID: "client_1", Name: "Acme Reports", RedirectHost: "client.example.test"},
		Resource: "https://api.example.test/api/v1",
		Scopes:   []string{"user.read", "user.write", "user.delete", "project.read", "offline_access"},
	}
}

func requireRedirect(t *testing.T, result flowengine.StepResult, uri string) {
	t.Helper()
	require.NotNil(t, result.Step)
	assert.Equal(t, "done", result.Step.Name, "the definition's terminal step")
	require.NotNil(t, result.Step.Complete)
	assert.Equal(t, domain.FlowStepCompleteRedirect, *result.Step.Complete, "whatever the terminal step says")
	require.NotNil(t, result.Step.RedirectURL)
	assert.Equal(t, uri, *result.Step.RedirectURL)
	require.NotNil(t, result.State.RedirectURI, "the response's redirect_uri is read from the state")
	assert.Equal(t, uri, *result.State.RedirectURI)
}

// A flow started for an authorization request ends in the redirect that
// carries the code to the client (ADR 081 §9). The code is issued after the
// handoff, which is what proves the sign-in complete.
func TestAuthRequestFlow_EndsInTheClientsRedirect(t *testing.T) {
	t.Parallel()
	w := newAuthRequestWorld(t)
	w.completed(true)
	w.requests.EXPECT().Consent(gomock.Any(), forTheRequest(t)).Return(nil, nil)
	gomock.InOrder(
		w.handsOff(),
		w.requests.EXPECT().Answer(gomock.Any(), forTheRequest(t)).Return(authRequestAnswer, nil),
	)

	result, err := w.signIn(t)
	require.NoError(t, err)
	requireRedirect(t, result, authRequestAnswer)
	assert.Equal(t, "handoff_01TEST", result.HandoffToken)
	assert.Empty(t, result.State.Consent)
}

// The attempt expired, or was handed off, while the consent step showed: the
// sign-in ran out, which is no fault of the server's, so a reload tells the
// browser to start again.
func TestAuthRequestFlow_ConsentReloadAfterTheSignInRanOut(t *testing.T) {
	t.Parallel()
	w := newAuthRequestWorld(t)
	gomock.InOrder(w.completed(true), w.completed(false))
	w.requests.EXPECT().Consent(gomock.Any(), forTheRequest(t)).Return(thirdPartyConsent(), nil)

	asked, err := w.signIn(t)
	require.NoError(t, err)
	require.Equal(t, flowengine.ConsentShown, asked.State.Consent)

	state := *asked.State
	_, err = w.sm.Render(t.Context(), served(w.def), &state)
	require.ErrorIs(t, err, domain.ErrFlowRestartRequired())
}

// The request of a client that needs consent gets no code, and the person no
// session, until the person accepts (ADR 081 §11).
func TestAuthRequestFlow_AsksForConsentFirst(t *testing.T) {
	t.Parallel()
	w := newAuthRequestWorld(t)
	w.completed(true).AnyTimes()
	w.requests.EXPECT().Consent(gomock.Any(), forTheRequest(t)).Return(thirdPartyConsent(), nil).AnyTimes()

	asked, err := w.signIn(t)
	require.NoError(t, err)
	requireConsentStep := func(t *testing.T, result flowengine.StepResult) {
		t.Helper()
		require.NotNil(t, result.Step)
		assert.Equal(t, domain.FlowStepNameConsent, result.Step.Name)
		assert.Nil(t, result.Step.Complete, "the flow is not over")
		assert.Empty(t, result.HandoffToken)
		assert.Empty(t, result.Step.Fields)
		assert.Equal(t, flowengine.StepTexts{TitleKey: "consent.title", DescriptionKey: "consent.description"}, result.Step.Texts)
		assert.Equal(t, []flowengine.StepAction{
			{Name: flowengine.ConsentActionAccept, Kind: domain.FlowActionKindSubmit, TextKey: "consent.action.accept", Primary: true},
			{Name: flowengine.ConsentActionDeny, Kind: domain.FlowActionKindSubmit, TextKey: "consent.action.deny"},
		}, result.Step.Actions, "no back: the sign-in is not undone from here")
		assert.Equal(t, &flowengine.StepConsent{
			Client:   thirdPartyConsent().Client,
			Resource: "https://api.example.test/api/v1",
			Scopes: []flowengine.ConsentScope{
				{Name: "user.read", TextKey: "consent.scope.user.read", Group: "user", Access: domain.ScopeAccessRead, Selected: true},
				{Name: "user.write", TextKey: "consent.scope.user.write", Group: "user", Access: domain.ScopeAccessChange},
				{Name: "user.delete", TextKey: "consent.scope.user.delete", Group: "user", Access: domain.ScopeAccessDelete},
				{Name: "project.read", TextKey: "consent.scope.project.read", Group: "project", Access: domain.ScopeAccessRead, Selected: true},
				{Name: "offline_access", TextKey: "consent.scope.offline_access", Access: domain.ScopeAccessOffline, Selected: true},
			},
		}, result.Step.Consent)
		assert.Equal(t, flowengine.ConsentShown, result.State.Consent)
		assert.Equal(t, "done", result.State.CurrentStep, "the flow stands on its terminal step meanwhile")
	}
	requireConsentStep(t, asked)

	t.Run("a reload shows the step again", func(t *testing.T) {
		state := *asked.State
		reloaded, err := w.sm.Render(t.Context(), served(w.def), &state)
		require.NoError(t, err)
		requireConsentStep(t, reloaded)
	})

	t.Run("only accept and deny answer it", func(t *testing.T) {
		for _, action := range []string{flowengine.ActionSubmit, domain.FlowBackActionName, ""} {
			state := *asked.State
			_, err := w.sm.Process(t.Context(), served(w.def), &state, flowengine.SubmitInput{Action: action})
			require.ErrorIs(t, err, domain.ErrFlowInvalidAction(), action)
		}
	})

	t.Run("accept answers the request with the scopes the person chose", func(t *testing.T) {
		state := *asked.State
		granted := []string{"user.read", "user.write", "offline_access"}
		gomock.InOrder(
			w.handsOff(),
			w.requests.EXPECT().Answer(gomock.Any(), grantingScopes(t, granted)).Return(authRequestAnswer, nil),
		)
		result, err := w.sm.Process(t.Context(), served(w.def), &state, flowengine.SubmitInput{
			Action: flowengine.ConsentActionAccept,
			// As JSON decodes it, and in an order of the browser's own.
			Fields: map[string]any{flowengine.ConsentFieldScopes: []any{"offline_access", "user.write", "user.read"}},
		})
		require.NoError(t, err)
		requireRedirect(t, result, authRequestAnswer)
		assert.Equal(t, "handoff_01TEST", result.HandoffToken)
		assert.Equal(t, flowengine.ConsentGiven, result.State.Consent)
		assert.Equal(t, granted, result.State.ConsentScopes, "in the request's order")
	})

	t.Run("an accept that names no scopes is refused: the person chooses them", func(t *testing.T) {
		state := *asked.State
		_, err := w.sm.Process(t.Context(), served(w.def), &state, flowengine.SubmitInput{Action: flowengine.ConsentActionAccept})
		require.ErrorIs(t, err, domain.ErrFlowConsentScopesInvalid())
		assert.Equal(t, flowengine.ConsentShown, state.Consent, "the step still shows")
	})

	t.Run("an accept is refused for scopes the request did not ask for, or for none", func(t *testing.T) {
		for name, scopes := range map[string]any{
			"not requested":       []any{"user.read", "team.delete"},
			"no API scope":        []any{"offline_access"},
			"nothing":             []any{},
			"not a list of names": []any{"user.read", 7},
			"not a list":          "user.read",
		} {
			state := *asked.State
			_, err := w.sm.Process(t.Context(), served(w.def), &state, flowengine.SubmitInput{
				Action: flowengine.ConsentActionAccept,
				Fields: map[string]any{flowengine.ConsentFieldScopes: scopes},
			})
			require.ErrorIs(t, err, domain.ErrFlowConsentScopesInvalid(), name)
			assert.Equal(t, flowengine.ConsentShown, state.Consent, "%s: the step still shows", name)
		}
	})

	t.Run("deny returns the refusal and signs nobody in", func(t *testing.T) {
		state := *asked.State
		w.requests.EXPECT().Deny(gomock.Any(), forTheRequest(t)).Return(authRequestRefusal, nil)
		result, err := w.sm.Process(t.Context(), served(w.def), &state, flowengine.SubmitInput{Action: flowengine.ConsentActionDeny})
		require.NoError(t, err)
		requireRedirect(t, result, authRequestRefusal)
		assert.Empty(t, result.HandoffToken, "no handoff: the mock would fail an unexpected one")
		assert.Equal(t, flowengine.ConsentDenied, result.State.Consent)
	})
}

// A request that asks for no API scope offers nothing but staying connected:
// an accept that names no scopes grants what starts ticked.
func TestAuthRequestFlow_AnUnnamedAcceptOfARequestForNoAPIScope(t *testing.T) {
	t.Parallel()
	w := newAuthRequestWorld(t)
	w.completed(true).AnyTimes()
	offline := &flowengine.Consent{Client: thirdPartyConsent().Client, Scopes: []string{"offline_access"}}
	w.requests.EXPECT().Consent(gomock.Any(), forTheRequest(t)).Return(offline, nil).AnyTimes()
	asked, err := w.signIn(t)
	require.NoError(t, err)

	gomock.InOrder(
		w.handsOff(),
		w.requests.EXPECT().Answer(gomock.Any(), grantingScopes(t, []string{"offline_access"})).Return(authRequestAnswer, nil),
	)
	result, err := w.sm.Process(t.Context(), served(w.def), asked.State, flowengine.SubmitInput{Action: flowengine.ConsentActionAccept})
	require.NoError(t, err)
	requireRedirect(t, result, authRequestAnswer)
}

// A client that became first-party while the step was open needs no consent
// any more, but the person's choice still narrows what is granted: an accept
// that names `user.read` gets a code for that alone.
func TestAuthRequestFlow_AChoiceOutlivesAClientBecomingFirstParty(t *testing.T) {
	t.Parallel()
	w := newAuthRequestWorld(t)
	w.completed(true).AnyTimes()
	firstParty := false
	w.requests.EXPECT().Consent(gomock.Any(), forTheRequest(t)).DoAndReturn(
		func(context.Context, flowengine.AuthRequestInput) (*flowengine.Consent, error) {
			if firstParty {
				return nil, nil
			}
			return thirdPartyConsent(), nil
		}).AnyTimes()
	asked, err := w.signIn(t)
	require.NoError(t, err)
	require.Equal(t, domain.FlowStepNameConsent, asked.Step.Name)
	firstParty = true

	gomock.InOrder(
		w.handsOff(),
		w.requests.EXPECT().Answer(gomock.Any(), grantingScopes(t, []string{"user.read"})).Return(authRequestAnswer, nil),
	)
	result, err := w.sm.Process(t.Context(), served(w.def), asked.State, flowengine.SubmitInput{
		Action: flowengine.ConsentActionAccept,
		Fields: map[string]any{flowengine.ConsentFieldScopes: []any{"user.read"}},
	})
	require.NoError(t, err)
	requireRedirect(t, result, authRequestAnswer)
}

// Consent is asked of a person who proved who they are. An attempt that is
// not complete is asked nothing, and the handoff refuses it before any code
// is issued.
func TestAuthRequestFlow_IncompleteSignInGetsNoConsentAndNoCode(t *testing.T) {
	t.Parallel()
	w := newAuthRequestWorld(t)
	w.completed(false)
	notCompleted := errors.New("attempt is not completed")
	w.authAttemptService.EXPECT().Handoff(gomock.Any(), gomock.Any()).Return(flowengine.HandoffOutput{}, notCompleted)

	_, err := w.signIn(t)
	require.ErrorIs(t, err, notCompleted)
}

// A request that went away while the person signed in ends the flow with the
// service's refusal, not with a session.
func TestAuthRequestFlow_RequestThatCannotBeAnswered(t *testing.T) {
	t.Parallel()

	t.Run("at consent", func(t *testing.T) {
		t.Parallel()
		w := newAuthRequestWorld(t)
		w.completed(true)
		w.requests.EXPECT().Consent(gomock.Any(), gomock.Any()).Return(nil, domain.ErrFlowAuthRequestInvalid())
		_, err := w.signIn(t)
		require.ErrorIs(t, err, domain.ErrFlowAuthRequestInvalid())
	})

	t.Run("at the answer", func(t *testing.T) {
		t.Parallel()
		w := newAuthRequestWorld(t)
		w.completed(true)
		w.requests.EXPECT().Consent(gomock.Any(), gomock.Any()).Return(nil, nil)
		w.handsOff()
		w.requests.EXPECT().Answer(gomock.Any(), gomock.Any()).Return("", domain.ErrFlowAuthRequestInvalid())
		result, err := w.signIn(t)
		require.ErrorIs(t, err, domain.ErrFlowAuthRequestInvalid())
		assert.Empty(t, result.HandoffToken, "the handoff minted for it is not returned")
	})
}

// An engine without the request service fails closed rather than signing the
// person in and dropping the request.
func TestAuthRequestFlow_WithoutTheRequestService(t *testing.T) {
	t.Parallel()
	w := newAuthRequestWorld(t)
	w.sm = flowengine.New(w.deps)
	_, err := w.signIn(t)
	require.ErrorIs(t, err, domain.ErrFlowIntegrity())
}

// A request the browser's live session may answer, or one that says
// prompt=none, ends the flow as it starts (ADR 081 §8): the entry step turned
// into the redirect to the client, with no attempt, no handoff, no step to
// render and no session but the live one. A live session whose client needs
// the person's consent signs them in again, unless the request forbids a page.
func TestFlowStateMachine_AnswersWithoutASignIn(t *testing.T) {
	t.Parallel()
	live := &flowengine.LiveSession{ID: "sess-live", UserID: authRequestUser}
	asLive := gomock.Cond(func(in flowengine.AuthRequestInput) bool {
		return assert.Equal(t, flowengine.AuthRequestInput{ProjectID: testProjectID, RequestID: authRequestID, UserID: authRequestUser, SessionID: "sess-live"}, in)
	})
	anonymous := flowengine.AuthRequestInput{ProjectID: testProjectID, RequestID: authRequestID}
	tests := []struct {
		name string
		ref  flowengine.AuthRequestRef
		// expect sets what the request's service is asked.
		expect func(requests *flowenginemock.MockAuthRequestService)
		// wantURI is the redirect, or empty when the person signs in.
		wantURI     string
		wantSession string
	}{
		{
			name: "a live session answers",
			ref:  flowengine.AuthRequestRef{ID: authRequestID, LiveSession: live},
			expect: func(requests *flowenginemock.MockAuthRequestService) {
				requests.EXPECT().Consent(gomock.Any(), asLive).Return(nil, nil)
				requests.EXPECT().Answer(gomock.Any(), asLive).Return(authRequestAnswer, nil)
			},
			wantURI:     authRequestAnswer,
			wantSession: "sess-live",
		},
		{
			name: "prompt=none with a live session answers",
			ref:  flowengine.AuthRequestRef{ID: authRequestID, None: true, LiveSession: live},
			expect: func(requests *flowenginemock.MockAuthRequestService) {
				requests.EXPECT().Consent(gomock.Any(), asLive).Return(nil, nil)
				requests.EXPECT().Answer(gomock.Any(), asLive).Return(authRequestAnswer, nil)
			},
			wantURI:     authRequestAnswer,
			wantSession: "sess-live",
		},
		{
			name: "prompt=none without a live session is login_required",
			ref:  flowengine.AuthRequestRef{ID: authRequestID, None: true},
			expect: func(requests *flowenginemock.MockAuthRequestService) {
				requests.EXPECT().Refuse(gomock.Any(), anonymous, flowengine.RefusalLoginRequired).Return(authRequestRefusal, nil)
			},
			wantURI: authRequestRefusal,
		},
		{
			name: "prompt=none for a client that needs consent is consent_required",
			ref:  flowengine.AuthRequestRef{ID: authRequestID, None: true, LiveSession: live},
			expect: func(requests *flowenginemock.MockAuthRequestService) {
				requests.EXPECT().Consent(gomock.Any(), asLive).Return(thirdPartyConsent(), nil)
				requests.EXPECT().Refuse(gomock.Any(), asLive, flowengine.RefusalConsentRequired).Return(authRequestRefusal, nil)
			},
			wantURI: authRequestRefusal,
		},
		{
			name:   "a request that neither forbids a page nor has a live session signs in",
			ref:    flowengine.AuthRequestRef{ID: authRequestID},
			expect: func(*flowenginemock.MockAuthRequestService) {},
		},
		{
			name: "a live session answers with the consent the person gave before",
			ref:  flowengine.AuthRequestRef{ID: authRequestID, LiveSession: live},
			expect: func(requests *flowenginemock.MockAuthRequestService) {
				remembered := thirdPartyConsent()
				remembered.Remembered, remembered.Granted = true, []string{"user.read"}
				requests.EXPECT().Consent(gomock.Any(), asLive).Return(remembered, nil)
				requests.EXPECT().Answer(gomock.Any(), gomock.Cond(func(in flowengine.AuthRequestInput) bool {
					return assert.Equal(t, []string{"user.read"}, in.Scopes, "the scopes the person granted")
				})).Return(authRequestAnswer, nil)
			},
			wantURI:     authRequestAnswer,
			wantSession: "sess-live",
		},
		{
			name: "a live session for a client that needs consent signs in",
			ref:  flowengine.AuthRequestRef{ID: authRequestID, LiveSession: live},
			expect: func(requests *flowenginemock.MockAuthRequestService) {
				requests.EXPECT().Consent(gomock.Any(), asLive).Return(thirdPartyConsent(), nil)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := newFlowTestWorld(t)
			requests := flowenginemock.NewMockAuthRequestService(w.mock)
			deps := w.deps
			deps.AuthRequests = requests
			tt.expect(requests)
			ref := tt.ref

			// The service asks before it creates any session for the flow.
			result, answered, err := flowengine.New(deps).AnswerWithoutSignIn(t.Context(), flowengine.StartInput{
				Definition:    loginDefinition(),
				Purpose:       domain.FlowDefinitionPurposeLogin,
				AuthRequest:   &ref,
				UserSchemaURL: defaultSchemaURL,
			})

			require.NoError(t, err)
			if tt.wantURI == "" {
				assert.False(t, answered, "the person signs in")
				return
			}
			require.True(t, answered)
			require.NotNil(t, result.Step)
			assert.Equal(t, "credentials", result.Step.Name, "the entry step")
			require.NotNil(t, result.Step.Complete)
			assert.Equal(t, domain.FlowStepCompleteRedirect, *result.Step.Complete)
			require.NotNil(t, result.Step.RedirectURL)
			assert.Equal(t, tt.wantURI, *result.Step.RedirectURL)
			require.NotNil(t, result.State.RedirectURI)
			assert.Equal(t, tt.wantURI, *result.State.RedirectURI)
			assert.Empty(t, result.HandoffToken, "the browser already holds the session")
			assert.Empty(t, result.State.AuthAttemptID, "nobody signs in")
			assert.Equal(t, tt.wantSession, result.State.SessionID)
		})
	}
}

// A request no definition serves can only be refused: one that forbids a page
// gets login_required at its client, with the client named and no step to
// render; any other is the caller's mistake.
func TestFlowStateMachine_RefusesARequestNoDefinitionServes(t *testing.T) {
	t.Parallel()
	client := flowengine.RequestingClient{ID: "client_1", Name: "Acme Reports"}
	start := func(ref flowengine.AuthRequestRef) flowengine.StartInput {
		return flowengine.StartInput{Purpose: domain.FlowDefinitionPurposeLogin, AuthRequest: &ref}
	}

	t.Run("prompt=none", func(t *testing.T) {
		t.Parallel()
		w := newFlowTestWorld(t)
		requests := flowenginemock.NewMockAuthRequestService(w.mock)
		deps := w.deps
		deps.AuthRequests = requests
		requests.EXPECT().Refuse(gomock.Any(), flowengine.AuthRequestInput{ProjectID: testProjectID, RequestID: authRequestID}, flowengine.RefusalLoginRequired).Return(authRequestRefusal, nil)

		result, answered, err := flowengine.New(deps).AnswerWithoutSignIn(t.Context(),
			start(flowengine.AuthRequestRef{ID: authRequestID, ProjectID: testProjectID, Client: client, None: true}))

		require.NoError(t, err)
		require.True(t, answered)
		assert.Empty(t, result.Step.Name, "no step was entered")
		assert.Equal(t, domain.FlowDefinitionPurposeLogin, result.Step.Purpose)
		require.NotNil(t, result.Step.Complete)
		assert.Equal(t, domain.FlowStepCompleteRedirect, *result.Step.Complete)
		assert.Equal(t, authRequestRefusal, *result.Step.RedirectURL)
		assert.Equal(t, testProjectID, result.State.ProjectID)
		assert.Equal(t, &client, result.State.RequestingClient)
		assert.Empty(t, result.State.SessionID)
	})
	for name, ref := range map[string]flowengine.AuthRequestRef{
		"a request that allows a page": {ID: authRequestID, ProjectID: testProjectID},
		"a live session":               {ID: authRequestID, ProjectID: testProjectID, None: true, LiveSession: &flowengine.LiveSession{ID: "sess-live", UserID: authRequestUser}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newFlowTestWorld(t)
			deps := w.deps
			deps.AuthRequests = flowenginemock.NewMockAuthRequestService(w.mock)

			_, _, err := flowengine.New(deps).AnswerWithoutSignIn(t.Context(), start(ref))

			require.ErrorIs(t, err, domain.ErrFlowIntegrity())
		})
	}
}

// The state keeps the client the flow answers, so every response of the flow
// can name it (ADR 081 §8.6).
func TestFlowStateMachine_KeepsTheRequestingClient(t *testing.T) {
	t.Parallel()
	w := newAuthRequestWorld(t)
	client := flowengine.RequestingClient{ID: "client_1", ApplicationID: "app_1", Name: "Acme Reports", RedirectHost: "client.example.test", FirstParty: true}

	start, err := w.sm.Start(t.Context(), flowengine.StartInput{
		Definition:    w.def,
		Purpose:       domain.FlowDefinitionPurposeLogin,
		Session:       flowengine.SessionRef{ID: authRequestSession, Version: 1},
		AuthRequest:   &flowengine.AuthRequestRef{ID: authRequestID, Client: client},
		UserSchemaURL: defaultSchemaURL,
	})
	require.NoError(t, err)
	assert.Equal(t, &client, start.State.RequestingClient)

	next, err := w.sm.Process(t.Context(), served(w.def), start.State, flowengine.SubmitInput{
		Action: flowengine.ActionSubmit,
		Fields: map[string]any{"email": "alice@example.com"},
	})
	require.NoError(t, err)
	assert.Equal(t, &client, next.State.RequestingClient)
}

// A consent the person already gave for every scope asked skips the step:
// the code is issued for the scopes it granted, and nothing new is
// remembered, since the person answered nothing (ADR 082, amendment of
// 2026-12-02).
func TestAuthRequestFlow_ARememberedConsentSkipsTheStep(t *testing.T) {
	t.Parallel()
	w := newAuthRequestWorld(t)
	w.completed(true)
	remembered := thirdPartyConsent()
	remembered.Remembered, remembered.Granted = true, []string{"user.read", "offline_access"}
	w.requests.EXPECT().Consent(gomock.Any(), forTheRequest(t)).Return(remembered, nil)
	gomock.InOrder(
		w.handsOff(),
		w.requests.EXPECT().Answer(gomock.Any(), gomock.Cond(func(in flowengine.AuthRequestInput) bool {
			return assert.Equal(t, []string{"user.read", "offline_access"}, in.Scopes) &&
				assert.False(t, in.Answered, "a skipped step is no answer to remember")
		})).Return(authRequestAnswer, nil),
	)

	result, err := w.signIn(t)
	require.NoError(t, err)
	requireRedirect(t, result, authRequestAnswer)
	assert.Equal(t, "handoff_01TEST", result.HandoffToken)
	assert.Equal(t, flowengine.ConsentRemembered, result.State.Consent)
}

// A remembered consent that grants none of the scopes still issues the code
// for none, never for the request's.
func TestAuthRequestFlow_ARememberedConsentThatGrantsNothingGrantsNothing(t *testing.T) {
	t.Parallel()
	w := newAuthRequestWorld(t)
	w.completed(true)
	remembered := &flowengine.Consent{Scopes: []string{"offline_access"}, Remembered: true, Granted: []string{}}
	w.requests.EXPECT().Consent(gomock.Any(), forTheRequest(t)).Return(remembered, nil)
	gomock.InOrder(
		w.handsOff(),
		w.requests.EXPECT().Answer(gomock.Any(), gomock.Cond(func(in flowengine.AuthRequestInput) bool {
			return assert.NotNil(t, in.Scopes) && assert.Empty(t, in.Scopes)
		})).Return(authRequestAnswer, nil),
	)

	result, err := w.signIn(t)
	require.NoError(t, err)
	requireRedirect(t, result, authRequestAnswer)
}

// The step starts as the server says the person last answered, not as the
// defaults would tick it.
func TestAuthRequestFlow_TheStepStartsAsThePersonLastAnswered(t *testing.T) {
	t.Parallel()
	w := newAuthRequestWorld(t)
	w.completed(true)
	consent := thirdPartyConsent()
	consent.Selected = []string{"user.write", "offline_access"}
	w.requests.EXPECT().Consent(gomock.Any(), forTheRequest(t)).Return(consent, nil)

	result, err := w.signIn(t)
	require.NoError(t, err)
	require.NotNil(t, result.Step.Consent)
	ticked := []string{}
	for _, scope := range result.Step.Consent.Scopes {
		if scope.Selected {
			ticked = append(ticked, scope.Name)
		}
	}
	assert.Equal(t, []string{"user.write", "offline_access"}, ticked, "user.read and project.read were declined")
}

// The flow keeps the client the consent step showed, by its digest, and
// hands it back with the answer: the answer is remembered only for that
// client (ADR 082, amendment of 2026-12-02).
func TestAuthRequestFlow_TheAnswerNamesTheClientTheStepShowed(t *testing.T) {
	t.Parallel()
	w := newAuthRequestWorld(t)
	w.completed(true).AnyTimes()
	shown := &flowengine.Consent{Client: thirdPartyConsent().Client, Scopes: []string{"offline_access"}, Digest: "digest_shown"}
	w.requests.EXPECT().Consent(gomock.Any(), gomock.Any()).Return(shown, nil).AnyTimes()
	asked, err := w.signIn(t)
	require.NoError(t, err)
	require.Equal(t, domain.FlowStepNameConsent, asked.Step.Name)
	assert.Equal(t, "digest_shown", asked.State.ConsentDigest)

	gomock.InOrder(
		w.handsOff(),
		w.requests.EXPECT().Answer(gomock.Any(), gomock.Cond(func(in flowengine.AuthRequestInput) bool {
			return assert.True(t, in.Answered) && assert.Equal(t, "digest_shown", in.ShownDigest)
		})).Return(authRequestAnswer, nil),
	)
	result, err := w.sm.Process(t.Context(), served(w.def), asked.State, flowengine.SubmitInput{Action: flowengine.ConsentActionAccept})
	require.NoError(t, err)
	requireRedirect(t, result, authRequestAnswer)
}

// A reload of the consent step renders it from state that is not sealed
// again. When the client changed since the step was first shown, the flow
// starts over rather than show one client and answer for another.
func TestAuthRequestFlow_AReloadAfterTheClientChangedStartsOver(t *testing.T) {
	t.Parallel()
	w := newAuthRequestWorld(t)
	w.completed(true).AnyTimes()
	digest := "digest_a"
	w.requests.EXPECT().Consent(gomock.Any(), gomock.Any()).DoAndReturn(
		func(context.Context, flowengine.AuthRequestInput) (*flowengine.Consent, error) {
			return &flowengine.Consent{Client: thirdPartyConsent().Client, Scopes: []string{"offline_access"}, Digest: digest}, nil
		}).AnyTimes()
	asked, err := w.signIn(t)
	require.NoError(t, err)
	require.Equal(t, "digest_a", asked.State.ConsentDigest)

	same := *asked.State
	result, err := w.sm.Render(t.Context(), served(w.def), &same)
	require.NoError(t, err, "a reload of an unchanged client shows the step again")
	require.Equal(t, domain.FlowStepNameConsent, result.Step.Name)

	digest = "digest_b"
	changed := *asked.State
	_, err = w.sm.Render(t.Context(), served(w.def), &changed)
	require.ErrorIs(t, err, domain.ErrFlowRestartRequired())
}
