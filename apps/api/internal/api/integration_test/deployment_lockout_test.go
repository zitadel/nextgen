//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

const (
	lockoutUsers       = "lockout-user"
	lockoutOtherUsers  = "lockout-other-user"
	lockoutBoth        = `{"password": {"enabled": true}, "passkey": {"enabled": true}}`
	lockoutPassword    = `{"password": {"enabled": true}}`
	lockoutPasskeyOnly = `{"passkey": {"enabled": true}}`
	lockoutBothSSO     = `{"password": {"enabled": true}, "passkey": {"enabled": true}, "sso": {"enabled": true, "providers": ["google", "okta"]}}`
	lockoutPasskeySSO  = `{"passkey": {"enabled": true}, "sso": {"enabled": true, "providers": ["google", "okta"]}}`
)

// lockoutConfig is one configuration a project deploys.
type lockoutConfig struct {
	// objectType is the schema the configuration pins and its flow serves.
	objectType  string
	authMethods string
	mfa         bool
	// passkeyActions are the actions of a second-factor step after the
	// password; nil sends the password step straight to done.
	passkeyActions []domain.FlowStepAction
	// identifyActions are offered on the identify step beside submit, each
	// going straight to done.
	identifyActions []domain.FlowStepAction
	// ssoProviders are the connection slugs the identify step offers; a
	// provider sign-in goes to the second-factor step, or to done without one.
	ssoProviders []string
	// ssoToDone sends a provider sign-in straight to done, past the
	// second-factor step the password reaches.
	ssoToDone bool
	// noPassword drops the password step, for a schema without the method.
	noPassword bool
	textKey    string
}

func (c lockoutConfig) build(projectID string) service.BuildReleaseInput {
	show := domain.FlowStepCompleteShow
	submit := domain.FlowStepAction{Name: "submit", Kind: domain.FlowActionKindSubmit, Primary: true, TextKey: c.textKey}
	steps := []domain.FlowDefinitionStep{
		{
			Name:        "identify",
			Fields:      []domain.Field{"email"},
			Actions:     append([]domain.FlowStepAction{submit}, c.identifyActions...),
			Transitions: map[string]domain.FlowStepTransition{"submit": {Target: "password"}},
		},
		{
			Name:    "password",
			Fields:  []domain.Field{"x-auth-methods#password"},
			Actions: []domain.FlowStepAction{submit},
			Transitions: map[string]domain.FlowStepTransition{
				"submit": {Target: "done"},
			},
		},
		{Name: "done", Complete: &show},
	}
	for _, action := range c.identifyActions {
		steps[0].Transitions[action.Name] = domain.FlowStepTransition{Target: "done"}
	}
	if c.passkeyActions != nil {
		steps[1].Transitions["submit"] = domain.FlowStepTransition{Target: "second-factor"}
		transitions := map[string]domain.FlowStepTransition{}
		for _, action := range c.passkeyActions {
			transitions[action.Name] = domain.FlowStepTransition{Target: "done"}
		}
		steps = append(steps[:2], domain.FlowDefinitionStep{
			Name: "second-factor", Actions: c.passkeyActions, Transitions: transitions,
		}, steps[2])
	}
	if len(c.ssoProviders) > 0 {
		steps[0].SSOProviders = c.ssoProviders
		target := "done"
		if c.passkeyActions != nil && !c.ssoToDone {
			target = "second-factor"
		}
		steps[0].Transitions[domain.FlowImplicitOutcomeSSOAuthenticated] = domain.FlowStepTransition{Target: target}
	}
	if c.noPassword {
		steps[0].Transitions["submit"] = domain.FlowStepTransition{Target: "done"}
		steps = []domain.FlowDefinitionStep{steps[0], steps[len(steps)-1]}
	}
	input := service.BuildReleaseInput{
		ProjectID: projectID,
		Schemas: []service.BuildSchema{{Document: fmt.Appendf(nil, `{
			"$schema": "https://json-schema.org/draft/2020-12/schema",
			"kind": "user-schema",
			"metaSchema": "%s/user-schema.json",
			"objectType": %q,
			"type": "object",
			"x-auth-methods": %s,
			"x-identifier": "email",
			"properties": {"email": {"type": "string", "format": "email", "x-unique": "project"}}
		}`, helpers.BuiltinSchemaBaseURL, c.objectType, c.authMethods)}},
		FlowDefinitions: []service.BuildFlowDefinition{{Request: service.FlowDefinitionRequest{
			ProjectID:     projectID,
			Name:          "lockout-login",
			SchemaVersion: "1.0.0",
			UserSchema:    c.objectType,
			Purposes:      map[string]string{"login": "identify"},
			Steps:         steps,
		}}},
	}
	if c.mfa {
		input.Policies = []service.BuildPolicy{
			{Index: 0, Name: domain.PolicyAuthentication, Config: map[string]any{"mfa_enabled": true}},
			{Index: 1, Name: domain.PolicyFactorEnrollment, Config: map[string]any{"first_enrollment": "none"}},
		}
	}
	return input
}

// lockoutRelease builds config into a release of the project and returns its
// id and the revision of the schema it pins.
func lockoutRelease(t *testing.T, projectID string, config lockoutConfig) (releaseID, schemaURL string) {
	t.Helper()
	built, err := harness.EnsureReleaseService(t).Build(t.Context(), config.build(projectID))
	require.NoError(t, err)
	pin, ok := built.Release.Pins(domain.ReleasePointerKindSchema)[config.objectType]
	require.True(t, ok, "the release pins the user schema")
	return built.Release.ID, pin.RevisionID
}

// lockoutDeploy deploys a release to the project's primary origins through the
// API.
func lockoutDeploy(t *testing.T, client *helpers.ApiClient, projectID, releaseID string) api.CreateDeploymentRes {
	t.Helper()
	resp, err := client.CreateDeployment(t.Context(), &api.CreateDeploymentRequest{
		ReleaseID: api.NewOptReleaseID(api.ReleaseID(releaseID)),
		Targets:   primaryTargets(),
	}, api.CreateDeploymentParams{ProjectID: api.ProjectID(projectID)})
	require.NoError(t, err)
	return resp
}

// lockoutUser creates an active user of the schema revision. A password gives
// them one; a passkey registers one.
func lockoutUser(t *testing.T, project *domain.Project, team *domain.Team, schemaURL, id string, password, passkey bool) {
	t.Helper()
	createAttemptUser(t, project, team, schemaURL, id, map[string]string{"email": id + "@example.com"})
	if password {
		setAttemptPassword(t, project, id, "very-good-password-1")
	}
	if passkey {
		harness.RegisterPasskey(t, project.ID, id, "laptop")
	}
}

func assertLockoutRefused(t *testing.T, resp api.CreateDeploymentRes, mentions ...string) {
	t.Helper()
	status, code, _, ok := errorResponseParts(t, resp)
	require.True(t, ok, helpers.MustMarshal(t, resp))
	assert.Equal(t, 400, status, helpers.MustMarshal(t, resp))
	assert.Equal(t, domain.ErrDeploymentInvalid().Code, code, helpers.MustMarshal(t, resp))
	for _, text := range mentions {
		assert.Contains(t, helpers.MustMarshal(t, resp), text)
	}
}

func assertLockoutAccepted(t *testing.T, resp api.CreateDeploymentRes) {
	t.Helper()
	require.IsType(t, &api.CreateDeploymentCreated{}, resp, helpers.MustMarshal(t, resp))
}

var (
	passkeyOnly       = []domain.FlowStepAction{{Name: "passkey", Kind: domain.FlowActionKindPasskey, Primary: true}}
	passkeyOrRegister = []domain.FlowStepAction{
		{Name: "passkey", Kind: domain.FlowActionKindPasskey, Primary: true},
		{Name: "passkey_register", Kind: domain.FlowActionKindPasskeyRegister},
	}
	identifyPasskey = []domain.FlowStepAction{{Name: "passkey", Kind: domain.FlowActionKindPasskey}}
)

// TestDeploymentLockout deploys a configuration, creates users who can sign in
// under it, then deploys a second one. A deploy that would leave some of them
// unable to sign in is refused, naming them; any other is accepted.
func TestDeploymentLockout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// first and second are the configurations deployed in turn.
		first, second lockoutConfig
		// passwordUsers and passkeyUsers are created under the first one.
		passwordUsers, passkeyUsers int
		// refused lists what the refusal says; nil means the deploy is accepted.
		refused []string
	}{
		{
			name:          "MFA on with a passkey step that cannot register one refuses password-only users",
			first:         lockoutConfig{objectType: lockoutUsers, authMethods: lockoutBoth},
			second:        lockoutConfig{objectType: lockoutUsers, authMethods: lockoutBoth, mfa: true, passkeyActions: passkeyOnly},
			passwordUsers: 2,
			refused:       []string{"2 users", lockoutUsers, "[password]"},
		},
		{
			name:          "the same step offering to register a passkey is accepted",
			first:         lockoutConfig{objectType: lockoutUsers, authMethods: lockoutBoth},
			second:        lockoutConfig{objectType: lockoutUsers, authMethods: lockoutBoth, mfa: true, passkeyActions: passkeyOrRegister},
			passwordUsers: 2,
		},
		{
			name:         "turning passkeys off refuses a user who holds only a passkey",
			first:        lockoutConfig{objectType: lockoutUsers, authMethods: lockoutBoth, identifyActions: identifyPasskey},
			second:       lockoutConfig{objectType: lockoutUsers, authMethods: lockoutPassword},
			passkeyUsers: 1,
			refused:      []string{"1 users", lockoutUsers, "[passkey]"},
		},
		{
			name:          "a flow moved to another schema refuses the users of the first",
			first:         lockoutConfig{objectType: lockoutUsers, authMethods: lockoutBoth},
			second:        lockoutConfig{objectType: lockoutOtherUsers, authMethods: lockoutBoth},
			passwordUsers: 3,
			refused:       []string{"3 users", lockoutUsers, "[password]"},
		},
		{
			name:          "a changed text key is accepted",
			first:         lockoutConfig{objectType: lockoutUsers, authMethods: lockoutBoth, textKey: "identify.action.continue"},
			second:        lockoutConfig{objectType: lockoutUsers, authMethods: lockoutBoth, textKey: "identify.action.next"},
			passwordUsers: 2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			project, team := uvProject(t)
			client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
			require.NoError(t, err)
			harness.SetProjectSecretOnApiClient(t, client, project)

			firstID, schemaURL := lockoutRelease(t, project.ID, tt.first)
			assertLockoutAccepted(t, lockoutDeploy(t, client, project.ID, firstID))
			for i := range tt.passwordUsers {
				lockoutUser(t, project, team, schemaURL, fmt.Sprintf("user_pw%02d", i), true, false)
			}
			for i := range tt.passkeyUsers {
				lockoutUser(t, project, team, schemaURL, fmt.Sprintf("user_pk%02d", i), false, true)
			}

			secondID, _ := lockoutRelease(t, project.ID, tt.second)
			resp := lockoutDeploy(t, client, project.ID, secondID)
			if tt.refused == nil {
				assertLockoutAccepted(t, resp)
				return
			}
			assertLockoutRefused(t, resp, tt.refused...)
		})
	}
}

// TestDeploymentLockoutSkipsAReplay deploys a release before any user exists,
// creates users it would lock out, and sends the same deploy again: the replay
// changes nothing, so it returns the deployment instead of a lockout refusal.
func TestDeploymentLockoutSkipsAReplay(t *testing.T) {
	t.Parallel()
	project, team := uvProject(t)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	releaseID, schemaURL := lockoutRelease(t, project.ID, lockoutConfig{objectType: lockoutUsers, authMethods: lockoutBoth, mfa: true, passkeyActions: passkeyOnly})
	assertLockoutAccepted(t, lockoutDeploy(t, client, project.ID, releaseID))
	lockoutUser(t, project, team, schemaURL, "user_replay", true, false)

	resp := lockoutDeploy(t, client, project.ID, releaseID)

	_, _, _, failed := errorResponseParts(t, resp)
	assert.False(t, failed, helpers.MustMarshal(t, resp))
}
