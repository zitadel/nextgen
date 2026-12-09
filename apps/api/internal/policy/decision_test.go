package policy_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/muhlemmer/gu"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
)

func refundAction() domain.DecisionAction {
	return domain.DecisionAction{
		Name:  "refund.create",
		Scope: "refunds.write",
		Context: map[string]string{
			"amount":   "number",
			"currency": "string",
			"order_id": "string",
		},
		Rules: []domain.DecisionRule{
			{Name: "small", When: "context.amount <= 500", Decide: "allow"},
			{Name: "medium", When: "context.amount <= 5000", Decide: "ask", Approvals: gu.Ptr(1)},
			{Name: "large", Decide: "deny"},
		},
	}
}

func TestDecisionRules_Refund(t *testing.T) {
	rules, err := policy.CompileDecisionAction("https://shop.example/mcp", refundAction())
	require.NoError(t, err)
	caller := policy.DecisionCaller{UserID: "user_1", ClientID: "client_agent", Delegated: true, Scopes: []string{"refunds.write"}}
	for _, tt := range []struct {
		amount    any
		rule      string
		decide    string
		approvals int
	}{
		{amount: 500, rule: "small", decide: "allow"},
		{amount: 500.5, rule: "medium", decide: "ask", approvals: 1},
		{amount: json.Number("600"), rule: "medium", decide: "ask", approvals: 1},
		{amount: 6000.0, rule: "large", decide: "deny"},
	} {
		checked, err := rules.CheckContext(map[string]any{"amount": tt.amount, "currency": "USD", "order_id": "ord_42"})
		require.NoError(t, err)
		got, err := rules.Decide(t.Context(), caller, checked)
		require.NoError(t, err)
		assert.Equal(t, policy.DecisionMatch{Rule: tt.rule, Decide: tt.decide, Approvals: tt.approvals}, got, "amount %v", tt.amount)
	}
}

func TestDecisionRules_NoMatchDenies(t *testing.T) {
	action := refundAction()
	action.Rules = action.Rules[:1]
	rules, err := policy.CompileDecisionAction("https://shop.example/mcp", action)
	require.NoError(t, err)
	got, err := rules.Decide(t.Context(), policy.DecisionCaller{}, map[string]any{"amount": 9000.0})
	require.NoError(t, err)
	assert.Equal(t, policy.DecisionMatch{Decide: "deny"}, got)
}

func TestDecisionRules_CallerAndAction(t *testing.T) {
	action := domain.DecisionAction{
		Name: "orders.read",
		Rules: []domain.DecisionRule{
			{Name: "self", When: `!caller.delegated && "orders.read" in caller.scopes && action.name == "orders.read"`, Decide: "allow"},
			{Name: "agent", When: `caller.client_id.startsWith("client_") && action.api == "https://shop.example/mcp"`, Decide: "ask"},
		},
	}
	rules, err := policy.CompileDecisionAction("https://shop.example/mcp", action)
	require.NoError(t, err)
	got, err := rules.Decide(t.Context(), policy.DecisionCaller{Scopes: []string{"orders.read"}}, nil)
	require.NoError(t, err)
	assert.Equal(t, "self", got.Rule)
	got, err = rules.Decide(t.Context(), policy.DecisionCaller{ClientID: "client_x", Delegated: true}, nil)
	require.NoError(t, err)
	assert.Equal(t, policy.DecisionMatch{Rule: "agent", Decide: "ask", Approvals: 1}, got)
}

func TestDecisionRules_Context(t *testing.T) {
	rules, err := policy.CompileDecisionAction("https://shop.example/mcp", refundAction())
	require.NoError(t, err)
	for name, callContext := range map[string]map[string]any{
		"undeclared key":  {"amount": 1.0, "note": "x"},
		"wrong type":      {"amount": "1"},
		"string not bool": {"currency": true},
		"long string":     {"currency": string(make([]byte, policy.MaxDecisionStringLength+1))},
	} {
		_, err := rules.CheckContext(callContext)
		assert.ErrorIs(t, err, policy.ErrDecisionContext, name)
	}
	// A rule that reads a key the call left out fails closed.
	_, err = rules.Decide(t.Context(), policy.DecisionCaller{}, map[string]any{"currency": "USD"})
	assert.ErrorIs(t, err, policy.ErrDecisionContext)
}

func TestCompileDecisionActions_Refuses(t *testing.T) {
	cases := map[string]func(a *domain.DecisionAction){
		"bad name":            func(a *domain.DecisionAction) { a.Name = "Refund" },
		"bad context type":    func(a *domain.DecisionAction) { a.Context["amount"] = "int" },
		"bad context key":     func(a *domain.DecisionAction) { a.Context["Amount"] = "number" },
		"no rules":            func(a *domain.DecisionAction) { a.Rules = nil },
		"bad decide":          func(a *domain.DecisionAction) { a.Rules[0].Decide = "maybe" },
		"approvals on allow":  func(a *domain.DecisionAction) { a.Rules[0].Approvals = gu.Ptr(1) },
		"zero approvals":      func(a *domain.DecisionAction) { a.Rules[1].Approvals = gu.Ptr(0) },
		"too many approvals":  func(a *domain.DecisionAction) { a.Rules[1].Approvals = gu.Ptr(policy.MaxDecisionApprovals + 1) },
		"duplicate rule":      func(a *domain.DecisionAction) { a.Rules[1].Name = "small" },
		"unreachable rule":    func(a *domain.DecisionAction) { a.Rules = append(a.Rules, domain.DecisionRule{Name: "after", Decide: "allow"}) },
		"undeclared variable": func(a *domain.DecisionAction) { a.Rules[0].When = "context.total <= 500" },
		"not bool":            func(a *domain.DecisionAction) { a.Rules[0].When = "context.amount" },
		"syntax":              func(a *domain.DecisionAction) { a.Rules[0].When = "context.amount <=" },
		"too long": func(a *domain.DecisionAction) {
			a.Rules[0].When = "context.amount <= 500" + string(make([]byte, 300))
		},
	}
	for name, mutate := range cases {
		action := refundAction()
		mutate(&action)
		err := policy.CompileDecisionActions("https://shop.example/mcp", []domain.DecisionAction{action})
		assert.ErrorIs(t, err, policy.ErrInvalidDecisionAction, name)
	}
	err := policy.CompileDecisionActions("https://shop.example/mcp", []domain.DecisionAction{refundAction(), refundAction()})
	assert.True(t, errors.Is(err, policy.ErrInvalidDecisionAction), "duplicate action")
	require.NoError(t, policy.CompileDecisionActions("https://shop.example/mcp", []domain.DecisionAction{refundAction()}))
}

func TestDecisionRules_RuntimeCostIsBounded(t *testing.T) {
	action := domain.DecisionAction{
		Name:    "x",
		Context: map[string]string{"s": "string"},
		Rules:   []domain.DecisionRule{{Name: "r", When: `context.s.contains("zz")`, Decide: "allow"}},
	}
	rules, err := policy.CompileDecisionAction("https://a.example", action)
	require.NoError(t, err)
	_, err = rules.Decide(context.Background(), policy.DecisionCaller{}, map[string]any{"s": "abc"})
	require.NoError(t, err)
}
