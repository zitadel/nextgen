package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// fakeApprovers signs in whoever the token names, as tokens["…"] says.
type fakeApprovers map[string]*service.Approver

func (f fakeApprovers) AuthenticateApprover(_ context.Context, projectID, token string) (*service.Approver, error) {
	if projectID != "proj_shop" {
		return nil, domain.ErrInvalidToken()
	}
	a, ok := f[token]
	if !ok {
		return nil, domain.ErrInvalidToken()
	}
	return a, nil
}

// fakeApproverRelation holds approver on shopAPI for the users it lists.
type fakeApproverRelation []string

func (f fakeApproverRelation) IsApprover(_ context.Context, projectID, api, userID string) (bool, error) {
	if projectID != "proj_shop" || api != shopAPI {
		return false, nil
	}
	if slices.Contains(f, userID) {
		return true, nil
	}
	return false, nil
}

// IsProjectAdmin holds admin on proj_shop for user_admin alone.
func (f fakeApproverRelation) IsProjectAdmin(_ context.Context, projectID, userID string) (bool, error) {
	return projectID == "proj_shop" && userID == "user_admin", nil
}

// pendingDecision is the 600 refund: asked, waiting for required approvals.
func pendingDecision(required int) *domain.Decision {
	d := allowedDecision()
	d.Decision, d.Rule = domain.DecideAsk, "medium"
	d.Status, d.ExpiresAt = domain.DecisionStatusPending, time.Now().Add(time.Hour)
	d.ApprovalID, d.ApprovalStatus = "apv_1", domain.ApprovalStatusPending
	d.ApprovalsRequired = required
	return d
}

func newApprovalService(t *testing.T, decision *domain.Decision) (*service.ApprovalService, *servicemocks.MockAllStatements) {
	t.Helper()
	return newNamingApprovalService(t, decision, nil, nil)
}

// newNamingApprovalService is newApprovalService with the reads that name who
// asks.
func newNamingApprovalService(t *testing.T, decision *domain.Decision, clients service.ApprovalClients, users service.UserRefResolver) (*service.ApprovalService, *servicemocks.MockAllStatements) {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	statementer.EXPECT().Statements().Return(stmts).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		}).AnyTimes()
	if decision != nil {
		stmts.EXPECT().GetDecisionByApproval(gomock.Any(), decision.ApprovalID).Return(decision, nil).AnyTimes()
	}
	now := time.Now()
	approvers := fakeApprovers{
		"tok_bob":      {UserID: "user_bob", Method: domain.ApprovalMethodPasskey, CheckedAt: now.Add(-time.Minute)},
		"tok_carol":    {UserID: "user_carol", Method: domain.ApprovalMethodSSO, CheckedAt: now.Add(-time.Minute)},
		"tok_bob_old":  {UserID: "user_bob", Method: domain.ApprovalMethodPasskey, CheckedAt: now.Add(-6 * time.Minute)},
		"tok_bob_pass": {UserID: "user_bob", CheckedAt: now},
		"tok_alice":    {UserID: "user_alice", Method: domain.ApprovalMethodPasskey, CheckedAt: now},
		"tok_dave":     {UserID: "user_dave", Method: domain.ApprovalMethodPasskey, CheckedAt: now},
	}
	return service.NewApprovalService(service.NewPool(pool), domain.PlatformProjectID, approvers, fakeApproverRelation{"user_bob", "user_carol", "user_alice"}, clients, users), stmts
}

// One approval grants the 600 refund: the decision is allowed for five
// minutes, and the answer and the close are events in the decision's chain.
func TestApprovalService_ApproveGrants(t *testing.T) {
	t.Parallel()
	svc, stmts := newApprovalService(t, pendingDecision(1))
	stmts.EXPECT().CreateApprovalAnswer(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, a *domain.ApprovalAnswer) error {
		assert.Equal(t, "user_bob", a.ApproverID)
		assert.Equal(t, domain.ApprovalMethodPasskey, a.Method)
		assert.Equal(t, "dec_1", a.DecisionID)
		return nil
	})
	stmts.EXPECT().UpdateDecision(gomock.Any(), gomock.Any(), domain.DecisionStatusPending, domain.ApprovalStatusPending).Return(nil)
	var events []*domain.Event
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
		events = append(events, ev)
		return nil
	}).Times(2)
	stmts.EXPECT().ListApprovalAnswers(gomock.Any(), "proj_shop", "apv_1").Return([]*domain.ApprovalAnswer{{ApproverID: "user_bob"}}, nil)

	got, err := svc.Answer(middleware.WithCorrelation(t.Context()), "tok_bob", "apv_1", domain.ApprovalAnswerApprove)
	require.NoError(t, err)
	assert.Equal(t, domain.DecisionStatusAllowed, got.Decision.Status)
	assert.Equal(t, domain.ApprovalStatusGranted, got.Decision.ApprovalStatus)
	assert.Equal(t, 1, got.Decision.ApprovalsGiven)
	assert.WithinDuration(t, time.Now().Add(domain.DecisionAllowTTL), got.Decision.ExpiresAt, time.Second)
	require.Len(t, events, 2)
	assert.Equal(t, domain.EventTypeAuthzApprovalAnswered, events[0].EventType)
	assert.Equal(t, domain.EventTypeAuthzApprovalClosed, events[1].EventType)
	assert.JSONEq(t, `{"decision_id":"dec_1","status":"granted"}`, string(events[1].Payload))
	for _, ev := range events {
		require.NotNil(t, ev.CorrelationID)
		assert.Equal(t, "dec_1", *ev.CorrelationID)
		require.NotNil(t, ev.EntityID)
		assert.Equal(t, "apv_1", *ev.EntityID)
		assert.Equal(t, "user_alice", *ev.UserID, "the event concerns the user acted for")
	}
}

// With two approvals required, the first leaves the approval pending.
func TestApprovalService_ApproveCounts(t *testing.T) {
	t.Parallel()
	svc, stmts := newApprovalService(t, pendingDecision(2))
	stmts.EXPECT().CreateApprovalAnswer(gomock.Any(), gomock.Any()).Return(nil)
	stmts.EXPECT().UpdateDecision(gomock.Any(), gomock.Any(), domain.DecisionStatusPending, domain.ApprovalStatusPending).Return(nil)
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
		assert.Equal(t, domain.EventTypeAuthzApprovalAnswered, ev.EventType)
		return nil
	})
	stmts.EXPECT().ListApprovalAnswers(gomock.Any(), "proj_shop", "apv_1").Return(nil, nil)

	got, err := svc.Answer(t.Context(), "tok_carol", "apv_1", domain.ApprovalAnswerApprove)
	require.NoError(t, err)
	assert.Equal(t, domain.DecisionStatusPending, got.Decision.Status)
	assert.Equal(t, 1, got.Decision.ApprovalsGiven)
}

// One decline ends the approval.
func TestApprovalService_DeclineEnds(t *testing.T) {
	t.Parallel()
	svc, stmts := newApprovalService(t, pendingDecision(2))
	stmts.EXPECT().CreateApprovalAnswer(gomock.Any(), gomock.Any()).Return(nil)
	stmts.EXPECT().UpdateDecision(gomock.Any(), gomock.Any(), domain.DecisionStatusPending, domain.ApprovalStatusPending).Return(nil)
	var types []domain.EventType
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
		types = append(types, ev.EventType)
		return nil
	}).Times(2)
	stmts.EXPECT().ListApprovalAnswers(gomock.Any(), "proj_shop", "apv_1").Return(nil, nil)

	got, err := svc.Answer(t.Context(), "tok_bob", "apv_1", domain.ApprovalAnswerDecline)
	require.NoError(t, err)
	assert.Equal(t, domain.DecisionStatusDeclined, got.Decision.Status)
	assert.Equal(t, domain.ApprovalStatusDeclined, got.Decision.ApprovalStatus)
	assert.Equal(t, []domain.EventType{domain.EventTypeAuthzApprovalAnswered, domain.EventTypeAuthzApprovalClosed}, types)
}

// Nothing is written for an answer the service refuses.
func TestApprovalService_Refusals(t *testing.T) {
	t.Parallel()
	expired := pendingDecision(1)
	expired.ExpiresAt = time.Now().Add(-time.Minute)
	withPerson := pendingDecision(1)
	withPerson.Caller.Act = json.RawMessage(`{"sub":"client_agent","act":{"sub":"user_carol"}}`)
	for name, tc := range map[string]struct {
		decision *domain.Decision
		token    string
		approval string
		want     domain.Error
	}{
		"an unknown approval":             {token: "tok_bob", approval: "apv_unknown", want: domain.ErrApprovalNotFound()},
		"not an approval id":              {token: "tok_bob", approval: "dec_1", want: domain.ErrApprovalNotFound()},
		"no sign-in":                      {decision: pendingDecision(1), approval: "apv_1", want: domain.ErrApprovalUnauthorized()},
		"a token of no one":               {decision: pendingDecision(1), token: "tok_nobody", approval: "apv_1", want: domain.ErrApprovalUnauthorized()},
		"a passkey six minutes ago":       {decision: pendingDecision(1), token: "tok_bob_old", approval: "apv_1", want: domain.ErrApprovalStepUpRequired()},
		"a password only":                 {decision: pendingDecision(1), token: "tok_bob_pass", approval: "apv_1", want: domain.ErrApprovalStepUpRequired()},
		"no approver relation":            {decision: pendingDecision(1), token: "tok_dave", approval: "apv_1", want: domain.ErrApprovalForbidden()},
		"the user the decision acts for":  {decision: pendingDecision(1), token: "tok_alice", approval: "apv_1", want: domain.ErrApprovalSelf()},
		"a person in the chain that acts": {decision: withPerson, token: "tok_carol", approval: "apv_1", want: domain.ErrApprovalSelf()},
		"an approval that expired":        {decision: expired, token: "tok_bob", approval: "apv_1", want: domain.ErrApprovalConflict("")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc, stmts := newApprovalService(t, tc.decision)
			if tc.decision == nil && tc.approval == "apv_unknown" {
				stmts.EXPECT().GetDecisionByApproval(gomock.Any(), "apv_unknown").Return(nil, database.NewNoRowFoundError(nil))
			}
			_, err := svc.Answer(t.Context(), tc.token, tc.approval, domain.ApprovalAnswerApprove)
			assert.ErrorIs(t, err, tc.want)
			// The page shows the message: one's own agent's request says so.
			if got, ok := errors.AsType[domain.Error](err); ok && got.Code == tc.want.Code {
				assert.Equal(t, tc.want.Message, got.Message)
			}
		})
	}
}

// A second answer from one person, or a lost race, is a conflict.
func TestApprovalService_AnswerConflicts(t *testing.T) {
	t.Parallel()
	for name, storeErr := range map[string]error{
		"already answered": database.NewUniqueError("approval_answers", "pk", nil),
		"a race":           nil,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc, stmts := newApprovalService(t, pendingDecision(2))
			if storeErr != nil {
				stmts.EXPECT().CreateApprovalAnswer(gomock.Any(), gomock.Any()).Return(storeErr)
			} else {
				stmts.EXPECT().CreateApprovalAnswer(gomock.Any(), gomock.Any()).Return(nil)
				stmts.EXPECT().UpdateDecision(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(database.NewNoRowFoundError(nil))
			}
			_, err := svc.Answer(t.Context(), "tok_bob", "apv_1", domain.ApprovalAnswerApprove)
			assert.ErrorIs(t, err, domain.ErrApprovalConflict(""))
		})
	}
}

// GetApproval shows an approver the approval and its answers, and a
// stranger nothing.
func TestApprovalService_GetApproval(t *testing.T) {
	t.Parallel()
	svc, stmts := newApprovalService(t, pendingDecision(1))
	stmts.EXPECT().ListApprovalAnswers(gomock.Any(), "proj_shop", "apv_1").Return([]*domain.ApprovalAnswer{{ApproverID: "user_carol"}}, nil)
	got, err := svc.GetApproval(t.Context(), "tok_bob", "apv_1")
	require.NoError(t, err)
	assert.Equal(t, "dec_1", got.Decision.ID)
	assert.Len(t, got.Answers, 1)

	_, err = svc.GetApproval(t.Context(), "tok_dave", "apv_1")
	assert.True(t, errors.Is(err, domain.ErrApprovalForbidden()))
}

// fakeClients names one client of the shop project.
type fakeClients map[string]string

func (f fakeClients) Client(_ context.Context, projectID, deploymentID, clientID string) (domain.ApplicationClientDocument, error) {
	name, ok := f[clientID]
	if projectID != "proj_shop" || deploymentID != "" || !ok {
		return domain.ApplicationClientDocument{}, errors.New("no such client")
	}
	return domain.ApplicationClientDocument{Name: name}, nil
}

// fakeUserRefs resolves the users it holds; a nil map fails the read.
type fakeUserRefs map[string]domain.UserRef

func (f fakeUserRefs) ResolveUserRefs(_ context.Context, _ string, userIDs []string) (map[string]domain.UserRef, error) {
	if f == nil {
		return nil, errors.New("schemas unavailable")
	}
	out := map[string]domain.UserRef{}
	for _, id := range userIDs {
		if ref, ok := f[id]; ok {
			out[id] = ref
		}
	}
	return out, nil
}

func (f fakeUserRefs) ResolveRefsForUsers(context.Context, string, []*domain.User) (map[string]domain.UserRef, error) {
	return nil, errors.New("not used")
}

// The approval names who asks: the client's name and the user's identity,
// not their IDs. A name that cannot be read is left out, never an error.
func TestApprovalService_GetApproval_AskedBy(t *testing.T) {
	t.Parallel()
	decision := pendingDecision(1)
	ref := domain.UserRef{UserID: decision.Caller.UserID, Identifier: "ada@shop.example", IdentifierProperty: "email", Display: "Ada"}
	for name, tc := range map[string]struct {
		clients service.ApprovalClients
		users   service.UserRefResolver
		want    service.ApprovalAskedBy
	}{
		"both named": {
			clients: fakeClients{decision.Caller.ClientID: "Claude"},
			users:   fakeUserRefs{decision.Caller.UserID: ref},
			want:    service.ApprovalAskedBy{ClientName: "Claude", User: &ref},
		},
		"unknown client, failed user read": {
			clients: fakeClients{},
			users:   fakeUserRefs(nil),
			want:    service.ApprovalAskedBy{},
		},
		"no readers": {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc, stmts := newNamingApprovalService(t, decision, tc.clients, tc.users)
			stmts.EXPECT().ListApprovalAnswers(gomock.Any(), "proj_shop", "apv_1").Return(nil, nil)
			got, err := svc.GetApproval(t.Context(), "tok_bob", "apv_1")
			require.NoError(t, err)
			assert.Equal(t, tc.want, got.AskedBy)
		})
	}
}
