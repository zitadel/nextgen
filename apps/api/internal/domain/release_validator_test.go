package domain_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

var (
	humanUserDocument = []byte(`{
  "type": "object",
  "x-identifier": "email",
  "x-auth-methods": {"password": {"enabled": true}},
  "properties": {"email": {"type": "string", "format": "email", "x-unique": "team"}}
}`)
	humanUserWithoutEmail = []byte(`{
  "type": "object",
  "x-auth-methods": {"password": {"enabled": true}},
  "properties": {"name": {"type": "string"}}
}`)
	humanUserWithGoogle = []byte(`{
  "type": "object",
  "x-identifier": "email",
  "x-auth-methods": {"password": {"enabled": true}, "sso": {"enabled": true, "providers": ["google"]}},
  "properties": {"email": {"type": "string", "format": "email", "x-unique": "team"}}
}`)
)

func loginFlow() *domain.FlowDefinition {
	return &domain.FlowDefinition{
		ID:         "flowdef_1",
		Name:       "default-login",
		UserSchema: "human-user",
		Purposes:   map[domain.FlowDefinitionPurpose]string{domain.FlowDefinitionPurposeLogin: "identify"},
		Steps: []domain.FlowDefinitionStep{
			{
				Name:        "identify",
				Fields:      []domain.Field{"email"},
				Actions:     []domain.FlowStepAction{{Name: "submit", Kind: domain.FlowActionKindSubmit, Primary: true}},
				Transitions: map[string]domain.FlowStepTransition{"submit": {Target: "done"}},
			},
			{Name: "done", Complete: new(domain.FlowStepCompleteRedirect)},
		},
	}
}

func humanUser(document []byte) *domain.JSONSchema {
	return &domain.JSONSchema{URL: "sch_1", ObjectType: new("human-user"), Schema: document}
}

var google = &domain.IDPConnection{ID: "idp_1", Slug: "google", RevisionID: "connrev_1",
	Document: []byte(`{"slug":"google","protocol":"oidc","display_name":"Google","oidc":{"issuer":"https://accounts.google.com"}}`)}

func requireUnresolved(t *testing.T, err error, message string) {
	t.Helper()
	require.Error(t, err)
	domErr, ok := errors.AsType[domain.Error](err)
	require.True(t, ok)
	assert.Equal(t, domain.ErrReleaseUnresolvedReference().Code, domErr.Code)
	assert.Equal(t, message, domErr.Message)
}

func TestNewReleaseFromEveryKind(t *testing.T) {
	t.Parallel()

	release, err := domain.NewRelease("proj_1", domain.ReleaseContent{
		Schemas:         []*domain.JSONSchema{humanUser(humanUserDocument)},
		FlowDefinitions: []*domain.FlowDefinition{loginFlow()},
		IDPConnections:  []*domain.IDPConnection{google},
		Branding:        &domain.Branding{ID: "brnd_1"},
	}, domain.ReleaseMetadata{})
	require.NoError(t, err)
	assert.Equal(t, []domain.ReleasePointer{
		{Kind: domain.ReleasePointerKindBranding, Handle: "default", RevisionID: "brnd_1"},
		{Kind: domain.ReleasePointerKindFlowDefinition, Handle: "default-login", RevisionID: "flowdef_1"},
		{Kind: domain.ReleasePointerKindIDP, Handle: "google", RevisionID: "connrev_1"},
		{Kind: domain.ReleasePointerKindSchema, Handle: "human-user", RevisionID: "sch_1"},
	}, release.Pointers)
}

// Safe without NewRelease first: two revisions of one schema are refused,
// not silently collapsed.
func TestValidateReleaseRejectsSameSchemaTwice(t *testing.T) {
	t.Parallel()

	later := humanUser(humanUserWithoutEmail)
	later.URL = "sch_2"
	err := domain.ValidateRelease(domain.ReleaseContent{
		Schemas:         []*domain.JSONSchema{humanUser(humanUserDocument), later},
		FlowDefinitions: []*domain.FlowDefinition{loginFlow()},
	})
	assert.ErrorIs(t, err, domain.ErrReleaseInvalid(nil, nil))
}

func TestValidateRelease(t *testing.T) {
	t.Parallel()

	err := domain.ValidateRelease(domain.ReleaseContent{
		Schemas:         []*domain.JSONSchema{humanUser(humanUserDocument)},
		FlowDefinitions: []*domain.FlowDefinition{loginFlow()},
	})
	assert.NoError(t, err)
}

func TestValidateReleaseUnresolvedUserSchema(t *testing.T) {
	t.Parallel()

	err := domain.ValidateRelease(domain.ReleaseContent{FlowDefinitions: []*domain.FlowDefinition{loginFlow()}})
	requireUnresolved(t, err, "flow_definition default-login: user_schema human-user not found")
}

// A flow named human-user is not the schema.
func TestValidateReleaseMatchesKind(t *testing.T) {
	t.Parallel()

	sameName := loginFlow()
	sameName.Name = "human-user"

	err := domain.ValidateRelease(domain.ReleaseContent{FlowDefinitions: []*domain.FlowDefinition{loginFlow(), sameName}})
	assert.ErrorIs(t, err, domain.ErrReleaseUnresolvedReference())
}

func TestValidateReleaseUnresolvedFlowSSOProvider(t *testing.T) {
	t.Parallel()

	flow := loginFlow()
	flow.Steps[0].SSOProviders = []string{"google"}

	err := domain.ValidateRelease(domain.ReleaseContent{
		Schemas:         []*domain.JSONSchema{humanUser(humanUserDocument)},
		FlowDefinitions: []*domain.FlowDefinition{flow},
	})
	requireUnresolved(t, err, "flow_definition default-login: step identify sso_providers google not found")
}

func TestValidateReleaseSchemaSSOProviders(t *testing.T) {
	t.Parallel()

	content := domain.ReleaseContent{Schemas: []*domain.JSONSchema{humanUser(humanUserWithGoogle)}}
	requireUnresolved(t, domain.ValidateRelease(content),
		"schema human-user: x-auth-methods.sso.providers google not found")

	content.IDPConnections = []*domain.IDPConnection{google}
	assert.NoError(t, domain.ValidateRelease(content))
}

// A connection without a sign-in protocol only trusts an issuer for Cross App
// Access and signs nobody in: a schema or flow that offers it as a provider
// is refused. One that signs people in and trusts its issuer too is offered
// like any other.
func TestValidateReleaseRefusesConnectionWithoutSignInAsProvider(t *testing.T) {
	t.Parallel()

	claude := &domain.IDPConnection{ID: "idp_2", Slug: "google", RevisionID: "connrev_2",
		Document: []byte(`{"slug":"google","display_name":"Claude","id_jag":{"issuer":"https://issuer.example","domains":["example.com"]}}`)}
	content := domain.ReleaseContent{
		Schemas:        []*domain.JSONSchema{humanUser(humanUserWithGoogle)},
		IDPConnections: []*domain.IDPConnection{claude},
	}
	requireUnresolved(t, domain.ValidateRelease(content),
		"schema human-user: x-auth-methods.sso.providers google has no sign-in protocol and signs nobody in")

	flow := loginFlow()
	flow.Steps[0].SSOProviders = []string{"google"}
	requireUnresolved(t, domain.ValidateRelease(domain.ReleaseContent{
		Schemas:         []*domain.JSONSchema{humanUser(humanUserDocument)},
		FlowDefinitions: []*domain.FlowDefinition{flow},
		IDPConnections:  []*domain.IDPConnection{claude},
	}), "flow_definition default-login: step identify sso_providers google has no sign-in protocol and signs nobody in")

	both := &domain.IDPConnection{ID: "idp_3", Slug: "google", RevisionID: "connrev_3",
		Document: []byte(`{"slug":"google","protocol":"oidc","display_name":"Google","oidc":{"issuer":"https://accounts.google.com"},"id_jag":{"issuer":"https://accounts.google.com","domains":["example.com"]}}`)}
	assert.NoError(t, domain.ValidateRelease(domain.ReleaseContent{
		Schemas:        []*domain.JSONSchema{humanUser(humanUserWithGoogle)},
		IDPConnections: []*domain.IDPConnection{both},
	}))
}

func TestValidateReleaseIgnoresDisabledSSOProviders(t *testing.T) {
	t.Parallel()

	disabled := humanUser([]byte(`{
  "type": "object",
  "x-auth-methods": {"sso": {"enabled": false, "providers": ["google"]}}
}`))
	assert.NoError(t, domain.ValidateRelease(domain.ReleaseContent{Schemas: []*domain.JSONSchema{disabled}}))
}

func TestValidateReleaseFlowMustFitItsSchema(t *testing.T) {
	t.Parallel()

	err := domain.ValidateRelease(domain.ReleaseContent{
		Schemas:         []*domain.JSONSchema{humanUser(humanUserWithoutEmail)},
		FlowDefinitions: []*domain.FlowDefinition{loginFlow()},
	})
	require.Error(t, err)

	domErr, ok := errors.AsType[domain.Error](err)
	require.True(t, ok)
	assert.Equal(t, domain.ErrReleaseInvalid(nil, nil).Code, domErr.Code)
	assert.Equal(t, "flow_definition default-login: invalid", domErr.Message)
	assert.NotEmpty(t, domErr.Details, "the details carry the flow validator's reason")
	assert.ErrorIs(t, err, domain.ErrFlowDefinitionInvalid(nil, nil))
}

func TestValidateReleaseMFA(t *testing.T) {
	t.Parallel()

	authentication := func(config string) *domain.Policy {
		return &domain.Policy{RevisionID: "polrev_1", Name: domain.PolicyAuthentication, Config: []byte(config)}
	}
	enrollment := func(config string) *domain.Policy {
		return &domain.Policy{RevisionID: "polrev_2", Name: domain.PolicyFactorEnrollment, Config: []byte(config)}
	}
	mfa := []*domain.Policy{authentication(`{"mfa_enforced": true}`), enrollment(`{"first_enrollment": "none"}`)}
	schema := func(objectType, authMethods string) *domain.JSONSchema {
		return &domain.JSONSchema{
			URL:        "sch_" + objectType,
			ObjectType: new(objectType),
			Schema:     []byte(`{"type": "object", "x-auth-methods": ` + authMethods + `}`),
		}
	}
	passwordOnly := schema("human-user", `{"password": {"enabled": true}}`)
	withPasskey := schema("human-user", `{"password": {"enabled": true}, "passkey": {"enabled": true}}`)

	// loginFlow collects email, so its schema needs the property.
	withoutMethod := humanUser([]byte(`{
  "type": "object",
  "x-identifier": "email",
  "x-auth-methods": {"sso": {"enabled": false}},
  "properties": {"email": {"type": "string", "format": "email", "x-unique": "team"}}
}`))
	passkeyOnly := humanUser([]byte(`{
  "type": "object",
  "x-identifier": "email",
  "x-auth-methods": {"passkey": {"enabled": true}},
  "properties": {"email": {"type": "string", "format": "email", "x-unique": "team"}}
}`))
	// A second schema with no sign-in method, and a flow of it without a
	// passkey action.
	serviceUser := &domain.JSONSchema{URL: "sch_2", ObjectType: new("service-user"), Schema: []byte(`{
  "type": "object",
  "x-identifier": "email",
  "x-auth-methods": {"otp": {"enabled": true}},
  "properties": {"email": {"type": "string", "format": "email", "x-unique": "team"}}
}`)}
	serviceLogin := loginFlow()
	serviceLogin.ID, serviceLogin.Name, serviceLogin.UserSchema = "flowdef_2", "service-login", "service-user"
	// A schema with passkeys needs the passkey action in its flow.
	passkeyFlow := loginFlow()
	passkeyFlow.Steps[0].Actions = append(passkeyFlow.Steps[0].Actions, domain.FlowStepAction{Name: "passkey", Kind: domain.FlowActionKindPasskey})
	passkeyFlow.Steps[0].Transitions["passkey"] = domain.FlowStepTransition{Target: "done"}

	const (
		enrollmentInvalid = "policy factor_enrollment: invalid"
		schemaInvalid     = "schema human-user: invalid"
	)
	tests := []struct {
		name     string
		policies []*domain.Policy
		schemas  []*domain.JSONSchema
		flows    []*domain.FlowDefinition
		// message is empty when the release is accepted; details then must
		// hold the setting or the method to change.
		message, details string
	}{
		{
			name:     "row 2: mfa_enforced with a factor_enrollment policy without first_enrollment",
			policies: []*domain.Policy{authentication(`{"mfa_enforced": true}`), enrollment(`{"factor_enrollment_link_seconds": 86400}`)},
			schemas:  []*domain.JSONSchema{withPasskey},
			message:  enrollmentInvalid, details: "first_enrollment",
		},
		{
			name:     "row 4: an empty authentication config checks no schema",
			policies: []*domain.Policy{authentication(`{}`)},
			schemas:  []*domain.JSONSchema{passwordOnly},
		},
		{
			name:     "row 4: mfa_enforced false checks no schema",
			policies: []*domain.Policy{authentication(`{"mfa_enforced": false}`)},
			schemas:  []*domain.JSONSchema{passwordOnly},
		},
		{
			name:     "row 5: password and passkey",
			policies: mfa,
			schemas:  []*domain.JSONSchema{withPasskey},
		},
		{
			name:     "row 6: passkey only",
			policies: mfa,
			schemas:  []*domain.JSONSchema{schema("human-user", `{"passkey": {"enabled": true}}`)},
		},
		{
			name:     "row 7: password only",
			policies: mfa,
			schemas:  []*domain.JSONSchema{passwordOnly},
			message:  schemaInvalid, details: "passkey",
		},
		{
			name:     "row 8: sso only",
			policies: mfa,
			schemas:  []*domain.JSONSchema{schema("human-user", `{"sso": {"enabled": true}}`)},
			message:  schemaInvalid, details: "passkey",
		},
		{
			name:     "row 8: password with otp",
			policies: mfa,
			schemas:  []*domain.JSONSchema{schema("human-user", `{"password": {"enabled": true}, "otp": {"enabled": true}}`)},
			message:  schemaInvalid, details: "passkey",
		},
		{
			name:     "row 8: password with magic_link",
			policies: mfa,
			schemas:  []*domain.JSONSchema{schema("human-user", `{"password": {"enabled": true}, "magic_link": {"enabled": true}}`)},
			message:  schemaInvalid, details: "passkey",
		},
		{
			name:     "row 8: password with sso",
			policies: mfa,
			schemas:  []*domain.JSONSchema{schema("human-user", `{"password": {"enabled": true}, "sso": {"enabled": true}}`)},
			message:  schemaInvalid, details: "passkey",
		},
		{
			name:     "row 9: a schema with every sign-in method disabled is not checked",
			policies: mfa,
			schemas: []*domain.JSONSchema{withPasskey, schema("service-user",
				`{"password": {"enabled": false}, "passkey": {"enabled": false}, "sso": {"enabled": false}}`)},
		},
		{
			name:     "row 9: a schema with no sign-in method is not checked",
			policies: mfa,
			schemas:  []*domain.JSONSchema{withPasskey, schema("service-user", `{"otp": {"enabled": true}}`)},
		},
		{
			name:     "row 9: a schema with no sign-in method and a flow is not checked",
			policies: mfa,
			schemas:  []*domain.JSONSchema{withoutMethod},
			flows:    []*domain.FlowDefinition{loginFlow()},
		},
		{
			name:     "row 9: each flow is checked against its own schema",
			policies: mfa,
			schemas:  []*domain.JSONSchema{passkeyOnly, serviceUser},
			flows:    []*domain.FlowDefinition{passkeyFlow, serviceLogin},
		},
		{
			name:     "row 17: first_enrollment without an authentication policy checks no schema",
			policies: []*domain.Policy{enrollment(`{"first_enrollment": "none"}`)},
			schemas:  []*domain.JSONSchema{passwordOnly},
		},
		{
			name:     "row 18: sso and passkey",
			policies: mfa,
			schemas:  []*domain.JSONSchema{schema("human-user", `{"sso": {"enabled": true}, "passkey": {"enabled": true}}`)},
		},
		{
			name:     "a schema without passkey after one with passkey",
			policies: mfa,
			schemas:  []*domain.JSONSchema{withPasskey, schema("other-user", `{"password": {"enabled": true}}`)},
			message:  "schema other-user: invalid", details: "passkey",
		},
		{
			name:     "row 2: mfa_enforced without a factor_enrollment policy, reported before a schema error",
			policies: []*domain.Policy{authentication(`{"mfa_enforced": true}`)},
			schemas:  []*domain.JSONSchema{passwordOnly},
			message:  enrollmentInvalid, details: "first_enrollment",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := domain.ValidateRelease(domain.ReleaseContent{
				Policies:        tt.policies,
				Schemas:         tt.schemas,
				FlowDefinitions: tt.flows,
				IDPConnections:  []*domain.IDPConnection{google},
			})
			if tt.message == "" {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			domErr, ok := errors.AsType[domain.Error](err)
			require.True(t, ok)
			assert.Equal(t, domain.ErrReleaseInvalid(nil, nil).Code, domErr.Code)
			assert.Equal(t, tt.message, domErr.Message)
			details, ok := domErr.Details.(string)
			require.True(t, ok, "details is a sentence: %v", domErr.Details)
			assert.Contains(t, details, tt.details)
		})
	}
}

func TestValidateReleaseMFAFlows(t *testing.T) {
	t.Parallel()

	mfa := []*domain.Policy{
		{RevisionID: "polrev_1", Name: domain.PolicyAuthentication, Config: []byte(`{"mfa_enforced": true}`)},
		{RevisionID: "polrev_2", Name: domain.PolicyFactorEnrollment, Config: []byte(`{"first_enrollment": "none"}`)},
	}
	noMFA := []*domain.Policy{{RevisionID: "polrev_1", Name: domain.PolicyAuthentication, Config: []byte(`{"mfa_enforced": false}`)}}
	schema := func(authMethods string) *domain.JSONSchema {
		return humanUser([]byte(`{
  "type": "object",
  "x-identifier": "email",
  "x-auth-methods": ` + authMethods + `,
  "properties": {"email": {"type": "string", "format": "email", "x-unique": "team"}}
}`))
	}
	withPasskey := schema(`{"password": {"enabled": true}, "passkey": {"enabled": true}}`)

	login, register := domain.FlowDefinitionPurposeLogin, domain.FlowDefinitionPurposeRegister
	act := func(name string, kind domain.FlowActionKind) domain.FlowStepAction {
		return domain.FlowStepAction{Name: name, Kind: kind}
	}
	to := func(target string) domain.FlowStepTransition { return domain.FlowStepTransition{Target: target} }
	// step collects the email; every action goes to the transition of its name.
	step := func(name string, transitions map[string]domain.FlowStepTransition, actions ...domain.FlowStepAction) domain.FlowDefinitionStep {
		return domain.FlowDefinitionStep{Name: name, Fields: []domain.Field{"email"}, Actions: actions, Transitions: transitions}
	}
	flow := func(purposes map[domain.FlowDefinitionPurpose]string, steps ...domain.FlowDefinitionStep) *domain.FlowDefinition {
		return &domain.FlowDefinition{
			ID:         "flowdef_1",
			Name:       "custom-login",
			UserSchema: "human-user",
			Purposes:   purposes,
			Steps:      append(steps, domain.FlowDefinitionStep{Name: "done", Complete: new(domain.FlowStepCompleteRedirect)}),
		}
	}
	loginAndRegister := map[domain.FlowDefinitionPurpose]string{login: "identify", register: "signup"}
	switchFlow := domain.Switch

	// Login steps with no passkey action, and a register step with both
	// passkey actions that login reaches only by changing the purpose.
	signUpWithPasskeys := step("signup",
		map[string]domain.FlowStepTransition{"passkey_register": to("done"), "passkey": to("done")},
		act("passkey_register", domain.FlowActionKindPasskeyRegister), act("passkey", domain.FlowActionKindPasskey))
	signUpWithPassword := step("signup",
		map[string]domain.FlowStepTransition{"submit": to("done")}, act("submit", domain.FlowActionKindSubmit))
	identifyWithPasskey := step("identify",
		map[string]domain.FlowStepTransition{"submit": to("done"), "passkey": to("done")},
		act("submit", domain.FlowActionKindSubmit), act("passkey", domain.FlowActionKindPasskey))

	const (
		flowInvalid    = "flow_definition custom-login: invalid"
		schemaInvalid  = "schema human-user: invalid"
		loginNeeds     = "add an action of kind passkey to a step the login purpose reaches ("
		registerNeeds  = "add an action of kind passkey_register to a step the register purpose reaches ("
		passkeyMissing = "enable passkey in x-auth-methods"
	)
	tests := []struct {
		name     string
		policies []*domain.Policy
		schema   *domain.JSONSchema
		flow     *domain.FlowDefinition
		// message is empty when the release is accepted.
		message, details string
	}{
		{
			name:     "row 10: login without a passkey action",
			policies: mfa, schema: withPasskey, flow: loginFlow(),
			message: "flow_definition default-login: invalid", details: loginNeeds,
		},
		{
			name:     "row 10: the passkey action is reached only by a transition to the register purpose",
			policies: mfa, schema: withPasskey,
			flow: flow(loginAndRegister,
				step("identify",
					map[string]domain.FlowStepTransition{"submit": to("done"), "register": {Purpose: &register}},
					act("submit", domain.FlowActionKindSubmit), act("register", domain.FlowActionKindNavigate)),
				signUpWithPasskeys),
			message: flowInvalid, details: "reaches (identify), because mfa_enforced: true needs it",
		},
		{
			name:     "row 10: the passkey action is reached only through user_not_found",
			policies: mfa, schema: withPasskey,
			flow: flow(loginAndRegister,
				step("identify",
					map[string]domain.FlowStepTransition{"submit": to("done"), domain.FlowImplicitOutcomeUserNotFound: to("signup")},
					act("submit", domain.FlowActionKindSubmit)),
				signUpWithPasskeys),
			message: flowInvalid, details: loginNeeds,
		},
		{
			name:     "row 10: the passkey action is reached only through sso_user_not_found",
			policies: mfa, schema: withPasskey,
			flow: flow(loginAndRegister,
				step("identify",
					map[string]domain.FlowStepTransition{"submit": to("done"), domain.FlowImplicitOutcomeSSOUserNotFound: to("signup")},
					act("submit", domain.FlowActionKindSubmit)),
				signUpWithPasskeys),
			message: flowInvalid, details: loginNeeds,
		},
		{
			name:     "row 10: the passkey action is reached only through user_already_exists",
			policies: mfa, schema: withPasskey,
			flow: flow(map[domain.FlowDefinitionPurpose]string{login: "identify"},
				step("identify",
					map[string]domain.FlowStepTransition{"submit": to("done"), domain.FlowImplicitOutcomeUserAlreadyExists: to("conflict")},
					act("submit", domain.FlowActionKindSubmit)),
				step("conflict", map[string]domain.FlowStepTransition{"passkey": to("done")}, act("passkey", domain.FlowActionKindPasskey))),
			message: flowInvalid, details: loginNeeds,
		},
		{
			name:     "row 10: the passkey action is reached only through a transition to another flow",
			policies: mfa, schema: withPasskey,
			flow: flow(loginAndRegister,
				step("identify",
					map[string]domain.FlowStepTransition{"submit": to("done"), "other": {Action: &switchFlow, Target: "branch"}},
					act("submit", domain.FlowActionKindSubmit), act("other", domain.FlowActionKindNavigate)),
				step("signup",
					map[string]domain.FlowStepTransition{"passkey_register": to("done"), "more": to("branch")},
					act("passkey_register", domain.FlowActionKindPasskeyRegister), act("more", domain.FlowActionKindNavigate)),
				domain.FlowDefinitionStep{
					Name:        "branch",
					Actions:     []domain.FlowStepAction{act("passkey", domain.FlowActionKindPasskey)},
					Transitions: map[string]domain.FlowStepTransition{"passkey": to("done")},
				}),
			message: flowInvalid, details: loginNeeds,
		},
		{
			name:     "row 10: a passkey action on an optional branch is enough",
			policies: mfa, schema: withPasskey,
			flow: flow(map[domain.FlowDefinitionPurpose]string{login: "identify"},
				step("identify",
					map[string]domain.FlowStepTransition{"submit": to("done"), "other": to("branch")},
					act("submit", domain.FlowActionKindSubmit), act("other", domain.FlowActionKindNavigate)),
				domain.FlowDefinitionStep{
					Name:        "branch",
					Actions:     []domain.FlowStepAction{act("passkey", domain.FlowActionKindPasskey)},
					Transitions: map[string]domain.FlowStepTransition{"passkey": to("done")},
				}),
		},
		{
			name:     "row 11: register without a passkey_register action",
			policies: mfa, schema: withPasskey,
			flow:    flow(loginAndRegister, identifyWithPasskey, signUpWithPassword),
			message: flowInvalid, details: registerNeeds,
		},
		{
			name:     "row 11: the only passkey_register action sits in the login steps",
			policies: mfa, schema: withPasskey,
			flow: flow(loginAndRegister,
				step("identify",
					map[string]domain.FlowStepTransition{"passkey": to("done"), "passkey_register": to("done")},
					act("passkey", domain.FlowActionKindPasskey), act("passkey_register", domain.FlowActionKindPasskeyRegister)),
				signUpWithPassword),
			message: flowInvalid, details: registerNeeds,
		},
		{
			name:     "row 11: the passkey_register action is reached only through user_already_exists",
			policies: mfa, schema: withPasskey,
			flow: flow(loginAndRegister,
				step("identify",
					map[string]domain.FlowStepTransition{"passkey": to("done"), "passkey_register": to("done")},
					act("passkey", domain.FlowActionKindPasskey), act("passkey_register", domain.FlowActionKindPasskeyRegister)),
				step("signup",
					map[string]domain.FlowStepTransition{"submit": to("done"), domain.FlowImplicitOutcomeUserAlreadyExists: to("identify")},
					act("submit", domain.FlowActionKindSubmit))),
			message: flowInvalid, details: registerNeeds,
		},
		{
			name:     "row 11: the passkey_register action is reached only through user_not_found, which register never raises",
			policies: mfa, schema: withPasskey,
			flow: flow(loginAndRegister,
				step("identify", map[string]domain.FlowStepTransition{"passkey": to("done")}, act("passkey", domain.FlowActionKindPasskey)),
				step("signup",
					map[string]domain.FlowStepTransition{"submit": to("done"), domain.FlowImplicitOutcomeUserNotFound: to("enroll")},
					act("submit", domain.FlowActionKindSubmit)),
				step("enroll", map[string]domain.FlowStepTransition{"passkey_register": to("done")},
					act("passkey_register", domain.FlowActionKindPasskeyRegister))),
			message: flowInvalid, details: registerNeeds,
		},
		{
			name:     "row 12: passkey under login and passkey_register under register",
			policies: mfa, schema: withPasskey,
			flow: flow(loginAndRegister, identifyWithPasskey, signUpWithPasskeys),
		},
		{
			name:     "row 19: passkey under login and no register purpose",
			policies: mfa, schema: withPasskey,
			flow: flow(map[domain.FlowDefinitionPurpose]string{login: "identify"}, identifyWithPasskey),
		},
		{
			name:     "row 19: passkey_register under register and no login purpose",
			policies: mfa, schema: withPasskey,
			flow: flow(map[domain.FlowDefinitionPurpose]string{register: "signup"}, signUpWithPasskeys),
		},
		{
			name:     "no login purpose: the step after user_already_exists has no passkey action",
			policies: mfa, schema: withPasskey,
			flow: flow(map[domain.FlowDefinitionPurpose]string{register: "signup"},
				step("signup",
					map[string]domain.FlowStepTransition{"passkey_register": to("done"), domain.FlowImplicitOutcomeUserAlreadyExists: to("password")},
					act("passkey_register", domain.FlowActionKindPasskeyRegister)),
				step("password", map[string]domain.FlowStepTransition{"submit": to("done")}, act("submit", domain.FlowActionKindSubmit))),
			message: flowInvalid, details: loginNeeds + "password)",
		},
		{
			name:     "no login purpose: the step after user_already_exists has a passkey action",
			policies: mfa, schema: withPasskey,
			flow: flow(map[domain.FlowDefinitionPurpose]string{register: "signup"},
				step("signup",
					map[string]domain.FlowStepTransition{"passkey_register": to("done"), domain.FlowImplicitOutcomeUserAlreadyExists: to("identify")},
					act("passkey_register", domain.FlowActionKindPasskeyRegister)),
				identifyWithPasskey),
		},
		{
			name:     "no login purpose: user_already_exists with a purpose restarts sign-up",
			policies: mfa, schema: withPasskey,
			flow: flow(map[domain.FlowDefinitionPurpose]string{register: "signup"},
				step("signup",
					map[string]domain.FlowStepTransition{"passkey_register": to("done"), domain.FlowImplicitOutcomeUserAlreadyExists: {Purpose: &register}},
					act("passkey_register", domain.FlowActionKindPasskeyRegister))),
		},
		{
			name:     "no register purpose: user_not_found on a recovery step does not change the purpose",
			policies: mfa, schema: withPasskey,
			flow: flow(map[domain.FlowDefinitionPurpose]string{login: "identify", domain.FlowDefinitionPurposeRecovery: "recover"},
				identifyWithPasskey,
				step("recover",
					map[string]domain.FlowStepTransition{"submit": to("done"), domain.FlowImplicitOutcomeUserNotFound: to("signup")},
					act("submit", domain.FlowActionKindSubmit)),
				signUpWithPassword),
		},
		{
			name:     "no register purpose: the step after user_not_found has no passkey_register action",
			policies: mfa, schema: withPasskey,
			flow: flow(map[domain.FlowDefinitionPurpose]string{login: "identify"},
				step("identify",
					map[string]domain.FlowStepTransition{"passkey": to("done"), domain.FlowImplicitOutcomeUserNotFound: to("signup")},
					act("passkey", domain.FlowActionKindPasskey)),
				signUpWithPassword),
			message: flowInvalid, details: registerNeeds + "signup)",
		},
		{
			name:     "no register purpose: the step after sso_user_not_found has no passkey_register action",
			policies: mfa, schema: schema(`{"passkey": {"enabled": true}, "sso": {"enabled": true}}`),
			flow: flow(map[domain.FlowDefinitionPurpose]string{login: "identify"},
				domain.FlowDefinitionStep{
					Name: "identify", Fields: []domain.Field{"email"}, SSOProviders: []string{"google"},
					Actions: []domain.FlowStepAction{act("passkey", domain.FlowActionKindPasskey)},
					Transitions: map[string]domain.FlowStepTransition{
						"passkey": to("done"), "sso_authenticated": to("done"), domain.FlowImplicitOutcomeSSOUserNotFound: to("signup"),
					},
				},
				signUpWithPassword),
			message: flowInvalid, details: registerNeeds + "signup)",
		},
		{
			name:     "no register purpose: user_not_found goes to an end step",
			policies: mfa, schema: withPasskey,
			flow: flow(map[domain.FlowDefinitionPurpose]string{login: "identify"},
				step("identify",
					map[string]domain.FlowStepTransition{"passkey": to("done"), domain.FlowImplicitOutcomeUserNotFound: to("no-account")},
					act("passkey", domain.FlowActionKindPasskey)),
				domain.FlowDefinitionStep{Name: "no-account", Complete: new(domain.FlowStepCompleteShow)}),
		},
		{
			name:     "no register purpose: user_not_found with a purpose restarts sign-in",
			policies: mfa, schema: withPasskey,
			flow: flow(map[domain.FlowDefinitionPurpose]string{login: "identify"},
				step("identify",
					map[string]domain.FlowStepTransition{"passkey": to("done"), domain.FlowImplicitOutcomeUserNotFound: {Purpose: &login}},
					act("passkey", domain.FlowActionKindPasskey))),
		},
		{
			name:     "the action counts by its kind, not its name",
			policies: mfa, schema: withPasskey,
			flow: flow(map[domain.FlowDefinitionPurpose]string{login: "identify"},
				step("identify", map[string]domain.FlowStepTransition{"pk": to("done")}, act("pk", domain.FlowActionKindPasskey))),
		},
		{
			name:     "row 6: the flows of a passkey-only schema are checked",
			policies: mfa, schema: schema(`{"passkey": {"enabled": true}}`),
			flow:    flow(loginAndRegister, identifyWithPasskey, signUpWithPassword),
			message: flowInvalid, details: registerNeeds,
		},
		{
			name:     "row 4: mfa_enforced false checks no flow",
			policies: noMFA, schema: withPasskey, flow: loginFlow(),
		},
		{
			name:     "the schema error comes before the errors of its flows",
			policies: mfa, schema: schema(`{"password": {"enabled": true}}`), flow: loginFlow(),
			message: schemaInvalid, details: passkeyMissing,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := domain.ValidateRelease(domain.ReleaseContent{
				Policies:        tt.policies,
				Schemas:         []*domain.JSONSchema{tt.schema},
				FlowDefinitions: []*domain.FlowDefinition{tt.flow},
				IDPConnections:  []*domain.IDPConnection{google},
			})
			if tt.message == "" {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			domErr, ok := errors.AsType[domain.Error](err)
			require.True(t, ok)
			assert.Equal(t, domain.ErrReleaseInvalid(nil, nil).Code, domErr.Code)
			assert.Equal(t, tt.message, domErr.Message)
			details, ok := domErr.Details.(string)
			require.True(t, ok, "details is a sentence: %v", domErr.Details)
			assert.Contains(t, details, tt.details)
		})
	}
}

func TestValidateReleaseSignUpChallenge(t *testing.T) {
	t.Parallel()

	signUp := func(config string) []*domain.Policy {
		return []*domain.Policy{{RevisionID: "polrev_1", Name: domain.PolicySignUp, Config: []byte(config)}}
	}
	registering := func(kind domain.FlowActionKind) *domain.FlowDefinition {
		flow := loginFlow()
		flow.Purposes[domain.FlowDefinitionPurposeRegister] = flow.Purposes[domain.FlowDefinitionPurposeLogin]
		flow.Steps[0].Actions = append(flow.Steps[0].Actions, domain.FlowStepAction{Name: "new", Kind: kind})
		flow.Steps[0].Transitions["new"] = domain.FlowStepTransition{Target: "done"}
		return flow
	}
	// turning is a flow that only signs in, and changes to signing up on outcome.
	turning := func(outcome string) *domain.FlowDefinition {
		flow := registering(domain.FlowActionKindPasskeyRegister)
		delete(flow.Purposes, domain.FlowDefinitionPurposeRegister)
		flow.Steps[0].Transitions[outcome] = domain.FlowStepTransition{Target: flow.Steps[0].Name}
		return flow
	}
	offering := registering(domain.FlowActionKindPasskeyRegister)
	delete(offering.Purposes, domain.FlowDefinitionPurposeRegister)
	schema := humanUser([]byte(`{
  "type": "object",
  "x-identifier": "email",
  "x-auth-methods": {"password": {"enabled": true}, "passkey": {"enabled": true}},
  "properties": {"email": {"type": "string", "format": "email", "x-unique": "team"}}
}`))
	tests := []struct {
		name     string
		policies []*domain.Policy
		flows    []*domain.FlowDefinition
		refused  bool
	}{
		{name: "the application's captcha without a flow", policies: signUp(`{"challenge": "turnstile"}`)},
		{name: "the application's captcha and a flow that only signs in", policies: signUp(`{"challenge": "turnstile"}`), flows: []*domain.FlowDefinition{loginFlow()}},
		{name: "the application's captcha and a flow that signs up", policies: signUp(`{"challenge": "turnstile"}`), flows: []*domain.FlowDefinition{registering(domain.FlowActionKindPasskeyRegister)}, refused: true},
		{name: "the application's captcha and a flow that offers a passkey after signing in", policies: signUp(`{"challenge": "turnstile"}`), flows: []*domain.FlowDefinition{offering}},
		{name: "the application's captcha and a flow that signs up an unknown person", policies: signUp(`{"challenge": "turnstile"}`), flows: []*domain.FlowDefinition{turning(domain.FlowImplicitOutcomeUserNotFound)}, refused: true},
		{name: "the application's captcha and a flow that signs up a stranger from a provider", policies: signUp(`{"challenge": "turnstile"}`), flows: []*domain.FlowDefinition{turning(domain.FlowImplicitOutcomeSSOUserNotFound)}, refused: true},
		{name: "the built-in captcha and a flow that signs up", policies: signUp(`{"challenge": "zitadel_pow"}`), flows: []*domain.FlowDefinition{registering(domain.FlowActionKindPasskeyRegister)}},
		{name: "no captcha named and a flow that signs up", policies: signUp(`{"open": true}`), flows: []*domain.FlowDefinition{registering(domain.FlowActionKindPasskeyRegister)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := domain.ValidateRelease(domain.ReleaseContent{
				Schemas: []*domain.JSONSchema{schema}, FlowDefinitions: tt.flows, Policies: tt.policies,
			})
			if !tt.refused {
				require.NoError(t, err)
				return
			}
			domErr, ok := errors.AsType[domain.Error](err)
			require.True(t, ok, "got %v", err)
			assert.Equal(t, domain.ErrReleaseInvalid("", nil).Code, domErr.Code)
			assert.Equal(t, "flow_definition default-login: invalid", domErr.Message)
		})
	}
}
