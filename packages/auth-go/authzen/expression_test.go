package authzen_test

import (
	"testing"

	"go.zitadel.com/auth/authzen"
)

func TestFills(t *testing.T) {
	t.Parallel()
	token := map[string]any{"sub": "u"}
	params := map[string]any{"arguments": map[string]any{"id": "7", "n": 2.0, "list": []any{1.0}}}
	for expression, want := range map[string]any{
		"token.sub":           "u",
		"params.arguments.id": "7",
		"params.arguments.n":  2.0,
		"'x'":                 "x",
		`"y"`:                 "y",
		"12":                  12.0,
		"true":                true,
	} {
		got, present, err := authzen.ZitadelCELSubset{}.Evaluate(expression, token, params)
		if err != nil || !present || got != want {
			t.Error(expression, got, present, err)
		}
	}
}

func TestLeavesAMissingOptionalKeyOut(t *testing.T) {
	t.Parallel()
	token := map[string]any{"sub": "u"}
	params := map[string]any{"arguments": map[string]any{"id": "7", "list": []any{1.0}}}
	if _, present, err := (authzen.ZitadelCELSubset{}).Evaluate("token.?client_id", token, params); present || err != nil {
		t.Error("optional", present, err)
	}
}

func TestRefuses(t *testing.T) {
	t.Parallel()
	token := map[string]any{"sub": "u"}
	params := map[string]any{"arguments": map[string]any{"id": "7", "list": []any{1.0}}}
	for _, expression := range []string{"token.missing", "token.constructor", "other.x", "token.sub + 'x'", "params.arguments.list[0]"} {
		if _, _, err := (authzen.ZitadelCELSubset{}).Evaluate(expression, token, params); err == nil {
			t.Error(expression)
		}
	}
}

func TestExpression(t *testing.T) {
	t.Parallel()
	token := map[string]any{"sub": "ada", "aud": []any{"x"}}
	params := map[string]any{"name": "refund", "arguments": map[string]any{"invoiceId": "7", "amount": 2.0}}
	for expression, c := range map[string]struct {
		value  any
		absent bool
	}{
		"token.sub":                   {value: "ada"},
		"params.arguments.invoiceId":  {value: "7"},
		"params.arguments.amount":     {value: 2.0},
		"params.name":                 {value: "refund"},
		"'text'":                      {value: "text"},
		"12":                          {value: 12.0},
		"true":                        {value: true},
		"token.?client_id":            {absent: true},
	} {
		got, present, err := authzen.ZitadelCELSubset{}.Evaluate(expression, token, params)
		if err != nil || present == c.absent || (!c.absent && got != c.value) {
			t.Error(expression, got, present, err)
		}
	}
}

func TestRefusesFileExpressions(t *testing.T) {
	t.Parallel()
	token := map[string]any{"sub": "ada", "aud": []any{"x"}}
	params := map[string]any{"name": "refund", "arguments": map[string]any{"invoiceId": "7", "amount": 2.0}}
	for _, expression := range []string{
		"token.client_id",
		"size(token.sub)",
		"token.sub + 'a'",
		"other.x",
		"token",
		"params.arguments.invoiceId.more",
		"params.arguments.id.more",
		"NaN",
		"",
	} {
		if _, _, err := (authzen.ZitadelCELSubset{}).Evaluate(expression, token, params); err == nil {
			t.Error(expression)
		}
	}
}
