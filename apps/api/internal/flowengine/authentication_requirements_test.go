package flowengine_test

import (
	"testing"
	"time"

	"github.com/ianlancetaylor/jsonschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
)

// POC for #3757: a password sign-in the policy refuses goes to the engine
// step, and the passkey check there completes the flow on the deferred
// terminal step.
func TestAuthenticationRequirementsStep(t *testing.T) {
	t.Parallel()

	const challengeID = "challenge-1"

	w := newFlowTestWorld(t)
	def := loginNoUserNotFoundDefinition()

	w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return("attempt-1", "", nil)
	w.schemaResolver.EXPECT().
		Resolve(gomock.Any(), gomock.Any(), gomock.Any(), defaultSchemaURL, gomock.Any()).
		Return(mustUnmarshal[jsonschema.Schema](t, defaultSchemaContent), nil).
		AnyTimes()
	w.authAttemptService.EXPECT().SubmitIdentifier(gomock.Any(), gomock.Any()).Return("user_alice", nil)
	w.authAttemptService.EXPECT().SubmitPassword(gomock.Any(), gomock.Any()).Return(nil)
	w.ssoIdentities.EXPECT().LoadParked(gomock.Any(), gomock.Any()).Return(nil, nil)
	w.authAttemptService.EXPECT().CompletingMethods(gomock.Any(), testProjectID, "attempt-1").
		Return([]domain.AuthCheckType{domain.AuthCheckTypePasskey}, nil)
	w.authAttemptService.EXPECT().
		IssueChallenge(gomock.Any(), gomock.Any()).
		Return(flowengine.IssuedChallenge{ChallengeID: challengeID, Options: []byte(`{"publicKey":{}}`)}, nil)
	w.authAttemptService.EXPECT().
		VerifyChallenge(gomock.Any(), verifiesChallenge(domain.AuthCheckTypePasskey, nil)).
		Return("user_alice", nil)
	gomock.InOrder(
		w.authAttemptService.EXPECT().Handoff(gomock.Any(), gomock.Any()).
			Return(flowengine.HandoffOutput{}, domain.ErrAuthAttemptUnmetAuthenticationRequirements()),
		w.authAttemptService.EXPECT().Handoff(gomock.Any(), gomock.Any()).
			Return(flowengine.HandoffOutput{Token: "handoff_01TEST", ExpiresAt: time.Unix(1700000060, 0).UTC()}, nil),
	)

	start, err := w.sm.Start(t.Context(), flowengine.StartInput{
		Definition:    def,
		Purpose:       domain.FlowDefinitionPurposeLogin,
		Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
		UserSchemaURL: defaultSchemaURL,
	})
	require.NoError(t, err)

	owed, err := w.sm.Process(t.Context(), served(def), start.State, flowengine.SubmitInput{
		Action: flowengine.ActionSubmit,
		Fields: map[string]any{"email": "alice@example.com", "x-auth-methods#password": "correct-horse-battery-staple"},
	})
	require.NoError(t, err)
	assert.Equal(t, flowengine.AuthenticationRequirementsStep, owed.Step.Name)
	assert.Nil(t, owed.Step.Error)
	assert.Nil(t, owed.Step.Complete)
	assert.Empty(t, owed.HandoffToken)
	assert.Empty(t, owed.Step.Fields)
	require.Len(t, owed.Step.Actions, 1)
	assert.Equal(t, flowengine.ActionPasskey, owed.Step.Actions[0].Name)
	assert.Equal(t, "attempt-1", owed.State.AuthAttemptID)

	// A reload shows the engine step again.
	reloaded, err := w.sm.Render(t.Context(), served(def), owed.State)
	require.NoError(t, err)
	assert.Equal(t, flowengine.AuthenticationRequirementsStep, reloaded.Step.Name)

	issued, err := w.sm.Process(t.Context(), served(def), owed.State, flowengine.SubmitInput{
		Action:    flowengine.ActionPasskey,
		PasskeyRP: &flowengine.PasskeyRP{RPID: "example.com", Origins: []string{"https://example.com"}},
	})
	require.NoError(t, err)
	assert.Equal(t, flowengine.AuthenticationRequirementsStep, issued.Step.Name)

	done, err := w.sm.Process(t.Context(), served(def), issued.State, flowengine.SubmitInput{
		Action:            flowengine.ActionPasskey,
		ChallengeResponse: &flowengine.ChallengeResponse{ChallengeID: challengeID, Proof: []byte(`{}`)},
	})
	require.NoError(t, err)
	assert.Equal(t, "done", done.State.CurrentStep)
	assert.NotNil(t, done.Step.Complete)
	assert.Equal(t, "handoff_01TEST", done.HandoffToken)
}

// POC for #3757: a list of two methods gives a step with both, and the
// password on it completes the flow.
func TestAuthenticationRequirementsStep_TwoMethods(t *testing.T) {
	t.Parallel()

	const challengeID = "challenge-1"

	w := newFlowTestWorld(t)
	def := passkeyLoginDefinition()

	w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return("attempt-1", "", nil)
	w.schemaResolver.EXPECT().
		Resolve(gomock.Any(), gomock.Any(), gomock.Any(), defaultSchemaURL, gomock.Any()).
		Return(mustUnmarshal[jsonschema.Schema](t, defaultSchemaContent), nil).
		AnyTimes()
	w.authAttemptService.EXPECT().
		IssueChallenge(gomock.Any(), gomock.Any()).
		Return(flowengine.IssuedChallenge{ChallengeID: challengeID, Options: []byte(`{"publicKey":{}}`)}, nil)
	w.authAttemptService.EXPECT().
		VerifyChallenge(gomock.Any(), verifiesChallenge(domain.AuthCheckTypePasskey, nil)).
		Return("user_alice", nil)
	w.authAttemptService.EXPECT().CompletingMethods(gomock.Any(), testProjectID, "attempt-1").
		Return([]domain.AuthCheckType{domain.AuthCheckTypePasskey, domain.AuthCheckTypePassword}, nil)
	w.authAttemptService.EXPECT().SubmitPassword(gomock.Any(), gomock.Any()).Return(nil)
	gomock.InOrder(
		w.authAttemptService.EXPECT().Handoff(gomock.Any(), gomock.Any()).
			Return(flowengine.HandoffOutput{}, domain.ErrAuthAttemptUnmetAuthenticationRequirements()),
		w.authAttemptService.EXPECT().Handoff(gomock.Any(), gomock.Any()).
			Return(flowengine.HandoffOutput{Token: "handoff_01TEST", ExpiresAt: time.Unix(1700000060, 0).UTC()}, nil),
	)

	start, err := w.sm.Start(t.Context(), flowengine.StartInput{
		Definition:    def,
		Purpose:       domain.FlowDefinitionPurposeLogin,
		Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
		UserSchemaURL: defaultSchemaURL,
	})
	require.NoError(t, err)
	issued, err := w.sm.Process(t.Context(), served(def), start.State, flowengine.SubmitInput{
		Action:    flowengine.ActionPasskey,
		PasskeyRP: &flowengine.PasskeyRP{RPID: "example.com", Origins: []string{"https://example.com"}},
	})
	require.NoError(t, err)

	// A passkey without user verification: the policy refuses the handoff.
	owed, err := w.sm.Process(t.Context(), served(def), issued.State, flowengine.SubmitInput{
		Action:            flowengine.ActionPasskey,
		ChallengeResponse: &flowengine.ChallengeResponse{ChallengeID: challengeID, Proof: []byte(`{}`)},
	})
	require.NoError(t, err)
	assert.Equal(t, flowengine.AuthenticationRequirementsStep, owed.Step.Name)
	require.Len(t, owed.Step.Fields, 1)
	assert.Equal(t, domain.FlowFieldChallengePassword, owed.Step.Fields[0].Challenge)
	require.Len(t, owed.Step.Actions, 2)
	assert.Equal(t, flowengine.ActionPasskey, owed.Step.Actions[0].Name)
	assert.Equal(t, flowengine.ActionSubmit, owed.Step.Actions[1].Name)

	done, err := w.sm.Process(t.Context(), served(def), owed.State, flowengine.SubmitInput{
		Action: flowengine.ActionSubmit,
		Fields: map[string]any{"x-auth-methods#password": "correct-horse-battery-staple"},
	})
	require.NoError(t, err)
	assert.Equal(t, "done", done.State.CurrentStep)
	assert.Equal(t, "handoff_01TEST", done.HandoffToken)
}

// POC for #3757: a login flow for a signed-in session whose checks do not
// meet the policy starts on the engine step, and its passkey completes the
// flow on the first terminal step.
func TestAuthenticationRequirementsStep_SignedInSession(t *testing.T) {
	t.Parallel()

	const challengeID = "challenge-1"

	w := newFlowTestWorld(t)
	def := loginNoUserNotFoundDefinition()

	w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return("attempt-1", "user_alice", nil)
	w.authAttemptService.EXPECT().Completed(gomock.Any(), testProjectID, "attempt-1").Return(false, nil)
	w.authAttemptService.EXPECT().CompletingMethods(gomock.Any(), testProjectID, "attempt-1").
		Return([]domain.AuthCheckType{domain.AuthCheckTypePasskey}, nil)
	w.schemaResolver.EXPECT().
		Resolve(gomock.Any(), gomock.Any(), gomock.Any(), defaultSchemaURL, gomock.Any()).
		Return(mustUnmarshal[jsonschema.Schema](t, defaultSchemaContent), nil).
		AnyTimes()
	w.authAttemptService.EXPECT().
		IssueChallenge(gomock.Any(), gomock.Any()).
		Return(flowengine.IssuedChallenge{ChallengeID: challengeID, Options: []byte(`{"publicKey":{}}`)}, nil)
	w.authAttemptService.EXPECT().
		VerifyChallenge(gomock.Any(), verifiesChallenge(domain.AuthCheckTypePasskey, nil)).
		Return("user_alice", nil)
	w.authAttemptService.EXPECT().Handoff(gomock.Any(), gomock.Any()).
		Return(flowengine.HandoffOutput{Token: "handoff_01TEST", ExpiresAt: time.Unix(1700000060, 0).UTC()}, nil)

	start, err := w.sm.Start(t.Context(), flowengine.StartInput{
		Definition:    def,
		Purpose:       domain.FlowDefinitionPurposeLogin,
		Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
		UserSchemaURL: defaultSchemaURL,
	})
	require.NoError(t, err)
	assert.Equal(t, flowengine.AuthenticationRequirementsStep, start.Step.Name)
	assert.Empty(t, start.Step.Fields)
	assert.Equal(t, "authentication_requirements.login.verify.title", start.Step.Texts.TitleKey)
	assert.Equal(t, "authentication_requirements.login.verify.description", start.Step.Texts.DescriptionKey)
	require.Len(t, start.Step.Actions, 1)
	assert.Equal(t, flowengine.ActionPasskey, start.Step.Actions[0].Name)
	assert.Equal(t, "user_alice", start.State.CollectedData.UserID)

	issued, err := w.sm.Process(t.Context(), served(def), start.State, flowengine.SubmitInput{
		Action:    flowengine.ActionPasskey,
		PasskeyRP: &flowengine.PasskeyRP{RPID: "example.com", Origins: []string{"https://example.com"}},
	})
	require.NoError(t, err)

	done, err := w.sm.Process(t.Context(), served(def), issued.State, flowengine.SubmitInput{
		Action:            flowengine.ActionPasskey,
		ChallengeResponse: &flowengine.ChallengeResponse{ChallengeID: challengeID, Proof: []byte(`{}`)},
	})
	require.NoError(t, err)
	assert.Equal(t, "done", done.State.CurrentStep)
	assert.Equal(t, "handoff_01TEST", done.HandoffToken)
}

// POC for #3757: a login flow for a signed-in session that meets the policy
// starts on its terminal step and hands nothing off.
func TestAuthenticationRequirementsStep_SignedInSessionMeetsPolicy(t *testing.T) {
	t.Parallel()

	w := newFlowTestWorld(t)
	w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return("attempt-1", "user_alice", nil)
	w.authAttemptService.EXPECT().Completed(gomock.Any(), testProjectID, "attempt-1").Return(true, nil)

	start, err := w.sm.Start(t.Context(), flowengine.StartInput{
		Definition:    loginNoUserNotFoundDefinition(),
		Purpose:       domain.FlowDefinitionPurposeLogin,
		Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
		UserSchemaURL: defaultSchemaURL,
	})
	require.NoError(t, err)
	assert.Equal(t, "done", start.Step.Name)
	assert.Empty(t, start.HandoffToken)
}

// POC for #3757: a signed-in session without a passkey enrolls one on the
// engine step, with the password as the check of the flow.
func TestAuthenticationRequirementsStep_SignedInSessionEnrolls(t *testing.T) {
	t.Parallel()

	register := flowengine.SubmitInput{
		Action:    flowengine.ActionPasskeyRegister,
		Fields:    map[string]any{"x-auth-methods#password": "correct-horse-battery-staple"},
		PasskeyRP: &flowengine.PasskeyRP{RPID: "example.com", Origins: []string{"https://example.com"}},
	}
	start := func(t *testing.T, w *flowTestWorld) (*domain.FlowDefinition, flowengine.StepResult) {
		def := loginNoUserNotFoundDefinition()
		w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return("attempt-1", "user_alice", nil)
		w.authAttemptService.EXPECT().Completed(gomock.Any(), testProjectID, "attempt-1").Return(false, nil)
		w.authAttemptService.EXPECT().CompletingMethods(gomock.Any(), testProjectID, "attempt-1").Return(nil, nil)
		w.schemaResolver.EXPECT().
			Resolve(gomock.Any(), gomock.Any(), gomock.Any(), defaultSchemaURL, gomock.Any()).
			Return(mustUnmarshal[jsonschema.Schema](t, defaultSchemaContent), nil).
			AnyTimes()
		result, err := w.sm.Start(t.Context(), flowengine.StartInput{
			Definition:    def,
			Purpose:       domain.FlowDefinitionPurposeLogin,
			Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
			UserSchemaURL: defaultSchemaURL,
		})
		require.NoError(t, err)
		assert.Equal(t, flowengine.AuthenticationRequirementsStep, result.Step.Name)
		require.Len(t, result.Step.Fields, 1)
		assert.Equal(t, "authentication_requirements.login.enroll.title", result.Step.Texts.TitleKey)
		assert.Equal(t, "authentication_requirements.login.enroll.description", result.Step.Texts.DescriptionKey)
		require.Len(t, result.Step.Actions, 1)
		assert.Equal(t, flowengine.ActionPasskeyRegister, result.Step.Actions[0].Name)
		return def, result
	}

	t.Run("a matching password starts the registration", func(t *testing.T) {
		t.Parallel()
		w := newFlowTestWorld(t)
		def, started := start(t, w)
		gomock.InOrder(
			w.authAttemptService.EXPECT().SubmitPassword(gomock.Any(), gomock.Any()).Times(1),
			w.authAttemptService.EXPECT().IssueChallenge(gomock.Any(), gomock.Any()).
				Return(flowengine.IssuedChallenge{ChallengeID: "reg-1", UserID: "user_alice", Options: []byte(`{}`)}, nil),
		)

		issued, err := w.sm.Process(t.Context(), served(def), started.State, register)
		require.NoError(t, err)
		assert.Equal(t, flowengine.AuthenticationRequirementsStep, issued.Step.Name)
		require.NotNil(t, issued.Step.Challenge)
		assert.Equal(t, flowengine.ChallengeMethodPasskeyRegister, issued.Step.Challenge.Method)
	})

	t.Run("a wrong password stays on the step", func(t *testing.T) {
		t.Parallel()
		w := newFlowTestWorld(t)
		def, started := start(t, w)
		w.authAttemptService.EXPECT().SubmitPassword(gomock.Any(), gomock.Any()).Return(domain.ErrAuthAttemptProofRejected(nil))

		refused, err := w.sm.Process(t.Context(), served(def), started.State, register)
		require.NoError(t, err)
		assert.Equal(t, flowengine.AuthenticationRequirementsStep, refused.Step.Name)
		require.NotNil(t, refused.Step.Error)
		assert.Equal(t, flowengine.StepErrorInvalidCredentials, *refused.Step.Error)
		assert.Nil(t, refused.Step.Challenge)
	})
}

// POC for #3757: under mfa_enabled the login entry step of a flow definition
// without a passkey action gets one, and the passkey on it completes the flow
// with no identifier and no password.
func TestAuthenticationRequirementsStep_PasskeyActionOnEntryStep(t *testing.T) {
	t.Parallel()

	const challengeID = "challenge-1"

	w := newFlowTestWorld(t)
	def := loginNoUserNotFoundDefinition()

	w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return("attempt-1", "", nil).Times(2)
	w.schemaResolver.EXPECT().
		Resolve(gomock.Any(), gomock.Any(), gomock.Any(), defaultSchemaURL, gomock.Any()).
		Return(mustUnmarshal[jsonschema.Schema](t, defaultSchemaContent), nil).
		AnyTimes()
	w.authAttemptService.EXPECT().
		IssueChallenge(gomock.Any(), gomock.Any()).
		Return(flowengine.IssuedChallenge{ChallengeID: challengeID, Options: []byte(`{"publicKey":{}}`)}, nil)
	w.authAttemptService.EXPECT().
		VerifyChallenge(gomock.Any(), verifiesChallenge(domain.AuthCheckTypePasskey, nil)).
		Return("user_alice", nil)
	w.authAttemptService.EXPECT().Handoff(gomock.Any(), gomock.Any()).
		Return(flowengine.HandoffOutput{Token: "handoff_01TEST", ExpiresAt: time.Unix(1700000060, 0).UTC()}, nil)

	in := flowengine.StartInput{
		Definition:    def,
		Purpose:       domain.FlowDefinitionPurposeLogin,
		Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
		UserSchemaURL: defaultSchemaURL,
	}
	plain, err := w.sm.Start(t.Context(), in)
	require.NoError(t, err)
	require.Len(t, plain.Step.Actions, 1)

	in.MFAEnabled = true
	start, err := w.sm.Start(t.Context(), in)
	require.NoError(t, err)
	require.Len(t, start.Step.Actions, 2)
	assert.Equal(t, flowengine.ActionPasskey, start.Step.Actions[1].Name)
	assert.Equal(t, "authentication_requirements.action.passkey", start.Step.Actions[1].TextKey)
	assert.Len(t, def.Steps[0].Actions, 1)

	issued, err := w.sm.Process(t.Context(), served(def), start.State, flowengine.SubmitInput{
		Action:    flowengine.ActionPasskey,
		PasskeyRP: &flowengine.PasskeyRP{RPID: "example.com", Origins: []string{"https://example.com"}},
	})
	require.NoError(t, err)
	assert.Equal(t, "credentials", issued.Step.Name)

	done, err := w.sm.Process(t.Context(), served(def), issued.State, flowengine.SubmitInput{
		Action:            flowengine.ActionPasskey,
		ChallengeResponse: &flowengine.ChallengeResponse{ChallengeID: challengeID, Proof: []byte(`{}`)},
	})
	require.NoError(t, err)
	assert.Equal(t, "done", done.State.CurrentStep)
	assert.Equal(t, "handoff_01TEST", done.HandoffToken)
}
