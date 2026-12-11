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
	// AuthCheckTypeInvitation redeems a pending invitation token and pins
	// the invited user. It is not credential-class: completing the attempt
	// still requires establishing a password or passkey (ADR 086).
	AuthCheckTypeInvitation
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
// enrollment, which shares the passkey class) and a linked SSO sign-in are
// credentials. Attempt completion and handoff gate on a verified credential
// factor, never on the identifier alone (see [AuthAttempt.IsCompleted]).
func (t AuthCheckType) IsCredential() bool {
	switch t.Class() {
	case AuthCheckTypePassword, AuthCheckTypePasskey, AuthCheckTypeSSO:
		return true
	default:
		return false
	}
}

// FactorTypes counts the different factor types the verified factors prove
// (ADR 097 §1): knowledge and possession, so never more than 2. A password is
// knowledge and a passkey possession. A passkey's user verification counts as
// knowledge: the flag does not say whether it was a PIN or a biometric, so it
// adds no type to a password. An enrolled passkey counts as a passkey. The
// identifier and an external sign-in count as none.
func FactorTypes(checks []AuthCheck) int {
	var knowledge, possession bool
	for _, check := range checks {
		switch factor := check.(type) {
		case *AuthFactorPassword:
			knowledge = true
		case *AuthFactorPasskey:
			possession = true
			knowledge = knowledge || factor.UserVerified
		case *AuthFactorPasskeyRegistration:
			possession = true
			knowledge = knowledge || factor.UserVerified
		}
	}
	count := 0
	if knowledge {
		count++
	}
	if possession {
		count++
	}
	return count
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
