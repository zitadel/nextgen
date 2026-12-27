package credential

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"errors"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/fail"
)

// MinSecretLength is the shortest secret that seals.
const MinSecretLength = 32

const (
	sealVersion = 1
	sealInfo    = "zitadel/v1/"
)

var errSealed = errors.New("value cannot be opened")

// ZitadelSealer encrypts with the configured secrets. The first secret
// encrypts and all of them decrypt. The format is equal in all libraries:
//
//	base64url(0x01 || nonce[12] || AES-256-GCM(plain, aad = purpose))
//	key = HKDF-SHA256(secret, no salt, info = "zitadel/v1/" + purpose, 32 bytes)
type ZitadelSealer struct{ secrets []ZitadelSecret }

// NewSealer needs at least one secret of 32 bytes or more.
func NewSealer(secrets []ZitadelSecret) (ZitadelSealer, error) {
	if len(secrets) == 0 {
		return ZitadelSealer{}, fail.ConfigInvalid("secrets")
	}
	for _, s := range secrets {
		if len(s.value) < MinSecretLength {
			return ZitadelSealer{}, fail.ConfigInvalid("secrets")
		}
	}
	return ZitadelSealer{secrets: append([]ZitadelSecret(nil), secrets...)}, nil
}

// IsZero reports whether the sealer has no secret.
func (s ZitadelSealer) IsZero() bool { return len(s.secrets) == 0 }

func gcm(secret ZitadelSecret, purpose string) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, []byte(secret.value), nil, sealInfo+purpose, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// Seal encrypts plain for one purpose.
func (s ZitadelSealer) Seal(purpose string, plain []byte) (string, error) {
	if s.IsZero() {
		return "", fail.ConfigInvalid("secrets")
	}
	aead, err := gcm(s.secrets[0], purpose)
	if err != nil {
		return "", fail.ConfigInvalid("secrets", failure.Cause(err))
	}
	out := aead.Seal([]byte{sealVersion}, nil, plain, []byte(purpose))
	return base64.RawURLEncoding.EncodeToString(out), nil
}

// Open decrypts a value that was sealed for the same purpose.
func (s ZitadelSealer) Open(purpose, value string) ([]byte, error) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(raw) < 2 || raw[0] != sealVersion {
		return nil, errSealed
	}
	for _, secret := range s.secrets {
		aead, err := gcm(secret, purpose)
		if err != nil {
			return nil, err
		}
		if plain, err := aead.Open(nil, nil, raw[1:], []byte(purpose)); err == nil {
			return plain, nil
		}
	}
	return nil, errSealed
}
