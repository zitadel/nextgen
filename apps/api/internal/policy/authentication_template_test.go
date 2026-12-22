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
		{name: "mfa required", config: `{"mfa_enforced": true}`},
		{name: "mfa not required", config: `{"mfa_enforced": false}`},
		{name: "mfa as a string", config: `{"mfa_enforced": "yes"}`, wantSetting: "mfa_enforced"},
		{name: "a setting the template does not define", config: `{"phishing_resistance_enabled": true}`, wantSetting: "phishing_resistance_enabled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inst, err := policy.ParseInstance([]byte(`{"kind":"policy","policy":"authentication","config":` + tt.config + `}`))
			require.NoError(t, err)
			_, err = e.Bind(t.Context(), authentication, inst)
			if tt.wantSetting != "" {
				require.ErrorIs(t, err, policy.ErrInvalidInstance)
				violations := policy.Violations(err)
				require.Len(t, violations, 1)
				assert.Equal(t, tt.wantSetting, violations[0].Setting)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestAuthentication_Mfa(t *testing.T) {
	e, err := policy.New()
	require.NoError(t, err)

	tests := []struct {
		name        string
		config      string
		factorTypes int
		allow       bool
	}{
		{name: "not set, no factor type", config: `{}`, factorTypes: 0, allow: true},
		{name: "not required, one factor type", config: `{"mfa_enforced": false}`, factorTypes: 1, allow: true},
		{name: "required, no factor type", config: `{"mfa_enforced": true}`, factorTypes: 0},
		{name: "required, one factor type", config: `{"mfa_enforced": true}`, factorTypes: 1},
		{name: "required, two factor types", config: `{"mfa_enforced": true}`, factorTypes: 2, allow: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inst, err := policy.ParseInstance([]byte(`{"kind":"policy","policy":"authentication","config":` + tt.config + `}`))
			require.NoError(t, err)
			b, err := e.Bind(t.Context(), authentication, inst)
			require.NoError(t, err)
			d, err := b.Evaluate(t.Context(), map[string]any{"proof": map[string]any{"factor_types": tt.factorTypes}})
			require.NoError(t, err)
			assert.Equal(t, tt.allow, d.Allow)
			if tt.allow {
				assert.Empty(t, d.Violations)
				return
			}
			assert.Equal(t, map[string]any{"mfa": true}, d.Violations)
		})
	}
}
