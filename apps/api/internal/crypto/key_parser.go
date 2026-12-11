package crypto

import (
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"fmt"
	"strings"

	"github.com/go-jose/go-jose/v4"
	"golang.org/x/crypto/ssh"
)

func ParseRSAKey(s string) (*rsa.PrivateKey, error) {
	key, pemErr := ParsePrivatePEMKey(s)
	if pemErr == nil {
		return key, nil
	}

	key, jwkErr := ParsePrivateJWK(s)
	if jwkErr == nil {
		return key, nil
	}

	return nil, fmt.Errorf("failed to parse private key: %w", errors.Join(pemErr, jwkErr))
}

func ParsePrivatePEMKey(s string) (*rsa.PrivateKey, error) {
	key, err := ssh.ParseRawPrivateKey([]byte(s))
	if err != nil {
		return nil, fmt.Errorf("failed to parse private key: %w", err)
	}

	rsakey, ok := key.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("key is not an RSA private key; only RSA keys are supported")
	}

	return rsakey, nil
}

func ParsePrivateJWK(s string) (*rsa.PrivateKey, error) {
	var jwk jose.JSONWebKey
	if err := jwk.UnmarshalJSON([]byte(s)); err != nil {
		return nil, fmt.Errorf("failed to parse JWK: %w", err)
	}

	rsakey, ok := jwk.Key.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("key is no rsa key. only rsa keys are supported")
	}

	return rsakey, nil
}

// AESMasterKeySize is the size in bytes of an AES-256 master key.
const AESMasterKeySize = 32

// MasterKeyMaterial is a parsed master key. Exactly one field is set: AES for
// an AES-256 key, the default, or RSA for a legacy RSA key, which is read so a
// deployment can rotate away from it.
type MasterKeyMaterial struct {
	AES []byte
	RSA *rsa.PrivateKey
}

// ParseMasterKey parses a master key: a symmetric JWK (`"kty":"oct"`) holding
// 32 bytes for AES-256, or a legacy RSA private key as PEM or as a private JWK.
func ParseMasterKey(s string) (MasterKeyMaterial, error) {
	trimmed := strings.TrimSpace(s)
	if strings.HasPrefix(trimmed, "{") {
		var jwk jose.JSONWebKey
		if err := jwk.UnmarshalJSON([]byte(trimmed)); err != nil {
			return MasterKeyMaterial{}, fmt.Errorf("failed to parse master key JWK: %w", err)
		}
		switch key := jwk.Key.(type) {
		case []byte:
			// A symmetric JWK says what it is for: refuse one made for
			// something else (an HMAC signing secret, a 128-bit key wrap)
			// rather than wrap every project key with it.
			if jwk.Algorithm != "" && jwk.Algorithm != string(jose.A256KW) {
				return MasterKeyMaterial{}, fmt.Errorf("an AES master key JWK must have alg %q, got %q", jose.A256KW, jwk.Algorithm)
			}
			if jwk.Use != "" && jwk.Use != "enc" {
				return MasterKeyMaterial{}, fmt.Errorf("an AES master key JWK must have use %q, got %q", "enc", jwk.Use)
			}
			if len(key) != AESMasterKeySize {
				return MasterKeyMaterial{}, fmt.Errorf("an AES master key must be %d bytes (AES-256), got %d", AESMasterKeySize, len(key))
			}
			return MasterKeyMaterial{AES: key}, nil
		case *rsa.PrivateKey:
			return MasterKeyMaterial{RSA: key}, nil
		default:
			return MasterKeyMaterial{}, fmt.Errorf("master key JWK must be a symmetric (oct) AES-256 key or an RSA private key, got %T", jwk.Key)
		}
	}

	key, err := ParsePrivatePEMKey(s)
	if err != nil {
		return MasterKeyMaterial{}, fmt.Errorf("master key is neither an AES-256 JWK nor an RSA private key: %w", err)
	}
	return MasterKeyMaterial{RSA: key}, nil
}

// NewAESMasterKeyJWK returns a new random AES-256 master key as a symmetric
// JWK, the format [ParseMasterKey] reads.
func NewAESMasterKeyJWK() ([]byte, error) {
	key := make([]byte, AESMasterKeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("failed to generate AES master key: %w", err)
	}
	return jose.JSONWebKey{Key: key, Algorithm: string(jose.A256KW), Use: "enc"}.MarshalJSON()
}
