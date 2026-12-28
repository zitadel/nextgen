package token

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/wire"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/proof"
)

// assertion fills in the issuer of the server at the first use.
type assertion struct {
	tokens *ZitadelTokens
	inner  grant.ZitadelAssertionGrant
}

func (a *assertion) Parameters(ctx context.Context) (url.Values, error) {
	server, err := a.tokens.parts.Tokens.Metadata(ctx)
	if err != nil {
		return nil, err
	}
	g := a.inner
	g.Audience = server.Issuer
	return g.Parameters(ctx)
}

type transport struct {
	source ZitadelTokenSource
	sender proof.ZitadelProofSender
	base   http.RoundTripper

	mu     sync.Mutex
	origin string
	// nonce is the last DPoP-Nonce of the origin.
	nonce string
}

// binder is a sender of DPoP proofs, which alone takes the nonce of a server.
type binder interface {
	Thumbprint() jose.ZitadelThumbprint
}

// ZitadelClientOption changes a token client.
type ZitadelClientOption func(*transport)

// WithProof adds a proof to every request.
func WithProof(sender proof.ZitadelProofSender) ZitadelClientOption {
	return func(t *transport) { t.sender = sender }
}

// WithBaseTransport sends the requests with this transport.
func WithBaseTransport(base http.RoundTripper) ZitadelClientOption {
	return func(t *transport) { t.base = base }
}

func originOf(u *url.URL) string { return strings.ToLower(u.Scheme + "://" + u.Host) }

// Client returns an HTTP client that adds the token. The token only goes to one
// origin: the one of the resource of the source, or else the one of the first
// request. A redirect to another origin gets no token.
func Client(source ZitadelTokenSource, opts ...ZitadelClientOption) *http.Client {
	t := &transport{source: source, base: http.DefaultTransport}
	if s, ok := source.(interface {
		ProofSender() proof.ZitadelProofSender
	}); ok {
		t.sender = s.ProofSender()
	}
	for _, o := range opts {
		o(t)
	}
	if r, ok := source.(interface {
		Resource() identifier.ZitadelResourceURL
	}); ok && r.Resource() != "" {
		if u, err := url.Parse(string(r.Resource())); err == nil {
			t.origin = originOf(u)
		}
	}
	// A redirect is never followed, because it would send the body to another place.
	return &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

func (t *transport) allowed(u *url.URL) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.origin == "" {
		t.origin = originOf(u)
	}
	return t.origin == originOf(u)
}

func closeBody(r *http.Request) {
	if r.Body != nil {
		_ = r.Body.Close()
	}
}

// RoundTrip implements http.RoundTripper.
func (t *transport) RoundTrip(r *http.Request) (*http.Response, error) {
	if !t.allowed(r.URL) {
		return t.base.RoundTrip(r)
	}
	if !wire.Secure(r.URL) {
		closeBody(r)
		return nil, fail.ConfigInvalid("resource")
	}
	token, err := t.source.Token(r.Context())
	if err != nil {
		closeBody(r)
		return nil, err
	}
	out := r.Clone(r.Context())
	if t.sender == nil {
		out.Header.Set("Authorization", "Bearer "+token.Reveal())
		return t.base.RoundTrip(out)
	}
	if _, dpop := t.sender.(binder); !dpop {
		if out, err = t.sender.Prove(out, &token, ""); err != nil {
			closeBody(r)
			return nil, err
		}
		return t.base.RoundTrip(out)
	}
	return t.proven(out, token)
}

func (t *transport) swapNonce(next string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if next != "" {
		t.nonce = next
	}
	return t.nonce
}

// asksForNonce reports the answer use_dpop_nonce of an API.
func asksForNonce(res *http.Response) bool {
	return res.StatusCode == http.StatusUnauthorized && res.Header.Get("DPoP-Nonce") != "" &&
		slices.ContainsFunc(res.Header.Values("WWW-Authenticate"), func(value string) bool {
			c, ok := failure.ParseChallenge([]string{value})
			return ok && c.Error == "use_dpop_nonce"
		})
}

// proven sends a request with a DPoP proof, and once more when the server asks
// for its nonce and the body can be read again.
func (t *transport) proven(r *http.Request, token credential.ZitadelAccessToken) (*http.Response, error) {
	var again *http.Request
	if r.Body == nil || r.Body == http.NoBody || r.GetBody != nil {
		again = r.Clone(r.Context())
	}
	out, err := t.sender.Prove(r, &token, t.swapNonce(""))
	if err != nil {
		closeBody(r)
		return nil, err
	}
	res, err := t.base.RoundTrip(out)
	if err != nil {
		return nil, err
	}
	nonce := t.swapNonce(res.Header.Get("DPoP-Nonce"))
	if again == nil || !asksForNonce(res) {
		return res, nil
	}
	if again.GetBody != nil {
		if again.Body, err = again.GetBody(); err != nil {
			return res, nil
		}
	}
	if out, err = t.sender.Prove(again, &token, nonce); err != nil {
		closeBody(again)
		_ = res.Body.Close()
		return nil, err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
	_ = res.Body.Close()
	if res, err = t.base.RoundTrip(out); err == nil {
		t.swapNonce(res.Header.Get("DPoP-Nonce"))
	}
	return res, err
}
