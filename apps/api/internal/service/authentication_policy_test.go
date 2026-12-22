package service_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

func TestNewAuthenticationPolicy_RequiresAListedOperation(t *testing.T) {
	gates := service.NewPolicyGates(mustPolicyEngine(t), service.NoPolicyResolver{}, nil)
	for _, operation := range []string{"auth.attempt.hand_off", "token.refresh", "session.read"} {
		_, err := service.NewAuthenticationPolicy(gates, operation)
		require.NoError(t, err, operation)
	}
	_, err := service.NewAuthenticationPolicy(gates, "user.create")
	require.ErrorContains(t, err, `does not list operation "user.create"`)
}

func TestAuthenticationPolicy_Check(t *testing.T) {
	password := []domain.AuthCheck{&domain.AuthFactorPassword{}}
	passkeyUV := []domain.AuthCheck{&domain.AuthFactorPasskey{UserVerified: true}}
	tests := []struct {
		name     string
		resolver service.PolicyResolver
		checks   []domain.AuthCheck
		allow    bool
	}{
		{name: "no policy", resolver: service.NoPolicyResolver{}, checks: password, allow: true},
		{name: "mfa required, one factor type", resolver: userCreatePolicy{config: map[string]any{"mfa_enforced": true}}, checks: password},
		{name: "mfa required, two factor types", resolver: userCreatePolicy{config: map[string]any{"mfa_enforced": true}}, checks: passkeyUV, allow: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gate, err := service.NewAuthenticationPolicy(service.NewPolicyGates(mustPolicyEngine(t), tt.resolver, nil), "auth.attempt.hand_off")
			require.NoError(t, err)
			decision, err := gate.Check(t.Context(), "project", "", tt.checks, false)
			require.NoError(t, err)
			assert.Equal(t, tt.allow, decision.Allow)
			if tt.allow {
				assert.Empty(t, decision.Violations)
				return
			}
			assert.Equal(t, map[string]any{"mfa": true}, decision.Violations)
		})
	}
}

func TestAuthenticationPolicy_FailsClosed(t *testing.T) {
	gate, err := service.NewAuthenticationPolicy(service.NewPolicyGates(mustPolicyEngine(t), failingPolicy{}, nil), "auth.attempt.hand_off")
	require.NoError(t, err)
	_, err = gate.Check(t.Context(), "project", "", nil, false)
	require.ErrorIs(t, err, domain.ErrInternal(nil))
}
