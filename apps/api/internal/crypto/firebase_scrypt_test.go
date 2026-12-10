package crypto

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/passwap/verifier"
)

// The example from Firebase's own scrypt tool, https://github.com/firebase/scrypt.
const (
	firebaseSignerKey     = "jxspr8Ki0RYycVU8zykbdLGjFQ3McFUH0uiiTvC8pVMXAn210wjLNmdZJzxUECKbm0QsEmYUSDzZvpjeJ9WmXA=="
	firebaseSaltSeparator = "Bw=="
	firebaseSalt          = "42xEC+ixf3L2lw=="
	firebaseHash          = "lSrfV15cpx95/sZS2W9c9Kp6i/LVgQNDNC/qzrCnh1SAyZvqmZqAjTdn3aoItz+VHjoZilo78198JAdRuid5lQ=="
	firebasePassword      = "user1password"
	firebaseEncoded       = "$firebase-scrypt$mem_cost=14,rounds=8$" + firebaseSignerKey + "$" + firebaseSaltSeparator + "$" + firebaseSalt + "$" + firebaseHash
)

var firebaseTestLimits = ScryptLimitsConfig{MinLN: 12, MaxLN: 20, MinR: 8, MaxR: 8, MinP: 1, MaxP: 4}

func TestFirebaseScrypt_Verify(t *testing.T) {
	v := firebaseScryptVerifier{limits: firebaseTestLimits}

	got, err := v.Verify(firebaseEncoded, firebasePassword)
	require.NoError(t, err)
	assert.Equal(t, verifier.OK, got)

	got, err = v.Verify(firebaseEncoded, "wrong")
	require.NoError(t, err)
	assert.Equal(t, verifier.Fail, got)

	got, err = v.Verify("$2a$10$abc", firebasePassword)
	require.NoError(t, err)
	assert.Equal(t, verifier.Skip, got)
}

func TestFirebaseScrypt_Validate(t *testing.T) {
	v := firebaseScryptVerifier{limits: firebaseTestLimits}
	tests := []struct {
		name    string
		encoded string
		want    verifier.Result
		bounds  bool
	}{
		{"valid", firebaseEncoded, verifier.OK, false},
		{"other format", "$2a$10$abc", verifier.Skip, false},
		{"mem_cost below the limits", "$firebase-scrypt$mem_cost=10,rounds=8$a2V5$Bw==$c2FsdA==$aGFzaA==", verifier.Fail, true},
		{"rounds above the limits", "$firebase-scrypt$mem_cost=14,rounds=16$a2V5$Bw==$c2FsdA==$aGFzaA==", verifier.Fail, true},
		{"missing part", "$firebase-scrypt$mem_cost=14,rounds=8$a2V5$Bw==$c2FsdA==", verifier.Fail, false},
		{"unknown parameter", "$firebase-scrypt$mem_cost=14,rounds=8,p=2$a2V5$Bw==$c2FsdA==$aGFzaA==", verifier.Fail, false},
		{"not base64", "$firebase-scrypt$mem_cost=14,rounds=8$!!$Bw==$c2FsdA==$aGFzaA==", verifier.Fail, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := v.Validate(tt.encoded)
			assert.Equal(t, tt.want, got)
			if tt.want == verifier.Fail {
				require.Error(t, err)
				_, isBounds := err.(*verifier.BoundsError)
				assert.Equal(t, tt.bounds, isBounds)
			}
		})
	}
}

// Through the configured hasher: a Firebase hash verifies, is rehashed with
// the project's method, and counts as scrypt memory in the limiter.
func TestFirebaseScrypt_ThroughHasher(t *testing.T) {
	cfg := HashConfig{
		Verifiers: []HashName{HashNameFirebaseScrypt},
		Hasher:    HasherConfig{Algorithm: HashNameBcrypt, Params: map[string]any{"cost": 10}},
		Limits: HashLimitsConfig{
			Scrypt: firebaseTestLimits,
			Bcrypt: BcryptLimitsConfig{MinCost: 10, MaxCost: 12},
		},
	}
	h, err := cfg.NewHasher()
	require.NoError(t, err)
	require.NoError(t, h.ValidateHash(firebaseEncoded))
	assert.True(t, h.EncodingSupported(firebaseEncoded))

	updated, err := h.VerifyAndRehash(t.Context(), firebaseEncoded, firebasePassword)
	require.NoError(t, err)
	assert.NotEmpty(t, updated, "a Firebase hash is moved to the project's method")
	require.NoError(t, h.VerifyHash(t.Context(), updated, firebasePassword))

	assert.ErrorIs(t, h.VerifyHash(t.Context(), firebaseEncoded, "wrong"), ErrHashMismatch)
	assert.Equal(t, scryptMemory(14, 8), encodedMemory(firebaseEncoded, cfg.Limits))
}
