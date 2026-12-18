// Package assertion signs a cell's calls to the platform and verifies them
// there (ADR 103 §7, §11). Every call carries, in the
// [cell.AssertionHeader] header, a compact JWS signed with the cell's
// Ed25519 key (EdDSA): who sent it (iss, the cell id), to whom (aud,
// "platform"), when (iat, exp at most 60 s later), a one-time jti, and the
// request it is for (method, path, the SHA-256 of the body and, on a request
// the cell forwards, of its [cell.VouchHeader]). The platform accepts it
// from a cell it knows, with a key valid now, for that very request, once.
//
// Only cells sign and only the platform verifies: the platform never calls a
// cell. This package is the private protocol's signing code; Zitadel's own
// OAuth replaces it later, and nothing outside it knows the format.
package assertion

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/go-jose/go-jose/v4"
)

const (
	// Audience is the aud of every assertion: only the platform verifies.
	Audience = "platform"
	// MaxLifetime bounds exp - iat.
	MaxLifetime = 60 * time.Second
	// ClockSkew is how far the platform's clock may be from the cell's.
	ClockSkew = 30 * time.Second
	// maxJTI bounds the jti a verifier hashes and stores.
	maxJTI = 128
	// lifetime is the lifetime of the assertions Sign makes.
	lifetime = 30 * time.Second
)

// ErrRefused is the platform's "no" to an assertion: missing, malformed,
// signed by a key it does not accept now, for another request, out of its
// time, or seen before. Every other error of Verify means it could not
// decide.
var ErrRefused = errors.New("assertion: refused")

// ErrUnknownKey is what a [Store] answers for a cell or key it does not
// accept now: an unknown, pending or retired cell, or a key that is unknown,
// not valid yet, or retired.
var ErrUnknownKey = errors.New("assertion: unknown cell key")

// Claims are an assertion's claims.
type Claims struct {
	Issuer   string `json:"iss"`
	Audience string `json:"aud"`
	IssuedAt int64  `json:"iat"`
	Expiry   int64  `json:"exp"`
	ID       string `json:"jti"`
	Method   string `json:"method"`
	// Path is the request target: the escaped path and, when there is one,
	// the query (url.URL.RequestURI).
	Path string `json:"path"`
	// BodySHA256 is the SHA-256 of the body, base64url without padding.
	BodySHA256 string `json:"body_sha256"`
	// VouchSHA256 is the SHA-256 of the request's [cell.VouchHeader], as
	// BodySHA256; empty on a request without one.
	VouchSHA256 string `json:"vouch_sha256,omitempty"`
}

// Key is a cell's signing key: its private key and its id, the public key's
// RFC 7638 thumbprint (domain.CellKeyID), which the assertion's kid names.
type Key struct {
	ID      string
	Private ed25519.PrivateKey
}

// Target is the path an assertion names for a request to u.
func Target(u *url.URL) string {
	return u.RequestURI()
}

// BodyHash is the body_sha256 of body.
func BodyHash(body []byte) string {
	sum := sha256.Sum256(body)
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// Sign makes the assertion of cellID for a request, signed with key at now.
func Sign(key Key, cellID, method, target string, body []byte, now time.Time) (string, error) {
	return SignVouched(key, cellID, method, target, body, "", now)
}

// SignVouched is Sign for a request that carries vouch in its
// [cell.VouchHeader] ("" for none).
func SignVouched(key Key, cellID, method, target string, body []byte, vouch string, now time.Time) (string, error) {
	jti := make([]byte, 18)
	if _, err := rand.Read(jti); err != nil {
		return "", fmt.Errorf("assertion: draw a jti: %w", err)
	}
	claims := Claims{
		Issuer:     cellID,
		Audience:   Audience,
		IssuedAt:   now.Unix(),
		Expiry:     now.Add(lifetime).Unix(),
		ID:         base64.RawURLEncoding.EncodeToString(jti),
		Method:     method,
		Path:       target,
		BodySHA256: BodyHash(body),
	}
	if vouch != "" {
		claims.VouchSHA256 = BodyHash([]byte(vouch))
	}
	return SignClaims(key, claims)
}

// SignClaims signs claims as they are. Sign is what a cell uses; this is for
// tests that need an assertion Sign would not make.
func SignClaims(key Key, claims Claims) (string, error) {
	signer, err := jose.NewSigner(jose.SigningKey{
		Algorithm: jose.EdDSA,
		Key:       jose.JSONWebKey{Key: key.Private, KeyID: key.ID},
	}, (&jose.SignerOptions{}).WithType("cell-assertion+jwt"))
	if err != nil {
		return "", fmt.Errorf("assertion: build the signer: %w", err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("assertion: encode the claims: %w", err)
	}
	signed, err := signer.Sign(payload)
	if err != nil {
		return "", fmt.Errorf("assertion: sign: %w", err)
	}
	return signed.CompactSerialize()
}

// Store is what the platform knows of cells.
type Store interface {
	// PublicKey returns the key keyID of the cell when the cell may call
	// (active or draining) and the key is valid at now; otherwise
	// [ErrUnknownKey].
	PublicKey(ctx context.Context, cellID, keyID string, now time.Time) (ed25519.PublicKey, error)
	// UseJTI records the cell's jti until expiresAt and reports whether it
	// was new: false is a replay.
	UseJTI(ctx context.Context, cellID, jti string, expiresAt, now time.Time) (bool, error)
}

// Verifier checks assertions on the platform.
type Verifier struct {
	Store Store
	// Now is the clock; time.Now when nil.
	Now func() time.Time
}

// Verified is an accepted assertion: the cell that sent it, and its key.
type Verified struct {
	CellID string
	KeyID  string
}

// Verify checks the assertion a request to target with method and body
// carries. A refusal wraps [ErrRefused]; any other error is the platform's
// own failure.
func (v *Verifier) Verify(ctx context.Context, assertion, method, target string, body []byte) (*Verified, error) {
	return v.VerifyVouched(ctx, assertion, method, target, body, "")
}

// VerifyVouched is Verify for a request that carries vouch in its
// [cell.VouchHeader] ("" for none): the assertion must sign that very vouch,
// and one that signs a vouch is refused for a request without it.
func (v *Verifier) VerifyVouched(ctx context.Context, assertion, method, target string, body []byte, vouch string) (*Verified, error) {
	now := time.Now()
	if v.Now != nil {
		now = v.Now()
	}
	if assertion == "" {
		return nil, refused("no assertion")
	}
	signed, err := jose.ParseSignedCompact(assertion, []jose.SignatureAlgorithm{jose.EdDSA})
	if err != nil || len(signed.Signatures) != 1 {
		return nil, refused("not a compact EdDSA JWS")
	}
	keyID := signed.Signatures[0].Protected.KeyID
	if keyID == "" {
		return nil, refused("no kid")
	}
	var unverified Claims
	if err := json.Unmarshal(signed.UnsafePayloadWithoutVerification(), &unverified); err != nil || unverified.Issuer == "" {
		return nil, refused("no issuer")
	}
	public, err := v.Store.PublicKey(ctx, unverified.Issuer, keyID, now)
	if errors.Is(err, ErrUnknownKey) {
		return nil, refused("the cell or its key is not accepted")
	}
	if err != nil {
		return nil, fmt.Errorf("assertion: read the cell's key: %w", err)
	}
	payload, err := signed.Verify(public)
	if err != nil {
		return nil, refused("bad signature")
	}
	var claims Claims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, refused("malformed claims")
	}
	if err := check(claims, unverified.Issuer, method, target, body, vouch, now); err != nil {
		return nil, err
	}
	// Last, so an assertion refused for anything else leaves no row behind.
	fresh, err := v.Store.UseJTI(ctx, claims.Issuer, claims.ID, time.Unix(claims.Expiry, 0).Add(ClockSkew), now)
	if err != nil {
		return nil, fmt.Errorf("assertion: record the jti: %w", err)
	}
	if !fresh {
		return nil, refused("replayed jti")
	}
	return &Verified{CellID: claims.Issuer, KeyID: keyID}, nil
}

// check holds the verified claims to the request and the clock.
func check(c Claims, issuer, method, target string, body []byte, vouch string, now time.Time) error {
	if vouch != "" || c.VouchSHA256 != "" {
		if subtle.ConstantTimeCompare([]byte(c.VouchSHA256), []byte(BodyHash([]byte(vouch)))) != 1 {
			return refused("another vouch")
		}
	}
	issued, expires := time.Unix(c.IssuedAt, 0), time.Unix(c.Expiry, 0)
	switch {
	case c.Issuer != issuer:
		return refused("issuer changed")
	case c.Audience != Audience:
		return refused("wrong audience")
	case c.ID == "" || len(c.ID) > maxJTI:
		return refused("no jti")
	case c.IssuedAt == 0 || c.Expiry == 0 || !expires.After(issued):
		return refused("no lifetime")
	case expires.Sub(issued) > MaxLifetime:
		return refused("lives too long")
	case issued.After(now.Add(ClockSkew)):
		return refused("issued in the future")
	case !now.Before(expires.Add(ClockSkew)):
		return refused("expired")
	case c.Method != method:
		return refused("another method")
	case c.Path != target:
		return refused("another path")
	case subtle.ConstantTimeCompare([]byte(c.BodySHA256), []byte(BodyHash(body))) != 1:
		return refused("another body")
	}
	return nil
}

func refused(why string) error {
	return fmt.Errorf("%w: %s", ErrRefused, why)
}
