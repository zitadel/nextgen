//go:build postgres_integration || spanner_integration || sqlite_integration

package helpers

import (
	"testing"

	"github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/service"
)

func (h *Harness) EnsureTokenService(t testing.TB) service.TokenService {
	t.Helper()
	h.tokenService.mutex.Lock()
	defer h.tokenService.mutex.Unlock()

	if h.tokenService.value == nil {
		h.tokenService.value = service.NewTokenService(
			h.EnsureKeyService(t),
			h.EnsureServiceDB(t),
		)
	}
	return h.tokenService.value
}

// PersonalAccessTokenService serves the platform project's people's personal
// access tokens (ADR 095), as the server wires it. It holds no state, so a
// new one is as good as a cached one.
func (h *Harness) PersonalAccessTokenService(t testing.TB) service.PersonalAccessTokenService {
	t.Helper()
	return service.NewPersonalAccessTokenService(
		h.EnsureServiceDB(t),
		h.EnsurePlatformProject(t).ID,
		api.PersonScopes,
	)
}
