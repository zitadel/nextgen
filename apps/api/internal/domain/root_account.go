package domain

// RootAccount is the deployment's root account (ADR 098 §2): a user of the
// platform project that the bootstrap import created, named by
// configuration (platform.root_user_id). It is not a catalog relation:
// nothing stores it, and a handler asks whether a principal is it by
// comparing ids. The zero value is a deployment without one.
type RootAccount struct {
	// ProjectID is the platform project.
	ProjectID string
	// UserID is the root account's id, empty when none is configured.
	UserID string
}

// Is reports whether userID of projectID is the root account.
func (r RootAccount) Is(projectID, userID string) bool {
	return r.UserID != "" && r.ProjectID == projectID && r.UserID == userID
}

// ErrUserRootProtected refuses a change to the root account by anyone but
// itself, and anything that would hand it a credential, a grant or a
// membership (ADR 098 §2). Nothing in the API may change it: configuration
// resets it.
func ErrUserRootProtected() Error {
	return newError(PrefixUser.ErrorCodePrefix("root_protected"), "only the root account changes itself, and it holds no team, grant or token", nil, nil)
}
