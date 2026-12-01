package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	cryptomock "github.com/zitadel/nextgen/internal/crypto/mock"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
)

// decisionFixture is a recorder whose event inserts are captured, and a
// password gate that records through it.
type decisionFixture struct {
	recorder *service.PolicyDecisionRecorder
	gate     *service.PasswordPolicy
	stmts    *servicemocks.MockAllStatements
	events   []*domain.Event
}

func newDecisionFixture(t *testing.T, decisions service.PolicyDecisions, resolver service.PolicyResolver, insertErr error) *decisionFixture {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockStatementPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()

	f := &decisionFixture{stmts: stmts}
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
		if insertErr != nil {
			return insertErr
		}
		f.events = append(f.events, ev)
		return nil
	}).AnyTimes()

	f.recorder = service.NewPolicyDecisionRecorder(service.PolicyEventsConfig{Decisions: decisions}, pool)
	gate, err := service.NewPasswordPolicy(mustPolicyEngine(t), resolver, nil, pool, f.recorder)
	require.NoError(t, err)
	f.gate = gate
	return f
}

func (f *decisionFixture) eventTypes() []domain.EventType {
	types := make([]domain.EventType, len(f.events))
	for i, ev := range f.events {
		types[i] = ev.EventType
	}
	return types
}

func minLength12() fixedPolicy {
	return fixedPolicy{config: map[string]any{"min_length": 12}}
}

func TestPolicyDecisions_DeniedIsRecorded(t *testing.T) {
	f := newDecisionFixture(t, service.PolicyDecisionsDeny, minLength12(), nil)

	err := checkErr(t, f.gate, service.SetPasswordInput{ProjectID: "proj_1", Password: "short"})
	require.ErrorIs(t, err, domain.ErrUserPasswordPolicyViolation(nil))

	require.Len(t, f.events, 1)
	ev := f.events[0]
	assert.Equal(t, domain.EventTypePolicyEvaluateDenied, ev.EventType)
	assert.Equal(t, domain.EventCategoryPolicy, ev.Category)
	assert.Equal(t, "proj_1", ev.ProjectID)
	require.NotNil(t, ev.EntityID)
	assert.Equal(t, "pol_1", *ev.EntityID)
	assert.Nil(t, ev.UserID)
	assert.JSONEq(t, `{"operation":"auth.factor.password.set","revision_id":"polrev_1","violations":{"min_length":12}}`, string(ev.Payload))
}

func TestPolicyDecisions_AllowedIsRecordedAtEvaluation(t *testing.T) {
	f := newDecisionFixture(t, service.PolicyDecisionsAll, minLength12(), nil)

	in := service.SetPasswordInput{ProjectID: "proj_1", UserID: "user_1", Password: "long enough password", SelfService: true}
	require.NoError(t, checkErr(t, f.gate, in))

	require.Len(t, f.events, 1)
	ev := f.events[0]
	assert.Equal(t, domain.EventTypePolicyEvaluateAllowed, ev.EventType)
	assert.Equal(t, domain.EventCategoryPolicy, ev.Category)
	require.NotNil(t, ev.UserID)
	assert.Equal(t, "user_1", *ev.UserID)
	assert.JSONEq(t, `{"operation":"auth.factor.password.set","revision_id":"polrev_1"}`, string(ev.Payload))
}

// A user id the request supplied is recorded only when it names a user: a
// sign-up mints its id before the user exists, and an API caller can name
// anyone.
func TestPolicyDecisions_NamesOnlyAnExistingUser(t *testing.T) {
	for name, tc := range map[string]struct {
		exists  bool
		readErr error
		named   bool
	}{
		"a user that exists":       {exists: true, named: true},
		"no such user":             {},
		"the lookup cannot answer": {readErr: errors.New("storage down")},
	} {
		t.Run(name, func(t *testing.T) {
			f := newDecisionFixture(t, service.PolicyDecisionsDeny, minLength12(), nil)
			f.stmts.EXPECT().UserExists(gomock.Any(), "proj_1", "user_1").Return(tc.exists, tc.readErr)

			err := checkErr(t, f.gate, service.SetPasswordInput{ProjectID: "proj_1", UserID: "user_1", Password: "short"})
			require.ErrorIs(t, err, domain.ErrUserPasswordPolicyViolation(nil))
			require.Len(t, f.events, 1)
			if !tc.named {
				assert.Nil(t, f.events[0].UserID)
				return
			}
			require.NotNil(t, f.events[0].UserID)
			assert.Equal(t, "user_1", *f.events[0].UserID)
		})
	}
}

func TestPolicyDecisions_BestEffort(t *testing.T) {
	f := newDecisionFixture(t, service.PolicyDecisionsAll, minLength12(), errors.New("storage down"))

	err := checkErr(t, f.gate, service.SetPasswordInput{ProjectID: "proj_1", Password: "short"})
	require.ErrorIs(t, err, domain.ErrUserPasswordPolicyViolation(nil), "the caller gets the denial when its event cannot be written")
	require.NoError(t, checkErr(t, f.gate, service.SetPasswordInput{ProjectID: "proj_1", Password: "long enough password"}),
		"an admitted password is not refused when its event cannot be written")
}

func TestPolicyDecisions_Selection(t *testing.T) {
	overCap := strings.Repeat("a", domain.MaxPasswordLength+1)
	denied := []domain.EventType{domain.EventTypePolicyEvaluateDenied}
	allowed := []domain.EventType{domain.EventTypePolicyEvaluateAllowed}
	for name, tc := range map[string]struct {
		decisions service.PolicyDecisions
		resolver  service.PolicyResolver
		in        service.SetPasswordInput
		want      []domain.EventType
	}{
		"none records no denial":           {service.PolicyDecisionsNone, minLength12(), service.SetPasswordInput{Password: "short"}, nil},
		"an unvalidated selection":         {"", minLength12(), service.SetPasswordInput{Password: "short"}, nil},
		"deny records no allowed decision": {service.PolicyDecisionsDeny, minLength12(), service.SetPasswordInput{Password: "long enough password"}, nil},
		"no instance, no decision":         {service.PolicyDecisionsAll, service.NoPolicyResolver{}, service.SetPasswordInput{Password: overCap}, nil},
		"a denial":                         {service.PolicyDecisionsAll, minLength12(), service.SetPasswordInput{Password: "short"}, denied},
		"an early check records no denial": {service.PolicyDecisionsAll, minLength12(), service.SetPasswordInput{Password: "short", EarlyCheck: true}, nil},
		"an early check records no allowed decision": {service.PolicyDecisionsAll, minLength12(),
			service.SetPasswordInput{Password: "long enough password", EarlyCheck: true}, nil},
		// A new user does not exist when the gate decides: no lookup, no name.
		"a sign-up's set": {service.PolicyDecisionsAll, minLength12(),
			service.SetPasswordInput{UserID: "user_1", Password: "long enough password", NewUser: true}, allowed},
		// The policy admits the candidate and the server's cap, a domain
		// guard, refuses it: no set was admitted, so nothing says one was.
		"the server's cap under a policy that allows": {service.PolicyDecisionsAll, minLength12(), service.SetPasswordInput{Password: overCap}, nil},
		"an admitted password":                        {service.PolicyDecisionsAll, minLength12(), service.SetPasswordInput{Password: "long enough password"}, allowed},
	} {
		t.Run(name, func(t *testing.T) {
			f := newDecisionFixture(t, tc.decisions, tc.resolver, nil)
			tc.in.ProjectID = "proj_1"
			_ = checkErr(t, f.gate, tc.in)
			assert.ElementsMatch(t, tc.want, f.eventTypes())
		})
	}
}

// The set evaluates in Prepare, before its transaction: the decision is on
// record when the write begins, and the write adds only its own event.
func TestPolicyDecisions_PasswordSetWritesNothingMoreInItsTransaction(t *testing.T) {
	ctrl := gomock.NewController(t)
	f := newDecisionFixture(t, service.PolicyDecisionsAll, minLength12(), nil)
	hasher := cryptomock.NewMockPasswordHasher(ctrl)
	hasher.EXPECT().Hash(gomock.Any(), gomock.Any()).Return("hash", nil)

	f.stmts.EXPECT().UserExists(gomock.Any(), "proj_1", "user_1").Return(true, nil)

	action := service.NewSetUserPasswordAction(
		service.SetPasswordInput{ProjectID: "proj_1", UserID: "user_1", Password: "long enough password"},
		service.FixedProjectHasherResolver{Hasher: hasher}, f.gate)
	require.NoError(t, action.Prepare(t.Context()))
	assert.Equal(t, []domain.EventType{domain.EventTypePolicyEvaluateAllowed}, f.eventTypes())

	f.stmts.EXPECT().SetUserPassword(gomock.Any(), gomock.Any()).Return(nil)
	require.NoError(t, action.Apply(t.Context(), f.stmts))
	assert.Equal(t, []domain.EventType{domain.EventTypePolicyEvaluateAllowed, domain.EventTypeAuthFactorPasswordSet}, f.eventTypes())
}

func TestPolicyDecisions_UserCreate(t *testing.T) {
	f := newDecisionFixture(t, service.PolicyDecisionsAll, service.NoPolicyResolver{}, nil)
	gate, err := service.NewUserCreatePolicy(twoChallenges(t), userCreatePolicy{config: map[string]any{"challenge": "turnstile"}}, f.recorder)
	require.NoError(t, err)

	require.NoError(t, gate.CheckSolved(t.Context(), "proj_1", "turnstile"))
	err = gate.CheckSolved(t.Context(), "proj_1", domain.SignupGateProvider)
	require.ErrorIs(t, err, domain.ErrFlowProofInvalid())

	require.Equal(t, []domain.EventType{domain.EventTypePolicyEvaluateAllowed, domain.EventTypePolicyEvaluateDenied}, f.eventTypes())
	assert.JSONEq(t, `{"operation":"user.create","revision_id":"polrev_1"}`, string(f.events[0].Payload))
	assert.JSONEq(t, `{"operation":"user.create","revision_id":"polrev_1","violations":{"challenge":"turnstile"}}`, string(f.events[1].Payload))
	assert.Nil(t, f.events[0].UserID, "a sign-up names no user")
}

func TestPolicyEventsConfig_Validate(t *testing.T) {
	for _, decisions := range []service.PolicyDecisions{service.PolicyDecisionsNone, service.PolicyDecisionsDeny, service.PolicyDecisionsAll} {
		require.NoError(t, service.PolicyEventsConfig{Decisions: decisions}.Validate())
	}
	for _, decisions := range []service.PolicyDecisions{"", "denied", "ALL"} {
		require.Error(t, service.PolicyEventsConfig{Decisions: decisions}.Validate())
	}
}
