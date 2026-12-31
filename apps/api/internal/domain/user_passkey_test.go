package domain_test

import (
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/descope/virtualwebauthn"
	"github.com/ianlancetaylor/jsonschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/domain"
)

const (
	testRPID    = "example.com"
	testOrigin  = "https://example.com"
	testUserID  = "user-1"
	testProject = "proj-1"
)

// passkeyTestSetup wires a virtual authenticator holding a single credential and the matching
// stored domain.UserPasskey, so tests can drive a real challenge -> signed assertion -> verify
// round-trip against the go-webauthn library.
type passkeyTestSetup struct {
	rp      virtualwebauthn.RelyingParty
	auth    virtualwebauthn.Authenticator
	cred    virtualwebauthn.Credential
	passkey *domain.UserPasskey
	origins []url.URL
}

func newPasskeyTestSetup(t *testing.T) passkeyTestSetup {
	t.Helper()

	rp := virtualwebauthn.RelyingParty{ID: testRPID, Name: "Example", Origin: testOrigin}
	auth := virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{
		UserHandle: []byte(testUserID),
	})
	cred := virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
	// Counter is the sign count reported by the authenticator in the signed assertion. Keeping
	// the stored count below it (0) avoids a clone warning and lets us assert the new value.
	cred.Counter = 1
	auth.AddCredential(cred)

	origin, err := url.Parse(testOrigin)
	require.NoError(t, err)

	passkey := &domain.UserPasskey{
		ProjectID:    testProject,
		UserID:       testUserID,
		CredentialID: string(cred.ID),
		PublicKey:    cred.Key.AttestationData(),
		AAGUID:       auth.Aaguid[:],
		SignCount:    0,
	}

	return passkeyTestSetup{
		rp:      rp,
		auth:    auth,
		cred:    cred,
		passkey: passkey,
		origins: []url.URL{*origin},
	}
}

// assertionFor builds a signed assertion response for the given challenge, as a real client
// authenticator would produce after the browser is handed the challenge.
func (s passkeyTestSetup) assertionFor(t *testing.T, challenge *domain.PasskeyChallenge) []byte {
	t.Helper()

	rawChallenge, err := base64.RawURLEncoding.DecodeString(challenge.Challenge)
	require.NoError(t, err)

	allowed := make([]string, 0, len(challenge.AllowedCredentialIDs))
	for _, id := range challenge.AllowedCredentialIDs {
		allowed = append(allowed, base64.RawURLEncoding.EncodeToString(id))
	}

	opts := virtualwebauthn.AssertionOptions{
		Challenge:        rawChallenge,
		RelyingPartyID:   challenge.RPID,
		AllowCredentials: allowed,
	}
	return []byte(virtualwebauthn.CreateAssertionResponse(s.rp, s.auth, s.cred, opts))
}

func TestCreatePasskeyChallenge(t *testing.T) {
	t.Run("identified login populates the challenge", func(t *testing.T) {
		s := newPasskeyTestSetup(t)

		challenge, err := domain.CreatePasskeyChallenge(testUserID, []*domain.UserPasskey{s.passkey}, "preferred", testRPID, s.origins)
		require.NoError(t, err)

		assert.NotEmpty(t, challenge.Challenge)
		assert.Equal(t, testRPID, challenge.RPID)
		assert.Equal(t, s.origins, challenge.RPOrigins)
		assert.Equal(t, "preferred", challenge.UserVerification)
		require.Len(t, challenge.AllowedCredentialIDs, 1)
		assert.Equal(t, s.cred.ID, challenge.AllowedCredentialIDs[0])
		assert.Equal(t, []byte(testUserID), challenge.UserID)
	})

	t.Run("discoverable login has no allowed credentials", func(t *testing.T) {
		s := newPasskeyTestSetup(t)

		challenge, err := domain.CreatePasskeyChallenge("", nil, "", testRPID, s.origins)
		require.NoError(t, err)

		assert.NotEmpty(t, challenge.Challenge)
		assert.Empty(t, challenge.AllowedCredentialIDs)
	})
}

func TestVerifyPasskeyChallenge(t *testing.T) {
	t.Run("verifies a valid assertion", func(t *testing.T) {
		s := newPasskeyTestSetup(t)

		challenge, err := domain.CreatePasskeyChallenge(testUserID, []*domain.UserPasskey{s.passkey}, "preferred", testRPID, s.origins)
		require.NoError(t, err)

		assertion := s.assertionFor(t, challenge)
		verification, err := domain.VerifyPasskeyChallenge(challenge, assertion, testUserID, []*domain.UserPasskey{s.passkey}, nil)
		require.NoError(t, err)

		assert.Equal(t, s.cred.ID, verification.CredentialID)
		assert.Equal(t, uint32(1), verification.SignCount)
		assert.True(t, verification.UserVerified)
		assert.Equal(t, testUserID, verification.UserID, "identified login must carry the known user")
	})

	t.Run("verifies a discoverable (usernameless) assertion", func(t *testing.T) {
		s := newPasskeyTestSetup(t)

		// No user is identified up front: the challenge is issued discoverable and the user is
		// resolved from the authenticator's user handle during verification.
		challenge, err := domain.CreatePasskeyChallenge("", nil, "", testRPID, s.origins)
		require.NoError(t, err)

		assertion := s.assertionFor(t, challenge)
		lookupCalls := 0
		lookup := func(userHandle string) ([]*domain.UserPasskey, error) {
			lookupCalls++
			assert.Equal(t, testUserID, userHandle, "user handle should resolve to the credential's user")
			return []*domain.UserPasskey{s.passkey}, nil
		}

		verification, err := domain.VerifyPasskeyChallenge(challenge, assertion, "", nil, lookup)
		require.NoError(t, err)

		assert.Equal(t, 1, lookupCalls, "discoverable login must resolve the user via the lookup")
		assert.Equal(t, s.cred.ID, verification.CredentialID)
		assert.Equal(t, testUserID, verification.UserID)
		assert.True(t, verification.UserVerified)
	})

	// A failing lookup is a server fault, not a rejected assertion: it comes
	// back as a domain error, which an invalid proof never is, for a
	// usernameless login and for an identified user alike.
	t.Run("discoverable login returns the user lookup error as a server fault", func(t *testing.T) {
		for name, identified := range map[string]string{"usernameless": "", "identified user": testUserID} {
			t.Run(name, func(t *testing.T) {
				s := newPasskeyTestSetup(t)

				challenge, err := domain.CreatePasskeyChallenge("", nil, "", testRPID, s.origins)
				require.NoError(t, err)

				assertion := s.assertionFor(t, challenge)
				lookupErr := errors.New("user lookup failed")
				lookup := func(string) ([]*domain.UserPasskey, error) {
					return nil, lookupErr
				}

				_, err = domain.VerifyPasskeyChallenge(challenge, assertion, identified, nil, lookup)
				assert.ErrorIs(t, err, domain.ErrInternal(nil))
				assert.ErrorIs(t, err, lookupErr)
				assert.True(t, domain.IsServerFault(err))
			})
		}
	})

	// A lookup's answer that is no server fault, such as a not-found for the
	// user handle, must not reach the caller: it would tell existing user IDs
	// from unknown ones.
	t.Run("discoverable login turns a lookup's other domain error into a server fault", func(t *testing.T) {
		s := newPasskeyTestSetup(t)

		challenge, err := domain.CreatePasskeyChallenge("", nil, "", testRPID, s.origins)
		require.NoError(t, err)

		assertion := s.assertionFor(t, challenge)
		lookup := func(string) ([]*domain.UserPasskey, error) {
			return nil, domain.ErrAuthAttemptNotFound()
		}

		_, err = domain.VerifyPasskeyChallenge(challenge, assertion, "", nil, lookup)
		// The answer is the outermost code; the lookup's error stays only as
		// the cause, for the log.
		outer, ok := errors.AsType[domain.Error](err)
		require.True(t, ok, "expected a domain error, got %v", err)
		assert.Equal(t, domain.ErrInternal(nil).Code, outer.Code)
		assert.True(t, domain.IsServerFault(err))
	})

	t.Run("discoverable login keeps a lookup's server fault", func(t *testing.T) {
		s := newPasskeyTestSetup(t)

		challenge, err := domain.CreatePasskeyChallenge("", nil, "", testRPID, s.origins)
		require.NoError(t, err)

		assertion := s.assertionFor(t, challenge)
		lookup := func(string) ([]*domain.UserPasskey, error) {
			return nil, domain.ErrUnavailable()
		}

		_, err = domain.VerifyPasskeyChallenge(challenge, assertion, "", nil, lookup)
		assert.ErrorIs(t, err, domain.ErrUnavailable())
	})

	// The user handle comes from the client before any signature check. One
	// that cannot be a stored user ID is a rejected proof, never a lookup (whose
	// database failure would read as a server fault).
	t.Run("discoverable login rejects a user handle that names no user", func(t *testing.T) {
		for name, handle := range map[string][]byte{
			"nul byte":     []byte("user\x00-1"),
			"invalid utf8": {0xff, 0xfe, 'a'},
		} {
			t.Run(name, func(t *testing.T) {
				s := newPasskeyTestSetup(t)
				s.auth.Options.UserHandle = handle

				challenge, err := domain.CreatePasskeyChallenge("", nil, "", testRPID, s.origins)
				require.NoError(t, err)

				assertion := s.assertionFor(t, challenge)
				_, err = domain.VerifyPasskeyChallenge(challenge, assertion, "", nil, func(string) ([]*domain.UserPasskey, error) {
					t.Fatal("a handle that names no user must not be looked up")
					return nil, nil
				})
				assert.ErrorIs(t, err, domain.ErrPasskeyUserHandleInvalid)
				_, isDomain := errors.AsType[domain.Error](err)
				assert.False(t, isDomain, "a rejected handle must not read as a server fault: %v", err)
			})
		}
	})

	t.Run("an invalid assertion is not a domain error", func(t *testing.T) {
		s := newPasskeyTestSetup(t)

		challenge, err := domain.CreatePasskeyChallenge("", nil, "", testRPID, s.origins)
		require.NoError(t, err)

		other := newPasskeyTestSetup(t)
		assertion := s.assertionFor(t, challenge)
		lookup := func(string) ([]*domain.UserPasskey, error) {
			// The stored key is another credential's: the signature fails.
			return []*domain.UserPasskey{other.passkey}, nil
		}

		_, err = domain.VerifyPasskeyChallenge(challenge, assertion, "", nil, lookup)
		require.Error(t, err)
		_, isDomain := errors.AsType[domain.Error](err)
		assert.False(t, isDomain, "a rejected assertion must stay distinguishable from a server fault: %v", err)
	})

	// A challenge issued before a completed check lists no credentials even
	// though the attempt identified a user; only that user's passkey passes.
	t.Run("discoverable challenge with an identified user accepts that user's passkey", func(t *testing.T) {
		s := newPasskeyTestSetup(t)

		challenge, err := domain.CreatePasskeyChallenge("", nil, "", testRPID, s.origins)
		require.NoError(t, err)
		require.False(t, challenge.IsIdentified())

		assertion := s.assertionFor(t, challenge)
		lookup := func(userHandle string) ([]*domain.UserPasskey, error) {
			assert.Equal(t, testUserID, userHandle)
			return []*domain.UserPasskey{s.passkey}, nil
		}

		verification, err := domain.VerifyPasskeyChallenge(challenge, assertion, testUserID, nil, lookup)
		require.NoError(t, err)
		assert.Equal(t, testUserID, verification.UserID)
		assert.Equal(t, s.cred.ID, verification.CredentialID)
	})

	t.Run("discoverable challenge with an identified user refuses another user's passkey", func(t *testing.T) {
		s := newPasskeyTestSetup(t)

		challenge, err := domain.CreatePasskeyChallenge("", nil, "", testRPID, s.origins)
		require.NoError(t, err)

		assertion := s.assertionFor(t, challenge)
		lookup := func(string) ([]*domain.UserPasskey, error) {
			return []*domain.UserPasskey{s.passkey}, nil
		}

		// The same assertion is valid for a usernameless login.
		_, err = domain.VerifyPasskeyChallenge(challenge, assertion, "", nil, lookup)
		require.NoError(t, err)

		// On an attempt that identified someone else it is not, and the
		// other user's passkeys are never read.
		_, err = domain.VerifyPasskeyChallenge(challenge, assertion, "user-2", nil, func(string) ([]*domain.UserPasskey, error) {
			t.Fatal("passkeys of the asserted user must not be read")
			return nil, nil
		})
		assert.ErrorIs(t, err, domain.ErrPasskeyOtherUser)
	})

	t.Run("identified challenge refuses a different identified user", func(t *testing.T) {
		s := newPasskeyTestSetup(t)

		challenge, err := domain.CreatePasskeyChallenge(testUserID, []*domain.UserPasskey{s.passkey}, "preferred", testRPID, s.origins)
		require.NoError(t, err)
		require.True(t, challenge.IsIdentified())

		assertion := s.assertionFor(t, challenge)
		_, err = domain.VerifyPasskeyChallenge(challenge, assertion, "user-2", []*domain.UserPasskey{s.passkey}, nil)
		assert.Error(t, err)
	})

	t.Run("rejects garbage assertion bytes", func(t *testing.T) {
		s := newPasskeyTestSetup(t)

		challenge, err := domain.CreatePasskeyChallenge(testUserID, []*domain.UserPasskey{s.passkey}, "preferred", testRPID, s.origins)
		require.NoError(t, err)

		_, err = domain.VerifyPasskeyChallenge(challenge, []byte("not-a-valid-assertion"), testUserID, []*domain.UserPasskey{s.passkey}, nil)
		assert.Error(t, err)
	})

	t.Run("rejects assertion with mismatched origin", func(t *testing.T) {
		s := newPasskeyTestSetup(t)

		challenge, err := domain.CreatePasskeyChallenge(testUserID, []*domain.UserPasskey{s.passkey}, "preferred", testRPID, s.origins)
		require.NoError(t, err)

		// Sign the assertion against a different origin than the one the challenge was issued for.
		s.rp.Origin = "https://attacker.example"
		assertion := s.assertionFor(t, challenge)

		_, err = domain.VerifyPasskeyChallenge(challenge, assertion, testUserID, []*domain.UserPasskey{s.passkey}, nil)
		assert.Error(t, err)
	})
}

func TestPasskeyCredentialName(t *testing.T) {
	tests := []struct {
		name           string
		transports     []string
		backupEligible bool
		want           string
	}{
		{
			name:           "roaming transport is a security key",
			transports:     []string{"usb", "nfc"},
			backupEligible: true,
			want:           domain.PasskeyNameSecurityKey,
		},
		{
			name:           "backup-eligible credential syncs",
			transports:     []string{"internal", "hybrid"},
			backupEligible: true,
			want:           domain.PasskeyNameSynced,
		},
		{
			name:       "platform credential without backup is device-bound",
			transports: []string{"internal"},
			want:       domain.PasskeyNameDeviceBound,
		},
		{
			name: "no transports reported still yields a name",
			want: domain.PasskeyNameDeviceBound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, domain.GeneratePasskeyCredentialName(tt.transports, tt.backupEligible))
		})
	}
}

func TestPasskeyUserVerificationUnderMFA(t *testing.T) {
	t.Parallel()

	schema := func(authMethods string) *jsonschema.Schema {
		return mustUnmarshal[jsonschema.Schema](t, `{"type": "object", "x-auth-methods": `+authMethods+`}`)
	}
	withPassword := schema(`{"password": {"enabled": true}, "passkey": {"enabled": true}}`)
	withoutPassword := schema(`{"passkey": {"enabled": true}}`)
	ssoWithoutPassword := schema(`{"sso": {"enabled": true}, "passkey": {"enabled": true}}`)

	tests := []struct {
		name      string
		requested string
		document  *jsonschema.Schema
		want      string
	}{
		{name: "rows 1 and 4: preferred with password stays preferred", requested: "preferred", document: withPassword, want: "preferred"},
		{name: "row 2: flow, schema without password", requested: "preferred", document: withoutPassword, want: "required"},
		{name: "row 3: discouraged with password becomes preferred", requested: "discouraged", document: withPassword, want: "preferred"},
		{name: "row 4: no value with password becomes preferred", requested: "", document: withPassword, want: "preferred"},
		{name: "row 5: required with password stays required", requested: "required", document: withPassword, want: "required"},
		{name: "row 6: discouraged without password becomes required", requested: "discouraged", document: withoutPassword, want: "required"},
		{name: "row 6: no value without password becomes required", requested: "", document: withoutPassword, want: "required"},
		{name: "sso and passkey without password is required", requested: "discouraged", document: ssoWithoutPassword, want: "required"},
		{name: "unknown schema: discouraged becomes preferred", requested: "discouraged", want: "preferred"},
		{name: "unknown schema: no value becomes preferred", requested: "", want: "preferred"},
		{name: "unknown schema: required stays required", requested: "required", want: "required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := domain.PasskeyUserVerificationUnderMFA(tt.requested, tt.document)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// A passkey's name is not blank once its surrounding spaces are gone, has no
// control character or bidirectional control, and is at most 200 characters.
func TestNormalizePasskeyName(t *testing.T) {
	t.Parallel()

	name, err := domain.NormalizePasskeyName("  Work laptop  ")
	require.NoError(t, err)
	assert.Equal(t, "Work laptop", name)

	longest := strings.Repeat("é", 200)
	name, err = domain.NormalizePasskeyName(" " + longest + " ")
	require.NoError(t, err)
	assert.Equal(t, longest, name)

	_, err = domain.NormalizePasskeyName(longest + "é")
	require.ErrorIs(t, err, domain.ErrRequestInvalid())

	family := "\U0001F468\u200D\U0001F469\u200D\U0001F467"
	england := "\U0001F3F4\U000E0067\U000E0062\U000E0065\U000E006E\U000E0067\U000E007F"
	for _, accepted := range []string{family, england} {
		name, err := domain.NormalizePasskeyName(accepted)
		require.NoError(t, err, "%q", accepted)
		assert.Equal(t, accepted, name)
	}

	for _, refused := range []string{"", "   ", "\t\n", "Work\x00laptop", "Work\nlaptop", "\u200b", " \u200b\ufeff ", "\u202e", "Work\u202elaptop", "Work\u2066laptop", "\u3164", "\ufe0f"} {
		_, err := domain.NormalizePasskeyName(refused)
		assert.ErrorIs(t, err, domain.ErrRequestInvalid(), "%q", refused)
	}
}
