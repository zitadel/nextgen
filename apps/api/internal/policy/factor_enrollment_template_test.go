package policy_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/policy"
)

const factorEnrollment = "factor_enrollment"

func TestFactorEnrollment_Bind(t *testing.T) {
	e, err := policy.New()
	require.NoError(t, err)

	tests := []struct {
		name        string
		config      string
		wantSetting string // the setting the refusal names; empty when accepted
	}{
		{name: "empty config", config: `{}`},
		{name: "first enrollment after an existing method", config: `{"first_enrollment": "none"}`},
		{name: "a link lifetime", config: `{"factor_enrollment_link_seconds": 86400}`},
		{name: "both settings", config: `{"first_enrollment": "none", "factor_enrollment_link_seconds": 86400}`},
		{name: "first enrollment by an administrator", config: `{"first_enrollment": "admin"}`, wantSetting: "first_enrollment"},
		{name: "a zero link lifetime", config: `{"factor_enrollment_link_seconds": 0}`, wantSetting: "factor_enrollment_link_seconds"},
		{name: "a negative link lifetime", config: `{"factor_enrollment_link_seconds": -1}`, wantSetting: "factor_enrollment_link_seconds"},
		{name: "a fractional link lifetime", config: `{"factor_enrollment_link_seconds": 1.5}`, wantSetting: "factor_enrollment_link_seconds"},
		{name: "a link lifetime as a string", config: `{"factor_enrollment_link_seconds": "60"}`, wantSetting: "factor_enrollment_link_seconds"},
		{name: "a link lifetime above the maximum", config: `{"factor_enrollment_link_seconds": 2147483648}`, wantSetting: "factor_enrollment_link_seconds"},
		{name: "a setting the template does not define", config: `{"max_age_seconds": 60}`, wantSetting: "max_age_seconds"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inst, err := policy.ParseInstance([]byte(`{"kind":"policy","policy":"factor_enrollment","config":` + tt.config + `}`))
			require.NoError(t, err)
			b, err := e.Bind(t.Context(), factorEnrollment, inst)
			if tt.wantSetting != "" {
				require.ErrorIs(t, err, policy.ErrInvalidInstance)
				violations := policy.Violations(err)
				require.Len(t, violations, 1)
				assert.Equal(t, tt.wantSetting, violations[0].Setting)
				return
			}
			require.NoError(t, err)
			// The rules are placeholders until enrollment reads the policy:
			// they read no context and hold for every accepted value.
			d, err := b.Evaluate(t.Context(), map[string]any{})
			require.NoError(t, err)
			assert.True(t, d.Allow)
			assert.Empty(t, d.Violations)
		})
	}
}
