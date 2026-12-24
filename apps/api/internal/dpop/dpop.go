// Package dpop checks DPoP proofs (RFC 9449): the short-lived JWT a client
// signs with its own key for one request, to show that it holds the key its
// tokens are bound to. ADR 082 says where proofs are read and what a refusal
// means there.
package dpop

import (
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/zitadel/oidc/v3/pkg/oidc"
)

// algorithms are the algorithms a proof may be signed with. No other is
// read: not `none`, and no HMAC, which the public key in the proof would key.
var algorithms = []jose.SignatureAlgorithm{jose.ES256, jose.EdDSA}

// maxProofBytes bounds the proof a request may send. One signed with an
// accepted algorithm takes well under 1 KiB.
const maxProofBytes = 4 << 10

// Request is what a proof is checked against: the request that carried it.
type Request struct {
	// Proofs are the values of all the request's DPoP headers.
	Proofs []string
	// Method is the request's HTTP method.
	Method string
	// URL is the address the client called, on the server's configured public
	// address and never on one read from forwarded headers. Its query and
	// fragment are ignored.
	URL *url.URL
	// AccessToken is the access token the request carries. Only a request to
	// the token endpoint, which carries none, leaves it empty: the proof is
	// then not checked against a token.
	AccessToken string
}

// Proof is what a checked proof says.
type Proof struct {
	// Thumbprint is the SHA-256 thumbprint (RFC 7638) of the client's key: the
	// `cnf.jkt` of a token bound to it. [Check] does not compare the two.
	Thumbprint string
	// ID is the proof's `jti`, unique to it among the proofs of its key.
	ID string
	// ExpiresAt is the last moment the proof is accepted, so a server that
	// accepts a proof once may forget its ID after it.
	ExpiresAt time.Time
}

// The codes of an [Error] (RFC 9449 §12.2, RFC 6750 §3.1).
const (
	// CodeInvalidProof is a proof that does not hold.
	CodeInvalidProof = "invalid_dpop_proof"
	// CodeInvalidToken is a token that does not go with the proof, or was
	// sent without one.
	CodeInvalidToken = "invalid_token"
)

// Error is why a proof, or the token sent with it, is refused.
type Error struct {
	// Code is the `error` a client is told.
	Code string
	// Description tells the client's developer what is wrong. It repeats
	// nothing the client sent but the request's method and path, so it may be
	// sent as the `error_description`.
	Description string
	cause       error
}

// Error implements error.
func (e *Error) Error() string {
	if e.cause == nil {
		return e.Code + ": " + e.Description
	}
	return e.Code + ": " + e.Description + ": " + e.cause.Error()
}

// Unwrap returns the error that made the proof unreadable, if one did.
func (e *Error) Unwrap() error { return e.cause }

// claims are the claims of a proof this server reads (RFC 9449 §4.2). It
// issues no nonce, so it reads none.
type claims struct {
	ID              string           `json:"jti"`
	Method          string           `json:"htm"`
	URL             string           `json:"htu"`
	IssuedAt        *jwt.NumericDate `json:"iat"`
	AccessTokenHash string           `json:"ath"`
}

// Check checks the proof of a request as RFC 9449 §4.3 has it, and accepts
// one made up to window before or after now. What needs more than the request
// is the caller's: that the token is bound to the proof's key, and that the
// proof was not used before. Every refusal is an [*Error].
func Check(request Request, window time.Duration, now time.Time) (Proof, error) {
	refuse := func(description string, cause error) (Proof, error) {
		return Proof{}, &Error{Code: CodeInvalidProof, Description: description, cause: cause}
	}
	if len(request.Proofs) != 1 {
		return refuse("the request must have one DPoP header", nil)
	}
	if len(request.Proofs[0]) > maxProofBytes {
		return refuse("the proof is too large", nil)
	}

	// 1. The key the proof carries and the signature made with it. go-jose
	// refuses a jwk that holds a private or a symmetric key.
	parsed, err := jwt.ParseSigned(request.Proofs[0], algorithms)
	if err != nil {
		return refuse("the proof must be a JWT signed with ES256 or EdDSA, with the public key in its jwk header", err)
	}
	header := parsed.Headers[0]
	if typ, _ := header.ExtraHeaders[jose.HeaderType].(string); typ != string(oidc.DPoPProofType) {
		return refuse("the proof's typ must be "+string(oidc.DPoPProofType), nil)
	}
	if header.JSONWebKey == nil {
		return refuse("the proof has no jwk header", nil)
	}
	var proof claims
	if err := parsed.Claims(header.JSONWebKey.Key, &proof); err != nil {
		return refuse("the proof's signature or its claims are invalid", err)
	}
	thumbprint, err := oidc.JWKThumbprint(header.JSONWebKey)
	if err != nil {
		return refuse("the proof's jwk has no thumbprint", err)
	}

	// 2. The request it was made for.
	if proof.Method != request.Method {
		return refuse("the proof's htm must be the request's method, "+request.Method, nil)
	}
	expected := canonical(request.URL)
	// The parser's error is left out: it repeats the text the client sent.
	if htu, err := url.Parse(proof.URL); err != nil || htu.User != nil || canonical(htu) != expected {
		return refuse("the proof's htu must be "+expected, nil)
	}
	if request.AccessToken != "" {
		hash := sha256.Sum256([]byte(request.AccessToken))
		if proof.AccessTokenHash != base64.RawURLEncoding.EncodeToString(hash[:]) {
			return refuse("the proof's ath must be the hash of the access token", nil)
		}
	}

	// 3. Its time, and the ID that tells it from the key's other proofs.
	if proof.IssuedAt == nil {
		return refuse("the proof has no iat", nil)
	}
	issuedAt := proof.IssuedAt.Time()
	if now.Sub(issuedAt).Abs() > window {
		return refuse("the proof's iat is more than "+window.String()+" from the server's time", nil)
	}
	if proof.ID == "" {
		return refuse("the proof has no jti", nil)
	}
	return Proof{Thumbprint: thumbprint, ID: proof.ID, ExpiresAt: issuedAt.Add(window)}, nil
}

// canonical returns u the way two addresses of one resource compare equal
// (RFC 3986 §6.2.2, §6.2.3): scheme and host in lower case, no default port,
// "/" for an empty path, and one way to escape each path segment, so that an
// escaped slash stays apart from a slash. The query and the fragment go
// (RFC 9449 §4.3).
func canonical(u *url.URL) string {
	scheme, host := strings.ToLower(u.Scheme), strings.ToLower(u.Host)
	switch scheme {
	case "https":
		host = strings.TrimSuffix(host, ":443")
	case "http":
		host = strings.TrimSuffix(host, ":80")
	}
	segments := strings.Split(u.EscapedPath(), "/")
	for i, segment := range segments {
		if decoded, err := url.PathUnescape(segment); err == nil {
			segments[i] = url.PathEscape(decoded)
		}
	}
	return scheme + "://" + host + cmp.Or(strings.Join(segments, "/"), "/")
}
