// Package jose signs, checks and opens signed and encrypted tokens.
package jose

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"maps"
	"math/big"
	"os"
	"strings"
	"time"

	gojose "github.com/go-jose/go-jose/v4"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/fail"
)

// The names of the standard algorithms.
const (
	RS256 = "RS256"
	PS256 = "PS256"
	ES256 = "ES256"
	ES384 = "ES384"
	EdDSA = "EdDSA"
)

// ZitadelPublicKey is one public key with its algorithm and key ID.
type ZitadelPublicKey struct {
	Key crypto.PublicKey
	// Algorithm can be empty for a published key that names none.
	Algorithm string
	KeyID     identifier.ZitadelKeyID
}

// ZitadelSigner signs bytes, also with a key in an external key service.
type ZitadelSigner interface {
	// Sign returns the raw JWS signature of the payload.
	Sign(ctx context.Context, payload []byte) ([]byte, error)
	PublicKey() ZitadelPublicKey
}

// ZitadelAlgorithm is one signature type.
type ZitadelAlgorithm interface {
	Name() string
	Verify(key ZitadelPublicKey, data, signature []byte) error
}

type standard struct {
	name  string
	hash  crypto.Hash
	curve elliptic.Curve
}

func (s standard) Name() string { return s.name }

var errSignature = errors.New("signature does not match")

// minRSABits is the smallest RSA key that is accepted (RFC 8725).
const minRSABits = 2048

func (s standard) Verify(key ZitadelPublicKey, data, signature []byte) error {
	if key.Algorithm != "" && key.Algorithm != s.name {
		return errSignature
	}
	var digest []byte
	if s.hash != 0 {
		h := s.hash.New()
		h.Write(data)
		digest = h.Sum(nil)
	}
	switch public := key.Key.(type) {
	case *rsa.PublicKey:
		if public.N.BitLen() < minRSABits {
			return errSignature
		}
		switch s.name {
		case RS256:
			return rsa.VerifyPKCS1v15(public, s.hash, digest, signature)
		case PS256:
			return rsa.VerifyPSS(public, s.hash, digest, signature, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
		}
	case *ecdsa.PublicKey:
		if s.curve == nil || public.Curve != s.curve {
			return errSignature
		}
		size := (s.curve.Params().BitSize + 7) / 8
		if len(signature) != 2*size {
			return errSignature
		}
		r := new(big.Int).SetBytes(signature[:size])
		v := new(big.Int).SetBytes(signature[size:])
		if ecdsa.Verify(public, digest, r, v) {
			return nil
		}
	case ed25519.PublicKey:
		if s.name == EdDSA && ed25519.Verify(public, data, signature) {
			return nil
		}
	}
	return errSignature
}

// ZitadelStandardAlgorithms is the list of RS256, PS256, ES256, ES384 and EdDSA.
type ZitadelStandardAlgorithms []ZitadelAlgorithm

// StandardAlgorithms returns a new list of the standard algorithms.
func StandardAlgorithms() ZitadelStandardAlgorithms {
	return ZitadelStandardAlgorithms{
		standard{name: RS256, hash: crypto.SHA256},
		standard{name: PS256, hash: crypto.SHA256},
		standard{name: ES256, hash: crypto.SHA256, curve: elliptic.P256()},
		standard{name: ES384, hash: crypto.SHA384, curve: elliptic.P384()},
		standard{name: EdDSA},
	}
}

// Find returns the algorithm with the name.
func (a ZitadelStandardAlgorithms) Find(name string) (ZitadelAlgorithm, bool) {
	for _, alg := range a {
		if alg.Name() == name {
			return alg, true
		}
	}
	return nil, false
}

type cryptoSigner struct {
	signer crypto.Signer
	public ZitadelPublicKey
}

// FromCryptoSigner wraps a crypto.Signer, such as a key of a cloud key service.
func FromCryptoSigner(s crypto.Signer, alg string, keyID identifier.ZitadelKeyID) (ZitadelSigner, error) {
	ok := false
	switch public := s.Public().(type) {
	case *rsa.PublicKey:
		ok = (alg == RS256 || alg == PS256) && public.N.BitLen() >= minRSABits
	case *ecdsa.PublicKey:
		ok = alg == ES256 && public.Curve == elliptic.P256() || alg == ES384 && public.Curve == elliptic.P384()
	case ed25519.PublicKey:
		ok = alg == EdDSA
	}
	if !ok {
		return nil, fail.ConfigInvalid("algorithm")
	}
	return cryptoSigner{signer: s, public: ZitadelPublicKey{Key: s.Public(), Algorithm: alg, KeyID: keyID}}, nil
}

func (c cryptoSigner) PublicKey() ZitadelPublicKey { return c.public }

func (c cryptoSigner) Sign(_ context.Context, payload []byte) ([]byte, error) {
	var opts crypto.SignerOpts = crypto.SHA256
	switch c.public.Algorithm {
	case EdDSA:
		opts = crypto.Hash(0)
	case ES384:
		opts = crypto.SHA384
	case PS256:
		opts = &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA256}
	}
	digest := payload
	if h := opts.HashFunc(); h != 0 {
		w := h.New()
		w.Write(payload)
		digest = w.Sum(nil)
	}
	signature, err := c.signer.Sign(rand.Reader, digest, opts)
	if err != nil {
		return nil, failure.New(failure.CodeCredentialFailed, failure.Cause(err))
	}
	public, isEC := c.public.Key.(*ecdsa.PublicKey)
	if !isEC {
		return signature, nil
	}
	var pair struct{ R, S *big.Int }
	if _, err := asn1.Unmarshal(signature, &pair); err != nil {
		return nil, failure.New(failure.CodeCredentialFailed, failure.Cause(err))
	}
	size := (public.Curve.Params().BitSize + 7) / 8
	out := make([]byte, 2*size)
	pair.R.FillBytes(out[:size])
	pair.S.FillBytes(out[size:])
	return out, nil
}

func parsePrivateKey(data []byte) (any, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fail.ConfigInvalid("privateKey")
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	if k, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	return nil, fail.ConfigInvalid("privateKey")
}

// ZitadelPEMSigner signs with a PEM key.
type ZitadelPEMSigner struct{ ZitadelSigner }

// NewPEMSigner reads a PKCS #8, PKCS #1 or SEC 1 private key.
func NewPEMSigner(data []byte, alg string, keyID identifier.ZitadelKeyID) (*ZitadelPEMSigner, error) {
	key, err := parsePrivateKey(data)
	if err != nil {
		return nil, err
	}
	signer, ok := key.(crypto.Signer)
	if !ok {
		return nil, fail.ConfigInvalid("privateKey")
	}
	s, err := FromCryptoSigner(signer, alg, keyID)
	if err != nil {
		return nil, err
	}
	return &ZitadelPEMSigner{ZitadelSigner: s}, nil
}

// ZitadelKeyFileSigner signs with the JSON key file that ZITADEL offers for
// download, of a service account or of an application.
type ZitadelKeyFileSigner struct {
	ZitadelSigner
	subject string
}

// Subject is the user ID of a service account, or the client ID of an
// application.
func (k *ZitadelKeyFileSigner) Subject() string { return k.subject }

// NewKeyFileSigner reads the content of a key file.
func NewKeyFileSigner(data []byte) (*ZitadelKeyFileSigner, error) {
	var file struct {
		KeyID    string `json:"keyId"`
		Key      string `json:"key"`
		UserID   string `json:"userId"`
		ClientID string `json:"clientId"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fail.ConfigInvalid("keyFile")
	}
	subject := file.UserID
	if subject == "" {
		subject = file.ClientID
	}
	if subject == "" || file.KeyID == "" {
		return nil, fail.ConfigInvalid("keyFile")
	}
	s, err := NewPEMSigner([]byte(file.Key), RS256, identifier.ZitadelKeyID(file.KeyID))
	if err != nil {
		return nil, err
	}
	return &ZitadelKeyFileSigner{ZitadelSigner: s.ZitadelSigner, subject: subject}, nil
}

// OpenKeyFile reads a key file from disk.
func OpenKeyFile(path string) (*ZitadelKeyFileSigner, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fail.ConfigInvalid("keyFile", failure.Cause(err))
	}
	return NewKeyFileSigner(data)
}

// ZitadelDecrypter opens an encrypted webhook body from ZITADEL.
type ZitadelDecrypter interface {
	Decrypt(ctx context.Context, token []byte) ([]byte, error)
}

// ZitadelPEMDecrypter opens a JWE with a PEM key.
type ZitadelPEMDecrypter struct{ key any }

// NewPEMDecrypter reads the private key.
func NewPEMDecrypter(data []byte) (*ZitadelPEMDecrypter, error) {
	key, err := parsePrivateKey(data)
	if err != nil {
		return nil, err
	}
	return &ZitadelPEMDecrypter{key: key}, nil
}

// Decrypt opens a compact JWE. It accepts RSA-OAEP-256 and ECDH-ES+A256KW
// with A256GCM only, so RSA1_5 is refused (RFC 8725).
func (d *ZitadelPEMDecrypter) Decrypt(_ context.Context, token []byte) ([]byte, error) {
	jwe, err := gojose.ParseEncryptedCompact(strings.TrimSpace(string(token)),
		[]gojose.KeyAlgorithm{gojose.RSA_OAEP_256, gojose.ECDH_ES_A256KW},
		[]gojose.ContentEncryption{gojose.A256GCM})
	if err != nil {
		return nil, failure.New(failure.CodeTokenInvalid, failure.Cause(err))
	}
	plain, err := jwe.Decrypt(d.key)
	if err != nil {
		return nil, failure.New(failure.CodeTokenInvalid, failure.Cause(err))
	}
	return plain, nil
}

// ZitadelThumbprint is a key fingerprint as RFC 7638 defines it.
type ZitadelThumbprint string

// Thumbprint returns the SHA-256 fingerprint of the key.
func Thumbprint(key ZitadelPublicKey) (ZitadelThumbprint, error) {
	jwk := gojose.JSONWebKey{Key: key.Key}
	sum, err := jwk.Thumbprint(crypto.SHA256)
	if err != nil {
		return "", fail.ConfigInvalid("publicKey", failure.Cause(err))
	}
	return ZitadelThumbprint(base64.RawURLEncoding.EncodeToString(sum)), nil
}

// ZitadelClaims is the content of a checked token.
type ZitadelClaims map[string]any

// Claim returns a claim of the given type.
func Claim[T any](c ZitadelClaims, name string) (T, bool) {
	v, ok := c[name].(T)
	return v, ok
}

// String returns a string claim, or empty.
func (c ZitadelClaims) String(name string) string {
	v, _ := Claim[string](c, name)
	return v
}

// Strings returns a claim that is a string or a list of strings.
func (c ZitadelClaims) Strings(name string) []string {
	switch v := c[name].(type) {
	case string:
		return []string{v}
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// Time returns a NumericDate claim.
func (c ZitadelClaims) Time(name string) (time.Time, bool) {
	switch v := c[name].(type) {
	case float64:
		return time.Unix(int64(v), 0), true
	case int64:
		return time.Unix(v, 0), true
	case int:
		return time.Unix(int64(v), 0), true
	case json.Number:
		n, err := v.Float64()
		return time.Unix(int64(n), 0), err == nil
	}
	return time.Time{}, false
}

// ZitadelJWT is a parsed token in compact form (RFC 7519). Its claims are not
// trusted until Verify succeeds.
type ZitadelJWT struct {
	Header    ZitadelClaims
	Claims    ZitadelClaims
	signed    string
	signature []byte
}

// Sign creates a compact JWT. The header gets alg and kid from the signer.
func Sign(ctx context.Context, signer ZitadelSigner, header, claims map[string]any) (string, error) {
	public := signer.PublicKey()
	h := map[string]any{"alg": public.Algorithm}
	if public.KeyID != "" {
		h["kid"] = string(public.KeyID)
	}
	maps.Copy(h, header)
	head, err := json.Marshal(h)
	if err != nil {
		return "", fail.ConfigInvalid("header", failure.Cause(err))
	}
	body, err := json.Marshal(claims)
	if err != nil {
		return "", fail.ConfigInvalid("claims", failure.Cause(err))
	}
	input := base64.RawURLEncoding.EncodeToString(head) + "." + base64.RawURLEncoding.EncodeToString(body)
	signature, err := signer.Sign(ctx, []byte(input))
	if err != nil {
		if failure.CodeOf(err) == "" {
			err = failure.New(failure.CodeCredentialFailed, failure.Cause(err))
		}
		return "", err
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

// Parse splits a compact JWT without checking it.
func Parse(token string) (ZitadelJWT, error) {
	invalid := failure.New(failure.CodeTokenInvalid)
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ZitadelJWT{}, invalid
	}
	var t ZitadelJWT
	for i, target := range []*ZitadelClaims{&t.Header, &t.Claims} {
		raw, err := base64.RawURLEncoding.DecodeString(parts[i])
		if err != nil || json.Unmarshal(raw, target) != nil || *target == nil {
			return ZitadelJWT{}, invalid
		}
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return ZitadelJWT{}, invalid
	}
	t.signed, t.signature = parts[0]+"."+parts[1], signature
	return t, nil
}

// Verify checks the signature with one of the algorithms. It refuses none,
// shared-secret algorithms and critical header extensions.
func (t ZitadelJWT) Verify(key ZitadelPublicKey, algorithms []ZitadelAlgorithm) error {
	if _, critical := t.Header["crit"]; !critical {
		for _, a := range algorithms {
			name := a.Name()
			if name != t.Header.String("alg") || name == "none" || strings.HasPrefix(name, "HS") {
				continue
			}
			if err := a.Verify(key, []byte(t.signed), t.signature); err != nil {
				return failure.New(failure.CodeTokenInvalid, failure.Cause(err))
			}
			return nil
		}
	}
	return failure.New(failure.CodeTokenInvalid)
}

// CheckTime checks exp, which is required, nbf and iat, with a leeway.
func (c ZitadelClaims) CheckTime(now time.Time, leeway time.Duration) error {
	exp, ok := c.Time("exp")
	if !ok {
		return failure.New(failure.CodeTokenInvalid)
	}
	if !now.Before(exp.Add(leeway)) {
		return failure.New(failure.CodeTokenExpired)
	}
	for _, name := range []string{"nbf", "iat"} {
		if at, ok := c.Time(name); ok && at.After(now.Add(leeway)) {
			return failure.New(failure.CodeTokenInvalid)
		}
	}
	return nil
}
