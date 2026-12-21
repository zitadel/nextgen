package session_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/session"
)

func TestHashHandoffToken(t *testing.T) {
	t.Parallel()
	got := session.HashHandoffToken("plain")
	require.Len(t, got, 32)
	assert.Equal(t, session.HashHandoffToken("plain"), got)
	assert.NotEqual(t, session.HashHandoffToken("other"), got)
}

func TestExchangeTTL(t *testing.T) {
	t.Parallel()
	// No TTL given: an exchanged session gets the signed-in default, not the
	// anonymous shell's.
	assert.Equal(t, domain.SessionDefaultTTL, session.ExchangeTTL(0))
	assert.Equal(t, domain.SessionDefaultTTL, session.ExchangeTTL(-time.Minute))
	assert.Greater(t, session.ExchangeTTL(0), domain.SessionAnonymousTTL)
	assert.Equal(t, 2*time.Hour, session.ExchangeTTL(2*time.Hour))
}

func TestValidateHandoffAttempt(t *testing.T) {
	t.Parallel()
	now := time.Now()
	hash := session.HashHandoffToken("tok")

	t.Run("missing handoff", func(t *testing.T) {
		err := session.ValidateHandoffAttempt(&domain.AuthAttempt{})
		assert.ErrorIs(t, err, domain.ErrSessionInvalidHandoffToken())
	})

	t.Run("expired handoff", func(t *testing.T) {
		handedOff := now.Add(-2 * domain.HandoffTokenExpiration)
		err := session.ValidateHandoffAttempt(&domain.AuthAttempt{
			HandoffToken: &domain.HandoffToken{TokenHash: hash},
			HandedOffAt:  &handedOff,
		})
		assert.ErrorIs(t, err, domain.ErrSessionInvalidHandoffToken())
	})

	t.Run("valid", func(t *testing.T) {
		handedOff := now
		err := session.ValidateHandoffAttempt(&domain.AuthAttempt{
			HandoffToken: &domain.HandoffToken{TokenHash: hash},
			HandedOffAt:  &handedOff,
		})
		assert.NoError(t, err)
	})
}

func TestPickLastVerifiedByType(t *testing.T) {
	t.Parallel()
	earlier := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	later := earlier.Add(time.Hour)
	sessionChecks := []session.StoredCheck{
		{ID: "s-pw", Type: domain.AuthCheckTypePassword, LastVerifiedAt: earlier},
		{ID: "s-user", Type: domain.AuthCheckTypeUser, LastVerifiedAt: later},
	}
	attemptChecks := []session.StoredCheck{
		{ID: "a-pw", Type: domain.AuthCheckTypePassword, LastVerifiedAt: later, OnAttempt: true},
		{ID: "a-pk", Type: domain.AuthCheckTypePasskey, LastVerifiedAt: earlier, OnAttempt: true},
	}
	got := session.PickLastVerifiedByType(attemptChecks, sessionChecks)
	assert.Equal(t, "a-pw", got[domain.AuthCheckTypePassword].ID)
	assert.Equal(t, "s-user", got[domain.AuthCheckTypeUser].ID)
	assert.Equal(t, "a-pk", got[domain.AuthCheckTypePasskey].ID)
}

func TestPickLastVerifiedByType_SkipsInvitation(t *testing.T) {
	t.Parallel()
	now := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	got := session.PickLastVerifiedByType(
		[]session.StoredCheck{
			{ID: "a-inv", Type: domain.AuthCheckTypeInvitation, LastVerifiedAt: now, OnAttempt: true},
			{ID: "a-pw", Type: domain.AuthCheckTypePassword, LastVerifiedAt: now, OnAttempt: true},
		},
		[]session.StoredCheck{
			{ID: "s-inv", Type: domain.AuthCheckTypeInvitation, LastVerifiedAt: now},
		},
	)
	require.Len(t, got, 1)
	assert.Equal(t, "a-pw", got[domain.AuthCheckTypePassword].ID)
	_, hasInvitation := got[domain.AuthCheckTypeInvitation]
	assert.False(t, hasInvitation)
}

func TestPickLastVerifiedByType_PasskeyClass(t *testing.T) {
	t.Parallel()
	earlier := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	later := earlier.Add(time.Hour)

	t.Run("newer enrollment beats an older login factor", func(t *testing.T) {
		got := session.PickLastVerifiedByType(
			[]session.StoredCheck{{ID: "a-reg", Type: domain.AuthCheckTypePasskeyRegistration, LastVerifiedAt: later, OnAttempt: true}},
			[]session.StoredCheck{{ID: "s-pk", Type: domain.AuthCheckTypePasskey, LastVerifiedAt: earlier}},
		)
		require.Len(t, got, 1)
		assert.Equal(t, "a-reg", got[domain.AuthCheckTypePasskey].ID)
	})

	t.Run("newer login factor beats an older enrollment", func(t *testing.T) {
		got := session.PickLastVerifiedByType(
			[]session.StoredCheck{{ID: "a-pk", Type: domain.AuthCheckTypePasskey, LastVerifiedAt: later, OnAttempt: true}},
			[]session.StoredCheck{{ID: "s-reg", Type: domain.AuthCheckTypePasskeyRegistration, LastVerifiedAt: earlier}},
		)
		require.Len(t, got, 1)
		assert.Equal(t, "a-pk", got[domain.AuthCheckTypePasskey].ID)
	})
}

func TestUserAgentFromStoredInfo(t *testing.T) {
	t.Parallel()
	ua := session.UserAgentFromStoredInfo(map[string]any{
		"ip":                            "203.0.113.1",
		session.UserAgentFingerprintKey: "fp-1",
		"browser":                       "test",
	})
	require.NotNil(t, ua)
	assert.Equal(t, "203.0.113.1", ua.IP)
	assert.Equal(t, "fp-1", ua.ID)
	assert.Equal(t, "test", ua.Info["browser"])
}

func TestAppendFactor(t *testing.T) {
	t.Parallel()
	sess := &domain.Session{}
	first := domain.SetAuthFactorPassword(time.Now())
	session.AppendFactor(sess, first)
	require.Len(t, sess.Factors, 1)

	second := domain.SetAuthFactorPassword(time.Now().Add(time.Minute))
	session.AppendFactor(sess, second)
	require.Len(t, sess.Factors, 1)
	assert.Equal(t, second, sess.Factors[0])

	user := domain.SetAuthFactorUser(time.Now())
	session.AppendFactor(sess, user)
	require.Len(t, sess.Factors, 2)
}

func TestAppendFactor_NormalizesEnrollmentToPasskey(t *testing.T) {
	t.Parallel()
	sess := &domain.Session{}
	verifiedAt := time.Date(2024, 2, 3, 4, 5, 6, 0, time.UTC)

	registration := domain.SetAuthFactorPasskeyRegistration(verifiedAt)
	registration.UserID = "user-1"
	registration.UserVerified = true
	registration.CredentialID = domain.EncodePasskeyCredentialID([]byte("cred-1"))
	session.AppendFactor(sess, registration)

	require.Len(t, sess.Factors, 1)
	passkey, ok := sess.Factors[0].(*domain.AuthFactorPasskey)
	require.True(t, ok, "an enrollment factor must land on the session as a passkey factor")
	assert.Equal(t, "user-1", passkey.UserID)
	assert.True(t, passkey.UserVerified)
	assert.Equal(t, []byte("cred-1"), passkey.CredentialID)
	assert.Equal(t, verifiedAt, passkey.GetLastVerifiedAt())

	// A later login factor replaces the enrollment in the same class slot.
	login := domain.SetAuthFactorPasskey(verifiedAt.Add(time.Hour))
	session.AppendFactor(sess, login)
	require.Len(t, sess.Factors, 1)
	assert.Same(t, login, sess.Factors[0])
}

func TestDecodeAuthChecks(t *testing.T) {
	t.Parallel()
	verified := time.Date(2024, 2, 3, 4, 5, 6, 0, time.UTC)
	payload := json.RawMessage(`{"UserID":"u-1"}`)
	checks, err := session.DecodeAuthChecks(
		domain.AuthCheckTypeUser,
		"chk-1",
		time.Time{},
		time.Time{},
		verified,
		0,
		nil,
		payload,
	)
	require.NoError(t, err)
	require.Len(t, checks, 1)
	require.IsType(t, &domain.AuthFactorUser{}, checks[0])
	userFactor := checks[0].(*domain.AuthFactorUser)
	assert.Equal(t, "u-1", userFactor.UserID)

	_, err = session.DecodeAuthChecks(domain.AuthCheckType(255), "x", time.Time{}, time.Time{}, time.Time{}, 0, nil, nil)
	require.Error(t, err)
}

// TestDecodeAuthChecks_SSOCallback covers the three shapes an sso_callback row
// can have. The arm is mandatory: the switch's default errors, so without it
// every attempt read fails once one of these rows exists.
func TestDecodeAuthChecks_SSOCallback(t *testing.T) {
	t.Parallel()
	issuedAt := time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC)
	pendingPayload := json.RawMessage(`{"provider_slug":"google","connection_revision_id":"connrev_1","binding_nonce_hash":"bnhash","encrypted_pkce_verifier":"ct","oidc_nonce":"onplain","return_target":"/home"}`)
	resultPayload := json.RawMessage(`{"subject":"sub-1","connection_revision_id":"connrev_1","claims":{"email":"alice@example.com"},"verified":{"email":true,"phone":false}}`)

	decode := func(t *testing.T, lastChallengedAt time.Time, challenge, factor json.RawMessage) *domain.SSOCallbackCheck {
		t.Helper()
		checks, err := session.DecodeAuthChecks(
			domain.AuthCheckTypeSSOCallback, "statehash",
			lastChallengedAt, time.Time{}, time.Time{}, 0,
			challenge, factor,
		)
		require.NoError(t, err)
		require.Len(t, checks, 1)
		_, isFactor := checks[0].(domain.AuthFactor)
		assert.False(t, isFactor, "an SSO state record must never decode as a verified factor")
		ssoCheck, ok := checks[0].(*domain.SSOCallbackCheck)
		require.True(t, ok)
		assert.Equal(t, "statehash", ssoCheck.ID)
		return ssoCheck
	}

	t.Run("pending", func(t *testing.T) {
		ssoCheck := decode(t, issuedAt, pendingPayload, nil)
		assert.Equal(t, issuedAt, ssoCheck.IssuedAt)
		require.NotNil(t, ssoCheck.Pending)
		assert.Equal(t, "google", ssoCheck.Pending.ProviderSlug)
		assert.Equal(t, "bnhash", ssoCheck.Pending.BindingNonceHash)
		assert.Equal(t, "onplain", ssoCheck.Pending.OIDCNonce)
		assert.Equal(t, "ct", ssoCheck.Pending.EncryptedPKCEVerifier)
		assert.Equal(t, "/home", ssoCheck.Pending.ReturnTarget)
		assert.Nil(t, ssoCheck.Result)
	})

	t.Run("consumed without result", func(t *testing.T) {
		ssoCheck := decode(t, time.Time{}, nil, nil)
		assert.True(t, ssoCheck.IssuedAt.IsZero())
		assert.Nil(t, ssoCheck.Pending)
		assert.Nil(t, ssoCheck.Result)
	})

	t.Run("consumed with result", func(t *testing.T) {
		ssoCheck := decode(t, time.Time{}, nil, resultPayload)
		assert.Nil(t, ssoCheck.Pending)
		require.NotNil(t, ssoCheck.Result)
		assert.Equal(t, "sub-1", ssoCheck.Result.Subject)
		assert.Equal(t, "connrev_1", ssoCheck.Result.ConnectionRevisionID)
		assert.Equal(t, "alice@example.com", ssoCheck.Result.Claims["email"])
		assert.Equal(t, map[string]bool{"email": true, "phone": false}, ssoCheck.Result.Verified)
	})
}
