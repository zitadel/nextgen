package service

import (
	"context"
	"fmt"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
)

// ResolvedPolicy is the instance of one policy and the revision it
// was read from, which a recorded decision names. The zero value is no
// policy.
type ResolvedPolicy struct {
	Instance   *policy.Instance
	PolicyID   string
	RevisionID string
}

// PolicyResolver returns the project's instance of the named policy,
// or the zero value when the project has none: no instance means no policy.
type PolicyResolver interface {
	ResolvePolicy(ctx context.Context, projectID, name string) (ResolvedPolicy, error)
}

// NoPolicyResolver resolves no instance for any project, so a gate applies
// only the server's own guards. The server resolves through [PolicyService];
// this stands in where no project's policy matters, such as tests.
type NoPolicyResolver struct{}

func (NoPolicyResolver) ResolvePolicy(context.Context, string, string) (ResolvedPolicy, error) {
	return ResolvedPolicy{}, nil
}

// operationGate is what the gates of every operation share: it binds the
// project's instance, evaluates it and records the decision.
type operationGate struct {
	engine    *policy.Engine
	resolver  PolicyResolver
	decisions *PolicyDecisionRecorder
	// name is the policy the gate evaluates; operation is the operation it
	// gates, which a recorded decision has.
	name      string
	operation string
}

// PolicyGates builds the gate of each operation from what they all share.
type PolicyGates struct {
	engine    *policy.Engine
	resolver  PolicyResolver
	decisions *PolicyDecisionRecorder
}

// NewPolicyGates returns the factory. decisions records the gates' decisions
// as events; nil records none.
func NewPolicyGates(engine *policy.Engine, resolver PolicyResolver, decisions *PolicyDecisionRecorder) *PolicyGates {
	return &PolicyGates{engine: engine, resolver: resolver, decisions: decisions}
}

// Gate returns the gate that evaluates the named policy for one operation. It
// fails when the catalog has no template for the policy, or the template does
// not list the operation, so a renamed template or operation stops the server
// at startup.
func (g *PolicyGates) Gate(name, operation string) (operationGate, error) {
	template, err := g.engine.Template(name)
	if err != nil {
		return operationGate{}, fmt.Errorf("policy gate for %s: %w", name, err)
	}
	if _, ok := template.Operations[operation]; !ok {
		return operationGate{}, fmt.Errorf("policy gate for %s: the template does not list operation %q", name, operation)
	}
	return operationGate{engine: g.engine, resolver: g.resolver, decisions: g.decisions, name: name, operation: operation}, nil
}

// boundOperation is a project's instance bound for one evaluation. The bound
// policy is a field, not embedded, so that evaluate is the one way to decide:
// it records, and policy.Bound.Evaluate does not.
type boundOperation struct {
	policy    *policy.Bound
	gate      operationGate
	projectID string
	resolved  ResolvedPolicy
}

// bind resolves the project's policy and binds it to the template. A policy
// that cannot be read, or a stored instance the current template rejects,
// fails closed: the compatibility test is meant to prevent the latter, and
// refusing is the only safe answer when it happens anyway.
func (g operationGate) bind(ctx context.Context, projectID string) (boundOperation, error) {
	resolved, err := g.resolver.ResolvePolicy(ctx, projectID, g.name)
	if err != nil {
		return boundOperation{}, domain.ErrInternal(err).WithMessage("failed to resolve the policy for " + g.operation)
	}
	bound, err := g.engine.Bind(ctx, g.name, resolved.Instance)
	if err != nil {
		return boundOperation{}, domain.ErrInternal(err).WithMessage("failed to bind the policy for " + g.operation)
	}
	return boundOperation{policy: bound, gate: g, projectID: projectID, resolved: resolved}, nil
}

// decisionRecording says which outcomes of one evaluation are recorded.
type decisionRecording int

const (
	// recordDecision records either outcome: the evaluation is the
	// operation's own.
	recordDecision decisionRecording = iota
	// recordDenial records a denial only: a domain guard refuses the
	// operation anyway, so an allowed decision would not be the operation's.
	recordDenial
	// recordNothing is for a check ahead of the operation's own, which
	// evaluates again. It also runs before the request has paid what the
	// operation costs, such as a sign-up's proof of work, so recording it
	// would let an anonymous caller write events for free.
	recordNothing
)

// evaluate decides on the request context and records the decision, so that
// an admitted operation leaves one allowed event however often it was
// evaluated. subject is the user the decision concerns.
func (b boundOperation) evaluate(ctx context.Context, subject decisionSubject, recording decisionRecording, requestContext map[string]any) (policy.Decision, error) {
	decision, err := b.policy.Evaluate(ctx, requestContext)
	if err != nil {
		return policy.Decision{}, domain.ErrInternal(err).WithMessage("failed to evaluate the policy for " + b.gate.operation)
	}
	if recording == recordDecision || recording == recordDenial && !decision.Allow {
		b.gate.decisions.recordDecision(ctx, b.projectID, b.gate.operation, subject, b.resolved, decision)
	}
	return decision, nil
}
