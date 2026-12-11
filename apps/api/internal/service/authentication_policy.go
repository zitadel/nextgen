package service

import (
	"context"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
)

// AuthenticationPolicy is the gate for one of the operations the
// [domain.PolicyAuthentication] template lists: whether the checks of a
// sign-in prove what the project's policy asks for (ADR 097 §5).
type AuthenticationPolicy struct {
	operationGate
}

// NewAuthenticationPolicy builds the gate for one operation. It fails when
// the catalog has no template for the policy or the template does not list
// the operation.
func NewAuthenticationPolicy(gates *PolicyGates, operation string) (*AuthenticationPolicy, error) {
	gate, err := gates.Gate(domain.PolicyAuthentication, operation)
	if err != nil {
		return nil, err
	}
	return &AuthenticationPolicy{gate}, nil
}

// Check evaluates the policy over the checks of a sign-in. It records no
// event: no operation refuses on the decision yet.
func (p *AuthenticationPolicy) Check(ctx context.Context, projectID string, checks []domain.AuthCheck) (policy.Decision, error) {
	bound, err := p.bind(ctx, projectID)
	if err != nil {
		return policy.Decision{}, err
	}
	return bound.evaluate(ctx, decisionSubject{}, recordNothing, map[string]any{
		"proof": map[string]any{"factor_types": domain.FactorTypes(checks)},
	})
}
