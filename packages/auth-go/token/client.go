package token

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/wire"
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
	return &http.Client{Transport: t}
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
		return nil, failure.ConfigInvalid("resource")
	}
	token, err := t.source.Token(r.Context())
	if err != nil {
		closeBody(r)
		return nil, err
	}
	out := r.Clone(r.Context())
	if t.sender != nil {
		if out, err = t.sender.Prove(out, &token, ""); err != nil {
			closeBody(r)
			return nil, err
		}
	} else {
		out.Header.Set("Authorization", "Bearer "+token.Reveal())
	}
	return t.base.RoundTrip(out)
}
