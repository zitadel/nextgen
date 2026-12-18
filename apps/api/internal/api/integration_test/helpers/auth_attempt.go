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
	policies := h.EnsurePolicyService(t)
	h.authAttemptService.mutex.Lock()
	defer h.authAttemptService.mutex.Unlock()

	if h.authAttemptService.value == nil {
		engine, err := policy.New()
		require.NoError(t, err)
		requirements, err := service.NewAuthenticationPolicy(service.NewPolicyGates(engine, policies, policyDecisions(h.EnsureServiceDB(t))), domain.OperationAuthAttemptHandOff)
		require.NoError(t, err)
		h.authAttemptService.value = service.NewAuthAttemptService(
			h.EnsureServiceDB(t),
			service.SessionStatementsResolver{Pool: h.EnsureServiceDB(t)},
			service.UserStatementsLookup{Pool: h.EnsureServiceDB(t)},
			service.StatementsUserRefResolver{Pool: h.EnsureServiceDB(t)},
			h.EnsureProjectHashers(t),
			h.ensureHasher(t),
			requirements,
			h.EnsureInvitationService(t),
		)
	}
	return h.authAttemptService.value
}
