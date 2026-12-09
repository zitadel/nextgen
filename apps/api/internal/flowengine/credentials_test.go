package flowengine_test

import (
	"testing"

	"github.com/ianlancetaylor/jsonschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
)

// credentialChooserDefinition is identifier → password, with passkey and
// google on the password step — the shape adaptive enrollment filtering
// narrows after the email resolves.
func credentialChooserDefinition() *domain.FlowDefinition {
	show := domain.FlowStepCompleteShow
	return &domain.FlowDefinition{
		ProjectID:  testProjectID,
		ID:         "def-credential-chooser",
		UserSchema: defaultSchemaURL,
		Purposes: map[domain.FlowDefinitionPurpose]string{
			domain.FlowDefinitionPurposeLogin: "identifier",
		},
		Steps: []domain.FlowDefinitionStep{
			{
				Name:   "identifier",
				Fields: []domain.Field{"email"},
				Actions: []domain.FlowStepAction{
					{Name: flowengine.ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
				},
				Transitions: map[string]domain.FlowStepTransition{
					flowengine.ActionSubmit: {Target: "password"},
				},
			},
			{
				Name:   "password",
				Fields: []domain.Field{"x-auth-methods#password"},
				Actions: []domain.FlowStepAction{
					{Name: flowengine.ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
					{Name: flowengine.ActionPasskey, Kind: domain.FlowActionKindPasskey},
				},
				SSOProviders: []string{"google"},
				Transitions: map[string]domain.FlowStepTransition{
					flowengine.ActionSubmit:                     {Target: "done"},
					flowengine.ActionPasskey:                    {Target: "done"},
					domain.FlowImplicitOutcomeSSOAuthenticated:  {Target: "done"},
					domain.FlowImplicitOutcomeUserAlreadyExists: {Target: "password"},
					domain.FlowImplicitOutcomeSSOUserNotFound:   {Target: "password"},
				},
			},
			{Name: "done", Complete: &show},
		},
	}
}

func expectDefaultSchema(t *testing.T, w *flowTestWorld) {
	t.Helper()
	w.schemaResolver.EXPECT().
		Resolve(gomock.Any(), gomock.Any(), gomock.Any(), defaultSchemaURL, gomock.Any()).
		Return(mustUnmarshal[jsonschema.Schema](t, defaultSchemaContent), nil).
		AnyTimes()
}

func expectEnrollment(w *flowTestWorld, password, passkey bool, linked []string) {
	w.enrollment.password = password
	w.enrollment.passkey = passkey
	w.enrollment.linked = linked
}

func startAtPassword(t *testing.T, w *flowTestWorld, def *domain.FlowDefinition, userID string) *flowengine.State {
	t.Helper()
	expectDefaultSchema(t, w)
	w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return("attempt-1", nil)
	w.authAttemptService.EXPECT().
		SubmitIdentifier(gomock.Any(), gomock.Any()).
		Return(userID, nil)
	w.ssoProviders.EXPECT().
		Resolve(gomock.Any(), testProjectID, []string{"google"}).
		Return([]domain.FlowSSOProvider{{ID: "google", Name: "Google", ConnectionID: "idp-1"}}, nil).
		AnyTimes()

	start, err := w.sm.Start(t.Context(), flowengine.StartInput{
		Definition:    def,
		Purpose:       domain.FlowDefinitionPurposeLogin,
		Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
		UserSchemaURL: defaultSchemaURL,
	})
	require.NoError(t, err)

	issued, err := w.sm.Process(t.Context(), served(def), start.State, flowengine.SubmitInput{
		Action:    flowengine.ActionSubmit,
		Fields:    map[string]any{"email": "theo@example.com"},
		PasskeyRP: &flowengine.PasskeyRP{RPID: "example.com", Origins: []string{"https://example.com"}},
	})
	require.NoError(t, err)
	require.Equal(t, "password", issued.Step.Name)
	return issued.State
}

func TestFlowStateMachine_Process_PasskeyOnlyHidesPasswordAndAutoIssuesChallenge(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	def := credentialChooserDefinition()
	expectDefaultSchema(t, w)
	w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return("attempt-1", nil)
	w.authAttemptService.EXPECT().
		SubmitIdentifier(gomock.Any(), gomock.Any()).
		Return("user-passkey", nil)
	w.ssoProviders.EXPECT().
		Resolve(gomock.Any(), testProjectID, []string{"google"}).
		Return([]domain.FlowSSOProvider{{ID: "google", Name: "Google", ConnectionID: "idp-1"}}, nil).
		AnyTimes()
	expectEnrollment(w, false, true, nil)
	w.authAttemptService.EXPECT().
		IssueChallenge(gomock.Any(), gomock.Any()).
		Return(flowengine.IssuedChallenge{ChallengeID: "ch-auto", Options: []byte(`{"publicKey":{}}`)}, nil)

	start, err := w.sm.Start(t.Context(), flowengine.StartInput{
		Definition:    def,
		Purpose:       domain.FlowDefinitionPurposeLogin,
		Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
		UserSchemaURL: defaultSchemaURL,
	})
	require.NoError(t, err)

	issued, err := w.sm.Process(t.Context(), served(def), start.State, flowengine.SubmitInput{
		Action:    flowengine.ActionSubmit,
		Fields:    map[string]any{"email": "theo@example.com"},
		PasskeyRP: &flowengine.PasskeyRP{RPID: "example.com", Origins: []string{"https://example.com"}},
	})
	require.NoError(t, err)
	require.Equal(t, "password", issued.Step.Name)
	assert.Empty(t, issued.Step.Fields, "passkey-only accounts do not see a password field")
	assert.Empty(t, issued.Step.SSOProviders)
	_, hasPasskey := findAction(issued.Step.Actions, flowengine.ActionPasskey)
	assert.True(t, hasPasskey)
	_, hasSubmit := findAction(issued.Step.Actions, flowengine.ActionSubmit)
	assert.False(t, hasSubmit)
	require.NotNil(t, issued.Step.Challenge)
	assert.Equal(t, "ch-auto", issued.Step.Challenge.ChallengeID)
	assert.Equal(t, flowengine.ChallengeMethodPasskey, issued.Step.Challenge.Method)
	assert.Equal(t, "password.description.passkey", issued.Step.Texts.DescriptionKey)
	require.NotNil(t, issued.Step.AutoAction)
	assert.Equal(t, flowengine.StepAutoActionPasskey, issued.Step.AutoAction.Kind)
	assert.Empty(t, issued.Step.AutoAction.ProviderID)
}

func TestFlowStateMachine_Process_PasswordOnlyHidesPasskeyAndProviders(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	def := credentialChooserDefinition()
	expectEnrollment(w, true, false, nil)
	w.ssoIdentities.EXPECT().LoadParked(gomock.Any(), gomock.Any()).Return(nil, nil)

	state := startAtPassword(t, w, def, "user-password")
	result, err := w.sm.Render(t.Context(), served(def), state)
	require.NoError(t, err)
	require.Equal(t, "password", result.Step.Name)
	require.Len(t, result.Step.Fields, 1)
	assert.Equal(t, "x-auth-methods#password", result.Step.Fields[0].Name)
	_, hasPasskey := findAction(result.Step.Actions, flowengine.ActionPasskey)
	assert.False(t, hasPasskey)
	assert.Empty(t, result.Step.SSOProviders)
	assert.Nil(t, result.Step.Challenge)
	assert.Nil(t, result.Step.AutoAction, "password-only is not auto-started")
}

func TestFlowStateMachine_Process_PasswordAndPasskeyKeepsBoth(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	def := credentialChooserDefinition()
	expectEnrollment(w, true, true, nil)
	w.ssoIdentities.EXPECT().LoadParked(gomock.Any(), gomock.Any()).Return(nil, nil)

	state := startAtPassword(t, w, def, "user-both")
	result, err := w.sm.Render(t.Context(), served(def), state)
	require.NoError(t, err)
	require.Len(t, result.Step.Fields, 1)
	_, hasPasskey := findAction(result.Step.Actions, flowengine.ActionPasskey)
	assert.True(t, hasPasskey)
	_, hasSubmit := findAction(result.Step.Actions, flowengine.ActionSubmit)
	assert.True(t, hasSubmit)
	assert.Empty(t, result.Step.SSOProviders)
	assert.Nil(t, result.Step.Challenge, "mixed methods do not auto-start passkey")
	assert.Nil(t, result.Step.AutoAction)
}

func TestFlowStateMachine_Process_PasskeyAndLinkedIdPShowsChooser(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	def := credentialChooserDefinition()
	expectEnrollment(w, false, true, []string{"idp-1"})
	w.ssoIdentities.EXPECT().LoadParked(gomock.Any(), gomock.Any()).Return(nil, nil)

	state := startAtPassword(t, w, def, "user-sso-pk")
	result, err := w.sm.Render(t.Context(), served(def), state)
	require.NoError(t, err)
	assert.Empty(t, result.Step.Fields)
	_, hasPasskey := findAction(result.Step.Actions, flowengine.ActionPasskey)
	assert.True(t, hasPasskey)
	_, hasSubmit := findAction(result.Step.Actions, flowengine.ActionSubmit)
	assert.False(t, hasSubmit)
	require.Len(t, result.Step.SSOProviders, 1)
	assert.Equal(t, "google", result.Step.SSOProviders[0].ID)
	assert.Nil(t, result.Step.Challenge, "passkey+IdP stays a chooser")
	assert.Nil(t, result.Step.AutoAction)
}

func TestFlowStateMachine_Process_IdPOnlyKeepsSingleProvider(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	def := credentialChooserDefinition()
	expectEnrollment(w, false, false, []string{"idp-1"})
	w.ssoIdentities.EXPECT().LoadParked(gomock.Any(), gomock.Any()).Return(nil, nil)

	state := startAtPassword(t, w, def, "user-sso")
	result, err := w.sm.Render(t.Context(), served(def), state)
	require.NoError(t, err)
	assert.Empty(t, result.Step.Fields)
	_, hasPasskey := findAction(result.Step.Actions, flowengine.ActionPasskey)
	assert.False(t, hasPasskey)
	_, hasSubmit := findAction(result.Step.Actions, flowengine.ActionSubmit)
	assert.False(t, hasSubmit)
	require.Len(t, result.Step.SSOProviders, 1)
	assert.Equal(t, "google", result.Step.SSOProviders[0].ID)
	assert.Nil(t, result.Step.Challenge)
	require.NotNil(t, result.Step.AutoAction)
	assert.Equal(t, flowengine.StepAutoActionSSO, result.Step.AutoAction.Kind)
	assert.Equal(t, "google", result.Step.AutoAction.ProviderID)
}

func TestFlowStateMachine_Process_NothingEnrolledKeepsAuthoredChooser(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	def := credentialChooserDefinition()
	// Default enrollment is empty; leave it so the password step stays as authored.
	w.ssoIdentities.EXPECT().LoadParked(gomock.Any(), gomock.Any()).Return(nil, nil)

	state := startAtPassword(t, w, def, "user-empty")
	result, err := w.sm.Render(t.Context(), served(def), state)
	require.NoError(t, err)
	require.Len(t, result.Step.Fields, 1)
	assert.Equal(t, "x-auth-methods#password", result.Step.Fields[0].Name)
	_, hasPasskey := findAction(result.Step.Actions, flowengine.ActionPasskey)
	assert.True(t, hasPasskey)
	_, hasSubmit := findAction(result.Step.Actions, flowengine.ActionSubmit)
	assert.True(t, hasSubmit)
	require.Len(t, result.Step.SSOProviders, 1)
	assert.Equal(t, "google", result.Step.SSOProviders[0].ID)
	assert.Nil(t, result.Step.AutoAction, "authored chooser is not auto-started")
}
