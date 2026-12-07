package domain

// ErrAuthUnauthorized is returned when a request lacks valid credentials
// (e.g. missing session cookie, unsatisfied security requirement, expired nonce).
func ErrAuthUnauthorized(err error) Error {
	return newError("auth.unauthorized", "The request lacks valid authentication credentials.", nil, err)
}

// ErrAuthCSRFInvalid is returned when a state-changing request authenticated
// by the Console session cookie fails the cross-site request forgery checks
// (ADR 053 §5): it came from another origin, or it lacks the session-bound
// X-Zitadel-CSRF token.
func ErrAuthCSRFInvalid() Error {
	return newError("auth.csrf_invalid", "The request failed cross-site request forgery validation.", nil, nil)
}

// ErrAuthScopeInsufficient is returned when a token issued for a person is
// valid but was not given a scope the operation names (RFC 6750 §3.1). What
// the person's own grants allow is a later question: the token is a ceiling
// on them, never a grant.
func ErrAuthScopeInsufficient() Error {
	return newError("auth.scope_insufficient", "The token was not issued with a scope this operation needs.", nil, nil)
}
