package api

import (
	"context"
	"errors"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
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

// refuseRootSession refuses ending a session of the root account to anyone
// but the root account: a platform admin who could end them could lock the
// break-glass account out, again and again (ADR 098 §2).
func (h *Handler) refuseRootSession(ctx context.Context, projectID, sessionID string) error {
	if h.root.UserID == "" || projectID != h.root.ProjectID || h.callerIsRoot(ctx) {
		return nil
	}
	session, err := h.sessionService.Get(ctx, service.GetSessionInput{ProjectID: projectID, SessionID: sessionID})
	if err != nil {
		if errors.Is(err, domain.ErrSessionNotFound()) {
			return nil
		}
		return err
	}
	if session.UserID != nil {
		return h.refuseRoot(projectID, *session.UserID)
	}
	return nil
}
