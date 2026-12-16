package flowengine

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestApplyEnrolledCredentials_PrefersPasskeyPrimaryOverNavigate(t *testing.T) {
	t.Parallel()
	actions := []StepAction{
		{Name: "forgot_password", Kind: domain.FlowActionKindNavigate},
		{Name: ActionPasskey, Kind: domain.FlowActionKindPasskey},
	}
	fields, out, providers := applyEnrolledCredentials(
		nil,
		actions,
		nil,
		enrolledCredentials{passkey: true},
	)
	assert.Empty(t, fields)
	assert.Empty(t, providers)
	require.Len(t, out, 2)
	var passkey, forgot *StepAction
	for i := range out {
		switch out[i].Name {
		case ActionPasskey:
			passkey = &out[i]
		case "forgot_password":
			forgot = &out[i]
		}
	}
	require.NotNil(t, passkey)
	require.NotNil(t, forgot)
	assert.True(t, passkey.Primary, "passkey must become primary, not navigate")
	assert.False(t, forgot.Primary)
}

func TestApplyEnrolledCredentials_KeepsSubmitWhenOtherFieldsRemain(t *testing.T) {
	t.Parallel()
	fields := []domain.FlowField{
		{Name: "x-auth-methods#password", Challenge: domain.FlowFieldChallengePassword},
		{Name: "x-auth-methods#invitation", Type: domain.FlowFieldTypeHidden},
	}
	actions := []StepAction{
		{Name: ActionSubmit, Kind: domain.FlowActionKindSubmit, Primary: true},
	}
	outFields, outActions, _ := applyEnrolledCredentials(
		fields,
		actions,
		nil,
		enrolledCredentials{password: false},
	)
	require.Len(t, outFields, 1)
	assert.Equal(t, "x-auth-methods#invitation", outFields[0].Name)
	require.Len(t, outActions, 1)
	assert.Equal(t, ActionSubmit, outActions[0].Name)
}
