package authzen_test

import (
	"testing"

	"go.zitadel.com/auth/authzen"
)

func TestCELSubset(t *testing.T) {
	t.Parallel()
	token := map[string]any{"sub": "ada"}
	params := map[string]any{"arguments": map[string]any{"id": "7", "n": 2.0}}
	for expression, want := range map[string]any{
		"token.sub": "ada", "params.arguments.id": "7", "params.arguments.n": 2.0,
		"'x'": "x", `"y"`: "y", "12": 12.0, "true": true,
	} {
		got, present, err := authzen.ZitadelCELSubset{}.Evaluate(expression, token, params)
		if err != nil || !present || got != want {
			t.Error(expression, got, present, err)
		}
	}
	if _, present, err := (authzen.ZitadelCELSubset{}).Evaluate("token.?client_id", token, params); present || err != nil {
		t.Error("optional", present, err)
	}
	for _, bad := range []string{"token.client_id", "params.arguments.id.more", "size(token.sub)", "token.sub + 'a'", "other.x", "token", "NaN", ""} {
		if _, _, err := (authzen.ZitadelCELSubset{}).Evaluate(bad, token, params); err == nil {
			t.Error(bad)
		}
	}
}

func TestCELSubsetRefusesAMissingKeyOfThePrototype(t *testing.T) {
	t.Parallel()
	token := map[string]any{"sub": "ada"}
	params := map[string]any{"arguments": map[string]any{"list": []any{"a"}}}
	for _, bad := range []string{"token.constructor", "params.arguments.list[0]"} {
		if _, _, err := (authzen.ZitadelCELSubset{}).Evaluate(bad, token, params); err == nil {
			t.Error(bad)
		}
	}
}
