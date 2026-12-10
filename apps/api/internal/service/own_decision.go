package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// OwnOperation is one call of Zitadel's own API that lets someone in or
// locks someone out, made with a token a client holds for a person: an
// agent's call (docs/design/api/agent-authority.md §4). A person approves
// each such call, and its decision is recorded where the token was issued.
type OwnOperation struct {
	// ProjectID is the project whose issuer issued the token: the platform
	// project, which records the decision when the operation acts on no
	// other project.
	ProjectID string
	// API is the identifier the token was issued for.
	API string
	// Operation is the operation's operationId.
	Operation string
	// TargetProjectID is the project the operation acts on, empty for one of
	// the caller's own account. It records the decision, so the decision,
	// its approval and their events are in that project's history and reach
	// its destinations.
	TargetProjectID string
	Method          string
	Path            string
	// RequestSHA256 names the request: its method, path, query and body.
	RequestSHA256 string
	Caller        domain.DecisionCallerChain
}

// recordedIn is the project that records op's decision: the one it acts
// on, else the token's.
func (op OwnOperation) recordedIn() string {
	if op.TargetProjectID != "" {
		return op.TargetProjectID
	}
	return op.ProjectID
}

// OwnRequestSHA256 names a request to one of Zitadel's own operations: the
// SHA-256, base64url without padding, of its method, path, query and body
// as RFC 8785 canonical JSON, so a retry that sends the same arguments in
// another order is the same request. A body that is not JSON counts as its
// text.
func OwnRequestSHA256(method, path string, query url.Values, body []byte) (string, error) {
	request := map[string]any{"method": method, "path": path}
	if len(query) > 0 {
		values := make(map[string]any, len(query))
		for key, vs := range query {
			list := make([]any, len(vs))
			for i, v := range vs {
				list[i] = v
			}
			values[key] = list
		}
		request["query"] = values
	}
	if len(bytes.TrimSpace(body)) > 0 {
		var decoded any
		if err := json.Unmarshal(body, &decoded); err != nil {
			decoded = string(body)
		}
		request["body"] = decoded
	}
	return ContextSHA256(request)
}

// OwnOperationApproval is the answer to an own operation that waits for a
// person: the approval they answer and where.
type OwnOperationApproval struct {
	DecisionID  string `json:"decision_id"`
	ApprovalID  string `json:"approval_id"`
	ApprovalURL string `json:"approval_url"`
}

// AdmitOwnOperation lets op through once a person approved this very
// request: it returns the allowed decision, now used, which
// [DecisionService.FinishOwnOperation] gives its outcome. Until then it is
// [domain.ErrAuthApprovalRequired] with an [OwnOperationApproval] as
// details: the same approval while it is open, a new one when none is.
// approvalURL names an approval's page.
func (s *DecisionService) AdmitOwnOperation(ctx context.Context, op OwnOperation, approvalURL func(approvalID string) string) (_ *domain.Decision, err error) {
	ctx, end := startSpan(ctx, "DecisionService.AdmitOwnOperation")
	defer end(&err)

	stmts := s.db.Statements()
	decision, err := stmts.FindOwnDecision(ctx, op.recordedIn(), op.Operation, op.Caller.UserID, op.Caller.ClientID, op.RequestSHA256)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		decision, err = nil, nil
	}
	if err != nil {
		return nil, mapStorageError(err)
	}
	if decision != nil {
		lapse(decision, s.now())
		switch decision.Status {
		case domain.DecisionStatusAllowed:
			used, err := s.useOwnDecision(ctx, decision)
			if err != nil {
				return nil, err
			}
			if used {
				return decision, nil
			}
			// A retry that raced this one used it: this one asks anew.
		case domain.DecisionStatusPending:
			return nil, ownApprovalRequired(decision, approvalURL)
		}
	}
	decision, err = s.askOwnOperation(ctx, op)
	if err != nil {
		return nil, err
	}
	return nil, ownApprovalRequired(decision, approvalURL)
}

// useOwnDecision marks an allowed decision as acted on, its outcome unknown
// until the operation answers. It reports false when another request used
// it first.
func (s *DecisionService) useOwnDecision(ctx context.Context, decision *domain.Decision) (bool, error) {
	audit.JoinCorrelation(ctx, decision.ID)
	decision.Status = domain.DecisionStatusUnknown
	err := s.db.Statements().UpdateDecision(ctx, decision, domain.DecisionStatusAllowed, decision.ApprovalStatus)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return false, nil
	}
	if err != nil {
		return false, mapStorageError(err)
	}
	return true, nil
}

// askOwnOperation records a new decision about op that asks the default
// approval.
func (s *DecisionService) askOwnOperation(ctx context.Context, op OwnOperation) (*domain.Decision, error) {
	now := s.now().UTC()
	decision := &domain.Decision{
		ProjectID: op.recordedIn(),
		API:       op.API,
		AskedBy:   op.Caller.ClientID,
		Action:    op.Operation,
		Decision:  domain.DecideAsk,
		Reason:    domain.DecisionReasonNoRule,
		Status:    domain.DecisionStatusPending,
		Context: map[string]any{
			domain.OwnDecisionProject: op.TargetProjectID,
			domain.OwnDecisionMethod:  op.Method,
			domain.OwnDecisionPath:    op.Path,
			domain.OwnDecisionRequest: op.RequestSHA256,
		},
		Resource:          op.Path,
		Caller:            op.Caller,
		ApprovalStatus:    domain.ApprovalStatusPending,
		ApprovalsRequired: domain.OwnDecisionApprovals,
		ExpiresAt:         now.Add(domain.DecisionAskTTL),
	}
	var err error
	if decision.ID, err = s.db.Statements().NewManagedID(string(domain.PrefixDecision)); err != nil {
		return nil, err
	}
	audit.JoinCorrelation(ctx, decision.ID)
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if err := stmts.CreateDecision(ctx, decision); err != nil {
			return err
		}
		return emitDecisionAsked(ctx, stmts, decision)
	})
	if err != nil {
		return nil, mapStorageError(err)
	}
	return decision, nil
}

// FinishOwnOperation records how the operation a decision let through
// ended: succeeded when it answered below 400.
func (s *DecisionService) FinishOwnOperation(ctx context.Context, decision *domain.Decision, succeeded bool) (err error) {
	ctx, end := startSpan(ctx, "DecisionService.FinishOwnOperation")
	defer end(&err)
	decision.Status = domain.DecisionStatusFailed
	if succeeded {
		decision.Status = domain.DecisionStatusSucceeded
	}
	audit.JoinCorrelation(ctx, decision.ID)
	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if err := stmts.UpdateDecision(ctx, decision, domain.DecisionStatusUnknown, decision.ApprovalStatus); err != nil {
			return err
		}
		return emitOutcomeReported(ctx, stmts, decision)
	})
	if err != nil {
		return mapStorageError(err)
	}
	return nil
}

// ownApprovalRequired is the refusal that names the approval a person
// answers before the same request is sent again.
func ownApprovalRequired(decision *domain.Decision, approvalURL func(string) string) error {
	approval := OwnOperationApproval{DecisionID: decision.ID, ApprovalID: decision.ApprovalID}
	if approvalURL != nil {
		approval.ApprovalURL = approvalURL(decision.ApprovalID)
	}
	return domain.ErrAuthApprovalRequired().WithDetails(approval)
}
