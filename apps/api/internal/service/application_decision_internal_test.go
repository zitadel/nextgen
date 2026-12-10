package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// A login config whose rule the server cannot decide is refused when it is
// applied, at the action that holds it.
func TestCompileDecisionRules(t *testing.T) {
	t.Parallel()

	refund := func(when string) domain.DecisionAction {
		return domain.DecisionAction{
			Name: "refund.create", Scope: "refunds:write",
			Context: map[string]string{"amount": "number"},
			Rules:   []domain.DecisionRule{{Name: "small", When: when, Decide: domain.DecideAllow}},
		}
	}
	doc := func(actions ...domain.DecisionAction) domain.ApplicationDocument {
		return domain.ApplicationDocument{APIs: []domain.ApplicationAPIDocument{
			{Identifier: "https://shop.example/mcp"},
			{Identifier: "https://shop.example/api", Actions: actions},
		}}
	}

	require.NoError(t, compileDecisionRules(doc(refund("context.amount <= 500"))))

	for name, d := range map[string]domain.ApplicationDocument{
		"a when that does not compile":  doc(refund("context.amount <=")),
		"a when over an undeclared key": doc(refund("context.currency == 'USD'")),
		"an action declared twice":      doc(refund(""), refund("")),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := compileDecisionRules(d)
			require.ErrorIs(t, err, domain.ErrApplicationInvalid(nil, nil))
			de, ok := err.(domain.Error)
			require.True(t, ok)
			assert.Contains(t, de.Details, "/apis/1/actions")
		})
	}
}
