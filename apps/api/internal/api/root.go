package api

import (
	"github.com/zitadel/nextgen/internal/domain"
)

// The root account (ADR 098 §2) is the last-resort platform admin, and only
// configuration manages it: the API deletes it, changes it or sets its
// credentials for no one, the root account itself included. Otherwise it is
// a platform admin like any other. TestRootAccountIsManagedByConfiguration
// covers the checks.

// refuseRoot refuses a write to userID of projectID when that is the root
// account, whoever asks.
func (h *Handler) refuseRoot(projectID, userID string) error {
	if h.root.Is(projectID, userID) {
		return domain.ErrUserRootProtected()
	}
	return nil
}
