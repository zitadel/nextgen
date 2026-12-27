// Package fail builds the errors that the library raises in many packages.
package fail

import "go.zitadel.com/auth/failure"

// ConfigInvalid says that the named setting or part is wrong or missing.
func ConfigInvalid(field string, opts ...failure.ZitadelErrorOption) *failure.ZitadelAuthError {
	return failure.New(failure.CodeConfigInvalid, append(opts, failure.Field(field))...)
}

// StoreUnavailable is the error of an own store or cache that cannot answer.
func StoreUnavailable(cause error) *failure.ZitadelAuthError {
	return failure.New(failure.CodeStoreUnavailable, failure.Cause(cause))
}
