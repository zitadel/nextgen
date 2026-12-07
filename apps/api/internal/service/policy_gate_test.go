package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
)

// gateFixture evaluates the password template through the shared gate, with
// a recorder whose event inserts are captured.
type gateFixture struct {
	t        *testing.T
	recorder *service.PolicyDecisionRecorder
	resolver service.PolicyResolver
	stmts    *servicemocks.MockAllStatements
	events   []*domain.Event
}

func newGateFixture(t *testing.T, decisions service.PolicyDecisions, resolver service.PolicyResolver, insertErr error) *gateFixture {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockStatementPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()

	f := &gateFixture{t: t, resolver: resolver, stmts: stmts}
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
		if insertErr != nil {
			return insertErr
		}
		f.events = append(f.events, ev)
		return nil
	}).AnyTimes()
	f.recorder = service.NewPolicyDecisionRecorder(service.PolicyEventsConfig{Decisions: decisions}, pool)
	return f
}

// evaluate decides on a candidate of the given length.
func (f *gateFixture) evaluate(length int, in service.GateEvaluation) policy.Decision {
	f.t.Helper()
	in.Name = service.PolicyPassword
	in.Operation = service.OperationPasswordSet
	in.ProjectID = "proj_1"
	in.Context = map[string]any{
		"candidate":       map[string]any{"length": length},
		"self_service":    false,
		"history_matches": []bool{},
	}
	decision, err := service.EvaluateThroughGate(f.t.Context(), mustPolicyEngine(f.t), f.resolver, f.recorder, in)
	require.NoError(f.t, err)
	return decision
}

func (f *gateFixture) eventTypes() []domain.EventType {
	types := make([]domain.EventType, len(f.events))
	for i, ev := range f.events {
		types[i] = ev.EventType
	}
	return types
}

func minLength12() fixedPolicy {
	return fixedPolicy{config: map[string]any{"min_length": 12}}
}

func TestPolicyGate_RecordsADenial(t *testing.T) {
	f := newGateFixture(t, service.PolicyDecisionsDeny, minLength12(), nil)

	decision := f.evaluate(5, service.GateEvaluation{})
	require.False(t, decision.Allow)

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

func TestPolicyGate_RecordsAnAllowedDecision(t *testing.T) {
	f := newGateFixture(t, service.PolicyDecisionsAll, minLength12(), nil)

	decision := f.evaluate(20, service.GateEvaluation{UserID: "user_1", Confirmed: true})
	require.True(t, decision.Allow)

	require.Len(t, f.events, 1)
	ev := f.events[0]
	assert.Equal(t, domain.EventTypePolicyEvaluateAllowed, ev.EventType)
	assert.Equal(t, domain.EventCategoryPolicy, ev.Category)
	require.NotNil(t, ev.UserID, "a user the caller's session vouches for is named without a lookup")
	assert.Equal(t, "user_1", *ev.UserID)
	assert.JSONEq(t, `{"operation":"auth.factor.password.set","revision_id":"polrev_1"}`, string(ev.Payload))
}

// Recording is best-effort: the decision stands when its event cannot be
// written.
func TestPolicyGate_DecidesWhenTheEventCannotBeWritten(t *testing.T) {
	f := newGateFixture(t, service.PolicyDecisionsAll, minLength12(), errors.New("storage down"))

	assert.False(t, f.evaluate(5, service.GateEvaluation{}).Allow)
	assert.True(t, f.evaluate(20, service.GateEvaluation{}).Allow)
}

func TestPolicyGate_WhatIsRecorded(t *testing.T) {
	denied := []domain.EventType{domain.EventTypePolicyEvaluateDenied}
	allowed := []domain.EventType{domain.EventTypePolicyEvaluateAllowed}
	for name, tc := range map[string]struct {
		decisions service.PolicyDecisions
		resolver  service.PolicyResolver
		recording service.GateRecording
		length    int
		want      []domain.EventType
	}{
		"none records no denial":             {service.PolicyDecisionsNone, minLength12(), service.RecordDecision, 5, nil},
		"a selection that was not validated": {"", minLength12(), service.RecordDecision, 5, nil},
		"deny records a denial":              {service.PolicyDecisionsDeny, minLength12(), service.RecordDecision, 5, denied},
		"deny records no allowed decision":   {service.PolicyDecisionsDeny, minLength12(), service.RecordDecision, 20, nil},
		"all records a denial":               {service.PolicyDecisionsAll, minLength12(), service.RecordDecision, 5, denied},
		"all records an allowed decision":    {service.PolicyDecisionsAll, minLength12(), service.RecordDecision, 20, allowed},
		"no instance, no decision":           {service.PolicyDecisionsAll, service.NoPolicyResolver{}, service.RecordDecision, 5, nil},
		"denial only: a denial":              {service.PolicyDecisionsAll, minLength12(), service.RecordDenial, 5, denied},
		"denial only: no allowed decision":   {service.PolicyDecisionsAll, minLength12(), service.RecordDenial, 20, nil},
		"nothing: no denial":                 {service.PolicyDecisionsAll, minLength12(), service.RecordNothing, 5, nil},
		"nothing: no allowed decision":       {service.PolicyDecisionsAll, minLength12(), service.RecordNothing, 20, nil},
	} {
		t.Run(name, func(t *testing.T) {
			f := newGateFixture(t, tc.decisions, tc.resolver, nil)
			f.evaluate(tc.length, service.GateEvaluation{Recording: tc.recording})
			assert.ElementsMatch(t, tc.want, f.eventTypes())
		})
	}
}

// A user id the request supplied is recorded only when it names a user: an
// API caller can name anyone.
func TestPolicyGate_NamesOnlyAnExistingUser(t *testing.T) {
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
			f := newGateFixture(t, service.PolicyDecisionsDeny, minLength12(), nil)
			f.stmts.EXPECT().UserExists(gomock.Any(), "proj_1", "user_1").Return(tc.exists, tc.readErr)

			f.evaluate(5, service.GateEvaluation{UserID: "user_1"})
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
