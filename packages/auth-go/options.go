package auth

import (
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"slices"
	"time"

	"go.zitadel.com/auth/authorize"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/login"
	"go.zitadel.com/auth/logout"
	"go.zitadel.com/auth/metadata"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/session"
)

type settings struct {
	parts        ZitadelParts
	server       *metadata.ZitadelServerMetadata
	proofSender  proof.ZitadelProofSender
	dpop         jose.ZitadelSigner
	dpopGiven    bool
	receivers    []receiver
	defaultGuard guard.ZitadelGuard
	signingKeys  []jose.ZitadelPublicKey
	privateHosts []netip.Prefix
	address      func(*http.Request) string
	decorators   []func(ZitadelParts) ZitadelParts
}

type receiver struct {
	path    string
	handler logout.ZitadelLogoutReceiver
}

// ZitadelOption changes one part.
type ZitadelOption func(*settings)

// WithServerMetadata uses fixed server metadata instead of discovery.
func WithServerMetadata(m metadata.ZitadelServerMetadata) ZitadelOption {
	return func(s *settings) { s.server = &m }
}

// WithHTTPClient sends every call with this client.
func WithHTTPClient(c *http.Client) ZitadelOption {
	return func(s *settings) { s.parts.Services.HTTPClient = c }
}

// WithClock reads the time from the function.
func WithClock(now func() time.Time) ZitadelOption {
	return func(s *settings) { s.parts.Services.Clock = now }
}

// WithRandom reads random bytes from the reader, which must be crypto-safe
// outside tests.
func WithRandom(r io.Reader) ZitadelOption {
	return func(s *settings) { s.parts.Services.Random = r }
}

// WithCache replaces the memory cache. Several servers need a shared one.
func WithCache(c port.ZitadelCache) ZitadelOption {
	return func(s *settings) { s.parts.Services.Cache = c }
}

// WithLocker replaces the memory locker.
func WithLocker(l port.ZitadelLocker) ZitadelOption {
	return func(s *settings) { s.parts.Services.Locker = l }
}

// WithLogger writes log records to the logger. The default writes nothing
// secret to slog.Default.
func WithLogger(l *slog.Logger) ZitadelOption {
	return func(s *settings) { s.parts.Services.Logger = l }
}

// WithSessionSource replaces the cookie session.
func WithSessionSource(source session.ZitadelUserSessionSource) ZitadelOption {
	return func(s *settings) { s.parts.SessionSource = source }
}

// WithCredential proves the application in another way than the client secret.
func WithCredential(c credential.ZitadelCredential) ZitadelOption {
	return func(s *settings) { s.parts.Credential = c }
}

// WithAlgorithms sets the accepted signature algorithms.
func WithAlgorithms(a jose.ZitadelStandardAlgorithms) ZitadelOption {
	return func(s *settings) { s.parts.Algorithms = a }
}

// WithAuthorizeSteps adds steps to the login request.
func WithAuthorizeSteps(steps ...authorize.ZitadelAuthorizeStep) ZitadelOption {
	return func(s *settings) { s.parts.AuthorizeSteps = append(s.parts.AuthorizeSteps, steps...) }
}

// WithProofSender adds a proof to the requests of token clients.
func WithProofSender(sender proof.ZitadelProofSender) ZitadelOption {
	return func(s *settings) { s.proofSender = sender }
}

// WithDPoP binds the tokens of the application to the key of the signer, and
// sends a proof with each token, introspection and revocation request and each
// call with a token (RFC 9449). It cannot be used together with WithProofSender.
func WithDPoP(signer jose.ZitadelSigner) ZitadelOption {
	return func(s *settings) { s.dpop, s.dpopGiven = signer, true }
}

// WithLoginHooks runs the hooks after each login.
func WithLoginHooks(hooks ...login.ZitadelLoginHook) ZitadelOption {
	return func(s *settings) { s.parts.LoginHooks = append(s.parts.LoginHooks, hooks...) }
}

// WithLogoutReceiver serves a handler of logout messages. A name without a
// leading slash is a path next to the callback, such as "backchannel-logout".
func WithLogoutReceiver(path string, handler logout.ZitadelLogoutReceiver) ZitadelOption {
	return func(s *settings) { s.receivers = append(s.receivers, receiver{path, handler}) }
}

// WithTokenVerifier checks access tokens in another way.
func WithTokenVerifier(v dialect.ZitadelTokenVerifier) ZitadelOption {
	return func(s *settings) { s.parts.TokenVerifier = v }
}

// WithDecider answers the questions that the token cannot answer.
func WithDecider(d permission.ZitadelDecider) ZitadelOption {
	return func(s *settings) { s.parts.Decider = d }
}

// WithDefaultGuard replaces the guard that DefaultGuard returns.
func WithDefaultGuard(g guard.ZitadelGuard) ZitadelOption {
	return func(s *settings) { s.defaultGuard = g }
}

// WithDialect reads another ZITADEL version. Without it the hosted login reads the
// next version, and any other application reads v4.
func WithDialect(d dialect.ZitadelDialect) ZitadelOption {
	return func(s *settings) { s.parts.Dialect = d }
}

// WithSigningKeys checks tokens with these keys, not with the keys of the
// server.
func WithSigningKeys(keys ...jose.ZitadelPublicKey) ZitadelOption {
	return func(s *settings) { s.signingKeys = slices.Clone(keys) }
}

// WithAllowedPrivateHosts allows addresses in private networks when they come
// from a remote document.
func WithAllowedPrivateHosts(prefixes ...netip.Prefix) ZitadelOption {
	return func(s *settings) { s.privateHosts = slices.Clone(prefixes) }
}

// WithClientAddress tells the proxy of the hosted mode the address that a
// request came from, such as from a header of a platform. Without it, or when it
// returns an empty string, the address of the connection is used.
func WithClientAddress(address func(*http.Request) string) ZitadelOption {
	return func(s *settings) { s.address = address }
}

// WithDecorator wraps the parts after all other options.
func WithDecorator(decorate func(ZitadelParts) ZitadelParts) ZitadelOption {
	return func(s *settings) { s.decorators = append(s.decorators, decorate) }
}
