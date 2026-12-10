package domain

import (
	"time"
)

//go:generate go tool enumer -type=AuthCheckType -trimprefix=AuthCheckType -text -linecomment
type AuthCheckType uint8

const (
	AuthCheckTypeUnspecified AuthCheckType = iota
	AuthCheckTypeUser
	AuthCheckTypePassword
	AuthCheckTypePasskey
	AuthCheckTypePasskeyRegistration
	AuthCheckTypeSSOCallback
	AuthCheckTypeSSO
	// AuthCheckTypeVouch is an application's server confirming who is
	// signed in to it (docs/design/api/on-ramp.md §2). It is a credential of
	// its own class: it never satisfies a required password, passkey or SSO
	// check, so a requirement for one still asks for it.
	AuthCheckTypeVouch
	// AuthCheckTypeEmailCode is a code sent to the user's email address: it
	// verifies the address, or is a recovery check (ADR 097 §4.4). It is
	// never a factor of a session.
	AuthCheckTypeEmailCode
	// AuthCheckTypeTOTP is a time-based one-time password (RFC 6238) from the
	// user's authenticator app.
	AuthCheckTypeTOTP
)

// Class returns the factor class a check type competes in. Passkey
// enrollment proves the same thing an assertion does for that credential
// (ADR 056), so AuthCheckTypePasskeyRegistration shares the passkey class;
// every other type is its own class. Anything comparing "which kind of factor
// is this" — required-check matching, session merging, wire rendering —
// compares classes, not raw types.
func (t AuthCheckType) Class() AuthCheckType {
	if t == AuthCheckTypePasskeyRegistration {
		return AuthCheckTypePasskey
	}
	return t
}

// IsCredential reports whether a verified factor of this type proves the user
// authenticated, as opposed to merely identifying who they claim to be. The
// user (identifier) check proves only a claimed identity, and the SSO callback
// is an intermediate state record, not a factor; password, passkey (including
// enrollment, which shares the passkey class), a linked SSO sign-in and an
// application's vouch are credentials. Attempt completion and handoff gate on a verified credential
// factor, never on the identifier alone (see [AuthAttempt.IsCompleted]).
func (t AuthCheckType) IsCredential() bool {
	switch t.Class() {
	case AuthCheckTypePassword, AuthCheckTypePasskey, AuthCheckTypeSSO, AuthCheckTypeVouch, AuthCheckTypeTOTP:
		return true
	default:
		return false
	}
}

// IsRecovery reports whether a check of this type is a recovery check: it
// stands in for a lost method within the attempt it was taken in, and never
// counts as a factor beyond it, so it is never merged into a session (ADR 097
// §4.4 rule 1).
func (t AuthCheckType) IsRecovery() bool {
	return t == AuthCheckTypeEmailCode
}

type AuthCheck interface {
	Type() AuthCheckType
	Payload() any
}

type AuthFactor interface {
	AuthCheck
	GetLastVerifiedAt() time.Time
	SetLastVerifiedAt(lastVerifiedAt time.Time)
}

type AuthChallenge interface {
	AuthCheck
	SetID(id string)
	GetID() string
	GetLastChallengedAt() time.Time
	SetLastChallengedAt(lastChallengedAt time.Time)
	GetLastFailedAt() time.Time
	SetLastFailedAt(lastFailedAt time.Time)
	GetFailureCount() uint16
	SetFailureCount(failureCount uint16)
}

type authChallenge struct {
	ID               string    `json:"-"`
	LastChallengedAt time.Time `json:"-"`
	LastFailedAt     time.Time `json:"-"`
	FailureCount     uint16    `json:"-"`
}

func (a *authChallenge) SetID(id string) {
	a.ID = id
}

func (a *authChallenge) GetID() string {
	return a.ID
}

func (a *authChallenge) GetLastChallengedAt() time.Time {
	return a.LastChallengedAt
}

func (a *authChallenge) SetLastChallengedAt(lastChallengedAt time.Time) {
	a.LastChallengedAt = lastChallengedAt
}

func (a *authChallenge) GetLastFailedAt() time.Time {
	return a.LastFailedAt
}

func (a *authChallenge) SetLastFailedAt(lastFailedAt time.Time) {
	a.LastFailedAt = lastFailedAt
}

func (a *authChallenge) GetFailureCount() uint16 {
	return a.FailureCount
}

func (a *authChallenge) SetFailureCount(failureCount uint16) {
	a.FailureCount = failureCount
}

type authFactor struct {
	LastVerifiedAt time.Time `json:"-"`
}

func (a *authFactor) GetLastVerifiedAt() time.Time {
	return a.LastVerifiedAt
}

func (a *authFactor) SetLastVerifiedAt(lastVerifiedAt time.Time) {
	a.LastVerifiedAt = lastVerifiedAt
}
