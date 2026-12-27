package authzen

import (
	"regexp"
	"strconv"
	"strings"

	"go.zitadel.com/auth/internal/fail"
)

// ZitadelExpressionEvaluator fills the $ expressions of a COAZ mapping. The
// expression comes without its $.
type ZitadelExpressionEvaluator interface {
	// Evaluate returns present=false when an optional selection finds no key.
	Evaluate(expression string, token, params map[string]any) (value any, present bool, err error)
}

// ZitadelCELSubset is the default evaluator: selection on token and params,
// optional selection with .?, and literals.
type ZitadelCELSubset struct{}

var (
	selection = regexp.MustCompile(`^(token|params)(\.\??[A-Za-z_][A-Za-z0-9_]*)+$`)
	step      = regexp.MustCompile(`\.(\??)([A-Za-z_][A-Za-z0-9_]*)`)
	quoted    = regexp.MustCompile(`^('[^'\\]*'|"[^"\\]*")$`)
)

func literal(expression string) (any, bool) {
	switch expression {
	case "true":
		return true, true
	case "false":
		return false, true
	case "null":
		return nil, true
	}
	if quoted.MatchString(expression) {
		return expression[1 : len(expression)-1], true
	}
	if n, err := strconv.ParseFloat(expression, 64); err == nil && !strings.ContainsAny(expression, "xXnNiI_") {
		return n, true
	}
	return nil, false
}

// Check refuses an expression outside the subset.
func (ZitadelCELSubset) Check(expression string) error {
	if _, ok := literal(expression); ok || selection.MatchString(expression) {
		return nil
	}
	return fail.ConfigInvalid("coaz expression")
}

// Evaluate implements ZitadelExpressionEvaluator.
func (s ZitadelCELSubset) Evaluate(expression string, token, params map[string]any) (any, bool, error) {
	if err := s.Check(expression); err != nil {
		return nil, false, err
	}
	if value, ok := literal(expression); ok {
		return value, true, nil
	}
	root, _, _ := strings.Cut(expression, ".")
	var value any = token
	if root == "params" {
		value = params
	}
	for _, m := range step.FindAllStringSubmatch(expression, -1) {
		object, ok := value.(map[string]any)
		next, found := object[m[2]]
		if !ok || !found {
			if m[1] == "?" {
				return nil, false, nil
			}
			return nil, false, fail.ConfigInvalid("coaz expression")
		}
		value = next
	}
	return value, true, nil
}
