package domain

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // RFC 6238 and every authenticator app use HMAC-SHA1.
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

// The TOTP parameters every authenticator app takes by default (RFC 6238).
const (
	TOTPDigits = 6
	TOTPPeriod = 30 * time.Second
	// TOTPSkew is how many periods before and after now a code is accepted
	// in, for clocks that drift.
	TOTPSkew = 1
	// TOTPMaxTries is how many wrong codes end a TOTP challenge: the next
	// try needs a new one.
	TOTPMaxTries = 5
)

// AuthChallengeTOTP asks for a code from the user's authenticator app. It
// carries nothing: the code is checked against the user's enrolled secret.
type AuthChallengeTOTP struct {
	UserID string `json:"user_id"`
	authChallenge
}

func (a *AuthChallengeTOTP) Type() AuthCheckType { return AuthCheckTypeTOTP }

func (a *AuthChallengeTOTP) Payload() any { return a }

func SetAuthChallengeTOTP(id string, lastChallengedAt, lastFailedAt time.Time, failureCount uint16) *AuthChallengeTOTP {
	return &AuthChallengeTOTP{
		ID:               id,
		LastChallengedAt: lastChallengedAt,
		LastFailedAt:     lastFailedAt,
		FailureCount:     failureCount,
	}
}

// AuthFactorTOTP records a TOTP code the user entered.
type AuthFactorTOTP struct {
	UserID string `json:"user_id"`
	authFactor
}

func (a *AuthFactorTOTP) Type() AuthCheckType { return AuthCheckTypeTOTP }

func (a *AuthFactorTOTP) Payload() any { return a }

func SetAuthFactorTOTP(lastVerifiedAt time.Time) *AuthFactorTOTP {
	return &AuthFactorTOTP{LastVerifiedAt: lastVerifiedAt}
}

// PrepareTOTPChallenge validates that a TOTP code can be asked for: the
// attempt has identified its user.
func (a *AuthAttempt) PrepareTOTPChallenge() (string, error) {
	if err := a.PrepareChallenge(AuthCheckTypeTOTP); err != nil {
		return "", err
	}
	userID := a.ResolvedUserID()
	if userID == "" {
		return "", ErrAuthAttemptInvalidRequest().WithMessage("a TOTP challenge requires user verification first")
	}
	return userID, nil
}

// SetTOTPChallenge registers a TOTP challenge for userID on the attempt.
func (a *AuthAttempt) SetTOTPChallenge(userID string) *AuthChallengeTOTP {
	challenge := &AuthChallengeTOTP{UserID: userID}
	a.SetCheck(challenge)
	return challenge
}

// PrepareTOTPVerification validates that a TOTP code can be entered for the
// challenge, which must name the user the attempt still identifies.
func (a *AuthAttempt) PrepareTOTPVerification(challengeID string) (*AuthChallengeTOTP, error) {
	challenge, err := a.PrepareVerification(challengeID, AuthCheckTypeTOTP)
	if err != nil {
		return nil, err
	}
	totp, ok := challenge.(*AuthChallengeTOTP)
	if !ok {
		return nil, ErrAuthAttemptInvalidRequest()
	}
	if a.ResolvedUserID() != totp.UserID || totp.GetFailureCount() >= TOTPMaxTries {
		return nil, ErrAuthAttemptStaleChallenge()
	}
	return totp, nil
}

// DecodeTOTPSecret decodes the base32 secret an authenticator app is set up
// with, as the user's stored secret holds it once decrypted.
func DecodeTOTPSecret(encoded string) ([]byte, error) {
	encoded = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(encoded), " ", ""))
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.TrimRight(encoded, "="))
	if err != nil {
		return nil, fmt.Errorf("totp secret: %w", err)
	}
	return secret, nil
}

// EncodeTOTPSecret is the base32 form of secret [DecodeTOTPSecret] reads.
func EncodeTOTPSecret(secret []byte) string {
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)
}

// SetTOTPFactor records the entered code on the attempt.
func (a *AuthAttempt) SetTOTPFactor(userID string) *AuthFactorTOTP {
	factor := &AuthFactorTOTP{UserID: userID}
	a.SetCheck(factor)
	return factor
}

// TOTPCode is the code of secret for the period t falls in.
func TOTPCode(secret []byte, t time.Time) string {
	return totpAt(secret, uint64(t.Unix())/uint64(TOTPPeriod/time.Second))
}

// VerifyTOTP checks code against secret at now, within [TOTPSkew] periods.
// A code of a period at or before lastPeriod was used already and is refused,
// so a code works once. It answers the period the code matched.
func VerifyTOTP(secret []byte, code string, now time.Time, lastPeriod int64) (int64, bool) {
	code = strings.TrimSpace(code)
	if len(code) != TOTPDigits {
		return 0, false
	}
	current := now.Unix() / int64(TOTPPeriod/time.Second)
	for offset := -TOTPSkew; offset <= TOTPSkew; offset++ {
		period := current + int64(offset)
		if period <= lastPeriod || period < 0 {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(totpAt(secret, uint64(period))), []byte(code)) == 1 {
			return period, true
		}
	}
	return 0, false
}

// TOTPPeriodOf is the period t falls in.
func TOTPPeriodOf(t time.Time) int64 {
	return t.Unix() / int64(TOTPPeriod/time.Second)
}

// totpAt is HOTP (RFC 4226) at counter.
func totpAt(secret []byte, counter uint64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(sha1.New, secret)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	mod := uint32(1)
	for range TOTPDigits {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", TOTPDigits, value%mod)
}

var (
	_ AuthChallenge = (*AuthChallengeTOTP)(nil)
	_ AuthFactor    = (*AuthFactorTOTP)(nil)
)
