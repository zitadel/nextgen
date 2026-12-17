package lockout_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	flowdefinitions "github.com/zitadel/nextgen/api/openapi/endpoints/flow_definitions"
	"github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/lockout"
)

const serverURL = "https://zitadel.test"

func defaultContent(t *testing.T) domain.ReleaseContent {
	t.Helper()
	objectType := "human-user"
	flows, err := flowdefinitions.DefaultLoginFlowDefinitions(serverURL, "proj")
	require.NoError(t, err)
	return domain.ReleaseContent{
		Schemas: []*domain.JSONSchema{{
			ProjectID:  "proj",
			URL:        schemas.DefaultHumanUserSchemaURL(serverURL),
			ObjectType: &objectType,
			Schema:     schemas.DefaultHumanUserSchema(serverURL),
		}},
		FlowDefinitions: flows,
	}
}

func TestFromRelease_DefaultLogin(t *testing.T) {
	input, err := lockout.FromRelease(defaultContent(t))
	require.NoError(t, err)

	assert.False(t, input.MFAEnabled)
	assert.Equal(t, map[string]lockout.Schema{
		"human-user": {Methods: []string{"password", "passkey"}, Required: []string{"email"}, Asked: []string{"email"}},
	}, input.Schemas)
	require.Len(t, input.Flows, 1)
	flow := input.Flows[0]
	assert.Equal(t, "default-login", flow.Name)
	assert.Equal(t, "human-user", flow.Schema)
	assert.Equal(t, "identifier", flow.Entry)
	assert.Equal(t, map[string]lockout.Step{
		"identifier": {Moves: []lockout.Move{
			{Kind: "submit", Needs: "nothing", NeedsFields: []string{"email"}, To: "password"},
		}},
		"password": {Moves: []lockout.Move{{Kind: "submit", Needs: "password", To: "done"}}},
		"register": {Moves: []lockout.Move{
			{Kind: "submit", Needs: "nothing", NeedsFields: []string{"email"}, To: "register-password"},
			{Kind: "navigate", Needs: "nothing", To: "identifier"},
		}},
		"register-password": {Moves: []lockout.Move{{Kind: "submit", Needs: "password", To: "done"}}},
		"done":              {Complete: true},
	}, flow.Steps)
}

func TestFromRelease_DefaultLoginLetsPasswordUsersIn(t *testing.T) {
	input, err := lockout.FromRelease(defaultContent(t))
	require.NoError(t, err)
	input.UserKinds = []lockout.UserKind{{Schema: "human-user", Has: []string{"password"}, Count: 3}}

	findings, err := lockout.Check(t.Context(), input)
	require.NoError(t, err)
	assert.Empty(t, findings)
}

func TestFromRelease_MFAWithoutAPasskeyPathLocksOutPasswordUsers(t *testing.T) {
	content := defaultContent(t)
	content.Policies = []*domain.Policy{{Name: domain.PolicyAuthentication, Config: []byte(`{"mfa_enabled": true}`)}}
	input, err := lockout.FromRelease(content)
	require.NoError(t, err)
	assert.True(t, input.MFAEnabled)
	input.UserKinds = []lockout.UserKind{{Schema: "human-user", Has: []string{"password"}, Count: 3}}

	findings, err := lockout.Check(t.Context(), input)
	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, int64(3), findings[0].Users)
}

func TestFromRelease_SkipsFlowsWithoutALoginPurpose(t *testing.T) {
	content := defaultContent(t)
	delete(content.FlowDefinitions[0].Purposes, domain.FlowDefinitionPurposeLogin)

	input, err := lockout.FromRelease(content)
	require.NoError(t, err)
	assert.Empty(t, input.Flows)
}

func TestFromRelease_SSOMove(t *testing.T) {
	content := defaultContent(t)
	steps := content.FlowDefinitions[0].Steps
	steps[0].SSOProviders = []string{"github", "okta"}
	steps[0].Transitions[domain.FlowImplicitOutcomeSSOAuthenticated] = domain.FlowStepTransition{Target: "done"}

	input, err := lockout.FromRelease(content)
	require.NoError(t, err)
	moves := input.Flows[0].Steps["identifier"].Moves
	assert.Contains(t, moves, lockout.Move{Kind: "sso", Needs: "sso:github", To: "done"})
	assert.Contains(t, moves, lockout.Move{Kind: "sso", Needs: "sso:okta", To: "done"})
	assert.NotContains(t, moves, lockout.Move{Kind: "sso", Needs: "sso", To: "done"}, "a move needs one connection, never any")
}
