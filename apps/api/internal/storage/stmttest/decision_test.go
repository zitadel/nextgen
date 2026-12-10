//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// newTestDecision is a refund an agent asked for on a user's behalf.
func newTestDecision(projectID, decide string, at time.Time) *domain.Decision {
	d := &domain.Decision{
		ProjectID:             projectID,
		ApplicationID:         "app_shop",
		ApplicationRevisionID: "apprev_1",
		API:                   "https://shop.example.com/mcp",
		AskedBy:               "client_api",
		Action:                "refund",
		Rule:                  "small",
		Decision:              decide,
		Reason:                domain.DecisionReasonRule,
		Status:                domain.DecisionStatusAllowed,
		Context:               map[string]any{"amount": float64(500), "currency": "USD"},
		Resource:              "order/42",
		Caller: domain.DecisionCallerChain{
			UserID:       "user_1",
			ClientID:     "client_agent",
			Act:          json.RawMessage(`{"sub":"client_agent"}`),
			DelegationID: "dlg_1",
			Grantor:      "user_1",
			Scopes:       []string{"refund"},
		},
		ApprovalStatus: "",
		ExpiresAt:      at.Add(domain.DecisionAllowTTL),
	}
	if decide == domain.DecideAsk {
		d.Status = domain.DecisionStatusPending
		d.ApprovalStatus = domain.ApprovalStatusPending
		d.ApprovalsRequired = 1
		d.ExpiresAt = at.Add(domain.DecisionAskTTL)
	}
	return d
}

func TestDecisionStatements_CreateAndGet(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, _ := ensureUserTestProject(t, d.stmts)
		at := authRequestNow()

		allowed := newTestDecision(projectID, domain.DecideAllow, at)
		require.NoError(t, d.stmts.CreateDecision(t.Context(), allowed))
		assert.True(t, domain.PrefixDecision.Matches(allowed.ID), "id %q is not dec_-prefixed", allowed.ID)
		assert.Empty(t, allowed.ApprovalID, "only a decision that asks has an approval")

		got, err := d.stmts.GetDecision(t.Context(), allowed.ID)
		require.NoError(t, err)
		assert.Equal(t, allowed.ProjectID, got.ProjectID)
		assert.Equal(t, allowed.Context, got.Context)
		assert.Equal(t, allowed.Caller.Scopes, got.Caller.Scopes)
		assert.JSONEq(t, string(allowed.Caller.Act), string(got.Caller.Act))
		assert.Equal(t, allowed.Caller.DelegationID, got.Caller.DelegationID)
		assert.Equal(t, allowed.ApplicationRevisionID, got.ApplicationRevisionID)
		assert.Equal(t, domain.DecisionStatusAllowed, got.Status)
		assert.WithinDuration(t, allowed.ExpiresAt, got.ExpiresAt, time.Microsecond)

		asked := newTestDecision(projectID, domain.DecideAsk, at)
		require.NoError(t, d.stmts.CreateDecision(t.Context(), asked))
		assert.True(t, domain.PrefixApproval.Matches(asked.ApprovalID), "approval id %q is not apv_-prefixed", asked.ApprovalID)

		byApproval, err := d.stmts.GetDecisionByApproval(t.Context(), asked.ApprovalID)
		require.NoError(t, err)
		assert.Equal(t, asked.ID, byApproval.ID)
		assert.Equal(t, 1, byApproval.ApprovalsRequired)

		_, err = d.stmts.GetDecision(t.Context(), "dec_unknown")
		assert.ErrorIs(t, err, new(database.NoRowFoundError), "an unknown decision is not found")
	})
}

// UpdateDecision moves a decision on only from the status it was read in:
// the loser of a race gets not found.
func TestDecisionStatements_UpdateIsCompareAndSet(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, _ := ensureUserTestProject(t, d.stmts)
		dec := newTestDecision(projectID, domain.DecideAllow, authRequestNow())
		require.NoError(t, d.stmts.CreateDecision(t.Context(), dec))

		dec.Status = domain.DecisionStatusSucceeded
		dec.OutcomeDetail = json.RawMessage(`{"refund_id":"re_1"}`)
		require.NoError(t, d.stmts.UpdateDecision(t.Context(), dec, domain.DecisionStatusAllowed, ""))

		got, err := d.stmts.GetDecision(t.Context(), dec.ID)
		require.NoError(t, err)
		assert.Equal(t, domain.DecisionStatusSucceeded, got.Status)
		assert.JSONEq(t, `{"refund_id":"re_1"}`, string(got.OutcomeDetail))

		dec.Status = domain.DecisionStatusUnknown
		err = d.stmts.UpdateDecision(t.Context(), dec, domain.DecisionStatusAllowed, "")
		assert.ErrorIs(t, err, new(database.NoRowFoundError), "a decision that moved on is not updated")
	})
}

// One answer per person: a second answer from the same approver is refused.
func TestDecisionStatements_ApprovalAnswers(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, _ := ensureUserTestProject(t, d.stmts)
		dec := newTestDecision(projectID, domain.DecideAsk, authRequestNow())
		require.NoError(t, d.stmts.CreateDecision(t.Context(), dec))

		answer := func(approver, ans string) *domain.ApprovalAnswer {
			return &domain.ApprovalAnswer{
				ProjectID: projectID, ApprovalID: dec.ApprovalID, DecisionID: dec.ID,
				ApproverID: approver, Answer: ans, Method: domain.ApprovalMethodPasskey,
			}
		}
		require.NoError(t, d.stmts.CreateApprovalAnswer(t.Context(), answer("user_a", domain.ApprovalAnswerApprove)))
		require.NoError(t, d.stmts.CreateApprovalAnswer(t.Context(), answer("user_b", domain.ApprovalAnswerDecline)))
		err := d.stmts.CreateApprovalAnswer(t.Context(), answer("user_a", domain.ApprovalAnswerDecline))
		assert.ErrorIs(t, err, new(database.UniqueError), "a second answer from one person is refused")

		got, err := d.stmts.ListApprovalAnswers(t.Context(), projectID, dec.ApprovalID)
		require.NoError(t, err)
		require.Len(t, got, 2)
		assert.Equal(t, "user_a", got[0].ApproverID)
		assert.Equal(t, domain.ApprovalAnswerApprove, got[0].Answer)
		assert.Equal(t, "user_b", got[1].ApproverID)
	})
}

// ListLapsedDecisions finds the decisions of a status whose time is up.
func TestDecisionStatements_ListLapsed(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		projectID, _ := ensureUserTestProject(t, d.stmts)
		at := authRequestNow()
		lapsed := newTestDecision(projectID, domain.DecideAllow, at.Add(-time.Hour))
		require.NoError(t, d.stmts.CreateDecision(t.Context(), lapsed))
		open := newTestDecision(projectID, domain.DecideAllow, at)
		require.NoError(t, d.stmts.CreateDecision(t.Context(), open))
		pending := newTestDecision(projectID, domain.DecideAsk, at.Add(-48*time.Hour))
		require.NoError(t, d.stmts.CreateDecision(t.Context(), pending))

		ids := func(status domain.DecisionStatus) []string {
			got, err := d.stmts.ListLapsedDecisions(t.Context(), status, at, 1000)
			require.NoError(t, err)
			var out []string
			for _, dec := range got {
				if dec.ProjectID == projectID {
					out = append(out, dec.ID)
				}
			}
			return out
		}
		assert.Equal(t, []string{lapsed.ID}, ids(domain.DecisionStatusAllowed))
		assert.Equal(t, []string{pending.ID}, ids(domain.DecisionStatusPending))
	})
}
