//go:build postgres_integration || sqlite_integration

package helpers

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
	"github.com/zitadel/nextgen/internal/service"
)

func (h *Harness) EnsureFlowService(t testing.TB) service.FlowService {
	t.Helper()
	h.flowService.mutex.Lock()
	defer h.flowService.mutex.Unlock()

	if h.flowService.value == nil {
		// The engine and the service share one sign-up guard, as in the server.
		protection := service.NewSignupProtection(h.EnsureServiceDB(t), h.EnsureKeyService(t), h.EnsureUserCreatePolicy(t))
		engine := service.NewFlowEngine(service.FlowEngineDeps{
			DB:             h.EnsureServiceDB(t),
			Schemas:        h.EnsureSchemaResolver(t),
			SchemaStore:    h.EnsureSchemaStore(t),
			AuthAttempts:   h.EnsureAuthAttemptService(t),
			AuthRequests:   service.NewAuthRequestService(h.EnsureServiceDB(t), h.EnsureKeyService(t)),
			Clients:        h.EnsureClientDirectory(t),
			Users:          h.EnsureUserService(t),
			IDPConnections: h.EnsureIDPConnectionService(t),
			Keys:           h.EnsureKeyService(t),
			Variables:      h.EnsureVariableService(t),
			Hashers:        h.EnsureProjectHashers(t),
			Passwords:      h.EnsurePasswordPolicy(t),
			Protection:     protection,
			SignUps:        h.EnsureUserCreatePolicy(t),
			HTTPClient:     h.EnsureHttpClient(t),
			Root:           h.RootAccount(t),
		})
		h.flowService.value = service.NewFlowService(
			h.EnsureServiceDB(t),
			engine,
			BuiltinSchemaBases(),
			protection,
			h.EnsureClientDirectory(t),
			h.newAuthenticationPolicy(t))
	}
	return h.flowService.value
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
