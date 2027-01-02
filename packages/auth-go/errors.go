package auth

import "go.zitadel.com/auth/failure"

// ZitadelAuthError is the error of every part of the library.
type ZitadelAuthError = failure.ZitadelAuthError

// The errors to test for with errors.Is.
const (
	ErrAssuranceRequired = failure.CodeAssuranceRequired
	ErrCallbackInvalid   = failure.CodeCallbackInvalid
	ErrConfigInvalid     = failure.CodeConfigInvalid
	ErrCredentialFailed  = failure.CodeCredentialFailed
	ErrIssuerMismatch    = failure.CodeIssuerMismatch
	ErrIssuerNotAllowed  = failure.CodeIssuerNotAllowed
	ErrLoginRefused      = failure.CodeLoginRefused
	ErrLoginRequired     = failure.CodeLoginRequired
	ErrPermissionMissing = failure.CodePermissionMissing
	ErrProofInvalid      = failure.CodeProofInvalid
	ErrProofLimitReached = failure.CodeProofLimitReached
	ErrProofRepeated     = failure.CodeProofRepeated
	ErrRenewalRefused    = failure.CodeRenewalRefused
	ErrServerRefused     = failure.CodeServerRefused
	ErrServerUnavailable = failure.CodeServerUnavailable
	ErrSessionTooLarge   = failure.CodeSessionTooLarge
	ErrStoreUnavailable  = failure.CodeStoreUnavailable
	ErrTokenExpired      = failure.CodeTokenExpired
	ErrTokenInvalid      = failure.CodeTokenInvalid
	ErrTryAgain          = failure.CodeTryAgain
	ErrWebhookInvalid    = failure.CodeWebhookInvalid
)
