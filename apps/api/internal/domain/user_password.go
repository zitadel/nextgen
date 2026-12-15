package domain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/zitadel/nextgen/internal/crypto"
)

const PrefixUserPassword ResourcePrefix = "upw"

// MaxPasswordLength is the most Unicode code points a password can have after
// [NormalizePassword].
const MaxPasswordLength = 64

const UserPasswordHistoryDepth = 4

// ErrUserPasswordInvalid answers a password that does not match the stored hash,
// or a stored hash that cannot be read.
func ErrUserPasswordInvalid() Error {
	return newError("user.password_invalid", "The password provided is invalid.", nil, nil)
}

// ErrUserSignInRequired refuses a change to the caller's own account that
// needs a recent sign-in, such as setting a first password: their session
// last proved a credential longer ago than [PersonalAccessTokenSignInWindow],
// or before their current password was set (ADR 095 §5). The session itself
// stays valid, so this is no 401.
func ErrUserSignInRequired() Error {
	return newError("user.sign_in_required", "Sign in again, then retry.", nil, nil)
}

// UserSignInRequiredDetails tells a client why the sign-in does not hold and,
// for the window, how recent it must be.
type UserSignInRequiredDetails struct {
	Reason        string `json:"reason"`
	MaxAgeSeconds int    `json:"max_age_seconds,omitempty"`
	// MissingFactors names the factor types the attempt does not prove in time,
	// for a password change that needs a proof (ADR 097 §4.6).
	MissingFactors []string `json:"missing_factors,omitempty"`
}

// UserSignInRequired is [ErrUserSignInRequired] as a refused request answers
// it, with reason ([SignInTooOld] or [SignInBeforePassword]) and, for
// [SignInTooOld], the window in its details.
func UserSignInRequired(reason string) Error {
	if reason == SignInBeforePassword {
		return ErrUserSignInRequired().
			WithMessage("Sign in again, then retry: your password was set after this sign-in.").
			WithDetails(UserSignInRequiredDetails{Reason: reason})
	}
	return ErrUserSignInRequired().
		WithMessage(fmt.Sprintf("Sign in again, then retry: this change needs a sign-in within the last %d minutes.", int(PersonalAccessTokenSignInWindow/time.Minute))).
		WithDetails(UserSignInRequiredDetails{
			Reason:        SignInTooOld,
			MaxAgeSeconds: int(PersonalAccessTokenSignInWindow / time.Second),
		})
}

// UserSignInRequiredProof is [ErrUserSignInRequired] for a password change whose
// attempt does not prove a fresh check of every enrolled factor type. Its details
// name the reason and the missing factor types, lowercased.
//
// @param proof the decision of [DecidePasswordChangeProof], which must not hold.
// @returns the refusal with its reason and missing factor types.
func UserSignInRequiredProof(proof PasswordChangeProof) Error {
	missing := make([]string, 0, len(proof.Missing))
	for _, typ := range proof.Missing {
		missing = append(missing, strings.ToLower(typ.String()))
	}
	if proof.Reason == SignInAttemptUnusable {
		return ErrUserSignInRequired().
			WithMessage("Sign in again, then retry: the attempt that proves this change is missing, expired or not yours.").
			WithDetails(UserSignInRequiredDetails{Reason: proof.Reason, MissingFactors: missing})
	}
	return ErrUserSignInRequired().
		WithMessage(fmt.Sprintf("Sign in again, then retry: this change needs a fresh check of %s in one attempt.", strings.Join(missing, " and "))).
		WithDetails(UserSignInRequiredDetails{Reason: proof.Reason, MissingFactors: missing})
}

func ErrUserPasswordEmpty() Error {
	return newError("user.password_empty", "The password must not be empty.", nil, nil)
}

// ErrUserPasswordDisabled refuses a password change for a user whose schema,
// in the release that serves the request, turns password sign-in off with
// x-auth-methods.password.enabled.
func ErrUserPasswordDisabled() Error {
	return newError("user.password_disabled", "Password sign-in is turned off for this user.", nil, nil)
}

func ErrUserPasswordTooLong() Error {
	return newError("user.password_too_long", "The password is too long for the project's password hashing method.", nil, nil)
}

// ErrUserPasswordHashingBusy answers a password that could not be hashed or
// checked because the server is already hashing as much as it allows
// ([crypto.ErrHashingBusy]). It says nothing about the password, so it is
// never a failed attempt, and the client may retry.
func ErrUserPasswordHashingBusy() Error {
	return newError("user.password_hashing_busy", "The server is hashing too many passwords right now. Try again in a moment.", nil, nil)
}

// PasswordPolicyViolations is the client-facing detail of
// [ErrUserPasswordPolicyViolation]: every failed rule keyed by name with the
// value of the setting it reads, e.g. {"min_length": 12}, the same shape as a
// flow field's validation.
type PasswordPolicyViolations struct {
	Violations map[string]any `json:"violations"`
}

// ErrUserPasswordPolicyViolation rejects a password that breaks the project's
// password policy or the server's length cap (ADR 066).
func ErrUserPasswordPolicyViolation(violations map[string]any) Error {
	var details any
	if violations != nil {
		details = PasswordPolicyViolations{Violations: violations}
	}
	return newError("user.password_policy_violation", "The password does not meet the password policy.", details, nil)
}

func NormalizePassword(password string) string {
	return norm.NFC.String(password)
}

func HashPassword(ctx context.Context, password string, hasher crypto.Hasher) (string, error) {
	normalized := NormalizePassword(password)
	if normalized == "" {
		return "", ErrUserPasswordEmpty()
	}
	// The password gate reports this as a max_length violation before a
	// password gets here; the check stays as the backstop no path can skip.
	if utf8.RuneCountInString(normalized) > MaxPasswordLength {
		return "", ErrUserPasswordTooLong().WithMessage("The password is too long. It can be at most 64 characters.")
	}
	hash, err := hasher.Hash(ctx, normalized)
	if errors.Is(err, crypto.ErrPasswordTooLong) {
		// bcrypt takes 72 bytes, fewer than 64 code points can need.
		return "", ErrUserPasswordTooLong().
			WithMessage("The password is too long for the project's password hashing method. Choose a shorter password.").
			WithParent(err)
	}
	if errors.Is(err, crypto.ErrHashingBusy) {
		return "", ErrUserPasswordHashingBusy().WithParent(err)
	}
	if err != nil {
		return "", ErrInternal(err).WithMessage("failed to hash password")
	}
	return hash, nil
}

type UserPassword struct {
	ID          string
	ProjectID   string
	UserID      string
	EncodedHash string
	CreatedAt   time.Time
}

// Verify checks password against the stored hash. On a match, updated is a new
// hash when the stored one is outdated for verifier, and empty otherwise. An
// error wrapping [crypto.ErrRehashFailed] means the password matched but no
// new hash could be written; the caller lets the sign-in through. Any answer
// about the password, a mismatch or a hash that cannot be read, is
// [ErrUserPasswordInvalid]. A check that never ran, because the server is
// hashing as much as it allows or the caller gave up waiting, is reported as
// what it is: a caller that counted it as a wrong password would lock the
// user out for the server's load.
func (u *UserPassword) Verify(ctx context.Context, password string, verifier crypto.RehashingVerifier) (updated string, err error) {
	normalized := NormalizePassword(password)
	updated, err = verifier.VerifyAndRehash(ctx, u.EncodedHash, normalized)
	switch {
	case err == nil:
		return updated, nil
	case errors.Is(err, crypto.ErrRehashFailed):
		return "", err
	case errors.Is(err, crypto.ErrHashingBusy):
		return "", ErrUserPasswordHashingBusy().WithParent(err)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "", err
	default:
		// Keep the cause: it tells a wrong password from a hash that could not be read.
		return "", ErrUserPasswordInvalid().WithParent(err)
	}
}

type SetUserPassword struct {
	// ID is the new password row's id, minted by the dialect when empty. Every
	// set adds a row, so each password gets its own id, which emitters use as
	// entity_id / factor_id.
	ID          string
	ProjectID   string
	UserID      string
	EncodedHash string
}

// UserPasswordField enumerates the fields of UserPassword which can be used for
// filtering and ordering in storage statements.
type UserPasswordField uint8

const (
	UserPasswordFieldUnspecified UserPasswordField = iota
	UserPasswordFieldID
	UserPasswordFieldProjectID
	UserPasswordFieldUserID
	UserPasswordFieldEncodedHash
	UserPasswordFieldCreatedAt
)
