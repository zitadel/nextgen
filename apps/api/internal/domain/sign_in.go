package domain

// Error namespaces of the backend sign-in: the one-call sign-in and sign-up an
// application's own server makes for the person in front of its login.
const (
	PrefixSignIn ResourcePrefix = "sign_in"
	PrefixSignUp ResourcePrefix = "sign_up"
)

// SignInActionType is one kind of step the sign-in calls can ask the login page
// for.
type SignInActionType string

const (
	SignInActionPassword SignInActionType = "password"
	SignInActionPasskey  SignInActionType = "passkey"
	// SignInActionPasskeyRegister sets up a new passkey.
	SignInActionPasskeyRegister SignInActionType = "passkey_register"
	// SignInActionRedirect sends the person to an identity provider.
	SignInActionRedirect SignInActionType = "redirect"
	// SignInActionCollect asks for what the provider did not say about a new
	// account.
	SignInActionCollect SignInActionType = "collect"
	// SignInActionConsent asks whether the application that sent the person here
	// may do what it asks for.
	SignInActionConsent SignInActionType = "consent"
	// SignInActionSkip finishes the sign-in without the other actions, which are
	// an offer then.
	SignInActionSkip SignInActionType = "skip"
)

// SignInReason is why a sign-in asks a person it knows for more.
type SignInReason string

const (
	// SignInReasonSecondFactor is a rule of the project that one proof does not
	// meet.
	SignInReasonSecondFactor SignInReason = "second_factor"
	// SignInReasonAccountExists is a provider account that carries the data of
	// an account somebody has. Its owner proves that it is theirs.
	SignInReasonAccountExists SignInReason = "account_exists"
	// SignInReasonProofAgain is a session whose person has to show that it is
	// still them.
	SignInReasonProofAgain SignInReason = "proof_again"
)

// ErrSignInRefused is the one answer to an identifier nobody has, a wrong
// password and a rejected passkey, so a login cannot be used to find out who
// has an account.
func ErrSignInRefused(parent error) Error {
	return newError(PrefixSignIn.ErrorCodePrefix("refused"), "The sign-in details are wrong.", nil, parent)
}

// ErrSignInMethodNotAllowed refuses a method the project's user schema does
// not enable, whatever the application's login page shows.
func ErrSignInMethodNotAllowed() Error {
	return newError(PrefixSignIn.ErrorCodePrefix("method_not_allowed"), "The project does not allow this sign-in method.", nil, nil)
}

// ErrSignInActionNotSupported reports that the login page said which actions it
// has screens for, and none of the ones that would take this sign-in further is
// among them. Signing the person in with less is never the answer.
func ErrSignInActionNotSupported(needed []SignInActionType) Error {
	return newError(PrefixSignIn.ErrorCodePrefix("action_not_supported"), "The sign-in needs a step this login page cannot show.", SignInActionDetails{Actions: needed}, nil)
}

// SignInActionDetails names the steps a login page would need.
type SignInActionDetails struct {
	Actions []SignInActionType `json:"actions"`
}

// ErrSignInRequestInvalid is returned when a sign-in is started for an
// authorization request the server will not answer from this browser: the
// request is unknown, expired or already answered, or the browser does not
// hold the cookie that binds it to the request (ADR 081 §8).
func ErrSignInRequestInvalid() Error {
	return newError(PrefixSignIn.ErrorCodePrefix("auth_request_invalid"), "This sign-in request expired or was opened in another browser.", nil, nil)
}

// ErrSignInConsentScopesInvalid refuses a consent whose scopes the request did
// not ask for, or that grants no API scope of a request that asked for some:
// granting nothing is a deny.
func ErrSignInConsentScopesInvalid() Error {
	return newError(PrefixSignIn.ErrorCodePrefix("consent_scopes_invalid"), "The granted scopes must be some of the requested ones, with at least one API scope.", nil, nil)
}

// ErrSignInProviderCancelled reports that the person said no at the provider.
func ErrSignInProviderCancelled() Error {
	return newError(PrefixSignIn.ErrorCodePrefix("provider_cancelled"), "The sign-in was cancelled at the provider.", nil, nil)
}

// ErrSignInProviderFailed reports a provider that cannot be reached, is set up
// wrong or answered with an error. The cause is for the log only.
func ErrSignInProviderFailed(parent error) Error {
	return newError(PrefixSignIn.ErrorCodePrefix("provider_failed"), "The provider could not sign the person in.", nil, parent)
}

// ErrSignInProviderAccountMismatch reports that somebody who proved who they
// are came back from a provider with an account that is not theirs here.
func ErrSignInProviderAccountMismatch() Error {
	return newError(PrefixSignIn.ErrorCodePrefix("provider_account_mismatch"), "The provider signed in another account than the one this sign-in is for.", nil, nil)
}

// ErrSignInNoAccount reports a provider account that belongs to nobody here
// while the project creates no account for it.
func ErrSignInNoAccount(parent error) Error {
	return newError(PrefixSignIn.ErrorCodePrefix("no_account"), "No account belongs to this provider sign-in.", nil, parent)
}

// ErrSignInProviderDataRejected reports a value the provider verified that the
// user schema does not accept, or values that take too long to check against
// it. The person cannot change them, so no account can be made from them.
func ErrSignInProviderDataRejected() Error {
	return newError(PrefixSignIn.ErrorCodePrefix("provider_data_rejected"), "The project does not accept what the provider said about the person.", nil, nil)
}

// ErrSignUpClosed refuses a sign-up while the project's sign_up policy has
// `open` set to false.
func ErrSignUpClosed() Error {
	return newError(PrefixSignUp.ErrorCodePrefix("closed"), "Sign-up is closed for this project.", nil, nil)
}

// ErrSignUpCaptchaRefused refuses a captcha token that is missing, invalid,
// expired or already used. Show the captcha again before retrying.
func ErrSignUpCaptchaRefused(parent error) Error {
	return newError(PrefixSignUp.ErrorCodePrefix("captcha_refused"), "The captcha was not solved. Show it again and retry.", nil, parent)
}

// ErrSignUpCaptchaNotConfigured reports a project whose sign_up policy asks
// for a captcha that cannot be checked, because its provider's secret key is
// missing or wrong.
func ErrSignUpCaptchaNotConfigured() Error {
	return newError(PrefixSignUp.ErrorCodePrefix("captcha_not_configured"), "The project's captcha is not set up.", nil, nil)
}

// ErrSignUpProofInvalid refuses a missing, invalid, expired or spent proof of
// work. Ask what the sign-up page has to show again to get the current challenge
// before retrying.
func ErrSignUpProofInvalid() Error {
	return newError(PrefixSignUp.ErrorCodePrefix("proof_invalid"), "The proof of work is missing, invalid, expired or already used. Get a new challenge and retry.", nil, nil)
}

// ErrSignUpRateLimited refuses work after the sign-up's budget is spent. Retry
// after one minute; this limit is shared across server replicas.
func ErrSignUpRateLimited() Error {
	return newError(PrefixSignUp.ErrorCodePrefix("rate_limited"), "This sign-up made too many tries. Retry after one minute.", nil, nil)
}
