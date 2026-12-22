package domain

// Error namespaces of the backend sign-in: the one-call sign-in and sign-up an
// application's own server makes for the person in front of its login.
const (
	PrefixSignIn ResourcePrefix = "sign_in"
	PrefixSignUp ResourcePrefix = "sign_up"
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
// for a captcha this call cannot check: another challenge than the ones it
// supports, or a provider without its secret key.
func ErrSignUpCaptchaNotConfigured() Error {
	return newError(PrefixSignUp.ErrorCodePrefix("captcha_not_configured"), "The project's captcha is not set up.", nil, nil)
}
