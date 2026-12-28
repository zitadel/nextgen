// Package jwk reads and writes public JSON Web Keys (RFC 7517) and reads
// base64url without padding.
package jwk

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math"
	"math/big"
	"strings"
)

// Decode reads canonical base64url: no padding, no line breaks and no unused
// bits, so that one value has one text.
func Decode(text string) ([]byte, bool) {
	if strings.ContainsAny(text, "\r\n") {
		return nil, false
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(text)
	return data, err == nil
}

func member(key map[string]any, name string) ([]byte, bool) {
	text, ok := key[name].(string)
	if !ok {
		return nil, false
	}
	data, ok := Decode(text)
	return data, ok && len(data) > 0
}

func curve(name any) (elliptic.Curve, bool) {
	for _, c := range []elliptic.Curve{elliptic.P256(), elliptic.P384(), elliptic.P521()} {
		if name == c.Params().Name {
			return c, true
		}
	}
	return nil, false
}

// Parse reads a public key of the type RSA, EC or Ed25519. A key with a private
// or a shared member is refused.
func Parse(key map[string]any) (crypto.PublicKey, bool) {
	for _, private := range []string{"d", "p", "q", "dp", "dq", "qi", "oth", "k"} {
		if _, found := key[private]; found {
			return nil, false
		}
	}
	switch key["kty"] {
	case "RSA":
		n, okN := member(key, "n")
		e, okE := member(key, "e")
		if !okN || !okE {
			return nil, false
		}
		exponent := new(big.Int).SetBytes(e)
		if !exponent.IsInt64() || exponent.Int64() < 3 || exponent.Bit(0) == 0 || exponent.Int64() > math.MaxInt32 {
			return nil, false
		}
		return &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(exponent.Int64())}, true
	case "EC":
		c, okC := curve(key["crv"])
		x, okX := member(key, "x")
		y, okY := member(key, "y")
		if !okC || !okX || !okY {
			return nil, false
		}
		size := (c.Params().BitSize + 7) / 8
		if len(x) != size || len(y) != size {
			return nil, false
		}
		// Refuses a point that is not on the curve.
		public, err := ecdsa.ParseUncompressedPublicKey(c, append(append([]byte{4}, x...), y...))
		return public, err == nil
	case "OKP":
		x, ok := member(key, "x")
		if key["crv"] != "Ed25519" || !ok || len(x) != ed25519.PublicKeySize {
			return nil, false
		}
		return ed25519.PublicKey(x), true
	}
	return nil, false
}

// Members returns the required members of the key (RFC 7638), or false for a
// key of another type.
func Members(key crypto.PublicKey) (map[string]any, bool) {
	text := base64.RawURLEncoding.EncodeToString
	switch public := key.(type) {
	case *rsa.PublicKey:
		return map[string]any{"kty": "RSA", "n": text(public.N.Bytes()), "e": text(big.NewInt(int64(public.E)).Bytes())}, true
	case *ecdsa.PublicKey:
		point, err := public.Bytes()
		if err != nil {
			return nil, false
		}
		half := (len(point) - 1) / 2
		return map[string]any{"kty": "EC", "crv": public.Curve.Params().Name,
			"x": text(point[1 : 1+half]), "y": text(point[1+half:])}, true
	case ed25519.PublicKey:
		return map[string]any{"kty": "OKP", "crv": "Ed25519", "x": text(public)}, len(public) == ed25519.PublicKeySize
	}
	return nil, false
}

// Thumbprint returns the SHA-256 fingerprint of the required members as they
// are given (RFC 7638).
func Thumbprint(members map[string]any) (string, error) {
	canonical, err := json.Marshal(members)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canonical)
	return base64.RawURLEncoding.EncodeToString(sum[:]), nil
}
