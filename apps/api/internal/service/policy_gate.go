package service

import (
	"context"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
)

// operationGate is what the gates of every operation share: it binds the
// project's instance, evaluates it and records the decision.
type operationGate struct {
	engine    *policy.Engine
	resolver  PolicyResolver
	decisions *PolicyDecisionRecorder
	operation string
	// label names the policy in error messages.
	label string
}

// boundOperation is a project's instance bound for one evaluation.
type boundOperation struct {
	*policy.Bound
	gate      operationGate
	projectID string
	resolved  ResolvedPolicy
}

// bind resolves the project's policy and binds it to the template. A policy
// that cannot be read, or a stored instance the current template rejects,
// fails closed: the compatibility test is meant to prevent the latter, and
// refusing is the only safe answer when it happens anyway.
func (g operationGate) bind(ctx context.Context, projectID string) (boundOperation, error) {
	resolved, err := g.resolver.ResolvePolicy(ctx, projectID, g.operation)
	if err != nil {
		return boundOperation{}, domain.ErrInternal(err).WithMessage("failed to resolve the " + g.label + " policy")
	}
	bound, err := g.engine.Bind(ctx, g.operation, resolved.Instance)
	if err != nil {
		return boundOperation{}, domain.ErrInternal(err).WithMessage("failed to bind the " + g.label + " policy")
	}
	return boundOperation{Bound: bound, gate: g, projectID: projectID, resolved: resolved}, nil
}

// evaluate decides on the request context and records the decision. early
// marks an evaluation whose allowed decision is not the operation's: a check
// ahead of the operation's own, which evaluates again, or one a domain guard
// refuses anyway. Its allowed decision is not recorded, so an admitted
// operation leaves one event.
func (b boundOperation) evaluate(ctx context.Context, subject decisionSubject, early bool, requestContext map[string]any) (policy.Decision, error) {
	decision, err := b.Evaluate(ctx, requestContext)
	if err != nil {
		return policy.Decision{}, domain.ErrInternal(err).WithMessage("failed to evaluate the " + b.gate.label + " policy")
	}
	if !decision.Allow || !early {
		b.gate.decisions.recordDecision(ctx, b.projectID, subject, b.resolved, decision)
	}
	return decision, nil
}
