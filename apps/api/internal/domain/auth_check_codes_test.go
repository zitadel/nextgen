package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// RFC 6238 Appendix B, SHA-1, truncated to six digits.
func TestTOTPCodeMatchesRFC6238(t *testing.T) {
	t.Parallel()
	secret := []byte("12345678901234567890")
	for unix, want := range map[int64]string{
		59:          "287082",
		1111111109:  "081804",
		1111111111:  "050471",
		1234567890:  "005924",
		2000000000:  "279037",
		20000000000: "353130",
	} {
		assert.Equal(t, want, domain.TOTPCode(secret, time.Unix(unix, 0)), unix)
	}
}

func TestVerifyTOTP(t *testing.T) {
	t.Parallel()
	secret := []byte("12345678901234567890")
	now := time.Unix(1111111111, 0)
	code := domain.TOTPCode(secret, now)

	period, ok := domain.VerifyTOTP(secret, code, now, 0)
	require.True(t, ok)
	assert.Equal(t, domain.TOTPPeriodOf(now), period)

	t.Run("a code works once", func(t *testing.T) {
		_, ok := domain.VerifyTOTP(secret, code, now, period)
		assert.False(t, ok)
	})
	t.Run("one period of drift either way", func(t *testing.T) {
		_, ok := domain.VerifyTOTP(secret, code, now.Add(domain.TOTPPeriod), 0)
		assert.True(t, ok)
		_, ok = domain.VerifyTOTP(secret, code, now.Add(3*domain.TOTPPeriod), 0)
		assert.False(t, ok)
	})
	t.Run("a wrong code or length", func(t *testing.T) {
		_, ok := domain.VerifyTOTP(secret, "000000", now, 0)
		assert.False(t, ok)
		_, ok = domain.VerifyTOTP(secret, code[:5], now, 0)
		assert.False(t, ok)
	})
}

func TestEmailCodeChallenge(t *testing.T) {
	t.Parallel()
	now := time.Now()
	code, err := domain.NewEmailCode()
	require.NoError(t, err)
	assert.Len(t, code, domain.EmailCodeDigits)

	challenge, err := domain.NewEmailCodeChallenge("user_1", domain.EmailCodePurposeRecovery, code, "Jane@Example.com", now)
	require.NoError(t, err)
	assert.False(t, challenge.Blind())
	assert.True(t, challenge.Matches(code))
	assert.True(t, challenge.Matches(" "+code+" "))
	assert.False(t, challenge.Matches("000000x"))
	assert.True(t, challenge.SentTo("jane@example.com"))
	assert.False(t, challenge.SentTo("john@example.com"))
	assert.NotContains(t, challenge.CodeHash, code)
	assert.Equal(t, now.Add(domain.EmailCodeTTL), challenge.ExpiresAt)

	blind, err := domain.NewEmailCodeChallenge("", domain.EmailCodePurposeRecovery, "", "", now)
	require.NoError(t, err)
	assert.True(t, blind.Blind())
	assert.False(t, blind.Matches(""))
	assert.False(t, blind.SentTo(""))

	t.Run("a stale or exhausted challenge takes no code", func(t *testing.T) {
		attempt := &domain.AuthAttempt{ProjectID: "p", CreatedAt: now}
		attempt.SetUserFactor(&domain.User{ID: "user_1"})
		issued := attempt.SetEmailCodeChallenge(challenge)
		issued.SetID("chk_1")

		_, err := attempt.PrepareEmailCodeVerification("chk_1", now)
		require.NoError(t, err)
		_, err = attempt.PrepareEmailCodeVerification("chk_1", now.Add(domain.EmailCodeTTL+time.Second))
		assert.ErrorIs(t, err, domain.ErrAuthAttemptStaleChallenge())
		issued.SetFailureCount(domain.EmailCodeMaxTries)
		_, err = attempt.PrepareEmailCodeVerification("chk_1", now)
		assert.ErrorIs(t, err, domain.ErrAuthAttemptStaleChallenge())
	})
}

func TestRecoveryChecksNeverCount(t *testing.T) {
	t.Parallel()
	assert.True(t, domain.AuthCheckTypeEmailCode.IsRecovery())
	assert.False(t, domain.AuthCheckTypeEmailCode.IsCredential())
	assert.True(t, domain.AuthCheckTypeTOTP.IsCredential())
	assert.False(t, domain.AuthCheckTypeTOTP.IsRecovery())
}
