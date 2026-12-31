package flowengine_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ianlancetaylor/jsonschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	cryptomock "github.com/zitadel/nextgen/internal/crypto/mock"
	"github.com/zitadel/nextgen/internal/domain"
	domainmock "github.com/zitadel/nextgen/internal/domain/mock"
	"github.com/zitadel/nextgen/internal/flowengine"
	flowenginemock "github.com/zitadel/nextgen/internal/flowengine/mock"
)

const testProjectID = "proj-1"

func mustUnmarshal[T any](t *testing.T, content string) *T {
	value := new(T)
	err := json.Unmarshal([]byte(content), value)
	require.NoError(t, err)
	return value
}

// defaultSchema covers email/username/given_name/family_name with the
// same shape as the embedded built-in. Inlining it keeps test setup
// self-contained.
const defaultSchemaURL = "https://example.test/user/v1/default.user.schema.json"

const defaultSchemaContent string = `{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"type": "object",
		"x-auth-methods": { "password": { "enabled": true }, "passkey": { "enabled": true } },
		"x-identifier": "email",
		"required": ["email", "username", "given_name", "family_name"],
		"properties": {
			"email":       { "type": "string", "format": "email", "maxLength": 320, "x-unique": "team" },
			"username":    { "type": "string", "minLength": 3, "maxLength": 64, "x-unique": "team" },
			"given_name":  { "type": "string", "minLength": 1, "maxLength": 200 },
			"family_name": { "type": "string", "minLength": 1, "maxLength": 200 }
		}
	}`

func containsFieldName(fields []domain.FlowField, name string) bool {
	for _, f := range fields {
		if f.Name == name {
			return true
		}
	}
	return false
}

// attemptFor matches the input a rotated auth attempt is started with. The
// session id is the load-bearing part: exchange upgrades that session in
// place, so an attempt started without it would strand the sign-in.
func attemptFor(projectID, sessionID string) gomock.Matcher {
	return gomock.Cond(func(in flowengine.CreateAttemptInput) bool {
		if in.ProjectID != projectID {
			return false
		}
		return in.SessionID != nil && *in.SessionID == sessionID
	})
}

// identifiedBy matches an identifier submission against the attempt it lands
// on, the value it carries and the flow's bound schema (every caller starts
// the flow on defaultSchemaURL), so a test pinning rotation cannot pass on a
// call that went to the wrong attempt.
func identifiedBy(attemptID, attribute, value string) gomock.Matcher {
	return gomock.Cond(func(in flowengine.SubmitIdentifierInput) bool {
		return in.AttemptID == attemptID && in.AttributeName == attribute && in.Value == value &&
			in.UserSchemaURL == defaultSchemaURL
	})
}

func findAction(actions []flowengine.StepAction, name string) (flowengine.StepAction, bool) {
	for _, a := range actions {
		if a.Name == name {
			return a, true
		}
	}
	return flowengine.StepAction{}, false
}

// servedDefinition answers every id with one definition, as a request's
// definitions do for a flow that runs on one.
type servedDefinition struct{ def *domain.FlowDefinition }

func (s servedDefinition) Definition(context.Context, string) (*domain.FlowDefinition, error) {
	return s.def, nil
}

func served(def *domain.FlowDefinition) flowengine.Definitions {
	return servedDefinition{def: def}
}

// flowTestWorld is the wiring a flow test exercises: resolver +
// registry + handlers + state machine, sharing the fakes the test
// inspects after a run.
type flowTestWorld struct {
	mock               *gomock.Controller
	hasher             *cryptomock.MockHasher
	authAttemptService *flowenginemock.MockAuthAttemptService
	schemaResolver     *domainmock.MockSchemaResolver
	createUser         *flowenginemock.MockOnSuccessHandler
	ssoProviders       *flowenginemock.MockSSOProviderResolver
	ssoIdentities      *flowenginemock.MockSSOIdentityService
	ssoRedirects       *flowenginemock.MockSSORedirectIssuer
	passwords          *fakePasswordPolicy
	deps               flowengine.Deps
	sm                 *flowengine.Runtime
	// enrollmentNeedsPasskeyCheck is what the attempt answers
	// PasskeyEnrollmentNeedsPasskeyCheck with.
	enrollmentNeedsPasskeyCheck bool
}

// fakePasswordPolicy answers the password length bounds; the zero value is a
// project without a policy.
type fakePasswordPolicy struct {
	minLength, maxLength int
	err                  error
	calls                int
}

func (f *fakePasswordPolicy) PasswordLengthBounds(context.Context, string) (int, int, error) {
	f.calls++
	if f.err != nil {
		return 0, 0, f.err
	}
	if f.maxLength == 0 {
		return f.minLength, domain.MaxPasswordLength, nil
	}
	return f.minLength, f.maxLength, nil
}

func newFlowTestWorld(t *testing.T) *flowTestWorld {
	t.Helper()
	mock := gomock.NewController(t)

	hasher := cryptomock.NewMockHasher(mock)
	hasher.EXPECT().
		Hash(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, s string) (string, error) { return "hashed:" + s, nil }).
		AnyTimes()

	schemaResolver := domainmock.NewMockSchemaResolver(mock)
	schemaStore := domainmock.NewMockJSONSchemaStore(mock)
	authAttemptService := flowenginemock.NewMockAuthAttemptService(mock)
	// Every submission first asks whether its attempt is still usable.
	authAttemptService.EXPECT().Usable(gomock.Any(), gomock.Any(), gomock.Any()).Return(true, nil).AnyTimes()
	world := &flowTestWorld{}
	// Every render of a passkey_register step for a known user asks whether
	// the enrollment waits for a passkey check.
	authAttemptService.EXPECT().PasskeyEnrollmentNeedsPasskeyCheck(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(context.Context, string, string) (bool, error) { return world.enrollmentNeedsPasskeyCheck, nil }).
		AnyTimes()
	createUser := flowenginemock.NewMockOnSuccessHandler(mock)
	ssoProviders := flowenginemock.NewMockSSOProviderResolver(mock)
	ssoIdentities := flowenginemock.NewMockSSOIdentityService(mock)
	ssoRedirects := flowenginemock.NewMockSSORedirectIssuer(mock)
	passwords := &fakePasswordPolicy{}

	resolver := domain.NewSchemaFieldResolver()

	now := func() time.Time { return time.Unix(1700000000, 0).UTC() }

	deps := flowengine.Deps{
		Schemas:       schemaResolver,
		SchemaStore:   schemaStore,
		Fields:        resolver,
		CreateUser:    createUser,
		AuthAttempts:  authAttemptService,
		SSOProviders:  ssoProviders,
		SSOIdentities: ssoIdentities,
		SSORedirects:  ssoRedirects,
		Passwords:     passwords,
		Now:           now,
	}
	sm := flowengine.New(deps)

	*world = flowTestWorld{
		mock:               mock,
		hasher:             hasher,
		schemaResolver:     schemaResolver,
		authAttemptService: authAttemptService,
		createUser:         createUser,
		ssoProviders:       ssoProviders,
		ssoIdentities:      ssoIdentities,
		ssoRedirects:       ssoRedirects,
		passwords:          passwords,
		deps:               deps,
		sm:                 sm,
	}
	return world
}

// loginDefinition builds a single-step login flow: a `credentials`
// step with email (identifier) + password, no on_success, transitioning
// to the `done` terminal on `submit` and to `not_found` on
// `user_not_found`.
func loginDefinition() *domain.FlowDefinition {
	show := domain.FlowStepCompleteShow
	return &domain.FlowDefinition{
		ProjectID:  testProjectID,
		ID:         "def-login",
		UserSchema: defaultSchemaURL,
		Purposes: map[domain.FlowDefinitionPurpose]string{
			domain.FlowDefinitionPurposeLogin: "credentials",
		},
		Steps: []domain.FlowDefinitionStep{
			{
				Name:   "credentials",
				Fields: []domain.Field{"email", "x-auth-methods#password"},
				Actions: []domain.FlowStepAction{
					{Name: flowengine.ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
				},
				Transitions: map[string]domain.FlowStepTransition{
					flowengine.ActionSubmit:                {Target: "done"},
					domain.FlowImplicitOutcomeUserNotFound: {Target: "not_found"},
				},
			},
			{
				Name:     "done",
				Complete: &show,
			},
			{
				Name:     "not_found",
				Complete: &show,
			},
		},
	}
}

// signupDefinition builds a single-step signup flow: a `credentials`
// step with email+password, on_success=create_user, transitioning to
// the `done` terminal on `submit`.
func signupDefinition() *domain.FlowDefinition {
	createUser := domain.FlowOnSuccessCreateUser
	show := domain.FlowStepCompleteShow
	return &domain.FlowDefinition{
		ProjectID:  testProjectID,
		ID:         "def-signup",
		UserSchema: defaultSchemaURL,
		Purposes: map[domain.FlowDefinitionPurpose]string{
			domain.FlowDefinitionPurposeRegister: "credentials",
		},
		Steps: []domain.FlowDefinitionStep{
			{
				Name:      "credentials",
				Fields:    []domain.Field{"email", "x-auth-methods#password"},
				OnSuccess: &createUser,
				Actions: []domain.FlowStepAction{
					{Name: flowengine.ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
				},
				Transitions: map[string]domain.FlowStepTransition{
					flowengine.ActionSubmit: {Target: "done"},
				},
			},
			{
				Name:     "done",
				Complete: &show,
			},
		},
	}
}

func TestFlowStateMachine_Start_RendersInitialStep(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	def := signupDefinition()

	w.schemaResolver.EXPECT().
		Resolve(gomock.Any(), gomock.Any(), gomock.Any(), defaultSchemaURL, gomock.Any()).
		Return(mustUnmarshal[jsonschema.Schema](t, defaultSchemaContent), nil)

	w.authAttemptService.EXPECT().
		Start(gomock.Any(), gomock.Cond(func(in flowengine.CreateAttemptInput) bool {
			// The attempt records the flow, or the exchange's events lose it.
			return in.ProjectID == testProjectID && in.FlowID == "flow_01TEST" && in.SessionID != nil && *in.SessionID == "sess-1"
		})).
		Return("att_01TEST", "", nil).
		Times(1)

	result, err := w.sm.Start(t.Context(), flowengine.StartInput{
		ID:            "flow_01TEST",
		Definition:    def,
		Purpose:       domain.FlowDefinitionPurposeRegister,
		Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
		UserSchemaURL: defaultSchemaURL,
		DeploymentID:  "dep_1",
		ReleaseID:     "rel_1",
		CorrelationID: "chain_1",
	})
	require.NoError(t, err)
	require.NotNil(t, result.Step)
	require.Equal(t, "credentials", result.Step.Name)
	require.Equal(t, "credentials", result.State.CurrentStep)
	assert.Equal(t, "flow_01TEST", result.State.ID)
	assert.Equal(t, testProjectID, result.State.ProjectID)
	assert.Equal(t, defaultSchemaURL, result.State.UserSchemaURL)
	assert.Equal(t, "dep_1", result.State.DeploymentID, "later requests read the deployment the flow started under")
	assert.Equal(t, "rel_1", result.State.ReleaseID, "later requests read the release the flow started under")
	assert.Equal(t, "chain_1", result.State.CorrelationID, "later requests join the flow's chain")
	assert.True(t, containsFieldName(result.Step.Fields, "email"))
	act, ok := findAction(result.Step.Actions, flowengine.ActionSubmit)
	assert.True(t, ok)
	assert.True(t, act.Primary)

	assert.Equal(t, "att_01TEST", result.State.AuthAttemptID)
}

func TestFlowStateMachine_Process_RegistrationHappyPath(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	def := signupDefinition()

	const userID = "user_01TEST"
	const handoffToken = "handoff_01TEST"
	const email = "alice@example.com"
	const password = "correct-horse-battery-staple"

	w.schemaResolver.EXPECT().
		Resolve(gomock.Any(), gomock.Any(), gomock.Any(), defaultSchemaURL, gomock.Any()).
		Return(mustUnmarshal[jsonschema.Schema](t, defaultSchemaContent), nil).
		AnyTimes()
	w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return("att_1", "", nil)
	w.createUser.EXPECT().
		Handle(gomock.Any(), gomock.Cond(func(in flowengine.OnSuccessInput) bool {
			return in.State.CollectedData.UserData["email"] == email &&
				in.State.CollectedData.AuthMethods[domain.AuthMethodPassword] == password
		})).
		Return(flowengine.OnSuccessResult{UserID: userID}, nil)
	w.authAttemptService.EXPECT().
		Handoff(gomock.Any(), gomock.Any()).
		Return(flowengine.HandoffOutput{
			Token:     handoffToken,
			ExpiresAt: time.Unix(1700000060, 0).UTC(),
		}, nil).
		Times(1)
	w.authAttemptService.EXPECT().
		SubmitIdentifier(gomock.Any(), gomock.Cond(func(in flowengine.SubmitIdentifierInput) bool {
			// Register marks the lookup as a sign-up's, which records no
			// failed check when the email is free.
			return in.Value == email && in.Register
		})).
		Return("", domain.ErrAuthAttemptProofRejected(nil)).
		Times(1)
	// Register mode dispatches identifier (the email is x-unique, so it
	// always routes through auth-attempt to emit user_already_exists when
	// the name is taken). It must not dispatch password — create_user
	// establishes the credential per its manifest.
	w.authAttemptService.EXPECT().SubmitPassword(gomock.Any(), gomock.Any()).Times(0)

	start, err := w.sm.Start(t.Context(), flowengine.StartInput{
		Definition:    def,
		Purpose:       domain.FlowDefinitionPurposeRegister,
		Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
		UserSchemaURL: defaultSchemaURL,
	})
	require.NoError(t, err)

	result, err := w.sm.Process(t.Context(), served(def), start.State, flowengine.SubmitInput{
		Action: flowengine.ActionSubmit,
		Fields: map[string]any{
			"email":                   email,
			"x-auth-methods#password": password,
		},
	})
	require.NoError(t, err)
	require.NotNil(t, result.Step)
	require.Equal(t, "done", result.Step.Name)
	if assert.NotNil(t, result.Step.Complete) {
		assert.Equal(t, domain.FlowStepCompleteShow, *result.Step.Complete)
	}

	// create_user pins the user ID and registers them on the attempt so the
	// terminal step can issue a handoff token and auto-sign-in the new user.
	assert.Equal(t, userID, result.State.CollectedData.UserID)
	assert.Equal(t, handoffToken, result.HandoffToken)
}

func TestFlowStateMachine_Process_LoginHappyPath(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)

	const email = "alice@example.com"
	const attemptID = "att_01TEST"
	const userID = "user_alice"
	const handoffToken = "handoff_01TEST"

	w.schemaResolver.EXPECT().
		Resolve(gomock.Any(), gomock.Any(), gomock.Any(), defaultSchemaURL, gomock.Any()).
		Return(mustUnmarshal[jsonschema.Schema](t, defaultSchemaContent), nil).
		AnyTimes()
	w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return(attemptID, "", nil)
	w.authAttemptService.EXPECT().
		SubmitIdentifier(gomock.Any(), gomock.Cond(func(in flowengine.SubmitIdentifierInput) bool {
			return assert.Equal(t, attemptID, in.AttemptID) &&
				assert.Equal(t, "email", in.AttributeName) &&
				assert.Equal(t, email, in.Value) &&
				assert.False(t, in.Register, "a sign-in's lookup is not a sign-up's")
		})).
		Return(userID, nil).
		Times(1)
	w.authAttemptService.EXPECT().
		SubmitPassword(gomock.Any(), gomock.Cond(func(in flowengine.SubmitPasswordInput) bool {
			return in.AttemptID == attemptID
		})).
		Times(1)
	w.authAttemptService.EXPECT().
		Handoff(gomock.Any(), gomock.Cond(func(in flowengine.HandoffInput) bool {
			return in.AttemptID == attemptID
		})).
		Return(flowengine.HandoffOutput{
			Token:     handoffToken,
			ExpiresAt: time.Unix(1700000060, 0).UTC(),
		}, nil).
		Times(1)

	def := loginDefinition()

	start, err := w.sm.Start(t.Context(), flowengine.StartInput{
		Definition:    def,
		Purpose:       domain.FlowDefinitionPurposeLogin,
		Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
		UserSchemaURL: defaultSchemaURL,
	})
	require.NoError(t, err)

	result, err := w.sm.Process(t.Context(), served(def), start.State, flowengine.SubmitInput{
		Action: flowengine.ActionSubmit,
		Fields: map[string]any{
			"email":                   email,
			"x-auth-methods#password": "correct-horse-battery-staple",
		},
	})
	require.NoError(t, err)
	require.NotNil(t, result.Step)
	require.Equal(t, "done", result.Step.Name)

	assert.Equal(t, userID, result.State.CollectedData.UserID)

	assert.Equal(t, handoffToken, result.HandoffToken)
	assert.Equal(t, time.Unix(1700000060, 0).UTC(), result.HandoffTokenExpiresAt)
}

func TestFlowStateMachine_Process_LoginUserNotFound(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	def := loginDefinition()

	w.schemaResolver.EXPECT().
		Resolve(gomock.Any(), gomock.Any(), gomock.Any(), defaultSchemaURL, gomock.Any()).
		Return(mustUnmarshal[jsonschema.Schema](t, defaultSchemaContent), nil).
		AnyTimes()
	w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return("attempt-1", "", nil)
	w.authAttemptService.EXPECT().
		SubmitIdentifier(gomock.Any(), gomock.Any()).
		Return("", domain.ErrAuthAttemptProofRejected(nil))
	// password must not be submitted when identifier is unknown
	w.authAttemptService.EXPECT().SubmitPassword(gomock.Any(), gomock.Any()).Times(0)
	// handoff must not run for an informational terminal reached without an identity
	w.authAttemptService.EXPECT().Handoff(gomock.Any(), gomock.Any()).Times(0)

	start, err := w.sm.Start(t.Context(), flowengine.StartInput{
		Definition:    def,
		Purpose:       domain.FlowDefinitionPurposeLogin,
		Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
		UserSchemaURL: defaultSchemaURL,
	})
	require.NoError(t, err)

	result, err := w.sm.Process(t.Context(), served(def), start.State, flowengine.SubmitInput{
		Action: flowengine.ActionSubmit,
		Fields: map[string]any{
			"email":                   "ghost@example.com",
			"x-auth-methods#password": "irrelevant",
		},
	})
	require.NoError(t, err)
	require.NotNil(t, result.Step)
	require.Equal(t, "not_found", result.Step.Name)

	assert.Empty(t, result.HandoffToken, "informational terminal must not surface a handoff token")
}

func TestFlowStateMachine_Process_LoginInvalidPassword(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)

	const email = "alice@example.com"
	const userID = "user_alice"

	w.schemaResolver.EXPECT().
		Resolve(gomock.Any(), gomock.Any(), gomock.Any(), defaultSchemaURL, gomock.Any()).
		Return(mustUnmarshal[jsonschema.Schema](t, defaultSchemaContent), nil).
		AnyTimes()
	w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return("attempt-1", "", nil)
	w.authAttemptService.EXPECT().
		SubmitIdentifier(gomock.Any(), gomock.Any()).
		Return(userID, nil).
		Times(1)
	w.authAttemptService.EXPECT().
		SubmitPassword(gomock.Any(), gomock.Any()).
		Return(domain.ErrAuthAttemptProofRejected(nil))

	def := loginDefinition()

	start, err := w.sm.Start(t.Context(), flowengine.StartInput{
		Definition:    def,
		Purpose:       domain.FlowDefinitionPurposeLogin,
		Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
		UserSchemaURL: defaultSchemaURL,
	})
	require.NoError(t, err)

	result, err := w.sm.Process(t.Context(), served(def), start.State, flowengine.SubmitInput{
		Action: flowengine.ActionSubmit,
		Fields: map[string]any{
			"email":                   email,
			"x-auth-methods#password": "wrong-password",
		},
	})
	require.NoError(t, err)
	require.NotNil(t, result.Step)
	require.Equal(t, "credentials", result.Step.Name)
	require.NotNil(t, result.Step.Error)
	assert.Equal(t, flowengine.StepErrorInvalidCredentials, *result.Step.Error)
	// The key travels with the rejection that produced it, for the log.
	require.NotNil(t, result.Step.Failure)
	assert.Equal(t, flowengine.StepErrorInvalidCredentials, result.Step.Failure.Key)
	assert.ErrorIs(t, result.Step.Failure.Cause, domain.ErrAuthAttemptProofRejected(nil))
}

// A collision on a step that declares create_user never runs the mutation,
// so the password step after it must verify the existing user's password.
func TestFlowStateMachine_Process_RegisterCollisionVerifiesPassword(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	def := signupDefinition()
	def.Steps[0].Transitions[domain.FlowImplicitOutcomeUserAlreadyExists] = domain.FlowStepTransition{Target: "password"}
	def.Steps = append(def.Steps, domain.FlowDefinitionStep{
		Name:   "password",
		Fields: []domain.Field{"x-auth-methods#password"},
		Actions: []domain.FlowStepAction{
			{Name: flowengine.ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
		},
		Transitions: map[string]domain.FlowStepTransition{
			flowengine.ActionSubmit: {Target: "done"},
		},
	})

	w.schemaResolver.EXPECT().
		Resolve(gomock.Any(), gomock.Any(), gomock.Any(), defaultSchemaURL, gomock.Any()).
		Return(mustUnmarshal[jsonschema.Schema](t, defaultSchemaContent), nil).
		AnyTimes()
	w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return("attempt-1", "", nil)
	w.authAttemptService.EXPECT().
		SubmitIdentifier(gomock.Any(), identifiedBy("attempt-1", "email", "alice@example.com")).
		Return("user_alice", nil)
	w.authAttemptService.EXPECT().
		SubmitPassword(gomock.Any(), gomock.Cond(func(in flowengine.SubmitPasswordInput) bool {
			return in.AttemptID == "attempt-1" && in.Plain == "wrong-password"
		})).
		Return(domain.ErrAuthAttemptProofRejected(nil))
	w.createUser.EXPECT().Handle(gomock.Any(), gomock.Any()).Times(0)
	w.authAttemptService.EXPECT().Handoff(gomock.Any(), gomock.Any()).Times(0)

	start, err := w.sm.Start(t.Context(), flowengine.StartInput{
		Definition:    def,
		Purpose:       domain.FlowDefinitionPurposeRegister,
		Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
		UserSchemaURL: defaultSchemaURL,
	})
	require.NoError(t, err)

	collided, err := w.sm.Process(t.Context(), served(def), start.State, flowengine.SubmitInput{
		Action: flowengine.ActionSubmit,
		Fields: map[string]any{
			"email":                   "alice@example.com",
			"x-auth-methods#password": "attacker-chosen",
		},
	})
	require.NoError(t, err)
	require.Equal(t, "password", collided.State.CurrentStep)
	require.Equal(t, domain.FlowDefinitionPurposeLogin, collided.State.CurrentPurpose)

	result, err := w.sm.Process(t.Context(), served(def), collided.State, flowengine.SubmitInput{
		Action: flowengine.ActionSubmit,
		Fields: map[string]any{"x-auth-methods#password": "wrong-password"},
	})
	require.NoError(t, err)
	require.NotNil(t, result.Step)
	require.Equal(t, "password", result.Step.Name)
	require.NotNil(t, result.Step.Error)
	assert.Equal(t, flowengine.StepErrorInvalidCredentials, *result.Step.Error)
	assert.Empty(t, result.HandoffToken)
}

func TestFlowStateMachine_Process_InvalidActionRejected(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)

	w.schemaResolver.EXPECT().
		Resolve(gomock.Any(), gomock.Any(), gomock.Any(), defaultSchemaURL, gomock.Any()).
		Return(mustUnmarshal[jsonschema.Schema](t, defaultSchemaContent), nil).
		AnyTimes()
	w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return("attempt-1", "", nil)
	// No identifier or on_success expectation: the action is refused before
	// either runs, so no user is created for a submission that fails.

	def := signupDefinition()

	start, err := w.sm.Start(t.Context(), flowengine.StartInput{
		Definition:    def,
		Purpose:       domain.FlowDefinitionPurposeRegister,
		Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
		UserSchemaURL: defaultSchemaURL,
	})
	require.NoError(t, err)

	_, err = w.sm.Process(t.Context(), served(def), start.State, flowengine.SubmitInput{
		Action: "not_declared",
		Fields: map[string]any{
			"email":                   "alice@example.com",
			"x-auth-methods#password": "correct-horse-battery-staple",
		},
	})
	require.ErrorIs(t, err, domain.ErrFlowInvalidAction())
}

// An outcome name, or no name at all, is not an action the step declares,
// so it is refused before the identifier is looked up. Before #1457 it ran
// the identifier challenge and then took the route the engine keeps for
// that outcome, which for sso_authenticated reached the terminal step
// without any factor proven.
func TestFlowStateMachine_Process_UndeclaredActionRefusedBeforeIdentifierLookup(t *testing.T) {
	t.Parallel()
	ssoLogin := func() *domain.FlowDefinition {
		def := loginRegisterFlipDefinition()
		def.Steps[0].SSOProviders = []string{"google"}
		def.Steps[0].Transitions[domain.FlowImplicitOutcomeSSOAuthenticated] = domain.FlowStepTransition{Target: "done"}
		return def
	}
	tests := []struct {
		name   string
		def    func() *domain.FlowDefinition
		action string
	}{
		{name: "sso_authenticated", def: ssoLogin, action: domain.FlowImplicitOutcomeSSOAuthenticated},
		{name: "user_not_found", def: loginRegisterFlipDefinition, action: domain.FlowImplicitOutcomeUserNotFound},
		{name: "empty action", def: loginRegisterFlipDefinition, action: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := newFlowTestWorld(t)
			def := tt.def()
			w.schemaResolver.EXPECT().
				Resolve(gomock.Any(), gomock.Any(), gomock.Any(), defaultSchemaURL, gomock.Any()).
				Return(mustUnmarshal[jsonschema.Schema](t, defaultSchemaContent), nil).
				AnyTimes()
			w.ssoProviders.EXPECT().
				Resolve(gomock.Any(), gomock.Any(), gomock.Any()).
				Return([]domain.FlowSSOProvider{{ID: "google", Name: "Google"}}, nil).
				AnyTimes()
			w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return("attempt-1", "", nil)
			// No SubmitIdentifier or Handoff expectation: the controller
			// fails the test on either call.

			start, err := w.sm.Start(t.Context(), flowengine.StartInput{
				Definition:    def,
				Purpose:       domain.FlowDefinitionPurposeLogin,
				Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
				UserSchemaURL: defaultSchemaURL,
			})
			require.NoError(t, err)

			_, err = w.sm.Process(t.Context(), served(def), start.State, flowengine.SubmitInput{
				Action: tt.action,
				Fields: map[string]any{"email": "alice@example.com"},
			})
			require.ErrorIs(t, err, domain.ErrFlowInvalidAction())
		})
	}
}

// A submission to a flow whose attempt expired or was handed off restarts
// the flow before the step runs. The definition is read first, and a failed
// read of the attempt is the submission's error.
func TestFlowStateMachine_Process_DeadAttemptRestartsFlow(t *testing.T) {
	t.Parallel()
	readFailed := errors.New("read failed")
	for _, tc := range []struct {
		name    string
		usable  bool
		readErr error
		want    error
	}{
		{name: "dead attempt", want: domain.ErrFlowRestartRequired()},
		{name: "read fails", readErr: readFailed, want: readFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			def := signupDefinition()
			defs := &definitionsByID{defs: map[string]*domain.FlowDefinition{def.ID: def}}
			attempts := flowenginemock.NewMockAuthAttemptService(gomock.NewController(t))
			attempts.EXPECT().Usable(gomock.Any(), testProjectID, "att-1").DoAndReturn(func(context.Context, string, string) (bool, error) {
				assert.Equal(t, []string{def.ID}, defs.asked, "the definition is read before the attempt")
				return tc.usable, tc.readErr
			})
			// No other expectation: the controller fails the test on any call
			// the step would make.
			sm := flowengine.New(flowengine.Deps{AuthAttempts: attempts})

			state := &flowengine.State{
				ID:           "flow-1",
				ProjectID:    testProjectID,
				DefinitionID: def.ID, CurrentStep: "credentials",
				AuthAttemptID: "att-1",
			}
			_, err := sm.Process(t.Context(), defs, state, flowengine.SubmitInput{Action: flowengine.ActionSubmit})
			require.ErrorIs(t, err, tc.want)
		})
	}
}

// ---- CurrentPurpose + outcome flip ----

func TestFlowStateMachine_Start_InitializesCurrentPurpose(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		purpose domain.FlowDefinitionPurpose
	}{
		{"login", domain.FlowDefinitionPurposeLogin},
		{"register", domain.FlowDefinitionPurposeRegister},
		{"recovery", domain.FlowDefinitionPurposeRecovery},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := newFlowTestWorld(t)
			def := signupDefinition()

			w.schemaResolver.EXPECT().
				Resolve(gomock.Any(), gomock.Any(), gomock.Any(), defaultSchemaURL, gomock.Any()).
				Return(mustUnmarshal[jsonschema.Schema](t, defaultSchemaContent), nil).
				AnyTimes()
			w.authAttemptService.EXPECT().Start(gomock.Any(), gomock.Any()).Return("attempt-1", "", nil)

			// signupDefinition only declares Register; register the other purposes
			// so Start can resolve an entry step.
			def.Purposes[domain.FlowDefinitionPurposeLogin] = "credentials"
			def.Purposes[domain.FlowDefinitionPurposeRecovery] = "credentials"

			result, err := w.sm.Start(t.Context(), flowengine.StartInput{
				Definition:    def,
				Purpose:       tc.purpose,
				Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
				UserSchemaURL: defaultSchemaURL,
			})
			require.NoError(t, err)
			assert.Equal(t, tc.purpose, result.State.Purpose)
			assert.Equal(t, tc.purpose, result.State.CurrentPurpose)
		})
	}
}

func TestFlowState_JSONRoundTrip_PreservesCurrentPurpose(t *testing.T) {
	t.Parallel()
	state := flowengine.State{
		ID:             "flow-1",
		ProjectID:      "proj-1",
		DefinitionID:   "def-1",
		Purpose:        domain.FlowDefinitionPurposeLogin,
		CurrentPurpose: domain.FlowDefinitionPurposeRegister,
		CurrentStep:    "credentials",
	}
	payload, err := json.Marshal(state)
	require.NoError(t, err)

	var decoded flowengine.State
	require.NoError(t, json.Unmarshal(payload, &decoded))
	assert.Equal(t, domain.FlowDefinitionPurposeLogin, decoded.Purpose)
	assert.Equal(t, domain.FlowDefinitionPurposeRegister, decoded.CurrentPurpose)
}

func TestFlowState_JSONRoundTrip_PivotPushPopPreservesCurrentPurpose(t *testing.T) {
	t.Parallel()
	parent := flowengine.Progress{
		DefinitionID:   "def-parent",
		Purpose:        domain.FlowDefinitionPurposeLogin,
		CurrentPurpose: domain.FlowDefinitionPurposeRegister,
		CurrentStep:    "parent-step",
	}
	state := flowengine.State{
		ID:             "flow-1",
		ProjectID:      "proj-1",
		DefinitionID:   "def-child",
		Purpose:        domain.FlowDefinitionPurposeLogin,
		CurrentPurpose: domain.FlowDefinitionPurposeLogin,
		CurrentStep:    "child-step",
		PivotStack:     []flowengine.Progress{parent},
	}

	payload, err := json.Marshal(state)
	require.NoError(t, err)
	var decoded flowengine.State
	require.NoError(t, json.Unmarshal(payload, &decoded))

	require.Len(t, decoded.PivotStack, 1)
	assert.Equal(t, domain.FlowDefinitionPurposeRegister, decoded.PivotStack[0].CurrentPurpose)
	assert.Equal(t, domain.FlowDefinitionPurposeLogin, decoded.CurrentPurpose)
}

// ---- Dispatch worked examples ----

// multiStepSignupDefinition is worked example A.
func multiStepSignupDefinition() *domain.FlowDefinition {
	createUser := domain.FlowOnSuccessCreateUser
	show := domain.FlowStepCompleteShow
	return &domain.FlowDefinition{
		ProjectID:  testProjectID,
		ID:         "def-multi-signup",
		UserSchema: defaultSchemaURL,
		Purposes: map[domain.FlowDefinitionPurpose]string{
			domain.FlowDefinitionPurposeRegister: "profile",
		},
		Steps: []domain.FlowDefinitionStep{
			{
				Name:   "profile",
				Fields: []domain.Field{"email"},
				Actions: []domain.FlowStepAction{
					{Name: flowengine.ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
				},
				Transitions: map[string]domain.FlowStepTransition{
					flowengine.ActionSubmit:                     {Target: "set-password"},
					domain.FlowImplicitOutcomeUserAlreadyExists: {Target: "done"},
				},
			},
			{
				Name:   "set-password",
				Fields: []domain.Field{"x-auth-methods#password"},
				Actions: []domain.FlowStepAction{
					{Name: flowengine.ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
				},
				Transitions: map[string]domain.FlowStepTransition{
					flowengine.ActionSubmit: {Target: "create"},
				},
			},
			{
				Name:      "create",
				OnSuccess: &createUser,
				Actions: []domain.FlowStepAction{
					{Name: flowengine.ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
				},
				Transitions: map[string]domain.FlowStepTransition{
					flowengine.ActionSubmit: {Target: "done"},
				},
			},
			{Name: "done", Complete: &show},
		},
	}
}

// findBackAction returns the engine-injected back action on a rendered
// step, or nil if it isn't present. Tests key on kind, not name — the
// contract is kind-driven.
func findBackAction(step *flowengine.Step) *flowengine.StepAction {
	if step == nil {
		return nil
	}
	for i, a := range step.Actions {
		if a.Kind == domain.FlowActionKindBack {
			return &step.Actions[i]
		}
	}
	return nil
}

func findFieldByName(fields []domain.FlowField, name string) *domain.FlowField {
	for i, f := range fields {
		if f.Name == name {
			return &fields[i]
		}
	}
	return nil
}

// loginRegisterFlipDefinition mirrors the shape of the default flow:
// unknown email on the identifier step routes to a non-terminal
// register step, so the login→register purpose flip can be exercised
// (and reverted by back).
func loginRegisterFlipDefinition() *domain.FlowDefinition {
	show := domain.FlowStepCompleteShow
	return &domain.FlowDefinition{
		ProjectID:  testProjectID,
		ID:         "def-login-register-flip",
		UserSchema: defaultSchemaURL,
		Purposes: map[domain.FlowDefinitionPurpose]string{
			domain.FlowDefinitionPurposeLogin:    "identifier",
			domain.FlowDefinitionPurposeRegister: "register",
		},
		Steps: []domain.FlowDefinitionStep{
			{
				Name:   "identifier",
				Fields: []domain.Field{"email"},
				Actions: []domain.FlowStepAction{
					{Name: flowengine.ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
				},
				Transitions: map[string]domain.FlowStepTransition{
					flowengine.ActionSubmit:                {Target: "password"},
					domain.FlowImplicitOutcomeUserNotFound: {Target: "register"},
				},
			},
			{
				Name:   "password",
				Fields: []domain.Field{"x-auth-methods#password"},
				Actions: []domain.FlowStepAction{
					{Name: flowengine.ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
				},
				Transitions: map[string]domain.FlowStepTransition{
					flowengine.ActionSubmit: {Target: "done"},
				},
			},
			{
				Name:   "register",
				Fields: []domain.Field{"email"},
				Actions: []domain.FlowStepAction{
					{Name: flowengine.ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
				},
				Transitions: map[string]domain.FlowStepTransition{
					flowengine.ActionSubmit: {Target: "done"},
				},
			},
			{Name: "done", Complete: &show},
		},
	}
}

// TestFlowStepErrorContract sweeps every value the engine can emit as
// `step.Error` and pins the client contract: a localizable `error.*`
// text key. The scenario tests above prove each value is emitted where
// expected; this gate is what fails when a new emission value (a
// step-error const, an implicit outcome without its own key, a
// validation rule) breaks the dialect /login localizes.
func TestFlowStepErrorContract(t *testing.T) {
	t.Parallel()

	stepErrorConsts := []string{
		flowengine.StepErrorInvalidCredentials,
		flowengine.StepErrorPasskeyInvalid,
		flowengine.StepErrorPasskeyRegistrationInvalid,
		flowengine.StepErrorSSOCreationDisabled,
		flowengine.StepErrorSSOUnavailable,
		flowengine.StepErrorSSOCancelled,
		flowengine.StepErrorSSOFailed,
		flowengine.StepErrorSSOVerifiedUniqueValueChanged,
		flowengine.StepErrorSSOUserInvalid,
		flowengine.StepErrorSSOUserCannotBeCreated,
		flowengine.StepErrorUserAlreadyExists,
		flowengine.StepErrorUserNotFound,
		flowengine.StepErrorSSOUserNotFound,
		flowengine.StepErrorOutcomeUnhandled,
		flowengine.StepErrorSignInFirst,
	}
	for _, key := range stepErrorConsts {
		assert.True(t, strings.HasPrefix(key, "error."), "step-error const %q must honor the contract", key)
	}

	challenges := []domain.FlowFieldChallenge{
		domain.FlowFieldChallengeNone,
		domain.FlowFieldChallengeIdentifier,
		domain.FlowFieldChallengePassword,
		domain.FlowFieldChallengePasskey,
		domain.FlowFieldChallengeMagicLink,
		domain.FlowFieldChallengeSSO,
		domain.FlowFieldChallengeOTP,
	}
	for _, challenge := range challenges {
		for _, outcome := range domain.ImplicitOutcomesForChallenge(challenge) {
			assert.NotEqual(t, flowengine.StepErrorOutcomeUnhandled, flowengine.UnwiredOutcomeError(outcome),
				"implicit outcome %q of challenge %q needs its own step error key", outcome, challenge)
		}
	}
	assert.Equal(t, flowengine.StepErrorOutcomeUnhandled, flowengine.UnwiredOutcomeError("some_new_outcome"))

	rules := []domain.FlowFieldValidationRule{
		domain.FlowFieldValidationRuleRequired,
		domain.FlowFieldValidationRuleFormat,
		domain.FlowFieldValidationRuleMinLength,
		domain.FlowFieldValidationRuleMaxLength,
		domain.FlowFieldValidationRuleUnknown,
	}
	// Field names are tenant-controlled and used verbatim in the key —
	// the credential shape is the adversarial case.
	for _, field := range []string{"email", "x-auth-methods#password"} {
		for _, rule := range rules {
			key := domain.FlowFieldValidationError{Field: field, Rule: rule}.TextKey()
			assert.True(t, strings.HasPrefix(key, "error."),
				"validation key %q (field %q, rule %q) must honor the contract", key, field, rule)
		}
	}
}

// purposeNavDefinition mirrors the shipped default-login shape: separate
// login and register entry steps joined by navigate-kind actions whose
// transitions declare a local purpose (the ADR 026 amendment). "register"
// on the identifier step re-purposes to register; "sign_in" on the
// register step re-purposes back to login.
func purposeNavDefinition() *domain.FlowDefinition {
	createUser := domain.FlowOnSuccessCreateUser
	show := domain.FlowStepCompleteShow
	login := domain.FlowDefinitionPurposeLogin
	register := domain.FlowDefinitionPurposeRegister
	return &domain.FlowDefinition{
		ProjectID:  testProjectID,
		ID:         "def-purpose-nav",
		UserSchema: defaultSchemaURL,
		Purposes: map[domain.FlowDefinitionPurpose]string{
			login:    "identifier",
			register: "register",
		},
		Steps: []domain.FlowDefinitionStep{
			{
				Name:   "identifier",
				Fields: []domain.Field{"email"},
				Actions: []domain.FlowStepAction{
					{Name: flowengine.ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
					{Name: flowengine.ActionPasskey, Kind: domain.FlowActionKindPasskey},
					{Name: "register", Kind: domain.FlowActionKindNavigate},
				},
				Transitions: map[string]domain.FlowStepTransition{
					flowengine.ActionSubmit:                {Target: "password"},
					flowengine.ActionPasskey:               {Target: "done"},
					"register":                             {Target: "register", Purpose: &register},
					domain.FlowImplicitOutcomeUserNotFound: {Target: "register"},
				},
			},
			{
				// The password step offers passkey too, as
				// default-login.json does: "sign in with a passkey" stays
				// reachable for a user who cannot recall their password.
				Name:   "password",
				Fields: []domain.Field{"x-auth-methods#password"},
				Actions: []domain.FlowStepAction{
					{Name: flowengine.ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
					{Name: flowengine.ActionPasskey, Kind: domain.FlowActionKindPasskey},
				},
				Transitions: map[string]domain.FlowStepTransition{
					flowengine.ActionSubmit:  {Target: "done"},
					flowengine.ActionPasskey: {Target: "done"},
				},
			},
			{
				Name:   "register",
				Fields: []domain.Field{"email"},
				Actions: []domain.FlowStepAction{
					{Name: flowengine.ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
					{Name: "sign_in", Kind: domain.FlowActionKindNavigate},
				},
				Transitions: map[string]domain.FlowStepTransition{
					flowengine.ActionSubmit: {Target: "register-password"},
					"sign_in":               {Target: "identifier", Purpose: &login},
					domain.FlowImplicitOutcomeUserAlreadyExists: {Target: "password"},
				},
			},
			{
				Name:      "register-password",
				Fields:    []domain.Field{"x-auth-methods#password"},
				OnSuccess: &createUser,
				Actions: []domain.FlowStepAction{
					{Name: flowengine.ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
				},
				Transitions: map[string]domain.FlowStepTransition{
					flowengine.ActionSubmit: {Target: "done"},
				},
			},
			{Name: "done", Complete: &show},
		},
	}
}

// sessionFlowDefinition is a sign-in for a signed-in session: its entry step
// takes the password, enrolls a passkey next to it, skips to the end, or
// leads to an identifier step.
func sessionFlowDefinition() *domain.FlowDefinition {
	show := domain.FlowStepCompleteShow
	return &domain.FlowDefinition{
		ProjectID:  testProjectID,
		ID:         "def-session",
		UserSchema: defaultSchemaURL,
		Purposes: map[domain.FlowDefinitionPurpose]string{
			domain.FlowDefinitionPurposeLogin:    "verify",
			domain.FlowDefinitionPurposeRegister: "verify",
		},
		Steps: []domain.FlowDefinitionStep{
			{
				Name:   "verify",
				Fields: []domain.Field{"x-auth-methods#password"},
				Actions: []domain.FlowStepAction{
					{Name: flowengine.ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
					{Name: flowengine.ActionPasskeyRegister, Kind: domain.FlowActionKindPasskeyRegister},
					{Name: "skip", Kind: domain.FlowActionKindNavigate},
					{Name: "identify", Kind: domain.FlowActionKindNavigate},
				},
				Transitions: map[string]domain.FlowStepTransition{
					flowengine.ActionSubmit:          {Target: "done"},
					flowengine.ActionPasskeyRegister: {Target: "done"},
					"skip":                           {Target: "done"},
					"identify":                       {Target: "identify"},
				},
			},
			{
				Name:   "identify",
				Fields: []domain.Field{"email"},
				Actions: []domain.FlowStepAction{
					{Name: flowengine.ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
				},
				Transitions: map[string]domain.FlowStepTransition{
					flowengine.ActionSubmit: {Target: "verify"},
				},
			},
			{Name: "done", Complete: &show},
		},
	}
}

// startSessionFlow starts sessionFlowDefinition for a session of userID on
// attemptID, for the login purpose.
func startSessionFlow(t *testing.T, w *flowTestWorld, attemptID, userID string) *flowengine.State {
	t.Helper()
	return startSessionFlowFor(t, w, domain.FlowDefinitionPurposeLogin, attemptID, userID)
}

// startSessionFlowFor starts sessionFlowDefinition for a session of userID on
// attemptID, for purpose.
func startSessionFlowFor(t *testing.T, w *flowTestWorld, purpose domain.FlowDefinitionPurpose, attemptID, userID string) *flowengine.State {
	t.Helper()
	w.schemaResolver.EXPECT().
		Resolve(gomock.Any(), gomock.Any(), gomock.Any(), defaultSchemaURL, gomock.Any()).
		Return(mustUnmarshal[jsonschema.Schema](t, defaultSchemaContent), nil).
		AnyTimes()
	// The attempt reports the session's user only for the flow's schema.
	w.authAttemptService.EXPECT().
		Start(gomock.Any(), gomock.Cond(func(in flowengine.CreateAttemptInput) bool {
			return in.UserSchemaURL == defaultSchemaURL && in.SessionID != nil && *in.SessionID == "sess-1"
		})).
		Return(attemptID, userID, nil).
		Times(1)
	start, err := w.sm.Start(t.Context(), flowengine.StartInput{
		Definition:    sessionFlowDefinition(),
		Purpose:       purpose,
		Session:       flowengine.SessionRef{ID: "sess-1", Version: 1},
		UserSchemaURL: defaultSchemaURL,
	})
	require.NoError(t, err)
	// The session's checks do not sign the flow in: only a check in the flow
	// makes the session's user the flow's user.
	assert.Empty(t, start.State.CollectedData.UserID)
	assert.Equal(t, userID, start.State.SessionUserID)
	return start.State
}

// A step does not offer passkey_register to a user whose enrollment waits for
// a passkey check with user verification: it could only be refused (ADR 097
// §4.3, rule 1).
func TestFlowStateMachine_Render_PasskeyRegisterWaitsForAPasskeyCheck(t *testing.T) {
	t.Parallel()
	for name, needsCheck := range map[string]bool{"offered": false, "hidden": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newFlowTestWorld(t)
			state := startSessionFlow(t, w, "att_01TEST", "user_alice")
			state.CollectedData.UserID = "user_alice"
			w.enrollmentNeedsPasskeyCheck = needsCheck
			w.ssoIdentities.EXPECT().LoadParked(gomock.Any(), gomock.Any()).Return(nil, nil)

			result, err := w.sm.Render(t.Context(), served(sessionFlowDefinition()), state)
			require.NoError(t, err)
			_, offered := findAction(result.Step.Actions, flowengine.ActionPasskeyRegister)
			assert.Equal(t, !needsCheck, offered)
			_, ok := findAction(result.Step.Actions, flowengine.ActionSubmit)
			assert.True(t, ok, "the step's other actions stay")
		})
	}
}

// A flow for a signed-in session checks the password against the session's
// user, with no identifier step before it, and hands off.
func TestFlowStateMachine_SessionFlow_PasswordSignsInTheSessionUser(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	const attemptID = "att_01TEST"
	const userID = "user_alice"
	state := startSessionFlow(t, w, attemptID, userID)

	w.authAttemptService.EXPECT().
		SubmitPassword(gomock.Any(), gomock.Cond(func(in flowengine.SubmitPasswordInput) bool {
			return in.AttemptID == attemptID
		})).
		Times(1)
	w.authAttemptService.EXPECT().
		Handoff(gomock.Any(), gomock.Any()).
		Return(flowengine.HandoffOutput{Token: "handoff_01TEST", ExpiresAt: time.Unix(1700000060, 0).UTC()}, nil).
		Times(1)

	result, err := w.sm.Process(t.Context(), served(sessionFlowDefinition()), state, flowengine.SubmitInput{
		Action: flowengine.ActionSubmit,
		Fields: map[string]any{"x-auth-methods#password": "correct-horse-battery-staple"},
	})
	require.NoError(t, err)
	assert.Equal(t, "done", result.Step.Name)
	assert.Equal(t, "handoff_01TEST", result.HandoffToken)
	assert.Equal(t, userID, result.State.CollectedData.UserID)
}

// A flow for a signed-in session that reaches its end without a check in the
// flow hands nothing off: the session's own checks are no new sign-in.
func TestFlowStateMachine_SessionFlow_EndWithoutCheckHandsNothingOff(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	state := startSessionFlow(t, w, "att_01TEST", "user_alice")
	w.authAttemptService.EXPECT().Handoff(gomock.Any(), gomock.Any()).Times(0)

	result, err := w.sm.Process(t.Context(), served(sessionFlowDefinition()), state, flowengine.SubmitInput{Action: "skip"})
	require.NoError(t, err)
	assert.Equal(t, "done", result.Step.Name)
	assert.Empty(t, result.HandoffToken)
}

// Navigating to an identifier step before any check keeps the attempt: the
// flow holds no user it would have to drop.
func TestFlowStateMachine_SessionFlow_NavigationKeepsTheAttempt(t *testing.T) {
	t.Parallel()
	w := newFlowTestWorld(t)
	const attemptID = "att_01TEST"
	state := startSessionFlow(t, w, attemptID, "user_alice")

	result, err := w.sm.Process(t.Context(), served(sessionFlowDefinition()), state, flowengine.SubmitInput{Action: "identify"})
	require.NoError(t, err)
	assert.Equal(t, "identify", result.Step.Name)
	assert.Equal(t, attemptID, result.State.AuthAttemptID, "no new attempt")
	assert.Equal(t, "user_alice", result.State.SessionUserID)
}

// A registration on a step that asks for the password checks that password
// before it asks for the ceremony: an unchecked password proves nothing.
func TestFlowStateMachine_SessionFlow_PasskeyRegisterChecksThePasswordOnItsStep(t *testing.T) {
	t.Parallel()
	const attemptID = "att_01TEST"
	const userID = "user_alice"
	register := flowengine.SubmitInput{
		Action:    flowengine.ActionPasskeyRegister,
		Fields:    map[string]any{"x-auth-methods#password": "correct-horse-battery-staple"},
		PasskeyRP: &flowengine.PasskeyRP{RPID: "example.com", Origins: []string{"https://example.com"}},
	}

	t.Run("a matching password lets the registration start", func(t *testing.T) {
		t.Parallel()
		w := newFlowTestWorld(t)
		state := startSessionFlow(t, w, attemptID, userID)
		gomock.InOrder(
			w.authAttemptService.EXPECT().SubmitPassword(gomock.Any(), gomock.Any()).Times(1),
			w.authAttemptService.EXPECT().
				IssueChallenge(gomock.Any(), issuesChallenge(func(_ flowengine.IssueChallengeInput, params flowengine.PasskeyRegistrationChallengeParams) bool {
					return params.UserID == userID
				})).
				Return(flowengine.IssuedChallenge{ChallengeID: "reg-1", UserID: userID, Options: []byte(`{}`)}, nil),
		)

		issued, err := w.sm.Process(t.Context(), served(sessionFlowDefinition()), state, register)
		require.NoError(t, err)
		require.NotNil(t, issued.Step.Challenge)
		assert.Equal(t, flowengine.ChallengeMethodPasskeyRegister, issued.Step.Challenge.Method)
		assert.Equal(t, userID, issued.State.CollectedData.UserID)
		assert.NotContains(t, issued.State.CollectedData.AuthMethods, domain.AuthMethodPassword, "a checked password is not kept")
	})

	t.Run("a wrong password asks for no ceremony", func(t *testing.T) {
		t.Parallel()
		w := newFlowTestWorld(t)
		state := startSessionFlow(t, w, attemptID, userID)
		w.authAttemptService.EXPECT().SubmitPassword(gomock.Any(), gomock.Any()).Return(domain.ErrAuthAttemptProofRejected(nil))
		w.authAttemptService.EXPECT().IssueChallenge(gomock.Any(), gomock.Any()).Times(0)

		refused, err := w.sm.Process(t.Context(), served(sessionFlowDefinition()), state, register)
		require.NoError(t, err)
		require.NotNil(t, refused.Step.Error)
		assert.Equal(t, flowengine.StepErrorInvalidCredentials, *refused.Step.Error)
		assert.Nil(t, refused.Step.Challenge)
		assert.Empty(t, refused.State.CollectedData.UserID)
	})

	t.Run("without a user the registration is provisional", func(t *testing.T) {
		t.Parallel()
		w := newFlowTestWorld(t)
		state := startSessionFlow(t, w, attemptID, "")
		w.authAttemptService.EXPECT().SubmitPassword(gomock.Any(), gomock.Any()).Times(0)
		w.authAttemptService.EXPECT().
			IssueChallenge(gomock.Any(), issuesChallenge(func(_ flowengine.IssueChallengeInput, params flowengine.PasskeyRegistrationChallengeParams) bool {
				return params.UserID == ""
			})).
			Return(flowengine.IssuedChallenge{ChallengeID: "reg-1", UserID: "user_new", Options: []byte(`{}`), Provisional: true}, nil)

		issued, err := w.sm.Process(t.Context(), served(sessionFlowDefinition()), state, register)
		require.NoError(t, err)
		assert.Nil(t, issued.Step.Error)
		require.NotNil(t, issued.Step.Challenge)
		assert.True(t, issued.State.PendingChallenge.Provisional)
	})

	// The provisional user of a rejected ceremony does not exist: the retry
	// is provisional again and checks no password against it.
	t.Run("a retry after a rejected provisional registration is provisional again", func(t *testing.T) {
		t.Parallel()
		w := newFlowTestWorld(t)
		state := startSessionFlow(t, w, attemptID, "")
		w.authAttemptService.EXPECT().SubmitPassword(gomock.Any(), gomock.Any()).Times(0)
		w.authAttemptService.EXPECT().
			IssueChallenge(gomock.Any(), issuesChallenge(func(_ flowengine.IssueChallengeInput, params flowengine.PasskeyRegistrationChallengeParams) bool {
				return params.UserID == ""
			})).
			Return(flowengine.IssuedChallenge{ChallengeID: "reg-1", UserID: "user_new", Options: []byte(`{}`), Provisional: true}, nil).
			Times(2)
		w.authAttemptService.EXPECT().VerifyChallenge(gomock.Any(), gomock.Any()).Return("", domain.ErrAuthAttemptProofRejected(nil))

		issued, err := w.sm.Process(t.Context(), served(sessionFlowDefinition()), state, register)
		require.NoError(t, err)
		require.NotNil(t, issued.Step.Challenge)
		rejected, err := w.sm.Process(t.Context(), served(sessionFlowDefinition()), issued.State, flowengine.SubmitInput{
			Action: flowengine.ActionPasskeyRegister,
			ChallengeResponse: &flowengine.ChallengeResponse{
				ChallengeID: "reg-1",
				Method:      flowengine.ChallengeMethodPasskeyRegister,
				Proof:       []byte(`{}`),
			},
		})
		require.NoError(t, err)
		require.NotNil(t, rejected.Step.Error)
		assert.Empty(t, rejected.State.CollectedData.UserID, "the provisional user is dropped")

		retried, err := w.sm.Process(t.Context(), served(sessionFlowDefinition()), rejected.State, register)
		require.NoError(t, err)
		assert.Nil(t, retried.Step.Error)
		require.NotNil(t, retried.Step.Challenge)
		assert.True(t, retried.State.PendingChallenge.Provisional)
	})

	// Outside a session the flow's user is the one it identified: the
	// password is checked against that user.
	t.Run("an identified user's password is checked", func(t *testing.T) {
		t.Parallel()
		w := newFlowTestWorld(t)
		state := startSessionFlow(t, w, attemptID, "")
		state.CollectedData.UserID = userID
		gomock.InOrder(
			w.authAttemptService.EXPECT().SubmitPassword(gomock.Any(), gomock.Any()).Return(domain.ErrAuthAttemptProofRejected(nil)),
			w.authAttemptService.EXPECT().IssueChallenge(gomock.Any(), gomock.Any()).Times(0),
		)

		refused, err := w.sm.Process(t.Context(), served(sessionFlowDefinition()), state, register)
		require.NoError(t, err)
		require.NotNil(t, refused.Step.Error)
		assert.Equal(t, flowengine.StepErrorInvalidCredentials, *refused.Step.Error)
		assert.Nil(t, refused.Step.Challenge)
	})

	// A sign-up that has its user, such as one a provider signed in, checks
	// the password as a sign-in does.
	t.Run("a register step checks the password of the flow's user", func(t *testing.T) {
		t.Parallel()
		w := newFlowTestWorld(t)
		state := startSessionFlowFor(t, w, domain.FlowDefinitionPurposeRegister, attemptID, "")
		state.CollectedData.UserID = userID
		w.authAttemptService.EXPECT().SubmitPassword(gomock.Any(), gomock.Any()).Return(domain.ErrAuthAttemptProofRejected(nil))
		w.authAttemptService.EXPECT().IssueChallenge(gomock.Any(), gomock.Any()).Times(0)

		refused, err := w.sm.Process(t.Context(), served(sessionFlowDefinition()), state, register)
		require.NoError(t, err)
		require.NotNil(t, refused.Step.Error)
		assert.Equal(t, flowengine.StepErrorInvalidCredentials, *refused.Step.Error)
		assert.Nil(t, refused.Step.Challenge)
	})

	// A sign-up step's password is the one the new user chooses, not one to
	// sign in with: it is kept, not checked.
	t.Run("a register step keeps the password it collects", func(t *testing.T) {
		t.Parallel()
		w := newFlowTestWorld(t)
		state := startSessionFlowFor(t, w, domain.FlowDefinitionPurposeRegister, attemptID, userID)
		w.authAttemptService.EXPECT().SubmitPassword(gomock.Any(), gomock.Any()).Times(0)
		w.authAttemptService.EXPECT().
			IssueChallenge(gomock.Any(), gomock.Any()).
			Return(flowengine.IssuedChallenge{ChallengeID: "reg-1", UserID: "user_new", Options: []byte(`{}`), Provisional: true}, nil)

		issued, err := w.sm.Process(t.Context(), served(sessionFlowDefinition()), state, register)
		require.NoError(t, err)
		assert.Nil(t, issued.Step.Error)
		require.NotNil(t, issued.Step.Challenge)
		assert.Contains(t, issued.State.CollectedData.AuthMethods, domain.AuthMethodPassword)
	})
}
