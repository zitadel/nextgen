//go:build postgres_integration || sqlite_integration

package helpers

import (
	"testing"

	"github.com/zitadel/nextgen/internal/service"
)

func (h *Harness) EnsureRoleAssignmentService(t testing.TB) *service.RoleAssignmentService {
	t.Helper()
	h.roleAssignmentService.mutex.Lock()
	defer h.roleAssignmentService.mutex.Unlock()

	if h.roleAssignmentService.value == nil {
		db := h.EnsureServiceDB(t)
		h.roleAssignmentService.value = service.NewRoleAssignmentService(
			db,
			service.StatementsUserRefResolver{Pool: db},
			h.platformProjectID(t),
		)
	}
	return h.roleAssignmentService.value
}
