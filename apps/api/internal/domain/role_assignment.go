package domain

// PrefixRoleAssignment is the public error-code prefix for the role
// assignments HTTP API (role_assignment.not_found). Assignment IDs stay
// PrefixAuthzAssignment (asgn_<opaque>).
const PrefixRoleAssignment ResourcePrefix = "role_assignment"

func ErrRoleAssignmentInvalid() Error {
	return newError(PrefixRoleAssignment.ErrorCodePrefix("invalid"), "the role assignment request is invalid", nil, nil)
}

func ErrRoleAssignmentNotFound() Error {
	return newError(PrefixRoleAssignment.ErrorCodePrefix("not_found"), "role assignment not found", nil, nil)
}

func ErrRoleAssignmentAlreadyExists() Error {
	return newError(PrefixRoleAssignment.ErrorCodePrefix("already_exists"), "an unrevoked role assignment with this principal and role already exists on the project", nil, nil)
}

func ErrRoleAssignmentPrincipalNotFound() Error {
	return newError(PrefixRoleAssignment.ErrorCodePrefix("principal_not_found"), "the principal could not be resolved", nil, nil)
}

func ErrRoleAssignmentPermissionDenied() Error {
	return newError(PrefixRoleAssignment.ErrorCodePrefix("permission_denied"), "insufficient permissions to manage role assignments", nil, nil)
}

// ErrRoleAssignmentProjectUnclaimed refuses a role assignment to a principal from
// another project while the assigning project has no owning team (ADR 054 §4 amendment).
func ErrRoleAssignmentProjectUnclaimed() Error {
	return newError(PrefixRoleAssignment.ErrorCodePrefix("project_unclaimed"), "claim the project before assigning roles on it", nil, nil)
}
