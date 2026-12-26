//go:build postgres_integration || sqlite_integration

package helpers

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
	"github.com/zitadel/nextgen/internal/service"
)

func (h *Harness) EnsureAuthAttemptService(t testing.TB) service.AuthAttemptService {
	t.Helper()
	h.authAttemptService.mutex.Lock()
	defer h.authAttemptService.mutex.Unlock()

	if h.authAttemptService.value == nil {
		h.authAttemptService.value = service.NewAuthAttemptService(
			h.EnsureServiceDB(t),
			service.SessionStatementsResolver{Pool: h.EnsureServiceDB(t)},
			service.StatementsUserRefResolver{Pool: h.EnsureServiceDB(t)},
			h.EnsureProjectHashers(t),
			h.ensureHasher(t),
			h.newAuthenticationPolicy(t),
		)
	}
	return h.authAttemptService.value
}

// newAuthenticationPolicy says whether a session may answer an application's
// request without a page.
func (h *Harness) newAuthenticationPolicy(t testing.TB) *service.AuthenticationPolicy {
	t.Helper()
	engine, err := policy.New()
	require.NoError(t, err)
	gates := service.NewPolicyGates(engine, h.EnsurePolicyService(t), policyDecisions(h.EnsureServiceDB(t)))
	requirements, err := service.NewAuthenticationPolicy(gates, domain.OperationAuthAttemptHandOff)
	require.NoError(t, err)
	return requirements
}
