package flowdefinition_test

import (
	"strings"
	"testing"
	"time"

	"github.com/muhlemmer/gu"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/flowdefinition"
)

// Transition action and purpose both survive the Marshal → ToDomain round
// trip; a plain step transition keeps both pointers nil.
func TestContent_TransitionRoundTrip_PreservesActionAndPurpose(t *testing.T) {
	t.Parallel()

	now := time.Unix(1700000000, 0).UTC()
	def := &domain.FlowDefinition{
		ProjectID:  "proj-1",
		ID:         "flow-1",
		Name:       "combined",
		UserSchema: "https://tenant.com/schemas/user.json",
		Purposes: map[domain.FlowDefinitionPurpose]string{
			domain.FlowDefinitionPurposeLogin:    "identifier",
			domain.FlowDefinitionPurposeRegister: "register",
		},
		Steps: []domain.FlowDefinitionStep{
			{
				Name:   "identifier",
				Fields: []domain.Field{"email"},
				Actions: []domain.FlowStepAction{
					{Name: "submit", Kind: domain.FlowActionKindSubmit, Primary: true},
					{Name: "register", Kind: domain.FlowActionKindNavigate},
					{Name: "recover", Kind: domain.FlowActionKindNavigate},
				},
				Transitions: map[string]domain.FlowStepTransition{
					"submit":   {Target: "done"},
					"register": {Target: "register", Purpose: gu.Ptr(domain.FlowDefinitionPurposeRegister)},
					"recover":  {Target: "recovery-flow", Action: gu.Ptr(domain.Pivot)},
				},
			},
			{
				Name:   "register",
				Fields: []domain.Field{"email"},
				Actions: []domain.FlowStepAction{
					{Name: "submit", Kind: domain.FlowActionKindSubmit, Primary: true},
					{Name: "sign_in", Kind: domain.FlowActionKindNavigate},
				},
				Transitions: map[string]domain.FlowStepTransition{
					"submit":  {Target: "done"},
					"sign_in": {Purpose: gu.Ptr(domain.FlowDefinitionPurposeLogin)},
				},
			},
			{Name: "done", Complete: gu.Ptr(domain.FlowStepCompleteShow)},
		},
	}

	raw, err := flowdefinition.Marshal(def)
	require.NoError(t, err)

	got, err := flowdefinition.ToDomain(
		def.ProjectID, def.ID, def.Name, def.SchemaVersion,
		now, now, raw,
	)
	require.NoError(t, err)

	identifier, ok := got.FindStep("identifier")
	require.True(t, ok)

	purposed := identifier.Transitions["register"]
	require.NotNil(t, purposed.Purpose)
	assert.Equal(t, domain.FlowDefinitionPurposeRegister, *purposed.Purpose)
	assert.Nil(t, purposed.Action)
	assert.Equal(t, "register", purposed.Target)

	pivot := identifier.Transitions["recover"]
	require.NotNil(t, pivot.Action)
	assert.Equal(t, domain.Pivot, *pivot.Action)
	assert.Nil(t, pivot.Purpose)

	plain := identifier.Transitions["submit"]
	assert.Nil(t, plain.Action)
	assert.Nil(t, plain.Purpose)

	// A purpose-only transition is stored without a "target" key; it decodes
	// to an empty Target either way.
	assert.NotContains(t, string(raw), `"target":""`)
	register, ok := got.FindStep("register")
	require.True(t, ok)
	purposeOnly := register.Transitions["sign_in"]
	require.NotNil(t, purposeOnly.Purpose)
	assert.Equal(t, domain.FlowDefinitionPurposeLogin, *purposeOnly.Purpose)
	assert.Empty(t, purposeOnly.Target)
}

// An unknown purpose string in stored JSON is a decode error, not a
// silent default.
func TestContent_UnknownTransitionPurposeRejected(t *testing.T) {
	t.Parallel()

	raw := []byte(`{
		"user_schema": "https://tenant.com/schemas/user.json",
		"purposes": {"login": "identifier"},
		"steps": [{
			"name": "identifier",
			"transitions": {"next": {"target": "identifier", "purpose": "shopping"}}
		}]
	}`)

	_, err := flowdefinition.ToDomain(
		"proj-1", "flow-1", "combined", "1",
		time.Unix(1700000000, 0), time.Unix(1700000000, 0), raw,
	)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `invalid purpose "shopping"`)
}

// Steps reference identity provider connections by slug: Marshal stores the
// slugs as given, in order, and ToDomain reads them back unchanged.
func TestContent_SSOProvidersRoundTrip_StoresSlugs(t *testing.T) {
	t.Parallel()

	now := time.Unix(1700000000, 0).UTC()
	def := &domain.FlowDefinition{
		ProjectID:  "proj-1",
		ID:         "flow-1",
		Name:       "login",
		UserSchema: "https://tenant.com/schemas/user.json",
		Purposes: map[domain.FlowDefinitionPurpose]string{
			domain.FlowDefinitionPurposeLogin: "identifier",
		},
		Steps: []domain.FlowDefinitionStep{
			{
				Name:         "identifier",
				SSOProviders: []string{"google", "corp_idp"},
				Transitions: map[string]domain.FlowStepTransition{
					"sso_authenticated": {Target: "done"},
				},
			},
			{Name: "done", Complete: gu.Ptr(domain.FlowStepCompleteRedirect)},
		},
	}

	raw, err := flowdefinition.Marshal(def)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"sso_providers":["google","corp_idp"]`)

	got, err := flowdefinition.ToDomain(
		def.ProjectID, def.ID, def.Name, "1",
		now, now, raw,
	)
	require.NoError(t, err)
	assert.Equal(t, []string{"google", "corp_idp"}, got.Steps[0].SSOProviders)
}

// The team connection switch survives the round trip, and a step without it
// stores no key, so revisions written before the switch read back the same.
func TestContent_SSOTeamConnectionRoundTrip(t *testing.T) {
	t.Parallel()

	now := time.Unix(1700000000, 0).UTC()
	def := &domain.FlowDefinition{
		ProjectID:  "proj-1",
		ID:         "flow-1",
		Name:       "login",
		UserSchema: "https://tenant.com/schemas/user.json",
		Purposes: map[domain.FlowDefinitionPurpose]string{
			domain.FlowDefinitionPurposeLogin: "identifier",
		},
		Steps: []domain.FlowDefinitionStep{
			{
				Name:              "identifier",
				SSOTeamConnection: true,
				Transitions: map[string]domain.FlowStepTransition{
					"sso_authenticated": {Target: "done"},
				},
			},
			{Name: "done", Complete: gu.Ptr(domain.FlowStepCompleteRedirect)},
		},
	}

	raw, err := flowdefinition.Marshal(def)
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(raw), `"sso_team_connection"`), "only the step with the switch stores it")
	assert.Contains(t, string(raw), `"sso_team_connection":true`)

	got, err := flowdefinition.ToDomain(
		def.ProjectID, def.ID, def.Name, "1",
		now, now, raw,
	)
	require.NoError(t, err)
	assert.True(t, got.Steps[0].SSOTeamConnection)
	assert.False(t, got.Steps[1].SSOTeamConnection)
}

// Revisions are immutable, and those stored before steps referenced
// connections by slug hold {id, name, template} objects. They still load,
// each object read as its id.
func TestContent_LegacySSOProviderObjectsDecodeAsSlugs(t *testing.T) {
	t.Parallel()

	raw := []byte(`{
		"user_schema": "https://tenant.com/schemas/user.json",
		"purposes": {"login": "identifier"},
		"steps": [{
			"name": "identifier",
			"sso_providers": [
				{"id": "google", "name": "Google", "template": "google"},
				"corp_idp"
			],
			"transitions": {"sso_authenticated": {"target": "identifier"}}
		}]
	}`)

	got, err := flowdefinition.ToDomain(
		"proj-1", "flow-1", "login", "1",
		time.Unix(1700000000, 0), time.Unix(1700000000, 0), raw,
	)
	require.NoError(t, err)
	assert.Equal(t, []string{"google", "corp_idp"}, got.Steps[0].SSOProviders)
}

// An sso_providers entry that yields no slug is a decode error, not an empty
// slug that loads and never resolves. JSON null and {} both decode without
// error on their own, so they need the explicit check.
func TestContent_MalformedSSOProviderRejected(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		entry   string
		wantErr string
	}{
		{"number", `42`, "want a connection slug or an {id} object"},
		{"null", `null`, "want a non-empty connection slug"},
		{"empty string", `""`, "want a non-empty connection slug"},
		{"object without id", `{}`, "want a non-empty connection slug"},
		{"object with empty id", `{"id": "", "name": "Google"}`, "want a non-empty connection slug"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			raw := []byte(`{
				"user_schema": "https://tenant.com/schemas/user.json",
				"purposes": {"login": "identifier"},
				"steps": [{"name": "identifier", "sso_providers": [` + tt.entry + `]}]
			}`)

			_, err := flowdefinition.ToDomain(
				"proj-1", "flow-1", "login", "1",
				time.Unix(1700000000, 0), time.Unix(1700000000, 0), raw,
			)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}
