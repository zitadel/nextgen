package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const (
	decisionColumns = `project_id, id, application_id, application_revision_id, api, asked_by, action, rule, decision, reason, status,` +
		` context, resource, user_id, client_id, act, delegation_id, grantor, scopes,` +
		` approval_id, approval_status, approvals_required, approvals_given, outcome_detail, created_at, updated_at, expires_at`
	createDecisionStmt = `INSERT INTO decisions (` + decisionColumns + `)` +
		` VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13, ?14, ?15, ?16, ?17, ?18, ?19, ?20, ?21, ?22, ?23, ?24, ?25, ?25, ?26)`
	getDecisionStmt           = `SELECT ` + decisionColumns + ` FROM decisions WHERE id = ?`
	getDecisionByApprovalStmt = `SELECT ` + decisionColumns + ` FROM decisions WHERE approval_id = ?`
	updateDecisionStmt        = `UPDATE decisions SET status = ?3, approval_status = ?4, approvals_given = ?5,` +
		` outcome_detail = ?6, expires_at = ?7, updated_at = ?8` +
		` WHERE project_id = ?1 AND id = ?2 AND status = ?9 AND approval_status = ?10`
	findOwnDecisionStmt = `SELECT ` + decisionColumns + ` FROM decisions` +
		` WHERE project_id = ? AND application_id = '' AND action = ? AND user_id = ? AND client_id = ?` +
		` AND json_extract(context, '$.request_sha256') = ? AND status IN ('allowed', 'pending')` +
		` ORDER BY created_at DESC, id DESC LIMIT 1`
	listLapsedDecisionsStmt = `SELECT ` + decisionColumns + ` FROM decisions` +
		` WHERE status = ? AND expires_at <= ? ORDER BY expires_at, id LIMIT ?`
	createApprovalAnswerStmt = `INSERT INTO approval_answers` +
		` (project_id, approval_id, decision_id, approver_id, answer, method, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`
	listApprovalAnswersStmt = `SELECT project_id, approval_id, decision_id, approver_id, answer, method, created_at` +
		` FROM approval_answers WHERE project_id = ? AND approval_id = ? ORDER BY created_at, approver_id`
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
	contextJSON, err := encodeJSON(decisionContext(d.Context))
	if err != nil {
		return err
	}
	scopes, err := encodeJSON(decisionScopes(d.Caller.Scopes))
	if err != nil {
		return err
	}
	now := nowUnixNano()
	if _, err := s.client.Exec(ctx, createDecisionStmt,
		d.ProjectID, d.ID, d.ApplicationID, d.ApplicationRevisionID, d.API, d.AskedBy, d.Action, d.Rule, d.Decision,
		string(d.Reason), string(d.Status), contextJSON, d.Resource, d.Caller.UserID, d.Caller.ClientID, nullJSON(d.Caller.Act),
		d.Caller.DelegationID, d.Caller.Grantor, scopes, approvalID, string(d.ApprovalStatus),
		d.ApprovalsRequired, d.ApprovalsGiven, nullJSON(d.OutcomeDetail), now, d.ExpiresAt.UnixNano(),
	); err != nil {
		return wrapError(err)
	}
	d.CreatedAt = timeFromUnixNano(now)
	d.UpdatedAt = d.CreatedAt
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
	d, err := collectExactlyOneRow(rows, scanDecision)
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
	d, err := collectExactlyOneRow(rows, scanDecision)
	if err != nil {
		return nil, wrapError(err)
	}
	return d, nil
}

// UpdateDecision implements [service.DecisionStatements].
func (s decisionStatements) UpdateDecision(ctx context.Context, d *domain.Decision, from domain.DecisionStatus, fromApproval domain.ApprovalStatus) error {
	now := nowUnixNano()
	res, err := s.client.Exec(ctx, updateDecisionStmt,
		d.ProjectID, d.ID, string(d.Status), string(d.ApprovalStatus), d.ApprovalsGiven, nullJSON(d.OutcomeDetail), d.ExpiresAt.UnixNano(),
		now, string(from), string(fromApproval),
	)
	if err != nil {
		return wrapError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return wrapError(err)
	}
	if n == 0 {
		return database.NewNoRowFoundError(nil)
	}
	d.UpdatedAt = timeFromUnixNano(now)
	return nil
}

// ListLapsedDecisions implements [service.DecisionStatements].
func (s decisionStatements) ListLapsedDecisions(ctx context.Context, status domain.DecisionStatus, now time.Time, limit int) ([]*domain.Decision, error) {
	rows, err := s.client.Query(ctx, listLapsedDecisionsStmt, string(status), now.UnixNano(), limit)
	if err != nil {
		return nil, wrapError(err)
	}
	out, err := collectRows(rows, scanDecision)
	if err != nil {
		return nil, wrapError(err)
	}
	return out, nil
}

// CreateApprovalAnswer implements [service.DecisionStatements].
func (s decisionStatements) CreateApprovalAnswer(ctx context.Context, a *domain.ApprovalAnswer) error {
	now := nowUnixNano()
	if _, err := s.client.Exec(ctx, createApprovalAnswerStmt,
		a.ProjectID, a.ApprovalID, a.DecisionID, a.ApproverID, a.Answer, a.Method, now,
	); err != nil {
		return wrapError(err)
	}
	a.CreatedAt = timeFromUnixNano(now)
	return nil
}

// ListApprovalAnswers implements [service.DecisionStatements].
func (s decisionStatements) ListApprovalAnswers(ctx context.Context, projectID, approvalID string) ([]*domain.ApprovalAnswer, error) {
	rows, err := s.client.Query(ctx, listApprovalAnswersStmt, projectID, approvalID)
	if err != nil {
		return nil, wrapError(err)
	}
	out, err := collectRows(rows, func(rows *sql.Rows) (*domain.ApprovalAnswer, error) {
		var (
			a       domain.ApprovalAnswer
			created int64
		)
		if err := rows.Scan(&a.ProjectID, &a.ApprovalID, &a.DecisionID, &a.ApproverID, &a.Answer, &a.Method, &created); err != nil {
			return nil, err
		}
		a.CreatedAt = timeFromUnixNano(created)
		return &a, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return out, nil
}

func scanDecision(rows *sql.Rows) (*domain.Decision, error) {
	var (
		d                                 domain.Decision
		reason, status, approval          string
		contextJSON, scopes               string
		act, outcome, approvalID          sql.NullString
		createdNano, updatedNano, expires int64
	)
	if err := rows.Scan(
		&d.ProjectID, &d.ID, &d.ApplicationID, &d.ApplicationRevisionID, &d.API, &d.AskedBy, &d.Action, &d.Rule, &d.Decision,
		&reason, &status, &contextJSON, &d.Resource, &d.Caller.UserID, &d.Caller.ClientID, &act, &d.Caller.DelegationID,
		&d.Caller.Grantor, &scopes, &approvalID, &approval, &d.ApprovalsRequired, &d.ApprovalsGiven, &outcome,
		&createdNano, &updatedNano, &expires,
	); err != nil {
		return nil, err
	}
	d.Reason = domain.DecisionReason(reason)
	d.Status = domain.DecisionStatus(status)
	d.ApprovalStatus = domain.ApprovalStatus(approval)
	d.ApprovalID = approvalID.String
	if act.Valid && act.String != "" {
		d.Caller.Act = json.RawMessage(act.String)
	}
	if outcome.Valid && outcome.String != "" {
		d.OutcomeDetail = json.RawMessage(outcome.String)
	}
	if err := json.Unmarshal([]byte(contextJSON), &d.Context); err != nil {
		return nil, fmt.Errorf("decode decision context: %w", err)
	}
	var err error
	if d.Caller.Scopes, err = decodeJSONStrings(scopes); err != nil {
		return nil, fmt.Errorf("decode decision scopes: %w", err)
	}
	d.CreatedAt = timeFromUnixNano(createdNano)
	d.UpdatedAt = timeFromUnixNano(updatedNano)
	d.ExpiresAt = timeFromUnixNano(expires)
	return &d, nil
}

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
func nullJSON(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return string(raw)
}

var _ service.DecisionStatements = (*decisionStatements)(nil)
