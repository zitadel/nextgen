package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/go-faster/jx"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// WithDecisionService wires the decision operations
// (docs/design/api/agent-authority.md §3). approvalBase is the server's
// public base, where the approval page is served; nil answers them not
// implemented.
func (h *Handler) WithDecisionService(s *service.DecisionService, approvalBase *url.URL) *Handler {
	h.decisionService = s
	h.approvalBase = approvalBase
	return h
}

// RequestDecision implements requestDecision.
func (h *Handler) RequestDecision(ctx context.Context, req *api.RequestDecisionRequest) (api.RequestDecisionRes, error) {
	if h.decisionService == nil {
		return nil, domain.ErrNotImplemented()
	}
	client, err := clientBasicFromContext(ctx)
	if err != nil {
		return nil, err
	}
	callContext, err := rawObject(req.Context.Value)
	if err != nil {
		return nil, domain.ErrDecisionInvalid("context must be an object of strings, numbers and booleans")
	}
	decision, err := h.decisionService.RequestDecision(ctx, service.DecisionRequest{
		ClientID:     client.clientID,
		ClientSecret: client.secret,
		Token:        req.Token,
		API:          req.API,
		Action:       req.Action,
		Context:      callContext,
		Resource:     req.Resource.Value,
	})
	if err != nil {
		return nil, err
	}
	return h.decisionResponse(decision), nil
}

// GetDecision implements getDecision.
func (h *Handler) GetDecision(ctx context.Context, params api.GetDecisionParams) (api.GetDecisionRes, error) {
	if h.decisionService == nil {
		return nil, domain.ErrNotImplemented()
	}
	client, err := clientBasicFromContext(ctx)
	if err != nil {
		return nil, err
	}
	decision, err := h.decisionService.GetDecision(ctx, client.clientID, client.secret, string(params.DecisionID))
	if err != nil {
		return nil, err
	}
	return h.decisionResponse(decision), nil
}

// ReportOutcome implements reportOutcome.
func (h *Handler) ReportOutcome(ctx context.Context, req *api.ReportOutcomeRequest, params api.ReportOutcomeParams) (api.ReportOutcomeRes, error) {
	if h.decisionService == nil {
		return nil, domain.ErrNotImplemented()
	}
	client, err := clientBasicFromContext(ctx)
	if err != nil {
		return nil, err
	}
	var detail json.RawMessage
	if req.Detail.Set {
		detail, err = rawJSON(req.Detail.Value)
		if err != nil {
			return nil, domain.ErrDecisionInvalid("detail must be a JSON object")
		}
	}
	decision, err := h.decisionService.ReportOutcome(ctx, client.clientID, client.secret, string(params.DecisionID), string(req.Outcome), detail)
	if err != nil {
		return nil, err
	}
	return h.decisionResponse(decision), nil
}

func (h *Handler) decisionResponse(d *domain.Decision) *api.Decision {
	res := &api.Decision{
		DecisionID: api.DecisionID(d.ID),
		Decision:   api.DecisionDecision(d.Decision),
		Reason:     api.DecisionReason(d.Reason),
		Status:     api.DecisionStatus(d.Status),
		ExpiresAt:  d.ExpiresAt,
		Caller:     api.DecisionCaller{ClientID: d.Caller.ClientID},
	}
	if d.Rule != "" {
		res.Rule = api.NewOptString(d.Rule)
	}
	if d.Receipt != "" {
		res.Receipt = api.NewOptString(d.Receipt)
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
	if d.ApprovalID != "" {
		res.Approval = api.NewOptDecisionApproval(api.DecisionApproval{
			ApprovalID: d.ApprovalID,
			URL:        h.approvalURL(d.ApprovalID),
			Required:   d.ApprovalsRequired,
			Given:      d.ApprovalsGiven,
		})
	}
	return res
}

// approvalURL is the approval page of an approval on the server's origin.
func (h *Handler) approvalURL(approvalID string) url.URL {
	if h.approvalBase == nil {
		return url.URL{Path: "/approvals/" + approvalID}
	}
	return *h.approvalBase.JoinPath("approvals", approvalID)
}

// rawObject decodes a free-form JSON object the generated server kept raw.
// Numbers stay json.Number, so the decision rules see them exactly.
func rawObject[M ~map[string]jx.Raw](m M) (map[string]any, error) {
	out := make(map[string]any, len(m))
	for key, raw := range m {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		var value any
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		out[key] = value
	}
	return out, nil
}

// rawJSON re-encodes a free-form JSON object the generated server kept raw.
func rawJSON[M ~map[string]jx.Raw](m M) (json.RawMessage, error) {
	raw := make(map[string]json.RawMessage, len(m))
	for key, value := range m {
		raw[key] = json.RawMessage(value)
	}
	return json.Marshal(raw)
}

func decisionErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrDecisionNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrDecisionInvalid("").Code, domain.ErrDecisionTokenInvalid().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrDecisionClientUnauthorized().Code:
		return errorResponseWithStatusCode(http.StatusUnauthorized, err)
	case domain.ErrDecisionConflict("").Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}

func approvalErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrApprovalNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrApprovalUnauthorized().Code, domain.ErrApprovalStepUpRequired().Code:
		return errorResponseWithStatusCode(http.StatusUnauthorized, err)
	case domain.ErrApprovalForbidden().Code, domain.ErrApprovalSelf().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrApprovalConflict("").Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}
