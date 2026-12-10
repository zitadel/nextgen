package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	decisionColumns = `project_id, id, application_id, application_revision_id, api, asked_by, action, rule, decision, reason, status,` +
		` context, resource, user_id, client_id, act, delegation_id, grantor, scopes,` +
		` approval_id, approval_status, approvals_required, approvals_given, outcome_detail, created_at, updated_at, expires_at`
	createDecisionStmt = `INSERT INTO zitadel_nextgen.decisions (` + decisionColumns + `)` +
		` VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, now(), now(), $25)` +
		` RETURNING created_at, updated_at`
	getDecisionStmt           = `SELECT ` + decisionColumns + ` FROM zitadel_nextgen.decisions WHERE id = $1`
	getDecisionByApprovalStmt = `SELECT ` + decisionColumns + ` FROM zitadel_nextgen.decisions WHERE approval_id = $1`
	updateDecisionStmt        = `UPDATE zitadel_nextgen.decisions SET status = $3, approval_status = $4, approvals_given = $5,` +
		` outcome_detail = $6, expires_at = $7, updated_at = now()` +
		` WHERE project_id = $1 AND id = $2 AND status = $8 AND approval_status = $9 RETURNING updated_at`
	findOwnDecisionStmt = `SELECT ` + decisionColumns + ` FROM zitadel_nextgen.decisions` +
		` WHERE project_id = $1 AND application_id = '' AND action = $2 AND user_id = $3 AND client_id = $4` +
		` AND context->>'request_sha256' = $5 AND status IN ('allowed', 'pending')` +
		` ORDER BY created_at DESC, id DESC LIMIT 1`
	listLapsedDecisionsStmt = `SELECT ` + decisionColumns + ` FROM zitadel_nextgen.decisions` +
		` WHERE status = $1 AND expires_at <= $2 ORDER BY expires_at, id LIMIT $3`
	createApprovalAnswerStmt = `INSERT INTO zitadel_nextgen.approval_answers` +
		` (project_id, approval_id, decision_id, approver_id, answer, method) VALUES ($1, $2, $3, $4, $5, $6) RETURNING created_at`
	listApprovalAnswersStmt = `SELECT a.project_id, a.approval_id, a.decision_id, a.approver_id, a.answer, a.method, a.created_at` +
		` FROM zitadel_nextgen.approval_answers a WHERE a.project_id = $1 AND a.approval_id = $2 ORDER BY a.created_at, a.approver_id`
)

type decisionStatements struct{ statement }

func newDecisionStatements(client queryExecutor) decisionStatements {
	return decisionStatements{client: client}
}

// CreateDecision implements [service.DecisionStatements].
func (s decisionStatements) CreateDecision(ctx context.Context, d *domain.Decision) error {
	if err := ensureManagedID(&d.ID, domain.PrefixDecision); err != nil {
		return err
	}
	var approvalID *string
	if d.Decision == domain.DecideAsk {
		if err := ensureManagedID(&d.ApprovalID, domain.PrefixApproval); err != nil {
			return err
		}
		approvalID = &d.ApprovalID
	}
	contextJSON, err := json.Marshal(decisionContext(d.Context))
	if err != nil {
		return err
	}
	if err := s.client.QueryRow(ctx, createDecisionStmt,
		d.ProjectID, d.ID, d.ApplicationID, d.ApplicationRevisionID, d.API, d.AskedBy, d.Action, d.Rule, d.Decision,
		string(d.Reason), string(d.Status), contextJSON, d.Resource, d.Caller.UserID, d.Caller.ClientID, nullJSON(d.Caller.Act),
		d.Caller.DelegationID, d.Caller.Grantor, decisionScopes(d.Caller.Scopes), approvalID, string(d.ApprovalStatus),
		d.ApprovalsRequired, d.ApprovalsGiven, nullJSON(d.OutcomeDetail), d.ExpiresAt,
	).Scan(&d.CreatedAt, &d.UpdatedAt); err != nil {
		return wrapError(err)
	}
	return nil
}

// GetDecision implements [service.DecisionStatements].
func (s decisionStatements) GetDecision(ctx context.Context, id string) (*domain.Decision, error) {
	return s.getOne(ctx, getDecisionStmt, id)
}

// GetDecisionByApproval implements [service.DecisionStatements].
func (s decisionStatements) GetDecisionByApproval(ctx context.Context, approvalID string) (*domain.Decision, error) {
	return s.getOne(ctx, getDecisionByApprovalStmt, approvalID)
}

// FindOwnDecision implements [service.DecisionStatements].
func (s decisionStatements) FindOwnDecision(ctx context.Context, projectID, operation, userID, clientID, requestSHA256 string) (*domain.Decision, error) {
	rows, err := s.client.Query(ctx, findOwnDecisionStmt, projectID, operation, userID, clientID, requestSHA256)
	if err != nil {
		return nil, wrapError(err)
	}
	d, err := pgx.CollectExactlyOneRow(rows, scanDecision)
	if err != nil {
		return nil, wrapError(err)
	}
	return d, nil
}

func (s decisionStatements) getOne(ctx context.Context, stmt, id string) (*domain.Decision, error) {
	rows, err := s.client.Query(ctx, stmt, id)
	if err != nil {
		return nil, wrapError(err)
	}
	d, err := pgx.CollectExactlyOneRow(rows, scanDecision)
	if err != nil {
		return nil, wrapError(err)
	}
	return d, nil
}

// UpdateDecision implements [service.DecisionStatements].
func (s decisionStatements) UpdateDecision(ctx context.Context, d *domain.Decision, from domain.DecisionStatus, fromApproval domain.ApprovalStatus) error {
	rows, err := s.client.Query(ctx, updateDecisionStmt,
		d.ProjectID, d.ID, string(d.Status), string(d.ApprovalStatus), d.ApprovalsGiven, nullJSON(d.OutcomeDetail), d.ExpiresAt,
		string(from), string(fromApproval),
	)
	if err != nil {
		return wrapError(err)
	}
	updated, err := pgx.CollectExactlyOneRow(rows, pgx.RowTo[time.Time])
	if err != nil {
		return wrapError(err)
	}
	d.UpdatedAt = updated
	return nil
}

// ListLapsedDecisions implements [service.DecisionStatements].
func (s decisionStatements) ListLapsedDecisions(ctx context.Context, status domain.DecisionStatus, now time.Time, limit int) ([]*domain.Decision, error) {
	rows, err := s.client.Query(ctx, listLapsedDecisionsStmt, string(status), now, limit)
	if err != nil {
		return nil, wrapError(err)
	}
	out, err := pgx.CollectRows(rows, scanDecision)
	if err != nil {
		return nil, wrapError(err)
	}
	return out, nil
}

// CreateApprovalAnswer implements [service.DecisionStatements].
func (s decisionStatements) CreateApprovalAnswer(ctx context.Context, a *domain.ApprovalAnswer) error {
	if err := s.client.QueryRow(ctx, createApprovalAnswerStmt,
		a.ProjectID, a.ApprovalID, a.DecisionID, a.ApproverID, a.Answer, a.Method,
	).Scan(&a.CreatedAt); err != nil {
		return wrapError(err)
	}
	return nil
}

// ListApprovalAnswers implements [service.DecisionStatements].
func (s decisionStatements) ListApprovalAnswers(ctx context.Context, projectID, approvalID string) ([]*domain.ApprovalAnswer, error) {
	rows, err := s.client.Query(ctx, listApprovalAnswersStmt, projectID, approvalID)
	if err != nil {
		return nil, wrapError(err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*domain.ApprovalAnswer, error) {
		var a domain.ApprovalAnswer
		err := row.Scan(&a.ProjectID, &a.ApprovalID, &a.DecisionID, &a.ApproverID, &a.Answer, &a.Method, &a.CreatedAt)
		return &a, err
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return out, nil
}

func scanDecision(row pgx.CollectableRow) (*domain.Decision, error) {
	var (
		d                        domain.Decision
		reason, status, approval string
		contextJSON              []byte
		act, outcome             []byte
		approvalID               *string
	)
	if err := row.Scan(
		&d.ProjectID, &d.ID, &d.ApplicationID, &d.ApplicationRevisionID, &d.API, &d.AskedBy, &d.Action, &d.Rule, &d.Decision,
		&reason, &status, &contextJSON, &d.Resource, &d.Caller.UserID, &d.Caller.ClientID, &act, &d.Caller.DelegationID,
		&d.Caller.Grantor, &d.Caller.Scopes, &approvalID, &approval, &d.ApprovalsRequired, &d.ApprovalsGiven, &outcome,
		&d.CreatedAt, &d.UpdatedAt, &d.ExpiresAt,
	); err != nil {
		return nil, err
	}
	d.Reason = domain.DecisionReason(reason)
	d.Status = domain.DecisionStatus(status)
	d.ApprovalStatus = domain.ApprovalStatus(approval)
	if approvalID != nil {
		d.ApprovalID = *approvalID
	}
	if len(act) > 0 {
		d.Caller.Act = json.RawMessage(act)
	}
	if len(outcome) > 0 {
		d.OutcomeDetail = json.RawMessage(outcome)
	}
	if err := json.Unmarshal(contextJSON, &d.Context); err != nil {
		return nil, err
	}
	return &d, nil
}

// decisionContext is the context column's value: a JSON object, never null.
func decisionContext(c map[string]any) map[string]any {
	if c == nil {
		return map[string]any{}
	}
	return c
}

func decisionScopes(scopes []string) []string {
	if scopes == nil {
		return []string{}
	}
	return scopes
}

// nullJSON is a JSON column's value: NULL for nothing.
func nullJSON(raw json.RawMessage) []byte {
	if len(raw) == 0 {
		return nil
	}
	return raw
}

var _ service.DecisionStatements = (*decisionStatements)(nil)
