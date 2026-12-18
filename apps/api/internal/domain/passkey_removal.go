package domain

import (
	"bytes"
	"slices"
	"time"
)

// PasskeyRemovalInput is what the service read about a user removing one of
// their own passkeys, before it decides the removal.
type PasskeyRemovalInput struct {
	// Now is the service clock the window is judged at.
	Now       time.Time
	ProjectID string
	UserID    string
	// SessionID is the session that asks for the removal.
	SessionID string
	// Removing is the passkey that would go.
	Removing *UserPasskey
	// Passkeys are all the passkeys the user has now, Removing among them.
	Passkeys []*UserPasskey
	// ProofNamed is true when the request names an auth attempt as its proof.
	ProofNamed bool
	// Attempt is the attempt the request names, or nil when it does not exist.
	Attempt *AuthAttempt
}

// CheckPasskeyRemoval decides whether a user may remove one of their passkeys
// (ADR 097 §4.6, rule 5). The user's only passkey is never theirs to remove:
// there is no other passkey to verify with, so an administrator removes it. A
// request that names no attempt is otherwise allowed here, and the caller holds
// it to a recent sign-in. A request that names an attempt has no such fallback:
// the attempt must be of the caller's project, user and session, not internal
// and not expired, and hold a passkey check with user verification, made within
// [PersonalAccessTokenSignInWindow] and no earlier than the attempt itself, of
// a passkey the user still has and that is not the one being removed. A passkey
// registered in the attempt is not a check of the passkey type, so it proves
// nothing.
//
// @param in what the service read about the removal.
// @returns nil when the removal is allowed.
// @throws ErrAuthAttemptUnmetAuthenticationRequirements when it is not.
func CheckPasskeyRemoval(in PasskeyRemovalInput) error {
	hasAnother := slices.ContainsFunc(in.Passkeys, func(passkey *UserPasskey) bool {
		return passkey.ID != in.Removing.ID
	})
	if !hasAnother {
		return ErrAuthAttemptUnmetAuthenticationRequirements()
	}
	if !in.ProofNamed {
		return nil
	}
	if !passkeyRemovalProven(in) {
		return ErrAuthAttemptUnmetAuthenticationRequirements()
	}
	return nil
}

// passkeyRemovalProven reports whether the named attempt proves the removal.
func passkeyRemovalProven(in PasskeyRemovalInput) bool {
	attempt := in.Attempt
	if attempt == nil || attempt.Internal {
		return false
	}
	if attempt.ProjectID != in.ProjectID || attempt.ResolvedUserID() != in.UserID {
		return false
	}
	if attempt.SessionID == nil || *attempt.SessionID != in.SessionID {
		return false
	}
	if attempt.TimeToLive != nil && in.Now.After(attempt.ExpiresAt()) {
		return false
	}
	// By type, not by class: a passkey registered in the attempt shares the
	// passkey class but is not a check of a credential the user had before.
	found, ok := attempt.FactorByType(AuthCheckTypePasskey)
	if !ok {
		return false
	}
	factor, ok := found.(*AuthFactorPasskey)
	if !ok || !factor.UserVerified {
		return false
	}
	floor := in.Now.Add(-PersonalAccessTokenSignInWindow)
	if attempt.CreatedAt.After(floor) {
		floor = attempt.CreatedAt
	}
	if factor.GetLastVerifiedAt().Before(floor) {
		return false
	}
	if bytes.Equal(factor.CredentialID, DecodePasskeyCredentialID(in.Removing.CredentialID)) {
		return false
	}
	return slices.ContainsFunc(in.Passkeys, func(passkey *UserPasskey) bool {
		return bytes.Equal(factor.CredentialID, DecodePasskeyCredentialID(passkey.CredentialID))
	})
}
