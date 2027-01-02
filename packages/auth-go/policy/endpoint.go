package policy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"weak"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/yosida95/uritemplate/v3"
	"go.zitadel.com/auth"
	"go.zitadel.com/auth/authorize"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/binding"
	"go.zitadel.com/auth/internal/bridge"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/ids"
	"go.zitadel.com/auth/internal/observe"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/resource"
	"go.zitadel.com/auth/telemetry"
)

const (
	protectedPrefix = "/.well-known/oauth-protected-resource"
	serverPath      = "/.well-known/oauth-authorization-server"
	principalKey    = "zitadel.principal"
	defaultLimit    = 1 << 20
)

type endpointOptions struct {
	streamable *mcp.StreamableHTTPOptions
	url        identifier.ZitadelResourceURL
	audiences  []identifier.ZitadelAudience
	scopes     []identifier.ZitadelScope
	callers    []dialect.ZitadelPrincipalKind
	proofs     []proof.ZitadelProofChecker
	hosts      []string
	mfa        []string
	bodyLimit  int64
	anonymous  bool
	everyone   bool
	introspect bool
	origins    []string

	consentOrigins []string
}

// ZitadelPolicyOption changes an endpoint.
type ZitadelPolicyOption func(*endpointOptions)

// WithStreamableHTTPOptions configures the endpoint of the SDK.
func WithStreamableHTTPOptions(o *mcp.StreamableHTTPOptions) ZitadelPolicyOption {
	return func(g *endpointOptions) { g.streamable = o }
}

// WithResourceURL sets the public address of the MCP endpoint. It is required.
func WithResourceURL(address identifier.ZitadelResourceURL) ZitadelPolicyOption {
	return func(g *endpointOptions) { g.url = address }
}

// WithConsentOrigins adds https origins, such as "https://consent.example.com",
// besides the login server, whose consent pages AskConsent may link to.
func WithConsentOrigins(origins ...string) ZitadelPolicyOption {
	return func(g *endpointOptions) { g.consentOrigins = append(g.consentOrigins, origins...) }
}

// WithAudiences accepts these audiences instead of the address of the endpoint.
func WithAudiences(audiences ...identifier.ZitadelAudience) ZitadelPolicyOption {
	return func(g *endpointOptions) { g.audiences = append(g.audiences, audiences...) }
}

// WithScopes needs the scopes for every call with a token.
func WithScopes(scopes ...identifier.ZitadelScope) ZitadelPolicyOption {
	return func(g *endpointOptions) { g.scopes = append(g.scopes, scopes...) }
}

// WithCallers sets the accepted kinds of caller. The default is users only.
func WithCallers(kinds ...dialect.ZitadelPrincipalKind) ZitadelPolicyOption {
	return func(g *endpointOptions) { g.callers = slices.Clone(kinds) }
}

// WithProofs checks a proof on every request with a token.
func WithProofs(checkers ...proof.ZitadelProofChecker) ZitadelPolicyOption {
	return func(g *endpointOptions) { g.proofs = append(g.proofs, checkers...) }
}

// WithHosts sets the accepted Host headers. The default is the host of the
// resource address.
func WithHosts(hosts ...string) ZitadelPolicyOption {
	return func(g *endpointOptions) { g.hosts = slices.Clone(hosts) }
}

// WithAllowedOrigins accepts requests of web pages of these origins, such as
// "https://app.example.com". The origin of the resource address is always
// accepted. A request with any other Origin header is refused with 403.
func WithAllowedOrigins(origins ...string) ZitadelPolicyOption {
	return func(g *endpointOptions) { g.origins = append(g.origins, origins...) }
}

// WithMFAAcrValues sets the acr values that count as two factors.
func WithMFAAcrValues(values ...string) ZitadelPolicyOption {
	return func(g *endpointOptions) { g.mfa = slices.Clone(values) }
}

// WithBodyLimit sets the largest request body, from 64 KiB to 16 MiB.
func WithBodyLimit(bytes int64) ZitadelPolicyOption {
	return func(g *endpointOptions) { g.bodyLimit = bytes }
}

// WithAnonymousListing lets callers without a token list the entries. It is on
// by default.
func WithAnonymousListing(allowed bool) ZitadelPolicyOption {
	return func(g *endpointOptions) { g.anonymous = allowed }
}

// WithVisibleToEveryone shows every entry in the lists to every caller who can
// list, also to one who cannot call it. It is off by default. The
// VisibleToEveryone field of a policy overrides it for its entry. It never allows
// a call.
func WithVisibleToEveryone(everyone bool) ZitadelPolicyOption {
	return func(g *endpointOptions) { g.everyone = everyone }
}

// WithIntrospection asks ZITADEL about every token.
func WithIntrospection() ZitadelPolicyOption {
	return func(g *endpointOptions) { g.introspect = true }
}

// ZitadelMCPEndpoint is the handler in front of the MCP endpoint. Mount it at the
// endpoint and at the two well-known paths.
type ZitadelMCPEndpoint struct {
	auth     *auth.ZitadelAuth
	factory  func(*http.Request) *mcp.Server
	options  endpointOptions
	resource *resource.ZitadelProtectedResource
	address  *url.URL
	next     http.Handler
	idle     time.Duration

	mu       sync.Mutex
	sessions map[string]*endpointSession
	lists    map[*mcp.Server]*serverLists
	filtered map[weak.Pointer[mcp.Server]]*sync.Once
}

type serverKey struct{}

// MCP builds the endpoint. It is the function form of Serve.
func MCP(a *auth.ZitadelAuth, factory func(*http.Request) *mcp.Server, opts ...ZitadelPolicyOption) (*ZitadelMCPEndpoint, error) {
	return Serve(a, factory, opts...)
}

// Serve builds the endpoint. The factory gives the server of a request, as in
// the SDK.
func Serve(a *auth.ZitadelAuth, factory func(*http.Request) *mcp.Server, opts ...ZitadelPolicyOption) (*ZitadelMCPEndpoint, error) {
	if a == nil || factory == nil {
		return nil, fail.ConfigInvalid("server")
	}
	o := endpointOptions{callers: []dialect.ZitadelPrincipalKind{dialect.UserKind()}, bodyLimit: defaultLimit, anonymous: true}
	for _, f := range opts {
		f(&o)
	}
	if o.bodyLimit < 64<<10 || o.bodyLimit > 16<<20 {
		return nil, fail.ConfigInvalid("bodyLimit")
	}
	for _, origin := range o.consentOrigins {
		if u, err := url.Parse(origin); err != nil || consentOrigin(u) == "" || consentOrigin(u) != origin {
			return nil, fail.ConfigInvalid("consentOrigins")
		}
	}
	if o.mfa == nil {
		o.mfa = a.Config().MFAAcrValues
	}
	ro := []resource.ZitadelResourceOption{
		resource.WithAudiences(o.audiences...), resource.WithScopes(o.scopes...),
		resource.WithCallers(o.callers...), resource.WithProofs(o.proofs...),
	}
	if _, dpop := binding.Scheme(o.proofs); dpop && !binding.AllowsBearer(o.proofs) && o.anonymous {
		// Without bearer tokens nothing is served to a caller without one.
		return nil, fail.ConfigInvalid("anonymousListing")
	}
	if o.introspect {
		ro = append(ro, resource.WithIntrospection())
	}
	protected, err := a.Resource(o.url, ro...)
	if err != nil {
		return nil, err
	}
	address, err := url.Parse(string(o.url))
	if err != nil {
		return nil, fail.ConfigInvalid("resourceUrl")
	}
	if len(o.hosts) == 0 {
		o.hosts = []string{address.Host}
	}
	for i, host := range o.hosts {
		o.hosts[i] = portless(address.Scheme, host)
	}
	if len(o.audiences) > 0 {
		bridge.Internals(a).Services.Logger.Warn("the MCP server accepts a shared audience")
	}
	g := &ZitadelMCPEndpoint{auth: a, factory: factory, options: o, resource: protected, address: address, sessions: map[string]*endpointSession{},
		lists: map[*mcp.Server]*serverLists{}, filtered: map[weak.Pointer[mcp.Server]]*sync.Once{}}
	streamable := mcp.StreamableHTTPOptions{}
	if o.streamable != nil {
		streamable = *o.streamable
	}
	// Idle sessions must end, or callers without a token could fill the memory.
	if !streamable.Stateless && streamable.SessionTimeout == 0 {
		streamable.SessionTimeout = sessionTimeout
	}
	g.idle = streamable.SessionTimeout
	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		s, _ := r.Context().Value(serverKey{}).(*mcp.Server)
		return s
	}, &streamable)
	// The SDK reads the caller from its own context value, and binds a session
	// to the user of it.
	authenticated := sdkauth.RequireBearerToken(func(ctx context.Context, _ string, _ *http.Request) (*sdkauth.TokenInfo, error) {
		p, ok := guard.PrincipalFrom(ctx)
		if !ok {
			return nil, sdkauth.ErrInvalidToken
		}
		expires, ok := p.Claims().Time("exp")
		if !ok {
			expires = time.Now().Add(time.Minute)
		}
		// The endpoint already checked the expiry with its own clock and leeway.
		if soonest := time.Now().Add(time.Minute); expires.Before(soonest) {
			expires = soonest
		}
		return &sdkauth.TokenInfo{
			UserID: string(p.ID()), Scopes: ids.Strings(p.Scopes()), Expiration: expires,
			Extra: map[string]any{principalKey: p},
		}, nil
	}, nil)(handler)
	g.next = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := guard.PrincipalFrom(r.Context()); ok {
			// The SDK reads the Bearer scheme only. The endpoint already checked
			// the proof, so the SDK gets a copy with the other scheme.
			if token, scheme, err := binding.Token(r); err == nil && scheme == binding.DPoP {
				r = r.Clone(r.Context())
				r.Header.Set("Authorization", binding.Bearer+" "+token)
			}
			authenticated.ServeHTTP(w, r)
			return
		}
		handler.ServeHTTP(w, r)
	})
	return g, nil
}

// CallerFrom returns the caller of an MCP request.
func CallerFrom(req mcp.Request) (dialect.ZitadelPrincipal, bool) {
	if req == nil {
		return dialect.ZitadelPrincipal{}, false
	}
	extra := req.GetExtra()
	if extra == nil || extra.TokenInfo == nil {
		return dialect.ZitadelPrincipal{}, false
	}
	p, ok := extra.TokenInfo.Extra[principalKey].(dialect.ZitadelPrincipal)
	return p, ok
}

// ServeHTTP serves the discovery documents and guards the endpoint.
func (g *ZitadelMCPEndpoint) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !g.hostAllowed(r.Host) {
		http.Error(w, http.StatusText(http.StatusMisdirectedRequest), http.StatusMisdirectedRequest)
		return
	}
	protected := protectedPrefix + strings.TrimSuffix(g.address.Path, "/")
	switch {
	// The well-known documents are public, so every page can ask for them.
	case (r.URL.Path == protected || r.URL.Path == serverPath) && r.Method == http.MethodOptions:
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
		h.Set("Access-Control-Allow-Headers", "*")
		w.WriteHeader(http.StatusNoContent)
	case r.URL.Path == protected:
		document := g.resource.Document()
		document.ScopesSupported = append(document.ScopesSupported, g.ruleScopes(r)...)
		slices.Sort(document.ScopesSupported)
		document.ScopesSupported = slices.Compact(document.ScopesSupported)
		document.ServeHTTP(w, r)
	case r.URL.Path == serverPath:
		g.serverMetadata(w, r)
	case g.crossOrigin(w, r):
	default:
		g.endpoint(w, r)
	}
}

// crossOrigin checks the Origin header, which a browser sends for a web page
// (the MCP specification asks for it against DNS rebinding). It reports whether
// it answered the request: a refusal, or the preflight of an accepted origin.
func (g *ZitadelMCPEndpoint) crossOrigin(w http.ResponseWriter, r *http.Request) bool {
	values := r.Header.Values("Origin")
	if len(values) == 0 {
		return false
	}
	own := g.address.Scheme + "://" + g.address.Host
	if len(values) != 1 || !slices.ContainsFunc(append([]string{own}, g.options.origins...), func(o string) bool {
		return strings.EqualFold(portlessOrigin(o), portlessOrigin(values[0]))
	}) {
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		return true
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", values[0])
	h.Add("Vary", "Origin")
	h.Set("Access-Control-Expose-Headers", sessionHeader+", WWW-Authenticate, DPoP-Nonce")
	if r.Method != http.MethodOptions || r.Header.Get("Access-Control-Request-Method") == "" {
		return false
	}
	h.Set("Access-Control-Allow-Methods", "GET, POST, DELETE")
	allowed := []string{"Authorization", "Content-Type", "Accept", "DPoP", "Last-Event-ID",
		sessionHeader, "Mcp-Protocol-Version", "Mcp-Method", "Mcp-Name"}
	// A tool can name headers of its own, which all start with Mcp-Param-.
	for name := range strings.SplitSeq(r.Header.Get("Access-Control-Request-Headers"), ",") {
		if name = strings.TrimSpace(name); strings.HasPrefix(strings.ToLower(name), "mcp-param-") {
			allowed = append(allowed, name)
		}
	}
	h.Set("Access-Control-Allow-Headers", strings.Join(allowed, ", "))
	h.Set("Access-Control-Max-Age", "600")
	w.WriteHeader(http.StatusNoContent)
	return true
}

// portless drops the default port of a scheme from a host.
func portless(scheme, host string) string {
	switch strings.ToLower(scheme) {
	case "https", "wss":
		return strings.TrimSuffix(host, ":443")
	case "http", "ws":
		return strings.TrimSuffix(host, ":80")
	}
	return host
}

// portlessOrigin is an origin without a final slash and a default port.
func portlessOrigin(origin string) string {
	origin = strings.TrimSuffix(origin, "/")
	scheme, _, _ := strings.Cut(origin, "://")
	return portless(scheme, origin)
}

func (g *ZitadelMCPEndpoint) hostAllowed(host string) bool {
	host = portless(g.address.Scheme, host)
	return slices.ContainsFunc(g.options.hosts, func(allowed string) bool {
		return strings.EqualFold(allowed, host)
	})
}

// serverMetadata is for clients that look for the login server at the MCP
// server.
func (g *ZitadelMCPEndpoint) serverMetadata(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	m, err := g.auth.Metadata(r.Context())
	if err != nil {
		http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
		return
	}
	document, err := m.Document()
	if err != nil {
		http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_, _ = w.Write(document)
}

func (g *ZitadelMCPEndpoint) endpoint(w http.ResponseWriter, r *http.Request) {
	var m message
	var body []byte
	if r.Method == http.MethodPost {
		var err error
		body, err = io.ReadAll(http.MaxBytesReader(w, r.Body, g.options.bodyLimit))
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			http.Error(w, http.StatusText(http.StatusRequestEntityTooLarge), http.StatusRequestEntityTooLarge)
			return
		}
		if err == nil {
			m, err = parse(body)
		}
		if err != nil {
			http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		r.ContentLength = int64(len(body))
	}
	// The tool is named in the span only when the server knows it, because any
	// other name is free text of the caller.
	tool := ""
	if m.method == "tools/call" {
		ctx, end := observe.Start(r.Context(), bridge.Internals(g.auth).Services.Observer, telemetry.SpanMCPCall)
		status := &statusWriter{ResponseWriter: w}
		w = status
		defer func() {
			attributes := []telemetry.ZitadelAttribute{{Key: telemetry.AttributeMCPMethod, Value: m.method}}
			if tool != "" {
				attributes = append(attributes, telemetry.ZitadelAttribute{Key: telemetry.AttributeMCPTool, Value: tool})
			}
			end(status.failure(), attributes...)
		}()
		r = r.WithContext(ctx)
	}
	server, known := g.server(r)
	if !known {
		http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
		return
	}
	targets, err := named(m)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	// The token is checked before the policies are read, so that a caller without
	// one learns nothing about the entries.
	var principal dialect.ZitadelPrincipal
	present := r.Header.Get("Authorization") != "" || r.URL.Query().Has("access_token")
	_, scheme, _ := binding.Token(r)
	if present {
		// The htu of a proof is the resource address, wherever the endpoint is
		// mounted.
		checked := r
		if _, dpop := binding.Scheme(g.options.proofs); dpop {
			checked = r.WithContext(r.Context())
			u := *r.URL
			u.Path, u.RawPath = g.address.Path, g.address.RawPath
			checked.URL = &u
		}
		result := g.resource.Guard().Decide(checked)
		r.Body = checked.Body
		if !result.Allowed() {
			refused(w, result.Code())
			result.Write(w, r)
			return
		}
		principal, _ = result.Principal()
		// It adds the headers of the proof, such as a new DPoP-Nonce.
		result.Write(w, r)
		r = r.WithContext(result.Context(r.Context()))
		if expires, ok := principal.Claims().Time("exp"); ok && r.Method == http.MethodGet {
			ctx, cancel := context.WithDeadline(r.Context(), expires)
			defer cancel()
			r = r.WithContext(ctx)
		}
	}
	id := r.Header.Get(sessionHeader)
	if g.stateless() {
		id = ""
	}
	// A session stays with the caller who opened it. Somebody else learns
	// nothing about it: the answer is the one for an unknown session.
	foreign := id != "" && !g.claim(id, principal)
	if foreign && present {
		refused(w, failure.CodePermissionMissing)
		http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
		return
	}
	// A method that the endpoint does not know, and that names an entry, cannot
	// be resolved.
	if namesUnknownEntry(m) {
		if !present {
			g.challenge(w, http.StatusUnauthorized, failure.ZitadelChallenge{Scope: g.needed(ZitadelPolicy{})}, scheme, false)
			return
		}
		refused(w, failure.CodePermissionMissing)
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		return
	}
	for _, target := range targets {
		found, err := g.rule(r.Context(), server, target)
		if err == nil && m.method == "tools/call" {
			tool = m.name
		}
		// Every rule that the entry is under must pass.
		ruled, public, bound := false, len(found) > 0, false
		var first ZitadelPolicy
		var names []string
		for _, e := range found {
			if err == nil && e.hasRule {
				err = g.provable(e.rule)
			}
			if !e.hasRule || !e.rule.Public {
				if public {
					first = e.rule
				}
				public = false
			}
			ruled = ruled || e.hasRule
			bound = bound || e.rule.Proof == ProofDPoP()
			names = append(names, e.names...)
		}
		public = public && err == nil
		// A GET and a DELETE carry no message: they read the stream of a session
		// and end it.
		stream := r.Method == http.MethodGet || r.Method == http.MethodDelete
		if !present && !public && (err != nil || !g.options.anonymous || !stream && !open(target.method) || ruled) {
			g.challenge(w, http.StatusUnauthorized, failure.ZitadelChallenge{Scope: g.needed(first)}, scheme, bound)
			return
		}
		if err != nil {
			g.broken(w, err)
			return
		}
		// A token that reached this point with the DPoP scheme is bound and
		// proven.
		if bound && scheme != binding.DPoP {
			g.challenge(w, http.StatusUnauthorized,
				failure.ZitadelChallenge{Error: "invalid_token", Scope: g.needed(first)}, scheme, true)
			return
		}
		for _, e := range found {
			if e.hasRule && !e.rule.Public && !g.allow(r.Context(), w, principal, e.rule, target, scheme) {
				return
			}
		}
		if (m.method == "tools/call" || m.method == "prompts/get") && misspelled(target.arguments, names) {
			http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
			return
		}
	}
	// A call that needs a token got its challenge above. Everything else that a
	// caller without one sends to somebody's session learns nothing about it.
	if foreign {
		refused(w, failure.CodePermissionMissing)
		http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
		return
	}
	if r.Method == http.MethodGet && !present && id != "" {
		ctx, done, ok := g.anonymousStream(r.Context(), id)
		if !ok {
			http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		defer done()
		r = r.WithContext(ctx)
	}
	out := &sessionWriter{ResponseWriter: w, before: func(status int) {
		g.remember(r, status, w.Header().Get(sessionHeader), server, principal)
	}}
	g.next.ServeHTTP(out, r.WithContext(context.WithValue(r.Context(), serverKey{}, server)))
	out.commit(http.StatusOK)
}

// namesUnknownEntry reports a method that the endpoint does not know and that
// names an entry.
func namesUnknownEntry(m message) bool {
	switch m.method {
	case "", "tools/call", "prompts/get", "resources/read", "resources/subscribe", "resources/unsubscribe", "completion/complete":
		return false
	}
	if open(m.method) {
		return false
	}
	return slices.ContainsFunc([]string{"name", "uri", "ref"}, func(key string) bool {
		_, set := m.params[key]
		return set
	})
}

// needed are the scopes that a challenge names.
func (g *ZitadelMCPEndpoint) needed(rule ZitadelPolicy) []string {
	out := append(ids.Strings(g.options.scopes), rule.Scopes...)
	slices.Sort(out)
	return slices.Compact(out)
}

// sessionWriter learns the session before the client can see the answer, so
// that the next request of the client finds it.
type sessionWriter struct {
	http.ResponseWriter
	before    func(status int)
	committed bool
}

func (w *sessionWriter) commit(status int) {
	if !w.committed {
		w.committed = true
		w.before(status)
	}
}

func (w *sessionWriter) WriteHeader(status int) {
	if status >= http.StatusOK {
		w.commit(status)
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *sessionWriter) Write(p []byte) (int, error) {
	w.commit(http.StatusOK)
	return w.ResponseWriter.Write(p)
}

// Flush sends buffered data, which event streams need.
func (w *sessionWriter) Flush() {
	w.commit(http.StatusOK)
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap gives http.ResponseController the writer below.
func (w *sessionWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

const (
	sessionHeader = "Mcp-Session-Id"
	maxSessions   = 10000
	// maxSessionsPerOwner bounds the sessions of one owner, as the memory stores do.
	maxSessionsPerOwner = 100
	// maxAnonymous bounds the sessions that were opened without a token.
	maxAnonymous   = 1000
	sessionTimeout = 30 * time.Minute
	// maxSubscriptions bounds the resources of one subscriptions/listen.
	maxSubscriptions = 19
)

// endpointSession is what the endpoint keeps about one session of the SDK.
type endpointSession struct {
	server *mcp.Server
	// owner is the caller who opened it, empty without a token.
	owner string
	seen  time.Time
	// streams are the open GET requests that came without a token.
	streams map[*endpointStream]struct{}
}

// endpointStream is one of them.
type endpointStream struct {
	end   context.CancelFunc
	ended chan struct{}
}

// anonymousStream notes a stream that was opened without a token, so that the
// claim of its session can end it. It reports false when the session has an
// owner by now.
func (g *ZitadelMCPEndpoint) anonymousStream(ctx context.Context, id string) (context.Context, func(), bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.sessions[id]
	if !ok || s.owner != "" {
		return nil, nil, false
	}
	ctx, cancel := context.WithCancel(ctx)
	stream := &endpointStream{end: cancel, ended: make(chan struct{})}
	if s.streams == nil {
		s.streams = map[*endpointStream]struct{}{}
	}
	s.streams[stream] = struct{}{}
	return ctx, func() {
		cancel()
		g.mu.Lock()
		delete(s.streams, stream)
		g.mu.Unlock()
		close(stream.ended)
	}, true
}

// owner names whose session it is: the issuer, the application and the user.
func owner(p dialect.ZitadelPrincipal) string {
	if p.IsZero() {
		return ""
	}
	claims := p.Claims()
	client := claims.String("client_id")
	if client == "" {
		client = claims.String("azp")
	}
	// Strings always encode.
	name, _ := json.Marshal([]string{string(p.Kind()), claims.String("iss"), client, string(p.ID())})
	return string(name)
}

func (g *ZitadelMCPEndpoint) stateless() bool {
	return g.options.streamable != nil && g.options.streamable.Stateless
}

// server returns the server whose policies apply: in a session it is the server
// that the session was opened with, which the SDK keeps too.
func (g *ZitadelMCPEndpoint) server(r *http.Request) (*mcp.Server, bool) {
	if id := r.Header.Get(sessionHeader); id != "" && !g.stateless() {
		g.mu.Lock()
		defer g.mu.Unlock()
		s, ok := g.sessions[id]
		if !ok {
			return nil, false
		}
		return s.server, true
	}
	s := g.factory(r)
	if s != nil {
		g.filter(s)
	}
	return s, s != nil
}

// claim reports whether the session belongs to the caller. The first caller with
// a token claims a session that was opened without one, so that a client can log
// in without a new session. After that the owner never changes. The claim ends
// the streams that were opened without a token, before anything of the owner can
// reach them.
func (g *ZitadelMCPEndpoint) claim(id string, p dialect.ZitadelPrincipal) bool {
	var streams []*endpointStream
	// This runs after the lock is released, which a stream needs to end.
	defer func() {
		for _, stream := range streams {
			stream.end()
			<-stream.ended
		}
	}()
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.sessions[id]
	if !ok {
		return false
	}
	if s.owner == "" && !p.IsZero() {
		s.owner = owner(p)
		streams = slices.Collect(maps.Keys(s.streams))
	}
	if s.owner != owner(p) {
		return false
	}
	s.seen = time.Now()
	return true
}

// dropped is a session that the endpoint no longer keeps.
type dropped struct {
	id      string
	session *endpointSession
}

// makeRoom forgets the sessions that the SDK closed as idle and, while there is
// no room for one more, the one that was used longest ago: among those without
// a token when anonymous is true, else among all. It needs the lock.
func (g *ZitadelMCPEndpoint) makeRoom(anonymous bool) []dropped {
	var out []dropped
	limit := maxSessions
	if anonymous {
		limit = maxAnonymous
	}
	for {
		count, oldest := 0, ""
		for id, s := range g.sessions {
			if time.Since(s.seen) > g.idle && g.idle > 0 && s.owner == "" {
				delete(g.sessions, id)
				continue
			}
			if anonymous && s.owner != "" {
				continue
			}
			count++
			if oldest == "" || s.seen.Before(g.sessions[oldest].seen) {
				oldest = id
			}
		}
		if count < limit {
			return out
		}
		out = append(out, dropped{oldest, g.sessions[oldest]})
		delete(g.sessions, oldest)
	}
}

// makeRoomFor forgets the oldest sessions of one owner until that owner has
// room for one more, so that one owner cannot evict the sessions of others. It
// needs the lock.
func (g *ZitadelMCPEndpoint) makeRoomFor(name string) []dropped {
	var out []dropped
	for {
		count, oldest := 0, ""
		for id, s := range g.sessions {
			if s.owner != name {
				continue
			}
			count++
			if oldest == "" || s.seen.Before(g.sessions[oldest].seen) {
				oldest = id
			}
		}
		if count < maxSessionsPerOwner {
			return out
		}
		out = append(out, dropped{oldest, g.sessions[oldest]})
		delete(g.sessions, oldest)
	}
}

// end closes a dropped session in the SDK too, which would else keep it until
// it is idle.
func (g *ZitadelMCPEndpoint) end(d dropped) {
	g.mu.Lock()
	streams := slices.Collect(maps.Keys(d.session.streams))
	g.mu.Unlock()
	for _, stream := range streams {
		stream.end()
	}
	for session := range d.session.server.Sessions() {
		if session.ID() == d.id {
			// Close waits for the running calls of the session.
			go func() { _ = session.Close() }()
		}
	}
}

func (g *ZitadelMCPEndpoint) remember(r *http.Request, status int, opened string, server *mcp.Server, p dialect.ZitadelPrincipal) {
	if g.stateless() || status < http.StatusOK || status >= http.StatusMultipleChoices {
		return
	}
	var out []dropped
	// This runs after the lock is released, which ending a session needs.
	defer func() {
		for _, d := range out {
			g.end(d)
		}
	}()
	g.mu.Lock()
	defer g.mu.Unlock()
	if r.Method == http.MethodDelete {
		delete(g.sessions, r.Header.Get(sessionHeader))
		return
	}
	if opened == "" || r.Header.Get(sessionHeader) != "" {
		return
	}
	// A dropped session gets 404 and the client opens a new one.
	if p.IsZero() {
		out = g.makeRoom(true)
	} else {
		out = g.makeRoomFor(owner(p))
	}
	out = append(out, g.makeRoom(false)...)
	g.sessions[opened] = &endpointSession{server: server, owner: owner(p), seen: time.Now()}
}

// ruleScopes are the scopes of every policy, for the discovery document.
func (g *ZitadelMCPEndpoint) ruleScopes(r *http.Request) []identifier.ZitadelScope {
	server := g.factory(r)
	if server == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(r.Context(), bridge.Internals(g.auth).Services.Timeout)
	defer cancel()
	var out []identifier.ZitadelScope
	err := g.serverLists(server).use(ctx, server, func(e entries) error {
		metas := slices.Concat(slices.Collect(maps.Values(e.tools)), slices.Collect(maps.Values(e.prompts)),
			slices.Collect(maps.Values(e.resources)))
		for _, template := range e.templates {
			metas = append(metas, template.Meta)
		}
		for _, meta := range metas {
			if rule, ok, err := parseRule(meta); ok && err == nil {
				out = append(out, ids.From[identifier.ZitadelScope](rule.Scopes)...)
			}
		}
		return nil
	})
	if err != nil {
		bridge.Internals(g.auth).Services.Logger.Error("the scopes of the policies cannot be read", "code", failure.CodeOf(err))
	}
	return out
}

// maxServers bounds the cache for a factory that returns a new server for each
// request.
const maxServers = 128

// entries are the lists of one server: the _meta of each entry.
type entries struct {
	tools, prompts, resources map[string]mcp.Meta
	// arguments are the names that a tool or prompt declares.
	arguments map[string][]string
	templates []*mcp.ResourceTemplate
}

// serverLists keeps the lists of one server. It holds one in-memory client
// session, which reads them again after a list_changed notification.
type serverLists struct {
	stale atomic.Bool

	mu      sync.Mutex
	session *mcp.ClientSession
	close   func()
	read    *entries
	closed  bool
	// missed is when an unknown entry last made the lists be read again.
	missed time.Time
}

func (g *ZitadelMCPEndpoint) serverLists(server *mcp.Server) *serverLists {
	g.mu.Lock()
	defer g.mu.Unlock()
	if l, ok := g.lists[server]; ok {
		return l
	}
	for other, l := range g.lists {
		if len(g.lists) < maxServers {
			break
		}
		delete(g.lists, other)
		go l.shut()
	}
	l := &serverLists{}
	g.lists[server] = l
	return l
}

func (l *serverLists) shut() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
	l.drop()
}

func (l *serverLists) drop() {
	if l.close != nil {
		l.close()
	}
	l.session, l.close, l.read = nil, nil, nil
}

// relistInterval limits how often an unknown entry makes the lists be read
// again, because any caller can name one.
const relistInterval = time.Second

// use gives the lists to look, and reads them first when there are none, when
// the server reported a change, or when look finds no entry and no unknown
// entry did so shortly before.
func (l *serverLists) use(ctx context.Context, server *mcp.Server, look func(entries) error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.read != nil && !l.stale.Load() {
		if err := look(*l.read); !errors.Is(err, errUnknownEntry) || time.Since(l.missed) < relistInterval {
			return err
		}
		l.missed = time.Now()
		// A new session learns a kind of entry that the server did not have.
		l.drop()
	}
	// An entry that was evicted is used once and closed again.
	if l.closed {
		defer l.drop()
	}
	if l.session == nil {
		session, done, err := l.connect(context.WithoutCancel(ctx), server)
		if err != nil {
			return err
		}
		l.session, l.close = session, done
	}
	l.stale.Store(false)
	read, err := list(ctx, l.session)
	if err != nil {
		l.drop()
		return err
	}
	l.read = &read
	return look(read)
}

// connect opens an in-memory session to read the lists of a server.
func (l *serverLists) connect(ctx context.Context, server *mcp.Server) (*mcp.ClientSession, func(), error) {
	serverSide, clientSide := mcp.NewInMemoryTransports()
	serving, err := server.Connect(ctx, serverSide, nil)
	if err != nil {
		return nil, nil, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "endpoint", Version: "1"}, &mcp.ClientOptions{
		ToolListChangedHandler:     func(context.Context, *mcp.ToolListChangedRequest) { l.stale.Store(true) },
		PromptListChangedHandler:   func(context.Context, *mcp.PromptListChangedRequest) { l.stale.Store(true) },
		ResourceListChangedHandler: func(context.Context, *mcp.ResourceListChangedRequest) { l.stale.Store(true) },
	})
	session, err := client.Connect(ctx, clientSide, nil)
	if err != nil {
		_ = serving.Close()
		return nil, nil, err
	}
	return session, func() { _ = session.Close(); _ = serving.Close() }, nil
}

func list(ctx context.Context, session *mcp.ClientSession) (entries, error) {
	e := entries{tools: map[string]mcp.Meta{}, prompts: map[string]mcp.Meta{}, resources: map[string]mcp.Meta{},
		arguments: map[string][]string{}}
	capabilities := session.InitializeResult().Capabilities
	var err error
	if capabilities.Tools != nil {
		err = pages(func(cursor string) (string, error) {
			page, err := session.ListTools(ctx, &mcp.ListToolsParams{Cursor: cursor})
			if err != nil {
				return "", err
			}
			for _, tool := range page.Tools {
				e.tools[tool.Name] = tool.Meta
				e.arguments["tool/"+tool.Name] = properties(tool.InputSchema, nil)
			}
			return page.NextCursor, nil
		})
	}
	if err == nil && capabilities.Prompts != nil {
		err = pages(func(cursor string) (string, error) {
			page, err := session.ListPrompts(ctx, &mcp.ListPromptsParams{Cursor: cursor})
			if err != nil {
				return "", err
			}
			for _, prompt := range page.Prompts {
				e.prompts[prompt.Name] = prompt.Meta
				for _, a := range prompt.Arguments {
					e.arguments["prompt/"+prompt.Name] = append(e.arguments["prompt/"+prompt.Name], a.Name)
				}
			}
			return page.NextCursor, nil
		})
	}
	if err == nil && capabilities.Resources != nil {
		err = pages(func(cursor string) (string, error) {
			page, err := session.ListResources(ctx, &mcp.ListResourcesParams{Cursor: cursor})
			if err != nil {
				return "", err
			}
			for _, r := range page.Resources {
				e.resources[r.URI] = r.Meta
			}
			return page.NextCursor, nil
		})
		if err == nil {
			err = pages(func(cursor string) (string, error) {
				page, err := session.ListResourceTemplates(ctx, &mcp.ListResourceTemplatesParams{Cursor: cursor})
				if err != nil {
					return "", err
				}
				e.templates = append(e.templates, page.ResourceTemplates...)
				return page.NextCursor, nil
			})
		}
	}
	if err != nil {
		return entries{}, err
	}
	return e, nil
}

// maxPages bounds the pages of one list. A longer list is refused, because a
// part of it would miss policies.
const maxPages = 100

var errTooManyPages = errors.New("the list has too many pages")

// pages calls next for each page of a list, from the first one.
func pages(next func(cursor string) (string, error)) error {
	cursor := ""
	for range maxPages {
		var err error
		if cursor, err = next(cursor); err != nil || cursor == "" {
			return err
		}
	}
	return errTooManyPages
}

// properties are the names of all properties of a JSON schema.
func properties(schema any, out []string) []string {
	switch v := schema.(type) {
	case map[string]any:
		if declared, ok := v["properties"].(map[string]any); ok {
			out = slices.AppendSeq(out, maps.Keys(declared))
		}
		for _, item := range v {
			out = properties(item, out)
		}
	case []any:
		for _, item := range v {
			out = properties(item, out)
		}
	}
	return out
}

// misspelled reports a key that differs from a known name only in its letter
// case. A handler that decodes without case would read it, and the endpoint not.
func misspelled(value any, names []string) bool {
	switch v := value.(type) {
	case map[string]any:
		for key, item := range v {
			if !slices.Contains(names, key) && slices.ContainsFunc(names, func(n string) bool { return fold(n) == fold(key) }) {
				return true
			}
			if misspelled(item, names) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(v, func(item any) bool { return misspelled(item, names) })
	}
	return false
}

// named returns the message once for itself and once for every resource that
// it subscribes to.
func named(m message) ([]message, error) {
	out := []message{m}
	if m.method != "subscriptions/listen" {
		return out, nil
	}
	notifications, ok := m.params["notifications"].(map[string]any)
	if !ok && m.params["notifications"] != nil {
		return nil, errMessage
	}
	raw := notifications["resourceSubscriptions"]
	uris, ok := raw.([]any)
	if !ok && raw != nil || len(uris) > maxSubscriptions {
		return nil, errMessage
	}
	for _, item := range uris {
		uri, ok := item.(string)
		if !ok {
			return nil, errMessage
		}
		next := m
		next.method, next.uri = "resources/subscribe", uri
		// Each subscribed resource is read from params.uri.
		next.params = maps.Clone(m.params)
		next.params["uri"] = uri
		out = append(out, next)
	}
	return out, nil
}

// provable reports a policy that the proofs of the endpoint cannot serve.
func (g *ZitadelMCPEndpoint) provable(rule ZitadelPolicy) error {
	_, dpop := binding.Scheme(g.options.proofs)
	if rule.Proof == ProofDPoP() && !dpop || rule.Public && !binding.AllowsBearer(g.options.proofs) {
		return fail.ConfigInvalid(AccessKey)
	}
	return nil
}

// challenge refuses a call. With bound, only the DPoP scheme is offered.
func (g *ZitadelMCPEndpoint) challenge(w http.ResponseWriter, status int, c failure.ZitadelChallenge, scheme string, bound bool) {
	c.ResourceMetadata = g.resource.MetadataURL()
	switch {
	case c.Error == "insufficient_scope":
		refused(w, failure.CodePermissionMissing)
	case c.Error == "insufficient_user_authentication":
		refused(w, failure.CodeAssuranceRequired)
	case c.Error == "invalid_token" && bound:
		refused(w, failure.CodeProofInvalid)
	default:
		refused(w, failure.CodeLoginRequired)
	}
	w.Header().Del("WWW-Authenticate")
	for _, one := range binding.Challenges(c, scheme, g.options.proofs) {
		if bound && one.Scheme != binding.DPoP {
			continue
		}
		// The one DPoP challenge of a bound entry carries the error.
		if bound {
			one.Error = c.Error
		}
		w.Header().Add("WWW-Authenticate", one.String())
	}
	http.Error(w, http.StatusText(status), status)
}

func (g *ZitadelMCPEndpoint) broken(w http.ResponseWriter, err error) {
	if errors.Is(err, errUnknownEntry) {
		refused(w, failure.CodePermissionMissing)
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		return
	}
	refused(w, failure.CodeConfigInvalid)
	bridge.Internals(g.auth).Services.Logger.Error("an access policy cannot be read", "code", failure.CodeOf(err))
	problem := failure.ZitadelProblem{Status: http.StatusInternalServerError, Title: "access policy cannot be read"}
	problem.Write(w)
}

// loginRule is what a rule asks of the login.
func loginRule(rule ZitadelPolicy) authorize.ZitadelAssurance {
	return authorize.ZitadelAssurance{
		MFA: rule.Login.MFA, MaxAge: time.Duration(rule.Login.MaxAgeSeconds) * time.Second, ACRValues: rule.Login.Acr,
	}
}

// serviceLogin reports a service at an entry with a login rule. A service has no
// login, so no new login can help it.
func serviceLogin(p dialect.ZitadelPrincipal, rule ZitadelPolicy) bool {
	need := loginRule(rule)
	return p.Kind() == dialect.ServiceKind() && !need.IsZero()
}

// allow applies the policy in the order of the specification: kind, role, team,
// scope and login.
func (g *ZitadelMCPEndpoint) allow(ctx context.Context, w http.ResponseWriter, p dialect.ZitadelPrincipal, rule ZitadelPolicy, m message, scheme string) bool {
	forbidden := func() bool {
		refused(w, failure.CodePermissionMissing)
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		return false
	}
	decider := bridge.Internals(g.auth).Decider
	allowed, err := permitted(ctx, decider, p, rule)
	if temporary(err) {
		return unavailableAnswer(w, err)
	}
	if err != nil || !allowed {
		return forbidden()
	}
	if rule.Team.Argument != "" {
		if value, _ := m.arguments[rule.Team.Argument].(string); value != string(p.Team()) {
			return forbidden()
		}
	}
	for _, scope := range rule.Scopes {
		allowed, err := answer(ctx, decider, p, permission.Scope(scope))
		if temporary(err) {
			return unavailableAnswer(w, err)
		}
		if err != nil || !allowed {
			g.challenge(w, http.StatusForbidden, failure.ZitadelChallenge{Error: "insufficient_scope", Scope: g.needed(rule)}, scheme, rule.Proof == ProofDPoP())
			return false
		}
	}
	if serviceLogin(p, rule) {
		return forbidden()
	}
	need := loginRule(rule)
	services := bridge.Internals(g.auth).Services
	if need.IsZero() || need.Met(p.ACR(), p.AMR(), p.AuthTime(), g.options.mfa, services.Clock(), g.auth.Config().Leeway) {
		return true
	}
	c := failure.ZitadelChallenge{Error: "insufficient_user_authentication", Scope: g.needed(rule), ACRValues: rule.Login.Acr}
	if len(c.ACRValues) == 0 && rule.Login.MFA {
		c.ACRValues = g.options.mfa
	}
	if rule.Login.MaxAgeSeconds > 0 {
		c.MaxAgeSeconds = &rule.Login.MaxAgeSeconds
	}
	g.challenge(w, http.StatusUnauthorized, c, scheme, rule.Proof == ProofDPoP())
	return false
}

// permitted checks what a new login cannot change: the kind of caller, the
// roles and the team. A role counts only in an active team, and the decider of
// the application answers each role.
func permitted(ctx context.Context, decider permission.ZitadelDecider, p dialect.ZitadelPrincipal, rule ZitadelPolicy) (bool, error) {
	if len(rule.Callers) > 0 && !slices.Contains(rule.Callers, p.Kind()) {
		return false, nil
	}
	for _, role := range rule.Roles {
		if p.Team() == "" {
			return false, nil
		}
		allowed, err := answer(ctx, decider, p, permission.Role(role))
		if err != nil || !allowed {
			return false, err
		}
	}
	return p.Team() != "" || !rule.Team.Required && rule.Team.Argument == "", nil
}

// answer asks the decider of the application about one subject. The built-in
// deciders answer it for a kind that the decider does not answer.
func answer(ctx context.Context, decider permission.ZitadelDecider, p dialect.ZitadelPrincipal, subject permission.ZitadelSubject) (bool, error) {
	answers, err := permission.Decide(ctx, decider, []permission.ZitadelQuestion{{Principal: p, Subject: subject}})
	if err != nil {
		return false, err
	}
	return answers[0].Allowed, nil
}

// temporary reports a failure of the decider that the guards answer with 503.
func temporary(err error) bool {
	code := failure.CodeOf(err)
	return code == failure.CodeServerUnavailable || code == failure.CodeStoreUnavailable
}

// unavailableAnswer answers a temporary failure of the decider with 503, as the
// guards do, and records its code for the span.
func unavailableAnswer(w http.ResponseWriter, err error) bool {
	refused(w, failure.CodeOf(err))
	http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
	return false
}

var errUnknownEntry = errors.New("no such entry")

// entry is what the endpoint knows about the entry that a message names.
type entry struct {
	rule    ZitadelPolicy
	hasRule bool
	// names are the arguments that the entry and its policy read.
	names []string
}

// rule finds every rule that the entry of a message is under, in the lists of
// the server itself: a resource is also under the templates that match it. An
// entry that cannot be found is refused.
func (g *ZitadelMCPEndpoint) rule(ctx context.Context, server *mcp.Server, m message) ([]entry, error) {
	var kind string
	switch m.method {
	case "tools/call":
		kind = "tool"
	case "prompts/get":
		kind = "prompt"
	case "resources/read", "resources/subscribe", "resources/unsubscribe":
		kind = "resource"
	case "completion/complete":
		switch m.refType {
		case "ref/prompt":
			kind = "prompt"
		case "ref/resource":
			kind = "resource"
		default:
			return nil, errUnknownEntry
		}
	default:
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, bridge.Internals(g.auth).Services.Timeout)
	defer cancel()
	var metas []mcp.Meta
	var declared []string
	err := g.serverLists(server).use(ctx, server, func(e entries) error {
		var err error
		metas, err = find(e, kind, m)
		declared = slices.Clone(e.arguments[kind+"/"+m.name])
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]entry, len(metas))
	for i, meta := range metas {
		out[i].names = declared
		if err := g.read(kind, meta, &out[i]); err != nil {
			return out[:i+1], err
		}
	}
	return out, nil
}

// read reads the rule of one entry.
func (g *ZitadelMCPEndpoint) read(kind string, meta mcp.Meta, out *entry) error {
	var err error
	out.rule, out.hasRule, err = parseRule(meta)
	if err == nil && out.rule.Team.Argument != "" {
		out.names = append(out.names, out.rule.Team.Argument)
		if kind == "resource" {
			err = fail.ConfigInvalid(AccessKey)
		}
	}
	return err
}

func find(e entries, kind string, m message) ([]mcp.Meta, error) {
	switch kind {
	case "tool":
		if meta, ok := e.tools[m.name]; ok {
			return []mcp.Meta{meta}, nil
		}
	case "prompt":
		if meta, ok := e.prompts[m.name]; ok {
			return []mcp.Meta{meta}, nil
		}
	default:
		var found []mcp.Meta
		single, exact := e.resources[m.uri]
		if exact {
			found = append(found, single)
		}
		// A completion can name the template itself.
		literal := m.method == "completion/complete"
		if !exact && !literal {
			if !normal(m.uri) {
				return nil, errUnknownEntry
			}
			// A template can match another spelling of a single resource,
			// whose policy a handler would then not get.
			for address := range e.resources {
				if bare(address) == bare(m.uri) {
					return nil, errUnknownEntry
				}
			}
		}
		for _, t := range e.templates {
			if literal && t.URITemplate == m.uri || matches(t.URITemplate, m.uri) {
				found = append(found, t.Meta)
			}
		}
		if len(found) > 0 {
			return found, nil
		}
	}
	return nil, errUnknownEntry
}

// bare is what a handler can make of an address: the scheme and the names of
// its host and path, decoded, without the query and without empty and dot
// parts. So "doc://./secret/" and "doc:///secret" are "doc://secret".
func bare(address string) string {
	address, _, _ = strings.Cut(address, "?")
	if decoded, err := url.PathUnescape(address); err == nil {
		address = decoded
	}
	scheme, rest, _ := strings.Cut(address, ":")
	names := slices.DeleteFunc(strings.Split(rest, "/"), func(name string) bool {
		return name == "" || name == "." || name == ".."
	})
	// The first name after a slash is the host, which has other spellings. One
	// that is empty without them, as in "file://user@/a", is no host at all.
	for strings.HasPrefix(rest, "/") && len(names) > 0 {
		if names[0] = hostName(scheme, names[0]); names[0] != "" {
			break
		}
		names = names[1:]
	}
	return scheme + ":" + strings.Join(names, "/")
}

// hostName is a host without a user, a default or empty port and a final dot.
func hostName(scheme, host string) string {
	host = host[strings.LastIndex(host, "@")+1:]
	if i := strings.LastIndex(host, ":"); web(scheme) && i > strings.LastIndex(host, "]") {
		port, err := strconv.Atoi(host[i+1:])
		if host[i+1:] == "" || err == nil && port == defaultPorts[strings.ToLower(scheme)] {
			host = host[:i]
		}
	}
	host = strings.TrimRight(host, ".")
	if web(scheme) {
		host = strings.ToLower(host)
	}
	return host
}

var defaultPorts = map[string]int{"http": 80, "ws": 80, "https": 443, "wss": 443}

func web(scheme string) bool {
	return slices.Contains([]string{"http", "https", "ws", "wss", "file"}, strings.ToLower(scheme))
}

// normal reports an address that a handler reads as it is written, so that the
// endpoint and the policy see what is served: no dot or empty segments, no
// backslash or fragment, no needless or separator encoding, a lower case scheme
// and, for a web address, a lower case host.
func normal(address string) bool {
	parsed, host := address, ""
	// In other schemes the host is an identifier, which can hold encoded
	// characters. url.Parse refuses those, so it reads the rest without them.
	if scheme, rest, ok := strings.Cut(address, "://"); ok && !web(scheme) {
		end := strings.IndexAny(rest, "/?#")
		if end < 0 {
			end = len(rest)
		}
		host = rest[:end]
		if strings.ContainsFunc(host, unicode.IsSpace) || strings.ContainsFunc(host, unicode.IsControl) {
			return false
		}
		parsed = scheme + "://x" + rest[end:]
	}
	u, err := url.Parse(parsed)
	if err != nil || u.Scheme == "" || strings.ContainsAny(address, "\\#") {
		return false
	}
	if host == "" {
		host = u.Host
	}
	if !strings.HasPrefix(address, u.Scheme+":") || web(u.Scheme) && host != strings.ToLower(host) {
		return false
	}
	for i := 0; i+2 < len(address); i++ {
		if address[i] != '%' {
			continue
		}
		c, err := strconv.ParseUint(address[i+1:i+3], 16, 8)
		if err != nil || c < 0x20 || c == 0x7f || strings.ContainsRune("/\\%-._~", rune(c)) ||
			c < 0x80 && (unicode.IsLetter(rune(c)) || unicode.IsDigit(rune(c))) {
			return false
		}
	}
	path := u.EscapedPath()
	if path == "" {
		path, _, _ = strings.Cut(u.Opaque, "?")
	}
	if host == "." || host == ".." {
		return false
	}
	for i, segment := range strings.Split(path, "/") {
		if segment == "." || segment == ".." || segment == "" && i > 0 && i < strings.Count(path, "/") {
			return false
		}
	}
	return true
}

// matches compares a URI with a template as the SDK does.
func matches(template, uri string) bool {
	t, err := uritemplate.New(template)
	return err == nil && t.Regexp().MatchString(uri)
}

// statusWriter keeps the status of the answer for the span of a tool call.
type statusWriter struct {
	http.ResponseWriter
	status int
	code   failure.ZitadelErrorCode
}

// refused records why the endpoint refuses the call, for the span.
func refused(w http.ResponseWriter, code failure.ZitadelErrorCode) {
	if s, ok := w.(*statusWriter); ok {
		s.code = code
	}
}

func (s *statusWriter) WriteHeader(status int) {
	if s.status == 0 {
		s.status = status
	}
	s.ResponseWriter.WriteHeader(status)
}

// Unwrap lets the streaming of the server reach the connection.
func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// Flush is needed by handlers that do not use a response controller.
func (s *statusWriter) Flush() { _ = http.NewResponseController(s.ResponseWriter).Flush() }

// failure is the error of a refused call: the code of the endpoint, or the code
// that fits the status of the server.
func (s *statusWriter) failure() error {
	switch {
	case s.code != "":
		return failure.New(s.code)
	case s.status < http.StatusBadRequest:
		return nil
	case s.status < http.StatusInternalServerError:
		return failure.New(failure.CodeTokenInvalid)
	}
	return failure.New(failure.CodeServerUnavailable)
}
