package service

import (
	"context"
	"fmt"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
)

// PolicyDecisions selects which policy decisions are recorded as events
// (ADR 066).
type PolicyDecisions string

const (
	PolicyDecisionsNone PolicyDecisions = "none"
	PolicyDecisionsDeny PolicyDecisions = "deny"
	PolicyDecisionsAll  PolicyDecisions = "all"
)

// PolicyEventsConfig configures the events a policy evaluation records.
type PolicyEventsConfig struct {
	Decisions PolicyDecisions `mapstructure:"decisions"`
}

// Validate refuses a value that names no selection, so a typo does not
// silently record nothing.
func (c PolicyEventsConfig) Validate() error {
	switch c.Decisions {
	case PolicyDecisionsNone, PolicyDecisionsDeny, PolicyDecisionsAll:
		return nil
	}
	return fmt.Errorf("events.policy.decisions must be %q, %q or %q, got %q",
		PolicyDecisionsNone, PolicyDecisionsDeny, PolicyDecisionsAll, c.Decisions)
}

// PolicyDecisionRecorder records the decisions of the policy gates as events.
// A nil recorder records nothing, which is how a dry run evaluates.
type PolicyDecisionRecorder struct {
	decisions PolicyDecisions
	pool      Statementer[AllStatements]
}

func NewPolicyDecisionRecorder(cfg PolicyEventsConfig, pool Statementer[AllStatements]) *PolicyDecisionRecorder {
	return &PolicyDecisionRecorder{decisions: cfg.Decisions, pool: pool}
}

// denied records a denial best-effort, outside any transaction: the caller
// gets the denial whether or not the event is written. Without an instance
// there was no decision to record.
func (r *PolicyDecisionRecorder) denied(ctx context.Context, projectID, userID string, resolved *ResolvedPolicy, violations map[string]any) {
	if r == nil || resolved == nil || r.decisions == PolicyDecisionsNone {
		return
	}
	_ = audit.Emit(ctx, r.pool.Statements(), policyDecisionSpec(domain.EventTypePolicyEvaluateDenied, projectID, userID, resolved, violations))
}

// allowed returns the decision for the caller to record in the transaction of
// the mutation it admits, nil when allowed decisions are not recorded.
func (r *PolicyDecisionRecorder) allowed(projectID string, resolved *ResolvedPolicy) *AllowedPolicyDecision {
	if r == nil || resolved == nil || r.decisions != PolicyDecisionsAll {
		return nil
	}
	return &AllowedPolicyDecision{projectID: projectID, policy: *resolved}
}

// AllowedPolicyDecision is an allowed decision still to be recorded.
type AllowedPolicyDecision struct {
	projectID string
	policy    ResolvedPolicy
}

// emit records the decision through stmts, the admitted mutation's
// transaction. A nil decision records nothing.
func (d *AllowedPolicyDecision) emit(ctx context.Context, stmts audit.EventInserter, userID string) error {
	if d == nil {
		return nil
	}
	return audit.Emit(ctx, stmts, policyDecisionSpec(domain.EventTypePolicyEvaluateAllowed, d.projectID, userID, &d.policy, nil))
}

func policyDecisionSpec(eventType domain.EventType, projectID, userID string, resolved *ResolvedPolicy, violations map[string]any) audit.EmitSpec {
	return audit.EmitSpec{
		Type:       eventType,
		Category:   domain.EventCategoryAuth,
		ProjectID:  projectID,
		EntityType: "policy",
		EntityID:   resolved.PolicyID,
		UserID:     userID,
		Payload: domain.PolicyDecisionPayload{
			Operation:  resolved.Instance.Operation,
			RevisionID: resolved.RevisionID,
			Violations: violations,
		},
	}
}
