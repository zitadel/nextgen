package service

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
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

// recordDecision writes the decision as an event, best-effort and outside any
// transaction: the caller gets the decision whether or not the event is
// written. Without an instance there was no decision, and a selection that
// was not validated records nothing.
func (r *PolicyDecisionRecorder) recordDecision(ctx context.Context, projectID, userID string, resolved ResolvedPolicy, decision policy.Decision) {
	if r == nil || resolved.Instance == nil {
		return
	}
	eventType := domain.EventTypePolicyEvaluateAllowed
	recorded := r.decisions == PolicyDecisionsAll
	if !decision.Allow {
		eventType = domain.EventTypePolicyEvaluateDenied
		recorded = recorded || r.decisions == PolicyDecisionsDeny
	}
	if !recorded {
		return
	}
	err := audit.Emit(ctx, r.pool.Statements(), audit.EmitSpec{
		Type:       eventType,
		Category:   domain.EventCategoryPolicy,
		ProjectID:  projectID,
		EntityType: "policy",
		EntityID:   resolved.PolicyID,
		UserID:     userID,
		Payload: domain.PolicyDecisionPayload{
			Operation:  resolved.Instance.Operation,
			RevisionID: resolved.RevisionID,
			Violations: decision.Violations,
		},
	})
	if err != nil {
		slog.WarnContext(ctx, "policy decision event not written",
			slog.String("project_id", projectID),
			slog.String("operation", resolved.Instance.Operation),
			slog.Any("error", err),
		)
	}
}
