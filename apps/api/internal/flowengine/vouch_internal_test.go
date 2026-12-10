package flowengine

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestVouchTerminal(t *testing.T) {
	t.Parallel()
	redirect := domain.FlowStepCompleteRedirect
	signup := domain.FlowDefinitionPurposeRegister
	switchFlow := domain.Switch
	def := &domain.FlowDefinition{
		ID: "login",
		Steps: []domain.FlowDefinitionStep{
			{Name: "elsewhere", Complete: &redirect},
			{Name: "identifier", Transitions: map[string]domain.FlowStepTransition{
				"submit":   {Target: "password"},
				"register": {Purpose: &signup, Target: "signup"},
				"reset":    {Action: &switchFlow, Target: "reset-flow"},
			}},
			{Name: "password", Transitions: map[string]domain.FlowStepTransition{
				"submit": {Target: "done"},
				"back":   {Target: "identifier"},
			}},
			{Name: "signup", Complete: &redirect},
			{Name: "done", Complete: &redirect},
		},
	}

	from, ok := def.FindStep("identifier")
	require.True(t, ok)
	terminal, ok := vouchTerminal(def, from)
	require.True(t, ok)
	assert.Equal(t, "done", terminal.Name, "the terminal a sign-in reaches, not a re-purposed or another flow's")

	lone := &domain.FlowDefinition{ID: "lone", Steps: []domain.FlowDefinitionStep{
		{Name: "start"},
		{Name: "end", Complete: &redirect},
	}}
	start, ok := lone.FindStep("start")
	require.True(t, ok)
	terminal, ok = vouchTerminal(lone, start)
	require.True(t, ok)
	assert.Equal(t, "end", terminal.Name, "the first terminal when no transition reaches one")

	_, ok = vouchTerminal(&domain.FlowDefinition{Steps: []domain.FlowDefinitionStep{{Name: "start"}}}, &domain.FlowDefinitionStep{Name: "start"})
	assert.False(t, ok)
}
