package domain

import (
	"bytes"
	"slices"
	"time"
)

// PasskeyEnrollmentInput is what the service read about a user adding a
// passkey to their own account, before it decides the enrollment.
type PasskeyEnrollmentInput struct {
	// Now is the service clock the window is judged at.
	Now       time.Time
	ProjectID string
	UserID    string
	// SessionID is the session that asks for the enrollment.
	SessionID string
	// Passkeys are all the passkeys the user has now.
	Passkeys []*UserPasskey
	// PasswordSetAt is when the user's current password was set, or nil when
	// the user has no password.
	PasswordSetAt *time.Time
	// PasswordEnabled is whether the user's schema lets them sign in with a
	// password. A check of a password the schema turned off proves nothing.
	PasswordEnabled bool
	// Reserve is how long the proof must still hold after Now. A request that
	// starts a ceremony sets it to the ceremony's length, so the proof does not
	// run out between the start and the end.
	Reserve time.Duration
	// Attempt is the attempt the request names as its proof, or nil when it
	// does not exist.
	Attempt *AuthAttempt
}

// CheckPasskeyEnrollment decides whether a user may add a passkey to their own
// account (ADR 097 §4.6, rule 1). The attempt the request names must be of the
// caller's project, user and session, not internal, not expired and not handed
// off, and hold a check made within [PersonalAccessTokenSignInWindow] and no
// earlier than the attempt itself, so a check copied from the session proves
// nothing. A handed-off attempt belongs to the exchange of its token, which
// deleting it as a proof would break.
//
// A user who has a passkey proves it with a check of one of their passkeys,
// with user verification, or without it together with a check of their current
// password. A user who has none proves it with a check of their current
// password. A password counts only when the user's schema enables it. A
// passkey registered in the attempt is not a check of the passkey type, and an
// external sign-in is not a check of either, so neither proves anything.
//
// @param in what the service read about the enrollment.
// @returns nil when the enrollment is allowed.
// @throws ErrAuthAttemptUnmetAuthenticationRequirements when it is not.
func CheckPasskeyEnrollment(in PasskeyEnrollmentInput) error {
	if !passkeyEnrollmentProven(in) {
		return ErrAuthAttemptUnmetAuthenticationRequirements()
	}
	return nil
}

// ErrUserPasskeysNotEnabled refuses adding a passkey for a user whose schema
// does not let them sign in with one.
func ErrUserPasskeysNotEnabled() Error {
	return newError(PrefixUser.ErrorCodePrefix("passkeys_not_enabled"), "The user's schema does not enable passkeys.", nil, nil)
}

// passkeyEnrollmentProven reports whether the named attempt proves the
// enrollment.
func passkeyEnrollmentProven(in PasskeyEnrollmentInput) bool {
	attempt := in.Attempt
	if attempt == nil || attempt.Internal || attempt.IsHandedOff() {
		return false
	}
	if attempt.ProjectID != in.ProjectID || attempt.ResolvedUserID() != in.UserID {
		return false
	}
	if attempt.SessionID == nil || *attempt.SessionID != in.SessionID {
		return false
	}
	if attempt.TimeToLive != nil && in.Now.Add(in.Reserve).After(attempt.ExpiresAt()) {
		return false
	}
	floor := in.Now.Add(in.Reserve - PersonalAccessTokenSignInWindow)
	if attempt.CreatedAt.After(floor) {
		floor = attempt.CreatedAt
	}
	if len(in.Passkeys) > 0 {
		return passkeyEnrollmentProvenByPasskey(in, floor)
	}
	return passkeyEnrollmentProvenByPassword(in, floor)
}

// passkeyEnrollmentProvenByPasskey reports whether the attempt holds a check,
// made no earlier than floor, of a passkey the user still has. A check without
// user verification counts only together with a check of the user's password.
func passkeyEnrollmentProvenByPasskey(in PasskeyEnrollmentInput, floor time.Time) bool {
	found, ok := in.Attempt.FactorByType(AuthCheckTypePasskey)
	if !ok {
		return false
	}
	factor, ok := found.(*AuthFactorPasskey)
	if !ok || factor.GetLastVerifiedAt().Before(floor) {
		return false
	}
	if !factor.UserVerified && !passkeyEnrollmentProvenByPassword(in, floor) {
		return false
	}
	return slices.ContainsFunc(in.Passkeys, func(passkey *UserPasskey) bool {
		return bytes.Equal(factor.CredentialID, DecodePasskeyCredentialID(passkey.CredentialID))
	})
}

// passkeyEnrollmentProvenByPassword reports whether the attempt holds a check
// of the user's current password, made no earlier than floor.
func passkeyEnrollmentProvenByPassword(in PasskeyEnrollmentInput, floor time.Time) bool {
	if in.PasswordSetAt == nil || !in.PasswordEnabled {
		return false
	}
	factor, ok := in.Attempt.FactorByType(AuthCheckTypePassword)
	if !ok {
		return false
	}
	verifiedAt := factor.GetLastVerifiedAt()
	return !verifiedAt.Before(floor) && !verifiedAt.Before(*in.PasswordSetAt)
}
