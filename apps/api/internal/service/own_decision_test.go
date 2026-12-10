package service_test

import (
	"context"
	"net/url"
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

// An agent's createGrant on the shop project, for user_alice through Claude.
func ownGrant() service.OwnOperation {
	return service.OwnOperation{
		ProjectID:       domain.PlatformProjectID,
		API:             "https://zitadel.test/api/v1/mcp",
		Operation:       "createGrant",
		TargetProjectID: "proj_shop",
		Method:          "POST",
		Path:            "/api/v1/projects/proj_shop/grants",
		RequestSHA256:   "sha_1",
		Caller:          domain.DecisionCallerChain{UserID: "user_alice", ClientID: "client_claude"},
	}
}

func approvalPage(approvalID string) string {
	return "https://console.test/console/approvals/" + approvalID
}

// ownDecision is the decision an earlier call of ownGrant recorded.
func ownDecision(status domain.DecisionStatus) *domain.Decision {
	d := &domain.Decision{
		ProjectID: "proj_shop", ID: "dec_1", API: ownGrant().API, AskedBy: "client_claude", Action: "createGrant",
		Decision: domain.DecideAsk, Reason: domain.DecisionReasonNoRule, Status: status,
		Context:           map[string]any{domain.OwnDecisionProject: "proj_shop", domain.OwnDecisionRequest: "sha_1"},
		Caller:            ownGrant().Caller,
		ApprovalID:        "apv_1",
		ApprovalStatus:    domain.ApprovalStatusPending,
		ApprovalsRequired: 1,
		ExpiresAt:         time.Now().Add(time.Hour),
	}
	if status == domain.DecisionStatusAllowed {
		d.ApprovalStatus, d.ApprovalsGiven = domain.ApprovalStatusGranted, 1
		d.ExpiresAt = time.Now().Add(domain.DecisionAllowTTL)
	}
	return d
}

func approvalDetails(t *testing.T, err error) service.OwnOperationApproval {
	t.Helper()
	require.ErrorIs(t, err, domain.ErrAuthApprovalRequired())
	var e domain.Error
	require.ErrorAs(t, err, &e)
	details, ok := e.Details.(service.OwnOperationApproval)
	require.True(t, ok, "the refusal names the approval")
	return details
}

// The first call records a decision in the project it acts on, which asks
// one approval, and answers with its page.
func TestAdmitOwnOperation_AsksOnce(t *testing.T) {
	t.Parallel()
	svc, stmts := newDecisionService(t, fakeDecisionTokens{})
	stmts.EXPECT().FindOwnDecision(gomock.Any(), "proj_shop", "createGrant", "user_alice", "client_claude", "sha_1").
		Return(nil, &database.NoRowFoundError{})
	var stored *domain.Decision
	stmts.EXPECT().CreateDecision(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, d *domain.Decision) error {
		d.ApprovalID = "apv_1"
		stored = d
		return nil
	})
	var event *domain.Event
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
		event = ev
		return nil
	})

	decision, err := svc.AdmitOwnOperation(middleware.WithCorrelation(t.Context()), ownGrant(), approvalPage)
	assert.Nil(t, decision)
	assert.Equal(t, service.OwnOperationApproval{
		DecisionID: "dec_1", ApprovalID: "apv_1", ApprovalURL: "https://console.test/console/approvals/apv_1",
	}, approvalDetails(t, err))
	assert.Equal(t, "proj_shop", stored.ProjectID, "the project acted on holds the decision and its events")
	assert.True(t, stored.Own())
	assert.Equal(t, domain.DecideAsk, stored.Decision)
	assert.Equal(t, 1, stored.ApprovalsRequired)
	assert.Equal(t, "sha_1", stored.Context[domain.OwnDecisionRequest])
	assert.Equal(t, domain.EventTypeAuthzDecisionAsked, event.EventType)
	assert.Equal(t, "proj_shop", event.ProjectID)
}

// An operation on the caller's own account is recorded where they live.
func TestAdmitOwnOperation_OwnAccount(t *testing.T) {
	t.Parallel()
	svc, stmts := newDecisionService(t, fakeDecisionTokens{})
	op := ownGrant()
	op.Operation, op.TargetProjectID = "createMyPersonalAccessToken", ""
	stmts.EXPECT().FindOwnDecision(gomock.Any(), domain.PlatformProjectID, gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		Return(nil, &database.NoRowFoundError{})
	stmts.EXPECT().CreateDecision(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, d *domain.Decision) error {
		assert.Equal(t, domain.PlatformProjectID, d.ProjectID)
		d.ApprovalID = "apv_1"
		return nil
	})
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil)
	_, err := svc.AdmitOwnOperation(middleware.WithCorrelation(t.Context()), op, approvalPage)
	approvalDetails(t, err)
}

// A retry while the approval is open answers with the same one.
func TestAdmitOwnOperation_PendingAnswersTheSameApproval(t *testing.T) {
	t.Parallel()
	svc, stmts := newDecisionService(t, fakeDecisionTokens{})
	stmts.EXPECT().FindOwnDecision(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		Return(ownDecision(domain.DecisionStatusPending), nil)
	_, err := svc.AdmitOwnOperation(t.Context(), ownGrant(), approvalPage)
	assert.Equal(t, "apv_1", approvalDetails(t, err).ApprovalID)
}

// A pending approval that ran out asks anew.
func TestAdmitOwnOperation_LapsedAsksAnew(t *testing.T) {
	t.Parallel()
	svc, stmts := newDecisionService(t, fakeDecisionTokens{})
	lapsed := ownDecision(domain.DecisionStatusPending)
	lapsed.ExpiresAt = time.Now().Add(-time.Minute)
	stmts.EXPECT().FindOwnDecision(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(lapsed, nil)
	stmts.EXPECT().CreateDecision(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, d *domain.Decision) error {
		d.ApprovalID = "apv_2"
		return nil
	})
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil)
	_, err := svc.AdmitOwnOperation(middleware.WithCorrelation(t.Context()), ownGrant(), approvalPage)
	assert.Equal(t, "apv_2", approvalDetails(t, err).ApprovalID)
}

// A granted approval lets the same request through once: it is used, its
// outcome unknown until the operation answers, which records it.
func TestAdmitOwnOperation_GrantedLetsThroughOnce(t *testing.T) {
	t.Parallel()
	svc, stmts := newDecisionService(t, fakeDecisionTokens{})
	stmts.EXPECT().FindOwnDecision(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		Return(ownDecision(domain.DecisionStatusAllowed), nil)
	stmts.EXPECT().UpdateDecision(gomock.Any(), gomock.Any(), domain.DecisionStatusAllowed, domain.ApprovalStatusGranted).
		DoAndReturn(func(_ context.Context, d *domain.Decision, _ domain.DecisionStatus, _ domain.ApprovalStatus) error {
			assert.Equal(t, domain.DecisionStatusUnknown, d.Status)
			return nil
		})
	ctx := middleware.WithCorrelation(t.Context())
	decision, err := svc.AdmitOwnOperation(ctx, ownGrant(), approvalPage)
	require.NoError(t, err)
	require.NotNil(t, decision)

	stmts.EXPECT().UpdateDecision(gomock.Any(), gomock.Any(), domain.DecisionStatusUnknown, domain.ApprovalStatusGranted).
		DoAndReturn(func(_ context.Context, d *domain.Decision, _ domain.DecisionStatus, _ domain.ApprovalStatus) error {
			assert.Equal(t, domain.DecisionStatusSucceeded, d.Status)
			return nil
		})
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
		assert.Equal(t, domain.EventTypeAuthzOutcomeReported, ev.EventType)
		return nil
	})
	require.NoError(t, svc.FinishOwnOperation(ctx, decision, true))
}

// Two retries that race for one granted approval: the one that loses asks
// anew rather than running twice.
func TestAdmitOwnOperation_UsedByARaceAsksAnew(t *testing.T) {
	t.Parallel()
	svc, stmts := newDecisionService(t, fakeDecisionTokens{})
	stmts.EXPECT().FindOwnDecision(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		Return(ownDecision(domain.DecisionStatusAllowed), nil)
	stmts.EXPECT().UpdateDecision(gomock.Any(), gomock.Any(), domain.DecisionStatusAllowed, gomock.Any()).Return(&database.NoRowFoundError{})
	stmts.EXPECT().CreateDecision(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, d *domain.Decision) error {
		d.ApprovalID = "apv_2"
		return nil
	})
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil)
	decision, err := svc.AdmitOwnOperation(middleware.WithCorrelation(t.Context()), ownGrant(), approvalPage)
	assert.Nil(t, decision)
	assert.Equal(t, "apv_2", approvalDetails(t, err).ApprovalID)
}

// The same arguments in another order, or the query in another order, name
// the same request; another value names another.
func TestOwnRequestSHA256(t *testing.T) {
	t.Parallel()
	hash := func(query string, body string) string {
		values, err := url.ParseQuery(query)
		require.NoError(t, err)
		sum, err := service.OwnRequestSHA256("POST", "/api/v1/projects/proj_shop/grants", values, []byte(body))
		require.NoError(t, err)
		return sum
	}
	same := hash("a=1&b=2", `{"user_id":"user_bob","relation":"admin"}`)
	assert.Equal(t, same, hash("b=2&a=1", `{ "relation": "admin", "user_id": "user_bob" }`))
	assert.NotEqual(t, same, hash("a=1&b=2", `{"user_id":"user_mallory","relation":"admin"}`))
	assert.NotEqual(t, same, hash("a=1", `{"user_id":"user_bob","relation":"admin"}`))
	other, err := service.OwnRequestSHA256("DELETE", "/api/v1/projects/proj_shop/grants", nil, nil)
	require.NoError(t, err)
	assert.NotEqual(t, same, other)
	_, err = service.OwnRequestSHA256("POST", "/x", nil, []byte("not json"))
	require.NoError(t, err, "a body that is not JSON counts as its text")
}

// ownApprovers signs in platform people only.
type ownApprovers map[string]*service.Approver

func (f ownApprovers) AuthenticateApprover(_ context.Context, projectID, token string) (*service.Approver, error) {
	if projectID != domain.PlatformProjectID {
		return nil, domain.ErrInvalidToken()
	}
	if a, ok := f[token]; ok {
		return a, nil
	}
	return nil, domain.ErrInvalidToken()
}

func newOwnApprovalService(t *testing.T, decision *domain.Decision) *service.ApprovalService {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	stmts.EXPECT().GetDecisionByApproval(gomock.Any(), decision.ApprovalID).Return(decision, nil).AnyTimes()
	stmts.EXPECT().ListApprovalAnswers(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes()
	now := time.Now()
	approvers := ownApprovers{
		"tok_alice": {UserID: "user_alice", Method: domain.ApprovalMethodPasskey, CheckedAt: now},
		"tok_admin": {UserID: "user_admin", Method: domain.ApprovalMethodPasskey, CheckedAt: now},
		"tok_bob":   {UserID: "user_bob", Method: domain.ApprovalMethodPasskey, CheckedAt: now},
	}
	return service.NewApprovalService(service.NewPool(pool), domain.PlatformProjectID, approvers, fakeApproverRelation{"user_bob"}, nil, nil)
}

// The person the agent acts for approves their own agent's act, and so does
// an admin of the project it acts on; nobody else, not even who holds
// approver on an API.
func TestApprovalService_OwnOperationApprovers(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name    string
		target  string
		token   string
		allowed bool
	}{
		{name: "the person acted for", target: "proj_shop", token: "tok_alice", allowed: true},
		{name: "an admin of the project", target: "proj_shop", token: "tok_admin", allowed: true},
		{name: "anyone else", target: "proj_shop", token: "tok_bob"},
		{name: "the person, on their own account", target: "", token: "tok_alice", allowed: true},
		{name: "an admin, on someone's own account", target: "", token: "tok_admin"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			decision := ownDecision(domain.DecisionStatusPending)
			decision.Context[domain.OwnDecisionProject] = tt.target
			_, err := newOwnApprovalService(t, decision).GetApproval(t.Context(), tt.token, "apv_1")
			if tt.allowed {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, domain.ErrApprovalForbidden())
		})
	}
}

// One of Zitadel's own operations is approved on the platform issuer.
func TestApprovalService_OwnOperationSignsInOnThePlatform(t *testing.T) {
	t.Parallel()
	signIn, err := newOwnApprovalService(t, ownDecision(domain.DecisionStatusPending)).SignIn(t.Context(), "apv_1")
	require.NoError(t, err)
	assert.Equal(t, &service.ApprovalSignIn{ProjectID: domain.PlatformProjectID}, signIn)
}
