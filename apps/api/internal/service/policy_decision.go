package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
)

// decisionWriteTimeout bounds what recording a decision can add to a request.
const decisionWriteTimeout = 2 * time.Second

// PolicyDecisions selects which policy decisions are recorded as events
// (ADR 092).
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
func (r *PolicyDecisionRecorder) recordDecision(ctx context.Context, projectID string, subject decisionSubject, resolved ResolvedPolicy, decision policy.Decision) {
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
	// The write outlives a caller that gave up on the request, and never
	// holds the decision back for longer than the timeout.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), decisionWriteTimeout)
	defer cancel()
	err := audit.Emit(ctx, r.pool.Statements(), audit.EmitSpec{
		Type:       eventType,
		Category:   domain.EventCategoryPolicy,
		ProjectID:  projectID,
		EntityType: "policy",
		EntityID:   resolved.PolicyID,
		UserID:     r.existingUser(ctx, projectID, subject),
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

// decisionSubject is the user a decision concerns, empty when it concerns
// none. An id the caller's session vouches for is confirmed; one the request
// supplied is looked up before it is recorded.
type decisionSubject struct {
	userID    string
	confirmed bool
}

// existingUser is the subject's id when it names a user of the project, and
// empty otherwise: an event never names a user that does not exist. A lookup
// that fails leaves the user out, as the event is best-effort.
func (r *PolicyDecisionRecorder) existingUser(ctx context.Context, projectID string, subject decisionSubject) string {
	if subject.userID == "" || subject.confirmed {
		return subject.userID
	}
	exists, err := r.pool.Statements().UserExists(ctx, projectID, subject.userID)
	if err != nil || !exists {
		return ""
	}
	return subject.userID
}
