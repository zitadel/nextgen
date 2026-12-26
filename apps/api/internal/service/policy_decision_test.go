package service_test

import (
	"context"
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
// password gate that records through it. What the shared gate records for a
// decision is covered by its own tests; these cover what each operation
// asks of it.
type decisionFixture struct {
	recorder *service.PolicyDecisionRecorder
	gate     *service.PasswordPolicy
	stmts    *servicemocks.MockAllStatements
	events   []*domain.Event
}

func newDecisionFixture(t *testing.T, resolver service.PolicyResolver) *decisionFixture {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockStatementPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()

	f := &decisionFixture{stmts: stmts}
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
		f.events = append(f.events, ev)
		return nil
	}).AnyTimes()

	f.recorder = service.NewPolicyDecisionRecorder(service.PolicyEventsConfig{Decisions: service.PolicyDecisionsAll}, pool)
	gate, err := service.NewPasswordPolicy(service.NewPolicyGates(mustPolicyEngine(t), resolver, f.recorder), nil, pool)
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

func TestPasswordPolicy_RecordsItsDecision(t *testing.T) {
	overCap := strings.Repeat("a", domain.MaxPasswordLength+1)
	denied := []domain.EventType{domain.EventTypePolicyEvaluateDenied}
	allowed := []domain.EventType{domain.EventTypePolicyEvaluateAllowed}
	capped := fixedPolicy{config: map[string]any{"max_length": 20}}
	for name, tc := range map[string]struct {
		resolver service.PolicyResolver
		in       service.SetPasswordInput
		want     []domain.EventType
	}{
		"a refused password":   {minLength12(), service.SetPasswordInput{Password: "short"}, denied},
		"an admitted password": {minLength12(), service.SetPasswordInput{Password: "long enough password"}, allowed},
		// An early check runs before a sign-up has spent its proof of work,
		// and the set checks again.
		"an early check records no denial": {minLength12(), service.SetPasswordInput{Password: "short", EarlyCheck: true}, nil},
		"an early check records no allowed decision": {minLength12(),
			service.SetPasswordInput{Password: "long enough password", EarlyCheck: true}, nil},
		// The server's cap, a domain guard, refuses the candidate whatever
		// the policy says: no set was admitted, so nothing says one was.
		"over the server's cap, admitted by the policy": {minLength12(), service.SetPasswordInput{Password: overCap}, nil},
		"over the server's cap, refused by the policy":  {capped, service.SetPasswordInput{Password: overCap}, denied},
	} {
		t.Run(name, func(t *testing.T) {
			f := newDecisionFixture(t, tc.resolver)
			tc.in.ProjectID = "proj_1"
			_ = checkErr(t, f.gate, tc.in)
			assert.ElementsMatch(t, tc.want, f.eventTypes())
		})
	}
}

func TestPasswordPolicy_NamesTheUserOfItsDecision(t *testing.T) {
	password := "long enough password"
	t.Run("a user changing their own password, without a lookup", func(t *testing.T) {
		f := newDecisionFixture(t, minLength12())
		in := service.SetPasswordInput{ProjectID: "proj_1", UserID: "user_1", Password: password, SelfService: true}
		require.NoError(t, checkErr(t, f.gate, in))
		require.Len(t, f.events, 1)
		require.NotNil(t, f.events[0].UserID)
		assert.Equal(t, "user_1", *f.events[0].UserID)
	})
	t.Run("a user an administrator names, once found", func(t *testing.T) {
		f := newDecisionFixture(t, minLength12())
		f.stmts.EXPECT().UserExists(gomock.Any(), "proj_1", "user_1").Return(true, nil)
		require.NoError(t, checkErr(t, f.gate, service.SetPasswordInput{ProjectID: "proj_1", UserID: "user_1", Password: password}))
		require.Len(t, f.events, 1)
		require.NotNil(t, f.events[0].UserID)
		assert.Equal(t, "user_1", *f.events[0].UserID)
	})
	t.Run("no user at a sign-up, without a lookup", func(t *testing.T) {
		f := newDecisionFixture(t, minLength12())
		in := service.SetPasswordInput{ProjectID: "proj_1", UserID: "user_1", Password: password, NewUser: true}
		require.NoError(t, checkErr(t, f.gate, in))
		require.Len(t, f.events, 1)
		assert.Nil(t, f.events[0].UserID)
	})
}

// The set evaluates in Prepare, before its transaction: the decision is on
// record when the write begins, and the write adds only its own event.
func TestSetPasswordAction_WritesNoDecisionInItsTransaction(t *testing.T) {
	ctrl := gomock.NewController(t)
	f := newDecisionFixture(t, minLength12())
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

func TestUserCreatePolicy_RecordsItsDecision(t *testing.T) {
	f := newDecisionFixture(t, service.NoPolicyResolver{})
	gate, err := service.NewUserCreatePolicy(service.NewPolicyGates(twoChallenges(t), userCreatePolicy{config: map[string]any{"challenge": "turnstile"}}, f.recorder))
	require.NoError(t, err)

	require.NoError(t, gate.CheckSolved(t.Context(), "proj_1", "turnstile"))
	err = gate.CheckSolved(t.Context(), "proj_1", domain.SignupChallengeProofOfWork)
	require.ErrorIs(t, err, domain.ErrSignUpProofInvalid())

	require.Equal(t, []domain.EventType{domain.EventTypePolicyEvaluateAllowed, domain.EventTypePolicyEvaluateDenied}, f.eventTypes())
	assert.JSONEq(t, `{"operation":"user.create","revision_id":"polrev_1"}`, string(f.events[0].Payload))
	assert.JSONEq(t, `{"operation":"user.create","revision_id":"polrev_1","violations":{"challenge":"turnstile"}}`, string(f.events[1].Payload))
	assert.Nil(t, f.events[0].UserID, "a sign-up names no user")
}

func TestAuthenticationPolicy_RecordsTheDecisionItRefusesOn(t *testing.T) {
	f := newDecisionFixture(t, service.NoPolicyResolver{})
	gate, err := service.NewAuthenticationPolicy(service.NewPolicyGates(mustPolicyEngine(t), userCreatePolicy{config: map[string]any{"mfa_enforced": true}}, f.recorder), "auth.attempt.hand_off")
	require.NoError(t, err)
	password := []domain.AuthCheck{&domain.AuthFactorPassword{}}
	passkey := []domain.AuthCheck{&domain.AuthFactorPasskey{UserVerified: true}}

	for _, checks := range [][]domain.AuthCheck{passkey, password} {
		_, err = gate.Check(t.Context(), "proj_1", "", checks, false)
		require.NoError(t, err)
	}
	require.Empty(t, f.events, "an evaluation that only reports state")

	for _, checks := range [][]domain.AuthCheck{passkey, password} {
		_, err = gate.Check(t.Context(), "proj_1", "", checks, true)
		require.NoError(t, err)
	}
	require.Equal(t, []domain.EventType{domain.EventTypePolicyEvaluateAllowed, domain.EventTypePolicyEvaluateDenied}, f.eventTypes())
}
