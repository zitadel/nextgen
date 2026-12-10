package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"time"
)

// The shape of an email code (on-ramp.md §4).
const (
	// EmailCodeDigits is how many digits a code has.
	EmailCodeDigits = 6
	// EmailCodeTTL is how long a code can be entered.
	EmailCodeTTL = 10 * time.Minute
	// EmailCodeMaxTries is how many wrong codes end the challenge: the next
	// try needs a new code.
	EmailCodeMaxTries = 5
	// EmailCodeResendAfter is how long a code stands before asking for
	// another one replaces it.
	EmailCodeResendAfter = 30 * time.Second
)

// EmailCodePurpose is what an email code proves.
type EmailCodePurpose string

const (
	// EmailCodePurposeVerification proves the user controls the address
	// they gave, which is then their verified email.
	EmailCodePurposeVerification EmailCodePurpose = "verification"
	// EmailCodePurposeRecovery is a recovery check (ADR 097 §4.4): it is
	// sent only to a verified address.
	EmailCodePurposeRecovery EmailCodePurpose = "recovery"
)

// AuthChallengeEmailCode is a code mailed to the user. The attempt keeps no
// address and no code (see [AuthAttempt]): only their hashes, salted per
// challenge. A challenge without a CodeHash is blind: it was issued for no
// user, or for one without an address to send it to, so the step looks the
// same whether or not an account exists, and no code verifies it.
type AuthChallengeEmailCode struct {
	UserID    string           `json:"user_id,omitempty"`
	Purpose   EmailCodePurpose `json:"purpose"`
	Salt      string           `json:"salt"`
	CodeHash  string           `json:"code_hash,omitempty"`
	EmailHash string           `json:"email_hash,omitempty"`
	ExpiresAt time.Time        `json:"expires_at"`
	authChallenge
}

func (a *AuthChallengeEmailCode) Type() AuthCheckType { return AuthCheckTypeEmailCode }

func (a *AuthChallengeEmailCode) Payload() any { return a }

// Blind reports whether no code verifies the challenge.
func (a *AuthChallengeEmailCode) Blind() bool { return a.CodeHash == "" }

// Matches reports whether code is the one the challenge was issued with.
func (a *AuthChallengeEmailCode) Matches(code string) bool {
	if a.Blind() {
		return false
	}
	got := hashWithSalt(a.Salt, strings.TrimSpace(code))
	return subtle.ConstantTimeCompare([]byte(got), []byte(a.CodeHash)) == 1
}

// SentTo reports whether address is the one the code was sent to.
func (a *AuthChallengeEmailCode) SentTo(address string) bool {
	if a.EmailHash == "" {
		return false
	}
	got := hashWithSalt(a.Salt, normalizeEmail(address))
	return subtle.ConstantTimeCompare([]byte(got), []byte(a.EmailHash)) == 1
}

func SetAuthChallengeEmailCode(id string, lastChallengedAt, lastFailedAt time.Time, failureCount uint16) *AuthChallengeEmailCode {
	return &AuthChallengeEmailCode{
		ID:               id,
		LastChallengedAt: lastChallengedAt,
		LastFailedAt:     lastFailedAt,
		FailureCount:     failureCount,
	}
}

// NewEmailCodeChallenge mints a challenge for code sent to address. An empty
// code or address makes it blind.
func NewEmailCodeChallenge(userID string, purpose EmailCodePurpose, code, address string, now time.Time) (*AuthChallengeEmailCode, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("email code: salt: %w", err)
	}
	challenge := &AuthChallengeEmailCode{
		UserID:    userID,
		Purpose:   purpose,
		Salt:      hex.EncodeToString(salt),
		ExpiresAt: now.Add(EmailCodeTTL),
	}
	if code != "" && address != "" {
		challenge.CodeHash = hashWithSalt(challenge.Salt, code)
		challenge.EmailHash = hashWithSalt(challenge.Salt, normalizeEmail(address))
	}
	return challenge, nil
}

// NewEmailCode draws a code of [EmailCodeDigits] digits.
func NewEmailCode() (string, error) {
	limit := big.NewInt(1)
	for range EmailCodeDigits {
		limit.Mul(limit, big.NewInt(10))
	}
	n, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return "", fmt.Errorf("email code: %w", err)
	}
	return fmt.Sprintf("%0*d", EmailCodeDigits, n), nil
}

func hashWithSalt(salt, value string) string {
	sum := sha256.Sum256([]byte(salt + ":" + value))
	return hex.EncodeToString(sum[:])
}

func normalizeEmail(address string) string {
	return strings.ToLower(strings.TrimSpace(address))
}

// AuthFactorEmailCode records an email code the user entered. It is never a
// credential, and never reaches a session (see [AuthCheckType.IsRecovery]).
type AuthFactorEmailCode struct {
	UserID  string           `json:"user_id"`
	Purpose EmailCodePurpose `json:"purpose"`
	authFactor
}

func (a *AuthFactorEmailCode) Type() AuthCheckType { return AuthCheckTypeEmailCode }

func (a *AuthFactorEmailCode) Payload() any { return a }

func SetAuthFactorEmailCode(lastVerifiedAt time.Time) *AuthFactorEmailCode {
	return &AuthFactorEmailCode{LastVerifiedAt: lastVerifiedAt}
}

// PrepareEmailCodeChallenge validates that an email code can be issued. A
// code is for a known user, or blind: then the attempt has no user, and the
// flow shows the same step as for one.
func (a *AuthAttempt) PrepareEmailCodeChallenge(userID string) error {
	if err := a.PrepareChallenge(AuthCheckTypeEmailCode); err != nil {
		return err
	}
	if userID == "" {
		return nil
	}
	if a.ResolvedUserID() != userID {
		return ErrAuthAttemptInvalidRequest().WithMessage("an email code is for the user the attempt identified")
	}
	return nil
}

// SetEmailCodeChallenge registers challenge on the attempt, replacing any
// email code issued before.
func (a *AuthAttempt) SetEmailCodeChallenge(challenge *AuthChallengeEmailCode) *AuthChallengeEmailCode {
	a.SetCheck(challenge)
	return challenge
}

// PrepareEmailCodeVerification validates that a code can be entered for the
// challenge: it has not expired, has tries left, and was issued for the user
// the attempt still identifies.
func (a *AuthAttempt) PrepareEmailCodeVerification(challengeID string, now time.Time) (*AuthChallengeEmailCode, error) {
	challenge, err := a.PrepareVerification(challengeID, AuthCheckTypeEmailCode)
	if err != nil {
		return nil, err
	}
	code, ok := challenge.(*AuthChallengeEmailCode)
	if !ok {
		return nil, ErrAuthAttemptInvalidRequest()
	}
	if now.After(code.ExpiresAt) || code.GetFailureCount() >= EmailCodeMaxTries {
		return nil, ErrAuthAttemptStaleChallenge()
	}
	if code.UserID != "" && a.ResolvedUserID() != code.UserID {
		return nil, ErrAuthAttemptStaleChallenge()
	}
	return code, nil
}

// SetEmailCodeFactor records the entered code on the attempt.
func (a *AuthAttempt) SetEmailCodeFactor(challenge *AuthChallengeEmailCode) *AuthFactorEmailCode {
	factor := &AuthFactorEmailCode{UserID: challenge.UserID, Purpose: challenge.Purpose}
	a.SetCheck(factor)
	return factor
}

var (
	_ AuthChallenge = (*AuthChallengeEmailCode)(nil)
	_ AuthFactor    = (*AuthFactorEmailCode)(nil)
)
