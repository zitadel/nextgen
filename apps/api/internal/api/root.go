package api

import (
	"context"

	"github.com/zitadel/nextgen/internal/domain"
)

// The root account (ADR 098 §2) is the last-resort platform admin, and only
// configuration manages it: no one else may delete it, change it or its
// credentials through the API. Otherwise it is a platform admin like any
// other. TestRootAccountIsManagedByConfiguration covers the checks.

// callerIsRoot reports whether the credential is the root account's own.
func (h *Handler) callerIsRoot(ctx context.Context) bool {
	scope, ok := GetScopeContext(ctx)
	return ok && scope.PrincipalType == domain.AuthzPrincipalTypeUser && h.root.Is(scope.ProjectID, scope.PrincipalID)
}

// refuseRootTarget refuses a write to userID of projectID when that is the
// root account and the caller is not it.
func (h *Handler) refuseRootTarget(ctx context.Context, projectID, userID string) error {
	if h.root.Is(projectID, userID) && !h.callerIsRoot(ctx) {
		return domain.ErrUserRootProtected()
	}
	return nil
}

// refuseRoot refuses a write that would end the root account, whoever asks:
// configuration names it, so only configuration removes it.
func (h *Handler) refuseRoot(projectID, userID string) error {
	if h.root.Is(projectID, userID) {
		return domain.ErrUserRootProtected()
	}
	return nil
}
