//go:build postgres_integration || sqlite_integration

package helpers

import (
	"testing"

	"github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/service"
)

func (h *Harness) EnsureAuthAttemptService(t testing.TB) service.AuthAttemptService {
	t.Helper()
	h.authAttemptService.mutex.Lock()
	defer h.authAttemptService.mutex.Unlock()

	if h.authAttemptService.value == nil {
		platformID := h.platformProjectID(t)
		h.authAttemptService.value = service.NewAuthAttemptService(
			h.EnsureServiceDB(t),
			service.SessionStatementsResolver{Pool: h.EnsureServiceDB(t)},
			service.UserStatementsLookup{Pool: h.EnsureServiceDB(t)},
			h.EnsureProjectHashers(t),
			h.ensureHasher(t),
			api.ProjectRoleCheck(platformID),
			platformID,
		)
	}
	return h.authAttemptService.value
}
