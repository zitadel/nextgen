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
// narrows after a completed check (ADR 097), never after identifier alone.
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
	w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return("attempt-1", "", nil)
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

func assertAuthoredChooser(t *testing.T, step *flowengine.Step) {
	t.Helper()
	require.Len(t, step.Fields, 1)
	assert.Equal(t, "x-auth-methods#password", step.Fields[0].Name)
	_, hasPasskey := findAction(step.Actions, flowengine.ActionPasskey)
	assert.True(t, hasPasskey)
	_, hasSubmit := findAction(step.Actions, flowengine.ActionSubmit)
	assert.True(t, hasSubmit)
	require.Len(t, step.SSOProviders, 1)
	assert.Equal(t, "google", step.SSOProviders[0].ID)
	assert.Nil(t, step.Challenge)
	assert.Nil(t, step.AutoAction)
	assert.Equal(t, "password.description.sso", step.Texts.DescriptionKey)
}

func TestFlowStateMachine_Process_IdentifierAloneKeepsAuthoredChooser(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	def := credentialChooserDefinition()
	expectDefaultSchema(t, w)
	w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return("attempt-1", "", nil)
	w.authAttemptService.EXPECT().
		SubmitIdentifier(gomock.Any(), gomock.Any()).
		Return("user-passkey", nil)
	w.ssoProviders.EXPECT().
		Resolve(gomock.Any(), testProjectID, []string{"google"}).
		Return([]domain.FlowSSOProvider{{ID: "google", Name: "Google", ConnectionID: "idp-1"}}, nil).
		AnyTimes()
	// Passkey-only enrollment must not leak before a completed check (ADR 097).
	expectEnrollment(w, false, true, nil)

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
	assertAuthoredChooser(t, issued.Step)
}

func TestFlowStateMachine_Process_PasskeyOnlyAfterCheckHidesPasswordAndAutoIssuesChallenge(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	def := credentialChooserDefinition()
	expectEnrollment(w, false, true, nil)
	w.ssoIdentities.EXPECT().LoadParked(gomock.Any(), gomock.Any()).Return(nil, nil)

	state := startAtPassword(t, w, def, "user-passkey")
	w.completedCheck = true
	result, err := w.sm.Render(t.Context(), served(def), state)
	require.NoError(t, err)
	require.Equal(t, "password", result.Step.Name)
	assert.Empty(t, result.Step.Fields, "passkey-only accounts do not see a password field")
	assert.Empty(t, result.Step.SSOProviders)
	_, hasPasskey := findAction(result.Step.Actions, flowengine.ActionPasskey)
	assert.True(t, hasPasskey)
	_, hasSubmit := findAction(result.Step.Actions, flowengine.ActionSubmit)
	assert.False(t, hasSubmit)
	assert.Equal(t, "password.description.passkey", result.Step.Texts.DescriptionKey)
	require.NotNil(t, result.Step.AutoAction)
	assert.Equal(t, flowengine.StepAutoActionPasskey, result.Step.AutoAction.Kind)
	assert.Empty(t, result.Step.AutoAction.ProviderID)
}

func TestFlowStateMachine_Process_PasswordOnlyAfterCheckHidesPasskeyAndProviders(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	def := credentialChooserDefinition()
	expectEnrollment(w, true, false, nil)
	w.ssoIdentities.EXPECT().LoadParked(gomock.Any(), gomock.Any()).Return(nil, nil)

	state := startAtPassword(t, w, def, "user-password")
	w.completedCheck = true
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

func TestFlowStateMachine_Process_PasswordAndPasskeyAfterCheckKeepsBoth(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	def := credentialChooserDefinition()
	expectEnrollment(w, true, true, nil)
	w.ssoIdentities.EXPECT().LoadParked(gomock.Any(), gomock.Any()).Return(nil, nil)

	state := startAtPassword(t, w, def, "user-both")
	w.completedCheck = true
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

func TestFlowStateMachine_Process_PasskeyAndLinkedIdPAfterCheckShowsChooser(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	def := credentialChooserDefinition()
	expectEnrollment(w, false, true, []string{"idp-1"})
	w.ssoIdentities.EXPECT().LoadParked(gomock.Any(), gomock.Any()).Return(nil, nil)

	state := startAtPassword(t, w, def, "user-sso-pk")
	w.completedCheck = true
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

func TestFlowStateMachine_Process_IdPOnlyAfterCheckKeepsSingleProvider(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	def := credentialChooserDefinition()
	expectEnrollment(w, false, false, []string{"idp-1"})
	w.ssoIdentities.EXPECT().LoadParked(gomock.Any(), gomock.Any()).Return(nil, nil)

	state := startAtPassword(t, w, def, "user-sso")
	w.completedCheck = true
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
	w.completedCheck = true
	result, err := w.sm.Render(t.Context(), served(def), state)
	require.NoError(t, err)
	assertAuthoredChooser(t, result.Step)
}

func TestFlowStateMachine_Process_InvitePurposeDoesNotNarrowEnrollment(t *testing.T) {
	t.Parallel()
	show := domain.FlowStepCompleteShow
	def := &domain.FlowDefinition{
		ProjectID:  testProjectID,
		ID:         "def-invite-chooser",
		UserSchema: defaultSchemaURL,
		Purposes: map[domain.FlowDefinitionPurpose]string{
			domain.FlowDefinitionPurposeInvite: "invite-password",
		},
		Steps: []domain.FlowDefinitionStep{
			{
				Name:   "invite-password",
				Fields: []domain.Field{"x-auth-methods#password"},
				Actions: []domain.FlowStepAction{
					{Name: flowengine.ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
					{Name: flowengine.ActionPasskey, Kind: domain.FlowActionKindPasskey},
				},
				SSOProviders: []string{"google"},
				Transitions: map[string]domain.FlowStepTransition{
					flowengine.ActionSubmit: {Target: "done"},
				},
			},
			{Name: "done", Complete: &show},
		},
	}
	w := newFlowTestWorld(t)
	w.completedCheck = true
	expectDefaultSchema(t, w)
	// Bound invitee with IdP/passkey but no password yet must still set one.
	expectEnrollment(w, false, true, []string{"idp-1"})
	w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return("attempt-1", "", nil)
	w.ssoProviders.EXPECT().
		Resolve(gomock.Any(), testProjectID, []string{"google"}).
		Return([]domain.FlowSSOProvider{{ID: "google", Name: "Google", ConnectionID: "idp-1"}}, nil).
		AnyTimes()
	w.ssoIdentities.EXPECT().LoadParked(gomock.Any(), gomock.Any()).Return(nil, nil)

	start, err := w.sm.Start(t.Context(), flowengine.StartInput{
		Definition:    def,
		Purpose:       domain.FlowDefinitionPurposeInvite,
		Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
		UserSchemaURL: defaultSchemaURL,
	})
	require.NoError(t, err)
	start.State.CollectedData.UserID = "user-invited"

	result, err := w.sm.Render(t.Context(), served(def), start.State)
	require.NoError(t, err)
	require.Len(t, result.Step.Fields, 1)
	assert.Equal(t, "x-auth-methods#password", result.Step.Fields[0].Name)
	_, hasSubmit := findAction(result.Step.Actions, flowengine.ActionSubmit)
	assert.True(t, hasSubmit, "invite must keep submit to set the password")
}

