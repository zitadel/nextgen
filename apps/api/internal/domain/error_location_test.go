package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/errreport"
)

func raiseSentinel() domain.Error { return domain.ErrProjectNotFound() }

func raiseWithParent() domain.Error { return domain.ErrProjectNotFound().WithParent(assert.AnError) }

// An error is located in the function that raised it, not in that function's
// caller.
func TestErrorIsLocatedWhereItIsRaised(t *testing.T) {
	errreport.EnableLocation(true)
	t.Cleanup(func() { errreport.EnableLocation(false) })

	for want, err := range map[string]domain.Error{
		"raiseSentinel":   raiseSentinel(),
		"raiseWithParent": raiseWithParent(),
	} {
		require.NotNil(t, err.ReportLocation())
		assert.Contains(t, err.ReportLocation().FunctionName, want)
	}
}
