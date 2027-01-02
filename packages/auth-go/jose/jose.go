// Package jose signs, checks and opens signed and encrypted tokens.
package jose

import (
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"errors"
	"maps"
	"math"
	"math/big"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/jwk"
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
	return nil, fail.ConfigInvalid("privateKey")
}

// ZitadelPEMSigner signs with a PEM key.
type ZitadelPEMSigner struct{ ZitadelSigner }

// NewPEMSigner reads a PKCS #8 or PKCS #1 private key.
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
		KeyID    string  `json:"keyId"`
		Key      string  `json:"key"`
		UserID   *string `json:"userId"`
		ClientID *string `json:"clientId"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fail.ConfigInvalid("keyFile")
	}
	subject := file.UserID
	if subject == nil {
		subject = file.ClientID
	}
	if subject == nil || file.KeyID == "" {
		return nil, fail.ConfigInvalid("keyFile")
	}
	s, err := NewPEMSigner([]byte(file.Key), RS256, identifier.ZitadelKeyID(file.KeyID))
	if err != nil {
		return nil, err
	}
	return &ZitadelKeyFileSigner{ZitadelSigner: s.ZitadelSigner, subject: *subject}, nil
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

// NewPEMDecrypter reads the private key: RSA of at least 2048 bits, or EC on
// P-256.
func NewPEMDecrypter(data []byte) (*ZitadelPEMDecrypter, error) {
	key, err := parsePrivateKey(data)
	if err != nil {
		return nil, err
	}
	switch private := key.(type) {
	case *rsa.PrivateKey:
		if private.N.BitLen() >= minRSABits {
			return &ZitadelPEMDecrypter{key: private}, nil
		}
	case *ecdsa.PrivateKey:
		if private.Curve == elliptic.P256() {
			agreement, err := private.ECDH()
			if err == nil {
				return &ZitadelPEMDecrypter{key: agreement}, nil
			}
		}
	}
	return nil, fail.ConfigInvalid("privateKey")
}

// Decrypt opens a compact JWE. It accepts RSA-OAEP-256 and ECDH-ES+A256KW
// with A256GCM only, so RSA1_5 is refused (RFC 8725). The steps are the same in
// each Zitadel library.
func (d *ZitadelPEMDecrypter) Decrypt(_ context.Context, token []byte) ([]byte, error) {
	refused := failure.New(failure.CodeTokenInvalid)
	// 1. Five parts, each in canonical base64url.
	parts := strings.Split(strings.Trim(string(token), " \t\r\n"), ".")
	if len(parts) != 5 {
		return nil, refused
	}
	var raw [5][]byte
	for i, part := range parts {
		data, ok := jwk.Decode(part)
		if !ok {
			return nil, refused
		}
		raw[i] = data
	}
	wrapped, iv, ciphertext, tag := raw[1], raw[2], raw[3], raw[4]
	// 2. The header. A map keeps the letter case of the names.
	var header map[string]any
	if !utf8.Valid(raw[0]) || json.Unmarshal(raw[0], &header) != nil {
		return nil, refused
	}
	_, critical := header["crit"]
	_, compressed := header["zip"]
	if critical || compressed || header["enc"] != "A256GCM" || len(iv) != 12 || len(tag) != 16 {
		return nil, refused
	}
	// 3. The content key.
	content, err := d.contentKey(header, wrapped)
	if err != nil || len(content) != 32 {
		return nil, refused
	}
	// 4. The content, with the header as additional data.
	block, err := aes.NewCipher(content)
	if err != nil {
		return nil, refused
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, refused
	}
	plain, err := gcm.Open(nil, iv, append(ciphertext, tag...), []byte(parts[0]))
	if err != nil || !utf8.Valid(plain) {
		return nil, refused
	}
	return plain, nil
}

func (d *ZitadelPEMDecrypter) contentKey(header map[string]any, wrapped []byte) ([]byte, error) {
	refused := failure.New(failure.CodeTokenInvalid)
	switch key := d.key.(type) {
	case *rsa.PrivateKey:
		if header["alg"] == "RSA-OAEP-256" {
			return rsa.DecryptOAEP(sha256.New(), nil, key, wrapped, nil)
		}
	case *ecdh.PrivateKey:
		epk, ok := header["epk"].(map[string]any)
		if header["alg"] != "ECDH-ES+A256KW" || !ok || epk["kty"] != "EC" || epk["crv"] != "P-256" {
			return nil, refused
		}
		if _, private := epk["d"]; private {
			return nil, refused
		}
		public, ok := jwk.Parse(map[string]any{"kty": epk["kty"], "crv": epk["crv"], "x": epk["x"], "y": epk["y"]})
		if !ok {
			return nil, refused
		}
		peer, ok := public.(*ecdsa.PublicKey)
		if !ok {
			return nil, refused
		}
		point, err := peer.ECDH()
		if err != nil {
			return nil, refused
		}
		shared, err := key.ECDH(point)
		if err != nil {
			return nil, refused
		}
		// The Concat KDF (RFC 7518 4.6), one round for a key of 256 bits.
		input := binary.BigEndian.AppendUint32(nil, 1)
		input = append(input, shared...)
		sized := func(value []byte) {
			// A part of a token header is far shorter than the largest 32-bit number.
			length := min(uint64(len(value)), math.MaxUint32)
			input = append(binary.BigEndian.AppendUint32(input, uint32(length)), value...)
		}
		sized([]byte("ECDH-ES+A256KW"))
		for _, name := range []string{"apu", "apv"} {
			var party []byte
			if value, found := header[name]; found {
				text, isText := value.(string)
				if party, ok = jwk.Decode(text); !isText || !ok {
					return nil, refused
				}
			}
			sized(party)
		}
		kek := sha256.Sum256(binary.BigEndian.AppendUint32(input, 256))
		return unwrap(kek[:], wrapped)
	}
	return nil, refused
}

// unwrap is AES key unwrap (RFC 3394) of a key of 256 bits. The Go standard
// library has none.
func unwrap(kek, wrapped []byte) ([]byte, error) {
	refused := failure.New(failure.CodeTokenInvalid)
	block, err := aes.NewCipher(kek)
	if err != nil || len(wrapped) != 40 {
		return nil, refused
	}
	check := binary.BigEndian.Uint64(wrapped)
	key := slices.Clone(wrapped[8:])
	var buffer [aes.BlockSize]byte
	for t := uint64(24); t >= 1; t-- {
		half := key[8*((t-1)%4):][:8]
		binary.BigEndian.PutUint64(buffer[:8], check^t)
		copy(buffer[8:], half)
		block.Decrypt(buffer[:], buffer[:])
		check = binary.BigEndian.Uint64(buffer[:8])
		copy(half, buffer[8:])
	}
	if check != 0xA6A6A6A6A6A6A6A6 {
		return nil, refused
	}
	return key, nil
}

// ZitadelThumbprint is a key fingerprint as RFC 7638 defines it.
type ZitadelThumbprint string

// Thumbprint returns the SHA-256 fingerprint of the key.
func Thumbprint(key ZitadelPublicKey) (ZitadelThumbprint, error) {
	members, ok := jwk.Members(key.Key)
	if !ok {
		return "", fail.ConfigInvalid("publicKey")
	}
	print, err := jwk.Thumbprint(members)
	if err != nil {
		return "", fail.ConfigInvalid("publicKey", failure.Cause(err))
	}
	return ZitadelThumbprint(print), nil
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

// The largest time in seconds that is read, far after any real time and small
// enough for each Zitadel library to hold exactly.
const maxSeconds = 1e15

// Time returns a NumericDate claim. A number past maxSeconds is not a time.
func (c ZitadelClaims) Time(name string) (time.Time, bool) {
	switch v := c[name].(type) {
	case float64:
		return numericDate(v), math.Abs(v) < maxSeconds
	case int64:
		return time.Unix(v, 0), true
	case int:
		return time.Unix(int64(v), 0), true
	case json.Number:
		n, err := v.Float64()
		return numericDate(n), err == nil && math.Abs(n) < maxSeconds
	}
	return time.Time{}, false
}

func numericDate(seconds float64) time.Time {
	whole, fraction := math.Modf(seconds)
	return time.Unix(int64(whole), int64(fraction*float64(time.Second)))
}

// ZitadelJWT is a parsed token in compact form (RFC 7519). Its claims are not
// trusted until Verify succeeds.
type ZitadelJWT struct {
	Header    ZitadelClaims
	Claims    ZitadelClaims
	signed    string
	signature []byte
}

// Sign creates a compact JWT of the type JWT, unless the header names another
// type. The header gets alg and kid from the signer.
func Sign(ctx context.Context, signer ZitadelSigner, header, claims map[string]any) (string, error) {
	public := signer.PublicKey()
	h := map[string]any{"typ": "JWT"}
	maps.Copy(h, header)
	h["alg"] = public.Algorithm
	if public.KeyID != "" {
		h["kid"] = string(public.KeyID)
	}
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
		raw, ok := jwk.Decode(parts[i])
		if !ok || !utf8.Valid(raw) || json.Unmarshal(raw, target) != nil || *target == nil {
			return ZitadelJWT{}, invalid
		}
	}
	signature, ok := jwk.Decode(parts[2])
	if !ok {
		return ZitadelJWT{}, invalid
	}
	t.signed, t.signature = parts[0]+"."+parts[1], signature
	return t, nil
}

func (t ZitadelJWT) algorithm(algorithms []ZitadelAlgorithm) (ZitadelAlgorithm, bool) {
	if _, critical := t.Header["crit"]; critical {
		return nil, false
	}
	for _, a := range algorithms {
		name := a.Name()
		if name == t.Header.String("alg") && name != "none" && !strings.HasPrefix(name, "HS") {
			return a, true
		}
	}
	return nil, false
}

// CheckHeader refuses an algorithm that is not accepted and a critical header
// extension. Use it before the keys are read.
func (t ZitadelJWT) CheckHeader(algorithms []ZitadelAlgorithm) error {
	if _, ok := t.algorithm(algorithms); !ok {
		return failure.New(failure.CodeTokenInvalid)
	}
	return nil
}

// Verify checks the signature with one of the algorithms. It refuses none,
// shared-secret algorithms, critical header extensions and a key with another
// key ID than the token names.
func (t ZitadelJWT) Verify(key ZitadelPublicKey, algorithms []ZitadelAlgorithm) error {
	a, ok := t.algorithm(algorithms)
	kid, named := t.Header["kid"].(string)
	if !ok || named && key.KeyID != "" && string(key.KeyID) != kid {
		return failure.New(failure.CodeTokenInvalid)
	}
	if err := a.Verify(key, []byte(t.signed), t.signature); err != nil {
		return failure.New(failure.CodeTokenInvalid, failure.Cause(err))
	}
	return nil
}

// CheckTime checks exp, which is required, nbf and iat, with a leeway.
func (c ZitadelClaims) CheckTime(now time.Time, leeway time.Duration) error {
	if _, found := c["exp"]; !found {
		return failure.New(failure.CodeTokenInvalid)
	}
	return c.CheckOptionalTime(now, leeway)
}

// CheckOptionalTime checks those of exp, nbf and iat that are present, with a
// leeway.
func (c ZitadelClaims) CheckOptionalTime(now time.Time, leeway time.Duration) error {
	if _, found := c["exp"]; found {
		exp, ok := c.Time("exp")
		if !ok {
			return failure.New(failure.CodeTokenInvalid)
		}
		if !now.Before(exp.Add(leeway)) {
			return failure.New(failure.CodeTokenExpired)
		}
	}
	for _, name := range []string{"nbf", "iat"} {
		at, ok := c.Time(name)
		if _, found := c[name]; found && (!ok || at.After(now.Add(leeway))) {
			return failure.New(failure.CodeTokenInvalid)
		}
	}
	return nil
}
