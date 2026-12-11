package api

import (
	"context"

	"github.com/zitadel/nextgen/internal/domain"
)

// The root account's chokepoints in the API (ADR 098 §2). Nothing in the API
// may change the root account except the root account itself, which sets
// its own password and enrols its own passkeys; and nothing may hand it a
// credential, a grant or a membership. Each write that can do either asks
// one of the two checks below, and TestRootAccountChokepoints covers them.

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

// refuseRoot refuses a write that would hand userID of projectID something
// the root account never holds, or end it, whoever asks: deletion, a
// personal access token, a team membership, a grant.
func (h *Handler) refuseRoot(projectID, userID string) error {
	if h.root.Is(projectID, userID) {
		return domain.ErrUserRootProtected()
	}
	return nil
}
