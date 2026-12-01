package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	cryptomock "github.com/zitadel/nextgen/internal/crypto/mock"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
)

// decisionFixture is a password gate that records its decisions through a
// pool whose inserts are captured.
type decisionFixture struct {
	gate   *service.PasswordPolicy
	stmts  *servicemocks.MockAllStatements
	events []*domain.Event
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

	recorder := service.NewPolicyDecisionRecorder(service.PolicyEventsConfig{Decisions: decisions}, pool)
	gate, err := service.NewPasswordPolicy(mustPolicyEngine(t), resolver, nil, pool, recorder)
	require.NoError(t, err)
	f.gate = gate
	return f
}

func minLength12() fixedPolicy {
	return fixedPolicy{config: map[string]any{"min_length": 12}}
}

func TestPolicyDecisions_DeniedIsRecorded(t *testing.T) {
	f := newDecisionFixture(t, service.PolicyDecisionsDeny, minLength12(), nil)

	_, err := f.gate.CheckPassword(t.Context(), service.SetPasswordInput{ProjectID: "proj_1", UserID: "user_1", Password: "short"})
	require.ErrorIs(t, err, domain.ErrUserPasswordPolicyViolation(nil))

	require.Len(t, f.events, 1)
	ev := f.events[0]
	assert.Equal(t, domain.EventTypePolicyEvaluateDenied, ev.EventType)
	assert.Equal(t, domain.EventCategoryAuth, ev.Category)
	assert.Equal(t, "proj_1", ev.ProjectID)
	require.NotNil(t, ev.EntityID)
	assert.Equal(t, "pol_1", *ev.EntityID)
	assert.Nil(t, ev.UserID, "only a self-service change is known to concern an existing user")
	assert.JSONEq(t, `{"operation":"auth.factor.password.set","revision_id":"polrev_1","violations":{"min_length":12}}`, string(ev.Payload))
}

func TestPolicyDecisions_DeniedSelfServiceNamesTheUser(t *testing.T) {
	f := newDecisionFixture(t, service.PolicyDecisionsDeny, minLength12(), nil)

	_, err := f.gate.CheckPassword(t.Context(), service.SetPasswordInput{ProjectID: "proj_1", UserID: "user_1", Password: "short", SelfService: true})
	require.ErrorIs(t, err, domain.ErrUserPasswordPolicyViolation(nil))

	require.Len(t, f.events, 1)
	require.NotNil(t, f.events[0].UserID)
	assert.Equal(t, "user_1", *f.events[0].UserID)
}

func TestPolicyDecisions_DeniedIsBestEffort(t *testing.T) {
	f := newDecisionFixture(t, service.PolicyDecisionsDeny, minLength12(), errors.New("storage down"))

	_, err := f.gate.CheckPassword(t.Context(), service.SetPasswordInput{ProjectID: "proj_1", Password: "short"})
	require.ErrorIs(t, err, domain.ErrUserPasswordPolicyViolation(nil), "the caller gets the denial when its event cannot be written")
}

func TestPolicyDecisions_NotRecorded(t *testing.T) {
	overCap := make([]byte, domain.MaxPasswordLength+1)
	for i := range overCap {
		overCap[i] = 'a'
	}
	for name, tc := range map[string]struct {
		decisions service.PolicyDecisions
		resolver  service.PolicyResolver
		password  string
	}{
		"none records no denial":                      {service.PolicyDecisionsNone, minLength12(), "short"},
		"the server's cap without an instance":        {service.PolicyDecisionsAll, service.NoPolicyResolver{}, string(overCap)},
		"the server's cap under a policy that allows": {service.PolicyDecisionsDeny, minLength12(), string(overCap)},
		"an unvalidated selection":                    {"", minLength12(), "short"},
		"deny records no allowed decision":            {service.PolicyDecisionsDeny, minLength12(), "long enough password"},
		"an allowed decision is not written by check": {service.PolicyDecisionsAll, minLength12(), "long enough password"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newDecisionFixture(t, tc.decisions, tc.resolver, nil)
			_, _ = f.gate.CheckPassword(t.Context(), service.SetPasswordInput{ProjectID: "proj_1", Password: tc.password})
			assert.Empty(t, f.events)
		})
	}
}

func TestPolicyDecisions_AllowedIsRecordedWithThePasswordSet(t *testing.T) {
	for name, tc := range map[string]struct {
		decisions service.PolicyDecisions
		want      []domain.EventType
	}{
		"all":  {service.PolicyDecisionsAll, []domain.EventType{domain.EventTypePolicyEvaluateAllowed, domain.EventTypeAuthFactorPasswordSet}},
		"deny": {service.PolicyDecisionsDeny, []domain.EventType{domain.EventTypeAuthFactorPasswordSet}},
	} {
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			f := newDecisionFixture(t, tc.decisions, minLength12(), nil)
			hasher := cryptomock.NewMockPasswordHasher(ctrl)
			hasher.EXPECT().Hash(gomock.Any(), gomock.Any()).Return("hash", nil)

			action := service.NewSetUserPasswordAction(
				service.SetPasswordInput{ProjectID: "proj_1", UserID: "user_1", Password: "long enough password"},
				service.FixedProjectHasherResolver{Hasher: hasher}, f.gate)
			require.NoError(t, action.Prepare(t.Context()))
			require.Empty(t, f.events, "nothing is written before the transaction")

			f.stmts.EXPECT().SetUserPassword(gomock.Any(), gomock.Any()).Return(nil)
			require.NoError(t, action.Apply(t.Context(), f.stmts))

			got := make([]domain.EventType, len(f.events))
			for i, ev := range f.events {
				got[i] = ev.EventType
			}
			assert.Equal(t, tc.want, got)
			if tc.decisions != service.PolicyDecisionsAll {
				return
			}
			allowed := f.events[0]
			require.NotNil(t, allowed.UserID)
			assert.Equal(t, "user_1", *allowed.UserID)
			var payload domain.PolicyDecisionPayload
			require.NoError(t, json.Unmarshal(allowed.Payload, &payload))
			assert.Equal(t, domain.PolicyDecisionPayload{Operation: service.OperationPasswordSet, RevisionID: "polrev_1"}, payload)
		})
	}
}

func TestPolicyDecisions_UserCreate(t *testing.T) {
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockStatementPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	var events []*domain.Event
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
		events = append(events, ev)
		return nil
	}).AnyTimes()
	recorder := service.NewPolicyDecisionRecorder(service.PolicyEventsConfig{Decisions: service.PolicyDecisionsAll}, pool)
	gate, err := service.NewUserCreatePolicy(twoChallenges(t), userCreatePolicy{config: map[string]any{"challenge": "turnstile"}}, recorder)
	require.NoError(t, err)

	allowed, err := gate.CheckSolved(t.Context(), "proj_1", "turnstile")
	require.NoError(t, err)
	assert.NotNil(t, allowed, "the caller records the allowed decision in its transaction")
	assert.Empty(t, events)

	_, err = gate.CheckSolved(t.Context(), "proj_1", domain.SignupGateProvider)
	require.ErrorIs(t, err, domain.ErrFlowProofInvalid())
	require.Len(t, events, 1)
	assert.Equal(t, domain.EventTypePolicyEvaluateDenied, events[0].EventType)
	assert.JSONEq(t, `{"operation":"user.create","revision_id":"polrev_1","violations":{"challenge":"turnstile"}}`, string(events[0].Payload))
}

func TestPolicyEventsConfig_Validate(t *testing.T) {
	for _, decisions := range []service.PolicyDecisions{service.PolicyDecisionsNone, service.PolicyDecisionsDeny, service.PolicyDecisionsAll} {
		require.NoError(t, service.PolicyEventsConfig{Decisions: decisions}.Validate())
	}
	for _, decisions := range []service.PolicyDecisions{"", "denied", "ALL"} {
		require.Error(t, service.PolicyEventsConfig{Decisions: decisions}.Validate())
	}
}
