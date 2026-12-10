package policy_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/policy"
)

const authentication = "authentication"

func TestAuthentication_Bind(t *testing.T) {
	e, err := policy.New()
	require.NoError(t, err)

	tests := []struct {
		name        string
		config      string
		wantSetting string // the setting the refusal names; empty when accepted
	}{
		{name: "empty config", config: `{}`},
		{name: "mfa required", config: `{"mfa_enabled": true}`},
		{name: "mfa not required", config: `{"mfa_enabled": false}`},
		{name: "mfa as a string", config: `{"mfa_enabled": "yes"}`, wantSetting: "mfa_enabled"},
		{name: "a setting the template does not define", config: `{"phishing_resistance_enabled": true}`, wantSetting: "phishing_resistance_enabled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inst, err := policy.ParseInstance([]byte(`{"kind":"policy","policy":"authentication","config":` + tt.config + `}`))
			require.NoError(t, err)
			b, err := e.Bind(t.Context(), authentication, inst)
			if tt.wantSetting != "" {
				require.ErrorIs(t, err, policy.ErrInvalidInstance)
				violations := policy.Violations(err)
				require.Len(t, violations, 1)
				assert.Equal(t, tt.wantSetting, violations[0].Setting)
				return
			}
			require.NoError(t, err)
			// The rule is a placeholder until sign-in reads the policy: it
			// reads no context and holds for every value.
			d, err := b.Evaluate(t.Context(), map[string]any{})
			require.NoError(t, err)
			assert.True(t, d.Allow)
			assert.Empty(t, d.Violations)
		})
	}
}
