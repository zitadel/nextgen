package domain

// Reasons a removal of a sign-in method is refused, as the details of
// [ErrUserLastSignInMethod] carry them.
const (
	// SignInRemovalNoWayIn means the user would have no way left to sign in.
	SignInRemovalNoWayIn = "no_way_to_sign_in"
	// SignInRemovalMFAUnmet means the user would be left unable to meet
	// mfa_enabled, which only a passkey does.
	SignInRemovalMFAUnmet = "mfa_requires_passkey"
)

// SignInRemovalDetails tells a client why a removal is refused.
type SignInRemovalDetails struct {
	Reason string `json:"reason"`
}

// PasskeyRemovalFacts is what is true of a user's other ways in, counted only
// for the kinds their user schema enables, when one of their passkeys goes.
type PasskeyRemovalFacts struct {
	// HasPassword is true when the user has a password the schema enables.
	HasPassword bool
	// HasLinkedAccount is true when the user has a linked account of a
	// provider the schema enables.
	HasLinkedAccount bool
	// OtherPasskeys is how many passkeys the user keeps once the one that goes
	// is gone.
	OtherPasskeys int
}

// PasskeyRemovalRules is what the release the request runs under demands.
type PasskeyRemovalRules struct {
	// MFARequired is mfa_enabled of the authentication policy.
	MFARequired bool
}

// CheckPasskeyRemoval decides whether a user may remove one of their
// passkeys. The user must keep a way to sign in: a password, a linked account
// or another passkey. Under mfa_enabled they must also keep another passkey,
// because no flow enrols a passkey for a user who has none, and neither a
// password nor a linked account meets mfa_enabled (ADR 097 §4.3 rule 5).
//
// @param facts the user's other ways in.
// @param rules what the release demands.
// @returns nil when the removal is allowed.
// @throws ErrUserLastSignInMethod with a reason in its details when it is not.
func CheckPasskeyRemoval(facts PasskeyRemovalFacts, rules PasskeyRemovalRules) error {
	if !facts.HasPassword && !facts.HasLinkedAccount && facts.OtherPasskeys == 0 {
		return ErrUserLastSignInMethod().WithDetails(SignInRemovalDetails{Reason: SignInRemovalNoWayIn})
	}
	if rules.MFARequired && facts.OtherPasskeys == 0 {
		return ErrUserLastSignInMethod().
			WithMessage("This is the user's last passkey, and the project requires one. Add a passkey first, or ask an administrator.").
			WithDetails(SignInRemovalDetails{Reason: SignInRemovalMFAUnmet})
	}
	return nil
}
