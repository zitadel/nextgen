package domain

// RootAccount is the deployment's root account (ADR 098 §2): the
// last-resort platform admin, a user of the platform project that the
// bootstrap import created, named by configuration (platform.root_user_id). It is not a catalog relation:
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

// ErrUserRootProtected refuses a change to the root account or its
// credentials, whoever asks (ADR 098 §2): configuration manages it, not the
// API or a sign-in flow.
func ErrUserRootProtected() Error {
	return newError(PrefixUser.ErrorCodePrefix("root_protected"), "the root account is managed by configuration only", nil, nil)
}
