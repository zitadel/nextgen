package flowengine

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestVouchLanding(t *testing.T) {
	t.Parallel()
	redirect := domain.FlowStepCompleteRedirect
	signup := domain.FlowDefinitionPurposeRegister
	switchFlow := domain.Switch
	submit := []domain.FlowStepAction{{Name: "submit", Kind: domain.FlowActionKindSubmit}}
	password := []domain.Field{domain.FlowFieldPassword}

	tests := []struct {
		name  string
		steps []domain.FlowDefinitionStep
		from  string
		want  string
	}{
		{
			name: "the terminal a password sign-in reaches, not a re-purposed or another flow's",
			steps: []domain.FlowDefinitionStep{
				{Name: "elsewhere", Complete: &redirect},
				{Name: "identifier", Fields: []domain.Field{"email"}, Actions: submit, Transitions: map[string]domain.FlowStepTransition{
					"submit":   {Target: "password"},
					"register": {Purpose: &signup, Target: "signup"},
					"reset":    {Action: &switchFlow, Target: "reset-flow"},
				}},
				{Name: "password", Fields: password, Actions: submit, Transitions: map[string]domain.FlowStepTransition{
					"submit": {Target: "done"},
				}},
				{Name: "signup", Complete: &redirect},
				{Name: "done", Complete: &redirect},
			},
			from: "identifier",
			want: "done",
		},
		{
			name: "a passkey offered beside the identifier",
			steps: []domain.FlowDefinitionStep{
				{Name: "identifier", Actions: []domain.FlowStepAction{{Name: "passkey", Kind: domain.FlowActionKindPasskey}}, Transitions: map[string]domain.FlowStepTransition{
					"passkey": {Target: "done"},
				}},
				{Name: "done", Complete: &redirect},
			},
			from: "identifier",
			want: "done",
		},
		{
			name: "a provider's sign-in",
			steps: []domain.FlowDefinitionStep{
				{Name: "sso", SSOProviders: []string{"okta"}, Transitions: map[string]domain.FlowStepTransition{
					domain.FlowImplicitOutcomeSSOAuthenticated: {Target: "done"},
				}},
				{Name: "done", Complete: &redirect},
			},
			from: "sso",
			want: "done",
		},
		{
			name: "a passkey offer the person may skip",
			steps: []domain.FlowDefinitionStep{
				{Name: "password", Fields: password, Actions: submit, Transitions: map[string]domain.FlowStepTransition{
					"submit": {Target: "offer"},
				}},
				{Name: "offer", Actions: []domain.FlowStepAction{
					{Name: "passkey", Kind: domain.FlowActionKindPasskey},
					{Name: "skip", Kind: domain.FlowActionKindNavigate},
				}, Transitions: map[string]domain.FlowStepTransition{
					"passkey": {Target: "done"},
					"skip":    {Target: "done"},
				}},
				{Name: "done", Complete: &redirect},
			},
			from: "password",
			want: "done",
		},
		{
			name: "a second factor the flow asks for: the vouch stands for the first only",
			steps: []domain.FlowDefinitionStep{
				{Name: "password", Fields: password, Actions: submit, Transitions: map[string]domain.FlowStepTransition{
					"submit": {Target: "second"},
				}},
				{Name: "second", Actions: []domain.FlowStepAction{{Name: "passkey", Kind: domain.FlowActionKindPasskey}}, Transitions: map[string]domain.FlowStepTransition{
					"passkey": {Target: "done"},
				}},
				{Name: "done", Complete: &redirect},
			},
			from: "password",
			want: "second",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			def := &domain.FlowDefinition{ID: "login", Steps: tt.steps}
			from, ok := def.FindStep(tt.from)
			require.True(t, ok)
			landing, ok := vouchLanding(def, from)
			require.True(t, ok)
			assert.Equal(t, tt.want, landing.Name)
		})
	}

	t.Run("no credential reaches a step", func(t *testing.T) {
		t.Parallel()
		def := &domain.FlowDefinition{ID: "lone", Steps: []domain.FlowDefinitionStep{
			{Name: "start", Transitions: map[string]domain.FlowStepTransition{"next": {Target: "end"}}},
			{Name: "end", Complete: &redirect},
		}}
		start, ok := def.FindStep("start")
		require.True(t, ok)
		_, ok = vouchLanding(def, start)
		assert.False(t, ok, "a terminal reached with no credential is not a sign-in")
	})
}

func TestVouchablePurpose(t *testing.T) {
	t.Parallel()
	for _, p := range domain.FlowDefinitionPurposeValues() {
		want := p == domain.FlowDefinitionPurposeLogin || p == domain.FlowDefinitionPurposeRegister
		assert.Equal(t, want, vouchablePurpose(p), p.String())
	}
}
