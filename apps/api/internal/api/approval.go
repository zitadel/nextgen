package api

import (
	"context"
	"encoding/json"
	"net/url"

	"github.com/go-faster/jx"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/oauth"
	"github.com/zitadel/nextgen/internal/service"
)

// WithApprovalService wires the approval operations
// (docs/design/api/agent-authority.md §4); nil answers them not
// implemented. clientID is the approval page's client, which every issuer
// serves; platformIssuer is the platform project's issuer, where Zitadel's
// own operations are approved.
func (h *Handler) WithApprovalService(s *service.ApprovalService, clientID, platformIssuer string) *Handler {
	h.approvalService = s
	h.approvalClientID = clientID
	h.platformIssuer = platformIssuer
	return h
}

// GetApprovalSignIn implements getApprovalSignIn: the issuer the approval
// page signs an approver in at, a customer project's on the origin of its
// live deployment through the app's proxy, and the page's client there.
func (h *Handler) GetApprovalSignIn(ctx context.Context, params api.GetApprovalSignInParams) (api.GetApprovalSignInRes, error) {
	if h.approvalService == nil || h.approvalClientID == "" {
		return nil, domain.ErrNotImplemented()
	}
	signIn, err := h.approvalService.SignIn(ctx, string(params.ApprovalID))
	if err != nil {
		return nil, err
	}
	name := oauth.ProjectIssuer(signIn.Origin, signIn.ProjectID)
	if signIn.Origin == "" {
		// One of Zitadel's own operations: the platform's people approve it
		// on the platform issuer.
		if h.platformIssuer == "" {
			return nil, domain.ErrApprovalNotFound()
		}
		name = h.platformIssuer
	}
	issuer, err := url.Parse(name)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to name the approval's issuer")
	}
	return &api.ApprovalSignIn{Issuer: *issuer, ClientID: h.approvalClientID}, nil
}

// GetApproval implements getApproval.
func (h *Handler) GetApproval(ctx context.Context, params api.GetApprovalParams) (api.GetApprovalRes, error) {
	if h.approvalService == nil {
		return nil, domain.ErrNotImplemented()
	}
	approval, err := h.approvalService.GetApproval(ctx, projectBearerFromContext(ctx), string(params.ApprovalID))
	if err != nil {
		return nil, err
	}
	return approvalResponse(approval), nil
}

// Approve implements approve.
func (h *Handler) Approve(ctx context.Context, params api.ApproveParams) (api.ApproveRes, error) {
	if h.approvalService == nil {
		return nil, domain.ErrNotImplemented()
	}
	approval, err := h.approvalService.Answer(ctx, projectBearerFromContext(ctx), string(params.ApprovalID), domain.ApprovalAnswerApprove)
	if err != nil {
		return nil, err
	}
	return approvalResponse(approval), nil
}

// Decline implements decline.
func (h *Handler) Decline(ctx context.Context, params api.DeclineParams) (api.DeclineRes, error) {
	if h.approvalService == nil {
		return nil, domain.ErrNotImplemented()
	}
	approval, err := h.approvalService.Answer(ctx, projectBearerFromContext(ctx), string(params.ApprovalID), domain.ApprovalAnswerDecline)
	if err != nil {
		return nil, err
	}
	return approvalResponse(approval), nil
}

func approvalResponse(a *service.Approval) *api.Approval {
	d := a.Decision
	res := &api.Approval{
		ApprovalID: d.ApprovalID,
		DecisionID: d.ID,
		Status:     api.ApprovalStatus(d.ApprovalStatus),
		API:        d.API,
		Action:     d.Action,
		Context:    api.ApprovalContext{},
		Caller:     api.DecisionCaller{ClientID: d.Caller.ClientID},
		Required:   d.ApprovalsRequired,
		Given:      d.ApprovalsGiven,
		Answers:    make([]api.ApprovalAnswer, 0, len(a.Answers)),
		ExpiresAt:  d.ExpiresAt,
	}
	for key, value := range d.Context {
		raw, err := json.Marshal(value)
		if err == nil {
			res.Context[key] = jx.Raw(raw)
		}
	}
	if d.Rule != "" {
		res.Rule = api.NewOptString(d.Rule)
	}
	if d.Resource != "" {
		res.Resource = api.NewOptString(d.Resource)
	}
	if d.Caller.UserID != "" {
		res.Caller.UserID = api.NewOptString(d.Caller.UserID)
	}
	if d.Caller.DelegationID != "" {
		res.Caller.DelegationID = api.NewOptString(d.Caller.DelegationID)
	}
	if len(d.Caller.Act) > 0 {
		var act map[string]jx.Raw
		if err := json.Unmarshal(d.Caller.Act, &act); err == nil {
			res.Caller.Act = api.NewOptDecisionCallerAct(act)
		}
	}
	if a.AskedBy.ClientName != "" {
		res.AskedBy.ClientName = api.NewOptString(a.AskedBy.ClientName)
	}
	if a.AskedBy.User != nil {
		res.AskedBy.User = api.NewOptUserRef(userRefToAPI(*a.AskedBy.User))
	}
	for _, answer := range a.Answers {
		res.Answers = append(res.Answers, api.ApprovalAnswer{
			ApproverID: answer.ApproverID,
			Answer:     api.ApprovalAnswerAnswer(answer.Answer),
			Method:     api.ApprovalAnswerMethod(answer.Method),
			AnsweredAt: answer.CreatedAt,
		})
	}
	return res
}
