package service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
)

// emitDecisionEvent writes one authz event of a decision in the caller's
// transaction. The envelope names who was acted for and who acts from the
// decision's caller chain, not from the request: the request is the API's
// client, which only asked. The decision id is the chain.
func emitDecisionEvent(ctx context.Context, stmts EventStatements, d *domain.Decision, typ domain.EventType, entityType, entityID string, payload any, system bool) error {
	spec := audit.EmitSpec{
		Type:         typ,
		Category:     domain.EventCategoryAuthz,
		ProjectID:    d.ProjectID,
		EntityType:   entityType,
		EntityID:     entityID,
		UserID:       d.Caller.UserID,
		Payload:      payload,
		ClientID:     d.Caller.ClientID,
		DelegationID: d.Caller.DelegationID,
		Grantor:      d.Caller.Grantor,
		// The actor context says direct: the request is the API's client.
		DelegationType: d.Caller.EventDelegationType(),
	}
	if system {
		return audit.EmitSystem(ctx, stmts, spec)
	}
	return audit.Emit(ctx, stmts, spec)
}

func decisionPayload(d *domain.Decision) domain.AuthzDecisionPayload {
	p := domain.AuthzDecisionPayload{
		API:                   d.API,
		Action:                d.Action,
		Rule:                  d.Rule,
		Resource:              d.Resource,
		Context:               d.Context,
		ApplicationRevisionID: d.ApplicationRevisionID,
		Relations:             d.Relations,
	}
	if p.Context == nil {
		p.Context = map[string]any{}
	}
	return p
}

// emitDecisionAsked writes the event of a new decision: allowed, denied or
// asked.
func emitDecisionAsked(ctx context.Context, stmts EventStatements, d *domain.Decision) error {
	payload := decisionPayload(d)
	typ := domain.EventTypeAuthzDecisionAllowed
	switch d.Decision {
	case domain.DecideDeny:
		typ = domain.EventTypeAuthzDecisionDenied
		payload.Reason = string(d.Reason)
	case domain.DecideAsk:
		typ = domain.EventTypeAuthzDecisionAsked
		payload.ApprovalID = d.ApprovalID
		payload.Required = d.ApprovalsRequired
	}
	return emitDecisionEvent(ctx, stmts, d, typ, domain.EventEntityDecision, d.ID, payload, false)
}

// emitOutcomeReported writes authz.outcome.reported.
func emitOutcomeReported(ctx context.Context, stmts EventStatements, d *domain.Decision) error {
	payload := domain.AuthzOutcomeReportedPayload{Outcome: string(d.Status)}
	if len(d.OutcomeDetail) > 0 {
		payload.Detail = json.RawMessage(d.OutcomeDetail)
	}
	return emitDecisionEvent(ctx, stmts, d, domain.EventTypeAuthzOutcomeReported, domain.EventEntityDecision, d.ID, payload, false)
}

// emitOutcomeUnknown writes authz.outcome.unknown: an allowed decision
// expired without an outcome. The job writes it, as the system.
func emitOutcomeUnknown(ctx context.Context, stmts EventStatements, d *domain.Decision, expiredAt time.Time) error {
	return emitDecisionEvent(ctx, stmts, d, domain.EventTypeAuthzOutcomeUnknown, domain.EventEntityDecision, d.ID,
		domain.AuthzOutcomeUnknownPayload{ExpiredAt: expiredAt.UTC().Format(time.RFC3339Nano)}, true)
}

// emitApprovalAnswered writes authz.approval.answered.
func emitApprovalAnswered(ctx context.Context, stmts EventStatements, d *domain.Decision, a *domain.ApprovalAnswer) error {
	return emitDecisionEvent(ctx, stmts, d, domain.EventTypeAuthzApprovalAnswered, domain.EventEntityApproval, d.ApprovalID,
		domain.AuthzApprovalAnsweredPayload{DecisionID: d.ID, Answer: a.Answer, ApproverID: a.ApproverID, Method: a.Method}, false)
}

// emitApprovalClosed writes authz.approval.closed: granted, declined, or
// expired by the job.
func emitApprovalClosed(ctx context.Context, stmts EventStatements, d *domain.Decision, system bool) error {
	return emitDecisionEvent(ctx, stmts, d, domain.EventTypeAuthzApprovalClosed, domain.EventEntityApproval, d.ApprovalID,
		domain.AuthzApprovalClosedPayload{DecisionID: d.ID, Status: string(d.ApprovalStatus)}, system)
}
