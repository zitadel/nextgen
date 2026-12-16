package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Why a self-service password change does not hold its proof, as the refusal's
// details name it (ADR 097 §4.6, rule 1).
const (
	// SignInProofMissing: an enrolled factor type has no check in the attempt, or
	// only a check older than the window or than the attempt itself.
	SignInProofMissing = "proof_missing"
	// SignInAttemptUnusable: the attempt does not exist, belongs to someone else
	// or another session, is internal, or has expired, so it proves nothing.
	SignInAttemptUnusable = "attempt_unusable"
)

// PasswordChangeProofInput is what the service read about a password change
// before it decides the change.
type PasswordChangeProofInput struct {
	// Now is the service clock the window is judged at.
	Now       time.Time
	ProjectID string
	UserID    string
	// SessionID is the session that asks for the change.
	SessionID string
	// Attempt is the attempt the request names, or nil when it does not exist.
	Attempt *AuthAttempt
	// Enrolled lists the factor types the user has enrolled: a password is
	// AuthCheckTypePassword, a passkey AuthCheckTypePasskey, a linked provider
	// AuthCheckTypeSSO. A first password has no password to list. Nothing
	// enrolled means nothing to prove.
	Enrolled []AuthCheckType
	// Held lists the passkey and linked-provider types the user holds whatever
	// the release offers. The service reads it only when Enrolled is empty, for a
	// user with no password: a held factor the release cannot check refuses the
	// change, because nothing in the request could prove it.
	Held []AuthCheckType
}

// PasswordChangeProof is the decision on a password change's proof. Reason is
// empty when the proof holds; otherwise it is one of the SignIn… reasons and
// Missing names the factor types the attempt does not prove in time.
type PasswordChangeProof struct {
	Reason  string
	Missing []AuthCheckType
}

// Holds reports whether the proof holds.
func (p PasswordChangeProof) Holds() bool {
	return p.Reason == ""
}

// PasswordChangeProofDetails tells a client why a password change's attempt does
// not prove the change: the reason, one of the SignIn… reasons, and the factor
// types the attempt does not prove in time, lowercased.
type PasswordChangeProofDetails struct {
	Reason         string   `json:"reason"`
	MissingFactors []string `json:"missing_factors,omitempty"`
}

// PasswordChangeProofRefused is [ErrAuthAttemptUnmetAuthenticationRequirements]
// for a password change whose attempt does not prove a fresh check of every
// enrolled factor type, or is not usable for the proof at all. Its details name
// the reason and the missing factor types.
//
// @param proof the decision of [DecidePasswordChangeProof], which must not hold.
// @returns the refusal with its reason and missing factor types.
func PasswordChangeProofRefused(proof PasswordChangeProof) Error {
	missing := make([]string, 0, len(proof.Missing))
	for _, typ := range proof.Missing {
		missing = append(missing, strings.ToLower(typ.String()))
	}
	details := PasswordChangeProofDetails{Reason: proof.Reason, MissingFactors: missing}
	if proof.Reason == SignInAttemptUnusable {
		return ErrAuthAttemptUnmetAuthenticationRequirements().
			WithMessage("Sign in again, then retry: the attempt that proves this change is missing, expired or not yours.").
			WithDetails(details)
	}
	return ErrAuthAttemptUnmetAuthenticationRequirements().
		WithMessage(fmt.Sprintf("Sign in again, then retry: this change needs a fresh check of %s in one attempt.", strings.Join(missing, " and "))).
		WithDetails(details)
}

// DecidePasswordChangeProof decides whether the attempt proves a fresh check of
// every factor type the user has enrolled, in one attempt (ADR 097 §4.6, rule
// 1). The attempt must be the caller's own, of their project and user and
// session, not internal and not expired; with no enrolled type there is nothing
// to prove and it holds, unless a held type is left, which refuses the change
// because the release cannot check it. Each enrolled type needs a verified
// check no older than [PersonalAccessTokenSignInWindow] before now, and no older
// than the attempt's start: checks the session carried into the attempt are
// older than it, so they never count. A passkey registered inside the attempt
// is not a check of the passkey type, so it never proves an enrolled passkey.
//
// @param in what the service read about the change.
// @returns the proof: empty Reason when it holds, otherwise why it does not and
// which factor types are missing.
func DecidePasswordChangeProof(in PasswordChangeProofInput) PasswordChangeProof {
	if len(in.Enrolled) == 0 {
		if len(in.Held) > 0 {
			return PasswordChangeProof{Reason: SignInProofMissing, Missing: slices.Clone(in.Held)}
		}
		return PasswordChangeProof{}
	}
	attempt := in.Attempt
	if !attemptIsUsableForProof(attempt, in) {
		return PasswordChangeProof{Reason: SignInAttemptUnusable, Missing: slices.Clone(in.Enrolled)}
	}
	floor := in.Now.Add(-PersonalAccessTokenSignInWindow)
	if attempt.CreatedAt.After(floor) {
		floor = attempt.CreatedAt
	}
	var missing []AuthCheckType
	for _, typ := range in.Enrolled {
		// By type, not by class: a passkey registered in the attempt shares the
		// passkey class but is not a check of a credential the user had before.
		factor, ok := attempt.FactorByType(typ)
		if !ok || factor.GetLastVerifiedAt().Before(floor) {
			missing = append(missing, typ)
		}
	}
	if len(missing) > 0 {
		return PasswordChangeProof{Reason: SignInProofMissing, Missing: missing}
	}
	return PasswordChangeProof{}
}

// attemptIsUsableForProof reports whether the attempt is one the caller may
// prove a password change with: it exists, is theirs, is not internal and has
// not expired at in.Now.
//
// @param attempt the attempt the request names, or nil when there is none.
// @param in what the service read about the change.
// @returns true when the attempt can carry the proof.
func attemptIsUsableForProof(attempt *AuthAttempt, in PasswordChangeProofInput) bool {
	if attempt == nil || attempt.Internal {
		return false
	}
	if attempt.ProjectID != in.ProjectID || attempt.ResolvedUserID() != in.UserID {
		return false
	}
	if attempt.SessionID == nil || *attempt.SessionID != in.SessionID {
		return false
	}
	return attempt.TimeToLive == nil || !in.Now.After(attempt.ExpiresAt())
}
