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

// Check evaluates the policy over the checks of a sign-in. refusing reports
// that the caller refuses its operation on a denial: only then is the
// decision recorded, for userID. An evaluation that only reports state runs
// on every read, so it records no event.
func (p *AuthenticationPolicy) Check(ctx context.Context, projectID, userID string, checks []domain.AuthCheck, refusing bool) (policy.Decision, error) {
	bound, err := p.bind(ctx, projectID)
	if err != nil {
		return policy.Decision{}, err
	}
	recording := recordNothing
	if refusing {
		recording = recordDecision
	}
	return bound.evaluate(ctx, decisionSubject{userID: userID}, recording, map[string]any{
		"proof": map[string]any{"factor_types": domain.FactorTypes(checks)},
	})
}
