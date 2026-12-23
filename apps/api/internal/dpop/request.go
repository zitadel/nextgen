package dpop

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/zitadel/oidc/v3/pkg/oidc"
)

// Scheme is the Authorization scheme of a token sent with a proof (RFC 9449
// §7.1).
const Scheme = "DPoP"

// MaxWindow is the longest window a server may accept a proof in, on either
// side of its own time: the most MCP's DPoP profile allows.
const MaxWindow = 5 * time.Minute

// Algorithms names the algorithms a proof may be signed with, for
// `dpop_signing_alg_values_supported`.
func Algorithms() []string {
	names := make([]string, len(algorithms))
	for i, algorithm := range algorithms {
		names[i] = string(algorithm)
	}
	return names
}

// Challenge is the WWW-Authenticate value that asks for a token with a proof
// (RFC 9449 §7.1). refusal says why the request it answers was refused, nil
// for one that sent no credential or a bad one.
func Challenge(refusal *Error) string {
	algs := fmt.Sprintf("algs=%q", strings.Join(Algorithms(), " "))
	if refusal == nil {
		return Scheme + " " + algs
	}
	return fmt.Sprintf("%s error=%q, error_description=%q, %s", Scheme, refusal.Code, refusal.Description, algs)
}

type presentedKey struct{}

// presented is what [Middleware] found of a token sent with a proof: the
// checked proof, or why it is refused.
type presented struct {
	proof Proof
	err   error
}

// Middleware reads a token sent as `Authorization: DPoP`, checks the proof
// beside it, and passes the request on as if it had sent a bearer token, with
// what the proof says in its context. It refuses nothing itself: whoever
// verifies the token learns from it which key it is bound to, and asks
// [CheckBinding], which refuses a broken proof too. So every surface answers
// a refusal its own way. A handler that does not ask would take a bound token
// from anyone, so this goes only in front of those that do. Any other request
// passes unchanged.
//
// publicBase is the address clients call the server at. The URL of a proof is
// compared with it, never with a forwarded header.
func Middleware(publicBase *url.URL, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := boundToken(r.Header)
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			called := *publicBase
			called.Path = strings.TrimRight(publicBase.Path, "/") + r.URL.Path
			called.RawPath = strings.TrimRight(publicBase.EscapedPath(), "/") + r.URL.EscapedPath()
			proof, err := Check(Request{
				Proofs:      r.Header.Values(oidc.DPoPHeader),
				Method:      r.Method,
				URL:         &called,
				AccessToken: token,
			}, window, time.Now())

			r = r.Clone(context.WithValue(r.Context(), presentedKey{}, presented{proof: proof, err: err}))
			// Set drops any other Authorization header beside it, so the
			// token the proof was checked with is the only one there is.
			r.Header.Set("Authorization", oidc.BearerToken+" "+token)
			next.ServeHTTP(w, r)
		})
	}
}

// boundToken is the token of an `Authorization: DPoP` header, false when the
// request has none. The scheme and the token may be more than one space apart
// (RFC 9110 §11.4).
func boundToken(header http.Header) (string, bool) {
	for _, value := range header.Values("Authorization") {
		scheme, token, _ := strings.Cut(value, " ")
		if token = strings.TrimSpace(token); token != "" && strings.EqualFold(scheme, Scheme) {
			return token, true
		}
	}
	return "", false
}

// Sent reports whether the request with ctx sent its token with the DPoP
// scheme.
func Sent(ctx context.Context) bool {
	_, ok := ctx.Value(presentedKey{}).(presented)
	return ok
}

// CheckBinding refuses a token sent another way than it was issued to be: one
// bound to a key without a proof of that very key, and one bound to none with
// a proof. ctx is the context of the request that carried the token,
// thumbprint the token's `cnf.jkt`, empty for a token, or a secret, bound to
// no key. Every refusal is an [*Error].
func CheckBinding(ctx context.Context, thumbprint string) error {
	sent, _ := ctx.Value(presentedKey{}).(presented)
	refuse := func(description string) error {
		return &Error{Code: CodeInvalidToken, Description: description}
	}
	switch {
	case sent.err != nil:
		return sent.err
	case sent.proof.Thumbprint == thumbprint:
		return nil
	case thumbprint == "":
		return refuse("the token is bound to no key, so it must be sent with the Bearer scheme")
	case sent.proof.Thumbprint == "":
		return refuse("the token is bound to a key, so it must be sent with the DPoP scheme and a proof of that key")
	default:
		return refuse("the token is bound to another key than the proof's")
	}
}
