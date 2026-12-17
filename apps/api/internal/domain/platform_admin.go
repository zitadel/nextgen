package domain

import "time"

// PlatformAdmin is one platform admin (ADR 098 §3, ADR 099 §1): a user of
// the platform project holding admin on the platform. Root is the root
// account, whose row configuration manages (ADR 098 §2); FromConfig is any
// row configuration wrote (platform.root_user_id, platform.operators), which
// the API neither grants nor revokes.
type PlatformAdmin struct {
	UserID           string
	Root             bool
	FromConfig       bool
	RoleAssignmentID string
	CreatedAt        time.Time
}

// PrefixPlatform is the error code prefix of the platform's own
// operations, such as its admins.
const PrefixPlatform ResourcePrefix = "platform"

// ErrPlatformAdminInvalid refuses a request that names no platform user.
func ErrPlatformAdminInvalid() Error {
	return newError(PrefixPlatform.ErrorCodePrefix("admin_invalid"), "The request is invalid.", nil, nil)
}

// ErrPlatformAdminUserNotFound refuses a user who is no user of the
// platform project: only those can be platform admins.
func ErrPlatformAdminUserNotFound() Error {
	return newError(PrefixPlatform.ErrorCodePrefix("admin_user_not_found"), "No user of the platform project has this id: only a user of the platform project becomes a platform admin.", nil, nil)
}

// ErrPlatformAdminUserNotActive refuses a user who is not active.
func ErrPlatformAdminUserNotActive() Error {
	return newError(PrefixPlatform.ErrorCodePrefix("admin_user_not_active"), "The user is not active, so they cannot become a platform admin.", nil, nil)
}

// ErrPlatformAdminNotFound answers a user who is no platform admin.
func ErrPlatformAdminNotFound() Error {
	return newError(PrefixPlatform.ErrorCodePrefix("admin_not_found"), "The user is not a platform admin.", nil, nil)
}

// ErrPlatformAdminFromConfiguration refuses removing a platform admin that
// configuration names: the root account or a listed operator. Configuration
// would only grant it again.
func ErrPlatformAdminFromConfiguration() Error {
	return newError(PrefixPlatform.ErrorCodePrefix("admin_from_configuration"), "The deployment's configuration names this platform admin (platform.root_user_id or platform.operators): remove them there.", nil, nil)
}

// ErrRecentSignInRequired refuses an operation that only the person's own
// console session, signed in within [PersonalAccessTokenSignInWindow], may
// call (ADR 098 §3): a token, or an older sign-in, is not enough. The session
// stays valid, so this is no 401.
func ErrRecentSignInRequired() Error {
	return newError("auth.sign_in_required", "Sign in to the console again, then repeat the request: this operation needs your own session, signed in within the last 15 minutes.", nil, nil)
}

// ErrPlatformPermissionDenied refuses a caller who is no platform admin.
func ErrPlatformPermissionDenied() Error {
	return newError(PrefixPlatform.ErrorCodePrefix("permission_denied"), "Only a platform admin may do this.", nil, nil)
}
